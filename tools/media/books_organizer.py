#!/usr/bin/env python3
"""
Books organizer for a Calibre library (the one Calibre-Web serves).

Tidies titles, fills in series and publishers, fixes genre tags, finds better covers, and flags
books that look misfiled or duplicated. Nothing changes until you've looked at the review page.

  python3 books_organizer.py init      find the Calibre library (e.g. from Calibre-Web); save the settings
  python3 books_organizer.py status    where things stand (--json for an app)
  python3 books_organizer.py review    look first; writes a review page, changes nothing
  python3 books_organizer.py apply     apply the review (Calibre-Web is paused while the database is written)
  python3 books_organizer.py undo      put back what the last apply changed

Options for review/apply:  --skip 123,456  --covers-for "Frankenstein; Dune"  --no-covers
                           --keep-subtitles  --no-online  --refetch

Needs Calibre's command-line tools (calibredb, fetch-ebook-metadata, ebook-meta) on this machine:
install the Calibre app. Calibre-Web doesn't include them.

For apps: --events json prints one JSON object per line; anything that asks a question needs --yes;
exit codes are 0 ok, 1 error, 130 stopped.
"""
import argparse
import csv
import json
import os
import re
import shutil
import subprocess
import sys
import time
from datetime import datetime
from pathlib import Path

import books_config as config
from books_ui import die, fmt_n, fmt_time, pretty_path, run_main, ui
from books_config import confirm, load_config, me, reports_dir, save_config_section, state_dir
from books_docker import announce_pause, containers_using, docker_ok, inspect_container, list_containers, Paused
from books_calibre import find_bin, list_books_full, run
from books_plan import FIELD_LABELS, online_lookups, plan_details
from books_covers import cover_file, COVERS, is_strong, propose_covers, REVIEW_PAGE
from books_review import misfile_checks, write_review_page
from books_apply import embed, set_covers, undo_last

# What the other engines reach as books_organizer.<name> (books_tidy, inbox). The settings themselves (CFG,
# CFG_PATH, YES) are read and set as books_organizer.config.<name>, never copied here.
from books_docker import overlaps, unhost  # noqa: E402,F401
from books_covers import thumb_pixels  # noqa: E402,F401


# ============================================================== books: commands
def book_cache_path(out):
    """Saved online lookups, so re-runs are quick (reuses the old script's cache if it's around)."""
    p = state_dir() / "books_online_cache.json"
    if not p.exists():
        for old in (out / "cleanup_online_cache.json", Path(os.path.abspath(__file__)).parent / "cleanup_online_cache.json",
                    Path.home() / "Downloads" / "cleanup_online_cache.json"):
            if old.is_file():
                shutil.copy2(str(old), str(p))
                break
    return p


