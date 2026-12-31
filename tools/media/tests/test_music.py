"""Music: playlists, beets in its venv, genres, and naming an album from MusicBrainz (lyrics in test_lyrics.py)."""
import json
import os
import re
import shutil
import sys
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import inbox  # noqa: E402
import inbox_file  # noqa: E402
import music_tidy_album  # noqa: E402
import music_tidy_common  # noqa: E402
import music_tidy_file  # noqa: E402
import music_tidy_genres  # noqa: E402
import music_setup  # noqa: E402
from media_testbase import Base, RUMOURS, facts_info, rumours  # noqa: E402


class Playlists(Base):
    def test_one_smart_playlist_per_genre(self):
        args = mock.Mock(library=None)
        music_tidy_genres.playlists(args)
        folder = self.lib["music"] / "Playlists"
        files = sorted(folder.glob("*.nsp"))
        self.assertEqual(len(files), 14)
        rock = json.loads((folder / "Rock and Metal.nsp").read_text())
        self.assertEqual(rock["all"], [{"is": {"genre": "Rock & Metal"}}])
        self.assertEqual(rock["name"], "Rock & Metal")


class NeedVenv(Base):
    """A beets venv whose Python is gone (upgraded away) is made again before music_tidy relaunches."""

    def test_a_broken_venv_is_made_again(self):
        if os.name == "nt":
            self.skipTest("a venv's Python is a link only off Windows")
        py = music_tidy_common.venv_python()
        py.parent.mkdir(parents=True)
        os.symlink(str(self.tmp / "gone" / "python3.13"), str(py))
        keep = self.home / ".music-cleanup" / "library.db"
        keep.write_text("beets")
        made = []

        def bootstrap():
            made.append(os.path.lexists(str(py)))
            py.parent.mkdir(parents=True, exist_ok=True)
            py.write_text("#!/bin/sh\nexit 0\n")
            py.chmod(0o755)

        with mock.patch.object(music_tidy_common.mo, "bootstrap", side_effect=bootstrap), \
                mock.patch.dict(sys.modules, {"no_such_module_here": None}), \
                mock.patch.object(music_tidy_common, "restart", return_value=0) as call, \
                mock.patch.dict(os.environ, {"MUSIC_TIDY_CHILD": ""}):
            with self.assertRaises(SystemExit) as done:
                music_tidy_common.need(["no_such_module_here"])
        self.assertEqual(done.exception.code, 0)
        self.assertEqual(made, [False], "the broken venv went before the setup ran")
        self.assertEqual(call.call_args[0][0][0], str(py))
        self.assertEqual(Path(call.call_args[0][0][1]).resolve(), (HERE / "music_tidy.py").resolve(),
                         "the entry the app runs restarts, not the module need() is in")
        self.assertTrue(keep.exists(), "beets' own files stay")

    def test_a_venv_on_a_python_without_pins_is_set_up_again(self):
        if os.name == "nt":
            self.skipTest("a shell script stands in for Python only off Windows")
        py = music_tidy_common.venv_python()
        py.parent.mkdir(parents=True)
        py.write_text("#!/bin/sh\nexit 0\n")
        py.chmod(0o755)
        (py.parent.parent / "pyvenv.cfg").write_text("version = 3.10.12\n")
        with mock.patch.object(music_tidy_common.mo, "bootstrap") as bootstrap, \
                mock.patch.dict(sys.modules, {"no_such_module_here": None}), \
                mock.patch.object(music_tidy_common, "restart", return_value=0), \
                mock.patch.dict(os.environ, {"MUSIC_TIDY_CHILD": ""}):
            with self.assertRaises(SystemExit):
                music_tidy_common.need(["no_such_module_here"])
        bootstrap.assert_called_once()

    def test_a_working_venv_is_kept(self):
        if os.name == "nt":
            self.skipTest("a shell script stands in for Python only off Windows")
        py = music_tidy_common.venv_python()
        py.parent.mkdir(parents=True)
        py.write_text("#!/bin/sh\nexit 0\n")
        py.chmod(0o755)
        with mock.patch.object(music_tidy_common.mo, "bootstrap") as bootstrap, \
                mock.patch.dict(sys.modules, {"no_such_module_here": None}), \
                mock.patch.object(music_tidy_common, "restart", return_value=0), \
                mock.patch.dict(os.environ, {"MUSIC_TIDY_CHILD": ""}):
            with self.assertRaises(SystemExit):
                music_tidy_common.need(["no_such_module_here"])
        bootstrap.assert_not_called()
        self.assertTrue(py.exists())

    def test_a_newer_python_than_the_pins_doesnt_make_a_venv_old(self):
        venv = self.home / ".music-cleanup" / "venv"
        venv.mkdir(parents=True)
        with mock.patch.object(music_setup.sys, "version_info", (3, 99, 0)):
            self.assertFalse(music_setup.old_venv(venv), "one that doesn't say its Python is kept")
            (venv / "pyvenv.cfg").write_text("version = 3.13.2\n")
            self.assertFalse(music_setup.old_venv(venv))
        (venv / "pyvenv.cfg").write_text("version = 3.10.12\n")
        self.assertTrue(music_setup.old_venv(venv))


