"""Movies and TV: genres, duplicates, missing episodes, posters, filing, and Tdarr's queue."""
import io
import json
import os
import sys
import time
import unittest
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import video_engine as ve  # noqa: E402
import video_run  # noqa: E402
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
            tv_organizer.TV().collect()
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


class TVFiling(Base):
    def test_multi_episode_and_anime(self):
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="hevc")).start()
        self.touch(self.lib["tv"] / "The Office (US)" / "Season 02" / ".keep")
        a = self.touch(self.tmp / "Downloads" / "The.Office.US.S02E01E02.1080p.mkv")
        b = self.touch(self.tmp / "Downloads" / "[SubsPlease] Frieren - 012-013 (1080p).mkv")
        tv_organizer.TV().file([a, b])
        self.assertTrue((self.lib["tv"] / "The Office (US)" / "Season 02" / "The Office (US) - S02E01-E02.mkv").exists())
        self.assertTrue((self.lib["tv"] / "Frieren" / "Frieren - 012-013.mkv").exists())


class Tdarr(Base):
    def test_stack_and_calls(self):
        stack = mc.plugin_stack(gpu=True, keep_langs=["eng", "jpn"])
        ids = [p["id"] for p in stack]
        self.assertIn("Tdarr_Plugin_MC93_Migz1FFMPEG", ids)
        self.assertEqual(stack[1]["InputsDB"]["language"], "eng,jpn")
        self.assertIn("Tdarr_Plugin_MC93_Migz1FFMPEG_CPU", [p["id"] for p in mc.plugin_stack(False, None)])
        self.http_mock.return_value = {"TranscodeDecisionMaker": "Queued"}
        t = mc.Tdarr("http://tdarr:8265/", "k")
        self.assertEqual(t.status("/media/x.mkv"), "Queued")
        body = self.http_mock.call_args[0][2]
        self.assertEqual(body["data"]["docID"], "/media/x.mkv")
        self.assertEqual(self.http_mock.call_args[0][3], {"x-api-key": "k"})


