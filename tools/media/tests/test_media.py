"""Tidy Up's Python engines, with every outside program stubbed: no ffmpeg, ffprobe, Docker, Tdarr,
media server, LRCLIB or Calibre is run, and no real library is touched (everything is in a temporary
folder). Run with: python3 -m unittest discover -s tools/media/tests"""
import ast
import hashlib
import os
import re
import shutil
import sys
import unittest
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import video_engine as ve  # noqa: E402
import movies_organizer  # noqa: E402
import tv_organizer  # noqa: E402
import music_tidy_album  # noqa: E402
import music_tidy_file  # noqa: E402
import music_tidy_lyrics  # noqa: E402
import music_setup  # noqa: E402
from media_testbase import Base, facts_info  # noqa: E402

# The two organizers came from outside, and change only on purpose: any edit shows here first. They carry their
# Windows fixes (pausing the apps under Docker Desktop, beets on this machine) and N28's pinned beets setup (Python
# 3.10 or newer, requirements/). Each is split by job (the owner's choice, Dec 6): music_organizer.py and the music_*
# files beside it (not music_tidy.py or the music_tidy_* ones, which are Tidy Up's own), books_organizer.py and the books_*
# ones (not books_run.py, books_tidy.py or books_hardcover.py).
# Each file is pinned here; an edit that means to change one updates its hash.
VENDORED = {
    "music_organizer.py": "acc904af3be72092fc8937f4357a9a16ddc57a89ffd8cd2bba9607640d9918cb",
    "music_beets.py": "4d55435fb292e199b38f490c5bbd50e797f9d243b0a2b2c0c2632086d4a60624",
    "music_build.py": "5067f292972a6ad97814b58974b0f4cca1654e8ac34e304b949495ee35246e49",
    "music_config.py": "e7a2d3df42099d520f3231546c6ad3ca37b311ec52b4eba2a42a7f15b655b209",
    "music_docker.py": "7c446b5b4925fa98721cdc020398046c06617ee0d608fb4581a31ed176bb6de2",
    "music_genres.py": "c324d1c35eb71504b359426733629d8e67cb9f5c1f93cd6738c13e8154eec1bd",
    "music_plan.py": "15caae18866d5b6258ef2412a482ebba30a6d815109eba6a2f34c011eb414a40",
    "music_setup.py": "4a212d5dde1fe3b607dc49a53c9e096ffbf5ff910407339d15aa12136e2a0a3a",
    "music_swap.py": "676c79d49f59c834302f0e48a4a5f1cfc9a228a06ba5ed9ab454467ea9a68477",
    "music_tags.py": "a6cd040c9626511a249249b365c966b237e23c22f4f1183d830a6dc480e18b9e",
    "music_ui.py": "602de37a0a97e9e63c907e2f9af164f0899e42be0dca86ac4b14ce0cb115433a",
    "books_organizer.py": "62f50c2b41c09dd6d3245e929088c1d011a8c3c614d38ca27900f6a41ad7793e",
    "books_apply.py": "d677cb51a31a79369a4ee3a435fab8b6f9f03ae68ef0cfafdbd11bee35375a6c",
    "books_calibre.py": "90e7581194d21e471ce1c183bc2eb84530ac168b82c1af394cb91ab13b408e87",
    "books_config.py": "fbe7abb0993ba95c984fefceffc76815a6116e6b2ca7628847ca535a60ab1137",
    "books_covers.py": "adb28575869942e05c77476129b9b72a364f1e6c394c8f3b6389c7ae8447ffc5",
    "books_docker.py": "08da5d23c1b97c4699d1a410fb8450ce87fc297c26887246b395f29bc751def0",
    "books_plan.py": "e4a04a0b1cde9735610483855946152c877b32f0b6934f77a2102e33c5e40758",
    "books_review.py": "529ced7bad96ea409ee4660c4ccf2461d2abe267f59b42ebf2c26c2d6290780d",
    "books_ui.py": "7edc0451aa58eb0e406e17c529107819ce2ee28e5e7c810340096f9f85fb04ca",
    "books_words.py": "e8f1ffd74bb635c2709460f0e7b3857d347b28ce94eb6bbf2f20aafa5c8d8a88",
}