class PinnedBeets(Base):
    """N28: the music jobs' venv installs only the versions pinned, with their hashes, for its Python."""

    PINS = HERE / "requirements"

    def venv_py(self):
        return self.home / ".music-cleanup" / "venv" / ("Scripts/python.exe" if os.name == "nt" else "bin/python")

    def bootstrap(self, version=(3, 12, 4), imports_ok=lambda calls: len(calls) > 1):
        """Run the one-time setup with nothing real installed: returns every command it ran."""
        self.calls = calls = []
        py = self.venv_py()

        def run(cmd, **kw):
            cmd = [str(c) for c in cmd]
            calls.append(cmd)
            if cmd[1:3] == ["-m", "venv"]:
                py.parent.mkdir(parents=True, exist_ok=True)
                py.write_text("")
                (py.parent.parent / "pyvenv.cfg").write_text("home = /usr/bin\nversion = %d.%d.%d\n" % version)
            ok = "-c" not in cmd or imports_ok(calls)
            return mock.Mock(returncode=0 if ok else 1, stdout="", stderr="")

        with mock.patch.object(sys, "version_info", version), \
                mock.patch.object(music_setup.subprocess, "run", side_effect=run), \
                mock.patch.object(music_setup, "relaunch") as relaunch, \
                mock.patch.object(music_setup.shutil, "which", return_value=None), \
                mock.patch.dict(os.environ, {"MUSIC_CLEANUP_CHILD": "", "HOMELAB_MEDIA_IN_CONTAINER": ""}), \
                mock.patch.dict(sys.modules, {"beets": None}):
            mc.mo.bootstrap()
        relaunch.assert_called_once_with(str(py))
        return calls

    def installs(self, calls):
        return [c for c in calls if c[1:4] == ["-m", "pip", "install"]]

    def test_each_supported_python_has_its_pins_with_hashes(self):
        self.assertFalse((self.PINS / "music-3.10.txt").exists(), "no safe Pillow for 3.10")
        for v in ("3.11", "3.12", "3.13", "3.14"):
            f = self.PINS / ("music-%s.txt" % v)
            self.assertTrue(f.exists(), "no pins for Python %s" % v)
            reqs = [r for r in re.sub(r"\\\n", " ", f.read_text()).splitlines()
                    if r.strip() and not r.lstrip().startswith("#")]
            names = set()
            for r in reqs:
                name, sep, rest = r.partition("==")
                self.assertTrue(sep, "%s: %s is not pinned to one version" % (f.name, r[:60]))
                self.assertIn("--hash=sha256:", rest, "%s: %s has no hash" % (f.name, name))
                names.add(name.strip().lower())
            self.assertLessEqual({"beets", "mediafile", "requests", "pylast", "pillow", "pyacoustid"}, names, f.name)

    def test_the_setup_installs_only_the_pins_for_its_python(self):
        calls = self.bootstrap()
        installs = self.installs(calls)
        self.assertTrue(installs, "beets was installed")
        for c in installs:
            self.assertIn("--require-hashes", c, "every install is checked against the pinned hashes")
            args = c[4:]
            self.assertEqual(args[args.index("-r") + 1], str(self.PINS / "music-3.12.txt"))
            self.assertEqual([a for a in args if not a.startswith("-") and a != args[args.index("-r") + 1]], [],
                             "nothing is named outside the pinned file (pip itself included)")

    def test_a_venv_from_before_the_pins_is_brought_to_them_once(self):
        py = self.venv_py()
        py.parent.mkdir(parents=True)
        py.write_text("")
        (py.parent.parent / "pyvenv.cfg").write_text("home = /usr/bin\nversion = 3.11.9\n")
        calls = self.bootstrap(imports_ok=lambda calls: True)
        installs = self.installs(calls)
        self.assertEqual(len(installs), 1, "an unpinned venv is brought to the pins")
        self.assertIn(str(self.PINS / "music-3.11.txt"), installs[0], "the pins of the venv's own Python")
        self.assertEqual(self.installs(self.bootstrap(imports_ok=lambda calls: True)), [], "and only once")

    def old_setup(self):
        """A venv as the setup made it on Python 3.10."""
        py = self.venv_py()
        py.parent.mkdir(parents=True)
        py.write_text("old")
        (py.parent.parent / "pyvenv.cfg").write_text("home = /usr/bin\nversion = 3.10.12\n")
        keep = self.home / ".music-cleanup" / "library.db"
        keep.write_text("beets")
        return py, keep

    def test_python_older_than_3_11_is_told_plainly(self):
        for v in ((3, 9, 6), (3, 10, 12)):
            with self.assertRaises(SystemExit), mock.patch.object(music_setup, "PYTHON_DIRS", ()):
                self.bootstrap(version=v)
            self.assertEqual(self.installs(self.calls), [])
            self.assertIn("Music needs Python 3.11 to 3.14 (found %d.%d)" % v[:2], self.out.getvalue())

    def test_a_setup_made_on_3_10_moves_to_a_newer_python_by_itself(self):
        py, keep = self.old_setup()
        calls = self.bootstrap(imports_ok=lambda calls: True)
        self.assertIn([sys.executable, "-m", "venv", str(py.parent.parent)], calls)
        self.assertIn(str(self.PINS / "music-3.12.txt"), self.installs(calls)[0])
        self.assertEqual(py.read_text(), "", "made anew, not brought along")
        self.assertFalse((self.home / ".music-cleanup" / "venv-old").exists())
        self.assertEqual(keep.read_text(), "beets", "beets' own files stay")

    def test_the_old_setup_comes_back_when_the_new_one_cannot_be_made(self):
        py, _ = self.old_setup()
        with self.assertRaises(RuntimeError):
            self.bootstrap(imports_ok=lambda calls: False)
        self.assertEqual(py.read_text(), "old")

    def test_without_a_newer_python_the_old_setup_is_left_as_it_is(self):
        py, _ = self.old_setup()
        with self.assertRaises(SystemExit), mock.patch.object(music_setup, "PYTHON_DIRS", ()):
            self.bootstrap(version=(3, 10, 12))
        self.assertEqual(py.read_text(), "old")

    def test_a_newer_python_beside_this_one_is_found(self):
        if os.name == "nt":
            self.skipTest("a shell script stands in for Python only off Windows")
        there = self.tmp / "brew"
        there.mkdir()
        for name, says in (("python3.14", "3.9"), ("python3.13", "3.13")):  # the first isn't what its name says
            (there / name).write_text("#!/bin/sh\necho %s\n" % says)
            (there / name).chmod(0o755)
        with mock.patch.object(sys, "version_info", (3, 10, 12)), mock.patch.object(music_setup, "PYTHON_DIRS", (str(there),)), \
                mock.patch.object(music_setup.shutil, "which", side_effect=lambda n: n if os.path.isabs(n) and os.path.exists(n) else None):
            self.assertEqual(music_setup.pinned_python(), ([str(there / "python3.13")], (3, 13)))

    def test_a_python_without_pins_installs_nothing(self):
        with self.assertRaises(SystemExit), mock.patch.object(music_setup, "PYTHON_DIRS", ()):
            self.bootstrap(version=(3, 15, 0))
        self.assertEqual(self.installs(self.calls), [])
        self.assertIn("3.11 to 3.14", self.out.getvalue())


