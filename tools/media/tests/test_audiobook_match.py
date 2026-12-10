"""Audiobooks matched through Audiobookshelf, against a stand-in that answers as Audiobookshelf 2.38 does:
a sure match is applied and Undo puts the book back exactly; an unsure one waits under Needs a look with
why; the key never shows; Audiobookshelf down changes nothing."""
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
import audiobook_match  # noqa: E402
from media_testbase import Base  # noqa: E402

KEY = "abs-test-key-91c2"


def book(title, authors, asin=None, cover=None, series=(), narrators=(), tags=("Owned",)):
    return {"media": {"coverPath": cover, "tags": list(tags), "metadata": {
        "title": title, "subtitle": None, "publishedYear": "1999", "publishedDate": None, "publisher": "Old House",
        "description": "From the file's tags", "isbn": None, "asin": asin, "language": None, "explicit": False,
        "abridged": False, "narrators": list(narrators), "genres": ["Audiobook"],
        "authors": [{"id": "a%d" % i, "name": n} for i, n in enumerate(authors)],
        "series": [{"id": "s%d" % i, "name": n, "sequence": q} for i, (n, q) in enumerate(series)]}}}


AUDIBLE = {
    "dune": {"title": "Dune", "subtitle": "Dune, Book 1", "author": "Frank Herbert", "narrator": "Scott Brick, Orlagh Cassidy",
             "asin": "B002V1OF70", "publishedYear": "2007", "publisher": "Macmillan Audio", "cover": "https://img/dune.jpg",
             "series": [{"series": "Dune", "sequence": "1"}]},
    "leviathan wakes": {"title": "Caliban's War", "author": "James S. A. Corey", "asin": "B0089BXHA2"},
    "hobbit": {"title": "The Hobbit", "author": "Bilbo Baggins", "asin": "B0099SNOPE"},
}


class Shelf:
    """Audiobookshelf as its API answers: books in one library, its finder, Quick Match, PATCH, DELETE cover, scan."""

    def __init__(self):
        self.items = {
            "i-dune": book("Dune (Unabridged)", ["Frank Herbert"], series=[("Old Series", "9")]),
            "i-lev": book("Leviathan Wakes", ["James S.A. Corey"]),
            "i-hob": book("The Hobbit", ["J.R.R. Tolkien"], cover="/metadata/items/i-hob/cover.jpg"),
            "i-known": book("Matched Before", ["Someone"], asin="B000000001"),
        }
        self.seen = []
        self.scans = []

    def answer(self, method, path, body):
        u = urllib.parse.urlparse(path)
        q = dict(urllib.parse.parse_qsl(u.query))
        p = u.path
        if p == "/api/libraries":
            return {"libraries": [{"id": "L1", "mediaType": "book"}, {"id": "P1", "mediaType": "podcast"}]}
        if p == "/api/libraries/L1/items":
            return {"results": [{"id": i} for i in self.items]}
        if p == "/api/libraries/L1/scan" and method == "POST":
            self.scans.append("L1")
            return None
        if p == "/api/search/books":
            assert q["provider"] == "audible"
            got = AUDIBLE.get(audiobook_match.main_title(q["title"]))
            return [got] if got else []
        parts = p.split("/")
        iid = parts[3] if len(parts) > 3 else None
        it = self.items.get(iid)
        if it is None:
            return 404
        m = it["media"]
        if p.endswith("/match") and method == "POST":
            found = next(a for a in AUDIBLE.values() if a["asin"] == body["asin"])
            md = m["metadata"]
            for k in ("title", "subtitle", "publishedYear", "publisher", "asin"):
                if found.get(k):
                    md[k] = found[k]
            md["authors"] = [{"id": "n%d" % i, "name": n.strip()} for i, n in enumerate(found["author"].split(","))]
            if found.get("narrator"):
                md["narrators"] = [n.strip() for n in found["narrator"].split(",")]
            if found.get("series"):
                md["series"] = [{"id": "ns", "name": s["series"], "sequence": s["sequence"]} for s in found["series"]]
            if found.get("cover") and (not m["coverPath"] or body.get("overrideCover")):
                m["coverPath"] = "/metadata/items/%s/cover.jpg" % iid
            return {"updated": True, "libraryItem": it}
        if p.endswith("/media") and method == "PATCH":
            md = m["metadata"]
            for k, v in body["metadata"].items():
                if k in ("authors", "series"):
                    md[k] = [dict(x, id="r%d" % i) for i, x in enumerate(v)]
                else:
                    md[k] = v
            m["tags"] = body["tags"]
            return {"updated": True}
        if p.endswith("/cover") and method == "DELETE":
            m["coverPath"] = None
            return None
        if method == "GET":
            return it
        return 404


