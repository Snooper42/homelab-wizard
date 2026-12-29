"""The series each audiobook is in, set right in Audiobookshelf: a part of its shelf (audiobook_shelf.py).

    PATCH /api/items/{id}/media   metadata.series, every one of the book's: a name new to it is made, an empty one goes

Audible has the series of each recording by its ASIN, so Audiobookshelf's own finder is asked for that very one: a
full-cast edition keeps its own series. Hardcover, with its key, is asked only where Audible has none or says something
else than the book does. An edition's word, a genre or a publisher's line is no series.

What is left alone: a series that changed since the last look by neither Library nor its match (yours), one the two
sources disagree on, and a number the finder has only by the title."""
import re
import time
from collections import Counter

import audiobook_match as am
import books_hardcover
import media_common as mc

ui = mc.ui

KNOW = 60 * 86400      # what Audible said is asked for again after this
ASK_AGAIN = 3 * 86400  # and what it had no answer to, after this
LOOKS = 5              # how far what one change leads to is followed

# A name made of these words alone is about the recording or the kind of book.
EDITION = set("""abridged unabridged audio audiobook audiobooks audible original originals exclusive dramatized dramatised
    dramatization adaptation full cast fullcast graphicaudio graphic production productions recording recordings remastered
    edition editions special deluxe anniversary collector collectors illustrated definitive complete enhanced classic
    classics novel novels book books fiction nonfiction non bestseller bestsellers bestselling standalone unknown none""".split())
GENRE = set("""fantasy epic science sci fi scifi thriller thrillers mystery mysteries crime detective horror romance romantic
    suspense adventure historical history biography memoir memoirs humor humour comedy western westerns dystopian paranormal
    urban contemporary literary literature young adult teen children childrens kids litrpg action military space opera
    self help business""".split())
SMALL = {"the", "a", "an", "and", "of", "s", "series", "collection"}
LINES = {"penguin classics", "penguin modern classics", "macmillan collector s library", "sf masterworks", "fantasy masterworks",
         "vintage classics", "oxford world s classics", "naxos audiobooks", "bbc radio", "bbc audio", "the great courses", "great courses",
         "blackstone audio", "recorded books", "brilliance audio", "podium audio", "tantor audio", "harperaudio", "macmillan audio",
         "random house audio", "penguin audio", "hachette audio", "simon schuster audio"}
TAIL = re.compile(r"(?i)[\s,:-]*(\(\s*(book )?series\s*\)|\b(book )?series)\s*$")


def tidy(name):
    """A series' name without the word "Series" at its end."""
    name = re.sub(r"\s+", " ", str(name or "")).strip()
    short = TAIL.sub("", name).strip()
    return short if am.plain(short) not in ("", "the", "a", "an") else name


def key(name):
    """What two spellings of one series have in common. An edition in brackets is part of it."""
    return re.sub(r"^(the|a|an) ", "", am.plain(tidy(name))) or tidy(name).casefold()


def no_series(name, book):
    """Whether it names an edition, a kind of book or a publisher's line, and no series."""
    p = am.plain(name)
    if not p:
        return False   # another alphabet: not for these words to say
    words = [w for w in p.split() if w not in SMALL]
    if not words or p in LINES or all(w in EDITION for w in words):
        return True
    if all(w in GENRE or w in EDITION for w in words):
        return True
    return key(name) in {am.plain(book["publisher"])} | {am.plain(a) for a in book["author"]}


def number(seq):
    """A place in a series as it compares: "01" is "1", "2.0" is "2"."""
    seq = str(seq or "").strip()
    return re.sub(r"\.0+$", "", re.sub(r"^0+(?=\d)", "", seq)) if re.fullmatch(r"\d+(\.\d+)?", seq) else seq


def numbered(seq):
    return bool(re.fullmatch(r"\d+(\.\d+)?", str(seq or "")))


def same(a, b):
    """Whether Audiobookshelf would call two lists of series the same: it tells no capitals apart."""
    flat = [sorted((n.casefold(), number(s)) for n, s in x) for x in (a, b)]
    return flat[0] == flat[1]


def said(series):
    return ", ".join(n + (" #" + s if s else "") for n, s in series)


