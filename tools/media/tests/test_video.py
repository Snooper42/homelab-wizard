"""Movies and TV: genres, duplicates, missing episodes, posters, and filing (Tdarr in test_tdarr.py)."""
import json
import os
import sys
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import movies_organizer  # noqa: E402
import tv_organizer  # noqa: E402
from media_testbase import Base, facts_info  # noqa: E402


class VideoGenres(Base):
    """How many films and shows are in each genre: Jellyfin's when it answers, else the .nfo files'."""

    def nfo(self, path, root, *genres):
        self.touch(path)
        Path(path).write_text("<?xml version='1.0'?><%s><title>x</title>%s</%s>" % (root, "".join("<genre>%s</genre>" % g for g in genres), root))

    def test_films_from_their_nfo_files(self):
        m = self.lib["movies"]
        self.touch(m / "Heat (1995)" / "Heat (1995).mkv")
        self.nfo(m / "Heat (1995)" / "movie.nfo", "movie", "Crime", "Thriller")
        self.touch(m / "Up (2009)" / "Up (2009).mp4")
        self.nfo(m / "Up (2009)" / "Up (2009).nfo", "movie", "Animation / Family")  # Kodi's way: two in one
        self.touch(m / "Alien (1979).mkv")  # loose in the library
        self.nfo(m / "Alien (1979).nfo", "movie", "Horror")
        self.touch(m / "Unknown (2020)" / "Unknown (2020).mkv")  # no .nfo
        self.touch(m / "Empty folder" / "poster.jpg")  # no film: not counted
        self.touch(m / ".tdarr-output" / "x.mkv")
        self.http_mock.return_value = {}
        self.assertTrue(movies_organizer.Movies().genre_counts())
        res = self.results()[-1]
        self.assertEqual(res["genres"], {"Animation": 1, "Crime": 1, "Horror": 1})
        self.assertEqual((res["items"], res["unplaced"], res["source"]), (4, 1, "the .nfo files"))
        # Each one's own genre is kept, by its path in the library, for Library's table to filter by.
        self.assertEqual(mc.load_state("genres-movies"), {"Heat (1995)": "Crime", "Up (2009)": "Animation", "Alien (1979).mkv": "Horror", "Unknown (2020)": ""})

    def test_jellyfin_first_then_the_nfo(self):
        m = self.lib["movies"]
        self.touch(m / "Heat (1995)" / "Heat (1995).mkv")
        self.nfo(m / "Heat (1995)" / "movie.nfo", "movie", "Crime")
        self.touch(m / "Up (2009)" / "Up (2009).mkv")
        with mock.patch.dict(os.environ, {"JELLYFIN_API_KEY": "k"}):
            self.http_mock.return_value = {"Items": [
                {"Path": "/media/movies/Heat (1995)/Heat (1995).mkv", "Genres": ["Action", "Crime"]},
                {"Path": "/media/movies/Elsewhere/Other.mkv", "Genres": ["Drama"]}]}
            movies_organizer.Movies().genre_counts()
        res = self.results()[-1]
        self.assertEqual(res["genres"], {"Action": 1}, "Jellyfin's genre wins; a film it doesn't know has none here")
        self.assertEqual((res["unplaced"], res["source"]), (1, "Jellyfin"))
        self.assertIn("IncludeItemTypes=Movie", self.http_mock.call_args[0][1])

    def test_jellyfin_not_answering_falls_back_to_the_nfo(self):
        m = self.lib["movies"]
        self.touch(m / "Heat (1995)" / "Heat (1995).mkv")
        self.nfo(m / "Heat (1995)" / "movie.nfo", "movie", "Crime")
        self.http_mock.side_effect = RuntimeError("connection refused")
        with mock.patch.dict(os.environ, {"JELLYFIN_API_KEY": "k"}):
            movies_organizer.Movies().genre_counts()
        self.assertEqual(self.results()[-1]["genres"], {"Crime": 1})

    def test_jellyfin_asleep_keeps_the_genres_it_gave_before(self):
        m = self.lib["movies"]
        for f in ("Heat (1995)", "Up (2009)", "Gone (2001)"):
            self.touch(m / f / (f + ".mkv"))
        with mock.patch.dict(os.environ, {"JELLYFIN_API_KEY": "k"}):
            self.http_mock.return_value = {"Items": [{"Path": "/media/movies/%s/%s.mkv" % (f, f), "Genres": [g]}
                                                     for f, g in (("Heat (1995)", "Crime"), ("Up (2009)", "Family"), ("Gone (2001)", "Drama"))]}
            movies_organizer.Movies().genre_counts()
            (m / "Gone (2001)" / "Gone (2001).mkv").unlink()
            self.touch(m / "New (2026)" / "New (2026).mkv")
            self.http_mock.side_effect = RuntimeError("connection refused")
            movies_organizer.Movies().genre_counts()
            self.assertEqual(mc.load_state("genres-movies"), {"Heat (1995)": "Crime", "Up (2009)": "Family", "New (2026)": ""})
            self.assertEqual(self.results()[-1]["genres"], {"Crime": 1, "Family": 1})
            # Answering again, what it says now wins, a genre taken away included.
            self.http_mock.side_effect = None
            self.http_mock.return_value = {"Items": [{"Path": "/media/movies/Heat (1995)/Heat (1995).mkv", "Genres": ["Action"]}]}
            movies_organizer.Movies().genre_counts()
        self.assertEqual(mc.load_state("genres-movies"), {"Heat (1995)": "Action", "Up (2009)": "", "New (2026)": ""})

    def test_streamed_films_and_shows_count_too(self):
        # A library of links alone (Decypharr's .strm files) said "No films in the library yet to count".
        m, t = self.lib["movies"], self.lib["tv"]
        self.touch(m / "Heat (1995)" / "Heat.1995.2160p.strm")
        self.touch(m / "Up (2009)" / "Up (2009).strm")
        self.nfo(m / "Up (2009)" / "Up (2009).nfo", "movie", "Animation")  # named after the link
        self.touch(m / "Alien (1979).strm")  # loose in the library
        self.touch(m / "Dune (2021)" / "Dune (2021).mkv")  # one on the drive, beside them
        self.touch(m / "Empty folder" / "poster.jpg")
        self.touch(t / "Severance" / "Season 01" / "Severance - S01E01.strm")
        with mock.patch.dict(os.environ, {"JELLYFIN_API_KEY": "k"}):
            self.http_mock.return_value = {"Items": [
                {"Path": "/media/movies/Heat (1995)/Heat.1995.2160p.strm", "Genres": ["Crime"]},
                {"Path": "/media/movies/Alien (1979).strm", "Genres": ["Horror"]}]}
            movies_organizer.Movies().genre_counts()
            self.assertEqual(mc.load_state("genres-movies"), {"Heat (1995)": "Crime", "Up (2009)": "Animation", "Alien (1979).strm": "Horror", "Dune (2021)": ""})
            self.http_mock.return_value = {"Items": [{"Path": "/media/tv/Severance", "Genres": ["Drama"]}]}
            tv_organizer.TV().genre_counts()
        self.assertEqual(mc.load_state("genres-tv"), {"Severance": "Drama"})
        self.assertNotIn("yet to count", self.out.getvalue())
        # Counted, never taken for a video on the drive: nothing that shrinks or files reads a link.
        films = movies_organizer.Movies()
        films.load()
        self.assertEqual([p.name for p in films.videos()], ["Dune (2021).mkv"])

    def test_nothing_to_read_a_genre_from_says_why(self):
        m = self.lib["movies"]
        self.touch(m / "Heat (1995)" / "Heat (1995).mkv")
        self.touch(m / "Up (2009)" / "Up (2009).mkv")
        with mock.patch.dict(os.environ, {"JELLYFIN_API_KEY": ""}):
            movies_organizer.Movies().genre_counts()
        res = self.results()[-1]
        self.assertEqual((res["genres"], res["items"]), ({}, 2))
        self.assertIn("Jellyfin's API key isn't set", res["why"])
        self.assertIn("Dashboard › API Keys", res["why"])
        out = self.out.getvalue()
        self.assertIn("No genres for your films", out)
        self.assertNotIn("from nowhere yet", out, "not a cheerful 0 in 0 genres")
        # With the key, Jellyfin answering with nothing for them: said so.
        self.http_mock.return_value = {"Items": []}
        with mock.patch.dict(os.environ, {"JELLYFIN_API_KEY": "k"}):
            movies_organizer.Movies().genre_counts()
        self.assertIn("Jellyfin has no genres for them", self.results()[-1]["why"])

    def test_shows_from_tvshow_nfo(self):
        t = self.lib["tv"]
        self.touch(t / "The Office (US)" / "Season 01" / "The Office (US) - S01E01.mkv")
        self.nfo(t / "The Office (US)" / "tvshow.nfo", "tvshow", "Comedy")
        self.touch(t / "Frieren" / "Frieren - 001.mkv")
        self.nfo(t / "Frieren" / "tvshow.nfo", "tvshow", "Animation", "Fantasy")
        (t / "Broken").mkdir()
        (t / "Broken" / "tvshow.nfo").write_text("<tvshow><genre>Drama")  # cut short: no genre, no crash
        self.touch(t / "Broken" / "Broken - S01E01.mkv")
        tv_organizer.TV().genre_counts()
        res = self.results()[-1]
        self.assertEqual(res["genres"], {"Animation": 1, "Comedy": 1})
        self.assertEqual((res["items"], res["unplaced"]), (3, 1))