class TdarrHanding(Base):
    """Films reach Tdarr: the ones that came in since the last scan, the ones it never took (handed
    again), and none it can't open."""

    def setUp(self):
        super().setUp()
        self.libs = [{"_id": "LIBM"}, {"_id": "LIBT"}]
        self.known = {}  # Tdarr's own record of each file, by its path there
        self.handed = []
        self.tdarr_takes = True
        self.staged = []  # Tdarr's Staging section
        self.verdicts = []  # what was done to a staged video, as Tdarr's page does it
        self.workers = {}  # what Tdarr's node is working on now, by worker
        self.cache = self.tmp / "Hobbies" / "tdarr-cache"
        self.cache.mkdir(parents=True)
        self.settings["tdarr"]["cache"] = str(self.cache)
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))
        mock.patch.object(video_run, "TAKE_WAIT", 0).start()

        def http(method, url, body=None, headers=None, timeout=None):
            data = (body or {}).get("data") or {}
            if url.endswith("/api/v2/get-nodes"):
                return {"n1": {"nodeName": "homelab", "workerLimits": {"transcodecpu": 1}, "workers": self.workers}}
            if url.endswith("/api/v2/scan-files"):
                cfg = data["scanConfig"]
                self.handed += cfg["arrayOrPath"]
                # As Tdarr 3 does (tried, Nov 6): a list of files is read only as its folder watcher
                # sends them; scanFindNew with a list reads none of them, and says nothing.
                if self.tdarr_takes and cfg.get("mode") == "scanFolderWatcher":
                    for p in cfg["arrayOrPath"]:
                        self.known.setdefault(p, {"TranscodeDecisionMaker": "Queued"})
                return {}
            if url.endswith("/api/v2/cruddb") and data.get("collection") == "StagedJSONDB":
                return self.staged
            if url.endswith("/api/v2/transcode-user-verdict"):
                self.verdicts.append((data["obj"]["_id"], data["verdict"]))
                if data["verdict"] == "reset":  # Requeue: out of Staging, back in Tdarr's queue
                    self.staged = [r for r in self.staged if r["_id"] != data["obj"]["_id"]]
                if data["verdict"] == "accept":  # Accept, or Retry copy: its copy is being put in place
                    for r in self.staged:
                        if r["_id"] == data["obj"]["_id"]:
                            r.update(status="accepted", handling="awaitingCopy")
                return "OK"
            if url.endswith("/api/v2/cruddb") and data.get("mode") == "getAll":
                return self.libs
            if url.endswith("/api/v2/cruddb") and data.get("collection") == "SettingsGlobalJSONDB":
                if data.get("mode") == "update":
                    self.globals.update(data["obj"])
                return dict(self.globals)
            if url.endswith("/api/v2/cruddb") and data.get("mode") == "getById":
                return self.known.get(data["docID"]) or {}
            return {}
        self.globals = {"_id": "globalsettings", "autoAcceptTranscodes": True}
        self.http_mock.side_effect = http
        mock.patch.object(mc, "ffprobe", side_effect=lambda p: facts_info(codec="h264", size=9_000_000_000)).start()

    def test_shrink_reads_the_films_added_since_the_scan(self):
        old = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        mc.save_state("movies", {"files": {str(old): {"status": "bloated", "size": 10}}, "pending": {}})
        # Radarr filed this one straight into the library after the scan.
        new = self.touch(self.lib["movies"] / "Dune (2021)" / "Dune (2021).mkv")
        movies_organizer.Movies().run()
        self.assertEqual(sorted(self.handed), ["/media/movies/Dune (2021)/Dune (2021).mkv", "/media/movies/Heat (1995)/Heat (1995).mkv"])
        files = mc.load_state("movies")["files"]
        self.assertEqual((files[str(old)]["status"], files[str(new)]["status"]), ("queued", "queued"))
        self.assertEqual(mc.ffprobe.call_count, 1, "a film read before isn't read again")

    def test_collect_has_tdarr_accept_what_it_finishes(self):
        # Weeks of "618 still with Tdarr" on a real Mac: every finished video was in Tdarr's
        # Staging section, waiting to be accepted. Collect turns that on, once, and says what to do with
        # the ones held already.
        f = self.touch(self.lib["tv"] / "Show" / "Season 01" / "Show - S01E01.mkv")
        mc.save_state("tv", {"files": {str(f): {"status": "queued", "queued_at": time.time()}}, "pending": {}})
        self.known["/media/tv/Show/Season 01/Show - S01E01.mkv"] = {"TranscodeDecisionMaker": "Queued"}
        self.globals["autoAcceptTranscodes"] = False
        tv_organizer.TV().collect()
        self.assertIs(self.globals["autoAcceptTranscodes"], True)
        self.assertIn("accepts them by itself now", self.out.getvalue())
        self.assertNotIn("Staged Files", self.out.getvalue(), "Library takes the ones it holds: nothing to do on Tdarr's page")
        self.out.truncate(0)
        self.out.seek(0)
        tv_organizer.TV().collect()
        self.assertNotIn("accepts them by itself", self.out.getvalue(), "said once, when it was off")

    def test_the_films_handed_are_the_ones_tdarr_has(self):
        # Shrink said "Tdarr has 4 videos in its queue", and Tdarr had none. Each film
        # handed is in Tdarr's own record after, as its folder watcher hands them.
        films = [self.touch(self.lib["movies"] / n / (n + ".mkv")) for n in ("Heat (1995)", "Dune (2021)")]
        movies_organizer.Movies().run()
        self.assertEqual(sorted(self.known), sorted("/media/movies/%s/%s.mkv" % (f.parent.name, f.parent.name) for f in films))
        self.assertIn("Tdarr has 2 videos in its queue", self.out.getvalue())

    def test_shrink_says_only_what_tdarr_took(self):
        # A Tdarr that records none of them is said, not counted as having them.
        self.tdarr_takes = False
        for n in ("Heat (1995)", "Dune (2021)"):
            self.touch(self.lib["movies"] / n / (n + ".mkv"))
        movies_organizer.Movies().run()
        out = self.out.getvalue()
        self.assertNotIn("videos in its queue", out)
        self.assertIn("Tdarr hasn't taken 2 of the videos handed to it", out)

    def test_shrink_says_when_tdarrs_library_is_gone(self):
        self.libs = [{"_id": "someone-elses"}]
        self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        with self.assertRaises(SystemExit):
            movies_organizer.Movies().run()
        self.assertEqual(self.handed, [])
        self.assertIn("Set up Tdarr again", self.out.getvalue())

    def test_a_film_tdarr_never_recorded_is_handed_again_then_left_for_shrink(self):
        self.tdarr_takes = False  # a Tdarr that never records it, however it's handed
        film = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        long_ago = time.time() - 3600
        mc.save_state("movies", {"files": {str(film): {"status": "queued", "size": 10, "queued_at": long_ago}}, "pending": {}})
        movies_organizer.Movies().collect()
        self.assertEqual(self.handed, ["/media/movies/Heat (1995)/Heat (1995).mkv"])
        rec = mc.load_state("movies")["files"][str(film)]
        self.assertEqual((rec["status"], rec["tries"]), ("queued", 2))
        self.assertEqual(self.results()[-1]["handed_again"], 1)
        movies_organizer.Movies().collect()
        self.assertEqual(len(self.handed), 1, "handed again only once it has had time to take it")
        st = mc.load_state("movies")
        st["files"][str(film)].update(queued_at=long_ago, tries=3)
        mc.save_state("movies", st)
        movies_organizer.Movies().collect()
        self.assertEqual(mc.load_state("movies")["files"][str(film)]["status"], "bloated", "Shrink hands it again")
        self.assertEqual(self.results()[-1]["not_taken"], 1)
        self.assertIn("Tdarr never took 1", self.out.getvalue())

    def test_a_film_tdarr_has_is_not_handed_again(self):
        film = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        self.known["/media/movies/Heat (1995)/Heat (1995).mkv"] = {"TranscodeDecisionMaker": "Queued"}
        mc.save_state("movies", {"files": {str(film): {"status": "queued", "size": 10, "queued_at": 0}}, "pending": {}})
        movies_organizer.Movies().collect()
        self.assertEqual(self.handed, [])

    def test_a_download_tdarr_never_took_is_filed_as_it_is(self):
        self.tdarr_takes = False  # a Tdarr that never records it, however it's handed
        stage = self.touch(self.lib["movies"] / ".tidy-staging" / "Heat (1995)" / "Heat (1995).mkv")
        dest = self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv"
        mc.save_state("movies", {"files": {}, "pending": {str(stage): {"dest": str(dest), "replaces": [], "since": time.time() - 3600}}})
        with mock.patch.object(mc, "which", return_value=None):
            movies_organizer.Movies().collect()
            self.assertEqual(self.handed, ["/media/movies/.tidy-staging/Heat (1995)/Heat (1995).mkv"])
            self.assertFalse(dest.exists())
            st = mc.load_state("movies")
            st["pending"][str(stage)].update(since=time.time() - 3600, tries=3)
            mc.save_state("movies", st)
            movies_organizer.Movies().collect()
        self.assertTrue(dest.exists(), "it doesn't stay hidden in the staging folder")
        self.assertEqual(mc.load_state("movies")["pending"], {})

    def copy_failed(self, path, job="N7E38r5", copy_there=False):
        """A row of Tdarr's Staging as a real Tdarr 3.11 gives it, for a video whose finished copy couldn't
        be put in place ("Copy failed" on its page): its copy was in a work folder in Tdarr's cache."""
        cached = "/temp/tdarr-workDir2-%s/%s-TdarrCacheFile-rxKE6nO.mkv" % (job, Path(path).stem)
        if copy_there:
            self.touch(self.cache / ("tdarr-workDir2-" + job) / Path(cached).name)
        lib = "LIBT" if path.startswith("/media/tv/") else "LIBM"
        row = {"_id": path, "status": "copyFailed", "workDir": "/temp/tdarr-workDir2-" + job,
               "lastCompletedCacheFile": {"_id": cached, "file": cached, "container": "mkv", "DB": lib},
               "originalLibraryFile": {"_id": path, "file": path, "container": "mp4", "DB": lib}}
        self.staged.append(row)
        # While a video is in Tdarr's Staging, its record says Queued, Copy failed or not (read Dec 3).
        self.known[path] = {"TranscodeDecisionMaker": "Queued"}
        return row

    def test_a_video_whose_shrunk_copy_was_lost_is_shrunk_again(self):
        # On a real Mac, about 180 rows of Tdarr's Staging said "Copy failed", their copies
        # cleared by Library's old leftover clearing. Tdarr's record of each says Queued, so Library
        # counted them "still with Tdarr" forever. Each goes back to Tdarr's queue as its page's
        # Requeue does, which takes its dead row out of Staging.
        ep = self.touch(self.lib["tv"] / "Show" / "Season 01" / "Show - S01E01.mkv")
        long_ago = time.time() - 3600
        mc.save_state("tv", {"files": {str(ep): {"status": "queued", "size": 10, "queued_at": long_ago}}, "pending": {}})
        self.copy_failed("/media/tv/Show/Season 01/Show - S01E01.mkv")
        tv_organizer.TV().collect()
        self.assertEqual(self.verdicts, [("/media/tv/Show/Season 01/Show - S01E01.mkv", "reset")])
        self.assertEqual(self.staged, [], "its dead row is gone from Tdarr's Staging")
        rec = mc.load_state("tv")["files"][str(ep)]
        self.assertEqual((rec["status"], rec["tries"]), ("queued", 2))
        self.assertGreater(rec["queued_at"], long_ago)
        self.assertEqual(self.results()[-1]["shrunk_again"], 1)
        self.assertIn("Shrinking 1 again", self.out.getvalue())
        # Lost again at once: it waits as long as a video handed for the first time.
        self.copy_failed("/media/tv/Show/Season 01/Show - S01E01.mkv")
        tv_organizer.TV().collect()
        self.assertEqual(len(self.verdicts), 1)
        # After a few tries it is left for Shrink, and said once.
        st = mc.load_state("tv")
        st["files"][str(ep)].update(queued_at=long_ago, tries=3)
        mc.save_state("tv", st)
        tv_organizer.TV().collect()
        self.assertEqual(mc.load_state("tv")["files"][str(ep)]["status"], "bloated")
        self.assertEqual(self.results()[-1]["copy_lost"], 1)
        self.assertIn("Tdarr lost its shrunk copy of 1 each time (Show - S01E01.mkv)", self.out.getvalue())
        self.out.truncate(0)
        self.out.seek(0)
        tv_organizer.TV().collect()
        self.assertNotIn("lost its shrunk copy", self.out.getvalue(), "said once")

    def test_a_lost_copy_whose_original_is_gone_is_let_go(self):
        ep = self.lib["tv"] / "Show" / "Season 01" / "Show - S01E02.mkv"
        mc.save_state("tv", {"files": {str(ep): {"status": "queued", "size": 10, "queued_at": 0}}, "pending": {}})
        self.copy_failed("/media/tv/Show/Season 01/Show - S01E02.mkv")
        tv_organizer.TV().collect()
        self.assertEqual(self.verdicts, [("/media/tv/Show/Season 01/Show - S01E02.mkv", "reset")])
        self.assertEqual(mc.load_state("tv")["files"], {})

    def test_a_copy_failed_whose_copy_is_still_there_is_not_shrunk_again(self):
        # Its copy can still be put in place (Tdarr's Retry copy): shrinking it again would waste hours.
        ep = self.touch(self.lib["tv"] / "Show" / "Season 01" / "Show - S01E03.mkv")
        mc.save_state("tv", {"files": {str(ep): {"status": "queued", "size": 10, "queued_at": 0}}, "pending": {}})
        self.copy_failed("/media/tv/Show/Season 01/Show - S01E03.mkv", copy_there=True)
        tv_organizer.TV().collect()
        self.assertNotIn(("/media/tv/Show/Season 01/Show - S01E03.mkv", "reset"), self.verdicts)
        self.assertEqual(self.verdicts, [("/media/tv/Show/Season 01/Show - S01E03.mkv", "accept")], "its copy is tried again")
        self.assertEqual(self.results()[-1]["waiting"], 1)

    def finished(self, path, job):
        """A row of Tdarr's Staging for a video it shrank and holds to be accepted (transcodeSuccess), its
        copy in its work folder, as a real Tdarr 3.11 gives it."""
        row = self.copy_failed(path, job, copy_there=True)
        row["status"] = "transcodeSuccess"
        return row

    def copied(self, path, lib_dir):
        """Tdarr put the accepted video's copy in place: its row leaves Staging, its record says so."""
        self.staged = [r for r in self.staged if r["_id"] != path]
        self.known[path] = {"TranscodeDecisionMaker": "Transcode success"}
        rel = Path(path).relative_to("/media/" + lib_dir.name.lower())
        self.touch(lib_dir / ".tdarr-output" / rel.parent / (rel.stem + ".mkv"), size=5)

    def test_library_accepts_what_tdarr_staged_one_at_a_time(self):
        # On a real Mac, 191 finished videos held in Tdarr's Staging; accepted all at once on
        # its page, their copies failed. Library accepts them itself, one at a time (read from a real
        # Tdarr 3.11, Dec 3: an accepted row is "accepted" while its copy is put in place, then leaves).
        eps = [self.touch(self.lib["tv"] / "Show" / "Season 01" / ("Show - S01E0%d.mkv" % i), size=100) for i in (1, 2)]
        paths = ["/media/tv/Show/Season 01/Show - S01E0%d.mkv" % i for i in (1, 2)]
        mc.save_state("tv", {"files": {str(e): {"status": "queued", "size": 100, "queued_at": time.time()} for e in eps},
                             "pending": {}})
        for i, p in enumerate(paths):
            self.finished(p, job="JOB%d" % i)
        with mock.patch.object(mc, "ffprobe", side_effect=lambda p: facts_info(codec="hevc", size=Path(p).stat().st_size)):
            tv_organizer.TV().collect()
            self.assertEqual(self.verdicts, [(paths[0], "accept")])
            tv_organizer.TV().collect()
            self.assertEqual(len(self.verdicts), 1, "the second waits while the first is copied")
            self.copied(paths[0], self.lib["tv"])
            tv_organizer.TV().collect()
        self.assertEqual(self.verdicts, [(paths[0], "accept"), (paths[1], "accept")])
        self.assertEqual(self.results()[-1]["replaced"], 1, "the first is collected as any finished video is")
        self.assertEqual(self.results()[-1]["accepted"], 1)

    def test_a_copy_failed_is_tried_again_later_not_dropped(self):
        # One at a time, retried, worked where 191 at once failed on a real drive.
        ep = self.touch(self.lib["tv"] / "Show" / "Season 01" / "Show - S01E01.mkv")
        path = "/media/tv/Show/Season 01/Show - S01E01.mkv"
        mc.save_state("tv", {"files": {str(ep): {"status": "queued", "size": 10, "queued_at": time.time()}}, "pending": {}})
        row = self.finished(path, job="JOB1")
        now = [time.time()]
        with mock.patch.object(ve.time, "time", side_effect=lambda: now[0]):
            tv_organizer.TV().collect()
            self.assertEqual(self.verdicts, [(path, "accept")])
            row.update(status="copyFailed", handling="false")  # Tdarr couldn't put it in place
            tv_organizer.TV().collect()
            self.assertEqual(len(self.verdicts), 1, "not tried again at once")
            for n in range(2, 6):
                now[0] += ve.RETRY_COPY_AFTER
                tv_organizer.TV().collect()
                self.assertEqual(len(self.verdicts), n, "tried again later, each time")
                self.assertEqual(self.verdicts[-1], (path, "accept"))
                row.update(status="copyFailed", handling="false")
        self.assertEqual(self.out.getvalue().count("Tdarr can't put its copy of Show - S01E01.mkv in place"), 1, "said once")
        self.assertIn(path, mc.load_state("tv")["accepting"], "never dropped")

    def test_a_row_stuck_copying_holds_the_others_for_a_while_only(self):
        paths = ["/media/tv/Show/Season 01/Show - S01E0%d.mkv" % i for i in (1, 2)]
        for i, p in enumerate(paths):
            self.finished(p, job="JOB%d" % i)
        self.staged[0].update(status="accepted", handling="copying")  # Tdarr stopped mid-copy
        now = [time.time()]
        with mock.patch.object(ve.time, "time", side_effect=lambda: now[0]):
            tv_organizer.TV().collect()
            self.assertEqual(self.verdicts, [])
            now[0] += mc.LEFTOVER_AFTER
            tv_organizer.TV().collect()
        self.assertEqual(self.verdicts, [(paths[1], "accept")])

    def test_a_row_of_the_other_library_stuck_copying_holds_this_one_for_a_while_only(self):
        self.finished("/media/tv/Show/Season 01/Show - S01E01.mkv", job="JOB1")
        self.finished("/media/movies/Heat (1995)/Heat (1995).mkv", job="JOB2")
        self.staged[0].update(status="accepted", handling="copying")
        now = [time.time()]
        with mock.patch.object(ve.time, "time", side_effect=lambda: now[0]):
            movies_organizer.Movies().collect()
            self.assertEqual(self.verdicts, [], "one at a time across Tdarr")
            now[0] += mc.LEFTOVER_AFTER
            movies_organizer.Movies().collect()
        self.assertEqual(self.verdicts, [("/media/movies/Heat (1995)/Heat (1995).mkv", "accept")])

    def test_only_its_own_librarys_rows_are_accepted(self):
        self.finished("/media/movies/Heat (1995)/Heat (1995).mkv", job="JOB1")
        tv_organizer.TV().collect()
        self.assertEqual(self.verdicts, [])
        movies_organizer.Movies().collect()
        self.assertEqual(self.verdicts, [("/media/movies/Heat (1995)/Heat (1995).mkv", "accept")])

    def worker(self, path, percent, eta, started):
        """A worker of Tdarr's node as get-nodes gives it, read from a real Tdarr 3.11 mid-transcode (Dec 3):
        its file by its path there, how far it is, and its ETA ("Calc..." until it can say)."""
        return {"_id": "w-" + Path(path).stem, "workerType": "transcodecpu", "idle": False, "file": path,
                "percentage": percent, "fps": 9, "ETA": eta, "status": "Processing", "startTime": int(started * 1000)}

    def test_collect_says_what_tdarr_is_shrinking_and_roughly_when_all_are_done(self):
        # A real Tdarr: 431 queued, one worker, "next finishes in 3h 54m" on its page alone.
        eps = [self.touch(self.lib["tv"] / "Show" / "Season 01" / ("Show - S01E0%d.mkv" % i)) for i in (1, 2, 3)]
        mc.save_state("tv", {"files": {str(e): {"status": "queued", "size": 10, "queued_at": 1e9} for e in eps}, "pending": {}})
        now = 2e9
        self.workers = {"a": self.worker("/media/tv/Show/Season 01/Show - S01E01.mkv", 40.0, "0:30:00", now - 1200),
                        "b": self.worker("/media/movies/Heat (1995)/Heat (1995).mkv", 10.0, "2:00:00", now - 600)}
        with mock.patch.object(ve.time, "time", return_value=now):
            tv_organizer.TV().collect()
        got = mc.load_state("tv")["shrinking"]
        self.assertEqual(got["on"], [{"name": "Show - S01E01", "percent": 40, "done_at": now + 1800}], "the other library's is not its")
        self.assertEqual(got["left"], 3)
        self.assertEqual(got["each"], 3000, "the one it is on: 20 minutes so far and 30 to go")
        self.assertEqual(got["done_at"], now + 1800 + 2 * 3000, "the two after it, one at a time")
        self.assertEqual(got["at"], now)

    def test_how_long_each_takes_is_kept_between_videos(self):
        ep = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        other = self.touch(self.lib["movies"] / "Dune (2021)" / "Dune (2021).mkv")
        mc.save_state("movies", {"files": {str(p): {"status": "queued", "size": 10, "queued_at": 1e9} for p in (ep, other)},
                                 "pending": {}})
        now = 2e9
        self.workers = {"a": self.worker("/media/movies/Heat (1995)/Heat (1995).mkv", 50.0, "1:00:00", now - 3600)}
        with mock.patch.object(ve.time, "time", return_value=now):
            movies_organizer.Movies().collect()
        # Between two videos: none on, and the rest at the pace measured.
        self.workers = {}
        with mock.patch.object(ve.time, "time", return_value=now + 600):
            movies_organizer.Movies().collect()
        got = mc.load_state("movies")["shrinking"]
        self.assertEqual(got["on"], [])
        self.assertEqual(got["each"], 7200)
        self.assertEqual(got["done_at"], now + 600 + 2 * 7200)

    def test_a_video_just_started_says_nothing_of_when(self):
        # Tdarr's ETA reads "Calc..." at first, and a video a few seconds in says little of its pace.
        ep = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        mc.save_state("movies", {"files": {str(ep): {"status": "queued", "size": 10, "queued_at": 1e9}}, "pending": {}})
        now = 2e9
        self.workers = {"a": self.worker("/media/movies/Heat (1995)/Heat (1995).mkv", 0.0, "Calc...", now - 5)}
        with mock.patch.object(ve.time, "time", return_value=now):
            movies_organizer.Movies().collect()
        got = mc.load_state("movies")["shrinking"]
        self.assertEqual(got["on"], [{"name": "Heat (1995)", "percent": 0, "done_at": None}])
        self.assertIsNone(got["each"])
        self.assertIsNone(got["done_at"])

    def test_nothing_with_tdarr_says_nothing_is_shrinking(self):
        mc.save_state("movies", {"files": {}, "pending": {}, "shrinking": {"at": 1, "on": [], "left": 4}})
        movies_organizer.Movies().collect()
        self.assertNotIn("shrinking", mc.load_state("movies"))

    def test_tdarrs_eta_is_read_in_hours_minutes_and_seconds(self):
        self.assertEqual(ve.eta_seconds("3:54:12"), 3 * 3600 + 54 * 60 + 12)
        self.assertEqual(ve.eta_seconds("0:01:48"), 108)
        self.assertEqual(ve.eta_seconds("1:02"), 62)
        for odd in ("Calc...", "", None, "soon", "-1:00:00"):
            self.assertIsNone(ve.eta_seconds(odd), odd)

    def test_staged_rows_wait_while_tdarr_does_not_answer(self):
        self.finished("/media/tv/Show/Season 01/Show - S01E01.mkv", job="JOB1")
        mock.patch.object(mc.Tdarr, "staged", return_value=None).start()
        tv_organizer.TV().collect()
        self.assertEqual(self.verdicts, [])

    def test_a_download_whose_shrunk_copy_was_lost_is_shrunk_again(self):
        stage = self.touch(self.lib["movies"] / ".tidy-staging" / "Heat (1995)" / "Heat (1995).mkv")
        dest = self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv"
        mc.save_state("movies", {"files": {}, "pending": {str(stage): {"dest": str(dest), "replaces": [], "since": time.time() - 3600}}})
        self.copy_failed("/media/movies/.tidy-staging/Heat (1995)/Heat (1995).mkv")
        movies_organizer.Movies().collect()
        self.assertEqual(self.verdicts, [("/media/movies/.tidy-staging/Heat (1995)/Heat (1995).mkv", "reset")])
        rec = mc.load_state("movies")["pending"][str(stage)]
        self.assertEqual(rec["tries"], 2)
        self.assertFalse(dest.exists(), "it waits for its new copy")
        # Lost each time: after a few tries it is filed as it is, not hidden in the staging folder.
        self.copy_failed("/media/movies/.tidy-staging/Heat (1995)/Heat (1995).mkv")
        st = mc.load_state("movies")
        st["pending"][str(stage)].update(since=time.time() - 3600, tries=3)
        mc.save_state("movies", st)
        with mock.patch.object(mc, "which", return_value=None):
            movies_organizer.Movies().collect()
        self.assertEqual(len(self.verdicts), 1)
        self.assertTrue(dest.exists())
        self.assertEqual(mc.load_state("movies")["pending"], {})

    def test_a_library_tdarr_cannot_open_is_said_not_handed(self):
        other = self.tmp / "Elsewhere" / "Films"
        film = self.touch(other / "Heat (1995)" / "Heat (1995).mkv")
        self.settings["movies"]["library"] = str(other)
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))
        movies_organizer.Movies().run()
        self.assertEqual(self.handed, [])
        self.assertEqual(mc.load_state("movies")["files"][str(film)]["status"], "bloated")
        self.assertIn("Tdarr can't open 1 video", self.out.getvalue())


