"""Music: playlists, beets in its venv, genres, lyrics, and naming an album from MusicBrainz."""
import json
import os
import re
import shutil
import sys
import time
import unittest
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
import music_tidy_lyrics  # noqa: E402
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
                mock.patch.object(music_tidy_common.subprocess, "call", return_value=0) as call, \
                mock.patch.dict(os.environ, {"MUSIC_TIDY_CHILD": ""}):
            with self.assertRaises(SystemExit) as done:
                music_tidy_common.need(["no_such_module_here"])
        self.assertEqual(done.exception.code, 0)
        self.assertEqual(made, [False], "the broken venv went before the setup ran")
        self.assertEqual(call.call_args[0][0][0], str(py))
        self.assertEqual(Path(call.call_args[0][0][1]).resolve(), (HERE / "music_tidy.py").resolve(),
                         "the entry the app runs restarts, not the module need() is in")
        self.assertTrue(keep.exists(), "beets' own files stay")

    def test_a_working_venv_is_kept(self):
        if os.name == "nt":
            self.skipTest("a shell script stands in for Python only off Windows")
        py = music_tidy_common.venv_python()
        py.parent.mkdir(parents=True)
        py.write_text("#!/bin/sh\nexit 0\n")
        py.chmod(0o755)
        with mock.patch.object(music_tidy_common.mo, "bootstrap") as bootstrap, \
                mock.patch.dict(sys.modules, {"no_such_module_here": None}), \
                mock.patch.object(music_tidy_common.subprocess, "call", return_value=0), \
                mock.patch.dict(os.environ, {"MUSIC_TIDY_CHILD": ""}):
            with self.assertRaises(SystemExit):
                music_tidy_common.need(["no_such_module_here"])
        bootstrap.assert_not_called()
        self.assertTrue(py.exists())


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
        for v in ("3.10", "3.11", "3.12", "3.13", "3.14"):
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

    def test_python_older_than_3_10_is_told_plainly(self):
        with self.assertRaises(SystemExit):
            self.bootstrap(version=(3, 9, 6))
        self.assertIn("3.10", self.out.getvalue())

    def test_a_python_without_pins_installs_nothing(self):
        with self.assertRaises(SystemExit):
            self.bootstrap(version=(3, 15, 0))
        self.assertEqual(self.installs(self.calls), [])
        self.assertIn("3.10 to 3.14", self.out.getvalue())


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


