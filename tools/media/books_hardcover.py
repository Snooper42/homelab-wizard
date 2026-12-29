"""A book's series and cover from Hardcover (hardcover.app), with the free key the homelab keeps (HARDCOVER_API_KEY,
from the environment, never on a command line or in what this prints). Without a key nothing is asked."""

import json
import os
import re
import threading
import time
import urllib.error
import urllib.request

from books_words import nk, same_book, series_key, strip_junk

URL = "https://api.hardcover.app/v1/graphql"
SEARCH = "query Find($q: String!) { search(query: $q, query_type: \"Book\", per_page: 10, page: 1) { results } }"
EVERY = 1.1  # Hardcover takes 60 questions a minute
TURN = threading.Lock()
last = [0.0]
SET = re.compile(r"\b(box(ed)? set|collection set|books? (set|collection|bundle)|omnibus)\b|\b\d+ books\b", re.I)
refused = []  # why it stopped answering: said once, and not asked again in this run
missed = [0]  # questions in a row that got no answer at all
MISSES = 2    # after so many it isn't asked again in this run: each waits half a minute


def key():
    k = re.sub(r"^Bearer\s+", "", (os.environ.get("HARDCOVER_API_KEY") or "").strip(), flags=re.I)
    return "" if k.startswith("__") else k


def ask(words):
    """The books Hardcover finds for the words, best first; none when it can't be asked."""
    body = json.dumps({"query": SEARCH, "variables": {"q": words}}).encode()
    for left in (1, 0):
        with TURN:
            if refused or not key():
                return []
            time.sleep(max(0.0, last[0] + EVERY - time.monotonic()))
            last[0] = time.monotonic()
            req = urllib.request.Request(URL, body, {"Content-Type": "application/json", "User-Agent": "homelab-wizard",
                                                     "Authorization": "Bearer " + key()})
            try:
                with urllib.request.urlopen(req, timeout=30) as r:
                    hits = json.loads(r.read())["data"]["search"]["results"]["hits"]
                missed[0] = 0
                return [h["document"] for h in hits]
            except urllib.error.HTTPError as e:
                if e.code in (401, 403):
                    refused.append("it refused the key")
                    return []
                if e.code >= 500:
                    return miss()
                if e.code != 429:
                    return []
                if not left:
                    refused.append("it is busy")  # not another wait for each book
                    return []
                time.sleep(20)
            except OSError:
                return miss()
            except (ValueError, KeyError, TypeError):
                return []
    return []


def miss():
    """No answer: once may be chance, and more than that is Hardcover or the internet down."""
    missed[0] += 1
    if missed[0] >= MISSES:
        refused.append("it isn't answering")
    return []


def by(doc, authors):
    """Whether it's by the book's first author: a last name both have."""
    first = (authors or "").split(" & ")[0]
    if not nk(first) or first.lower() == "unknown":
        return False
    return any(nk(a).split()[-1:] == nk(first).split()[-1:] for a in doc.get("author_names") or [])


def foreign(title):
    """Whether it has letters nk() drops (Cyrillic, Greek, kanji): another edition's title, not this book's."""
    return bool(re.search(r"[\u0370-\u1cff\u2c00-\ud7ff\uf900-\ufaff]", title))


def find(title, authors):
    """The book itself, by its title and author, or nothing: never the nearest one, nor a set it is in. Its other titles
    say nothing: "Dune" is one of God Emperor of Dune's."""
    name, found = strip_junk(title), []
    # With its author first; then by its title alone, which is how Hardcover finds Dune itself.
    for words in (" ".join([name, (authors or "").split(" & ")[0]]), name):
        new = [d for d in ask(words)
               if d.get("title") and by(d, authors) and not d.get("compilation") and not SET.search(d["title"])
               and foreign(d["title"]) == foreign(name)]
        for doc in new:
            if nk(doc["title"]) == nk(name):
                return doc
        found += new
    return next((d for d in found if same_book(d["title"], title)), None)


def at(series, place, authors):
    """The book at that place in that series by that author, for a title that is only "River Saga 12". Nothing when none
    is, or two different ones are."""
    names = {}
    for words in ("%s %s %s" % (series, place, (authors or "").split(" & ")[0]), "%s %s" % (series, (authors or "").split(" & ")[0]), series):
        for d in ask(words):
            name, n = series_of(d)
            if d.get("title") and name and n is not None and float(n) == float(place) and series_key(name) == series_key(series) \
                    and by(d, authors) and not d.get("compilation") and not SET.search(d["title"]) and not foreign(d["title"]):
                names.setdefault(nk(d["title"].split(":")[0]), d)
        if names:
            break
    return next(iter(names.values())) if len(names) == 1 else None


def series_of(doc):
    """(series, place in it) of a book Hardcover found; a collection such as "Best of 2020" is no series."""
    s = (doc or {}).get("featured_series") or {}
    name = ((s.get("series") or {}).get("name") or "").strip()
    if not name or s.get("collection"):
        return "", None
    return name, s.get("position")


def cover(doc, dest):
    """Writes the cover Hardcover has of it to dest; False when it has none."""
    url = ((doc or {}).get("image") or {}).get("url") or ""
    if not url.startswith("https://assets.hardcover.app/"):
        return False
    try:
        with urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": "homelab-wizard"}), timeout=60) as r:
            data = r.read(20 << 20)
        with open(dest, "wb") as f:
            f.write(data)
        return bool(data)
    except (OSError, ValueError):
        return False
