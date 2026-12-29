"""Reading Calibre: finding its tools, listing the books, and looking a book up online.
"""

import json
import os
import shutil
import subprocess
from pathlib import Path
import xml.etree.ElementTree as ET

import books_hardcover
from books_ui import die
from books_words import nameless, same_book, strip_junk


# ---------------------------------------------------------------- calibre I/O
def find_bin(name, override_dir=None, required=True):
    exe = name + (".exe" if os.name == "nt" else "")
    candidates = []
    if override_dir:
        candidates.append(Path(override_dir) / exe)
    w = shutil.which(name)
    if w:
        candidates.append(Path(w))
    candidates += [Path("/Applications/calibre.app/Contents/MacOS") / exe,
                   Path(r"C:\Program Files\Calibre2") / exe,
                   Path(r"C:\Program Files (x86)\Calibre2") / exe,
                   Path("/usr/bin") / exe, Path("/opt/calibre") / exe]
    for c in candidates:
        if c.exists():
            return str(c)
    if not required:
        return None
    die("Couldn't find Calibre's '%s' tool. Is Calibre installed?" % name)


def run(cmd, timeout=None):
    r = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout)
    if r.returncode != 0:
        err = (r.stderr or r.stdout).strip()
        if "Another calibre program" in err or "is running" in err:
            die("Calibre is open. Quit Calibre completely (Calibre menu → Quit), then run this again.",
                'Calibre running in a container? Add it to books → "pause_containers" in the settings.')
        raise RuntimeError(err[-800:])
    return r.stdout


def _list_books_basic(calibredb, lib):
    out = run([calibredb, "list", "--for-machine", "--library-path", lib,
               "--fields", "title,authors,tags,series,series_index,publisher"])
    books = json.loads(out)
    for b in books:
        if isinstance(b.get("authors"), list):
            b["authors"] = " & ".join(b["authors"])
        tags = b.get("tags") or []
        if isinstance(tags, str):
            tags = [t.strip() for t in tags.split(",") if t.strip()]
        b["tags"] = tags
    return books


def parse_opf(text):
    start = min([i for i in (text.find("<?xml"), text.find("<package")) if i >= 0], default=-1)
    if start < 0:
        return None
    root = ET.fromstring(text[start:])
    res = {"title": None, "publisher": None, "subjects": [], "series": None, "series_index": None}
    for el in root.iter():
        tag = el.tag.split("}")[-1]
        if tag == "title" and not res["title"]:
            res["title"] = (el.text or "").strip()
        elif tag == "publisher":
            res["publisher"] = (el.text or "").strip()
        elif tag == "subject" and el.text:
            res["subjects"].append(el.text.strip())
        elif tag == "meta":
            name = el.get("name") or ""
            if name == "calibre:series":
                res["series"] = el.get("content")
            elif name == "calibre:series_index":
                res["series_index"] = el.get("content")
    return res


# Calibre reads Amazon and Google Images through a whole browser of its own (Camoufox, close to 1 GB, which shows in the
# computer's own list of programs as several strangers). These two sources need none; Hardcover knows the series.
NO_BROWSER = ["--allowed-plugin", "Google", "--allowed-plugin", "Open Library"]


def fetch_online(fetch_bin, title, authors, series=""):
    """What the online sources say of a book, with its series from Hardcover when the book has none of its own.
    A title that is only a series and a number ("River Saga 12") is looked for by its place: "named" says so."""
    place = nameless(title)
    book = place and books_hardcover.at(*place, authors)
    if book:
        found = fetch_online(fetch_bin, book["title"], authors, "known") or {}
        if not found.get("title") or not same_book(found["title"], book["title"]):
            found = {}
        name, at = books_hardcover.series_of(book)
        return dict(found, title=book["title"], series=name, series_index=str(at), named=title)
    cmd = [fetch_bin, "--opf", "--timeout", "30"] + NO_BROWSER + ["--title", strip_junk(title)]
    if authors and authors.lower() != "unknown":
        cmd += ["--authors", authors.split(" & ")[0]]
    try:
        found = parse_opf(run(cmd, timeout=120))
    except Exception:
        found = None
    if series or (found or {}).get("series"):
        return found
    name, place = books_hardcover.series_of(books_hardcover.find(title, authors))
    if name:
        found = found or {"title": title}
        found["series"], found["series_index"] = name, "" if place is None else str(place)
    return found


def list_books_full(calibredb, lib):
    out = run([calibredb, "list", "--for-machine", "--library-path", lib, "--fields",
               "title,authors,tags,series,series_index,publisher,cover,identifiers,comments,formats,size"])
    books = json.loads(out)
    for b in books:
        if isinstance(b.get("authors"), list):
            b["authors"] = " & ".join(b["authors"])
        b["authors"] = b.get("authors") or ""
        tags = b.get("tags") or []
        b["tags"] = [t.strip() for t in tags.split(",") if t.strip()] if isinstance(tags, str) else list(tags)
        f = b.get("formats") or []
        b["formats"] = [f] if isinstance(f, str) else list(f)
    return books
