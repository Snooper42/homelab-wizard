#!/usr/bin/env python3
"""
Undo: put back what one run put in the Trash, each thing where it was.

  python3 trash_restore.py restore <run>   the run's id, as the app's record names it (it asks)

Only what is still in the Trash, with nothing in its old place now, goes back; the rest is said. What the run
itself put in its place (an explicit song for a clean one) goes to the Trash first.
A line naming something that isn't directly in the Trash of its old place's drive is never moved,
nor one whose old place isn't inside a library, an inbox folder, a scrubber root or the reports folder.
A song Music cleanup moved, or a film's file renamed, goes back to its place, and an artist or album it renamed gets the name back.
Things in Windows' Recycle Bin are said by name: restore them from there (Restore).

For apps: --events json prints one JSON object per line; exit codes 0 ok, 1 error.
"""
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

import media_common as mc

ui = mc.ui


def thrown(log, run):
    """What the run put in the Trash, oldest first: [{from, to}]."""
    out = []
    try:
        with open(log, encoding="utf-8") as f:
            for line in f:
                try:
                    e = json.loads(line)
                except ValueError:
                    continue
                if e.get("run") == run and e.get("from"):
                    out.append(e)
    except OSError:
        pass
    return out


# ============================================================== what was moved or renamed, not thrown away
def _note(line):
    run, log = os.environ.get("HOMELAB_MEDIA_RUN"), os.environ.get("HOMELAB_MEDIA_TRASH_LOG")
    if not run or not log:
        return
    Path(log).parent.mkdir(parents=True, exist_ok=True)
    with open(log, "a", encoding="utf-8") as f:
        f.write(json.dumps(dict(line, run=run, at=mc.datetime.now().strftime("%Y-%m-%dT%H:%M:%S"))) + "\n")


def note_moved(src, dest):
    """Noted before the move, so one cut off still has its Undo."""
    _note({"from": str(src), "to": str(dest), "moved": True})


def note_names(path, was, now):
    """The artist names a song had and has, by where its file says them."""
    _note({"from": str(path), "to": str(path), "was": was, "now": now})


def move_back(e):
    """Why a moved song stays, or "" once it's back."""
    src, at = Path(e["from"]), Path(e["to"])
    if not mc.in_media_root(src) or not mc.in_media_root(at):
        return "%s: not in a folder Library looks after" % src.name
    if not at.is_file():
        return "" if src.exists() else "%s: no longer where it was put" % src.name
    if src.exists() and not mc._same_file(src, at):  # the same one: only its capitals changed
        return "%s: something else is in its place" % src.name
    src.parent.mkdir(parents=True, exist_ok=True)
    os.rename(str(at), str(src))
    home = at.parent
    while mc.in_media_root(home) and not any(home.iterdir()):  # the folder made for it
        home.rmdir()
        home = home.parent
    return ""


def keep_records(items):
    """Radarr's or Sonarr's records of the films and episodes about to get their old names back (video_arr.py). When
    either is installed but can't be asked, nothing is put back: it would count them as poor copies."""
    import video_arr
    out = []
    for kind in ("movies", "tv"):
        lib = mc.expand(mc.cfg(kind, "library"))
        if not lib:
            continue
        arr, by_title = video_arr.ArrFiles(kind, lib), {}
        for e in items:
            src, at = Path(e["from"]), Path(e["to"] or ".")
            if e.get("moved") and lib in at.parents and at.suffix.lower() in mc.VIDEO_EXT and at.is_file():
                by_title.setdefault(at.relative_to(lib).parts[0], []).append((at, src))
        try:
            for moves in by_title.values():
                arr.before(moves)
        except video_arr.Unanswered as e:
            mc.die("%s, so nothing was put back. Try again once it is." % e)
        if by_title:
            out.append(arr)
    return out