class Duplicates(Base):
    """The same film or episode twice: the scan finds it, dedupe puts the extra copy in the Trash."""

    def setUp(self):
        super().setUp()
        self.probe = FakeProbe({})
        mock.patch.object(mc, "ffprobe", side_effect=self.probe).start()
        mock.patch.object(mc.mo.config, "YES", True).start()

    def films(self):
        m = self.lib["movies"]
        self.probe.table = {
            "Heat (1995).mkv": facts_info(codec="hevc", height=1080, duration=10200),
            "x264": facts_info(codec="h264", height=1080, duration=10230),
            "Director": facts_info(codec="h264", height=1080, duration=10200),
            "Extended": facts_info(codec="hevc", height=1080, duration=12000),
            "Ronin (1998).mkv": facts_info(codec="hevc", height=720, duration=7300),
            "2160p": facts_info(codec="h264", height=2160, duration=7300),
            "Up (2009)": facts_info(codec="hevc", height=1080, duration=5800)}
        return {
            "heat": self.touch(m / "Heat (1995)" / "Heat (1995).mkv", size=3000),
            "heat264": self.touch(m / "Heat (1995)" / "Heat.1995.1080p.BluRay.x264.mkv", size=9000),
            "cut": self.touch(m / "Heat (1995)" / "Heat (1995) - Director's Cut.mkv", size=9000),
            "extended": self.touch(m / "Heat.1995.Extended" / "Heat.1995.Extended.mkv", size=5000),
            "ronin720": self.touch(m / "Ronin (1998)" / "Ronin (1998).mkv", size=4000),
            "ronin4k": self.touch(m / "Ronin (1998)" / "Ronin.1998.2160p.mkv", size=20000),
            "up": self.touch(m / "Up (2009)" / "Up (2009).mkv", size=2000)}

    def test_the_scan_finds_each_film_twice_and_keeps_the_best_picture(self):
        f = self.films()
        movies_organizer.Movies().scan()
        res = self.results()[-1]
        self.assertEqual(res["duplicates"], 2)
        self.assertEqual(res["duplicate_bytes"], 9000 + 4000)
        got = {Path(d["keep"]).name: [Path(x).name for x in d["extra"]] for d in res["duplicate_list"]}
        self.assertEqual(got, {"Heat (1995).mkv": ["Heat.1995.1080p.BluRay.x264.mkv"],
                               "Ronin.1998.2160p.mkv": ["Ronin (1998).mkv"]},
                         "the leaner HEVC at the same height; the taller copy over the leaner; never another cut or a version kept on purpose")
        self.assertEqual(self.trashed, [], "a scan changes nothing")
        self.assertTrue(all(p.exists() for p in f.values()))

    def test_a_scan_after_shrink_still_says_what_it_could_free(self):
        # The owner (Dec 21): "Could free: about 0 bytes" beside "18 to shrink". The videos Shrink queued are
        # trusted on the next scan, not read again, and their saving wasn't counted.
        self.films()
        movies_organizer.Movies().scan()
        first = self.results()[-1]
        self.assertGreater(first["bloated"], 0)
        self.assertGreater(first["saving"], 0)
        st = mc.load_state("movies")
        for rec in st["files"].values():
            if rec["status"] == "bloated":
                rec["status"] = "queued"
        mc.save_state("movies", st)
        movies_organizer.Movies().scan()
        again = self.results()[-1]
        self.assertEqual((again["bloated"], again["saving"]), (first["bloated"], first["saving"]))
        # A record from before the estimate was kept: counted from its codec, never 0.
        st = mc.load_state("movies")
        for rec in st["files"].values():
            rec.pop("saving", None)
        mc.save_state("movies", st)
        movies_organizer.Movies().scan()
        self.assertGreater(self.results()[-1]["saving"], 0)

    def test_dedupe_trashes_the_extra_copies_only(self):
        f = self.films()
        movies_organizer.Movies().scan()
        self.assertTrue(movies_organizer.Movies().dedupe())
        self.assertEqual(sorted(self.trashed), sorted([str(f["heat264"]), str(f["ronin720"])]))
        res = self.results()[-1]
        self.assertEqual((res["removed"], res["freed"]), (2, 13000))
        for k in ("heat", "cut", "extended", "ronin4k", "up"):
            self.assertTrue(f[k].exists(), k)
        self.assertEqual(mc.load_state("movies")["freed"], 13000)

    def test_dedupe_of_one_leaves_the_others(self):
        f = self.films()
        movies_organizer.Movies().scan()
        keep = next(d["keep"] for d in self.results()[-1]["duplicate_list"] if str(f["ronin720"]) in d["extra"])
        self.assertTrue(movies_organizer.Movies().dedupe([keep]))
        self.assertEqual(self.trashed, [str(f["ronin720"])])
        self.assertTrue(f["heat264"].exists())
        self.trashed.clear()
        self.assertTrue(movies_organizer.Movies().dedupe(["/not/in/the/library.mkv"]))
        self.assertEqual(self.trashed, [])

    def test_a_copy_changed_since_the_scan_is_kept(self):
        f = self.films()
        movies_organizer.Movies().scan()
        f["heat264"].write_bytes(b"x" * 9500)  # re-downloaded, say
        movies_organizer.Movies().dedupe()
        self.assertEqual(self.trashed, [str(f["ronin720"])])
        self.assertTrue(f["heat264"].exists())

    def test_a_kept_copy_that_no_longer_reads_keeps_its_copies(self):
        f = self.films()
        movies_organizer.Movies().scan()
        del self.probe.table["2160p"]
        self.assertFalse(movies_organizer.Movies().dedupe())
        self.assertNotIn(str(f["ronin720"]), self.trashed)

    def test_an_episode_twice(self):
        t = self.lib["tv"]
        self.probe.table = {"S01E01.720p": facts_info(codec="h264", height=720, duration=1500),
                            "S01E01": facts_info(codec="hevc", height=1080, duration=1500),
                            "S01E02": facts_info(codec="hevc", height=1080, duration=1500)}
        keep = self.touch(t / "The Office (US)" / "Season 01" / "The Office (US) - S01E01.mkv", size=1000)
        extra = self.touch(t / "The Office (US)" / "Season 01" / "The.Office.US.S01E01.720p.mkv", size=800)
        other = self.touch(t / "The Office (US)" / "Season 01" / "The Office (US) - S01E02.mkv", size=1000)
        tv_organizer.TV().scan()
        self.assertEqual(self.results()[-1]["duplicates"], 1)
        tv_organizer.TV().dedupe()
        self.assertEqual(self.trashed, [str(extra)])
        self.assertTrue(keep.exists() and other.exists())

    def test_two_extras_under_one_episodes_number_are_not_one_episode_twice(self):
        # The owner's TV dedupe (Dec 20) offered "S06E15 New Slogan Deleted Scenes.mkv goes; S06E15 The Wall Deleted
        # Scenes.mkv stays": two extras, by name or by their folder, are never the episode, nor one another.
        t = self.lib["tv"]
        self.probe.table = {"Deleted": facts_info(codec="hevc", height=1080, duration=300),
                            "Featurette": facts_info(codec="hevc", height=1080, duration=300),
                            "S06E15.mkv": facts_info(codec="hevc", height=1080, duration=1300)}
        a = self.touch(t / "South Park" / "Season 06" / "South Park S06E15 New Slogan Deleted Scenes.mkv", size=100)
        b = self.touch(t / "South Park" / "Season 06" / "South Park S06E15 The Wall Deleted Scenes.mkv", size=90)
        c = self.touch(t / "South Park" / "Season 06" / "Extras" / "South Park S06E15 Featurette.mkv", size=80)
        d = self.touch(t / "South Park" / "Season 06" / "Extras" / "South Park S06E15 Featurette 2.mkv", size=70)
        ep = self.touch(t / "South Park" / "Season 06" / "South Park S06E15.mkv", size=1000)
        tv_organizer.TV().scan()
        self.assertEqual(self.results()[-1]["duplicates"], 0, self.results()[-1].get("duplicate_list"))
        tv_organizer.TV().dedupe()
        self.assertEqual(self.trashed, [])
        self.assertTrue(all(p.exists() for p in (a, b, c, d, ep)))

    def test_a_work_file_left_by_a_step_cut_short_is_never_a_copy(self):
        # "South Park S20E10.mp4 goes; South Park S20E10.tidy-new.mkv stays": the .tidy-new is the new copy a shrink put
        # in place a moment before the old one goes to the Trash. Neither it nor its original is offered as a copy.
        t = self.lib["tv"]
        self.probe.table = {"S20E10.mp4": facts_info(codec="h264", height=1080, duration=1300),
                            "S20E10.tidy-new": facts_info(codec="hevc", height=1080, duration=1300)}
        old = self.touch(t / "South Park" / "Season 20" / "South Park S20E10.mp4", size=3000)
        new = self.touch(t / "South Park" / "Season 20" / "South Park S20E10.tidy-new.mkv", size=1000)
        tv_organizer.TV().scan()
        self.assertEqual(self.results()[-1]["duplicates"], 0, self.results()[-1].get("duplicate_list"))
        tv_organizer.TV().dedupe()
        self.assertEqual(self.trashed, [])
        self.assertTrue(old.exists() and new.exists())

    def south_park_cut_short(self):
        t = self.lib["tv"]
        self.probe.table = {"S20E10.mp4": facts_info(codec="h264", height=1080, duration=1300),
                            "S20E10.tidy-new": facts_info(codec="hevc", height=1080, duration=1300),
                            "S20E11.tidy-new": facts_info(codec="hevc", height=1080, duration=1300),
                            "S20E12.mkv": facts_info(codec="h264", height=1080, duration=1300),
                            "S20E12.tidy-new": facts_info(codec="hevc", height=1080, duration=600)}
        season = t / "South Park" / "Season 20"
        return {"old": self.touch(season / "South Park S20E10.mp4", size=3000),
                "new": self.touch(season / "South Park S20E10.tidy-new.mkv", size=1000),
                "alone": self.touch(season / "South Park S20E11.tidy-new.mkv", size=900),
                "old12": self.touch(season / "South Park S20E12.mkv", size=3000),
                "short12": self.touch(season / "South Park S20E12.tidy-new.mkv", size=500)}

    def test_a_scan_counts_the_copies_a_step_cut_short_left(self):
        f = self.south_park_cut_short()
        tv_organizer.TV().scan()
        res = self.results()[-1]
        self.assertEqual((res["leftovers"], res["leftover_bytes"], res["leftovers_alone"]), (2, 1500, 1))
        self.assertEqual(res["leftover_list"][0], {"copy": str(f["new"]), "original": str(f["old"]), "bytes": 1000})
        self.assertEqual(self.trashed, [], "a scan changes nothing")

    def test_keeping_the_originals_trashes_only_a_copy_of_the_same_length(self):
        # The owner (Dec 21), on the copies left beside their originals: keep the originals. The copy goes to the Trash
        # (Undo puts it back); one alone is the only copy left and stays, and one of another length stays too.
        f = self.south_park_cut_short()
        self.assertFalse(tv_organizer.TV().keep_originals())
        self.assertEqual(self.trashed, [str(f["new"])])
        res = self.results()[-1]
        self.assertEqual((res["action"], res["removed"], res["freed"], res["kept"], res["alone"]),
                         ("leftovers", 1, 1000, [str(f["short12"])], 1))
        for k in ("old", "alone", "old12", "short12"):
            self.assertTrue(f[k].exists(), k)

    def test_an_original_that_no_longer_plays_keeps_its_copy(self):
        f = self.south_park_cut_short()
        del self.probe.table["S20E10.mp4"]
        tv_organizer.TV().keep_originals()
        self.assertNotIn(str(f["new"]), self.trashed)
        self.assertTrue(f["old"].exists() and f["new"].exists())

    def test_no_copies_left_changes_nothing(self):
        self.films()
        self.assertTrue(movies_organizer.Movies().keep_originals())
        self.assertEqual((self.results()[-1]["removed"], self.trashed), (0, []))

    def test_let_go_puts_whole_folders_in_the_trash_and_stops_radarr(self):
        f = self.films()
        self.touch(f["up"].with_name("Up (2009).en.srt"))
        mc.mo.config.CFG["arr"] = {"radarr": {"url": "http://radarr:7878"}}
        mock.patch.dict(os.environ, {"RADARR_API_KEY": "k"}).start()
        films = [{"id": 7, "path": "/data/media/movies/Up (2009)", "monitored": True},
                 {"id": 8, "path": "/data/media/movies/Ronin (1998)", "monitored": False},
                 {"id": 9, "path": "/data/media/movies/Heat (1995)", "monitored": True}]
        self.http_mock.side_effect = lambda method, url, *a, **k: films if url.endswith("/api/v3/movie") else {}
        self.assertTrue(movies_organizer.Movies().let_go(["Up (2009)", "Ronin (1998)"]))
        self.assertEqual(sorted(self.trashed), sorted(str(f[k].parent) for k in ("up", "ronin720")))
        res = self.results()[-1]
        self.assertEqual((res["action"], res["ok"], res["removed"], res["untold"]), ("letgo", True, 2, []))
        self.assertGreaterEqual(res["freed"], 26000)
        self.assertTrue(f["heat"].exists())
        told = [c[0] for c in self.http_mock.call_args_list if c[0][0] == "PUT"]
        self.assertEqual([(t[1], t[2]) for t in told],
                         [("http://radarr:7878/api/v3/movie/editor", {"movieIds": [7], "monitored": False})],
                         "only the ones let go, and only those it still looks for")

    def test_let_go_leaves_streams_links_and_anything_outside(self):
        f = self.films()
        self.touch(f["ronin4k"].with_name("Ronin (1998).strm"))
        away = self.touch(self.tmp / "torbox" / "Dune (2021)" / "Dune (2021).mkv")
        (self.lib["movies"] / "Dune (2021)").symlink_to(away.parent)
        self.assertFalse(movies_organizer.Movies().let_go(["Ronin (1998)", "Dune (2021)", "..", "", "../torbox", "Gone (1999)"]))
        self.assertEqual(self.trashed, [])
        self.assertEqual((self.results()[-1]["removed"], len(self.results()[-1]["kept"])), (0, 6))
        self.assertTrue(away.exists())

    def test_let_go_says_when_radarr_could_not_be_told(self):
        f = self.films()
        mc.mo.config.CFG["arr"] = {"radarr": {"url": "http://radarr:7878"}}
        mock.patch.dict(os.environ, {"RADARR_API_KEY": "k"}).start()
        self.http_mock.side_effect = RuntimeError("no answer")
        movies_organizer.Movies().let_go(["Up (2009)"])
        self.assertEqual(self.trashed, [str(f["up"].parent)])
        self.assertEqual(self.results()[-1]["untold"], ["Up (2009)"])

    def test_nothing_twice(self):
        self.films()
        for k in ("Heat.1995.1080p.BluRay.x264.mkv",):
            (self.lib["movies"] / "Heat (1995)" / k).unlink()
        (self.lib["movies"] / "Ronin (1998)" / "Ronin (1998).mkv").unlink()
        movies_organizer.Movies().scan()
        self.assertEqual(self.results()[-1]["duplicates"], 0)
        self.assertTrue(movies_organizer.Movies().dedupe())
        self.assertEqual(self.results()[-1]["removed"], 0)


