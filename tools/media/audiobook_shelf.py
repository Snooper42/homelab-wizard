"""Audiobookshelf filled in by Library: a picture for each author, one spelling for each narrator, each book in its series
(audiobook_series.py), and a collection for each author and genre with enough books.

    audiobook_organizer.py shelf                                          looks, changing nothing
    audiobook_organizer.py shelf pictures|narrators|series|collections [id ...] --apply    sets that part right
    audiobook_organizer.py shelf-undo <run>                               puts back what that run did

Its API as read from its code at master (Dec 24, 2026):
  GET    /api/libraries/{id}/authors         every author; imagePath where there's a picture
  GET    /api/search/authors?q=              its finder's (Audnexus) nearest author: name, asin, image
  POST   /api/authors/{id}/match             with the asin, that very author's picture and description
  PATCH  /api/authors/{id}                   asin, description
  DELETE /api/authors/{id}/image
  GET    /api/collections                    every collection, with its books (their item ids)
  POST   /api/collections                    libraryId, name, books (item ids; at least one)
  POST   /api/collections/{id}/batch/add     books; one in it already is passed over
  POST   /api/collections/{id}/batch/remove  books
  DELETE /api/collections/{id}
  PATCH  /api/items/{id}/media               metadata.narrators, or metadata.series, every one of the book's

The finder takes a name three letters off, which is somebody else as often as not, so a picture is asked for only when
the name it found is the author's own. Two narrators a letter apart may be two people: only where Audible has the book
under the other spelling is one a slip of the other.

Only a collection Library made is ever changed: one of yours with the same name is left alone, and none is made beside
it. One you delete isn't made again, a book you take out isn't put back, and what you add stays. Series are
Audiobookshelf's own, so none is made for them. Never a book's file is touched."""
import copy
import os
import re
import time
import urllib.parse
import zlib
from collections import Counter

import audiobook_match as am
import audiobook_series
import media_common as mc

ui = mc.ui

STATE = "audiobook_shelf"
FRESH = {"made": {}, "dropped": [], "faces": {}, "spelt": {}, "series": {}, "said": {}, "runs": {}}
PARTS = ("narrators", "pictures", "series", "collections")   # in Fix all's order: its rows go down the list as they're looked at
ASK_AGAIN = 14 * 86400   # what the finder didn't know is asked for again after this
KEEP_RUNS = 20
ENOUGH = 3
MISSES = 3              # lookups in a row without an answer: the rest wait for the next look, each is up to a minute
MADE_BY = "Kept up by Homelab"
NOBODY = {"", "unknown", "unknown author", "unknown narrator", "various", "various authors", "various narrators"}
# Said of every audiobook, so not a genre of any.
NOT_GENRES = {"audiobook", "audiobooks", "audio book", "audio books", "unabridged", "abridged", "book", "books", "unknown", "other", "general"}
# Audible names those who helped as authors, with what they did: "David French - Translator" didn't write it.
HELPED = re.compile(r"(?i)\s[-\u2013\u2014]\s*(translat|narrat|introduc|foreword|afterword|preface|prologue|edit(or|ed)|illustrat|contribut|adapt|cover|notes)")


