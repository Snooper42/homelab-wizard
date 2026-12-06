"""Swapping the cleaned library in (or back out), with Navidrome paused and backed up, and checking every song
made it across.
"""

import json
import os
import re
import shutil
import sys
import time
from collections import Counter
from pathlib import Path

import music_config as config
from music_ui import die, fmt_n, pretty_path, ui
from music_config import confirm
from music_docker import announce_pause, containers_using, docker_ok, host_path, inspect_container, keep_awake, list_containers, overlaps, Paused
from music_tags import akey, is_audio_name, scan_files, WORK
from music_setup import script_cmd


def finalize(source, sp, undo=False):
    """Swap the cleaned library in (or back out). Every move is recorded first, so an
    interrupted swap can simply be run again, and --undo always knows what to put back."""
    cleaned, backup = sp["cleaned"], sp["backup"]
    journal = sp["local"] / "swap.json"
    if sp["local"].joinpath("BACKUP_DELETED").exists():
        die("Your originals were deleted after the swap, so there's nothing to swap or undo.")
    if not undo:
        ui.step(1, 1, "Swapping the cleaned library in")
        if not sp["done"].exists():
            die("The cleaned library isn't built yet.", "Run this first:\n  " + script_cmd(source, "run"))
        if sp["final"].exists():
            die("It's already swapped in.", "To go back to your originals:\n  " + script_cmd(source, "--undo"))
        if journal.exists():
            j = json.loads(journal.read_text())
            ui.warn("Finishing an earlier swap that was interrupted")
        else:
            plan = json.loads(sp["plan"].read_text())
            known = {e["src"] for e in plan["entries"]} | set(plan["unreadable"])
            added = [p for p in scan_files(source) if str(p) not in known]
            if added:  # music added after the scan: keep a copy where you'll see it
                dest = sp["needs"] / "added after the scan"
                for p in added:
                    d = dest / p.relative_to(source)
                    d.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copy2(str(p), str(d))
                ui.warn("%s files were added after the scan; copies are in %s" % (fmt_n(len(added)), pretty_path(dest)))
            j = {"orig": sorted(p.name for p in source.iterdir() if p.name != WORK),
                 "new": sorted(p.name for p in cleaned.iterdir())}
            journal.write_text(json.dumps(j))
        with ui.spinner("Swapping") as s:
            backup.mkdir(parents=True, exist_ok=True)
            for n in j["orig"]:
                if os.path.lexists(str(source / n)) and not os.path.lexists(str(backup / n)):
                    os.rename(str(source / n), str(backup / n))
            for n in j["new"]:
                if os.path.lexists(str(cleaned / n)) and not os.path.lexists(str(source / n)):
                    os.rename(str(cleaned / n), str(source / n))
            sp["final"].write_text(time.strftime("%Y-%m-%d %H:%M"))
            s.summary = "Swapped in. Your originals are kept safely in a hidden backup"
    else:
        ui.step(1, 1, "Putting your original library back")
        if not journal.exists():
            die("There's nothing to undo.")
        if not backup.is_dir() or not any(backup.iterdir()):
            die("The copy of your originals in %s is missing, so I won't undo." % pretty_path(backup))
        j = json.loads(journal.read_text())
        with ui.spinner("Restoring") as s:
            cleaned.mkdir(parents=True, exist_ok=True)
            for n in j["new"]:
                if os.path.lexists(str(source / n)) and not os.path.lexists(str(cleaned / n)):
                    os.rename(str(source / n), str(cleaned / n))
            for n in j["orig"]:
                if os.path.lexists(str(backup / n)) and not os.path.lexists(str(source / n)):
                    os.rename(str(backup / n), str(source / n))
            if sp["final"].exists():
                sp["final"].unlink()
            journal.unlink()
            s.summary = "Your original library is back, exactly as it was"