class Arguments(unittest.TestCase):
    def test_ids_after_an_option_are_read(self):
        """As Fix all asks for only the new ones."""
        ap = mc.base_parser("x", "", ["shelf", "names"])
        for argv, paths in ((["shelf", "pictures", "--apply", "a-1", "a-2", "--config", "c.json", "--events", "json", "--yes"], ["pictures", "a-1", "a-2"]),
                            (["names", "--apply", "f1", "--config", "c.json"], ["f1"]), (["names", "--config", "c.json"], [])):
            args = ap.parse_args(argv)
            self.assertEqual((args.action, args.paths, args.apply, args.config), (argv[0], paths, "--apply" in argv, "c.json"))


class Vendored(unittest.TestCase):
    def test_vendored_engines_are_unchanged(self):
        for name, want in VENDORED.items():
            got = hashlib.sha256((HERE / name).read_bytes()).hexdigest()
            self.assertEqual(got, want, "%s changed: on purpose? Update its hash in VENDORED" % name)

    def test_fourteen_genres_kept(self):
        self.assertEqual(len(mc.mo.GENRES), 14)
        self.assertEqual(mc.mo.map_genre(["Stoner Rock"]), "Rock & Metal")
        self.assertEqual(mc.mo.map_genre(["Hip Hop/Rap"]), "Hip-Hop & Rap")


class Words(unittest.TestCase):
    # The app's words (app/preview/words.mjs refuses these in web/src): what an engine prints names
    # screens as the app does, so a household never reads "Choose stacks" for Choose apps.
    JARGON = re.compile(r"\b(stacks?|baseline)\b", re.I)

    def test_the_engines_say_no_stacks_or_baseline(self):
        said = []
        for path in sorted(HERE.glob("*.py")):
            if path.name in VENDORED:
                continue
            tree = ast.parse(path.read_text(encoding="utf-8"))
            docs = {id(n.body[0].value) for n in ast.walk(tree)
                    if isinstance(n, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef))
                    and n.body and isinstance(n.body[0], ast.Expr) and isinstance(n.body[0].value, ast.Constant)}
            for n in ast.walk(tree):  # what an engine can print: its strings, not its comments or docstrings
                if isinstance(n, ast.Constant) and isinstance(n.value, str) and id(n) not in docs \
                        and self.JARGON.search(n.value):
                    said.append("%s:%d: %s" % (path.name, n.lineno, n.value))
        self.assertEqual(said, [], "say it as the app does (Choose apps, not stacks)")


class DockerDesktopOnWindows(unittest.TestCase):
    """Docker Desktop names M:\\music /run/desktop/mnt/host/m/music; the organizers pause the apps
    whose folders hold the library, so they have to see the two as one."""

    def test_mount_sources_read_as_drive_letters(self):
        import books_organizer as bo
        for mod in (mc.mo, bo):
            self.assertEqual(mod.unhost("/run/desktop/mnt/host/m/music", windows=True), "M:/music")
            self.assertEqual(mod.unhost("/host_mnt/c/Users/you/Music", windows=True), "C:/Users/you/Music")
            self.assertEqual(mod.unhost("/run/desktop/mnt/host/m", windows=True), "M:/")
            self.assertEqual(mod.unhost("/var/lib/docker/volumes/x", windows=True), "/var/lib/docker/volumes/x")
            self.assertEqual(mod.unhost("/host_mnt/Users/you", windows=False), "/Users/you", "a Mac's, as before")
            self.assertEqual(mod.unhost("/mnt/m/music", windows=False), "/mnt/m/music", "Linux's /mnt is its own")

    def test_a_library_and_its_mount_overlap(self):
        import books_organizer as bo
        for mod in (mc.mo, bo):
            self.assertTrue(mod.overlaps("M:/music", "M:\\Music", windows=True))
            self.assertTrue(mod.overlaps(mod.unhost("/run/desktop/mnt/host/m", windows=True), "M:\\music", windows=True))
            self.assertFalse(mod.overlaps("M:/musical", "M:\\music", windows=True))
            self.assertFalse(mod.overlaps("/Volumes/Music", "/Volumes/music", windows=False), "case counts off Windows")

    def test_beets_runs_on_this_machine_on_windows(self):
        with mock.patch.object(music_setup.os, "name", "nt"), mock.patch.object(music_setup, "beets_image", return_value="lscr.io/linuxserver/beets"):
            self.assertEqual(mc.mo.choose_engine("auto"), ("local", ""))
            with mock.patch.object(music_setup.ui, "warn") as warn:
                self.assertEqual(mc.mo.choose_engine("container"), ("local", ""))
                warn.assert_called_once()
        with mock.patch.object(music_setup, "beets_image", return_value="lscr.io/linuxserver/beets"), \
                mock.patch.dict(os.environ, {"HOMELAB_MEDIA_IN_CONTAINER": ""}):
            if os.name != "nt":
                self.assertEqual(mc.mo.choose_engine("auto"), ("container", "lscr.io/linuxserver/beets"), "elsewhere, as before")


