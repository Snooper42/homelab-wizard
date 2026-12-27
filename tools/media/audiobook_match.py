"""Audiobooks matched through Audiobookshelf: title, author, narrator, series, and a cover where there's none.

    audiobook_organizer.py match    each book Audiobookshelf holds, matched where the match is sure
    audiobook_organizer.py undo     the last match's books put back as they were

Audiobookshelf's own matching, its API as read from its code at 2.38.0 (Dec 10, 2026):
  GET  /api/libraries                       the libraries; mediaType "book" are the audiobooks
  GET  /api/libraries/{id}/items            a page of a library's items (limit, page)
  GET  /api/items/{id}?expanded=1           an item; media.metadata is what is kept for Undo
  GET  /api/search/books                    its finder (provider, title, author), the same Quick Match uses
  POST /api/items/{id}/match                Quick Match; with the asin it applies that very book
  PATCH /api/items/{id}/media               Undo: the kept metadata and tags back
  DELETE /api/items/{id}/cover              Undo: a cover the match added to a book that had none
  POST /api/libraries/{id}/scan             a rescan after

The book's metadata is kept before anything changes. A match is applied only when the finder's first
answer agrees with the book on title and author; anything else waits under Needs a look with why. A
book with an ASIN already was matched before and is left alone. Covers are added, never replaced, so
Undo can put back exactly what was there. Files are never touched. The key is AUDIOBOOKSHELF_API_KEY,
from the environment, never on a command line or in what this prints."""
import re
import time
import unicodedata
import urllib.parse

import media_common as mc

ui = mc.ui

STATE = "audiobook_match"
PROVIDER = "audible"
PAGE = 100
MAX_LOOK = 200          # books looked up a run: the finder asks Audible once or twice a book
KEEP_BATCHES = 20
STRING_KEYS = ("title", "subtitle", "publishedYear", "publishedDate", "publisher", "description", "isbn", "asin",
               "language")


class Shelf:
    def __init__(self, url, key):
        self.base, self.h = url.rstrip("/"), {"Authorization": "Bearer " + key}

    def call(self, method, path, body=None, timeout=30):
        return mc.http_json(method, self.base + path, body, self.h, timeout=timeout)

    def libraries(self):
        libs = (self.call("GET", "/api/libraries") or {}).get("libraries") or []
        return [lib["id"] for lib in libs if lib.get("mediaType") == "book"]

    def items(self, lib):
        out, page = [], 0
        while True:
            r = self.call("GET", "/api/libraries/%s/items?limit=%d&page=%d" % (lib, PAGE, page)) or {}
            got = r.get("results") or []
            out += [i["id"] for i in got if i.get("id")]
            if len(got) < PAGE:
                return out
            page += 1

    def item(self, iid):
        return self.call("GET", "/api/items/%s?expanded=1" % iid) or {}

    def find(self, title, author, provider=PROVIDER):
        """An ASIN as the title finds that very recording."""
        q = urllib.parse.urlencode({"provider": provider, "title": title, "author": author})
        r = self.call("GET", "/api/search/books?" + q, timeout=60)
        return r if isinstance(r, list) else []

    def match(self, iid, title, author, asin):
        return self.call("POST", "/api/items/%s/match" % iid, {
            "provider": PROVIDER, "title": title, "author": author, "asin": asin,
            "overrideDetails": True, "overrideCover": False}, timeout=120) or {}

    def put_back(self, iid, kept):
        self.call("PATCH", "/api/items/%s/media" % iid, {"metadata": kept["metadata"], "tags": kept["tags"]})
        if not kept["cover"]:
            try:
                self.call("DELETE", "/api/items/%s/cover" % iid)
            except RuntimeError:
                pass  # no cover to take away

    def rescan(self, libs):
        for lib in sorted(libs):
            try:
                self.call("POST", "/api/libraries/%s/scan" % lib)
            except RuntimeError as e:
                ui.warn("Audiobookshelf didn't start a rescan: %s" % e)


def kept_of(item):
    """What Undo puts back: the book's metadata as Audiobookshelf's PATCH takes it, its tags, and whether it had a cover."""
    media = item.get("media") or {}
    m = media.get("metadata") or {}
    meta = {k: m.get(k) if isinstance(m.get(k), str) else None for k in STRING_KEYS}
    meta["explicit"] = bool(m.get("explicit"))
    meta["abridged"] = bool(m.get("abridged"))
    meta["narrators"] = [n for n in (m.get("narrators") or []) if isinstance(n, str)]
    meta["genres"] = [g for g in (m.get("genres") or []) if isinstance(g, str)]
    meta["authors"] = [{"name": a.get("name")} for a in (m.get("authors") or []) if a.get("name")]
    meta["series"] = [{"name": s.get("name"), "sequence": s.get("sequence")} for s in (m.get("series") or []) if s.get("name")]
    return {"metadata": meta, "tags": [t for t in (media.get("tags") or []) if isinstance(t, str)],
            "cover": bool(media.get("coverPath"))}


def plain(s):
    s = unicodedata.normalize("NFKD", str(s or "")).encode("ascii", "ignore").decode().casefold()
    return re.sub(r"\s+", " ", re.sub(r"[^a-z0-9]+", " ", s)).strip()


def main_title(s):
    """A title as compared: without a subtitle, brackets, 'Unabridged', or a leading The, A or An."""
    s = re.sub(r"[\(\[\{][^\)\]\}]*[\)\]\}]", " ", str(s or ""))
    s = re.split(r"\s*[:—]\s*|\s+-\s+", s, maxsplit=1)[0]
    s = plain(re.sub(r"(?i)\b(un)?abridged\b", " ", s))
    return re.sub(r"^(the|a|an) ", "", s)


