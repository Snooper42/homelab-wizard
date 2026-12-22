"""New books, handed to Calibre-Web Automated: a copy goes in its folder (calibre-web-ingest), where it
adds the book, converts it and repairs it for Kindle. The download stays where it is until the book is in
the library, and only then goes to the Trash: Calibre-Web takes away what is put in its folder, so the
only copy never goes there. Off, or busy: the book waits. Couldn't add it: Needs a look says so."""
import hashlib
import re
import shutil
import sqlite3
import time
import uuid
import xml.etree.ElementTree as ET
import zipfile
from pathlib import Path

import media_common as mc
from books_calibre import find_bin, parse_opf
from books_review import file_metadata
from books_words import nk

ui = mc.ui
# Nobody's name: a book here is mailed to no one (internal/library/sendbook.go has the same).
FOLDER = "_library"
UPLOADING = ".uploading"  # Calibre-Web leaves such a file alone until it is renamed
ADDING = "waiting (Calibre-Web is adding it)"  # said by note_waiting only once it is WAITING
WAITING = "Calibre-Web hasn't taken it yet. Is it running?"
PATIENCE = 30 * 60  # seconds before that is worth a look
FAILED = "Calibre-Web couldn't add it."
UNSEEN = "Calibre-Web took it, but it isn't in the library."
SETTLE = 120  # seconds for the library to list a book after its file is taken


def ingest():
    """Calibre-Web's folder for new books, or None where it has none: then Calibre's own tools add them."""
    p = mc.expand(mc.cfg("books", "ingest"))
    return p if p and p.is_dir() else None


def fingerprint(p):
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
    return h.hexdigest()


def named(book):
    """(title, author) a book file says it has; its file name for a title when it says nothing."""
    if book.suffix.lower() == ".epub":
        try:
            with zipfile.ZipFile(book) as z:
                box = ET.fromstring(z.read("META-INF/container.xml"))
                opf = next(e.get("full-path") for e in box.iter() if e.tag.split("}")[-1] == "rootfile")
                text = z.read(opf).decode("utf-8", "replace")
            title = (parse_opf(text) or {}).get("title")
            who = [e.text.strip() for e in ET.fromstring(text[text.find("<"):].encode()).iter()
                   if e.tag.split("}")[-1] == "creator" and e.text]
            if title:
                return title, " & ".join(who)
        except (KeyError, StopIteration, ValueError, OSError, ET.ParseError, zipfile.BadZipFile, RuntimeError):
            pass
    tool = find_bin("ebook-meta", mc.cfg("books", "calibre_bin_dir"), required=False)
    return (tool and file_metadata(tool, str(book))) or (book.stem, "")


def rows(lib, after=0):
    """[(id, title, authors)] in the library added after an id, read without writing a thing."""
    con = sqlite3.connect((lib / "metadata.db").resolve().as_uri() + "?mode=ro", uri=True, timeout=10)
    try:
        return con.execute(
            "SELECT b.id, b.title, COALESCE((SELECT GROUP_CONCAT(REPLACE(a.name, '|', ','), ' & ') FROM books_authors_link l "
            "JOIN authors a ON a.id = l.author WHERE l.book = b.id), '') FROM books b WHERE b.id > ? ORDER BY b.id", (after,)).fetchall()
    finally:
        con.close()


def people(authors):
    return sorted(nk(a) for a in re.split(r"\s*[&;]\s*", authors or "") if nk(a))


def same(row, title, authors):
    return nk(row[1]) == nk(title) and people(row[2]) == people(authors)


def hand(book, folder, lib):
    """A copy in Calibre-Web's folder, whole before it gets a book's name. What to look for afterwards."""
    title, authors = named(book)
    known = rows(lib)
    if authors and any(same(r, title, authors) for r in known):
        return None
    mark = fingerprint(book)
    to = folder / FOLDER
    to.mkdir(exist_ok=True)
    part = to / (uuid.uuid4().hex + UPLOADING)
    shutil.copyfile(str(book), str(part))
    if fingerprint(part) != mark:
        raise OSError("the copy doesn't match")  # the part stays, and Calibre-Web leaves it alone
    final = mc.unique_path(to / book.name)
    part.rename(final)
    return {"file": final.name, "sum": mark, "at": time.time(), "after": max((r[0] for r in known), default=0),
            "title": title, "authors": authors}


def state(given, folder, lib):
    """("waiting" | "failed" | "unseen" | "added", the library's row for it)"""
    if (folder / FOLDER / given["file"]).exists():
        # It gave up, and couldn't clear its folder: still a failure.
        return ("failed" if gave_up(given) else "waiting"), None
    if gave_up(given):
        return "failed", None
    new = rows(lib, given["after"])
    mine = [r for r in new if nk(r[1]) == nk(given["title"])]
    if len(mine) == 1 or (not mine and len(new) == 1):
        return "added", (mine or new)[0]
    if new:
        return "added", None  # among several: in the library, but not known which, so there's no Undo
    given.setdefault("gone", time.time())
    return ("waiting" if time.time() - given["gone"] < SETTLE else "unseen"), None