def delete_backup(sp):
    ui.step(1, 1, "Deleting the backup of your originals")
    if not sp["final"].exists():
        die("Only after the cleaned library is swapped in (finalize).")
    if not sp["backup"].is_dir():
        die("There's no backup to delete.")
    ui.warn("This permanently deletes your ORIGINAL music files (the hidden backup).")
    ui.say("You can't undo the swap after this.")
    if not confirm("Delete the backup?", word="DELETE"):
        ui.ok("Nothing deleted")
        return
    with ui.spinner("Deleting") as s:
        shutil.rmtree(str(sp["backup"]))
        sp["local"].joinpath("BACKUP_DELETED").write_text(time.strftime("%Y-%m-%d %H:%M"))
        leftover = [p for p in sp["cleaned"].rglob("*") if p.is_file()] if sp["cleaned"].exists() else []
        if not leftover:
            shutil.rmtree(str(sp["work"]), ignore_errors=True)
        s.summary = "Backup deleted and the space freed"
    ui.result(action="delete-backup", ok=True)


def count_audio(d):
    if not d.exists():
        return 0
    return sum(1 for p in d.rglob("*") if is_audio_name(p.name) and p.is_file())


# ============================================================== navidrome
# Lessons from the first big cleanup: Navidrome must be stopped while folders swap; its image cache
# keeps "no cover" placeholders afterwards; and the folder it reads is ND_MUSICFOLDER, which isn't
# always the /music mount you'd expect.
def is_navidrome(c):
    return "navidrome" in (c["image"] + " " + c["name"]).lower()


def describe_navidrome(c):
    if "mounts" not in c:
        c.update(inspect_container(c["name"]))
    c["navidrome"] = True
    c["music_inside"] = c["env"].get("ND_MUSICFOLDER", "/music")
    c["music_dir"] = host_path(c, c["music_inside"])
    c["data_dir"] = host_path(c, c["env"].get("ND_DATAFOLDER", "/data"))
    return c


def check_navidrome_folder(c, library):
    md = c.get("music_dir")
    if md is None:
        ui.warn("%s reads %s, which is a Docker-managed volume, not your library." % (c["name"], c["music_inside"]))
        ui.say("  Point ND_MUSICFOLDER at the folder where your library is mounted.")
        return False
    if not overlaps(md, library):
        ui.warn("%s reads %s, not %s." % (c["name"], md, library))
        return False
    return True


def backup_navidrome(c, out):
    """Copy Navidrome's users, plays and playlists, and move its artwork cache aside."""
    d = c.get("data_dir")
    if not d or not Path(d).is_dir():
        ui.warn("Couldn't find %s's data folder, so it wasn't backed up." % c["name"])
        return None
    stamp = time.strftime("%Y%m%d-%H%M%S")
    dest, n = out / ("navidrome-backup-%s" % stamp), 1
    while dest.exists():
        n += 1
        dest = out / ("navidrome-backup-%s-%d" % (stamp, n))
    with ui.spinner("Backing up %s's data (users, plays, playlists)" % c["name"]) as s:
        shutil.copytree(str(d), str(dest), ignore=shutil.ignore_patterns("cache"))
        images = Path(d) / "cache" / "images"
        if images.is_dir():  # stale "no cover" results otherwise linger after the swap
            shutil.move(str(images), str(dest / "image-cache-old"))
        s.summary = "Backed up %s's data to %s" % (c["name"], pretty_path(dest))
    return dest


def find_navidromes():
    return [describe_navidrome(c) for c in list_containers() if is_navidrome(c)] if docker_ok() else []