class MissingEpisodes(Base):
    def test_gaps_in_a_seasons_numbering(self):
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="hevc")).start()
        t = self.lib["tv"]
        for name in ("The Office (US) - S02E01.mkv", "The Office (US) - S02E02.mkv", "The Office (US) - S02E05-E06.mkv"):
            self.touch(t / "The Office (US)" / "Season 02" / name)
        self.touch(t / "The Office (US)" / "Season 00" / "The Office (US) - S00E07.mkv")  # specials: never counted
        self.touch(t / "Frieren" / "Frieren - 001.mkv")
        self.touch(t / "Frieren" / "Frieren - 003.mkv")
        self.touch(t / "Whole" / "Season 01" / "Whole - S01E01.mkv")
        self.touch(t / "Whole" / "Season 01" / "Whole - S01E02.mkv")
        tv_organizer.TV().scan()
        res = self.results()[-1]
        self.assertEqual(res["missing"], 3)
        self.assertEqual(res["missing_list"], [{"show": "Frieren", "season": None, "episodes": [2]},
                                               {"show": "The Office (US)", "season": 2, "episodes": [3, 4]}])
        self.assertEqual(res["missing_shows"], 2)
        self.assertEqual(res["missing_by_show"], [{"show": "Frieren", "episodes": 1, "seasons": 1},
                                                  {"show": "The Office (US)", "episodes": 2, "seasons": 1}])

    def test_the_whole_count_past_the_lists_50_seasons(self):
        # The owner (Dec 21): the fold said 623 where the scan said 670; the list stops at 50 seasons.
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="hevc")).start()
        t = self.lib["tv"]
        for i in range(60):
            for e in (1, 3):
                self.touch(t / ("Show %02d" % i) / "Season 01" / ("Show %02d - S01E%02d.mkv" % (i, e)))
        tv_organizer.TV().scan()
        res = self.results()[-1]
        self.assertEqual((res["missing"], res["missing_shows"], len(res["missing_list"])), (60, 60, 50))
        # Each show's own count goes on past the list: one row a show, all 60.
        self.assertEqual(len(res["missing_by_show"]), 60)
        self.assertEqual(res["missing_by_show"][-1], {"show": "Show 59", "episodes": 1, "seasons": 1})

    def test_one_show_many_seasons_is_one_count(self):
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="hevc")).start()
        t = self.lib["tv"]
        for s in range(1, 4):
            for e in (1, 5):
                self.touch(t / "Keeping Up" / ("Season %02d" % s) / ("Keeping Up - S%02dE%02d.mkv" % (s, e)))
        tv_organizer.TV().scan()
        res = self.results()[-1]
        self.assertEqual(res["missing_by_show"], [{"show": "Keeping Up", "episodes": 9, "seasons": 3}])
        self.assertEqual(len(res["missing_list"]), 3)


