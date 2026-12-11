"""Comics and manga matched against a stand-in that answers as Comic Vine's API does: a sure match is planned
where it would be filed, anything unsure waits under Needs a look with why, nothing on disk changes, the
key never shows, a run stops at its share of lookups and the next carries on, and Comic Vine down
changes nothing."""
import json
import os
import sys
import threading
import unittest
import urllib.parse
import zipfile
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import media_common as mc  # noqa: E402
import comics_match  # noqa: E402
from media_testbase import Base  # noqa: E402

KEY = "cv-test-key-5d1e"

VOLUMES = {
    "saga": [{"id": 49901, "name": "Saga", "start_year": "2012", "publisher": {"name": "Image"}, "count_of_issues": 66}],
    "batman": [{"id": 796, "name": "Batman", "start_year": "1940", "publisher": {"name": "DC Comics"}},
               {"id": 42721, "name": "Batman", "start_year": "2011", "publisher": {"name": "DC Comics"}},
               {"id": 91273, "name": "Batman", "start_year": "2016", "publisher": {"name": "DC Comics"}}],
    "watchman": [{"id": 3480, "name": "Watchmen", "start_year": "1986", "publisher": {"name": "DC Comics"}}],
    "one piece": [{"id": 21397, "name": "One Piece", "start_year": "2003", "publisher": {"name": "Viz"}}],
    "unknown thing": [],
}
ISSUES = {
    "49901": [{"id": 300000 + n, "issue_number": str(n), "name": "Chapter %d" % n, "cover_date": "2012-03-01"} for n in range(1, 4)],
    "91273": [{"id": 500012, "issue_number": "12", "name": "I Am Suicide, Part Four", "cover_date": "2017-01-01"}],
    "21397": [{"id": 600001, "issue_number": "1", "name": "Romance Dawn", "cover_date": "2003-06-01"}],
}


class ComicVineStub:
    def __init__(self):
        self.seen = []

    def answer(self, path):
        u = urllib.parse.urlparse(path)
        q = dict(urllib.parse.parse_qsl(u.query))
        if u.path == "/api/search/":
            return {"status_code": 1, "results": VOLUMES.get(comics_match.plain(q["query"]), [])}
        if u.path == "/api/issues/":
            vid = q["filter"].split(":", 1)[1]
            got = ISSUES.get(vid, [])
            return {"status_code": 1, "number_of_total_results": len(got), "results": got}
        return None


def cbz(path, info=None):
    path.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(path, "w") as z:
        z.writestr("page001.jpg", b"jpg")
        if info:
            fields = "".join("<%s>%s</%s>" % (k, v, k) for k, v in info.items())
            z.writestr("ComicInfo.xml", "<?xml version='1.0'?><ComicInfo>%s</ComicInfo>" % fields)
    return path


