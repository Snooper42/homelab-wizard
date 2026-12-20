"""Lyrics: counted, set right on this computer, and asked of LRCLIB."""
import json
import sys
import time
import unittest
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import music_tidy_lyrics  # noqa: E402
from media_testbase import Base  # noqa: E402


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

    def test_each_songs_word_is_kept_for_librarys_albums_table(self):
        # Most lyrics are written into the songs, so Library can't count .lrc files: the check keeps each song's
        # word (synced, plain, instrumental, none) in its own folder, merged with an earlier run's, gone songs dropped.
        a = self.touch(self.lib["music"] / "A" / "B" / "01 Synced.mp3")
        b = self.touch(self.lib["music"] / "A" / "B" / "02 Plain.mp3")
        c = self.touch(self.lib["music"] / "A" / "B" / "03 None.mp3")
        d = self.touch(self.lib["music"] / "A" / "B" / "04 Song (Instrumental).mp3")
        have = {a: ("[00:01.00] x", True), b: ("words", False), c: ("", False), d: ("", False)}
        mock.patch.object(music_tidy_lyrics, "need").start()
        mock.patch.object(music_tidy_lyrics, "song_info", side_effect=lambda p: {"title": p.stem[3:], "artist": "A", "album": "B", "duration": 200}).start()
        mock.patch.object(music_tidy_lyrics, "read_lyrics", side_effect=lambda p: have[p]).start()
        writes = []
        mock.patch.object(music_tidy_lyrics, "write_lyrics", side_effect=lambda p, t, w: writes.append(p)).start()
        gone = str(self.lib["music"] / "A" / "B" / "05 Gone.mp3")
        path = music_tidy_lyrics._songs_path()
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps({gone: "synced", str(c): "plain"}), encoding="utf-8")
        music_tidy_lyrics.lyrics(mock.Mock(library=None, check=True), files=[a, b, c, d])
        kept = json.loads(path.read_text(encoding="utf-8"))
        self.assertEqual(kept, {str(a): "synced", str(b): "plain", str(c): "none", str(d): "instrumental"})
        self.assertEqual(writes, [], "a check writes nothing to the songs")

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