def names_back(renamed):
    """The songs' own names written back, by the Python that can (Library's beets venv); how many couldn't be."""
    from music_tidy_common import TIDY, venv_python
    conf = ["--config", str(mc.mo.config.CFG_PATH)] if mc.mo.config.CFG_PATH else []
    fd, tmp = tempfile.mkstemp(suffix=".json")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            json.dump(renamed, f)
        py = venv_python()
        # No venv: this Python had what it takes to write them (music_tidy_common.need).
        r = subprocess.run([str(py if py.exists() else sys.executable), TIDY, "names", tmp, "--events", "json"] + conf, capture_output=True, text=True,
                           encoding="utf-8", errors="replace", env=dict(os.environ, MUSIC_TIDY_CHILD="1"))
        said = [json.loads(l) for l in r.stdout.splitlines() if l.startswith("{") and '"result"' in l]
        return said[-1].get("stayed", []) if said else ["The names couldn't be put back"]
    except (OSError, ValueError) as e:
        ui.to_log("NOTE   names: %s" % e)
        return ["The names couldn't be put back"]
    finally:
        os.unlink(tmp)


def restore(run, log):
    ui.title("Undo", "putting back what was put in %s" % mc.trash_words("%TRASH%"))
    items = thrown(log, run)
    if not items:
        mc.die("Nothing from that run is noted in the Trash.")
    if not mc.mo.confirm("Put %s back where they were?" % mc.fmt_n(len(items))):
        raise SystemExit(1)
    restored, stayed, recycle, renamed = 0, [], [], []
    told = keep_records(items)
    for e in reversed(items):  # newest first: a folder thrown after its files comes back first
        src, at = Path(e["from"]), Path(e["to"]) if e.get("to") else None
        if e.get("was"):
            if mc.in_media_root(src):
                renamed.append({"path": str(src), "was": e["was"], "now": e.get("now") or {}})
            continue
        if e.get("moved"):
            why = move_back(e)
            restored += not why
            stayed += [why] if why else []
            continue
        if at is None:
            recycle.append(src.name)
            continue
        if not mc.trashed_from(src, at):
            stayed.append("%s: not where Library puts what it throws away" % src.name)
            continue
        if not mc.in_media_root(src):
            stayed.append("%s: not in a folder Library looks after" % src.name)
            continue
        if not at.exists() and not at.is_symlink():
            stayed.append("%s: no longer in the Trash" % src.name)
            continue
        # What took its place (a clean song's explicit one) goes to the Trash first: beside it, under its name, or
        # under the same name with another ending.
        by = Path(e["by"]) if e.get("by") else None
        if by and by.parent == src.parent and by.stem == src.stem and by.is_file():
            mc._trash(by)
        if src.exists():
            stayed.append("%s: something else is in its place" % src.name)
            continue
        src.parent.mkdir(parents=True, exist_ok=True)
        try:
            os.rename(str(at), str(src))
        except OSError:
            shutil.move(str(at), str(src))
        info = at.parent.parent / "info" / (at.name + ".trashinfo")  # Linux's note of where it came from
        if at.parent.name == "files" and info.is_file():
            info.unlink()
        restored += 1
        ui.to_log("       put back %s" % src)
    if renamed:
        kept = names_back(renamed)
        restored += max(0, len(renamed) - len(kept))
        stayed += kept
    for arr in told:
        arr.after()
    ui.ok("Put %s back" % mc.fmt_n(restored))
    for s in stayed[:10]:
        ui.warn(s)
    if recycle:
        ui.warn("%s are in the Recycle Bin: open it and choose Restore (%s)" % (mc.fmt_n(len(recycle)), ", ".join(recycle[:5])))
    ui.result(action="restore", ok=True, run=run, restored=restored, stayed=stayed[:50], recycle=recycle[:50])
    return True


def main():
    ap = mc.base_parser("trash_restore.py", __doc__, ["restore"])
    args = ap.parse_args()
    mc.begin(args, "trash", "trash restore")
    log = os.environ.get("HOMELAB_MEDIA_TRASH_LOG")
    if not args.paths or not log:
        mc.die("Which run?", "trash_restore.py restore <run>  (the app passes where the log is)")
    # This run's own moves aren't noted as thrown: nothing here goes to the Trash.
    return restore(args.paths[0], log)


if __name__ == "__main__":
    mc.run_main(main)