class TdarrSignIn(unittest.TestCase):
    """Tdarr's accounts: a 401 signs in with the homelab's login and asks again; without one, it says
    where the login goes, plainly."""

    def tdarr(self, answers, user="homelab", password="pw"):
        calls = []
        def http_json(method, url, body=None, headers=None, timeout=30, **kw):
            calls.append((method, url.split("8265")[1], dict(headers or {}), body))
            ans = answers.pop(0)
            if isinstance(ans, Exception):
                raise ans
            return ans
        mock.patch.object(mc, "http_json", side_effect=http_json).start()
        self.addCleanup(mock.patch.stopall)
        return mc.Tdarr("http://localhost:8265", "", user, password), calls

    def test_signs_in_and_asks_again(self):
        td, calls = self.tdarr([RuntimeError("POST http://localhost:8265/api/v2/cruddb answered 401"), {"token": "tok"}, [{"name": "Films"}]])
        self.assertEqual(td.libraries(), [{"name": "Films"}])
        self.assertEqual([c[1] for c in calls], ["/api/v2/cruddb", "/api/v2/public/auth/login", "/api/v2/cruddb"])
        self.assertEqual(calls[1][3], {"username": "homelab", "password": "pw"})
        self.assertEqual(calls[2][2].get("Authorization"), "Bearer tok")

    def test_without_a_login_it_says_where_it_goes(self):
        td, calls = self.tdarr([RuntimeError("POST http://localhost:8265/api/v2/cruddb answered 401")], user="", password="")
        with self.assertRaises(mc.Expected) as e:
            td.libraries()
        self.assertIn("TDARR_USER and TDARR_PASSWORD", str(e.exception))
        self.assertEqual(len(calls), 1)

    def test_a_refused_login_is_said(self):
        td, _ = self.tdarr([RuntimeError("POST http://localhost:8265/api/v2/cruddb answered 401"),
                            RuntimeError("POST http://localhost:8265/api/v2/public/auth/login answered 401")])
        with self.assertRaises(mc.Expected) as e:
            td.libraries()
        self.assertIn("refused TDARR_USER", str(e.exception))

    def test_asking_for_a_sign_in_is_answering(self):
        td, _ = self.tdarr([RuntimeError("GET http://localhost:8265/api/v2/status answered 401")])
        self.assertTrue(td.ok())
        td, _ = self.tdarr([RuntimeError("can't reach http://localhost:8265/api/v2/status (refused)")])
        self.assertFalse(td.ok())

    def test_an_idle_node_gets_a_worker(self):
        nodes = {"n1": {"nodeName": "homelab", "workerLimits": {"transcodecpu": 0, "transcodegpu": 0, "healthcheckcpu": 1}},
                 "n2": {"nodeName": "busy", "workerLimits": {"transcodecpu": 1}}}
        td, calls = self.tdarr([nodes, None], user="", password="")
        self.assertEqual(td.pace_workers(gpu=False, want=1), [("homelab", 0)])
        self.assertEqual(calls[1][1], "/api/v2/alter-worker-limit")
        self.assertEqual(calls[1][3], {"data": {"nodeID": "n1", "process": "increase", "workerType": "transcodecpu"}})
        self.assertEqual(len(calls), 2, "a node already at the pace is left as it is")
        td, calls = self.tdarr([nodes, None], user="", password="")
        td.pace_workers(gpu=True, want=1)
        self.assertEqual(calls[1][3]["data"]["workerType"], "transcodegpu", "on the graphics card when there is one")
        td, calls = self.tdarr([nodes], user="", password="")
        self.assertEqual(td.pace_workers(gpu=False, want=1, apply=False), [("homelab", 0)])
        self.assertEqual(len(calls), 1, "a preview changes nothing")

    def test_fast_raises_each_node_to_two(self):
        # Gentle or fast in place of Tdarr's worker numbers, which mean little to a person: fast is two videos at a time, on every node.
        nodes = {"n1": {"nodeName": "homelab", "workerLimits": {"transcodecpu": 1, "transcodegpu": 0}},
                 "n2": {"nodeName": "spare", "workerLimits": {"transcodecpu": 0}}}
        td, calls = self.tdarr([nodes, None, None, None], user="", password="")
        self.assertEqual(td.pace_workers(gpu=False, want=2), [("homelab", 1), ("spare", 0)])
        self.assertEqual([(c[3]["data"]["nodeID"], c[3]["data"]["process"]) for c in calls[1:]],
                         [("n1", "increase"), ("n2", "increase"), ("n2", "increase")])

    def test_gentle_lowers_a_node_to_one_from_the_other_kind_first(self):
        # Back to gentle: lowered one at a time (Tdarr finishes a video it is on: tried on a real Tdarr
        # 3.11, two on, lowered to one, both finished); a graphics worker set on Tdarr's page on a
        # machine without one goes first.
        nodes = {"n1": {"nodeName": "homelab", "workerLimits": {"transcodecpu": 2, "transcodegpu": 1}}}
        td, calls = self.tdarr([nodes, None, None], user="", password="")
        self.assertEqual(td.pace_workers(gpu=False, want=1), [("homelab", 3)])
        self.assertEqual([(c[3]["data"]["process"], c[3]["data"]["workerType"]) for c in calls[1:]],
                         [("decrease", "transcodegpu"), ("decrease", "transcodecpu")])

    def test_the_pace_is_fast_unless_gentle(self):
        for pace, want in (("fast", "fast"), ("gentle", "gentle"), ("GENTLE ", "gentle"), ("", "fast"), ("slow", "fast")):
            with mock.patch.dict(mc.mo.config.CFG, {"tdarr": {"pace": pace}}):
                self.assertEqual(mc.tdarr_pace(), want, pace)
        self.assertEqual(mc.PACES, {"gentle": 1, "fast": 2})

    def test_finished_videos_are_accepted_by_tdarr_itself(self):
        # On a real Mac, Tdarr held 191 finished videos for someone to accept (Auto accept
        # successful transcodes, off in a new Tdarr), so Tidy Up never got them back.
        td, calls = self.tdarr([{"_id": "globalsettings", "autoAcceptTranscodes": False}, {}], user="", password="")
        self.assertTrue(td.accept_transcodes())
        self.assertEqual(calls[0][3]["data"], {"collection": "SettingsGlobalJSONDB", "mode": "getById", "docID": "globalsettings"})
        self.assertEqual(calls[1][3]["data"], {"collection": "SettingsGlobalJSONDB", "mode": "update", "docID": "globalsettings",
                                               "obj": {"autoAcceptTranscodes": True}})
        td, calls = self.tdarr([{"_id": "globalsettings", "autoAcceptTranscodes": True}], user="", password="")
        self.assertFalse(td.accept_transcodes())
        self.assertEqual(len(calls), 1, "on already: left as it is")
        td, calls = self.tdarr([{"_id": "globalsettings", "autoAcceptTranscodes": False}], user="", password="")
        self.assertTrue(td.accept_transcodes(apply=False))
        self.assertEqual(len(calls), 1, "a preview changes nothing")

    def test_tdarr_not_running_is_said_plainly(self):
        td, _ = self.tdarr([RuntimeError("can't reach http://localhost:8265/api/v2/cruddb ([Errno 61] Connection refused)")], user="", password="")
        with self.assertRaises(mc.Expected) as e:
            td.status("/media/tv/x.mkv")
        self.assertIn("Tdarr isn't answering at http://localhost:8265: start it from Home", str(e.exception))

    def test_an_expected_stop_is_said_plainly(self):
        out = io.StringIO()
        with mock.patch.object(sys, "stdout", out), self.assertRaises(SystemExit):
            mc.run_main(lambda: (_ for _ in ()).throw(mc.Expected(mc.Tdarr.SIGN_IN)))
        self.assertIn("Tdarr asks for a sign-in", out.getvalue())
        self.assertNotIn("Something unexpected", out.getvalue())


