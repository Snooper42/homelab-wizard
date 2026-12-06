#!/usr/bin/env python3
"""
Music organizer for a Navidrome homelab.

Fixes tags, keeps albums together, folds genres into a few broad ones, adds missing artwork, and
lays everything out as Artist/Album (Year)/01 Title. Your original files are never modified: the
cleaned library is built in a hidden folder next to them and swapped in only when you say so.

  python3 music_organizer.py init            find the library, Navidrome and beets; save the settings
  python3 music_organizer.py status          where things stand (--json for an app)
  python3 music_organizer.py scan            look first; changes nothing
  python3 music_organizer.py run             build the cleaned library (hours, for a big library)
  python3 music_organizer.py finalize        pause Navidrome & co, back them up, swap, start again
  python3 music_organizer.py verify          check every song made it across
  python3 music_organizer.py genres          list songs whose genre isn't one of yours (--apply fixes them)
  python3 music_organizer.py undo            put the original library back
  python3 music_organizer.py delete-backup   free the space once you're happy
  Added lots of music since?                 run --start-over (after delete-backup)

The heavy lifting uses beets. If Docker has a beets image (e.g. linuxserver/beets), it runs in a
throwaway container from that image, with every folder at the same path as on this machine, so
nothing needs installing here. Otherwise beets is installed once into ~/.music-cleanup/venv.

For apps: --events json prints one JSON object per line (steps, progress, results); anything that
asks a question needs --yes; exit codes are 0 ok, 1 error, 2 verify found missing songs, 130 stopped.
"""
import argparse
import json
import os
import shutil
import sys
import time
from pathlib import Path

import music_config as config
from music_ui import die, pretty_path, run_main, ui
from music_config import load_config, me, reports_dir, save_config_section
from music_docker import docker_ok, keep_awake, overlaps
from music_setup import beets_image, bootstrap, choose_engine, engine_in_container, local_engine_ready, script_cmd
from music_beets import has_module, write_beets_config  # noqa: F401 (has_module: for the other engines)
from music_build import do_copy, do_genres_and_art, do_import, finish, make_plan, musicbrainz_reachable, print_report, state_paths, write_ignore_markers
from music_swap import check_navidrome_folder, count_audio, delete_backup, find_navidromes, swap, verify
from music_genres import genres_cmd

# What the other engines reach as music_organizer.<name> (media_common's mo). The settings themselves (CFG,
# CFG_PATH, YES) are read and set as mo.config.<name>, never copied here, so every file sees one value.
from music_ui import fmt_n, fmt_time  # noqa: E402,F401
from music_config import confirm, DEFAULT_CONFIG, state_dir  # noqa: E402,F401
from music_docker import containers_using, Paused, unhost  # noqa: E402,F401
from music_tags import AUDIO_EXT, GENRES, map_genre  # noqa: E402,F401
from music_setup import relaunch  # noqa: E402,F401
from music_genres import has_ape, read_genre_fields, strip_ape, write_genre_fields  # noqa: E402,F401