def books_cmd(args):
    bc = config.CFG["books"]
    out = reports_dir()
    covers = out / COVERS
    cache_path = book_cache_path(out)
    mode = {"review": "preview", "apply": "apply", "undo": "undo"}[args.action]
    args.calibre_dir = bc.get("calibre_bin_dir") or None
    args.workers = args.workers or int(bc.get("workers") or 4)
    apply_cmd = me("apply", *(["--skip", args.skip] if args.skip else []))
    ui.open_log(out / "books_organizer_log.txt", "books %s" % args.action)
    ui.title("Calibre library", {"preview": "review, nothing will be changed", "apply": "applying the review",
                                 "undo": "undo"}[mode])

    lib = os.path.expanduser(args.library or bc.get("library") or str(Path.home() / "Calibre Library"))
    if not (Path(lib) / "metadata.db").exists():
        die("No Calibre library at %s" % pretty_path(lib),
            'Add --library "/path/to/your/Calibre Library", or save it once with:\n  ' + me("init") +
            "\n(In Calibre, click the library icon > Switch/create library to see the path.)")
    ui.kv("Library", pretty_path(lib))
    calibredb = find_bin("calibredb", args.calibre_dir)
    pause = containers_using(Path(lib).resolve(), bc.get("pause_containers", "auto"))
    if mode == "undo":
        announce_pause(pause, "while Calibre's database is restored")
        with Paused(pause):
            return undo_last(args, calibredb, lib, out)

    skip = {int(x) for x in re.findall(r"\d+", args.skip or "")}
    do_covers = not args.no_covers and mode == "preview"
    steps = ["Reading your library"] + ([] if args.no_online else ["Looking books up online"]) \
        + ["Looking for misfiled books", "Planning changes"] + (["Checking covers"] if do_covers else []) \
        + (["Applying"] if mode == "apply" else [])
    step = iter(range(1, len(steps) + 1))

    def next_step(name):
        ui.step(next(step), len(steps), name)

    next_step("Reading your library")
    with ui.spinner("Reading your Calibre library") as s:
        books = list_books_full(calibredb, lib)
        s.summary = "Found %s books" % fmt_n(len(books))
    by_id = {b["id"]: b for b in books}

    cache = {}
    if not args.no_online:
        next_step("Looking books up online")
        cache = online_lookups(args, books, cache_path)

    next_step("Looking for misfiled books")
    review_state = covers / "review.json"
    if mode == "apply" and review_state.exists():
        checks = {int(k): v for k, v in json.loads(review_state.read_text()).get("checks", {}).items()}
        ui.ok("Using the checks from your review (%s books on hold)" % fmt_n(
            sum(1 for v in checks.values() if any(is_strong(r) for r in v))))
    else:
        ebook_meta = find_bin("ebook-meta", args.calibre_dir, required=False) if mode == "preview" else None
        checks = misfile_checks(books, ebook_meta, args.workers)
        if checks:
            ui.warn("%s books might be misfiled or duplicated" % fmt_n(len(checks)))
        else:
            ui.ok("Nothing looks misfiled or duplicated")
    checks = {k: v for k, v in checks.items() if k in by_id}
    hold = {i for i, v in checks.items() if any(is_strong(r) for r in v)} | skip

    next_step("Planning changes")
    plan, edits, rows, fields, rejected = plan_details(books, cache, args, hold)
    preview = out / "calibre_cleanup_preview.csv"
    with open(str(preview), "w", newline="", encoding="utf-8") as fh:
        w = csv.writer(fh)
        w.writerow(["book_id", "current_title", "field", "old", "new", "reason"])
        w.writerows(rows)
    ui.kv("Books", fmt_n(len(books)))
    ui.kv("Need changes", fmt_n(len(plan)))
    for field in ("title", "series", "publisher", "tags"):
        if fields[field]:
            ui.say("%9s  %s" % (fmt_n(fields[field]), FIELD_LABELS[field]))
    if rejected:
        ui.say("%9s  %s" % (fmt_n(rejected), ui.dim("online match%s ignored (a different book; nothing changed)"
                                                    % ("" if rejected == 1 else "es"))))
    if hold:
        ui.say("%9s  %s" % (fmt_n(len(hold)), ui.dim("books left alone (suspected misfiles%s)"
                                                     % (" and --skip" if skip else ""))))

    if mode == "preview":
        swaps, no_better = [], []
        if do_covers:
            next_step("Checking covers")
            new_titles = {bid: ch["title"][1] for bid, ch in plan.items() if "title" in ch}
            swaps, no_better = propose_covers(args, books, covers, hold, new_titles)
        else:
            covers.mkdir(parents=True, exist_ok=True)
        review_state.write_text(json.dumps({"time": time.strftime("%Y-%m-%d %H:%M"),
                                            "checks": {str(k): v for k, v in checks.items()}}))

        def rel(folder, b):
            f = cover_file(covers / folder, b["id"])
            return "%s/%s/%s" % (COVERS, folder, f.name) if f else ""

        page = out / REVIEW_PAGE
        write_review_page(
            page, sorted(edits, key=lambda x: x[0]["title"]),
            [(by_id[i], rel("current", by_id[i]), r) for i, r in sorted(
                checks.items(), key=lambda kv: (not any(is_strong(x) for x in kv[1]), by_id[kv[0]]["title"], kv[0]))],
            [(b, rel("current", b), rel("new", b), probs) for b, probs, _ in sorted(swaps, key=lambda x: x[0]["title"])],
            sorted(no_better, key=lambda x: x[0]["title"]), apply_cmd)
        ui.say()
        ui.kv("Books to check", fmt_n(len(checks)))
        ui.kv("Detail changes", "%s books" % fmt_n(len(plan)))
        if do_covers:
            ui.kv("New covers", fmt_n(len(swaps)))
        ui.kv("Review page", pretty_path(page))
        ui.say()
        ui.ok("Nothing was changed. Look over the review page, then apply everything with:")
        ui.cmd(apply_cmd)
        ui.result(action="review", ok=True, books=len(books), to_check=len(checks), changes=len(plan),
                  new_covers=len(swaps), held=sorted(hold), review_page=str(page), preview_csv=str(preview))
        if sys.platform == "darwin" and sys.stdout.isatty() and not ui.events:
            subprocess.run(["open", str(page)], capture_output=True)
        return

    # ---- apply
    next_step("Applying")
    new_covers = [p for p in sorted((covers / "new").glob("*.jpg"))
                  if int(p.name.split(" - ")[0]) not in hold] if (covers / "new").exists() else []
    if not plan and not new_covers:
        ui.ok("Nothing to change. Your library is already tidy.")
        ui.result(action="apply", ok=True, changed=0, covers=0)
        return
    announce_pause(pause, "while Calibre's database is written")
    if not confirm("Apply %s detail changes and %s new covers?" % (fmt_n(len(plan)), fmt_n(len(new_covers)))):
        ui.ok("Nothing changed")
        return
    failed, changed, cover_ids = [], [], []
    with Paused(pause):
        backup = Path(lib) / ("metadata.db.backup-%s" % datetime.now().strftime("%Y%m%d-%H%M%S"))
        shutil.copy2(str(Path(lib) / "metadata.db"), str(backup))
        ui.ok("Backed up your Calibre database (%s)" % backup.name)
        if plan:
            with ui.progress(len(plan), "Details") as bar:
                for bid, changes in plan.items():
                    cmd = [calibredb, "set_metadata", "--library-path", lib]
                    for field, (_, new, _) in changes.items():
                        cmd += ["--field", "%s:%s" % (field, new)]
                    cmd.append(str(bid))
                    bar.update(note=by_id[bid]["title"])
                    try:
                        run(cmd)
                        changed.append(bid)
                    except SystemExit:
                        raise
                    except Exception as e:
                        failed.append((bid, by_id[bid]["title"], (str(e).strip().splitlines() or [""])[-1]))
                bar.note = ""
                bar.summary = "Updated the details of %s books" % fmt_n(len(changed))
        cover_ids = set_covers(new_covers, calibredb, lib, covers) if new_covers else []
        embed(set(changed) | set(int(i) for i in cover_ids), calibredb, lib)
        (covers / "last_apply.json").write_text(json.dumps({
            "time": time.strftime("%d %b %Y at %H:%M"), "backup": str(backup),
            "changed": changed, "covers": [int(i) for i in cover_ids]}))
    for _, title, err in failed[:5]:
        ui.warn("Couldn't update \"%s\": %s" % (title, err))
    for _, title, err in failed[5:]:
        ui.to_log("NOTE   couldn't update %s: %s" % (title, err))
    if len(failed) > 5:
        ui.warn("...and %d more (all listed in the log)" % (len(failed) - 5))
    ui.say()
    ui.rule()
    ui.line("  " + ui.green("✓ Done.") + " Open Calibre to see the results.", "DONE")
    ui.rule()
    ui.kv("Details updated", "%s books" % fmt_n(len(changed)))
    ui.kv("Covers replaced", fmt_n(len(cover_ids)))
    if hold:
        ui.kv("Left alone", "%s books (fix the misfiled ones by hand, see the review page)" % fmt_n(len(hold)))
    ui.kv("Took", fmt_time(time.time() - ui.started))
    ui.say("Changed your mind? This puts everything back:")
    ui.cmd(me("undo"))
    ui.result(action="apply", ok=not failed, changed=len(changed), covers=len(cover_ids), held=sorted(hold),
              failed=[{"id": i, "title": t, "error": e} for i, t, e in failed], backup=str(backup))