def surnames(names):
    out = set()
    for n in names:
        words = plain(n).split()
        if words:
            out.add(words[-1])
    return out


def why_not(title, authors, found):
    """None when the finder's first answer is the book (title and author agree), else why it waits."""
    if not found or not found.get("asin"):
        return "No match"
    if not main_title(title) or main_title(title) != main_title(found.get("title")):
        return "Title differs"
    if not authors:
        return "No author to check"
    theirs = [a.strip() for a in str(found.get("author") or "").split(",") if a.strip()]
    if not surnames(authors) & surnames(theirs):
        return "Author differs"
    return None


def author_names(kept):
    return [a["name"] for a in kept["metadata"]["authors"] if plain(a["name"]) not in ("", "unknown author", "unknown")]


def setup():
    conf = (mc.cfg("servers") or {}).get("audiobookshelf") or {}
    key = mc.secret("AUDIOBOOKSHELF_API_KEY")
    if not conf.get("url") or not key:
        return None, conf.get("url")
    return Shelf(conf["url"], key), conf["url"]


def down(url, e):
    return mc.Expected("Audiobookshelf isn't answering at %s (%s): start it from Home, then try again. Nothing was changed."
                       % (url, e))


def match():
    shelf, url = setup()
    if not shelf:
        ui.say("Audiobookshelf isn't set up here, or has no API key (AUDIOBOOKSHELF_API_KEY): nothing to match.")
        ui.result(action="match", ok=True, media="audiobooks", skipped=True, matched=0, needs=[])
        return
    st = mc.load_state(STATE, {"matched": {}, "needs": {}, "batches": []})
    try:
        libs = {lib: shelf.items(lib) for lib in shelf.libraries()}
    except RuntimeError as e:
        raise down(url, e)
    batch, touched, known, looked = [], set(), 0, 0
    needs = {}
    for lib, ids in libs.items():
        for iid in ids:
            if iid in st["matched"]:
                continue
            if looked >= MAX_LOOK:
                if iid in st["needs"]:
                    needs[iid] = st["needs"][iid]
                continue
            try:
                item = shelf.item(iid)
            except RuntimeError as e:
                ui.warn("Couldn't read a book: %s" % e)
                continue
            kept = kept_of(item)
            meta = kept["metadata"]
            if meta.get("asin"):
                known += 1
                continue
            looked += 1
            title, authors = meta.get("title") or "", author_names(kept)
            try:
                found = (shelf.find(title, ", ".join(authors)) or [None])[0] if title else None
            except RuntimeError as e:
                ui.warn("%s: the search failed (%s)" % (title or iid, e))
                continue
            why = why_not(title, authors, found)
            if why:
                needs[iid] = {"title": title or "Untitled", "author": ", ".join(authors), "why": why,
                              "found": " by ".join(x for x in ((found or {}).get("title"), (found or {}).get("author")) if x)}
                continue
            # Kept before anything changes: a run stopped mid-match still has what Undo needs.
            st["matched"][iid] = {"title": title, "lib": lib, "kept": kept, "at": time.time()}
            mc.save_state(STATE, st)
            try:
                r = shelf.match(iid, title, ", ".join(authors), found["asin"])
            except RuntimeError as e:
                r = {"warning": str(e)}
            if r.get("warning") or not r.get("updated"):
                del st["matched"][iid]
                if r.get("warning"):
                    needs[iid] = {"title": title, "author": ", ".join(authors), "why": "No match", "found": ""}
                mc.save_state(STATE, st)
                continue
            batch.append(iid)
            touched.add(lib)
            ui.say("Matched %s" % title)
    st["needs"] = needs
    if batch:
        st["batches"] = (st.get("batches") or [])[-(KEEP_BATCHES - 1):] + [batch]
    mc.save_state(STATE, st)
    shelf.rescan(touched)
    out = sorted(needs.values(), key=lambda n: plain(n["title"]))
    if not batch and not out:
        ui.say("Every book is matched already.")
    ui.result(action="match", ok=True, media="audiobooks", matched=len(batch), needs=out[:50], waiting=len(out),
              known=known, looked=looked)


def undo():
    shelf, url = setup()
    st = mc.load_state(STATE, {"matched": {}, "needs": {}, "batches": []})
    batches = st.get("batches") or []
    if not batches:
        ui.say("No match to undo.")
        ui.result(action="undo", ok=True, media="audiobooks", restored=0)
        return
    if not shelf:
        raise mc.Expected("Audiobookshelf isn't set up here, or has no API key (AUDIOBOOKSHELF_API_KEY): nothing was changed.")
    batch = batches[-1]
    if not mc.mo.config.confirm("Put back %d books as they were before the last match?" % len(batch)):
        ui.result(action="undo", ok=False, media="audiobooks", restored=0, stopped=True)
        return
    try:
        shelf.libraries()
    except RuntimeError as e:
        raise down(url, e)
    restored, left, touched = 0, [], set()
    for iid in batch:
        rec = st["matched"].get(iid)
        if not rec:
            continue
        try:
            shelf.put_back(iid, rec["kept"])
        except RuntimeError as e:
            ui.warn("%s: couldn't be put back (%s)" % (rec["title"], e))
            left.append(iid)
            continue
        del st["matched"][iid]
        touched.add(rec["lib"])
        restored += 1
    st["batches"] = batches[:-1] + ([left] if left else [])
    mc.save_state(STATE, st)
    shelf.rescan(touched)
    ui.ok("Put back %d books" % restored)
    ui.result(action="undo", ok=not left, media="audiobooks", restored=restored, failed=len(left))