def music_cmd(args):
    lib = args.library or config.CFG["music"].get("library")
    if not lib:
        die("Which music folder?", 'Add --library "/path/to/music", or save it once with:\n  ' + me("init"))
    source = Path(os.path.expanduser(lib)).resolve()
    if not source.is_dir():
        die("Folder not found: %s" % source, "Is the drive plugged in? Check the path and try again.")
    action = args.action

    if action in ("scan", "run", "genres"):
        engine, img = choose_engine(args.engine)
        if engine == "container":
            ui.kv("Engine", "beets container (%s)" % img)
            if action == "run":
                keep_awake()
            argv = [action, "--library", str(source)] + (["--rescan"] if args.rescan else []) \
                + (["--start-over"] if args.start_over else []) + (["--offline"] if args.offline else []) \
                + (["--apply"] if args.apply else []) + (["--yes"] if config.YES else [])
            rc = engine_in_container(img, source, argv)
            if rc:
                sys.exit(rc)
            return
        bootstrap()
        if action == "run":
            keep_awake()

    sp = state_paths(source)
    ui.open_log(sp["log"], "music %s  %s" % (action, source))
    ui.title("Music library", {"scan": "scan only, nothing will be changed", "run": "building the cleaned library",
                               "finalize": "swap", "undo": "undo", "delete-backup": "free space",
                               "verify": "check", "genres": "genre check" + (" and fix" if args.apply else "")}[action])
    ui.kv("Library", source)

    if action in ("finalize", "undo"):
        return swap(source, sp, undo=action == "undo")
    if action == "delete-backup":
        return delete_backup(sp)
    if action == "verify":
        return verify(source, sp)
    if action == "genres":
        return genres_cmd(source, sp, apply=args.apply)

    if args.start_over:
        if sp["backup"].is_dir() and any(sp["backup"].iterdir()):
            die("The backup from your last cleanup is still there (%s)." % pretty_path(sp["backup"]),
                "Check it with verify, then free it first:\n  " + script_cmd(source, "delete-backup"))
        if sp["work"].is_dir() and count_audio(sp["work"]):
            die("%s still has music in it from an unfinished cleanup." % pretty_path(sp["work"]),
                "Finish it with finalize, or move that folder away first.")
        if sp["local"].exists():
            sp["local"].rename(sp["local"].with_name(sp["local"].name + "-" + time.strftime("%Y%m%d-%H%M%S")))
        shutil.rmtree(str(sp["work"]), ignore_errors=True)
        sp = state_paths(source)
        ui.ok("Starting a fresh cleanup (the old one's records were kept)")
    if sp["final"].exists():
        ui.ok("This library was cleaned and swapped in already.")
        ui.say("Check nothing went missing:")
        ui.cmd(script_cmd(source, "verify"))
        ui.say("Added lots of music since? Free the old backup, then clean again:")
        ui.cmd(script_cmd(source, "delete-backup"))
        ui.cmd(script_cmd(source, "run") + " --start-over")
        ui.result(action=action, ok=True, stage="swapped in")
        return
    if sp["done"].exists():
        ui.ok("The cleaned library is already built.")
        ui.say("Next, swap it in (Navidrome is paused and backed up for you):")
        ui.cmd(script_cmd(source, "finalize"))
        ui.result(action=action, ok=True, stage="built")
        return

    run_now = action == "run"
    fresh = (args.rescan or run_now or not sp["plan"].exists()) and not sp["copied"].exists()
    steps = (["Reading your library"] if fresh else []) + ["What I found"]
    if run_now:
        steps += (["Checking the connection"] if not args.offline else []) + ["Copying", "Organizing"] \
            + (["Genres and artwork"] if not args.offline else []) + ["Finishing up"]
    step = iter(range(1, len(steps) + 1))

    def next_step(name):
        ui.step(next(step), len(steps), name)

    if fresh:
        next_step("Reading your library")
    plan = make_plan(source, sp, fresh=fresh)
    next_step("What I found")
    print_report(plan, sp)
    if not run_now:
        ui.say()
        ui.ok("Nothing was changed. When you're ready:")
        ui.cmd(script_cmd(source, "run"))
        return

    if not args.offline:
        next_step("Checking the connection")
        with ui.spinner("Checking MusicBrainz, the online music database") as s:
            reachable = musicbrainz_reachable()
            s.summary = "MusicBrainz is reachable"
        if not reachable:
            die("Can't reach MusicBrainz right now, so albums couldn't be matched online.",
                "Check the internet connection and run the same command again. Nothing was changed.")
    sp["beets"].mkdir(parents=True, exist_ok=True)
    sp["cleaned"].mkdir(parents=True, exist_ok=True)
    write_ignore_markers(sp["work"])
    write_beets_config(sp["beets"], sp["cleaned"], args.offline, sp["details"])
    next_step("Copying")
    do_copy(plan, sp)
    next_step("Organizing")
    do_import(sp, args.offline)
    if not args.offline:
        next_step("Genres and artwork")
        do_genres_and_art(sp, args.offline)
    next_step("Finishing up")
    finish(plan, sp)


# ============================================================== init & status
def init_cmd(args):
    ui.title("Music organizer", "setup")
    values = {}
    music = Path(os.path.expanduser(args.library)) if args.library else None
    navs = find_navidromes()
    for c in navs:
        if not music and c["music_dir"] and Path(c["music_dir"]).is_dir():
            music = Path(c["music_dir"])
            ui.ok("Found Navidrome (%s), reading %s" % (c["name"], music))
        elif music:
            check_navidrome_folder(c, music)
    if music:
        values["library"] = str(music)
    else:
        ui.warn('Couldn\'t find your music folder. Run init again with --library "/path/to/music".')
    img = beets_image()
    if img:
        ui.ok("beets will run in a container from %s (nothing to install on this Mac)" % img)
    elif local_engine_ready():
        ui.ok("beets is installed on this machine")
    else:
        ui.say("No beets image in Docker; beets will be installed into ~/.music-cleanup/venv on the first scan.")
    target = save_config_section("music", values, args.config)
    ui.kv("Settings saved", pretty_path(target))
    ui.say("See where things stand:")
    ui.cmd(me("status"))
    ui.result(action="init", ok=bool(music), settings=str(target), library=values.get("library"), beets_image=img)


