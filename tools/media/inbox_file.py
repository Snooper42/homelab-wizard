"""The inbox: filing through each library's engine, books into Calibre, and the line What I did today shows."""
import json
import re
import subprocess
import sys
import time
import uuid
from pathlib import Path

import media_common as mc

mo = mc.mo
ui = mc.ui


# ============================================================== handing over to the engines
ENGINES = {"movies": "movies_organizer.py", "tv": "tv_organizer.py", "audiobooks": "audiobook_organizer.py",
           "music": "music_tidy.py"}


def engine(kind, paths, apply, extra=()):
    """Run one engine's file action in its own process, passing its progress through. While downloads are
    counted, the engine's own bar goes in that count's words instead: one album's finished "Lyrics, 15 of 15" stayed up as if it were
    the whole job's while the next download was filed (the owner, Dec 26)."""
    cmd = [sys.executable, str(mc.HERE / ENGINES[kind]), "file"] + [str(p) for p in paths] + ["--events", "json"]
    cmd += list(extra)
    if apply:
        cmd.append("--apply")
    if mo.config.CFG_PATH:
        cmd += ["--config", str(mo.config.CFG_PATH)]
    result, why = {}, ""
    p = subprocess.Popen(cmd, stdout=subprocess.PIPE, text=True, encoding="utf-8", errors="replace")
    try:
        for line in p.stdout:
            result, why = heard(line, result, why)
        rc = p.wait()
    except KeyboardInterrupt:
        mc.stop_child(p)
        raise
    result.setdefault("why", why)
    return rc == 0 and result.get("ok", True), result


def heard(line, result, why):
    """One line an engine printed: (its result so far, the last thing that went wrong)."""
    try:
        ev = json.loads(line)
    except ValueError:
        return result, why
    if ev.get("type") in ("warn", "fail") and ev.get("text"):
        why = ev["text"]  # the last one says why a download was left
    if ev.get("type") == "result":
        return ev, why
    if counter and ev.get("type") in ("progress", "working", "step"):
        if ev.get("total") and ev["type"] == "progress":
            going = ev["done"] < ev["total"]
            say_on(counter.item + (" · %s %d of %d" % (ev.get("label", ""), ev["done"], ev["total"]) if going else ""), counter.done)
    elif ui.events:
        sys.stdout.write(line)
        sys.stdout.flush()
    elif ev.get("text"):
        ui.say(ev["text"])
    return result, why


counter = None  # the bar of whole downloads, while there is one


def counting(total):
    """Starts a bar of whole downloads: how many are done, and the one in hand. None are done yet; 0 is no bar."""
    global counter
    counter = ui.progress(total, "Downloads") if total else None
    if counter:
        counter.start = time.time()
    return 0


def next_up(item, done):
    if counter:
        counter.item = item
        say_on(item, done)


def say_on(note, done):
    """Said at once: a bar holds back words that come quickly, and the next ones can be many minutes away."""
    counter.note, counter.done = note, done
    counter.draw(force=True)


KIND_TITLE = {"movies": "Movies", "tv": "TV", "music": "Music", "audiobooks": "Audiobooks", "books": "Books", "games": "Games", "comics": "Comics"}


def describe(kind, item, files, res):
    """What I did today's line for one download: what it is, where it went, what was done, and what Undo
    needs (where it came from, and the files it became)."""
    first = Path(files[0])
    lib = mc.expand(mc.cfg(kind, "library"))
    try:
        rel = first.parent.relative_to(lib).parts if lib else ()
    except ValueError:
        rel = ()
    where = " › ".join((KIND_TITLE.get(kind, kind.title()),) + tuple(rel))
    if kind == "tv":
        show = rel[0] if rel else first.parent.parent.name
        title = "%s · %s" % (show, plural(len(files), "episode"))
    elif kind == "music":
        title = "%s · %s" % (first.parent.name, first.parent.parent.name)
    elif kind == "audiobooks":
        title = "%s · %s" % (first.stem, first.parent.parent.name)
    else:
        title = first.stem
    did = []
    if kind == "music":
        did.append("%s, tags cleaned" % plural(len(files), "song"))
        if res.get("genres_fixed"):
            did.append("genre set")
        if mc.cfg("lyrics", "on_new_music", True) is not False:
            did.append("lyrics added where found")
    if res.get("shrinking"):
        did.append("too big, so Tdarr is shrinking it first")
    if res.get("replaced"):
        did.append("better than the copy you had, so it took its place")
    if res.get("discarded"):
        did.append("you already had a better copy, so this one went to the Trash")
    if not did:
        did.append("renamed and filed")
    entry = {"id": uuid.uuid4().hex[:12], "kind": kind, "title": title, "where": where, "did": did,
             "from": str(item), "files": [str(f) for f in files], "undo": True}
    if res.get("merged"):
        entry["merged"] = res["merged"]  # a book's parts, in the Trash: Undo puts them back, not the one file they became
    if res.get("put_aside"):
        entry["put_aside"] = res["put_aside"]  # the copies it took the place of, in the Trash: Undo puts them back
    return entry


def plural(n, word):
    return "%d %s%s" % (n, word, "" if n == 1 else "s")


def add_books(books, apply, tried=None, waiting=None, home=None):
    """Into the Calibre library with calibredb (Calibre-Web paused meanwhile). A book that's already
    there is a rejected duplicate: it goes to the Trash. With Calibre-Web Automated they go through it
    instead (books_handoff.py): tried is the inbox's record, waiting its list, home the zip they were in."""
    import books_handoff
    import books_organizer as bo
    import inbox_needs
    lib = mc.expand(mc.cfg("books", "library"))
    if not lib or not (lib / "metadata.db").is_file():
        ui.warn("No Calibre library set, so %d books stay in Downloads" % len(books))
        return [], []
    folder = books_handoff.ingest()
    if folder and apply:
        tried = mc.load_state("inbox", {"failed": {}}) if tried is None else tried
        out = books_handoff.give(books, folder, lib, tried, [] if waiting is None else waiting, inbox_needs.note_why,
                                 inbox_needs.save, home)
        inbox_needs.save(tried)
        return out
    calibredb = folder or bo.find_bin("calibredb", mc.cfg("books", "calibre_bin_dir"), required=False)
    if not calibredb:
        ui.warn("Calibre's tools aren't installed, so %d books stay in Downloads" % len(books))
        return [], []
    if not apply:
        for b in books:
            ui.kv(b.name, "→ Calibre library")
        return [], []
    added, dupes = [], []
    conts = mo.containers_using(lib, mc.cfg("books", "pause_containers", "auto")) if mo.docker_ok() else []
    with mo.Paused(conts):
        for b in books:
            r = mc.run([calibredb, "add", "--library-path", str(lib), str(b)], timeout=300)
            text = r.stdout + r.stderr
            if r.returncode != 0:
                ui.warn("Calibre couldn't add %s: %s" % (b.name, text.strip()[-200:]))
                continue
            if re.search(r"(?i)already exist|not added", text) and not re.search(r"(?i)Added book ids", text):
                mc.trash(b)
                dupes.append(str(b))
                ui.ok(mc.trash_words("%s is in the library already; the download went to %TRASH%") % b.name)
                continue
            mc.trash(b)
            added.append(str(b))
            ui.ok("Added %s to Calibre" % b.name)
    return added, dupes