def without_ids(it):
    m = copy.deepcopy(it["media"])
    for k in ("authors", "series"):
        for x in m["metadata"][k]:
            x.pop("id", None)
    return m


class Match(Base):
    def setUp(self):
        super().setUp()
        self.shelf = Shelf()
        self.before = copy.deepcopy(self.shelf.items)
        shelf = self.shelf

        class Handler(BaseHTTPRequestHandler):
            def go(self, method):
                n = int(self.headers.get("Content-Length") or 0)
                body = json.loads(self.rfile.read(n)) if n else None
                shelf.seen.append((method, self.path, self.headers.get("Authorization")))
                if self.headers.get("Authorization") != "Bearer " + KEY:
                    self.send_response(401)
                    self.end_headers()
                    return
                r = shelf.answer(method, self.path, body)
                if r == 404:
                    self.send_response(404)
                    self.end_headers()
                    return
                raw = json.dumps(r).encode() if r is not None else b""
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(raw)

            def do_GET(self):
                self.go("GET")

            def do_POST(self):
                self.go("POST")

            def do_PATCH(self):
                self.go("PATCH")

            def do_DELETE(self):
                self.go("DELETE")

            def log_message(self, *a):
                pass

        srv = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        self.use("http://127.0.0.1:%d" % srv.server_port)

    def use(self, url):
        self.http.stop()  # the real http_json, to the stand-in
        mc.mo.config.CFG.setdefault("servers", {})["audiobookshelf"] = {"url": url, "kinds": ["audiobooks"]}
        mock.patch.dict(os.environ, {"AUDIOBOOKSHELF_API_KEY": KEY}).start()
        mock.patch.object(mc.mo.config, "YES", True).start()

    def writes(self):
        return [(m, p) for m, p, _ in self.shelf.seen if m != "GET"]

    def test_a_sure_match_is_applied_and_undo_puts_it_back_exactly(self):
        audiobook_match.match()
        res = self.results()[-1]
        self.assertEqual(res["matched"], 1)
        dune = self.shelf.items["i-dune"]["media"]
        self.assertEqual(dune["metadata"]["title"], "Dune")
        self.assertEqual(dune["metadata"]["narrators"], ["Scott Brick", "Orlagh Cassidy"])
        self.assertEqual(dune["metadata"]["series"][0]["name"], "Dune")
        self.assertTrue(dune["coverPath"], "a book with no cover gets the match's")
        self.assertIn(("POST", "/api/libraries/L1/scan"), self.writes(), "Audiobookshelf rescans after")
        st = mc.load_state(audiobook_match.STATE)
        self.assertEqual(st["matched"]["i-dune"]["kept"]["metadata"]["title"], "Dune (Unabridged)")

        audiobook_match.undo()
        self.assertEqual(self.results()[-1]["restored"], 1)
        self.assertEqual(without_ids(self.shelf.items["i-dune"]), without_ids(self.before["i-dune"]))
        self.assertEqual(self.writes().count(("POST", "/api/libraries/L1/scan")), 2)
        self.assertEqual(mc.load_state(audiobook_match.STATE)["batches"], [])

        audiobook_match.undo()  # nothing left to undo: nothing is written
        self.assertEqual(self.results()[-1]["restored"], 0)

    def test_an_unsure_match_waits_with_why_and_is_not_applied(self):
        audiobook_match.match()
        res = self.results()[-1]
        why = {n["title"]: n["why"] for n in res["needs"]}
        self.assertEqual(why, {"Leviathan Wakes": "Title differs", "The Hobbit": "Author differs"})
        self.assertEqual(res["known"], 1, "a book with an ASIN was matched before and is left alone")
        matched = [p for m, p in self.writes() if p.endswith("/match")]
        self.assertEqual(matched, ["/api/items/i-dune/match"])
        for iid in ("i-lev", "i-hob", "i-known"):
            self.assertEqual(self.shelf.items[iid], self.before[iid])

    def test_a_book_matched_before_is_not_looked_up_again(self):
        audiobook_match.match()
        self.shelf.seen.clear()
        audiobook_match.match()
        res = self.results()[-1]
        self.assertEqual(res["matched"], 0)
        self.assertEqual(res["waiting"], 2)
        self.assertFalse([p for m, p in self.writes() if p.endswith("/match")])

    def test_the_key_never_shows(self):
        audiobook_match.match()
        audiobook_match.undo()
        self.assertNotIn(KEY, self.out.getvalue())
        self.assertFalse([p for _, p, _ in self.shelf.seen if KEY in p], "the key goes in a header, never the address")
        self.assertNotIn(KEY, json.dumps(mc.load_state(audiobook_match.STATE)))

    def test_audiobookshelf_down_says_so_and_changes_nothing(self):
        import socket
        s = socket.socket()
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
        s.close()
        mc.mo.config.CFG["servers"]["audiobookshelf"]["url"] = "http://127.0.0.1:%d" % port
        with self.assertRaises(mc.Expected) as e:
            audiobook_match.match()
        self.assertIn("isn't answering", str(e.exception))
        self.assertIn("Nothing was changed", str(e.exception))
        self.assertFalse(mc.state_file(audiobook_match.STATE).exists(), "nothing kept, nothing written")
        self.assertEqual(self.shelf.items, self.before)

    def test_undo_with_audiobookshelf_down_keeps_what_it_needs(self):
        audiobook_match.match()
        url = mc.mo.config.CFG["servers"]["audiobookshelf"]["url"]
        mc.mo.config.CFG["servers"]["audiobookshelf"]["url"] = "http://127.0.0.1:9"
        with self.assertRaises(mc.Expected):
            audiobook_match.undo()
        mc.mo.config.CFG["servers"]["audiobookshelf"]["url"] = url
        self.assertEqual(len(mc.load_state(audiobook_match.STATE)["batches"]), 1)

    def test_not_set_up_is_said_and_skipped(self):
        os.environ.pop("AUDIOBOOKSHELF_API_KEY")
        audiobook_match.match()
        res = self.results()[-1]
        self.assertTrue(res["skipped"])
        self.assertEqual(self.shelf.seen, [])