# ============================================================== init & status
def library_from_containers():
    """The Calibre library a container like Calibre-Web serves (the folder holding metadata.db)."""
    if not docker_ok():
        return None, None
    for c in list_containers():
        if not re.search(r"calibre", c["image"] + " " + c["name"], re.I):
            continue
        try:
            info = inspect_container(c["name"])
        except Exception:
            continue
        for src, dst, typ in info["mounts"]:
            if typ != "bind" or not src:
                continue
            for cand in [Path(src)] + ([p for p in Path(src).iterdir() if p.is_dir()] if Path(src).is_dir() else []):
                try:
                    if (cand / "metadata.db").is_file():
                        return cand, c["name"]
                except OSError:
                    continue
    return None, None


def guess_books_library():
    cands = [Path.home() / "Calibre Library"]
    vols = Path("/Volumes")
    if vols.is_dir():
        for v in sorted(vols.iterdir()):
            for name in ("books", "Books", "Calibre Library", "calibre"):
                d = v / name
                try:
                    cands += [d] + (sorted(p for p in d.iterdir() if p.is_dir()) if d.is_dir() else [])
                except OSError:
                    continue
    for c in cands:
        try:
            if (c / "metadata.db").is_file():
                return c
        except OSError:
            continue
    return None


def init_cmd(args):
    ui.title("Books organizer", "setup")
    values = {}
    lib = Path(os.path.expanduser(args.library)) if args.library else None
    if not lib:
        lib, who = library_from_containers()
        if lib:
            ui.ok("Found the Calibre library %s serves: %s" % (who, pretty_path(lib)))
    if not lib:
        lib = guess_books_library()
        if lib:
            ui.ok("Found a Calibre library at %s" % pretty_path(lib))
    if lib and (Path(lib) / "metadata.db").is_file():
        values["library"] = str(lib)
    else:
        ui.warn('Couldn\'t find a Calibre library (a folder with metadata.db). Run init again with --library.')
    tools = find_bin("calibredb", config.CFG["books"].get("calibre_bin_dir") or None, required=False)
    if tools:
        ui.ok("Calibre's tools are installed (%s)" % pretty_path(Path(tools).parent))
    else:
        ui.warn("Calibre's command-line tools aren't on this machine. Install the Calibre app first.")
    if lib and docker_ok():
        users = [c["name"] for c in containers_using(Path(lib).resolve(), config.CFG["books"].get("pause_containers", "auto"))]
        if users:
            ui.ok("Will pause %s while Calibre's database is written" % ", ".join(users))
    target = save_config_section("books", values, args.config)
    ui.kv("Settings saved", pretty_path(target))
    ui.cmd(me("status"))
    ui.result(action="init", ok=bool(values.get("library")), settings=str(target), library=values.get("library"),
              calibre_tools=bool(tools))


