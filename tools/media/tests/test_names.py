"""Names: film and episode files given the library's names, what goes with them too, and put back by Undo."""
import os
import sys
import unittest
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import movies_organizer  # noqa: E402
import trash_restore  # noqa: E402
import tv_organizer  # noqa: E402
from media_testbase import Base  # noqa: E402


class Names(Base):
    def setUp(self):
        super().setUp()
        self.log = self.tmp / "trash.jsonl"
        for p in (mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": "tv-names-1", "HOMELAB_MEDIA_TRASH_LOG": str(self.log)}),
                  mock.patch.object(mc.mo, "confirm", return_value=True)):
            p.start()
            self.addCleanup(p.stop)

    def files(self, kind):
        return sorted(p.relative_to(self.lib[kind]).as_posix() for p in self.lib[kind].rglob("*") if p.is_file())

    def put(self, kind, *names):
        for n in names:
            self.touch(self.lib[kind] / n)

    def run_it(self, kind, *ids, apply=True):
        eng = {"movies": movies_organizer.Movies, "tv": tv_organizer.TV}[kind]()
        eng.names(ids, apply=apply)
        return self.results()[-1]

    def test_a_film_takes_its_folders_name_and_what_goes_with_it_comes_along(self):
        self.put("movies", "Heat (1995)/Heat.1995.1080p.BluRay.x264-GRP.mkv", "Heat (1995)/Heat.1995.1080p.BluRay.x264-GRP.en.srt",
                 "Heat (1995)/poster.jpg", "Up (2009) {tmdb-14160}/movie.mp4", "Alien (1979)/Alien (1979) - Director's Cut.mkv")
        before = self.files("movies")
        look = self.run_it("movies", apply=False)
        self.assertEqual([(r["name"], r["to"]) for r in look["rows"]],
                         [("Heat.1995.1080p.BluRay.x264-GRP.mkv", "Heat (1995).mkv"), ("movie.mp4", "Up (2009).mp4")])
        self.assertEqual((look["count"], self.files("movies"), self.log.exists()), (2, before, False), "a look changes nothing")
        did = self.run_it("movies")
        self.assertEqual((did["done"], did["failed"], did["count"]), (2, 0, 0), "looked at again, nothing is left")
        self.assertEqual(self.files("movies"), ["Alien (1979)/Alien (1979) - Director's Cut.mkv", "Heat (1995)/Heat (1995).en.srt", "Heat (1995)/Heat (1995).mkv",
                                                "Heat (1995)/poster.jpg", "Up (2009) {tmdb-14160}/Up (2009).mp4"])
        trash_restore.restore("tv-names-1", str(self.log))
        self.assertEqual(self.files("movies"), before, "Undo gives every file its old name")
        self.assertEqual(self.results()[-1]["stayed"], [])

    def test_a_film_that_says_something_else_or_is_a_link_is_left(self):
        self.put("movies", "Heat (1995)/Ronin.1998.1080p.mkv",  # another film
                 "Dune (2021)/Dune.1984.mkv",  # another year
                 "Kill Bill (2003)/cd1.mkv", "Kill Bill (2003)/cd2.mkv",  # which is which isn't known
                 "Die Hard (1988)/Die.Hard.1988.2160p.REMUX-GRP.strm",  # a link keeps its release's name
                 "loose.film.1999.mkv", "No year/No.Year.mkv")
        before = self.files("movies")
        did = self.run_it("movies")
        self.assertEqual((did["done"], did["count"], self.files("movies")), (0, 0, before))
        self.assertGreaterEqual(did["unsure"], 4)

    def test_another_file_there_is_never_replaced(self):
        self.put("movies", "Heat (1995)/Heat.1995.mkv", "Heat (1995)/Heat.1995.srt")
        (self.lib["movies"] / "Heat (1995)" / "Heat (1995).srt").write_text("mine")
        self.run_it("movies")
        self.assertEqual(self.files("movies"), ["Heat (1995)/Heat (1995).mkv", "Heat (1995)/Heat (1995).srt", "Heat (1995)/Heat.1995.srt"])
        self.assertEqual((self.lib["movies"] / "Heat (1995)" / "Heat (1995).srt").read_text(), "mine")

    def test_episodes_keep_their_titles(self):
        self.put("tv", "The Bear/Season 01/the.bear.s01e02.hands.1080p.web.h264-grp.mkv", "The Bear/Season 01/The Bear - S01E01 - System.mkv",
                 "The Office (US)/Season 03/The.Office.US.S03E05.Initiation.720p.mkv", "The Office (US)/Season 03/The Office - 3x06 - Diwali.avi",
                 "Spider/Season 1/Spider.S01E01.The.Web.1080p.WEB-DL.mkv", "Spider/Season 1/Spider.S01E02E03.HDTV.x264-LOL.mkv", "Spider/Season 1/Spider.S01E04-LOL.mkv")
        did = self.run_it("tv")
        self.assertEqual((did["done"], did["count"], did["unsure"]), (6, 0, 0))
        self.assertEqual(self.files("tv"), [
            "Spider/Season 1/Spider - S01E01 - The Web.mkv", "Spider/Season 1/Spider - S01E02-E03.mkv", "Spider/Season 1/Spider - S01E04.mkv",
            "The Bear/Season 01/The Bear - S01E01 - System.mkv", "The Bear/Season 01/The Bear - S01E02 - Hands.mkv",
            "The Office (US)/Season 03/The Office (US) - S03E05 - Initiation.mkv", "The Office (US)/Season 03/The Office (US) - S03E06 - Diwali.avi"])

    def test_an_episode_in_the_wrong_place_or_twice_is_left(self):
        self.put("tv", "The Bear/Season 01/the.bear.s02e02.mkv", "The Bear/Season 01/Severance.S01E01.mkv",
                 "The Bear/Season 01/the.bear.s01e03.720p.mkv", "The Bear/Season 01/the.bear.s01e03.1080p.mkv", "The Bear/Featurettes/x/The.Bear.S01E01.mkv")
        before = self.files("tv")
        self.assertEqual((self.run_it("tv")["done"], self.files("tv")), (0, before))

    def test_only_the_ones_asked_and_none_tdarr_is_shrinking(self):
        self.put("tv", *("The Bear/Season 01/the.bear.s01e0%d.mkv" % n for n in (1, 2, 3)))
        rows = self.run_it("tv", apply=False)["rows"]
        self.assertEqual(self.run_it("tv", rows[1]["id"])["done"], 1)
        self.assertIn("The Bear/Season 01/The Bear - S01E02.mkv", self.files("tv"))
        eng = tv_organizer.TV()
        eng.load()
        eng.state["files"][str(self.lib["tv"] / "The Bear/Season 01/the.bear.s01e01.mkv")] = {"status": "queued"}
        eng.save()
        did = self.run_it("tv")
        self.assertEqual((did["done"], did["failed"], did["count"]), (1, 1, 1))
        self.assertIn("The Bear/Season 01/the.bear.s01e01.mkv", self.files("tv"))

    # ------------------------------------------------- Radarr and Sonarr
    def arr(self, app, folder, name, quality):
        """A Radarr or Sonarr with one title that reads a renamed file as a new one, of a poor quality, as the real ones do."""
        what, file, tid, fids = {"radarr": ("movie", "moviefile", "movieId", "movieFileIds"), "sonarr": ("series", "episodefile", "seriesId", "episodeFileIds")}[app]
        kind = {"radarr": "movies", "sonarr": "tv"}[app]
        have = {"id": 1, "path": "/x/%s" % name, "quality": quality, "releaseGroup": "GRP"}
        self.asked, self.down = [], False

        def answer(method, url, body=None, headers=None, **k):
            if "/api/v3/" not in url:
                return None  # Jellyfin, told of the new name
            if self.down:
                raise RuntimeError("can't reach it")
            self.assertEqual(headers, {"X-Api-Key": "k"})
            path = url.split("/api/v3/")[1]
            self.asked.append((method, path))
            if (method, path) == ("GET", what):
                return [{"id": 7, "path": "/x/" + folder}, {"id": 8, "path": "/x/Other"}]
            if (method, path) == ("GET", "%s?%s=7" % (file, tid)):
                return [dict(have)]
            if (method, path) == ("POST", "command"):
                self.assertEqual(body[tid], 7)
                there = [p.name for p in (self.lib[kind] / folder).rglob("*.mkv")]
                if have["path"].split("/")[-1] not in there:
                    have.clear()
                    have.update(id=2, path="/x/" + there[0], quality="poor")
                return {"id": 5, "status": "queued"}
            if (method, path) == ("GET", "command/5"):
                return {"id": 5, "status": "completed"}
            if (method, path) == ("PUT", file + "/editor"):
                self.assertEqual(body.pop(fids), [have["id"]])
                have.update(body)
                return None
            raise AssertionError((method, path))
        self.http_mock.side_effect = answer
        mc.mo.config.CFG["arr"] = {app: {"url": "http://%s:1" % app}}
        for p in (mock.patch.dict(os.environ, {app.upper() + "_API_KEY": "k"}), mock.patch("video_arr.time.sleep")):
            p.start()
            self.addCleanup(p.stop)
        return have

    def test_the_quality_it_knew_is_kept_through_the_rename_and_undo(self):
        for app, kind, folder, name, to in (("radarr", "movies", "Heat (1995)", "Heat.1995.REMUX.mkv", "Heat (1995).mkv"),
                                            ("sonarr", "tv", "The Bear", "the.bear.s01e01.remux.mkv", "The Bear - S01E01")):
            with self.subTest(app):
                self.put(kind, "%s/%s" % (folder, name) if kind == "movies" else "%s/Season 01/%s" % (folder, name))
                have = self.arr(app, folder, name, "Remux")
                self.assertEqual(self.run_it(kind)["done"], 1)
                self.assertTrue(have["path"].startswith("/x/" + to), have)
                self.assertEqual((have["id"], have["quality"], have["releaseGroup"]), (2, "Remux", "GRP"))
                trash_restore.restore("tv-names-1", str(self.log))
                self.assertEqual((have["path"], have["quality"]), ("/x/" + name, "Remux"))
                self.log.unlink()

    def test_nothing_is_renamed_or_put_back_while_radarr_cant_be_asked(self):
        self.put("movies", "Heat (1995)/Heat.1995.REMUX.mkv")
        before = self.files("movies")
        self.arr("radarr", "Heat (1995)", "Heat.1995.REMUX.mkv", "Remux")
        self.down = True
        did = self.run_it("movies")
        self.assertEqual((did["done"], did["count"], self.files("movies")), (0, 1, before))
        self.assertIn("Radarr isn't answering", did["held"])
        with mock.patch.dict(os.environ, {"RADARR_API_KEY": ""}):
            self.assertIn("Radarr isn't running", self.run_it("movies")["held"])
        self.down = False
        self.assertEqual(self.run_it("movies")["done"], 1)
        self.down = True
        with self.assertRaises(SystemExit):
            trash_restore.restore("tv-names-1", str(self.log))
        self.assertEqual(self.files("movies"), ["Heat (1995)/Heat (1995).mkv"])

    def test_one_that_stops_part_way_gets_its_records_back_next_time(self):
        self.put("movies", "Heat (1995)/Heat.1995.REMUX.mkv")
        have = self.arr("radarr", "Heat (1995)", "Heat.1995.REMUX.mkv", "Remux")
        real = movies_organizer.Movies.rename_one

        def then_down(eng, row):
            self.down = True
            return real(eng, row)
        with mock.patch.object(movies_organizer.Movies, "rename_one", then_down):
            did = self.run_it("movies")
        self.assertEqual((did["done"], did["waiting"]), (1, 1))
        self.down = False
        self.assertEqual(self.run_it("movies", apply=False)["waiting"], 0)
        self.assertEqual((have["path"], have["quality"]), ("/x/Heat (1995).mkv", "Remux"))


if __name__ == "__main__":
    unittest.main()