def status_cmd(args):
    info = {"settings": str(config.CFG_PATH) if config.CFG_PATH else None, "reports_dir": str(reports_dir()),
            "docker": docker_ok(), "library": config.CFG["music"].get("library") or None}
    lib = info["library"]
    mode = config.CFG["music"].get("engine") or "auto"
    img = "" if mode == "local" else beets_image()
    engine = "container" if img else "local"
    info["engine"] = {"where": engine, "image": img or None, "local_ready": local_engine_ready()}
    if lib and Path(os.path.expanduser(lib)).is_dir():
        source = Path(os.path.expanduser(lib)).resolve()
        sp = state_paths(source)
        backup = sp["backup"].is_dir() and any(sp["backup"].iterdir())
        info["stage"] = ("swapped in" if sp["final"].exists() else "built" if sp["done"].exists()
                         else "running or stopped part-way" if sp["copied"].exists()
                         else "scanned" if sp["plan"].exists() else "not cleaned yet")
        info["backup"] = str(sp["backup"]) if backup else None
        info["reports"] = {k: str(sp[k]) for k in ("report_csv", "changes_csv", "log", "details", "needs")
                           if sp[k].exists()}
        info["next"] = ("verify" if backup else "finalize" if info["stage"] == "built"
                        else "run" if info["stage"] in ("scanned", "running or stopped part-way") else "scan")
    elif lib:
        info["stage"] = "folder not found (drive unplugged?)"
    info["navidrome"] = [{"name": c["name"], "running": c["running"],
                          "reads": str(c["music_dir"]) if c["music_dir"] else c["music_inside"] + " (Docker volume)",
                          "data": str(c["data_dir"] or ""),
                          "reads_this_library": bool(lib and c["music_dir"] and
                                                     overlaps(c["music_dir"], Path(os.path.expanduser(lib)).resolve()))}
                         for c in (find_navidromes() if info["docker"] else [])]
    if args.json or ui.events:
        print(json.dumps(info, indent=None if ui.events else 2))
        return
    ui.title("Music organizer", "status")
    ui.kv("Settings", pretty_path(config.CFG_PATH) if config.CFG_PATH else ui.yellow("none yet: run " + me("init")))
    ui.kv("Library", info["library"] or ui.dim("not set"))
    if info.get("stage"):
        ui.kv("Stage", info["stage"])
    if info.get("backup"):
        ui.kv("Backup", pretty_path(info["backup"]))
    ui.kv("Engine", "beets container (%s)" % img if engine == "container" else
          "this machine" + ("" if info["engine"]["local_ready"] else " (installs beets on first scan)"))
    for n in info["navidrome"]:
        ui.kv(n["name"], "%s, reads %s %s" % ("running" if n["running"] else "stopped", n["reads"],
                                             ui.green("✓") if n["reads_this_library"] else ui.yellow("← not this library")))
    if not info["docker"]:
        ui.kv("Docker", ui.dim("not running"))
    if info.get("next"):
        ui.kv("Next", script_cmd(Path(os.path.expanduser(lib)).resolve(), info["next"]))


# ============================================================== command line
def main():
    ap = argparse.ArgumentParser(prog=Path(__file__).name, description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("action", choices=["init", "status", "scan", "run", "finalize", "verify", "genres", "undo",
                                       "delete-backup"])
    ap.add_argument("--apply", action="store_true", help="genres: rewrite the ones that aren't yours")
    ap.add_argument("--library", help="music folder (overrides the settings file)")
    ap.add_argument("--config", help="settings file (default: homelab_media.json next to this script)")
    ap.add_argument("--rescan", action="store_true", help="re-read the library instead of the saved plan")
    ap.add_argument("--start-over", action="store_true", help="clean again after a finished cleanup")
    ap.add_argument("--engine", choices=["auto", "container", "local"], help="where beets runs (overrides settings)")
    ap.add_argument("--yes", action="store_true", help="don't ask for confirmation")
    ap.add_argument("--events", choices=["text", "json"], help="json: one JSON object per line, for apps")
    ap.add_argument("--json", action="store_true", help="status: print it as JSON")
    ap.add_argument("--offline", action="store_true", help=argparse.SUPPRESS)
    args = ap.parse_args()
    if args.events == "json":
        ui.use_events()
    config.YES = args.yes
    if args.action == "init" and args.config and not Path(args.config).expanduser().exists():
        load_config(None)  # init will create it
    else:
        load_config(args.config)
    if args.action == "init":
        return init_cmd(args)
    if args.action == "status":
        return status_cmd(args)
    return music_cmd(args)


if __name__ == "__main__":
    run_main(main)
