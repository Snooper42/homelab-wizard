"""Audiobookshelf filled in, against a stand-in that answers as its code does: pictures only for the very author, a
narrator's slip only where Audible says so, collections that never touch the owner's; each run's Undo puts back exactly
what it did."""
import copy
import json
import os
import sys
import threading
import unittest
import urllib.parse
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import media_common as mc  # noqa: E402
import audiobook_shelf as sh  # noqa: E402
from media_testbase import Base  # noqa: E402

KEY = "abs-test-key-91c2"


class Abs:
    """Its API: a page has a book's people as one line, the book itself has them apart."""

    def __init__(self):
        self.books, self.authors, self.cols, self.seen, self.refuse = {}, {}, {}, [], False
        self.finder = {"Stephen King": ("Stephen King", "B000AQ0842"), "Andy Weir": ("Andy Weer", "B00000WEER"),
                       "Lee Child": ("Lee Child", "B001H6NGFO")}
        self.audible, self.asked = {}, []
        self.n = 0

    def add(self, iid, title, authors, genres=(), narrators=(), year="2000", asin=None, publisher=None, series=()):
        self.books[iid] = {"asin": asin, "publisher": publisher, "series": [list(s) for s in series], "title": title, "authors": list(authors), "genres": list(genres), "narrators": list(narrators), "year": year}
        for a in authors:
            self.authors.setdefault(a, {"id": "a-" + a.replace(" ", "").lower(), "name": a, "asin": None, "description": None, "imagePath": None})

    def col(self, c):
        return dict(c, books=[{"id": i} for i in c["books"]])

    def answer(self, method, path, body):
        u = urllib.parse.urlparse(path)
        q = dict(urllib.parse.parse_qsl(u.query))
        p = u.path.split("/")[2:]
        if self.refuse and method != "GET":
            return 403
        if p == ["libraries"]:
            return {"libraries": [{"id": "L1", "mediaType": "book"}, {"id": "P1", "mediaType": "podcast"}]}
        if p == ["libraries", "L1", "items"]:
            return {"results": [{"id": i, "media": {"metadata": {
                "title": b["title"], "authorName": ", ".join(b["authors"]), "narratorName": ", ".join(b["narrators"]),
                "seriesName": ", ".join(n + (" #" + s if s else "") for n, s in b["series"]), "asin": b["asin"], "publisher": b["publisher"],
                "genres": b["genres"], "publishedYear": b["year"]}}} for i, b in self.books.items()]}
        if p == ["libraries", "L1", "authors"]:
            return {"authors": list(self.authors.values())}
        if p == ["search", "authors"]:
            got = self.finder.get(q["q"])
            return {"name": got[0], "asin": got[1], "image": "https://img/x.jpg"} if got else None
        if p == ["search", "books"]:
            self.asked.append((q["provider"], q["title"]))
            return self.audible.get(q["title"], [])
        if p[0] == "authors":
            a = next((a for a in self.authors.values() if a["id"] == p[1]), None)
            if not a:
                return 404
            if p[2:] == ["match"]:
                a.update(asin=body["asin"], imagePath="/metadata/authors/%s.jpg" % a["id"], description="A writer.")
                return {"updated": True, "author": a}
            if p[2:] == ["image"]:
                a["imagePath"] = None
            elif method == "PATCH":
                a.update(body)
            return a
        if p[0] == "items":
            b = self.books.get(p[1])
            if not b:
                return 404
            if method == "PATCH":
                assert list(body) == ["metadata"] and list(body["metadata"]) in (["narrators"], ["series"])
                if "series" in body["metadata"]:
                    # A name it has already, whatever its capitals, stays as it's written.
                    has = {n.casefold(): n for x in self.books.values() for n, _ in x["series"]}
                    b["series"] = [[has.get(s["name"].casefold(), s["name"]), s["sequence"]] for s in body["metadata"]["series"]]
                    return {"updated": True}
                b["narrators"] = body["metadata"]["narrators"]
                return {"updated": True}
            return {"id": p[1], "media": {"metadata": {"title": b["title"], "genres": b["genres"], "publishedYear": b["year"],
                                                       "authors": [{"name": a} for a in b["authors"]], "narrators": b["narrators"],
                                                       "series": [{"id": "s", "name": n, "sequence": s} for n, s in b["series"]]}}}
        if p == ["collections"]:
            if method == "GET":
                return {"collections": [self.col(c) for c in self.cols.values()]}
            assert body["books"] and all(i in self.books for i in body["books"])
            self.n += 1
            c = {"id": "c%d" % self.n, "libraryId": body["libraryId"], "name": body["name"], "books": list(body["books"])}
            self.cols[c["id"]] = c
            return self.col(c)
        c = self.cols.get(p[1])
        if not c:
            return 404
        if method == "DELETE":
            del self.cols[p[1]]
        elif p[2:] == ["batch", "add"]:
            c["books"] += [i for i in body["books"] if i not in c["books"]]
        elif p[2:] == ["batch", "remove"]:
            c["books"] = [i for i in c["books"] if i not in body["books"]]
        return self.col(c)