class Sure(unittest.TestCase):
    def test_what_agrees(self):
        f = {"title": "Dune", "author": "Frank Herbert", "asin": "X"}
        self.assertIsNone(audiobook_match.why_not("Dune: Book One (Unabridged)", ["Frank Herbert"], f))
        self.assertIsNone(audiobook_match.why_not("The Hobbit", ["J.R.R. Tolkien"],
                                                  {"title": "Hobbit", "author": "J. R. R. Tolkien", "asin": "X"}))
        self.assertIsNone(audiobook_match.why_not("Good Omens", ["Neil Gaiman"],
                                                  {"title": "Good Omens", "author": "Terry Pratchett, Neil Gaiman", "asin": "X"}))

    def test_what_waits(self):
        f = {"title": "Dune", "author": "Frank Herbert", "asin": "X"}
        self.assertEqual(audiobook_match.why_not("Dune", ["Frank Herbert"], None), "No match")
        self.assertEqual(audiobook_match.why_not("Dune", ["Frank Herbert"], dict(f, asin=None)), "No match")
        self.assertEqual(audiobook_match.why_not("Dune Messiah", ["Frank Herbert"], f), "Title differs")
        self.assertEqual(audiobook_match.why_not("Dune", [], f), "No author to check")
        self.assertEqual(audiobook_match.why_not("Dune", ["Brian Herbert's Ghost"], f), "Author differs")


if __name__ == "__main__":
    unittest.main()