class Shelf(audiobook_series.Series):
    """Audiobookshelf as it stands, and what there is to set right in it."""

    def __init__(self, api, url):
        self.api, self.url, self.missed = api, url, 0
        self.st = dict(copy.deepcopy(FRESH), **mc.load_state(STATE, {}))
        try:
            found = [x for x in (api.call("GET", "/api/libraries") or {}).get("libraries") or [] if x.get("mediaType") == "book"]
            self.libs = [x["id"] for x in found]
            # The Audible store each library is matched from: an ASIN is one store's.
            self.store = {x["id"]: x["provider"] if str(x.get("provider") or "").startswith("audible") else am.PROVIDER for x in found}
            there = (api.call("GET", "/api/collections") or {}).get("collections")
            if there is None:
                raise RuntimeError("it didn't say which collections it has")
            self.there = {c["id"]: c for c in there if c.get("id")}
            self.books = {lib: self.read_books(lib) for lib in self.libs}
            self.authors = [a for lib in self.libs for a in (api.call("GET", "/api/libraries/%s/authors" % lib) or {}).get("authors") or []
                            if a.get("id") and am.plain(a.get("name")) not in NOBODY]
        except RuntimeError as e:
            raise am.down(url, e)

    def save(self):
        mc.save_state(STATE, self.st)

    def read_books(self, lib):
        """A library's books in the order a collection lists them."""
        out, page = [], 0
        while True:
            r = self.api.call("GET", "/api/libraries/%s/items?limit=%d&page=%d" % (lib, am.PAGE, page)) or {}
            got = r.get("results") or []
            for it in got:
                if not it.get("id") or it.get("isMissing"):
                    continue
                m = (it.get("media") or {}).get("metadata") or {}
                if "authors" not in m or "narrators" not in m:
                    # A page has a book's people as one line, so "King, Jr." and two of them look alike: the book itself tells.
                    if "," in "%s%s" % (m.get("authorName") or "", m.get("narratorName") or ""):
                        m = (self.api.item(it["id"]).get("media") or {}).get("metadata") or {}
                    else:
                        m = dict(m, authors=[{"name": m.get("authorName")}], narrators=[m.get("narratorName")])
                series = m.get("series")
                if series is None and not m.get("seriesName"):
                    series = []
                year = re.search(r"\d{4}", str(m.get("publishedYear") or ""))
                out.append({"id": it["id"], "title": m.get("title") or "", "year": int(year.group()) if year else 9999,
                            "author": [a["name"] for a in m.get("authors") or [] if am.plain(a.get("name")) not in NOBODY and not HELPED.search(a["name"])],
                            "asin": str(m.get("asin") or "").strip().upper(), "publisher": m.get("publisher") or "",
                            "in": None if series is None else [[s["name"], s.get("sequence") or ""] for s in series if s.get("name")],
                            "narrator": [n for n in m.get("narrators") or [] if n],
                            "genre": [g for g in m.get("genres") or [] if isinstance(g, str) and am.plain(g) not in NOT_GENRES]})
            if len(got) < am.PAGE:
                return sorted(out, key=lambda b: (b["year"], am.plain(b["title"])))
            page += 1

    # What there is to do: each row has an id, which stays the same until it's done.

    def pictures(self):
        """The authors without a picture that the finder has one of, by their very name."""
        bare = [a for a in self.authors if not a.get("imagePath")]
        faces = self.st["faces"] = {a["id"]: self.st["faces"][a["id"]] for a in bare if a["id"] in self.st["faces"]}
        with ui.progress(len(bare), "Author pictures") as bar:
            for a in bare:
                known = faces.get(a["id"])
                if not known or known["name"] != a["name"] or not known["asin"] and time.time() - known["at"] > ASK_AGAIN:
                    try:
                        got = self.api.call("GET", "/api/search/authors?" + urllib.parse.urlencode({"q": a["name"]}), timeout=120)
                    except RuntimeError as e:
                        ui.warn("%s: %s" % (a["name"], e))   # asked for again at the next look
                        bar.update(note=a["name"])
                        continue
                    his = isinstance(got, dict) and am.plain(got.get("name")) == am.plain(a["name"]) and got.get("image")
                    faces[a["id"]] = {"name": a["name"], "asin": got.get("asin") if his else None, "at": time.time()}
                    self.save()
                bar.update(note=a["name"])
        return [{"id": a["id"], "name": a["name"], "asin": faces[a["id"]]["asin"]} for a in bare if faces.get(a["id"], {}).get("asin")]

    def narrators(self):
        """The narrators under two spellings: which is the slip, and which is the name."""
        count, by = Counter(), {}
        for lib in self.libs:
            for b in self.books[lib]:
                for n in b["narrator"]:
                    count[n] += 1
                    by.setdefault(n, []).append(b)
        names, out = sorted(count, key=lambda n: (-count[n], n)), {}
        plain = {n: am.plain(n) for n in names}
        pairs = [(a, b) for i, a in enumerate(names) for b in names[i + 1:]
                 if plain[a] and plain[a] == plain[b] or near(plain[a], plain[b])]
        with ui.progress(len(pairs), "Narrator names") as bar:
            for a, b in pairs:
                if a not in out and b not in out:
                    if plain[a] == plain[b] or self.audible_says(by[b], b, a):
                        out[b] = a
                    elif self.audible_says(by[a], a, b):
                        out[a] = b
                bar.update(note=a)
        # A name another was to become can be a slip itself, and that one's too: all go to the one that stays.
        for slip in out:
            seen = {slip}
            while out[slip] in out and out[slip] not in seen:
                seen.add(out[slip])
                out[slip] = out[out[slip]]
        return [{"id": slip, "name": name} for slip, name in sorted(out.items()) if slip != name]

    def ask(self, *what):
        """Audiobookshelf's finder; once it has given no answer a few times in a row, it isn't waited for again."""
        if self.missed >= MISSES:
            raise RuntimeError("its lookups aren't answering")
        try:
            found = self.api.find(*what)
        except RuntimeError:
            self.missed += 1
            raise
        self.missed = 0
        return found

    def audible_says(self, books, slip, name):
        """Whether Audible has one of these books read by name, and none by slip."""
        key = "%s > %s" % (slip, name)
        known = self.st["spelt"].get(key)
        if known and (known["yes"] or time.time() - known["at"] < ASK_AGAIN):
            return known["yes"]
        yes = False
        for b in books[:3]:
            try:
                found = self.ask(b["title"], ", ".join(b["author"]))
            except RuntimeError as e:
                ui.warn("%s: %s" % (b["title"], e))
                return False
            read_by = {am.plain(n) for f in found if am.main_title(f.get("title")) == am.main_title(b["title"])
                       and am.surnames(str(f.get("author") or "").split(",")) & am.surnames(b["author"])
                       for n in str(f.get("narrator") or "").split(",")}
            if am.plain(slip) in read_by:
                yes = False
                break
            yes = yes or am.plain(name) in read_by
        self.st["spelt"][key] = {"yes": yes, "at": time.time()}
        self.save()
        return yes

    def wanted(self, lib):
        """What there is to collect, by key: the name most of its books have it under, and their ids."""
        out = {}
        for b in self.books[lib]:
            for kind in ("author", "genre"):
                for name in b[kind]:
                    same = am.plain(name) or name.strip().casefold()   # a name in another alphabet has no plain form
                    g = out.setdefault("%s:%s" % (kind, same), {"names": Counter(), "ids": []})
                    g["names"][name.strip()] += 1
                    if b["id"] not in g["ids"]:
                        g["ids"].append(b["id"])
        # Every book in it: the library again, not a genre.
        return {k: {"name": g["names"].most_common(1)[0][0], "ids": g["ids"]} for k, g in out.items()
                if not (k.startswith("genre:") and len(g["ids"]) == len(self.books[lib]))}

    def collections(self):
        """The collections to make, and those of Library's with books come or gone."""
        out = []
        for cid, m in list(self.st["made"].items()):
            if cid not in self.there and m["lib"] in self.libs:
                del self.st["made"][cid]   # you deleted it: not made again
                self.st["dropped"].append([m["lib"], m["key"]])
        self.save()
        for lib in self.libs:
            want = self.wanted(lib)
            ours = {m["key"]: cid for cid, m in self.st["made"].items() if m["lib"] == lib}
            taken = {same_name(c.get("name")) for c in self.there.values() if c.get("libraryId") == lib}
            for key, g in sorted(want.items()):
                if key not in ours and len(g["ids"]) >= ENOUGH and [lib, key] not in self.st["dropped"] and same_name(g["name"]) not in taken:
                    taken.add(same_name(g["name"]))
                    out.append({"id": "%s/%s" % (lib, key), "name": g["name"], "lib": lib, "key": key, "add": g["ids"], "remove": []})
            for key, cid in sorted(ours.items()):
                m, ids = self.st["made"][cid], want.get(key, {}).get("ids", [])
                has = inside(self.there[cid])
                add = [i for i in ids if i not in has and i not in m["given"]]
                here = {b["id"] for b in self.books[lib]}
                remove = [i for i in has if i in m["given"] and i not in ids and i in here]
                if add or remove:
                    mark = zlib.crc32(" ".join(sorted(add) + ["-"] + sorted(remove)).encode())
                    out.append({"id": "%s/%s+%08x" % (lib, key, mark), "name": m["name"], "lib": lib, "key": key, "cid": cid, "add": add, "remove": remove})
        return out

    # Setting it right, one row at a time; each says what puts it back.

    def do_pictures(self, r):
        before = next(a for a in self.authors if a["id"] == r["id"])
        got = (self.api.call("POST", "/api/authors/%s/match" % r["id"], {"asin": r["asin"]}, timeout=120) or {}).get("author") or {}
        if not got.get("imagePath"):
            self.st["faces"][r["id"]].update(asin=None, at=time.time())
            raise RuntimeError("its picture didn't come")
        before["imagePath"] = got["imagePath"]
        return {"author": r["id"], "asin": before.get("asin"), "description": before.get("description")}

    def do_narrators(self, r):
        back = []
        for lib in self.libs:
            for b in self.books[lib]:
                if r["id"] not in b["narrator"]:
                    continue
                was = list(b["narrator"])
                now = list(dict.fromkeys(r["name"] if n == r["id"] else n for n in was))
                self.api.call("PATCH", "/api/items/%s/media" % b["id"], {"metadata": {"narrators": now}})
                b["narrator"] = now
                back.append({"item": b["id"], "was": was, "now": now})
                self.undo_with({"narrators": [back[-1]]})
        return None

    def do_collections(self, r):
        cid = r.get("cid")
        if not cid:
            c = self.api.call("POST", "/api/collections", {"libraryId": r["lib"], "name": r["name"], "description": MADE_BY, "books": r["add"]}) or {}
            if not c.get("id"):
                raise RuntimeError("Audiobookshelf didn't make it")
            self.st["made"][c["id"]] = {"lib": r["lib"], "key": r["key"], "name": r["name"], "given": list(r["add"])}
            self.there[c["id"]] = {"id": c["id"], "libraryId": r["lib"], "name": r["name"], "books": [{"id": i} for i in r["add"]]}
            return {"made": c["id"]}
        m, c = self.st["made"][cid], self.there[cid]
        for way, ids in (("add", r["add"]), ("remove", r["remove"])):
            if ids:
                self.api.call("POST", "/api/collections/%s/batch/%s" % (cid, way), {"books": ids})
                has = [i for i in inside(c) if i not in ids] + (ids if way == "add" else [])
                c["books"] = [{"id": i} for i in has]
                m["given"] = [i for i in m["given"] if i not in ids] + (ids if way == "add" else [])
                self.undo_with({"collections": [{"id": cid, way: ids}]})
        return None

    def undo_with(self, back):
        run = self.st["runs"].setdefault(os.environ.get("HOMELAB_MEDIA_RUN") or "terminal", {})
        for k, v in back.items():
            run.setdefault(k, []).extend(v)
        self.st["runs"] = dict(list(self.st["runs"].items())[-KEEP_RUNS:])
        self.save()