class MissingFromSonarr(Base):
    """Where Sonarr answers, its list: a missing finale and a monitored special are found, an unaired or
    unmonitored episode isn't counted. Where it doesn't, the gap guess, and the result says which."""

    KEY = "sonarr-test-key-7f3a"

    def sonarr(self, records, status=200):
        import http.server
        import json as _json
        import threading
        seen = []

        class Answer(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                seen.append((self.path, self.headers.get("X-Api-Key")))
                body = _json.dumps({"page": 1, "pageSize": 250, "totalRecords": len(records), "records": records}).encode()
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *a):
                pass

        srv = http.server.HTTPServer(("127.0.0.1", 0), Answer)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        self.use("http://127.0.0.1:%d" % srv.server_port)
        return seen

    def use(self, url):
        self.http.stop()  # the real http_json, to the stub
        mc.mo.config.CFG["arr"] = {"sonarr": {"url": url}}
        mock.patch.dict(os.environ, {"SONARR_API_KEY": self.KEY}).start()

    @staticmethod
    def ep(season, number, aired="2024-03-01T02:00:00Z", monitored=True, has_file=False, show="/tv/The Office (US)"):
        return {"seasonNumber": season, "episodeNumber": number, "airDateUtc": aired, "monitored": monitored,
                "hasFile": has_file, "series": {"title": "The Office", "path": show}}

    def season_on_disk(self, n=9):
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="hevc")).start()
        for e in range(1, n + 1):  # E01 to E09 whole: the file names see nothing missing
            self.touch(self.lib["tv"] / "The Office (US)" / "Season 02" / ("The Office (US) - S02E%02d.mkv" % e))

    def test_a_missing_finale_and_a_monitored_special_are_found(self):
        self.season_on_disk()
        seen = self.sonarr([self.ep(2, 10), self.ep(0, 3)])
        tv_organizer.TV().scan()
        res = self.results()[-1]
        self.assertEqual(res["missing_from"], "sonarr")
        self.assertEqual(res["missing"], 2)
        self.assertEqual(res["missing_list"], [{"show": "The Office (US)", "season": 0, "episodes": [3]},
                                               {"show": "The Office (US)", "season": 2, "episodes": [10]}])
        self.assertTrue(seen and seen[0][1] == self.KEY and "/api/v3/wanted/missing" in seen[0][0])
        self.assertNotIn(self.KEY, seen[0][0], "the key goes in a header, never the address")

    def test_an_unaired_episode_isnt_counted(self):
        self.season_on_disk()
        self.sonarr([self.ep(2, 10), self.ep(2, 11, aired="2999-01-01T00:00:00Z"), self.ep(2, 12, aired=None)])
        tv_organizer.TV().scan()
        res = self.results()[-1]
        self.assertEqual((res["missing"], res["missing_list"][0]["episodes"]), (1, [10]))

    def test_an_unmonitored_episode_or_special_isnt_counted(self):
        self.season_on_disk()
        self.sonarr([self.ep(2, 10, monitored=False), self.ep(0, 1, monitored=False), self.ep(2, 4, has_file=True)])
        tv_organizer.TV().scan()
        res = self.results()[-1]
        self.assertEqual((res["missing_from"], res["missing"], res["missing_list"]), ("sonarr", 0, []))

    def test_sonarr_down_falls_back_to_the_gap_guess_and_says_so(self):
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="hevc")).start()
        for e in (1, 2, 5):
            self.touch(self.lib["tv"] / "Show" / "Season 01" / ("Show - S01E%02d.mkv" % e))
        import socket
        with socket.socket() as s:  # a port nothing answers on: Sonarr resting
            s.bind(("127.0.0.1", 0))
            port = s.getsockname()[1]
        self.use("http://127.0.0.1:%d" % port)
        tv_organizer.TV().scan()
        res = self.results()[-1]
        self.assertEqual((res["missing_from"], res["missing"], res["missing_list"]),
                         ("names", 2, [{"show": "Show", "season": 1, "episodes": [3, 4]}]))
        self.assertNotIn(self.KEY, self.out.getvalue())

    def test_sonarr_answering_an_error_falls_back_too(self):
        self.season_on_disk()
        self.sonarr([], status=401)
        tv_organizer.TV().scan()
        self.assertEqual(self.results()[-1]["missing_from"], "names")
        self.assertNotIn(self.KEY, self.out.getvalue())

    def test_no_key_means_the_file_names_and_sonarr_isnt_asked(self):
        self.season_on_disk()
        seen = self.sonarr([self.ep(2, 10)])
        del os.environ["SONARR_API_KEY"]
        tv_organizer.TV().scan()
        self.assertEqual((self.results()[-1]["missing_from"], seen), ("names", []))