class Names(unittest.TestCase):
    def test_episodes(self):
        cases = [
            ("The.Office.US.S02E03.1080p.WEB.x264-GRP.mkv", "", "The Office US", 2, [3], False),
            ("Show.Name.S01E01E02.720p.mkv", "", "Show Name", 1, [1, 2], False),
            ("Show - S01E01-E02 - Pilot.mkv", "", "Show", 1, [1, 2], False),
            ("Show.S01E01-E04.mkv", "", "Show", 1, [1, 2, 3, 4], False),
            ("show.1x09-10.mkv", "", "Show", 1, [9, 10], False),
            ("[SubsPlease] One Piece - 1112 (1080p) [ABC123].mkv", "", "One Piece", None, [1112], True),
            ("[Erai] Frieren - 012-013 [1080p].mkv", "", "Frieren", None, [12, 13], True),
            ("S01E05.mkv", "/dl/Breaking.Bad.S01.1080p.BluRay-GRP", "Breaking Bad", 1, [5], False),
            ("E05.S01.mkv", "/dl/Breaking Bad/Season 1", None, None, None, None),
        ]
        for name, folder, show, season, eps, absolute in cases:
            got = tv_organizer.parse_episode(name, folder)
            if show is None and eps is None:
                continue
            self.assertIsNotNone(got, name)
            self.assertEqual((got["show"], got["season"], got["episodes"], got["absolute"]), (show, season, eps, absolute), name)

    def test_episode_tags(self):
        self.assertEqual(tv_organizer.episode_tag({"absolute": False, "season": 1, "episodes": [1, 2]}), "S01E01-E02")
        self.assertEqual(tv_organizer.episode_tag({"absolute": True, "season": None, "episodes": [7]}), "007")
        self.assertEqual(tv_organizer.show_title("Doctor Who 2005"), "Doctor Who (2005)")

    def test_movies(self):
        for name, want in [("The.Matrix.1999.1080p.BluRay.x264-GROUP", ("The Matrix", 1999)),
                           ("Blade Runner 2049 (2017) [2160p]", ("Blade Runner 2049", 2017)),
                           ("2001.A.Space.Odyssey.1968.REMUX", ("2001 A Space Odyssey", 1968)),
                           ("1917.2019.1080p", ("1917", 2019)),
                           ("Some Movie 1080p WEB-DL", ("Some Movie", None))]:
            self.assertEqual(movies_organizer.parse_movie(name), want, name)

    def test_safe_names(self):
        self.assertEqual(mc.safe_name('AC/DC: "Live"?'), "AC DC Live")
        self.assertEqual(mc.safe_name("CON"), "_CON")
        self.assertEqual(mc.safe_name("Title."), "Title")

    def test_windows_device_names_with_an_extension(self):
        # Windows can't make nul.mkv, or a folder named CON.Air (1997): the name before the dot counts.
        self.assertEqual(mc.safe_name("CON.Air (1997)"), "_CON.Air (1997)")
        self.assertEqual(mc.safe_name("nul.mkv"), "_nul.mkv")
        self.assertEqual(mc.safe_name("COM1"), "_COM1")
        self.assertEqual(mc.safe_name("Console"), "Console")
        self.assertEqual(mc.safe_name("Aux Cord (2020)"), "Aux Cord (2020)")

    def test_a_long_name_fits_in_bytes(self):
        # ext4 and APFS take 255 bytes a name; a Japanese letter is three of them.
        title = "千と千尋の神隠し" * 20
        name = mc.safe_name(title)
        self.assertLessEqual(len(name.encode("utf-8")), 180)
        self.assertTrue(title.startswith(name), "cut between letters, never inside one")
        self.assertEqual(mc.safe_name("a" * 179 + " b"), "a" * 179, "no space left at the end")
        self.assertEqual(mc.safe_name("a" * 179 + ".b"), "a" * 179, "nor a dot, which Windows drops")
        self.assertEqual(mc.safe_name("a" * 179 + "e\u0301x"), "a" * 179, "an accent goes with its letter")

    def test_one_spelling_for_accents(self):
        # A Mac writes é as e and an accent; the engines write it as one letter.
        self.assertEqual(mc.safe_name("Ame\u0301lie (2001)"), "Am\u00e9lie (2001)")
        self.assertEqual(mc.name_key("AME\u0301LIE"), mc.name_key("Amélie"))