class GenreCounts(Base):
    def test_counts_each_song_under_one_of_your_genres(self):
        lib = self.tmp / "Music"
        songs = {"a.flac": ["Rock"], "b.mp3": ["Alt-Rock"], "c.m4a": ["Hip Hop"], "d.flac": [], "e.ogg": ["Rock"]}
        for name in songs:
            self.touch(lib / "Artist" / "Album" / name)
        self.touch(lib / "Artist" / "Album" / "cover.jpg")
        with mock.patch.object(music_tidy_genres, "need"), mock.patch.object(music_tidy_genres, "music_lib", return_value=lib), \
                mock.patch.object(music_tidy_genres.mo, "read_genre_fields", side_effect=lambda p: songs[Path(p).name]), \
                mock.patch.object(music_tidy_genres.ui, "result") as result:
            music_tidy_genres.genre_counts(mock.Mock(library=None))
        r = result.call_args[1]
        self.assertEqual(r["action"], "genre-counts")
        self.assertEqual(r["songs"], 5, "songs only, not the cover")
        rock = music_tidy_genres.mo.map_genre(["Rock"])
        self.assertEqual(r["genres"][rock], 3 if music_tidy_genres.mo.map_genre(["Alt-Rock"]) == rock else 2)
        self.assertEqual(r["unplaced"], 1, "a song with no genre is counted apart")
        self.assertNotIn(0, r["genres"].values(), "genres with no songs are left out")
        self.assertEqual(list(r["genres"].values()), sorted(r["genres"].values(), reverse=True), "biggest first")