def gave_up(given):
    failed = mc.expand(mc.cfg("books", "ingest_failed"))
    if not failed or not failed.is_dir():
        return False
    stem = Path(given["file"]).stem
    return any(stem in p.name and p.stat().st_mtime >= given["at"] - 1 for p in failed.iterdir())


def give(books, folder, lib, tried, waiting, note_why, save, home=None):
    """Each book one step on: handed over, still waiting, or in the library (its download to the Trash, with
    Undo). home is the zip they came out of. (added, already there), as paths."""
    added, dupes = [], []
    handed = tried.setdefault("handed", {})
    for b in books:
        key, shown = str(b), home or b
        if left_alone(tried, b):
            continue
        given = handed.get(key)
        try:
            if given and fingerprint(b) != given["sum"]:
                given = None  # another file of that name now
            if not given:
                given = hand(b, folder, lib)
                if given is None:
                    mc.trash(b)
                    dupes.append(key)
                    ui.ok(mc.trash_words("%s is in the library already; the download went to %TRASH%") % b.name)
                    continue
                handed[key] = given
                save(tried)  # now: a sweep cut short must not hand it over twice
                ui.ok("Gave %s to Calibre-Web" % b.name)
            how, row = state(given, folder, lib)
        except (OSError, sqlite3.Error) as e:
            ui.warn("%s: %s" % (b.name, e))
            waiting.append({"path": str(shown), "why": "the library can't be read or written"})
            continue
        if how == "waiting":
            waiting.append({"path": str(shown), "why": ADDING if time.time() - given["at"] < PATIENCE else WAITING})
            continue
        del handed[key]
        if how != "added":
            tried.setdefault("failed", {})[str(shown)] = shown.stat().st_mtime
            note_why(tried, shown, "books", FAILED if how == "failed" else UNSEEN)
            ui.warn("%s: %s" % (b.name, FAILED if how == "failed" else UNSEEN))
            continue
        came = home.parent / b.name if home else b
        aside = mc.trash(b)
        added.append(key)
        title = row[1] if row else given["title"]
        ui.ok("Added %s to the library" % title)
        undo = bool(row and aside and mc.inside(came, mc.inbox_roots()))
        mc.note_filed({"id": uuid.uuid4().hex[:12], "kind": "books", "title": title, "where": "Books",
                       "did": ["added by Calibre-Web"], "from": str(came), "files": [], "undo": undo,
                       "book": {"id": row[0], "title": row[1], "aside": str(aside)} if undo else None})
    return added, dupes


def elsewhere(tried, folders):
    """What was dropped on Library from outside the watched folders and is still with Calibre-Web: no sweep would
    come past it again. A book gone for a week is forgotten."""
    handed = tried.get("handed") or {}
    for k in [k for k, g in handed.items() if not Path(k).exists() and time.time() - g["at"] > 7 * 86400]:
        del handed[k]
    return [Path(k) for k in handed if Path(k).exists() and not mc.inside(Path(k), folders)]


def left_alone(tried, b):
    """What failed, was put back by Undo, or was left: until it changes."""
    if str(b) in (tried.get("left") or {}):
        return True
    return any((tried.get(k) or {}).get(str(b)) == b.stat().st_mtime for k in ("failed", "kept"))


def take_back(entry):
    """Undo: the download out of the Trash to where it was, then the book out of the library, into Calibre's own
    trash. In that order, so there is always a copy. Where the download is now."""
    import books_organizer as bo
    book, src = entry["book"], Path(entry["from"])
    at = Path(book.get("aside") or "")
    if not mc.inside(src, mc.inbox_roots()) or not mc.trashed_from(src, at):
        mc.die("%s can't be put back from here: it isn't from an inbox folder" % entry["title"])
    if not at.is_file():
        mc.die(mc.trash_words("%s isn't in %TRASH% any more, so it stays in the library") % entry["title"])
    lib = mc.expand(mc.cfg("books", "library"))
    if not any(r[0] == book["id"] and r[1] == book["title"] for r in rows(lib, book["id"] - 1)):
        mc.die("%s was changed or removed in the library since: nothing to put back" % entry["title"])
    calibredb = bo.find_bin("calibredb", mc.cfg("books", "calibre_bin_dir"))
    dest = mc.unique_path(src)
    dest.parent.mkdir(parents=True, exist_ok=True)
    mc.move_file(at, dest)
    info = at.parent.parent / "info" / (at.name + ".trashinfo")
    if at.parent.name == "files" and info.is_file():
        info.unlink()
    conts = mc.mo.containers_using(lib, mc.cfg("books", "pause_containers", "auto")) if mc.mo.docker_ok() else []
    with mc.mo.Paused(conts):
        r = mc.run([calibredb, "remove", "--library-path", str(lib), str(book["id"])], timeout=300)
    if r.returncode != 0:
        ui.warn("The download is back, but Calibre couldn't take %s out of the library: %s" % (entry["title"], (r.stdout + r.stderr).strip()[-200:]))
    return dest