class MoveFile(Base):
    def test_a_new_spelling_of_the_same_name(self):
        # On a Mac's or Windows' drive heat.mkv and Heat.mkv are one file: the rename still happens.
        a = self.touch(self.tmp / "Hobbies" / "movies" / "heat.mkv")
        b = a.with_name("Heat.mkv")
        self.assertEqual(mc.move_file(a, b), b)
        self.assertEqual([p.name for p in b.parent.iterdir()], ["Heat.mkv"])

    def test_another_file_there_is_never_replaced(self):
        a = self.touch(self.tmp / "a.mkv")
        b = self.touch(self.tmp / "b.mkv")
        with self.assertRaises(FileExistsError):
            mc.move_file(a, b)
        self.assertTrue(a.exists())

    @unittest.skipUnless(hasattr(os, "link"), "hard links")
    def test_a_hard_link_into_the_library_leaves_no_tidy_rename(self):
        # The usual Sonarr/Radarr set-up: the download and its library copy are one file under two names.
        a = self.touch(self.tmp / "Downloads" / "Heat.mkv")
        b = self.tmp / "Hobbies" / "movies" / "Heat (1995)" / "Heat.mkv"
        b.parent.mkdir(parents=True)
        os.link(str(a), str(b))
        self.assertEqual(mc.move_file(a, b), b)
        self.assertFalse(a.exists())
        self.assertEqual([p.name for p in b.parent.iterdir()], ["Heat.mkv"])
        self.assertEqual(b.read_bytes(), b"x" * 10)

    def test_a_copy_to_another_drive_that_fails_leaves_nothing_half_written(self):
        import errno
        a = self.touch(self.tmp / "Downloads" / "Heat.mkv", size=100)
        b = self.tmp / "Media" / "Heat.mkv"

        def full(src, dst, **kw):
            Path(dst).write_bytes(b"x" * 10)  # part of it, then the drive is full
            raise OSError(errno.ENOSPC, "No space left on device")
        with mock.patch.object(os, "rename", side_effect=OSError(errno.EXDEV, "Cross-device link")), \
                mock.patch.object(shutil, "copy2", side_effect=full):
            with self.assertRaises(OSError):
                mc.move_file(a, b)
        self.assertEqual(a.read_bytes(), b"x" * 100, "the download is untouched")
        self.assertEqual(list(b.parent.iterdir()), [], "no .tidy-copy left on the media drive")

    def test_a_copy_to_another_drive_is_checked_then_put_in_place(self):
        import errno
        a = self.touch(self.tmp / "Downloads" / "Amélie (2001).mkv", size=100)
        b = self.tmp / "Media" / "Amélie (2001)" / "Amélie (2001).mkv"
        real = os.rename

        def rename(src, dst):
            if Path(src).parent.name == "Downloads":
                raise OSError(errno.EXDEV, "Cross-device link")
            return real(src, dst)
        with mock.patch.object(os, "rename", side_effect=rename):
            self.assertEqual(mc.move_file(a, b), b)
        self.assertFalse(a.exists())
        self.assertEqual(b.read_bytes(), b"x" * 100)
        self.assertEqual([p.name for p in b.parent.iterdir()], [b.name])