class Scan(Base):
    def setUp(self):
        super().setUp()
        self.cv = ComicVineStub()
        cv = self.cv

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                q = dict(urllib.parse.parse_qsl(urllib.parse.urlparse(self.path).query))
                cv.seen.append((self.path, self.headers.get("User-Agent")))
                if q.get("api_key") != KEY:
                    self.send_response(401)
                    self.end_headers()
                    return
                if "python" in (self.headers.get("User-Agent") or "").lower():
                    self.send_response(403)  # as Comic Vine does to Python's own User-Agent
                    self.end_headers()
                    return
                r = cv.answer(self.path)
                raw = json.dumps(r).encode()
                self.send_response(200 if r is not None else 404)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(raw)

            def log_message(self, *a):
                pass

        srv = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        self.http.stop()  # the real http_json, to the stand-in
        self.root = self.tmp / "Hobbies" / "comics"
        mc.mo.config.CFG["comics"] = {"library": str(self.root),
                                      "comicvine": "http://127.0.0.1:%d/api" % srv.server_port}
        mock.patch.dict(os.environ, {"COMICVINE_API_KEY": KEY}).start()
        mock.patch.object(comics_match, "SPACING", 0).start()
        cbz(self.root / "Saga 001 (2012) (Digital).cbz")
        cbz(self.root / "Batman v3 012 (2016) (Webrip).cbz")
        cbz(self.root / "Watchman 001 (1986).cbz")
        cbz(self.root / "Saga 099 (2012).cbz")
        cbz(self.root / "Unknown Thing 001.cbz")
        (self.root / "Manga").mkdir(parents=True)
        (self.root / "Manga" / "One Piece v01.cbr").write_bytes(b"Rar!")
        cbz(self.root / "Old" / "tagged.cbz", {"Series": "Saga", "Number": "2", "Volume": "2012",
                                              "Web": "https://comicvine.gamespot.com/saga-2/4000-300002/"})

    def files(self):
        return sorted((p.relative_to(self.root).as_posix(), p.stat().st_size) for p in self.root.rglob("*") if p.is_file())

    def test_a_scan_plans_sure_matches_and_says_why_the_rest_wait(self):
        before = self.files()
        comics_match.scan()
        res = self.results()[-1]
        self.assertEqual(before, self.files(), "a scan changes nothing on disk")
        plan = mc.load_state(comics_match.STATE)["plan"]
        self.assertEqual(plan["Saga 001 (2012) (Digital).cbz"]["to"], "Saga (2012)/Saga #001.cbz")
        # The 2016 issue is the series that had started by then, the latest one: not Batman (1940) or (2011).
        self.assertEqual(plan["Batman v3 012 (2016) (Webrip).cbz"]["to"], "Batman (2016)/Batman #012.cbz")
        self.assertEqual(plan["Batman v3 012 (2016) (Webrip).cbz"]["cv_issue"], 500012)
        self.assertEqual(plan["Manga/One Piece v01.cbr"]["to"], "One Piece/One Piece v01.cbz")
        self.assertTrue(plan["Manga/One Piece v01.cbr"]["manga"])
        self.assertTrue(plan["Old/tagged.cbz"]["known"])
        self.assertEqual(plan["Old/tagged.cbz"]["to"], "Saga (2012)/Saga #002.cbz")
        why = {n["file"]: n["why"] for n in res["needs"]}
        self.assertEqual(why, {"Watchman 001 (1986).cbz": "Series differs", "Saga 099 (2012).cbz": "No such issue",
                               "Unknown Thing 001.cbz": "No match"})
        self.assertEqual((res["matched"], res["waiting"], res["known"], res["left"]), (4, 3, 1, 0))
        self.assertNotIn(KEY, self.out.getvalue(), "the key never shows")
        # Each series asked once (Saga's two files, one search), with a User-Agent of the homelab's own.
        searches = [p for p, _ in self.cv.seen if p.startswith("/api/search/")]
        self.assertEqual(len(searches), 5)
        self.assertTrue(all(ua == comics_match.AGENT for _, ua in self.cv.seen))

    def test_a_run_stops_at_its_share_and_the_next_carries_on(self):
        with mock.patch.object(comics_match, "MAX_CALLS", 3):
            comics_match.scan()
        first = self.results()[-1]
        self.assertGreater(first["left"], 0)
        self.assertEqual(first["calls"], 3)
        calls = len(self.cv.seen)
        comics_match.scan()
        second = self.results()[-1]
        self.assertEqual(second["left"], 0)
        self.assertEqual((second["matched"], second["waiting"]), (4, 3))
        # What the first run found was kept: the second asked only for the rest.
        self.assertLess(len(self.cv.seen) - calls, 8)

    def test_without_a_key_nothing_is_looked_up(self):
        os.environ.pop("COMICVINE_API_KEY")
        comics_match.scan()
        res = self.results()[-1]
        self.assertTrue(res["skipped"])
        self.assertEqual(self.cv.seen, [])
        self.assertIn("Settings", self.out.getvalue())

    def test_comic_vine_refusing_the_key_changes_nothing_and_never_shows_it(self):
        os.environ["COMICVINE_API_KEY"] = "wrong-key-77aa"
        before = self.files()
        with self.assertRaises(mc.Expected) as e:
            comics_match.scan()
        self.assertIn("Nothing was changed", str(e.exception))
        self.assertNotIn("wrong-key-77aa", str(e.exception))
        self.assertNotIn("wrong-key-77aa", self.out.getvalue())
        self.assertEqual(before, self.files())

    def test_two_files_of_the_same_issue_both_wait(self):
        cbz(self.root / "Saga #1 (2012).cbz")
        comics_match.scan()
        why = {n["file"]: n["why"] for n in self.results()[-1]["needs"]}
        self.assertEqual(why["Saga #1 (2012).cbz"], "Same issue twice")
        self.assertEqual(why["Saga 001 (2012) (Digital).cbz"], "Same issue twice")


class Reading(unittest.TestCase):
    def test_names_as_they_come(self):
        r = comics_match.reading
        self.assertEqual(r("Saga 001 (2012) (Digital) (Zone-Empire).cbz", False),
                         {"series": "Saga", "issue": "1", "volume": None, "year": 2012})
        self.assertEqual(r("Batman v3 012 (2016).cbz", False), {"series": "Batman", "issue": "12", "volume": 3, "year": 2016})
        self.assertEqual(r("The Walking Dead #100.cbr", False)["issue"], "100")
        self.assertEqual(r("Spider-Man 2099 - 004 (1993).cbz", False)["series"], "Spider-Man 2099")
        self.assertEqual(r("X-Men_001.5_(1991).cbz", False)["issue"], "1.5")
        self.assertEqual(r("Berserk Volume 3.cbz", True)["series"], "Berserk")
        self.assertEqual(r("Berserk Volume 3.cbz", True)["issue"], "3")
        self.assertEqual(r("One Piece Vol. 01 (2003).cbz", True)["issue"], "1")
        self.assertIsNone(r("Untitled scan.cbz", False)["issue"])

    def test_where_each_goes(self):
        t = comics_match.target
        self.assertEqual(t("Saga", 2012, "1", False), "Saga (2012)/Saga #001.cbz")
        self.assertEqual(t("Saga", 2012, "1.5", False), "Saga (2012)/Saga #1.5.cbz")
        self.assertEqual(t("Berserk", None, "3", True), "Berserk/Berserk v03.cbz")
        self.assertEqual(comics_match.number_key("001"), comics_match.number_key("1"))
        self.assertEqual(comics_match.number_key("1.50"), "1.5")


if __name__ == "__main__":
    unittest.main()
