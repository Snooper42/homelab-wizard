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
    "amazing spider man masterworks": [
        {"id": 7001, "name": "Marvel Masterworks: The Amazing Spider-Man", "start_year": "2003", "publisher": {"name": "Marvel"}, "count_of_issues": 2},
        {"id": 7002, "name": "The Amazing Spider-Man", "start_year": "1963", "publisher": {"name": "Marvel"}, "count_of_issues": 441}],
    "killing joke": [{"id": 7003, "name": "The Killing Joke", "start_year": "1988", "publisher": {"name": "DC Comics"}, "count_of_issues": 1},
                         {"id": 7004, "name": "The Killing Joke", "start_year": "2008", "publisher": {"name": "DC Comics"}, "count_of_issues": 1}],
    "blankets": [{"id": 7005, "name": "Blankets", "start_year": "2003", "publisher": {"name": "Top Shelf"}, "count_of_issues": 1}],
    "invincible": [{"id": 7006, "name": "Invincible", "start_year": "2003", "publisher": {"name": "Image"}, "count_of_issues": 2}],
}
ISSUES = {
    "49901": [{"id": 300000 + n, "issue_number": str(n), "name": "Chapter %d" % n, "cover_date": "2012-03-01"} for n in range(1, 4)],
    "91273": [{"id": 500012, "issue_number": "12", "name": "I Am Suicide, Part Four", "cover_date": "2017-01-01"}],
    "7001": [{"id": 710000 + n, "issue_number": str(n), "name": "", "cover_date": "2003-01-01"} for n in (1, 2)],
    "7003": [{"id": 730001, "issue_number": "1", "name": "", "cover_date": "1988-03-01"}],
    "7005": [{"id": 750001, "issue_number": "1", "name": "", "cover_date": "2003-07-01"}],
    "7006": [{"id": 760000 + n, "issue_number": str(n), "name": "Volume %d" % n, "cover_date": "2003-07-01"} for n in (1, 2)],
    "42721": [{"id": 420002, "issue_number": "2", "name": "Trust Fall", "cover_date": "2011-12-01"}],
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


class ComicsBase(Base):
    """A comics folder and a stand-in Comic Vine."""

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


class Scan(ComicsBase):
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
        self.assertEqual(plan["Manga/One Piece v01.cbr"]["to"], "Manga/One Piece/One Piece v01.cbz")
        self.assertTrue(plan["Manga/One Piece v01.cbr"]["manga"])
        self.assertTrue(plan["Old/tagged.cbz"]["known"])
        self.assertEqual(plan["Old/tagged.cbz"]["to"], "Saga (2012)/Saga #002.cbz")
        why = {n["file"]: n["why"] for n in res["needs"]}
        self.assertEqual(why, {"Watchman 001 (1986).cbz": "Series differs", "Saga 099 (2012).cbz": "No such issue",
                               "Unknown Thing 001.cbz": "No match"})
        self.assertEqual((res["matched"], res["waiting"], res["known"], res["left"]), (4, 3, 1, 0))
        self.assertEqual(res["to_file"], 4, "the tagged one moves too, so all four are filed")
        self.assertNotIn(KEY, self.out.getvalue(), "the key never shows")
        # Each series asked once (Saga's two files, one search), with a User-Agent of the homelab's own.
        searches = [p for p, _ in self.cv.seen if p.startswith("/api/search/")]
        self.assertEqual(len(searches), 5)
        self.assertTrue(all(ua == comics_match.AGENT for _, ua in self.cv.seen))

    def test_a_collected_edition_goes_by_its_volume_and_a_story_on_its_own_by_its_name(self):
        """130 of the owner's 136 comics said "no issue number" (Dec 24): Masterworks Vol. 1 is a book, not an issue."""
        for p in list(self.root.rglob("*.cb?")):
            p.unlink()
        for name in ("Amazing Spider-Man Masterworks Vol. 01 (2018) (Digital).cbz", "Amazing Spider-Man Masterworks v02.cbz",
                     "Amazing Spider-Man Masterworks Vol. 09.cbz", "The Killing Joke (1988).cbz", "The Killing Joke.cbz",
                     "Blankets.cbz", "Invincible Vol. 2 (2004).cbz", "Batman Vol. 2 (2013).cbz", "Saga.cbz"):
            cbz(self.root / name)
        comics_match.scan()
        plan = {k: v["to"] for k, v in mc.load_state(comics_match.STATE)["plan"].items()}
        asm = "Marvel Masterworks The Amazing Spider-Man (2003)/Marvel Masterworks The Amazing Spider-Man #00%d.cbz"
        self.assertEqual(plan, {"Amazing Spider-Man Masterworks Vol. 01 (2018) (Digital).cbz": asm % 1,
                                "Amazing Spider-Man Masterworks v02.cbz": asm % 2,
                                "The Killing Joke (1988).cbz": "The Killing Joke (1988)/The Killing Joke #001.cbz",
                                "Blankets.cbz": "Blankets (2003)/Blankets #001.cbz",
                                "Invincible Vol. 2 (2004).cbz": "Invincible (2003)/Invincible #002.cbz"})
        why = {n["file"]: n["why"] for n in self.results()[-1]["needs"]}
        # Batman Vol. 2 is a book of several issues, never the second issue of Batman (2011); a name two share is asked about.
        self.assertEqual(why, {"Batman Vol. 2 (2013).cbz": "Collected edition", "The Killing Joke.cbz": "No issue number",
                               "Saga.cbz": "No issue number", "Amazing Spider-Man Masterworks Vol. 09.cbz": "No such issue"})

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
        self.assertIn("didn't accept your key", str(e.exception))
        self.assertNotIn("answering", str(e.exception))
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
        self.assertEqual(t("Berserk", None, "3", True), "Manga/Berserk/Berserk v03.cbz")
        self.assertEqual(comics_match.number_key("001"), comics_match.number_key("1"))
        self.assertEqual(comics_match.number_key("1.50"), "1.5")



# A stand-in for ComicTagger: -e turns a .cbr into a .cbz (deleting the .cbr, as --delete-original
# does), -s writes ComicInfo.xml from -m @file into the .cbz; every call's arguments are kept.
FAKE_COMICTAGGER = r'''
import json, sys, zipfile
from pathlib import Path
args = sys.argv[1:]
with open(%(log)r, "a") as f:
    f.write(json.dumps(args) + "\n")
target = Path(args[-1])
if "-e" in args:
    out = target.with_suffix(".cbz")
    with zipfile.ZipFile(out, "w") as z:
        z.writestr("page001.jpg", b"jpg")
    target.unlink()
elif "-s" in args:
    md = json.loads(Path(args[args.index("-m") + 1][1:]).read_text())
    fields = {"Series": md["series"], "Number": md["issue"], "Web": md["web_links"][0]}
    for k, tag in (("title", "Title"), ("publisher", "Publisher"), ("volume", "Volume"), ("year", "Year"), ("manga", "Manga")):
        if k in md:
            fields[tag] = md[k]
    with zipfile.ZipFile(target) as z:
        pages = {n: z.read(n) for n in z.namelist() if n.lower() != "comicinfo.xml"}
    with zipfile.ZipFile(target, "w") as z:
        for n, b in pages.items():
            z.writestr(n, b)
        z.writestr("ComicInfo.xml", "<?xml version='1.0'?><ComicInfo>%%s</ComicInfo>" %% "".join(
            "<%%s>%%s</%%s>" %% (k, v, k) for k, v in fields.items()))
'''


class File(ComicsBase):
    """Filing what the scan matched, and Undo: with the readers stopped, the originals kept, every move undone."""

    def setUp(self):
        super().setUp()
        import comics_file
        self.cf = comics_file
        self.ct_log = self.tmp / "comictagger.jsonl"
        tool = self.tmp / "bin" / "comictagger"
        tool.parent.mkdir()
        script = tool.with_suffix(".py")
        script.write_text(FAKE_COMICTAGGER % {"log": str(self.ct_log)})
        if os.name == "nt":  # Windows runs no #! script: a .cmd that hands it to Python, as an .exe would run
            tool = tool.with_suffix(".cmd")
            tool.write_text('@"%s" "%s" %%*\r\n' % (sys.executable, script))
        else:  # through sh: a #! line ends at a space, which the path of the app's own Python has
            tool.write_text('#!/bin/sh\nexec "%s" "%s" "$@"\n' % (sys.executable, script))
            tool.chmod(0o755)
        mc.mo.config.CFG["comics"]["comictagger"] = str(tool)
        mc.mo.config.CFG["servers"] = {"komga": {"url": "http://komga:25600", "kinds": ["comics"]},
                                      "kavita": {"url": "http://kavita:5500", "kinds": ["comics"]}}
        mock.patch.object(mc.mo.config, "YES", True).start()
        mock.patch.object(comics_file, "RESCAN_WAIT", 0).start()
        self.docker = []
        import music_docker
        mock.patch.object(music_docker, "docker_ok", return_value=True).start()
        mock.patch.object(music_docker, "containers_using",
                          return_value=[{"name": "komga", "running": True}, {"name": "kavita", "running": True}]).start()
        mock.patch.object(music_docker, "docker", side_effect=lambda *a, **k: self.docker.append(a)).start()
        mock.patch.object(music_docker, "announce_pause").start()
        comics_match.scan()  # against the stand-in Comic Vine, as Scan's tests do
        self.scanned = self.files()
        self.asked = []

        def readers_api(method, url, body=None, headers=None, **kw):
            self.asked.append((method, url, dict(headers or {})))
            if url.endswith("/api/v1/libraries"):
                return [{"id": "L1"}, {"id": "L2"}]
            return None
        self.http_json = mock.patch.object(mc, "http_json", side_effect=readers_api)
        self.http_json.start()
        mock.patch.dict(os.environ, {"KOMGA_API_KEY": "komga-secret-9f"}).start()

    def comicinfo(self, rel):
        return comics_match.comicinfo(self.root / rel)

    def test_a_preview_changes_nothing(self):
        self.cf.file(apply=False)
        res = self.results()[-1]
        self.assertEqual((res["filed"], res["would_file"], res["applied"]), (0, 4, False))
        self.assertEqual(self.scanned, self.files())
        self.assertFalse(self.ct_log.exists(), "a preview runs nothing")

    def test_filing_puts_each_comic_in_place_with_its_details_and_keeps_the_originals(self):
        self.cf.file(apply=True)
        res = self.results()[-1]
        self.assertEqual(res["filed"], 4)
        names = {p for p, _ in self.files() if not p.startswith(".homelab-comics/")}
        self.assertEqual(names, {"Saga (2012)/Saga #001.cbz", "Saga (2012)/Saga #002.cbz", "Batman (2016)/Batman #012.cbz",
                                 "Manga/One Piece/One Piece v01.cbz",
                                 # what needs a look stays where it was
                                 "Watchman 001 (1986).cbz", "Saga 099 (2012).cbz", "Unknown Thing 001.cbz"})
        info = self.comicinfo("Batman (2016)/Batman #012.cbz")
        self.assertEqual((info["Series"], info["Number"], info["Title"], info["Publisher"], info["Volume"]),
                         ("Batman", "12", "I Am Suicide, Part Four", "DC Comics", "2016"))
        self.assertEqual(comics_match.cv_issue_id(info), 500012)
        self.assertEqual(self.comicinfo("Manga/One Piece/One Piece v01.cbz")["Manga"], "YesAndRightToLeft")
        # Already tagged: copied as it was, ComicTagger not asked to write it.
        self.assertEqual(self.comicinfo("Saga (2012)/Saga #002.cbz")["Web"], "https://comicvine.gamespot.com/saga-2/4000-300002/")
        kept = {p for p, _ in self.files() if p.startswith(".homelab-comics/originals/")}
        self.assertEqual(kept, {".homelab-comics/originals/" + r for r in (
            "Saga 001 (2012) (Digital).cbz", "Batman v3 012 (2016) (Webrip).cbz", "Manga/One Piece v01.cbr", "Old/tagged.cbz")})
        self.assertFalse((self.root / "Old").exists(), "an emptied folder goes")
        # The readers stopped and started again around the moves.
        self.assertEqual(self.docker, [("stop", "komga"), ("stop", "kavita"), ("start", "komga"), ("start", "kavita")])
        # Komga, with its key, asked to rescan each library; Kavita, without one, waits for its own scan.
        self.assertEqual([(m, u) for m, u, _ in self.asked], [("GET", "http://komga:25600/api/v1/libraries"),
                                                             ("POST", "http://komga:25600/api/v1/libraries/L1/scan"),
                                                             ("POST", "http://komga:25600/api/v1/libraries/L2/scan")])
        self.assertTrue(all(h == {"X-API-Key": "komga-secret-9f"} for _, _, h in self.asked))
        self.assertEqual((res["rescanned"], res["waiting_for_own_scan"]), (["komga"], ["kavita"]))
        # ComicTagger: offline (never --online, never a key), its own settings folder.
        calls = [json.loads(l) for l in self.ct_log.read_text().splitlines()]
        self.assertEqual(len(calls), 4)  # One Piece's -e, then three -s
        for c in calls:
            self.assertNotIn("--online", c)
            self.assertNotIn("-o", c)
            self.assertEqual(c[:3], ["--no-gui", "--config", str(self.root / ".homelab-comics" / "comictagger")])
        out = self.out.getvalue() + self.ct_log.read_text()
        for secret in (KEY, "komga-secret-9f"):
            self.assertNotIn(secret, out, "a key never shows")
        # A scan after: each filed comic is known and where it belongs, nothing more to file.
        self.http_json.stop()
        comics_match.scan()
        self.cf.file(apply=False)
        self.assertEqual(self.results()[-1].get("would_file", 0), 0)

    def test_undo_puts_every_comic_back_exactly(self):
        self.cf.file(apply=True)
        self.docker.clear()
        self.cf.undo(apply=True)
        res = self.results()[-1]
        self.assertEqual(res["restored"], 4)
        self.assertEqual(self.scanned, [(p, s) for p, s in self.files() if not p.startswith(".homelab-comics/")])
        self.assertEqual(len(self.trashed), 4, "the copies go to the Trash")
        self.assertFalse((self.root / ".homelab-comics" / "filed.json").exists())
        self.assertEqual(self.docker, [("stop", "komga"), ("stop", "kavita"), ("start", "komga"), ("start", "kavita")])
        with self.assertRaises(mc.Expected):
            self.cf.undo(apply=True)

    def test_a_second_filing_adds_to_what_undo_puts_back(self):
        plan = mc.load_state(comics_match.STATE)["plan"]
        later = {k: plan.pop(k) for k in ["Batman v3 012 (2016) (Webrip).cbz"]}
        mc.save_state(comics_match.STATE, dict(mc.load_state(comics_match.STATE), plan=plan))
        self.cf.file(apply=True)
        self.assertEqual(self.results()[-1]["filed"], 3)
        st = mc.load_state(comics_match.STATE)
        mc.save_state(comics_match.STATE, dict(st, plan=later))
        self.cf.file(apply=True)
        self.assertEqual(self.results()[-1]["filed"], 1)
        self.cf.undo(apply=True)
        self.assertEqual(self.results()[-1]["restored"], 4)
        self.assertEqual(self.scanned, [(p, s) for p, s in self.files() if not p.startswith(".homelab-comics/")])

    def test_something_else_at_the_new_place_leaves_that_comic_as_it_is(self):
        cbz(self.root / "Saga (2012)" / "Saga #001.cbz")
        before = (self.root / "Saga (2012)" / "Saga #001.cbz").read_bytes()
        self.cf.file(apply=True)
        res = self.results()[-1]
        self.assertEqual(res["skipped"], ["Saga (2012)/Saga #001.cbz"])
        self.assertEqual(res["filed"], 3)
        self.assertTrue((self.root / "Saga 001 (2012) (Digital).cbz").is_file(), "it stays where it was")
        self.assertEqual((self.root / "Saga (2012)" / "Saga #001.cbz").read_bytes(), before)
        self.assertIn("Saga 001 (2012) (Digital).cbz", mc.load_state(comics_match.STATE)["plan"])

    def without_comictagger(self):
        mc.mo.config.CFG["comics"]["comictagger"] = ""
        mock.patch.object(self.cf, "comictagger", return_value=None).start()

    def opens_cbr(self, code=0):
        """A stand-in for bsdtar: -xf <file> -C <folder>, two pages out."""
        script = self.tmp / "bin" / "opener.py"
        script.write_text("import os,sys\nd=sys.argv[4]\nos.makedirs(os.path.join(d,'in'))\n"
                          "open(os.path.join(d,'in','p1.jpg'),'wb').write(b'one')\nopen(os.path.join(d,'in','p2.jpg'),'wb').write(b'two')\n"
                          "sys.exit(%d)\n" % code)
        mock.patch.object(self.cf, "opener", return_value=(sys.executable, lambda f, d: [str(script), "-xf", f, "-C", d])).start()

    def test_without_comictagger_the_app_files_them_itself(self):
        """The page once said "In Terminal: pipx install" (the owner, Dec 24): nothing is asked of anyone now."""
        self.without_comictagger()
        self.opens_cbr()
        with zipfile.ZipFile(self.root / "Saga 001 (2012) (Digital).cbz", "a") as z:
            z.writestr("ComicInfo.xml", "<ComicInfo><Writer>A. Writer</Writer><Number>old</Number></ComicInfo>")
        self.cf.file(apply=True)
        res = self.results()[-1]
        self.assertEqual((res["filed"], res["skipped"], res["failed"]), (4, [], []))
        self.assertFalse(self.ct_log.exists())
        info = self.comicinfo("Saga (2012)/Saga #001.cbz")
        self.assertEqual((info["Series"], info["Number"], info["Volume"], info["Year"], info["Writer"]), ("Saga", "1", "2012", "2012", "A. Writer"))
        self.assertEqual(comics_match.cv_issue_id(info), 300001)
        with zipfile.ZipFile(self.root / "Saga (2012)/Saga #001.cbz") as z:
            self.assertEqual(sorted(z.namelist()), ["ComicInfo.xml", "page001.jpg"], "one ComicInfo.xml, and every page")
            self.assertEqual(z.read("page001.jpg"), b"jpg")
        with zipfile.ZipFile(self.root / "Manga/One Piece/One Piece v01.cbz") as z:
            self.assertEqual(sorted(z.namelist()), ["ComicInfo.xml", "in/p1.jpg", "in/p2.jpg"])
        self.cf.undo(apply=True)
        self.assertTrue((self.root / "Manga" / "One Piece v01.cbr").is_file())

    def test_one_comic_that_cannot_be_opened_stays_and_the_rest_are_filed(self):
        self.without_comictagger()
        self.opens_cbr(code=1)
        self.cf.file(apply=True)
        res = self.results()[-1]
        self.assertEqual((res["filed"], len(res["failed"])), (3, 1))
        self.assertIn("One Piece v01.cbr", res["failed"][0])
        self.assertEqual((self.root / "Manga" / "One Piece v01.cbr").read_bytes(), b"Rar!")
        self.assertFalse(any((self.root / ".homelab-comics" / "building").glob("*")))

    def test_when_none_can_be_opened_nothing_changes(self):
        self.without_comictagger()
        mock.patch.object(self.cf, "build_one", side_effect=mc.Expected("damaged")).start()
        with self.assertRaises(mc.Expected):
            self.cf.file(apply=True)
        self.assertEqual(self.scanned, self.files())
        self.assertEqual(self.docker, [])

    def test_not_enough_room_changes_nothing(self):
        with mock.patch.object(self.cf.shutil, "disk_usage", return_value=mock.Mock(free=10)):
            with self.assertRaises(mc.Expected) as e:
                self.cf.file(apply=True)
        self.assertIn("Not enough room", str(e.exception))
        self.assertEqual(self.scanned, self.files())

    def test_an_interrupted_filing_finishes_when_run_again(self):
        real = mc.move_file
        calls = []

        def flaky(src, dst):
            calls.append(src)
            if len(calls) == 6:  # the originals are out, the second copy is going in
                raise OSError("drive unplugged")
            return real(src, dst)
        with mock.patch.object(mc, "move_file", side_effect=flaky):
            with self.assertRaises(OSError):
                self.cf.file(apply=True)
        self.cf.file(apply=True)
        self.assertEqual(self.results()[-1]["filed"], 4)
        self.cf.undo(apply=True)
        self.assertEqual(self.scanned, [(p, s) for p, s in self.files() if not p.startswith(".homelab-comics/")])


if __name__ == "__main__":
    unittest.main()