class Lyrics(Base):
    def run_lyrics(self, have, found, title="Song"):
        song = self.touch(self.lib["music"] / "A" / "B" / "01 Song.mp3")
        writes = []
        mock.patch.object(music_tidy_lyrics, "need").start()
        mock.patch.object(music_tidy_lyrics, "song_info", return_value={"title": title, "artist": "A", "album": "B", "duration": 200}).start()
        mock.patch.object(music_tidy_lyrics, "read_lyrics", return_value=have).start()
        mock.patch.object(music_tidy_lyrics, "lrclib", return_value=found).start()
        mock.patch.object(music_tidy_lyrics, "write_lyrics", side_effect=lambda p, t, w: writes.append((p, t, w))).start()
        mock.patch.object(music_tidy_lyrics.time, "sleep").start()
        music_tidy_lyrics.lyrics(mock.Mock(library=None, check=False), files=[song])
        return writes, self.results()[-1]

    def test_plain_lyrics_are_replaced_by_synced(self):
        writes, res = self.run_lyrics(("la la", False), {"syncedLyrics": "[00:01.00] la la", "plainLyrics": "la la"})
        self.assertEqual(writes[0][1], "[00:01.00] la la")
        self.assertEqual((res["upgraded"], res["synced"]), (1, 1))

    def test_synced_lyrics_are_kept(self):
        writes, res = self.run_lyrics(("[00:01.00] mine", True), {"syncedLyrics": "[00:01.00] theirs"})
        self.assertEqual(writes, [])

    def test_instrumentals_are_skipped(self):
        writes, res = self.run_lyrics(("", False), {"syncedLyrics": "x"}, title="Black Samson (Instrumental)")
        self.assertEqual(writes, [])
        self.assertEqual(res["instrumental"], 1)
        writes, res = self.run_lyrics(("", False), {"instrumental": True})
        self.assertEqual(writes, [])

    def test_plain_only_when_there_is_nothing(self):
        writes, _ = self.run_lyrics(("", False), {"syncedLyrics": None, "plainLyrics": "words"})
        self.assertEqual(writes[0][1], "words")
        writes2, _ = self.run_lyrics(("old words", False), {"syncedLyrics": None, "plainLyrics": "new words"})
        self.assertEqual(len(writes2), 0, "plain never replaces plain")

    def test_songs_lrclib_has_nothing_for_are_asked_again_only_after_a_month(self):
        asked = []
        def run():
            song = self.lib["music"] / "A" / "B" / "01 Song.mp3"
            if not song.exists():
                self.touch(song)
            mock.patch.object(music_tidy_lyrics, "need").start()
            mock.patch.object(music_tidy_lyrics, "song_info", return_value={"title": "Song", "artist": "A", "album": "B", "duration": 200}).start()
            mock.patch.object(music_tidy_lyrics, "read_lyrics", return_value=("", False)).start()
            mock.patch.object(music_tidy_lyrics, "lrclib", side_effect=lambda info: asked.append(info) or None).start()
            mock.patch.object(music_tidy_lyrics.time, "sleep").start()
            music_tidy_lyrics.lyrics(mock.Mock(library=None, check=False), files=[song])
            return self.results()[-1]
        res = run()
        self.assertEqual((res["not_found"], res["none"], len(asked)), (1, 0, 1), "asked once, and it is not counted as still to ask")
        self.assertIn("aren't on LRCLIB yet: asked again in a month", self.out.getvalue())
        res = run()
        self.assertEqual((res["not_found"], len(asked)), (1, 1), "a second run doesn't ask again")
        later = music_tidy_lyrics.time.time() + 31 * 86400
        with mock.patch.object(music_tidy_lyrics.time, "time", return_value=later):
            run()
        self.assertEqual(len(asked), 2, "after a month it is asked again")

    def test_untagged_songs_are_counted_apart(self):
        song = self.touch(self.lib["music"] / "x.mp3")
        mock.patch.object(music_tidy_lyrics, "need").start()
        mock.patch.object(music_tidy_lyrics, "song_info", return_value=None).start()
        music_tidy_lyrics.lyrics(mock.Mock(library=None, check=False), files=[song])
        res = self.results()[-1]
        self.assertEqual((res["untagged"], res["none"]), (1, 0), "no title to ask with: not a song that could get lyrics")


    def test_ape_pass_before_writing(self):
        song = self.touch(self.lib["music"] / "x.mp3")
        order = []
        mock.patch.object(mc.mo, "has_ape", return_value=True).start()
        mock.patch.object(mc.mo, "strip_ape", side_effect=lambda p: order.append("ape")).start()
        fake = mock.MagicMock()
        fake.File.side_effect = lambda p: order.append("write") or None
        with mock.patch.dict(sys.modules, {"mutagen": fake}):
            with self.assertRaises(RuntimeError):
                music_tidy_lyrics.write_lyrics(song, "[00:01.00] x", "embed")
        self.assertEqual(order, ["ape", "write"])

    def test_a_translation_after_each_caret_gets_a_line_of_its_own(self):
        have = "[ar:Bad Bunny]\n[00:01.00]¡NUEVAYoL!^NEW YORK!\n[00:04.50]Si te quieres divertir^If you want to have fun\n[00:08.00]\n"
        writes, res = self.run_lyrics((have, True), None)
        self.assertEqual(len(writes), 1, "rewritten without asking LRCLIB")
        self.assertEqual((res["cleaned"], res["synced"], res["added"]), (1, 1, 0))
        self.assertIn("each is on its own line under its original now", self.out.getvalue())

    def test_the_check_counts_songs_with_two_languages_on_a_line(self):
        # The check changes nothing, but says how many songs a run would set apart, so Tidy Up's Overview
        # can offer it even when every song has lyrics already.
        have = "[00:01.00]¡NUEVAYoL!^NEW YORK!\n[00:04.50]Si te quieres divertir^If you want to have fun\n"
        song = self.touch(self.lib["music"] / "A" / "B" / "01 Song.mp3")
        writes = []
        mock.patch.object(music_tidy_lyrics, "need").start()
        mock.patch.object(music_tidy_lyrics, "song_info", return_value={"title": "Song", "artist": "A", "album": "B", "duration": 200}).start()
        mock.patch.object(music_tidy_lyrics, "read_lyrics", return_value=(have, True)).start()
        mock.patch.object(music_tidy_lyrics, "write_lyrics", side_effect=lambda p, t, w: writes.append(p)).start()
        music_tidy_lyrics.lyrics(mock.Mock(library=None, check=True), files=[song])
        res = self.results()[-1]
        self.assertEqual(writes, [], "a check writes nothing")
        self.assertEqual((res["synced"], res["to_clean"], res["cleaned"]), (1, 1, 0))
        self.assertIn("translation after a caret", self.out.getvalue())

    def test_lyrics_without_carets_are_left_alone(self):
        writes, res = self.run_lyrics(("[00:01.00] one ^ two\n[00:02.00] three\n[00:03.00] four", True), None)
        self.assertEqual((writes, res["cleaned"]), ([], 0), "one caret in a song is a word, not a translation")

    def test_plain_lyrics_with_carets_get_synced_ones(self):
        writes, res = self.run_lyrics(("¡NUEVAYoL!^NEW YORK!\nSi te quieres divertir^If you want to have fun", False),
                                      {"syncedLyrics": "[00:01.00]¡NUEVAYoL!\n[00:04.50]Si te quieres divertir"})
        self.assertEqual(writes[-1][1], "[00:01.00]¡NUEVAYoL!\n[00:04.50]Si te quieres divertir")
        self.assertEqual((res["upgraded"], res["synced"]), (1, 1))

    def test_lyrics_are_tidied_when_lrclib_does_not_answer(self):
        # Thousands of songs kept two languages on one line. Each was asked about first, and
        # when LRCLIB didn't answer (blocked, slow, down) the song was skipped and never set apart.
        song = self.touch(self.lib["music"] / "A" / "B" / "01 Song.mp3")
        writes = []
        mock.patch.object(music_tidy_lyrics, "need").start()
        mock.patch.object(music_tidy_lyrics, "song_info", return_value={"title": "Song", "artist": "A", "album": "B", "duration": 200}).start()
        mock.patch.object(music_tidy_lyrics, "read_lyrics", return_value=("¡NUEVAYoL!^NEW YORK!\nSi te quieres divertir^If you want to have fun", False)).start()
        mock.patch.object(music_tidy_lyrics, "lrclib", side_effect=RuntimeError("GET https://lrclib.net/api/get: timed out")).start()
        mock.patch.object(music_tidy_lyrics, "write_lyrics", side_effect=lambda p, t, w: writes.append(t)).start()
        mock.patch.object(music_tidy_lyrics.time, "sleep").start()
        music_tidy_lyrics.lyrics(mock.Mock(library=None, check=False, tidy=False), files=[song])
        res = self.results()[-1]
        self.assertEqual(len(writes), 1, "set apart though LRCLIB didn't answer")
        self.assertEqual((res["cleaned"], res["failed"]), (1, 1))

    def test_tidying_alone_asks_lrclib_nothing(self):
        # lyrics --tidy: the songs' own lyrics set right on this computer, every one, in minutes, with no
        # question to LRCLIB, so thousands of songs never wait on the network.
        songs = [self.touch(self.lib["music"] / "A" / "B" / ("%02d Song.mp3" % i)) for i in (1, 2)]
        have = {str(songs[0]): ("¡NUEVAYoL!^NEW YORK!\nSi te quieres divertir^If you want to have fun", False), str(songs[1]): ("", False)}
        writes, asked = [], []
        mock.patch.object(music_tidy_lyrics, "need").start()
        mock.patch.object(music_tidy_lyrics, "song_info", return_value={"title": "Song", "artist": "A", "album": "B", "duration": 200}).start()
        mock.patch.object(music_tidy_lyrics, "read_lyrics", side_effect=lambda p: have[str(p)]).start()
        mock.patch.object(music_tidy_lyrics, "lrclib", side_effect=lambda info: asked.append(info) or None).start()
        mock.patch.object(music_tidy_lyrics, "write_lyrics", side_effect=lambda p, t, w: writes.append(p)).start()
        music_tidy_lyrics.lyrics(mock.Mock(library=None, check=False, tidy=True), files=songs)
        res = self.results()[-1]
        self.assertEqual((asked, writes), ([], [songs[0]]))
        self.assertEqual((res["cleaned"], res["none"], res["tidy"]), (1, 1, True))
        self.assertIn("languages on one line set apart in 1 songs", self.out.getvalue())

    def test_songs_remembered_by_the_older_lookup_are_asked_again(self):
        song = self.touch(self.lib["music"] / "A" / "B" / "01 Song.mp3")
        mc.mo.state_dir().mkdir(parents=True, exist_ok=True)
        music_tidy_lyrics._not_found_path().write_text(json.dumps({str(song): time.time()}), encoding="utf-8")
        asked = []
        mock.patch.object(music_tidy_lyrics, "need").start()
        mock.patch.object(music_tidy_lyrics, "song_info", return_value={"title": "Song", "artist": "A", "album": "B", "duration": 200}).start()
        mock.patch.object(music_tidy_lyrics, "read_lyrics", return_value=("words", False)).start()
        mock.patch.object(music_tidy_lyrics, "lrclib", side_effect=lambda info: asked.append(info) or None).start()
        mock.patch.object(music_tidy_lyrics.time, "sleep").start()
        music_tidy_lyrics.lyrics(mock.Mock(library=None, check=False), files=[song])
        self.assertEqual(len(asked), 1)
        saved = json.loads(music_tidy_lyrics._not_found_path().read_text(encoding="utf-8"))
        self.assertEqual((saved["version"], list(saved["songs"])), (music_tidy_lyrics.NOT_FOUND_VERSION, [str(song)]))