class Bloat(unittest.TestCase):
    def facts(self, **kw):
        return mc.media_facts(facts_info(**kw))

    def test_reasons(self):
        self.assertEqual(mc.bloat_reasons(self.facts(codec="hevc"), ["eng"]), [])
        r = mc.bloat_reasons(self.facts(codec="h264", audio=("truehd", "ac3"), langs=("eng", "fre"), subs=("eng", "spa", "ger")), ["eng"])
        self.assertEqual(len(r), 4)
        self.assertIn("H264", r[0])
        self.assertIn("lossless", r[1])
        self.assertIn("fre", r[2])
        self.assertIn("2 extra subtitle", r[3])
        self.assertIn("pcm", mc.bloat_reasons(self.facts(codec="hevc", audio=("pcm_s24le",)), ["eng"])[0])

    def test_video_shrink_and_strip(self):
        h264 = self.facts(codec="h264", size=8_000_000_000)
        hevc = self.facts(codec="hevc", size=4_000_000_000)
        av1 = self.facts(codec="av1", size=3_000_000_000)
        self.assertTrue(mc.video_more_efficient(hevc, h264))
        self.assertTrue(mc.video_more_efficient(av1, hevc))
        self.assertFalse(mc.video_more_efficient(h264, hevc))
        self.assertFalse(mc.video_more_efficient(self.facts(codec="hevc", height=720, size=1), hevc), "720p never replaces 1080p")
        self.assertFalse(mc.video_more_efficient(self.facts(codec="av1", duration=60, size=1), hevc), "a sample is not the film")
        self.assertTrue(mc.video_more_efficient(self.facts(codec="hevc", size=3_000_000_000), hevc))

    def test_audio_shrink_and_strip(self):
        flac = self.facts(codec="", audio=("flac",), size=40_000_000, audio_bitrate=1_000_000)
        aac256 = self.facts(codec="", audio=("aac",), size=8_000_000, audio_bitrate=256_000)
        opus160 = self.facts(codec="", audio=("opus",), size=5_000_000, audio_bitrate=160_000)
        mp3128 = self.facts(codec="", audio=("mp3",), size=4_000_000, audio_bitrate=128_000)
        self.assertTrue(mc.audio_more_efficient(aac256, flac))
        self.assertTrue(mc.audio_more_efficient(opus160, flac))
        self.assertFalse(mc.audio_more_efficient(flac, aac256))
        self.assertFalse(mc.audio_more_efficient(mp3128, flac), "a low bitrate never replaces lossless")
        self.assertFalse(mc.audio_more_efficient(mp3128, aac256))


class ParsersHaveATimeout(Base):
    """The Inbox's beets call decodes and fingerprints a download someone else made, under Tidy Up's lock: one
    that hangs on a crafted file must not hold Tidy Up for good. (books_organizer.py's sips and calibredb calls
    have none either, but it is vendored: item 148 leaves them.)"""

    def test_the_inbox_beets_call_has_a_timeout(self):
        seen = []

        def fake(cmd, *a, **k):
            seen.append(k)
            return mock.Mock(returncode=0, stdout="", stderr="")
        with mock.patch.object(music_tidy_file.subprocess, "run", side_effect=fake):
            music_tidy_file.Beet(self.tmp)("import", str(self.tmp))
        self.assertTrue(seen and seen[0].get("timeout"), "beet runs with no timeout")

        def hang(cmd, *a, **k):
            raise music_tidy_file.subprocess.TimeoutExpired(cmd, k.get("timeout"))
        with mock.patch.object(music_tidy_file.subprocess, "run", side_effect=hang):
            with self.assertRaises(RuntimeError) as e:
                music_tidy_file.Beet(self.tmp)("import", str(self.tmp))
        self.assertIn("longer than an hour", str(e.exception), "said plainly, as the Inbox's other failures are")