class Posters(Base):
    """What Jellyfin shows with no poster, in this library only; Fetch posters asks it to look again."""

    ITEMS = {"Items": [
        {"Id": "a1", "Name": "Heat", "Path": "/media/movies/Heat (1995)/Heat (1995).mkv", "ImageTags": {"Primary": "x"}},
        {"Id": "b2", "Name": "Ronin", "Path": "/media/movies/Ronin (1998)/Ronin (1998).mkv", "ImageTags": {}},
        {"Id": "c3", "Name": "Alien", "Path": "/media/movies/Alien (1979).mkv"},
        {"Id": "d4", "Name": "Home video", "Path": "/media/home/Birthday.mkv"}]}  # another library

    def test_the_scan_counts_films_without_a_poster(self):
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="hevc")).start()
        self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        self.http_mock.return_value = self.ITEMS
        movies_organizer.Movies().scan()
        res = self.results()[-1]
        self.assertEqual((res["posterless"], res["posterless_list"]), (2, ["Alien", "Ronin"]))

    def test_fetch_asks_jellyfin_for_those_alone_and_replaces_nothing(self):
        self.http_mock.return_value = self.ITEMS
        self.assertTrue(movies_organizer.Movies().posters())
        posts = [c[0][1] for c in self.http_mock.call_args_list if c[0][0] == "POST"]
        self.assertEqual(len(posts), 2)
        self.assertTrue(posts[0].startswith("http://jf:8096/Items/c3/Refresh?") and "replaceAllImages=false" in posts[0], posts[0])
        self.assertIn("/Items/b2/Refresh?", posts[1])
        self.assertEqual(self.results()[-1]["asked"], 2)

    def test_without_jellyfin_the_scan_says_nothing_of_posters(self):
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="hevc")).start()
        with mock.patch.dict(os.environ, {"JELLYFIN_API_KEY": ""}):
            movies_organizer.Movies().scan()
            self.assertNotIn("posterless", self.results()[-1])
            with self.assertRaises(SystemExit):
                movies_organizer.Movies().posters()