class LyricsText(Base):
    def test_lyrics_from_outside_are_plain_text_of_a_sensible_size(self):
        # LRCLIB's text goes into every song's tags, which Navidrome, Jellyfin and each player show: no control
        # characters (a NUL ends some players' reading, an escape sequence drives a terminal), and nothing huge.
        got = music_tidy_lyrics.normalize_lyrics("[00:01.00]one\x00\x1b[31m red\x07\n\ttwo\x7f")
        self.assertEqual(got, "[00:01.00]one[31m red\n\ttwo")
        song = self.touch(self.lib["music"] / "A" / "01.mp3")
        with self.assertRaises(RuntimeError):
            music_tidy_lyrics.write_lyrics(song, "la " * 50000, "lrc")
        self.assertFalse(song.with_suffix(".lrc").exists(), "nothing written")

    def test_synced_is_read_through_a_byte_order_mark_and_old_line_endings(self):
        self.assertTrue(music_tidy_lyrics.is_synced("\ufeff[00:01.00]one"))
        self.assertTrue(music_tidy_lyrics.is_synced("[ti:x]\r[00:01.00]one\r[00:02.00]two"))
        self.assertTrue(music_tidy_lyrics.is_synced("[00:01,50]one"))
        self.assertFalse(music_tidy_lyrics.is_synced("one\ntwo [00:01] three"))

    def test_normalize_keeps_times_and_tags(self):
        got = music_tidy_lyrics.normalize_lyrics("\ufeff[ar:A]\r\n[00:01.00]Hola^Hello\r\n[00:02.00]\r\n[00:03.00]Adiós^Bye")
        self.assertEqual(got, "[ar:A]\n[00:01.00]Hola\n[00:01.00]Hello\n[00:02.00]\n[00:03.00]Adiós\n[00:03.00]Bye",
                         "both languages, the translation under its original at the same time")
        self.assertEqual(music_tidy_lyrics.normalize_lyrics("Hola^Hello\nAdiós^Bye"), "Hola\nHello\nAdiós\nBye")
        self.assertEqual(music_tidy_lyrics.normalize_lyrics("[00:01.00][00:09.00]Hola^Hello\n[00:02.00]Sí^"),
                         "[00:01.00][00:09.00]Hola\n[00:01.00][00:09.00]Hello\n[00:02.00]Sí", "a line's every time; no empty translation")

    def test_a_lyrics_file_beside_the_song_comes_first_as_in_navidrome(self):
        song = self.touch(self.lib["music"] / "A" / "B" / "01 NUEVAYoL.m4a")
        song.with_suffix(".txt").write_text("¡NUEVAYoL!^NEW YORK!\n", encoding="utf-8")
        self.assertEqual(music_tidy_lyrics.read_lyrics(song), ("¡NUEVAYoL!^NEW YORK!\n", False))
        song.with_suffix(".lrc").write_text("[00:01.00]¡NUEVAYoL!\n", encoding="utf-8")
        self.assertEqual(music_tidy_lyrics.read_lyrics(song)[1], True, ".lrc before .txt")

    def test_lyrics_go_beside_the_song_when_a_file_there_would_hide_the_tags(self):
        song = self.touch(self.lib["music"] / "A" / "B" / "01 NUEVAYoL.m4a")
        song.with_suffix(".txt").write_text("¡NUEVAYoL!^NEW YORK!\n", encoding="utf-8")
        fake = mock.MagicMock()
        with mock.patch.dict(sys.modules, {"mutagen": fake}):
            music_tidy_lyrics.write_lyrics(song, "[00:01.00]¡NUEVAYoL!^NEW YORK!\r\n[00:02.00]Si^If", "embed")
        fake.File.assert_not_called()
        self.assertEqual(song.with_suffix(".lrc").read_text(encoding="utf-8"), "[00:01.00]¡NUEVAYoL!\n[00:01.00]NEW YORK!\n[00:02.00]Si\n[00:02.00]If")
        self.assertTrue(music_tidy_lyrics.read_lyrics(song)[1])