class ShelfBase(Base):
    def setUp(self):
        super().setUp()
        self.abs = a = Abs()
        self.fill(a)

        class Handler(BaseHTTPRequestHandler):
            def go(self):
                n = int(self.headers.get("Content-Length") or 0)
                body = json.loads(self.rfile.read(n)) if n else None
                a.seen.append((self.command, self.path))
                r = a.answer(self.command, self.path, body) if self.headers.get("Authorization") == "Bearer " + KEY else 401
                self.send_response(r if isinstance(r, int) else 200)
                self.end_headers()
                if not isinstance(r, int):
                    self.wfile.write(json.dumps(r).encode())
            do_GET = do_POST = do_PATCH = do_DELETE = go

            def log_message(self, *a):
                pass

        srv = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        self.http.stop()
        mc.mo.config.CFG.setdefault("servers", {})["audiobookshelf"] = {"url": "http://127.0.0.1:%d" % srv.server_port}
        mock.patch.dict(os.environ, {"AUDIOBOOKSHELF_API_KEY": KEY}).start()

    def fill(self, a):
        pass

    def look(self):
        sh.shelf([])
        return self.results()[-1]

    def apply(self, part, *only, run="r1"):
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": run}):
            sh.shelf([part] + list(only), True)
        return self.results()[-1]

    def writes(self):
        return [(m, p) for m, p in self.abs.seen if m != "GET"]