def inside(c):
    return [b["id"] for b in c.get("books") or [] if b.get("id")]


def same_name(s):
    return am.plain(s) or str(s or "").strip().casefold()


def near(a, b):
    """Two plain names a letter apart (one more, one less, or one other), the first name the same and the rest long enough
    for a slip to be likelier than another person."""
    if a == b or a.split(" ")[0] != b.split(" ")[0] or min(len(a), len(b)) < 10 or abs(len(a) - len(b)) > 1:
        return False
    i = 0
    while i < min(len(a), len(b)) and a[i] == b[i]:
        i += 1
    return a[i + 1:] == b[i + 1:] or a[i:] == b[i + 1:] or a[i + 1:] == b[i:]


def begin(action):
    api, url = am.setup()
    if api:
        return Shelf(api, url)
    ui.say("Audiobookshelf isn't set up here, or has no API key (AUDIOBOOKSHELF_API_KEY).")
    ui.result(action=action, ok=True, media="audiobooks", skipped=True, counts={}, rows={})


def shelf(args, apply=False):
    part, only = (args[0], args[1:]) if args else (None, [])
    if args and part not in PARTS:
        mc.die("Which part?", "audiobook_organizer.py shelf [pictures|narrators|series|collections --apply]")
    s = begin("shelf")
    if not s:
        return
    done, stuck, stopped = 0, [], False
    if part and apply:
        rows = [r for r in getattr(s, part)() if not only or r["id"] in only]
        with ui.progress(len(rows), part.capitalize()) as bar:
            for r in rows:
                if stopped:
                    break
                try:
                    back = getattr(s, "do_" + part)(r)
                    if back:
                        s.undo_with({part: [back]})
                    done += 1
                except RuntimeError as e:
                    stuck.append({"id": r["id"], "name": r["name"], "why": str(e)})
                    ui.warn("%s: %s" % (r["name"], e))
                except KeyboardInterrupt:
                    stopped = True   # what's done is told, and its Undo stays
                bar.update(note=r["name"])
        s.save()
        if stuck and not done and all("answered 403" in x["why"] for x in stuck):
            raise mc.Expected("Audiobookshelf didn't take it: its API key may belong to someone who can't make changes there.")
    # What's left, as every look says it.
    left = {p: getattr(s, p)() for p in PARTS}
    s.save()
    for p in PARTS:
        ui.kv(p.capitalize(), mc.fmt_n(len(left[p])))
    ui.result(action="shelf", ok=True, media="audiobooks", applied=bool(part and apply), part=part or "", done=done, failed=len(stuck), stuck=stuck, stopped=stopped,
              counts={p: len(left[p]) for p in PARTS}, rows={p: [dict({"id": r["id"], "name": r["name"]}, **r.get("words", {})) for r in left[p]] for p in PARTS})