def swap(source, sp, undo=False):
    """Finalize or undo, with every container using the library paused, and Navidrome backed up."""
    journal = sp["local"] / "swap.json"
    if undo and not journal.exists():
        die("There's nothing to undo.")
    if not undo and not sp["done"].exists():
        die("The cleaned library isn't built yet.", "Run this first:\n  " + script_cmd(source, "run"))
    if not undo and sp["final"].exists():
        die("It's already swapped in.", "To check nothing went missing:\n  " + script_cmd(source, "verify"))

    setting = config.CFG["music"].get("pause_containers", "auto")
    conts = []
    if setting:
        if docker_ok():
            conts = [describe_navidrome(c) if is_navidrome(c) else c for c in containers_using(source, setting)]
        else:
            ui.warn("Docker isn't running, so I can't pause your music server.")
            ui.say("  Stop Navidrome yourself (or start Docker) before going on.")
    navi = [c for c in conts if c.get("navidrome")]
    announce_pause(conts, "during the swap")
    for c in navi:
        check_navidrome_folder(c, source)
    ui.say()
    if not confirm("Put your original library back?" if undo else "Swap the cleaned library in?"):
        ui.ok("Nothing changed")
        return

    keep_awake()
    backups = []
    with Paused(conts):
        for c in navi:
            b = backup_navidrome(c, sp["out"])
            if b:
                backups.append(b)
        finalize(source, sp, undo=undo)

    ui.say()
    if navi:
        ui.say(ui.bold("In Navidrome") + " (it rescans on start-up; give it a few minutes):", log=False)
        ui.say("  1. Run a full scan: activity icon, top right → full scan.")
        ui.say("  2. Faded albums are old entries for files that moved. Remove them from")
        ui.say("     Missing Files in the user menu (newer Navidrome versions).")
        ui.say("  3. Hard-refresh the browser (Cmd+Shift+R) if covers look stale.")
        for b in backups:
            ui.kv("Navidrome backup", pretty_path(b), 18)
    else:
        ui.say("Now run a full rescan in your music player.")
    if any(re.search(r"(^|/)beets(:|@|$)", c["image"]) for c in conts):
        ui.say("beets' own library (its web page) still lists the old file paths. If you use it,")
        ui.say("re-import the library there as-is so it matches the new layout.")
    if not undo:
        ui.say()
        ui.say("Then check that nothing went missing:")
        ui.cmd(script_cmd(source, "verify"))
        ui.say("Changed your mind? This puts everything back exactly as it was:")
        ui.cmd(script_cmd(source, "undo"))
    else:
        ui.say("To swap the cleaned one in again:")
        ui.cmd(script_cmd(source, "finalize"))
    ui.result(action="undo" if undo else "finalize", ok=True, paused=[c["name"] for c in conts],
              navidrome_backups=[str(b) for b in backups])


def verify(source, sp):
    """Compare the new library with the backup of the original, artist by artist."""
    ui.step(1, 1, "Checking nothing went missing")
    backup = sp["backup"]
    if not backup.is_dir() or not any(backup.iterdir()):
        die("There's no backup of your originals to compare with.",
            "verify works after finalize and before delete-backup.")

    def by_artist(root):
        counts, names = Counter(), {}
        for p in scan_files(root):
            rel = p.relative_to(root)
            top = rel.parts[0] if len(rel.parts) > 1 else "(loose files)"
            counts[akey(top)] += 1
            names.setdefault(akey(top), top)
        return counts, names

    with ui.spinner("Counting songs in both libraries") as s:
        new, _ = by_artist(source)
        old, names = by_artist(backup)
        aside = count_audio(sp["needs"])
        s.summary = "Counted songs in both libraries"
    n_new, n_old = sum(new.values()), sum(old.values())
    ui.kv("Original library", "%s songs" % fmt_n(n_old), 18)
    ui.kv("New library", "%s songs" % fmt_n(n_new), 18)
    ui.kv("Set aside", "%s songs  (%s)" % (fmt_n(aside), pretty_path(sp["needs"])), 18)
    gap = n_old - n_new - aside
    short = sorted(((k, old[k] - new.get(k, 0)) for k in old if old[k] > new.get(k, 0)), key=lambda kv: -kv[1])
    ui.result(action="verify", ok=gap <= 0, original=n_old, new=n_new, set_aside=aside, missing=max(gap, 0),
              artists_with_fewer=[{"artist": names[k], "fewer": d, "folder_missing": not new.get(k)}
                                  for k, d in short[:50]])
    if gap <= 0:
        ui.say()
        ui.ok("Every song is accounted for.")
        ui.say("When you're happy with the new library, free the space with:")
        ui.cmd(script_cmd(source, "delete-backup"))
        return
    ui.say()
    ui.warn("%s songs from your original library aren't in the new one or the set-aside folder." % fmt_n(gap))
    ui.say("Artists with fewer songs than before (some may just have moved under Various Artists):")
    for k, d in short[:15]:
        ui.say("  %-40s %s fewer%s" % (names[k][:40], fmt_n(d),
                                       ui.dim("  (artist folder missing)") if not new.get(k) else ""))
    if len(short) > 15:
        ui.say(ui.dim("  ...and %d more (listed in the log)" % (len(short) - 15)), log=False)
        for k, d in short[15:]:
            ui.to_log("       %s: %d fewer" % (names[k], d))
    ui.say()
    ui.say("Your originals are safe in %s. Don't run delete-backup until this is sorted." % pretty_path(backup))
    sys.exit(2)