class SavedRecords(Base):
    """A record two jobs can write at once (a film scan, unlocked, and Collect, locked, both keep movies.json):
    each save goes through a temporary file of its own, so one can't rename the other's half-written file
    into place, which the next read would find damaged and start again (pending Tdarr work forgotten)."""

    def test_a_save_leaves_another_writers_temporary_file_alone(self):
        home = Path(os.path.expanduser("~")) / ".homelab-media"
        with mock.patch.object(mc.mo, "state_dir", return_value=home):
            home.mkdir(parents=True, exist_ok=True)
            theirs = home / "movies.tmp"
            theirs.write_text('{"files": {"half')  # another job, mid-write
            mc.save_state("movies", {"files": {}, "pending": {"/x": 1}})
            self.assertEqual(theirs.read_text(), '{"files": {"half', "the other job's file untouched")
            self.assertEqual(mc.load_state("movies")["pending"], {"/x": 1}, "this save whole")
            self.assertEqual(sorted(p.name for p in home.iterdir()), ["movies.json", "movies.tmp"], "no leftovers")


class Which(Base):
    def test_what_install_fetched_is_found_after_path(self):
        name = "ffprobe-fetched-test"  # on no PATH
        self.assertIsNone(mc.which(name))
        bin_dir = self.home / ".homelab-media" / "bin"
        bin_dir.mkdir(parents=True)
        tool = bin_dir / (name + (".exe" if mc.IS_WINDOWS else ""))
        tool.write_text("")
        tool.chmod(0o755)
        self.assertEqual(mc.which(name), str(tool))


class LinkedLibrary(Base):
    """A library set in the settings through a link (~/Media → the drive): the engines work with
    real paths, so the path a server sees, and Tdarr's finished copy, are still found."""

    def setUp(self):
        super().setUp()
        if mc.IS_WINDOWS:
            self.skipTest("symlinks need an administrator or developer mode on Windows")
        self.link = self.tmp / "Media"
        os.symlink(str(self.tmp / "Hobbies"), str(self.link))

    def test_server_path_through_a_link(self):
        real = self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv"
        via = [[str(self.link / "movies"), "/media/movies"]]
        self.assertEqual(mc.Servers.server_path(real, via), "/media/movies/Heat (1995)/Heat (1995).mkv")
        self.assertEqual(mc.Servers.server_path(self.link / "movies" / "a.mkv", [[str(self.lib["movies"]), "/media/movies"]]),
                         "/media/movies/a.mkv", "and the other way round")

    def test_tdarr_output_found_for_a_path_recorded_through_a_link(self):
        eng = movies_organizer.Movies()
        eng.lib = self.lib["movies"]
        self.touch(self.lib["movies"] / ve.OUTPUT_DIR / "X (2001)" / "X (2001).mkv")
        out = eng.output_for(str(self.link / "movies" / "X (2001)" / "X (2001).mkv"))
        self.assertIsNotNone(out)
        self.assertEqual(out.name, "X (2001).mkv")


class Servers(Base):
    def test_path_map(self):
        m = [["/Volumes/Hobbies", "/media"], ["/Volumes/Hobbies/music", "/music"]]
        self.assertEqual(mc.Servers.server_path("/Volumes/Hobbies/music/A/1.flac", m), "/music/A/1.flac")
        self.assertEqual(mc.Servers.server_path("/Volumes/Hobbies/tv/S", m), "/media/tv/S")
        with mock.patch.object(mc, "IS_WINDOWS", True):
            self.assertEqual(mc.Servers.server_path(r"e:\Hobbies\movies\X (2001)\X.mkv", [["E:\\Hobbies", "/media"]]),
                             "/media/movies/X (2001)/X.mkv")

    def test_plex_refreshes_the_one_folder(self):
        os.environ["PLEX_TOKEN"] = "tok"
        conf = {"plex": {"url": "http://plex:32400", "kinds": ["movies"], "path_map": [[str(self.tmp / "Hobbies"), "/data"]]}}
        self.http_mock.side_effect = [{"MediaContainer": {"Directory": [{"key": "3", "Location": [{"path": "/data/movies"}]}]}}, None]
        told = mc.Servers(conf).ping(self.lib["movies"] / "X (2001)" / "X (2001).mkv", "movies")
        self.assertEqual(told, ["plex"])
        url = self.http_mock.call_args_list[1][0][1]
        self.assertEqual(url, "http://plex:32400/library/sections/3/refresh?path=/data/movies/X%20%282001%29")
        del os.environ["PLEX_TOKEN"]

    def test_kinds_route_the_pings(self):
        told = mc.Servers().ping(self.lib["music"] / "x.flac", "music")
        self.assertEqual(told, [], "Jellyfin here is set for films and TV only")