def shelf_undo(args):
    if len(args) != 1:
        mc.die("Which run?", "audiobook_organizer.py shelf-undo <run>")
    api, url = am.setup()
    st = dict(copy.deepcopy(FRESH), **mc.load_state(STATE, {}))
    back = st["runs"].get(args[0])
    if not api or not back:
        raise mc.Expected("There is nothing to put back.")
    try:
        api.libraries()
    except RuntimeError as e:
        raise am.down(url, e)
    restored, failed = 0, 0
    for part in PARTS:
        left = []
        for r in reversed(back.get(part) or []):
            try:
                restored += UNDO[part](api, st, r)
            except RuntimeError as e:
                if re.search(r"answered 404$", str(e)):
                    continue   # it's gone since: nothing to put back
                failed += 1
                left.insert(0, r)
                ui.warn(str(e))
        back[part] = left
        mc.save_state(STATE, st)
    if not failed:
        del st["runs"][args[0]]
    mc.save_state(STATE, st)
    if failed and not restored:
        raise mc.Expected("Audiobookshelf didn't take it back: its API key may belong to someone who can't make changes there.")
    ui.result(action="shelf-undo", ok=not failed, media="audiobooks", restored=restored, failed=failed)


def undo_picture(api, st, r):
    now = api.call("GET", "/api/authors/%s" % r["author"]) or {}
    if now.get("imagePath"):
        api.call("DELETE", "/api/authors/%s/image" % r["author"])
    api.call("PATCH", "/api/authors/%s" % r["author"], {"asin": r["asin"], "description": r["description"]})
    return 1