class NameTheseSongs(Base):
    """Music with no names waits in Needs a look; a person says the
    artist and album, picks the album MusicBrainz finds, and the songs are named as it and filed."""

    def setUp(self):
        super().setUp()
        self.needs = self.tmp / "media-needs.json"
        self.log = self.tmp / "media-filed.jsonl"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_NEEDS": str(self.needs), "HOMELAB_MEDIA_FILED_LOG": str(self.log),
                                     "HOMELAB_MEDIA_RUN": "run-1"}).start()
        self.d = self.tmp / "Downloads"
        self.album = self.d / "new stuff"
        for n in ("01 track.mp3", "02 track.mp3", "03 track.mp3"):
            self.touch(self.album / n, age=600)

    def test_place_on_album_reads_the_number_and_disc(self):
        root = self.album
        self.assertEqual(music_tidy_album.place_on_album(root / "03 Song.mp3", root), (1, 3))
        self.assertEqual(music_tidy_album.place_on_album(root / "1-07 Song.flac", root), (1, 7))
        self.assertEqual(music_tidy_album.place_on_album(root / "CD2" / "03 Song.mp3", root), (2, 3))
        self.assertEqual(music_tidy_album.place_on_album(root / "Track 7.m4a", root), (1, 7))
        self.assertIsNone(music_tidy_album.place_on_album(root / "Dreams.mp3", root))
        self.assertIsNone(music_tidy_album.place_on_album(root / "1977 Dreams.mp3", root), "a year isn't a track number")

    def test_the_albums_songs_in_order(self):
        got = music_tidy_album.album_tracks(rumours(discs=2))
        self.assertEqual([(t["disc"], t["number"], t["title"]) for t in got][:4],
                         [(1, 1, "Second Hand News"), (1, 2, "Dreams"), (1, 3, "Never Going Back Again"), (2, 1, "Second Hand News")])
        self.assertEqual(got[1]["artist"], "Fleetwood Mac", "a song without its own credit is the album's artist's")
        self.assertEqual((got[1]["length"], got[1]["of"], got[1]["recording_id"]), (257.0, 3, "r1-2"))

    def test_matched_by_number_then_by_order(self):
        tracks = music_tidy_album.album_tracks(rumours())
        files = [self.album / "03 track.mp3", self.album / "01 track.mp3"]
        got = music_tidy_album.match_tracks(files, tracks, self.album, lambda f: None)
        self.assertEqual([(f.name, t["title"]) for f, t in got], [("03 track.mp3", "Never Going Back Again"), ("01 track.mp3", "Second Hand News")])
        files = [self.album / "a.mp3", self.album / "b.mp3", self.album / "c.mp3"]
        got = music_tidy_album.match_tracks(files, tracks, self.album, lambda f: None)
        self.assertEqual([t["number"] for _, t in got], [1, 2, 3], "no numbers, the same count: in order")

    def test_a_count_that_doesnt_agree_says_so(self):
        tracks = music_tidy_album.album_tracks(rumours())
        with self.assertRaises(RuntimeError) as e:
            music_tidy_album.match_tracks([self.album / "a.mp3", self.album / "b.mp3"], tracks, self.album, lambda f: None)
        self.assertIn("That album has 3 songs and this has 2", str(e.exception))

    def test_another_edition_is_caught_by_the_songs_lengths(self):
        tracks = music_tidy_album.album_tracks(rumours())
        files = sorted(self.album.iterdir())
        lengths = {files[0]: 163.5, files[1]: 400.0, files[2]: 134.0}
        with self.assertRaises(RuntimeError) as e:
            music_tidy_album.match_tracks(files, tracks, self.album, lengths.get)
        self.assertIn("02 track.mp3 is 6:40 long, but that album's song 2, “Dreams”, is 4:17", str(e.exception))

    def test_musicbrainz_is_asked_once_more_when_busy(self):
        self.http_mock.side_effect = [RuntimeError("GET https://musicbrainz.org/ws/2/release/x answered 503"), rumours()]
        mock.patch.object(music_tidy_album.time, "sleep").start()
        self.assertEqual(music_tidy_album.mb_release(RUMOURS)["title"], "Rumours")
        url = self.http_mock.call_args[0][1]
        self.assertIn("/release/%s?inc=recordings+artist-credits" % RUMOURS, url)
        self.assertIn("Homelab Wizard", self.http_mock.call_args[1]["headers"]["User-Agent"])

    def test_an_album_musicbrainz_doesnt_have_says_so(self):
        self.http_mock.side_effect = RuntimeError("GET https://musicbrainz.org/ws/2/release/x answered 404")
        with self.assertRaises(SystemExit):
            music_tidy_album.mb_release(RUMOURS)

    def beets(self):
        """music_tidy's file with beets stubbed: what it was asked, and nothing imported."""
        calls = []

        class FakeBeet:
            def __init__(self, d):
                pass

            def __call__(self, *a):
                calls.append(a)
                return []
        mock.patch.object(music_tidy_file, "need").start()
        mock.patch.object(music_tidy_file, "write_inbox_beets_config", return_value=self.tmp).start()
        mock.patch.object(music_tidy_file, "Beet", FakeBeet).start()
        mock.patch.object(music_tidy_file, "shrink_lossless", side_effect=lambda f: f).start()
        mock.patch.object(mc, "ffprobe", return_value={}).start()
        return calls

    def file(self, album=None):
        import argparse
        args = argparse.Namespace(apply=True, yes=False, library=None, paths=[str(self.album)], album=album)
        music_tidy_file.file_music(args)
        return self.results()[-1]

    def test_a_replaced_album_is_found_and_removed_by_its_exact_names(self):
        # A download's tags come from whoever made it. beets reads "albumartist:Queen" as "contains Queen"
        # (Queen + Adam Lambert too), and a tag starting with ":" as a pattern: "albumartist::." is every
        # album. Tried on beets 2.14.1 (the pinned one): "field:=~value" matches that one album alone.
        calls = self.beets()
        old = self.touch(self.lib["music"] / "x" / "01.flac")

        class FakeBeet:
            def __init__(self, d):
                pass

            def __call__(self, *a):
                calls.append(a)
                return [":.\t:.\t%s" % old] if a[0] == "ls" else []
        mock.patch.object(music_tidy_file, "Beet", FakeBeet).start()
        mock.patch.object(music_tidy_file, "album_key", return_value=(":.", ":.")).start()
        mock.patch.object(music_tidy_file, "song_facts", return_value=(":.", "Song", 200.0)).start()
        mock.patch.object(mc, "media_facts", return_value={"codec": "flac"}).start()
        mock.patch.object(mc, "audio_more_efficient", return_value=True).start()
        mock.patch.object(music_tidy_file, "lyrics").start()
        mock.patch.object(music_tidy_file.mo, "read_genre_fields", return_value=[]).start()
        self.file()
        queries = [c for c in calls if c[0] in ("ls", "rm") and any(t.startswith("albumartist:") for t in c)]
        self.assertEqual([c[0] for c in queries], ["ls", "rm"], "found, then taken out of beets")
        for c in queries:
            self.assertEqual([t for t in c if t.startswith(("albumartist:", "album:"))],
                             ["albumartist:=~:.", "album:=~:."], c)

    def library_has(self, songs, calls, takes=True, facts=None):
        """The library's copy of this album, as beets lists it: songs of its own. Its import takes the download's
        songs into the library, as beets does (takes=False: it takes none, as when beets stops part-way).
        Song n of either is "Song n", 200+n seconds (the download's 0.4 s longer); facts(path) says otherwise."""
        have = [self.touch(self.lib["music"] / "Mustard" / "Perfect Ten (2019)" / ("%02d.mp3" % i)) for i in range(1, songs + 1)]

        def same_songs(f):
            n = int(Path(f).name[:2])
            return ("Mustard", "Song %d" % n, 200.0 + n + (0.4 if " track" in Path(f).name else 0))
        mock.patch.object(music_tidy_file, "song_facts", side_effect=facts or same_songs).start()
        lib = self.lib["music"]

        class FakeBeet:
            def __init__(self, d):
                pass

            def __call__(self, *a):
                calls.append(a)
                if a[0] == "import" and takes:
                    for f in Path(a[-1]).glob("*.mp3"):
                        shutil.move(str(f), str(lib / "Mustard" / ("new " + f.name)))
                return ["Mustard\tPerfect Ten\t%s" % h for h in have] if a[0] == "ls" and "-a" not in a and "added:" not in " ".join(a) else []
        mock.patch.object(music_tidy_file, "Beet", FakeBeet).start()
        mock.patch.object(music_tidy_file, "album_key", return_value=("Mustard", "Perfect Ten")).start()
        mock.patch.object(mc, "media_facts", return_value={"codec": "mp3"}).start()
        mock.patch.object(mc, "audio_more_efficient", return_value=False).start()
        mock.patch.object(music_tidy_file, "lyrics").start()
        return have

    def test_a_whole_album_is_not_thrown_away_for_one_song_of_it_in_the_library(self):
        # Intro.mp3 was filed, then the album's zip (every song) went to the Trash as "the
        # library's copy is leaner or as good", judged by its first song alone.
        calls = self.beets()
        have = self.library_has(1, calls)
        res = self.file()
        self.assertNotIn(str(self.album), self.trashed, "the album is not thrown away")
        self.assertEqual(self.trashed, [str(have[0])], "the one song it had makes way for the whole album")
        self.assertIn("import", [c[0] for c in calls])
        self.assertEqual((res["replaced"], res["discarded"]), (1, 0))

    def test_a_replacement_beets_does_not_take_puts_the_library_songs_back(self):
        # The library's songs went to the Trash and out of beets before the import: when beets took none of the
        # download (it stopped, its container went), the library had neither.
        calls = self.beets()
        have = self.library_has(1, calls, takes=False)
        res = self.file()
        self.assertTrue(have[0].exists(), "the song the library had is back in its place")
        self.assertEqual(res["replaced"], 0)
        self.assertFalse(res["ok"])

    def assert_library_kept(self, calls, have):
        self.assertTrue(all(h.exists() for h in have), "the library's songs stay")
        self.assertNotIn(str(have[0]), self.trashed)
        self.assertNotIn("rm", [c[0] for c in calls])

    def test_another_edition_never_replaces_the_library_songs(self):
        # The library's rip has "Song 1"; this download of the same album's name doesn't (a live album, another
        # edition, a mistagged one): it waits, offering Keep both, and the rip stays.
        calls = self.beets()
        have = self.library_has(1, calls, facts=lambda f: ("Mustard", "Song 1" if "track" not in str(f) else "Other", 201.0))
        res = self.file()
        self.assert_library_kept(calls, have)
        self.assertNotIn("import", [c[0] for c in calls])
        self.assertNotIn(str(self.album), self.trashed, "nor is the download thrown away")
        self.assertEqual(res["dupes"], [str(self.album)])
        self.assertIn("You have another edition of it: \u201cSong 1\u201d", res["why"])

    def test_the_same_title_at_another_length_is_not_the_same_song(self):
        calls = self.beets()
        have = self.library_has(1, calls, facts=lambda f: ("Mustard", "Song 1", 201.0 if "track" not in str(f) else 260.0))
        res = self.file()
        self.assert_library_kept(calls, have)
        self.assertEqual(res["dupes"], [str(self.album)])

    def test_a_library_song_that_cant_be_read_is_never_replaced(self):
        calls = self.beets()
        have = self.library_has(1, calls, facts=lambda f: ("", "", 0.0) if "track" not in str(f) else ("Mustard", "Song 1", 201.0))
        res = self.file()
        self.assert_library_kept(calls, have)
        self.assertIn("\u201c01\u201d isn't in this download", res["why"])

    def test_a_leaner_album_is_judged_song_by_song(self):
        # Only the first song was weighed: one leaner song took the whole album's place.
        calls = self.beets()
        have = self.library_has(3, calls)
        mock.patch.object(mc, "media_facts", side_effect=lambda probe: probe).start()
        mock.patch.object(mc, "ffprobe", side_effect=lambda p: str(p)).start()
        mock.patch.object(mc, "audio_more_efficient", side_effect=lambda new, old: new.endswith("01 track.mp3")).start()
        res = self.file()
        self.assert_library_kept(calls, have)
        self.assertEqual(res["discarded"], 1)

    def test_a_verified_leaner_album_takes_the_library_copys_place(self):
        calls = self.beets()
        have = self.library_has(3, calls)
        mock.patch.object(mc, "audio_more_efficient", return_value=True).start()
        mock.patch.object(music_tidy_file.mo, "read_genre_fields", return_value=[]).start()
        res = self.file()
        self.assertEqual(sorted(self.trashed), sorted(str(h) for h in have), "each song with its verified copy")
        self.assertIn("import", [c[0] for c in calls])
        self.assertEqual(res["replaced"], 1)

    def test_keep_both_never_replaces_the_library_songs(self):
        calls = self.beets()
        have = self.library_has(1, calls)
        mock.patch.object(music_tidy_file.mo, "read_genre_fields", return_value=[]).start()
        import argparse
        music_tidy_file.file_music(argparse.Namespace(apply=True, yes=False, library=None, paths=[str(self.album)], album=None, keep_both=True))
        self.assert_library_kept(calls, have)
        self.assertIn("import", [c[0] for c in calls])

    def test_keep_both_files_a_part_of_an_album_too(self):
        # Keep both on one disc of an album asked again, for ever: the count was checked before the answer.
        calls = self.beets()
        have = self.library_has(5, calls)
        mock.patch.object(music_tidy_file.mo, "read_genre_fields", return_value=[]).start()
        import argparse
        music_tidy_file.file_music(argparse.Namespace(apply=True, yes=False, library=None, paths=[str(self.album)], album=None, keep_both=True))
        self.assert_library_kept(calls, have)
        self.assertIn("import", [c[0] for c in calls])

    def test_one_song_of_an_album_the_library_has_more_of_is_left_and_said(self):
        calls = self.beets()
        have = self.library_has(5, calls)
        res = self.file()
        self.assertEqual(self.trashed, [], "neither the library's songs nor the download go anywhere")
        self.assertTrue(all(h.exists() for h in have))
        self.assertNotIn("rm", [c[0] for c in calls])
        self.assertNotIn("import", [c[0] for c in calls])
        self.assertFalse(res["ok"])
        self.assertEqual(res["partial"], [str(self.album)])
        self.assertEqual(res["why"], "Part of an album you have: 3 of its 5 songs.")

    def songs_in_library(self, calls, length="3:41", here=True):
        """beets knows Intro by Mustard, 3:41, on Perfect Ten; the download's songs say Mustard, Intro, 221.4 s."""
        song = self.touch(self.lib["music"] / "Mustard" / "Perfect Ten (2019)" / "01 Intro.mp3")
        if not here:
            song.unlink()

        class FakeBeet:
            def __init__(self, d):
                pass

            def __call__(self, *a):
                calls.append(a)
                if a[0] == "ls" and "title:=~Intro" in a:
                    return ["%s\tPerfect Ten\t%s" % (length, song)]
                return []
        mock.patch.object(music_tidy_file, "Beet", FakeBeet).start()
        mock.patch.object(music_tidy_file, "album_key", return_value=("Mustard", "Intro - Single")).start()
        mock.patch.object(mc, "media_facts", return_value={"tags": {"artist": "Mustard", "title": "Intro"}, "duration": 221.4}).start()
        mock.patch.object(music_tidy_file, "lyrics").start()

    def test_a_song_already_in_the_library_on_another_album_waits_saying_so(self):
        # A song already in the library is found as a copy, not filed again.
        calls = self.beets()
        self.songs_in_library(calls)
        res = self.file()
        self.assertNotIn("import", [c[0] for c in calls], "not filed a second time")
        self.assertEqual(self.trashed, [], "nothing thrown away without a click")
        self.assertFalse(res["ok"])
        self.assertEqual(res["dupes"], [str(self.album)])
        self.assertIn("Already in your library: Intro (Perfect Ten) and 2 more", res["why"])

    def test_keep_both_files_it_all_the_same(self):
        calls = self.beets()
        self.songs_in_library(calls)
        import argparse
        music_tidy_file.file_music(argparse.Namespace(apply=True, yes=False, library=None, paths=[str(self.album)], album=None, keep_both=True))
        self.assertIn("import", [c[0] for c in calls])

    def test_another_length_is_not_a_copy(self):
        calls = self.beets()
        self.songs_in_library(calls, length="4:30")  # another version: a remix, a live take
        self.file()
        self.assertIn("import", [c[0] for c in calls])

    def test_a_song_gone_from_the_drive_is_not_a_copy(self):
        calls = self.beets()
        self.songs_in_library(calls, here=False)  # beets still lists it; its file is gone
        self.file()
        self.assertIn("import", [c[0] for c in calls])

    def test_beets_lengths_are_read_as_seconds(self):
        self.assertEqual([music_tidy_file.beets_seconds(t) for t in ("3:41", "1:02:03", "221.5", "", "n/a")], [221.0, 3723.0, 221.5, None, None])

    def by_name(self, folder, lengths, releases=None, down=False):
        """What the folder's own name and its songs' lengths find on a made-up MusicBrainz."""
        d = self.tmp / "Downloads" / folder
        files = [self.touch(d / ("%02d track.mp3" % (i + 1))) for i in range(len(lengths))]
        rel = rumours()
        found = {"releases": releases if releases is not None else [{"id": RUMOURS, "title": "Rumours", "track-count": 3, "artist-credit": [{"name": "Fleetwood Mac"}]}]}

        def http(method, url, **kw):
            if down:
                raise RuntimeError("can't reach it")
            return found if "query=" in url else rel
        self.http_mock.side_effect = http
        mock.patch.object(music_tidy_album.time, "sleep").start()
        mock.patch.object(music_tidy_album, "song_length", side_effect=lambda f: lengths[files.index(f)]).start()
        return music_tidy_album.album_by_name(d, files)

    def test_a_folders_name_and_its_songs_lengths_name_the_album(self):
        right = [t["length"] for t in music_tidy_album.album_tracks(rumours())]
        folder = "Fleetwood Mac - Rumours (1977) [MP3]"
        self.assertEqual(self.by_name(folder, [n + 1 for n in right]), RUMOURS)
        self.assertEqual(self.by_name(folder, [right[0], right[1] + 9, right[2]]), "", "a song of another length: the person picks")
        self.assertEqual(self.by_name(folder, [right[0], None, right[2]]), "", "a length that can't be read")
        self.assertEqual(self.by_name("Rumours", right), "", "no artist said")
        self.assertEqual(self.by_name("Fleetwood Mac - Rumours - FLAC", right), RUMOURS, "the format after the album")
        self.assertEqual(self.by_name("Fleetwood Mac Rumours [320] kbps Someone[GRP]\u2b50", right), RUMOURS, "the two run together in a rip's name")
        self.assertEqual(self.by_name("Rumours Live [FLAC]", right), "", "not exactly the artist and the album")
        self.http_mock.reset_mock()
        self.assertEqual(self.by_name("Fleetwood Mac Rumours", right), "", "any folder's name")
        self.assertFalse(self.http_mock.called, "a folder that doesn't read like a rip is never looked up")
        self.assertEqual(self.by_name(folder, right, down=True), "", "offline")
        self.assertEqual(self.by_name("Fleetwood Mac - Rumours (Special Edition jap) 1977 flac 16-44", right), RUMOURS, "an edition's name")
        accent = {"id": RUMOURS, "title": "Rumours", "track-count": 3, "artist-credit": [{"name": "Fl\u00e9etwood Mac"}]}
        self.assertEqual(self.by_name(folder, right, [accent]), RUMOURS, "an accent the folder leaves out")
        other = {"id": RUMOURS, "title": "Rumours", "track-count": 3, "artist-credit": [{"name": "A Tribute Band"}]}
        self.assertEqual(self.by_name(folder, right, [other]), "", "the same title by someone else")

    def test_a_downloads_name_without_what_the_rip_says(self):
        for name, want in (("Paper Lanterns - Low Tide, High Tide! - FLAC", ("Paper Lanterns", "Low Tide, High Tide!", True)),
                           ("Paper Lanterns Low Tide [320] kbps Someone[GRP]\u2b50", ("", "Paper Lanterns Low Tide", True)),
                           ("Paper Lanterns - Low Tide 320kbps", ("Paper Lanterns", "Low Tide", True)),
                           ("Low Tide (1991) [3CD Box Set] [EAC-FLAC]", ("", "Low Tide", True)),
                           ("Bloc Party - A Weekend In The City 2007 only1joe FLAC-EAC", ("Bloc Party", "A Weekend In The City", True)),
                           ("Boston - Don't Look Back (1978; 1994) [WV]", ("Boston", "Don't Look Back", False)),
                           ("Charlie Puth - Nine Track Mind (Special Edition jap) 2016 flac 16-44", ("Charlie Puth", "Nine Track Mind (Special Edition jap)", True)),
                           ("Celine Dion - The Colour Of My Love - 1993", ("Celine Dion", "The Colour Of My Love", False)),
                           ("Christina Aguilera - My Kind Of Christmas(2000) [EAC - FLAC] (oan)", ("Christina Aguilera", "My Kind Of Christmas", True)),
                           ("Paper Lanterns - 1989", ("Paper Lanterns", "1989", False)),
                           ("Paper Lanterns - Live 1975", ("Paper Lanterns", "Live 1975", False)),
                           ("Paper Lanterns - 1984 - FLAC", ("Paper Lanterns", "1984", True)),
                           ("David Bowie - \u2605", ("David Bowie", "\u2605", False)),
                           ("Ed Sheeran - \u00f7", ("Ed Sheeran", "\u00f7", False)),
                           ("new stuff", ("", "new stuff", False)), ("[Mum] birthday", ("", "birthday", False))):
            self.assertEqual(music_tidy_album.music_tags.parse_download_name(name), want, name)

    def test_songs_named_by_their_folder_are_filed_as_that_album(self):
        calls = self.beets()
        mock.patch.object(music_tidy_file, "album_key", side_effect=[("", ""), ("Fleetwood Mac", "Rumours")]).start()
        mock.patch.object(music_tidy_file, "album_by_name", return_value=RUMOURS).start()
        named = mock.patch.object(music_tidy_file, "name_album").start()
        self.file()
        self.assertEqual(named.call_args[0][2], RUMOURS)
        got = [c for c in calls if c[0] == "import"]
        self.assertEqual(got[0][1:3], ("--search-id", RUMOURS))

    def test_songs_with_no_names_are_not_filed_as_they_are(self):
        calls = self.beets()
        mock.patch.object(music_tidy_file, "can_fingerprint", return_value=False).start()
        mock.patch.object(music_tidy_file, "album_key", return_value=("", "")).start()
        res = self.file()
        self.assertFalse(res["ok"])
        self.assertEqual(res["why"], music_tidy_file.UNNAMED)
        self.assertFalse([c for c in calls if c[0] == "import"], "imported as they are, into a folder with no name")
        self.assertTrue(self.album.exists())

    def by_sound(self, matched):
        """beets with AcoustID: an import that matched moves the songs into the library; one that didn't leaves them."""
        calls = self.beets()
        lib = self.lib["music"] / "Fleetwood Mac" / "Rumours"

        class FakeBeet:
            def __init__(self, d):
                pass

            def __call__(self, *a):
                calls.append(a)
                if "import" in a and matched:
                    lib.mkdir(parents=True, exist_ok=True)
                    for f in sorted(Path(a[-1]).iterdir()):
                        shutil.move(str(f), str(lib / f.name))
                if a[0] == "ls" and matched:
                    return ["%d\t%s" % (i, p) for i, p in enumerate(sorted(lib.iterdir()))]
                return []
        mock.patch.object(music_tidy_file, "Beet", FakeBeet).start()
        mock.patch.object(music_tidy_file, "can_fingerprint", return_value=True).start()
        mock.patch.object(music_tidy_file, "album_key", return_value=("", "")).start()
        mock.patch.object(music_tidy_file, "lyrics").start()
        mock.patch.object(music_tidy_file.mo, "read_genre_fields", return_value=[]).start()
        shrunk = mock.patch.object(music_tidy_file, "shrink_lossless", side_effect=lambda f: f).start()
        return calls, shrunk

    def test_with_acoustid_songs_with_no_names_go_to_beets_first(self):
        # With AcoustID, beets tries them by their sound before Needs a look asks.
        calls, shrunk = self.by_sound(matched=True)
        res = self.file()
        imports = [c for c in calls if "import" in c]
        self.assertEqual(len(imports), 1)
        self.assertEqual(imports[0][0], "-c", "beets is told to skip what it can't match, not file it as it is")
        self.assertIn("quiet_fallback: skip", Path(imports[0][1]).read_text())
        self.assertTrue(res["ok"])
        self.assertEqual(res["songs"], 3)
        shrunk.assert_not_called()

    def test_with_acoustid_songs_it_cant_match_still_wait_in_needs_a_look(self):
        self.by_sound(matched=False)
        res = self.file()
        self.assertFalse(res["ok"])
        self.assertEqual(res["why"], music_tidy_file.UNNAMED)
        self.assertEqual(len(list(self.album.iterdir())), 3, "left where they were")

    def test_named_songs_are_filed_as_the_album_picked(self):
        calls = self.beets()
        named = []
        mock.patch.object(music_tidy_file, "name_album", side_effect=lambda *a: named.append(a)).start()
        mock.patch.object(music_tidy_file, "album_key", return_value=("", "")).start()
        self.file(album=RUMOURS)
        self.assertEqual(named[0][2:], (RUMOURS, True))
        self.assertIn(("import", "--search-id", RUMOURS, str(self.album)), calls)

    def test_an_album_id_that_isnt_one_is_refused(self):
        self.beets()
        with self.assertRaises(SystemExit):
            self.file(album="--library")

    def test_the_names_are_written_onto_the_songs(self):
        written = {}

        class Song(dict):
            tags = None

            def __init__(self, path):
                super().__init__()
                self.path = path

            def add_tags(self):
                self.tags = {}

            def __setitem__(self, k, v):
                if k == "musicbrainz_releasetrackid":
                    raise KeyError(k)  # a format with no place for it
                super().__setitem__(k, v)

            def save(self):
                written[Path(self.path).name] = dict(self)
        fake = mock.MagicMock()
        fake.File.side_effect = lambda p, easy=False: Song(p)
        mock.patch.dict(sys.modules, {"mutagen": fake}).start()
        tracks = music_tidy_album.album_tracks(rumours())
        pairs = list(zip(sorted(self.album.iterdir()), tracks))
        music_tidy_album.tag_as_album(pairs, rumours())
        self.assertEqual(written["02 track.mp3"], {
            "title": "Dreams", "artist": "Fleetwood Mac", "album": "Rumours", "albumartist": "Fleetwood Mac",
            "tracknumber": "2/3", "discnumber": "1/1", "date": "1977", "musicbrainz_albumid": RUMOURS,
            "musicbrainz_trackid": "r1-2"})

    def inbox_engine(self, ok=True):
        calls = []
        lib = self.lib["music"] / "Fleetwood Mac" / "Rumours"

        def engine(kind, paths, apply, extra=()):
            calls.append((kind, [Path(p) for p in paths], list(extra)))
            if not ok:
                return False, {"filed": [], "why": "That album has 11 songs and this has 3, with no track numbers to match them by."}
            out = []
            for f in sorted(Path(paths[0]).iterdir()):
                lib.mkdir(parents=True, exist_ok=True)
                shutil.move(str(f), str(lib / f.name))
                out.append(str(lib / f.name))
            return True, {"filed": [str(lib)], "songs_filed": out}
        mock.patch.object(inbox_file, "engine", side_effect=engine).start()
        return calls

    def test_the_sweep_leaves_them_in_needs_a_look_with_why(self):
        mock.patch.object(inbox_file, "engine", return_value=(False, {"filed": [], "why": music_tidy_file.UNNAMED})).start()
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec=None, audio=("mp3",), duration=200)).start()
        try:
            inbox.sweep(apply=True)
        except SystemExit:
            pass
        got = json.loads(self.needs.read_text())
        self.assertEqual([(n["name"], n["kind"], n["why"]) for n in got], [("new stuff", "music", music_tidy_file.UNNAMED)])

    def test_name_these_songs_files_them_as_the_album(self):
        calls = self.inbox_engine()
        inbox.name_as(str(self.album), "album", [RUMOURS.upper()])
        self.assertEqual(calls, [("music", [self.album], ["--album", RUMOURS])])
        entry = json.loads(self.log.read_text().splitlines()[-1])
        self.assertEqual(entry["title"], "Rumours · Fleetwood Mac")
        self.assertEqual(entry["did"][0], "named by you, then filed")
        self.assertEqual(len(entry["files"]), 3, "Undo moves back exactly these songs")
        self.assertEqual(json.loads(self.needs.read_text()), [])

    def test_an_album_that_doesnt_fit_stays_in_needs_a_look_saying_why(self):
        self.inbox_engine(ok=False)
        with self.assertRaises(SystemExit):
            inbox.name_as(str(self.album), "album", [RUMOURS])
        got = json.loads(self.needs.read_text())
        self.assertEqual([n["name"] for n in got], ["new stuff"])
        self.assertTrue(got[0]["why"].startswith("Still couldn't file it: That album has 11 songs"))

    def test_name_needs_an_album_id(self):
        self.inbox_engine()
        for words in ([], ["Rumours"], [RUMOURS, "extra"], ["--library"]):
            with self.assertRaises(SystemExit):
                inbox.name_as(str(self.album), "album", words)