class FakeProbe:
    """ffprobe answers by file name."""

    def __init__(self, table):
        self.table = table

    def __call__(self, path):
        for key, info in self.table.items():
            if key in Path(path).name:
                return info
        raise RuntimeError("ffprobe can't read %s" % Path(path).name)


class Movies(Base):
    def setUp(self):
        super().setUp()
        self.probe = FakeProbe({})
        mock.patch.object(mc, "ffprobe", side_effect=self.probe).start()

    def test_files_a_lean_download_and_pings_jellyfin(self):
        self.probe.table["Heat"] = facts_info(codec="hevc", size=3_000_000_000)
        dl = self.touch(self.tmp / "Downloads" / "Heat.1995.2160p.WEB.x265-GRP" / "Heat.1995.2160p.WEB.x265-GRP.mkv")
        self.touch(dl.with_name("Heat.1995.2160p.WEB.x265-GRP.en.srt"))
        self.assertTrue(movies_organizer.Movies().file([dl.parent]))
        final = self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv"
        self.assertTrue(final.exists())
        self.assertTrue((final.parent / "Heat (1995).en.srt").exists())
        method, url, body = self.http_mock.call_args[0][:3]
        self.assertEqual((method, url), ("POST", "http://jf:8096/Library/Media/Updated"))
        self.assertEqual(body["Updates"][0]["Path"], "/media/movies/Heat (1995)/Heat (1995).mkv")

    def test_a_film_already_there_with_its_accent_spelled_the_mac_way(self):
        # Copied from a Mac: Ame + accent + lie. On Linux or Windows a second folder would sit beside it.
        self.probe.table["Amelie"] = facts_info(codec="hevc", size=3_000_000_000)
        self.probe.table["Am\u00e9lie"] = facts_info(codec="hevc", size=3_000_000_000)
        (self.lib["movies"] / "Ame\u0301lie (2001)").mkdir()
        dl = self.touch(self.tmp / "Downloads" / "Am\u00e9lie.2001.1080p.mkv")
        self.assertTrue(movies_organizer.Movies().file([dl]))
        self.assertEqual([d.name for d in self.lib["movies"].iterdir() if not d.name.startswith(".")], ["Ame\u0301lie (2001)"])

    def test_a_duplicate_that_is_no_leaner_goes_to_the_trash(self):
        have = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        self.probe.table = {"Heat (1995).mkv": facts_info(codec="hevc", size=3_000_000_000),
                            "Heat.1995": facts_info(codec="h264", size=9_000_000_000)}
        dl = self.touch(self.tmp / "Downloads" / "Heat.1995.1080p.BluRay.x264.mkv")
        movies_organizer.Movies().file([dl])
        self.assertEqual(self.trashed, [str(dl)])
        self.assertTrue(have.exists())

    def test_a_scan_keeps_which_videos_it_could_not_open(self):
        heat = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        gone = self.touch(self.lib["movies"] / "Ronin (1998)" / "Ronin (1998).mkv")
        def kept():
            return json.loads(mc.state_file("movies").read_text())["unreadable"]
        movies_organizer.Movies().scan()
        self.assertEqual(kept(), sorted([str(heat), str(gone)]))
        self.assertEqual(self.results()[-1]["unreadable"], 2)
        self.probe.table["Heat"] = facts_info(codec="hevc", size=3_000_000_000)  # it opens now; the other one is gone
        gone.unlink()
        movies_organizer.Movies().scan()
        self.assertEqual(kept(), [])

    def test_a_library_copy_that_cannot_be_read_is_not_replaced(self):
        have = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        self.probe.table = {"Heat.1995": facts_info(codec="hevc", size=3_000_000_000)}  # the library's: unreadable
        dl = self.touch(self.tmp / "Downloads" / "Heat.1995.1080p.x265.mkv")
        self.assertFalse(movies_organizer.Movies().file([dl]), "it says there's something to look at")
        self.assertEqual(self.trashed, [])
        self.assertTrue(have.exists())
        self.assertTrue(dl.exists(), "the download stays where it is")

    def test_another_cut_is_neither_a_duplicate_nor_a_replacement(self):
        have = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        self.probe.table = {"Heat (1995).mkv": facts_info(codec="h264", duration=10200, size=9_000_000_000),
                            "Heat.1995": facts_info(codec="hevc", duration=12000, size=3_000_000_000)}
        dl = self.touch(self.tmp / "Downloads" / "Heat.1995.Extended.x265.mkv")
        self.assertFalse(movies_organizer.Movies().file([dl]))
        self.assertEqual(self.trashed, [], "neither the library's copy nor the download goes")
        self.assertTrue(have.exists())
        self.assertTrue(dl.exists())

    def test_a_second_version_kept_on_purpose_stays(self):
        # Jellyfin's and Plex's way of keeping two: Heat (1995) - Director's Cut.mkv beside Heat (1995).mkv.
        have = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        cut = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995) - Director's Cut.mkv")
        self.probe.table = {"Heat (1995).mkv": facts_info(codec="h264", size=9_000_000_000),
                            "Director": facts_info(codec="h264", size=9_000_000_000),
                            "Heat.1995": facts_info(codec="hevc", size=3_000_000_000)}
        dl = self.touch(self.tmp / "Downloads" / "Heat.1995.1080p.x265.mkv")
        self.assertTrue(movies_organizer.Movies().file([dl]))
        self.assertEqual(self.trashed, [str(have)], "the leaner download replaces its own version only")
        self.assertTrue(cut.exists())

    def test_a_leaner_duplicate_replaces_the_library_copy(self):
        have = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        self.probe.table = {"Heat (1995).mkv": facts_info(codec="h264", size=9_000_000_000),
                            "Heat.1995": facts_info(codec="av1", size=3_000_000_000)}
        dl = self.touch(self.tmp / "Downloads" / "Heat.1995.1080p.AV1.mkv")
        movies_organizer.Movies().file([dl])
        self.assertEqual(self.trashed, [str(have)])
        self.assertTrue((self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv").exists())
        result = self.results()[-1]
        self.assertEqual([a["from"] for a in result["put_aside"]], [str(have)], "Undo knows what it took the place of")
        self.assertEqual([p.name for p in have.parent.iterdir()], ["Heat (1995).mkv"], "no .tidy-new left")

    def test_a_replacement_that_cannot_be_moved_in_leaves_the_library_copy(self):
        # The library's copy went to the Trash first, so a move that failed (the media
        # drive full, or unplugged) left the library with neither copy.
        import errno
        have = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        self.probe.table = {"Heat (1995).mkv": facts_info(codec="h264", size=9_000_000_000),
                            "Heat.1995": facts_info(codec="av1", size=3_000_000_000)}
        dl = self.touch(self.tmp / "Downloads" / "Heat.1995.1080p.AV1.mkv")
        with mock.patch.object(mc, "move_file", side_effect=OSError(errno.ENOSPC, "No space left on device")):
            with self.assertRaises(OSError):
                movies_organizer.Movies().file([dl])
        self.assertTrue(have.exists(), "the library's copy stays")
        self.assertEqual(self.trashed, [])
        self.assertTrue(dl.exists())

    def test_a_bloated_download_goes_through_tdarr_first(self):
        self.probe.table["Heat"] = facts_info(codec="h264", audio=("truehd",), size=30_000_000_000)
        dl = self.touch(self.tmp / "Downloads" / "Heat.1995.1080p.BluRay.REMUX.mkv")
        movies_organizer.Movies().file([dl])
        stage = self.lib["movies"] / ".tidy-staging" / "Heat (1995)" / "Heat (1995).mkv"
        self.assertTrue(stage.exists())
        self.assertFalse((self.lib["movies"] / "Heat (1995)").exists(), "not in the library until it's shrunk")
        call = [c for c in self.http_mock.call_args_list if c[0][1].endswith("/api/v2/scan-files")][0]
        cfg = call[0][2]["data"]["scanConfig"]
        self.assertEqual(cfg["dbID"], "LIBM")
        self.assertEqual(cfg["arrayOrPath"], ["/media/movies/.tidy-staging/Heat (1995)/Heat (1995).mkv"])
        # Tdarr finishes: its copy is checked, filed, and the staged original trashed.
        out = self.touch(self.lib["movies"] / ".tdarr-output" / ".tidy-staging" / "Heat (1995)" / "Heat (1995).mkv")
        self.probe.table = {"Heat (1995).mkv": None}

        def probe(p):
            return facts_info(codec="hevc", size=8_000_000_000) if ".tdarr-output" in str(p) else \
                facts_info(codec="h264", size=30_000_000_000)
        mc.ffprobe.side_effect = probe
        eng = movies_organizer.Movies()
        eng.load()
        eng.lib = self.lib["movies"]
        # Tdarr's output mirrors the staged path under its output folder.
        self.http_mock.return_value = {"TranscodeDecisionMaker": "Transcode success"}
        with mock.patch.object(mc, "which", return_value=None):
            eng.collect()
        final = self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv"
        self.assertTrue(final.exists())
        self.assertFalse(out.exists())
        self.assertIn(str(stage), self.trashed)
        self.assertEqual(eng.state["pending"], {})


class Collect(Base):
    def test_tdarr_copy_replaces_the_original_and_subs_are_aligned(self):
        orig = self.touch(self.lib["tv"] / "Show" / "Season 01" / "Show - S01E01.mkv")
        srt = self.touch(orig.with_name("Show - S01E01.en.srt"))
        out = self.touch(self.lib["tv"] / ".tdarr-output" / "Show" / "Season 01" / "Show - S01E01.mkv")
        mc.save_state("tv", {"files": {str(orig): {"status": "queued", "size": 10}}, "pending": {}, "freed": 0, "history": []})
        sizes = {True: 1_000_000_000, False: 3_000_000_000}
        mock.patch.object(mc, "ffprobe", side_effect=lambda p: facts_info(
            codec="hevc" if ".tdarr-output" in str(p) or "tidy-new" in str(p) else "h264",
            size=sizes[".tdarr-output" in str(p)])).start()
        self.http_mock.return_value = {"TranscodeDecisionMaker": "Transcode success"}
        ran = []

        def fake_run(cmd, **kw):
            ran.append(cmd)
            Path(cmd[cmd.index("-o") + 1]).write_text("synced")
            return mock.Mock(returncode=0, stdout="", stderr="")
        with mock.patch.object(mc, "which", return_value="ffsubsync"), mock.patch.object(mc, "run", side_effect=fake_run):
            with mock.patch.object(mc, "trash_original", side_effect=mc.trash) as original:
                tv_organizer.TV().collect()
        original.assert_called_once_with(orig)  # where Library empties it, not a Mac drive's own Trash
        self.assertEqual(self.trashed, [str(orig)])
        self.assertTrue(orig.exists(), "the new copy took its place")
        self.assertFalse(out.exists())
        self.assertEqual(srt.read_text(), "synced")
        self.assertEqual(ran[0][:2], ["ffsubsync", str(orig)])
        res = self.results()[-1]
        self.assertEqual((res["replaced"], res["freed"]), (1, 2_000_000_000))

    def test_a_copy_that_runs_short_is_refused(self):
        orig = self.touch(self.lib["movies"] / "X (2001)" / "X (2001).mkv")
        out = self.touch(self.lib["movies"] / ".tdarr-output" / "X (2001)" / "X (2001).mkv")
        mc.save_state("movies", {"files": {str(orig): {"status": "queued", "size": 10}}, "pending": {}})
        mock.patch.object(mc, "ffprobe", side_effect=lambda p: facts_info(
            codec="hevc", duration=1800 if ".tdarr-output" in str(p) else 3600, size=1)).start()
        self.http_mock.return_value = {"TranscodeDecisionMaker": "Transcode success"}
        movies_organizer.Movies().collect()
        self.assertTrue(orig.exists())
        self.assertEqual(self.trashed, [str(out)], "only Tdarr's bad copy goes")
        self.assertEqual(mc.load_state("movies")["files"][str(orig)]["status"], "failed")


    def cannot_be_named(self):
        """The last rename fails, as when another program holds the file."""
        real = os.replace

        def replace(a, b, **kw):
            if ".tidy-new" in str(a):
                raise PermissionError(13, "held by another program")
            return real(a, b, **kw)
        p = mock.patch.object(os, "replace", side_effect=replace)
        p.start()
        self.addCleanup(p.stop)

    def test_a_copy_that_cannot_take_its_place_puts_the_original_back(self):
        orig = self.touch(self.lib["movies"] / "X (2001)" / "X (2001).mkv", size=300)
        out = self.touch(self.lib["movies"] / ".tdarr-output" / "X (2001)" / "X (2001).mkv", size=100)
        mc.save_state("movies", {"files": {str(orig): {"status": "queued", "size": 300}}, "pending": {}})
        mock.patch.object(mc, "ffprobe", side_effect=lambda p: facts_info(
            codec="hevc" if ".tdarr-output" in str(p) else "h264", size=Path(p).stat().st_size)).start()
        self.http_mock.return_value = {"TranscodeDecisionMaker": "Transcode success"}
        self.cannot_be_named()
        with self.assertRaises(OSError):
            movies_organizer.Movies().collect()
        self.assertEqual(self.trashed, [str(orig)])
        self.assertEqual([(p.name, p.stat().st_size) for p in orig.parent.iterdir()], [("X (2001).mkv", 300)],
                         "the film is back under its name, and nothing beside it")
        self.assertTrue(out.exists(), "the smaller copy waits for the next Collect")

    def test_a_download_that_cannot_take_its_place_puts_the_film_back(self):
        have = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv", size=300)
        mock.patch.object(mc, "ffprobe", side_effect=lambda p: facts_info(codec="h264", size=9_000_000_000)
                          if Path(p).name == have.name else facts_info(codec="av1", size=3_000_000_000)).start()
        dl = self.touch(self.tmp / "Downloads" / "Heat.1995.1080p.AV1.mkv", size=100)
        self.cannot_be_named()
        with self.assertRaises(OSError):
            movies_organizer.Movies().file([dl])
        self.assertEqual([(p.name, p.stat().st_size) for p in have.parent.iterdir()], [("Heat (1995).mkv", 300)])
        self.assertTrue(dl.exists(), "the download is where it was")


class TVFiling(Base):
    def test_multi_episode_and_anime(self):
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="hevc")).start()
        self.touch(self.lib["tv"] / "The Office (US)" / "Season 02" / ".keep")
        a = self.touch(self.tmp / "Downloads" / "The.Office.US.S02E01E02.1080p.mkv")
        b = self.touch(self.tmp / "Downloads" / "[SubsPlease] Frieren - 012-013 (1080p).mkv")
        tv_organizer.TV().file([a, b])
        self.assertTrue((self.lib["tv"] / "The Office (US)" / "Season 02" / "The Office (US) - S02E01-E02.mkv").exists())
        self.assertTrue((self.lib["tv"] / "Frieren" / "Frieren - 012-013.mkv").exists())