class TdarrLeftovers(Base):
    """81 GB in Tdarr's cache, 33 work folders from jobs that never finished (Tdarr
    was stopped mid-video, each time leaving its copy). Tidy Up clears Tdarr's own work folders that
    nothing has touched for a while, and only when Tdarr isn't working on anything; nothing else in
    the cache, and nothing through a link."""

    def setUp(self):
        super().setUp()
        self.cache = self.tmp / "Hobbies" / "tdarr-cache"
        self.cache.mkdir()
        self.settings["tdarr"]["cache"] = str(self.cache)
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))
        self.workers = {}  # what Tdarr's node is doing now, by worker
        self.staged = []  # what Tdarr holds in its Staging section
        self.answers = True

        def http(method, url, body=None, headers=None, timeout=None):
            if not self.answers:
                raise RuntimeError("can't reach %s" % url)
            if url.endswith("/api/v2/get-nodes"):
                return {"n1": {"nodeName": "homelab", "workerLimits": {"transcodecpu": 1}, "workers": self.workers}}
            if url.endswith("/api/v2/cruddb") and ((body or {}).get("data") or {}).get("collection") == "StagedJSONDB":
                return self.staged
            if url.endswith("/api/v2/cruddb") and ((body or {}).get("data") or {}).get("mode") == "getAll":
                return [{"_id": "LIBM"}, {"_id": "LIBT"}]
            return {}
        self.http_mock.side_effect = http
        mock.patch.object(mc, "ffprobe", side_effect=lambda p: facts_info(codec="hevc", size=1_000)).start()
        hours = 3600
        self.old = [self.touch(self.cache / ("tdarr-workDir2-%s" % n) / "S01E01-TdarrCacheFile.mkv", size=5000, age=6 * hours)
                    for n in ("KW12VoA", "qnxfeK9")]
        # One a worker is writing now: its folder is old, its file isn't.
        self.fresh = self.touch(self.cache / "tdarr-workDir2-T3kVYTM" / "S01E04-TdarrCacheFile.mkv", size=700)
        os.utime(str(self.fresh.parent), (time.time() - 6 * hours,) * 2)
        self.other = self.touch(self.cache / "not-tdarrs" / "keep.mkv", size=10, age=6 * hours)
        self.loose = self.touch(self.cache / "tdarr-workDir2-loose.txt", size=10, age=6 * hours)
        elsewhere = self.touch(self.tmp / "elsewhere" / "keep.mkv", size=10, age=6 * hours)
        self.link = self.cache / "tdarr-workDir2-link"
        try:
            self.link.symlink_to(elsewhere.parent, target_is_directory=True)
        except OSError:
            self.link = None  # Windows without the right to make links
        self.elsewhere = elsewhere

    def left(self):
        return sorted(p.name for p in self.cache.iterdir())

    def kept_safe(self):
        self.assertTrue(self.fresh.exists(), "a work folder still being written was removed")
        self.assertTrue(self.other.exists() and self.loose.exists(), "something not Tdarr's work folder was removed")
        self.assertTrue(self.elsewhere.exists(), "a link was followed")

    def test_old_leftovers_are_cleared_when_tdarr_is_idle(self):
        movies_organizer.Movies().collect()
        for p in self.old:
            self.assertFalse(p.parent.exists(), "%s was left" % p.parent.name)
        self.kept_safe()
        self.assertIn("Cleared 2 of Tdarr's unfinished work folders", self.out.getvalue())

    def test_shrink_clears_them_first(self):
        movies_organizer.Movies().run()
        self.assertFalse(any(p.parent.exists() for p in self.old))
        self.kept_safe()

    def test_nothing_is_cleared_while_a_worker_is_busy(self):
        self.workers = {"w1": {"file": "/media/tv/Show/S01E04.mkv", "percentage": 40}}
        before = self.left()
        movies_organizer.Movies().collect()
        self.assertEqual(self.left(), before)
        self.assertNotIn("Cleared", self.out.getvalue())

    def test_a_tdarr_that_is_not_running_keeps_its_folders_until_it_can_say(self):
        # Changed Dec 2: these went too, and with them finished videos waiting in Tdarr's Staging, which
        # a Tdarr that doesn't answer can't name. They go once it answers with nothing staged.
        self.answers = False
        self.assertEqual(mc.clear_tdarr_leftovers(mc.Tdarr("http://tdarr:8265")), (0, 0))
        self.assertTrue(all(p.exists() for p in self.old))
        self.answers = True
        n, freed = mc.clear_tdarr_leftovers(mc.Tdarr("http://tdarr:8265"))
        self.assertEqual((n, freed), (2, 10000))
        self.kept_safe()

    def test_nothing_is_cleared_while_tdarr_holds_a_finished_video_to_accept(self):
        # On a real Mac, Library cleared the work folders of videos waiting in Tdarr's Staging,
        # and each, accepted, said "Copy failed": shrunk for nothing.
        self.staged = [{"_id": "/media/tv/Show/S01E01.mkv"}]
        before = self.left()
        movies_organizer.Movies().collect()
        self.assertEqual(self.left(), before)
        self.assertNotIn("Cleared", self.out.getvalue())
        self.staged = []
        movies_organizer.Movies().collect()
        self.assertIn("Cleared 2 of Tdarr's unfinished work folders", self.out.getvalue())

    def test_a_copy_failed_row_does_not_hold_clearing_for_good(self):
        # About 180 "Copy failed" rows on a real Mac: their copies are gone, so accepting
        # them brings nothing back. They don't keep the leftovers from going; a live row does.
        gone = "/temp/tdarr-workDir2-N7E38r5/S01E02-TdarrCacheFile-rxKE6nO.mkv"
        self.staged = [{"_id": "/media/tv/Show/S01E02.mkv", "status": "copyFailed", "lastCompletedCacheFile": {"file": gone}},
                       {"_id": "/media/tv/Show/S01E03.mkv", "status": "copyFailed", "lastCompletedCacheFile": {}},
                       {"_id": "/media/tv/Show/S01E05.mkv", "status": "transcodeSuccess",
                        "lastCompletedCacheFile": {"file": "/temp/tdarr-workDir2-gone000/S01E05-TdarrCacheFile.mkv"}}]
        movies_organizer.Movies().collect()
        self.assertIn("Cleared 2 of Tdarr's unfinished work folders", self.out.getvalue())
        self.kept_safe()

    def test_a_staged_copy_still_on_the_drive_holds_clearing(self):
        for status in ("transcodeSuccess", "copyFailed"):
            # Its copy can still be accepted (or its copy retried), so its work folder isn't cleared.
            live = "/temp/%s/S01E01-TdarrCacheFile.mkv" % self.old[0].parent.name
            self.staged = [{"_id": "/media/tv/Show/S01E01.mkv", "status": status, "lastCompletedCacheFile": {"file": live}}]
            before = self.left()
            movies_organizer.Movies().collect()
            self.assertEqual(self.left(), before, status)
            self.assertNotIn("Cleared", self.out.getvalue())

    def test_nothing_without_a_cache_or_with_a_missing_one(self):
        self.assertEqual(mc.clear_tdarr_leftovers(mc.Tdarr("http://tdarr:8265"), cache=""), (0, 0))
        self.assertEqual(mc.clear_tdarr_leftovers(mc.Tdarr("http://tdarr:8265"), cache=str(self.tmp / "unplugged")), (0, 0))
        self.assertTrue(all(p.exists() for p in self.old))