class Series:
    """What there is to set right in the series, mixed into Shelf."""

    def series_now(self):
        """Every book with the series it's in: a page has them as one line, so a book that has any is read by itself."""
        out = []
        for lib in self.libs:
            for b in self.books[lib]:
                if b.get("in") is None:
                    try:
                        m = (self.api.item(b["id"]).get("media") or {}).get("metadata") or {}
                    except RuntimeError as e:
                        ui.warn("%s: %s" % (b["title"], e))
                        continue
                    b["in"] = [[s["name"], s.get("sequence") or ""] for s in m.get("series") or [] if s.get("name")]
                out.append(dict(b, lib=lib))
        return out

    def yours(self, books):
        """The books whose series you set yourself: changed since the last look, by neither Library nor its match."""
        seen = self.st["series"]
        matched = mc.load_state(am.STATE, {}).get("matched") or {}
        mine = set()
        for b in books:
            was = seen.get(b["id"]) or {"in": b["in"], "at": time.time(), "yours": False}
            if not same(was["in"], b["in"]):
                was["yours"] = (matched.get(b["id"]) or {}).get("at", 0) <= was["at"]
            seen[b["id"]] = {"in": b["in"], "at": time.time(), "yours": was["yours"]}
            if was["yours"]:
                mine.add(b["id"])
        here = {b["id"] for lib in self.libs for b in self.books[lib]}
        for i in [i for i in seen if i not in here]:
            del seen[i]
        self.save()
        return mine

    def asked(self, b):
        """What Audible says of a book: {"in": its series, "sure": it's this very recording}, or None when it doesn't say."""
        k = "%s|%s|%s" % (b["asin"], am.plain(b["title"]), am.plain(" ".join(b["author"])))
        known = self.st["said"].get(k)
        if known and time.time() - known["at"] < (KNOW if known["in"] is not None else ASK_AGAIN):
            return known if known["in"] is not None else None
        got, sure = None, False
        names = ", ".join(b["author"])
        if b["asin"]:
            got = next((f for f in self.ask(b["asin"], names, self.store[b["lib"]]) if str(f.get("asin") or "").upper() == b["asin"]
                        and am.surnames(str(f.get("author") or "").split(",")) & am.surnames(b["author"])), None)
            sure = bool(got)
        elif b["title"] and b["author"]:
            read = {am.plain(n) for n in b["narrator"]}
            got = next((f for f in self.ask(b["title"], names, self.store[b["lib"]]) if not am.why_not(b["title"], b["author"], f)
                        and read & {am.plain(n) for n in str(f.get("narrator") or "").split(",")}), None)
        known = {"at": time.time(), "sure": sure,
                 "in": None if got is None else [[s["series"], str(s.get("sequence") or "")] for s in got.get("series") or [] if s.get("series")]}
        self.st["said"][k] = known
        return known if got is not None else None

    def hardcover(self, b):
        """The one series Hardcover has the book in, or None; without its key nothing is asked."""
        if not books_hardcover.key() or not b["title"] or not b["author"]:
            return None
        k = "hardcover|%s|%s" % (am.plain(b["title"]), am.plain(b["author"][0]))
        known = self.st["said"].get(k)
        if not known or time.time() - known["at"] > (KNOW if known["in"] else ASK_AGAIN):
            name, place = books_hardcover.series_of(books_hardcover.find(b["title"], " & ".join(b["author"])))
            known = {"at": time.time(), "sure": False, "in": [[name, "" if place is None else number(place)]] if name else []}
            if not books_hardcover.refused and not books_hardcover.missed[0]:   # no answer isn't "none"
                self.st["said"][k] = known
                self.save()   # a look cut short goes on from here
        got = [x for x in known["in"] if not no_series(x[0], b)]
        return got[0] if got else None

    def series(self):
        """The books whose series or number isn't right: what each is in, and what it goes in."""
        books = self.series_now()
        mine = self.yours(books)
        # Each book is asked of twice, Audible and then Hardcover, so each half counts for half: it's full when it's over.
        with ui.progress(len(books), "Audiobook series") as bar:
            for i, b in enumerate(books, 1):
                b["failed"] = False
                try:
                    got = None if b["id"] in mine else self.asked(b)
                except RuntimeError as e:
                    ui.warn("%s: %s" % (b["title"], e))   # asked for again at the next look
                    got, b["failed"] = None, True
                # One series said twice, under two spellings, is the first: with two numbers it would go from one to the other.
                b["said"] = None if got is None else list({key(x[0]): x for x in reversed(got["in"]) if not no_series(x[0], b)}.values())[::-1]
                b["sure"] = bool(got and got["sure"])
                self.save()
                bar.update(note=b["title"], done=i // 2)
            was = [b["in"] for b in books]
            for again in range(LOOKS):
                for b in books:
                    b["good"] = [x for x in b["in"] if b["id"] in mine or not no_series(x[0], b)]
                self.settle(books, mine, None if again else bar)
                self.one_name(books, mine)
                if all(same(b["in"], b["to"]) for b in books):
                    break
                for b in books:   # one book put right can say more of another: looked at again as they'd be
                    b["in"] = b["to"]
            for b, x in zip(books, was):
                b["in"] = x
        return [{"id": b["id"], "name": b["title"], "was": b["in"], "to": b["to"], "lib": b["lib"],
                 "words": {"author": ", ".join(b["author"]), "was": said(b["in"]), "to": said(b["to"])}}
                for b in books if not same(b["in"], b["to"])]

    def settle(self, books, mine, bar):
        """What each book goes in, of what Audible said of them all and, where that doesn't settle it, Hardcover."""
        # Of a book's two series (a world, and the series in it), the one Audible most often names first.
        first, named = Counter(key(b["said"][0][0]) for b in books if b["said"]), Counter(key(x[0]) for b in books for x in b["said"] or [])
        votes = {k: first[k] / n for k, n in named.items()}
        taken, there = {}, {}
        for b in books:
            for x in b["said"] or b["good"]:
                if x[1]:
                    taken.setdefault((key(x[0]), number(x[1])), set()).add(b["id"])
            for x in b["good"]:
                there.setdefault((b["lib"], key(x[0])), set()).add(b["id"])
        for i, b in enumerate(books, 1):
            b["to"] = b["in"] if b["id"] in mine or b["failed"] else self.goes_in(b, votes, taken)
            # Its other series too, where other books here are in that one.
            if b["to"] and b["said"] and b["id"] not in mine and {key(n) for n, _ in b["to"]} & {key(n) for n, _ in b["said"]}:
                has = {key(n) for n, _ in b["to"]}
                b["to"] = b["to"] + [x for x in b["said"] if key(x[0]) not in has and there.get((b["lib"], key(x[0])), set()) - {b["id"]}]
            if bar:
                bar.update(note=b["title"], done=(len(books) + i) // 2)

    def goes_in(self, b, votes, taken):
        heard, good = b["said"], b["good"]
        if good:
            by = {key(n): s for n, s in heard or []}
            if not by:
                return good   # nobody says otherwise
            if any(key(n) in by for n, _ in good):
                return [[n, self.place(b, n, s, by[key(n)]) if key(n) in by else s] for n, s in good]
            other = self.hardcover(b)
            if other and key(other[0]) in by:
                return [x for x in heard if key(x[0]) == key(other[0])]
            return good   # two different answers: yours to say
        if heard:
            return [max(heard, key=lambda x: votes[key(x[0])])]
        other = self.hardcover(b)
        # Hardcover knows the book, not the recording: with that place taken, this is another recording of it.
        if other and not taken.get((key(other[0]), number(other[1])), set()) - {b["id"]}:
            return [other]
        if b["said"] is None and b["in"] and not any(x["in"] for x in self.st["said"].values()):
            return b["in"]   # nothing answers at all: not the time to take a book out of anything
        return []

    def place(self, b, name, has, theirs):
        """A book's number in a series it's in rightly: the one it has, unless Audible has another for this very recording."""
        if not theirs or number(theirs) == number(has):
            return has
        if not has:
            return theirs
        if not b["sure"] or not numbered(has):   # "1-3" is a set of three, which the finder cuts to "1"
            return has
        other = self.hardcover(b)
        if other and key(other[0]) == key(name) and number(other[1]) == number(has):
            return has
        return theirs

    def one_name(self, books, mine):
        """One name for a series in all of its books: yours where you gave it one, else the one most have. Two authors'
        series with one name stay as they are."""
        groups = []
        for b in books:
            for x in b["to"]:
                who, near = am.surnames(b["author"]), None
                for g in [g for g in groups if g["key"] == key(x[0]) and g["lib"] == b["lib"] and (g["who"] & who or not who)]:
                    if near is None:
                        near = g
                    else:
                        near["who"] |= g["who"]
                        near["of"] += g["of"]
                        groups.remove(g)
                if near is None:
                    near = {"key": key(x[0]), "lib": b["lib"], "who": set(), "of": []}
                    groups.append(near)
                near["who"] |= who
                near["of"].append((b, x))
        names = {}
        for g in groups:
            own = Counter(x[0] for b, x in g["of"] if b["id"] in mine)
            count = Counter(tidy(x[0]) for b, x in g["of"])
            g["name"] = own.most_common(1)[0][0] if own else min(count, key=lambda n: (-count[n], n))
            names.setdefault((g["lib"], g["name"].casefold()), []).append(g)
        for shared in names.values():
            for g in shared:
                for b, x in g["of"]:
                    if b["id"] in mine or no_series(x[0], b):   # one kept only until its book is answered for
                        continue
                    if len(shared) == 1:
                        b["to"] = [[g["name"], y[1]] if y is x else y for y in b["to"]]
                    elif not any(n.casefold() == x[0].casefold() for n, _ in b["in"]):
                        b["to"] = b["in"]
        for b in books:   # two spellings of one series on one book are one
            b["to"] = list({n.casefold(): [n, s] for n, s in reversed(b["to"])}.values())[::-1]

    def do_series(self, r):
        put(self.api, r["id"], r["to"])
        for b in self.books[r["lib"]]:
            if b["id"] == r["id"]:
                b["in"] = r["to"]
        self.st["series"][r["id"]] = {"in": r["to"], "at": time.time(), "yours": False}
        return {"item": r["id"], "was": r["was"], "now": r["to"]}


def put(api, iid, series):
    api.call("PATCH", "/api/items/%s/media" % iid, {"metadata": {"series": [{"name": n, "sequence": s or None} for n, s in series]}})


def undo_series(api, st, r):
    m = (api.item(r["item"]).get("media") or {}).get("metadata") or {}
    now = [[s["name"], s.get("sequence") or ""] for s in m.get("series") or [] if s.get("name")]
    if not same(now, r["now"]):
        return 0   # changed since, by you: yours stays
    put(api, r["item"], r["was"])
    st["series"][r["item"]] = {"in": r["was"], "at": time.time(), "yours": False}
    return 1