class Fill(ShelfBase):
    def fill(self, a):
        for i, y in enumerate(("1986", "1977", "1974")):
            a.add("k%d" % i, "King %d" % i, ["Stephen King"], ["Horror", "Audiobook"], ["Will Patton"], y)
        a.add("w1", "The Martian", ["Andy Weir"], ["Science Fiction"], ["R.C. Bray"])
        a.add("c1", "Better Off Dead", ["Lee Child", "Andrew Child"], ["Thriller"], ["Scott Brick"])

    def names(self):
        return sorted(c["name"] for c in self.abs.cols.values())

    def test_a_look_writes_nothing(self):
        res = self.look()
        self.assertEqual(res["counts"], {"pictures": 2, "narrators": 0, "series": 0, "collections": 2})
        self.assertEqual(self.writes(), [])
        self.assertFalse(res["applied"])

    def test_pictures_only_for_the_very_author(self):
        before = copy.deepcopy(self.abs.authors)
        res = self.apply("pictures")
        self.assertEqual((res["done"], res["counts"]["pictures"]), (2, 0))
        self.assertTrue(self.abs.authors["Stephen King"]["imagePath"])
        self.assertIsNone(self.abs.authors["Andy Weir"]["imagePath"], "the finder's nearest was somebody else")
        asked = sum("search/authors" in p for _, p in self.abs.seen)
        self.look()
        self.assertEqual(sum("search/authors" in p for _, p in self.abs.seen), asked, "who the finder doesn't know isn't asked for every day")
        sh.shelf_undo(["r1"])
        self.assertEqual(self.abs.authors, before)

    def test_a_narrators_slip_only_where_audible_says_so(self):
        a = self.abs
        a.add("n1", "Book One", ["Ann Author"], (), ["Andrew Macmillan", "Bill Nighy"])
        a.add("n2", "Book Two", ["Ann Author"], (), ["Andrew Macmillian"])
        a.add("n3", "Book Three", ["Ann Author"], (), ["Christine Marsten"])
        a.add("n4", "Book Four", ["Ann Author"], (), ["Christine Marstan"])
        a.audible = {"Book Two": [{"title": "Book Two", "author": "Ann Author", "narrator": "Andrew Macmillan"}],
                     "Book Three": [{"title": "Book Three", "author": "Ann Author", "narrator": "Christine Marsten"}],
                     "Book Four": [{"title": "Book Four", "author": "Ann Author", "narrator": "Christine Marstan"}]}
        self.assertEqual(self.look()["rows"]["narrators"], [{"id": "Andrew Macmillian", "name": "Andrew Macmillan"}])
        self.assertEqual(self.apply("narrators")["done"], 1)
        self.assertEqual(a.books["n2"]["narrators"], ["Andrew Macmillan"])
        self.assertEqual(a.books["n1"]["narrators"], ["Andrew Macmillan", "Bill Nighy"])
        self.assertEqual(a.books["n4"]["narrators"], ["Christine Marstan"], "two people")
        sh.shelf_undo(["r1"])
        self.assertEqual(a.books["n2"]["narrators"], ["Andrew Macmillian"])

    def test_a_slip_of_a_slip_goes_straight_to_the_name(self):
        a, names = self.abs, ["Nora Readman", "Nora Readmen", "Nora Readmenn", "Nora Reedmenn"]
        for i, n in enumerate(names):
            t = "Book %s" % "ABCD"[i]
            a.add("n%d" % i, t, ["Ann Author"], (), [n])
            a.audible[t] = [{"title": t, "author": "Ann Author", "narrator": names[min(i + 1, 3)]}]
        self.assertEqual({r["id"]: r["name"] for r in self.look()["rows"]["narrators"]}, {n: names[3] for n in names[:3]})
        self.assertEqual(self.apply("narrators")["counts"]["narrators"], 0)

    def test_undo_leaves_a_narrator_changed_since(self):
        self.abs.add("n1", "One", ["Ann Author"], (), ["R.C. Bray"])
        self.abs.add("n2", "Two", ["Ann Author"], (), ["RC Bray"])
        self.abs.add("n3", "Three", ["Ann Author"], (), ["R. C. Bray"])
        self.apply("narrators")
        self.assertEqual(self.abs.books["n3"]["narrators"], ["R.C. Bray"], "the spelling most books have")
        self.abs.books["n3"]["narrators"] = ["Somebody Else"]
        sh.shelf_undo(["r1"])
        self.assertEqual(self.abs.books["n3"]["narrators"], ["Somebody Else"])

    def test_collections_by_author_and_genre(self):
        for i in range(3):
            self.abs.add("t%d" % i, "Witcher %d" % i, ["David French - Translator"])
        res = self.apply("collections")
        self.assertEqual(self.names(), ["Horror", "Stephen King"], "not a translator, not Audiobook, nor those with fewer than three")
        self.assertEqual(res["counts"]["collections"], 0)
        king = next(c for c in self.abs.cols.values() if c["name"] == "Stephen King")
        self.assertEqual(king["books"], ["k2", "k1", "k0"], "in the order they came out")
        # One you added stays; one you took out isn't put back; a new book goes in.
        king["books"].remove("k0")
        king["books"].append("w1")
        self.abs.add("k9", "King 9", ["Stephen King"], ["Horror"], ["Will Patton"], "2020")
        rows = self.look()["rows"]["collections"]
        self.assertEqual(len(rows), 2)
        self.assertTrue(all("+" in r["id"] for r in rows), "a change has its own id, so it counts as new")
        self.apply("collections", rows[0]["id"], rows[1]["id"], run="r2")
        self.assertEqual(king["books"], ["k2", "k1", "w1", "k9"])
        sh.shelf_undo(["r2"])
        self.assertEqual(king["books"], ["k2", "k1", "w1"])
        # With a book of yours in it, it's yours now; the other goes.
        sh.shelf_undo(["r1"])
        self.assertEqual(self.names(), ["Stephen King"])

    def test_yours_is_never_touched_and_one_you_delete_stays_gone(self):
        self.abs.cols["mine"] = {"id": "mine", "libraryId": "L1", "name": "stephen king", "books": ["w1"]}
        self.apply("collections")
        self.assertEqual(self.names(), ["Horror", "stephen king"])
        self.assertEqual(self.abs.cols["mine"]["books"], ["w1"])
        self.abs.cols = {"mine": self.abs.cols["mine"]}
        self.assertEqual(self.look()["counts"]["collections"], 0)
        self.assertEqual(self.names(), ["stephen king"])

    def test_after_undo_fix_all_can_make_them_again(self):
        self.apply("collections")
        sh.shelf_undo(["r1"])
        self.assertEqual(self.names(), [])
        self.assertEqual(self.look()["counts"]["collections"], 2)
        with self.assertRaises(mc.Expected):
            sh.shelf_undo(["r1"])

    def test_a_key_that_may_not_change_things_says_so(self):
        self.abs.refuse = True
        with self.assertRaises(mc.Expected):
            self.apply("collections")
        self.assertEqual(self.abs.cols, {})

    def test_stopped_part_way_what_was_done_has_its_undo(self):
        real, n = sh.Shelf.do_collections, []

        def once(s, r):
            if n:
                raise KeyboardInterrupt
            n.append(r)
            return real(s, r)
        with mock.patch.object(sh.Shelf, "do_collections", once):
            res = self.apply("collections")
        self.assertEqual((res["done"], res["stopped"], res["counts"]["collections"]), (1, True, 1))
        sh.shelf_undo(["r1"])
        self.assertEqual(self.abs.cols, {})

    def test_without_audiobookshelf_there_is_nothing_to_do(self):
        with mock.patch.dict(os.environ, {"AUDIOBOOKSHELF_API_KEY": ""}):
            self.assertTrue(self.look()["skipped"])


if __name__ == "__main__":
    unittest.main()