def status_cmd(args):
    out = reports_dir()
    lib = config.CFG["books"].get("library") or ""
    info = {"settings": str(config.CFG_PATH) if config.CFG_PATH else None, "reports_dir": str(out), "library": lib or None,
            "calibre_tools": bool(find_bin("calibredb", config.CFG["books"].get("calibre_bin_dir") or None, required=False))}
    db = Path(os.path.expanduser(lib)) / "metadata.db" if lib else None
    if db and db.is_file():
        import sqlite3
        try:
            con = sqlite3.connect("file:%s?mode=ro" % db, uri=True)
            info["books"] = con.execute("select count(*) from books").fetchone()[0]
            con.close()
        except Exception:
            info["books"] = None
        covers = out / COVERS
        for key, f, field in (("last_review", "review.json", "time"), ("last_apply", "last_apply.json", "time")):
            p = covers / f
            info[key] = json.loads(p.read_text()).get(field) if p.exists() else None
        page = out / REVIEW_PAGE
        info["review_page"] = str(page) if page.exists() else None
        info["pause"] = [c["name"] for c in containers_using(db.parent.resolve(), config.CFG["books"].get("pause_containers", "auto"))]
    elif lib:
        info["error"] = "no Calibre library there"
    if args.json or ui.events:
        print(json.dumps(info, indent=None if ui.events else 2))
        return
    ui.title("Books organizer", "status")
    ui.kv("Settings", pretty_path(config.CFG_PATH) if config.CFG_PATH else ui.yellow("none yet: run " + me("init")))
    ui.kv("Library", pretty_path(lib) if lib else ui.dim("not set"))
    if info.get("error"):
        ui.kv("Problem", info["error"])
    if "books" in info:
        ui.kv("Books", fmt_n(info["books"]) if info["books"] is not None else "?")
        ui.kv("Last review", info.get("last_review") or ui.dim("never"))
        ui.kv("Last apply", info.get("last_apply") or ui.dim("never"))
        if info.get("pause"):
            ui.kv("Pauses", ", ".join(info["pause"]))
    if not info["calibre_tools"]:
        ui.kv("Calibre tools", ui.yellow("not found: install the Calibre app, or set books → calibre_bin_dir"))
    ui.kv("Next", me("review"))


# ============================================================== command line
def main():
    ap = argparse.ArgumentParser(prog=Path(__file__).name, description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("action", choices=["init", "status", "review", "apply", "undo"])
    ap.add_argument("--library", help="Calibre library folder (overrides the settings file)")
    ap.add_argument("--config", help="settings file (default: homelab_media.json next to this script)")
    ap.add_argument("--skip", default="", help="book ids to leave alone, e.g. 1049,1069")
    ap.add_argument("--covers-for", help='also get new covers for these titles, e.g. "Frankenstein; Dune"')
    ap.add_argument("--no-covers", action="store_true", help="skip the cover checks")
    ap.add_argument("--keep-subtitles", action="store_true", help='don\'t shorten "Title: Long Subtitle"')
    ap.add_argument("--no-online", action="store_true", help="don't look books up online")
    ap.add_argument("--refetch", action="store_true", help="ignore the saved online lookups")
    ap.add_argument("--workers", type=int, default=0, help=argparse.SUPPRESS)
    ap.add_argument("--yes", action="store_true", help="don't ask for confirmation")
    ap.add_argument("--events", choices=["text", "json"], help="json: one JSON object per line, for apps")
    ap.add_argument("--json", action="store_true", help="status: print it as JSON")
    args = ap.parse_args()
    if args.events == "json":
        ui.use_events()
    config.YES = args.yes
    if args.action == "init" and args.config and not Path(args.config).expanduser().exists():
        load_config(None)
    else:
        load_config(args.config)
    if args.action == "init":
        return init_cmd(args)
    if args.action == "status":
        return status_cmd(args)
    return books_cmd(args)


if __name__ == "__main__":
    run_main(main)