class KeysOnARedirect(unittest.TestCase):
    """A server answering 302 to another host must not be handed the key Tidy Up sent it: Python's urlopen
    keeps every header but the body's on a redirect, X-Emby-Token and x-api-key included."""

    def serve(self, handler):
        import http.server
        import threading
        srv = http.server.HTTPServer(("127.0.0.1", 0), handler)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        return "http://127.0.0.1:%d" % srv.server_port

    def redirect_to(self, target):
        import http.server
        seen = []

        class Answer(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                seen.append({k.lower(): v for k, v in self.headers.items()})
                if self.path.startswith("/go"):
                    self.send_response(302)
                    self.send_header("Location", (target or "") + "/landed")
                    self.end_headers()
                    return
                body = b'{"ok": true}'
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *a):
                pass
        return Answer, seen

    def test_a_key_stays_with_its_own_host(self):
        other, at_other = self.redirect_to(None)
        far = self.serve(other)
        near_h, at_near = self.redirect_to(far)
        near = self.serve(near_h)
        keys = {"X-Emby-Token": "jf-secret", "x-api-key": "td-secret", "Authorization": "Bearer ab-secret",
                "X-Plex-Token": "px-secret", "x-nd-authorization": "Bearer nd-secret"}
        self.assertEqual(mc.http_json("GET", near + "/go", headers=keys), {"ok": True}, "the redirect is still followed")
        self.assertEqual(at_near[0].get("x-emby-token"), "jf-secret", "its own host gets it")
        sent = at_other[0]
        self.assertFalse([k for k in (h.lower() for h in keys) if k in sent], "another host gets none: %s" % sent)

    def big_answer(self, size):
        import http.server

        class Big(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()  # no length: read until it closes, as a server can
                chunk = b" " * 65536
                try:
                    for _ in range(size // len(chunk)):
                        self.wfile.write(chunk)
                    self.wfile.write(b"{}")
                except OSError:
                    pass

            def log_message(self, *a):
                pass
        return self.serve(Big)

    def test_an_answer_is_read_only_up_to_its_cap(self):
        # lrclib.net, MusicBrainz, or a server at home could answer without end; the job reads only so much.
        url = self.big_answer(5 * 1024 * 1024)
        with self.assertRaises(RuntimeError) as e:
            mc.http_json("GET", url + "/x", max_bytes=1024 * 1024)
        self.assertIn("too large", str(e.exception))
        self.assertEqual(mc.http_json("GET", url + "/x", max_bytes=8 * 1024 * 1024), {}, "under its cap, read whole")
        self.assertTrue(0 < mc.MAX_ANSWER <= 256 * 1024 * 1024, "every call has a cap")
        for module, name in ((music_tidy_lyrics, "_lrclib_get"), (music_tidy_album, "mb_release")):
            src = __import__("inspect").getsource(getattr(module, name))
            self.assertIn("max_bytes=", src, "%s, an outside service, asks for a small cap" % name)

    def test_a_redirect_within_the_same_host_keeps_the_key(self):
        same_h, seen = self.redirect_to("")
        base = self.serve(same_h)
        mc.http_json("GET", base + "/go", headers={"X-Emby-Token": "jf-secret"})
        self.assertEqual([s.get("x-emby-token") for s in seen], ["jf-secret", "jf-secret"])


if __name__ == "__main__":
    unittest.main()