class TdarrOnBattery(Base):
    """On battery the homelab holds Tdarr's workers at nought so it finishes its video and starts no
    other: collecting its work every few minutes doesn't give it a worker back then, only on power."""

    def setUp(self):
        super().setUp()
        self.raised = []
        self.limit = 0

        def http(method, url, body=None, headers=None, timeout=None):
            if url.endswith("/api/v2/get-nodes"):
                return {"n1": {"nodeName": "homelab", "workerLimits": {"transcodecpu": self.limit}, "workers": {}}}
            if url.endswith("/api/v2/alter-worker-limit"):
                self.raised.append(body["data"])
            return {}
        self.http_mock.side_effect = http
        film = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        mc.save_state("movies", {"files": {str(film): {"status": "queued", "size": 10, "queued_at": time.time()}}, "pending": {}})

    def test_no_worker_given_on_battery(self):
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_ALLOW_BATTERY": ""}), mock.patch.object(mc, "on_battery", return_value=True):
            movies_organizer.Movies().collect()
        self.assertEqual(self.raised, [])

    def test_a_worker_given_on_power(self):
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_ALLOW_BATTERY": ""}), mock.patch.object(mc, "on_battery", return_value=False):
            movies_organizer.Movies().collect()
        self.assertEqual([r["process"] for r in self.raised], ["increase", "increase"], "fast unless gentle: two")

    def collect_at(self, pace, limit):
        self.limit = limit
        with mock.patch.dict(mc.mo.config.CFG["tdarr"], {"pace": pace}), mock.patch.dict(os.environ, {"HOMELAB_MEDIA_ALLOW_BATTERY": ""}), \
                mock.patch.object(mc, "on_battery", return_value=False):
            movies_organizer.Movies().collect()
        return [r["process"] for r in self.raised]

    def test_fast_shrinks_two_at_a_time(self):
        self.assertEqual(self.collect_at("fast", 1), ["increase"])
        self.assertIn("shrinks two videos at a time now (fast)", self.out.getvalue())

    def test_gentle_goes_back_to_one(self):
        self.assertEqual(self.collect_at("gentle", 2), ["decrease"])
        self.assertIn("shrinks one video at a time now (gentle)", self.out.getvalue())

    def test_a_node_at_the_pace_is_left_alone(self):
        self.assertEqual(self.collect_at("fast", 2), [])
        self.assertEqual(self.collect_at("gentle", 1), [])

    def test_the_pace_waits_on_battery(self):
        self.limit = 1
        with mock.patch.dict(mc.mo.config.CFG["tdarr"], {"pace": "fast"}), mock.patch.dict(os.environ, {"HOMELAB_MEDIA_ALLOW_BATTERY": ""}), \
                mock.patch.object(mc, "on_battery", return_value=True):
            movies_organizer.Movies().collect()
        self.assertEqual(self.raised, [])