class LrclibLookup(unittest.TestCase):
    def answer(self, routes):
        calls = []
        def http_json(method, url, **kw):
            calls.append(url)
            for path, ans in routes.items():
                if "/api/" + path + "?" in url:
                    if isinstance(ans, tuple):  # one answer after another
                        ans, routes[path] = ans[0], ans[1:]
                    if isinstance(ans, Exception):
                        raise ans
                    return ans
            raise AssertionError(url)
        mock.patch.object(mc, "http_json", side_effect=http_json).start()
        mock.patch.object(music_tidy_lyrics.time, "sleep").start()
        self.addCleanup(mock.patch.stopall)
        return calls

    def test_exact_record_first(self):
        calls = self.answer({"get": {"syncedLyrics": "[00:01.00] x"}})
        got = music_tidy_lyrics.lrclib({"title": "Song", "artist": "A", "album": "B", "duration": 200})
        self.assertEqual(got["syncedLyrics"], "[00:01.00] x")
        self.assertEqual(len(calls), 1)

    def test_search_when_the_exact_record_isnt_there(self):
        hits = [
            {"trackName": "Paranoid Android", "artistName": "Radiohead", "duration": 500, "syncedLyrics": "[00:01.00] far"},
            {"trackName": "Paranoid Android (Remastered 2017)", "artistName": "Radiohead", "duration": 384, "plainLyrics": "plain"},
            {"trackName": "Paranoid Android - 2009 Remaster", "artistName": "Radiohead", "duration": 385, "syncedLyrics": "[00:01.00] near"},
            {"trackName": "Paranoid Android", "artistName": "Someone Else", "duration": 383, "syncedLyrics": "[00:01.00] cover"},
        ]
        calls = self.answer({"get": RuntimeError("GET https://lrclib.net/api/get answered 404"), "search": hits})
        got = music_tidy_lyrics.lrclib({"title": "Paranoid Android", "artist": "Radiohead", "album": "OK Computer OKNOTOK", "duration": 383})
        self.assertEqual(got["syncedLyrics"], "[00:01.00] near", "the same title and artist, within 3 seconds, time-synced first")
        self.assertEqual(len(calls), 2)

    def test_no_album_or_length_goes_straight_to_search(self):
        calls = self.answer({"search": [{"trackName": "Hey Jude", "artistName": "The Beatles", "duration": 431, "plainLyrics": "Hey Jude"}]})
        got = music_tidy_lyrics.lrclib({"title": "Hey Jude", "artist": "The Beatles", "album": "", "duration": 0})
        self.assertEqual(got["plainLyrics"], "Hey Jude")
        self.assertTrue(all("/api/search?" in c for c in calls), "/api/get needs all four: never asked without them")

    def test_an_exact_record_with_plain_lyrics_alone_looks_for_synced_ones(self):
        exact = {"trackName": "NUEVAYoL", "artistName": "Bad Bunny", "plainLyrics": "¡NUEVAYoL!^NEW YORK!", "syncedLyrics": None}
        hits = [{"trackName": "NUEVAYoL", "artistName": "Bad Bunny", "duration": 183, "syncedLyrics": "[00:01.00]¡NUEVAYoL!^NEW YORK!"},
                {"trackName": "NUEVAYoL", "artistName": "Bad Bunny", "duration": 184, "syncedLyrics": "[00:01.00]¡NUEVAYoL!"}]
        calls = self.answer({"get": exact, "search": hits})
        got = music_tidy_lyrics.lrclib({"title": "NUEVAYoL", "artist": "Bad Bunny", "album": "DeBÍ TiRAR MáS FOToS", "duration": 183})
        self.assertEqual(got["syncedLyrics"], "[00:01.00]¡NUEVAYoL!^NEW YORK!", "synced, the closest length; a translation is kept")
        self.assertEqual(len(calls), 2)

    def test_an_exact_record_with_plain_lyrics_is_kept_when_none_are_synced(self):
        exact = {"plainLyrics": "words", "syncedLyrics": None}
        self.answer({"get": exact, "search": [{"trackName": "Song", "artistName": "A", "duration": 200, "plainLyrics": "other"}]})
        self.assertEqual(music_tidy_lyrics.lrclib({"title": "Song", "artist": "A", "album": "B", "duration": 200}), exact)

    def test_nothing_close_is_nothing(self):
        self.answer({"get": RuntimeError("GET https://lrclib.net/api/get answered 404"),
                     "search": [{"trackName": "Song", "artistName": "A", "duration": 290, "syncedLyrics": "x"}]})
        self.assertIsNone(music_tidy_lyrics.lrclib({"title": "Song", "artist": "A", "album": "B", "duration": 200}))

    def test_slow_down_is_answered_once(self):
        calls = self.answer({"get": (RuntimeError("GET https://lrclib.net/api/get answered 429"), {"syncedLyrics": "[00:01.00] x"})})
        self.assertEqual(music_tidy_lyrics.lrclib({"title": "Song", "artist": "A", "album": "B", "duration": 200})["syncedLyrics"], "[00:01.00] x")
        self.assertEqual(len(calls), 2)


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

    def library_has(self, songs, calls, takes=True):
        """The library's copy of this album, as beets lists it: songs of its own. Its import takes the download's
        songs into the library, as beets does (takes=False: it takes none, as when beets stops part-way)."""
        have = [self.touch(self.lib["music"] / "Mustard" / "Perfect Ten (2019)" / ("%02d.mp3" % i)) for i in range(1, songs + 1)]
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
        self.assertIn("The library has 5 songs of this album", res["why"])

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