def undo_narrators(api, st, r):
    now = ((api.item(r["item"]).get("media") or {}).get("metadata") or {}).get("narrators")
    if now != r["now"]:
        return 0   # changed since, by you: yours stays
    api.call("PATCH", "/api/items/%s/media" % r["item"], {"metadata": {"narrators": r["was"]}})
    return 1


def undo_collection(api, st, r):
    if "made" in r:
        m = st["made"].get(r["made"])
        has = inside(api.call("GET", "/api/collections/%s" % r["made"]) or {})
        if not m or [i for i in has if i not in m["given"]]:
            st["made"].pop(r["made"], None)
            return 0   # you put a book of your own in it: it's yours now
        api.call("DELETE", "/api/collections/%s" % r["made"])
        del st["made"][r["made"]]
        return 1
    m = st["made"].get(r["id"])
    if not m:
        return 0
    if r.get("add"):
        api.call("POST", "/api/collections/%s/batch/remove" % r["id"], {"books": r["add"]})
        m["given"] = [i for i in m["given"] if i not in r["add"]]
    if r.get("remove"):
        api.call("POST", "/api/collections/%s/batch/add" % r["id"], {"books": r["remove"]})
        m["given"] += [i for i in r["remove"] if i not in m["given"]]
    return 1


UNDO = {"pictures": undo_picture, "narrators": undo_narrators, "series": audiobook_series.undo_series, "collections": undo_collection}
