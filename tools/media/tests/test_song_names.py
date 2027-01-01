"""Songs a download site signed, songs with no name, and clean albums, on real mp3, m4a, flac and ogg files."""
import json
import os
import shutil
import subprocess
import sys
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import music_song_names as sn  # noqa: E402
import music_songs as ms  # noqa: E402
import music_tidy_cleanup as cu  # noqa: E402
import music_tidy_explicit as ex  # noqa: E402
import trash_restore  # noqa: E402
from media_testbase import Base  # noqa: E402

try:
    import mutagen
except ImportError:
    mutagen = None


def recording(title, artist, seconds, *releases):
    return {"title": title, "length": seconds * 1000, "artist-credit": [{"name": artist, "artist": {"name": artist}}], "releases": [
        {"title": t, "status": "Official", "date": d, "release-group": {"primary-type": k, "secondary-types": more},
         "media": [{"track-count": 14, "track": [{"number": "9"}]}]} for t, d, k, more in releases]}


class Words(unittest.TestCase):
    def test_a_sites_name_goes_and_a_name_that_looks_like_one_stays(self):
        for was, now in (("The Weeknd [mp3xa.fm]", "The Weeknd"), ("Blinding Lights (www.Some-Site.ru)", "Blinding Lights"), ("mp3xa.fm", ""),
                         ("Hello - mp3clan.com", "Hello"), ("Hello [Downloaded from tubidy.mobi]", "Hello"), ("Hello mp3xa.fm mp3xa.fm", "Hello")):
            self.assertEqual(sn.unsigned(was), now)
        for stays in ("will.i.am", "Dot.com", "Scream & Shout (feat. will.i.am)", "Mr. Morale", "S.T.A.Y", "Love.com", "Song 2", "", "OK Computer [Live]"):
            self.assertEqual(sn.unsigned(stays), stays)
        self.assertEqual(sn.unsigned("Hits.fm", {"hits.fm"}), "", "one that signed the song in brackets")

    def test_what_a_files_name_says(self):
        self.assertEqual(sn.from_file("01 - ABBA - Waterloo [mp3xa.fm]", ()), [("ABBA", "Waterloo"), ("Waterloo", "ABBA")])
        self.assertEqual(sn.from_file("1-07 Waterloo", ()), [("", "Waterloo")])
        self.assertEqual(sn.from_file("99 Problems", ()), [("", "Problems")])
        self.assertEqual(sn.from_file("07", ()), [("", "07")])


class Lookup(Base):
    def ask(self, *recordings, artist="The Weeknd", title="Blinding Lights", length=200.0):
        with mock.patch.object(sn.mc, "http_json", return_value={"recordings": list(recordings)}), mock.patch.object(sn.time, "sleep"):
            return sn.lookup(artist, title, length)

    def test_the_album_it_came_out_on_not_a_compilation_or_the_single(self):
        got = self.ask(recording("Blinding Lights", "The Weeknd", 201, ("The Highlights", "2021-02-05", "Album", ["Compilation"]),
                                 ("Blinding Lights", "2019-11-29", "Single", []), ("After Hours", "2020-03-20", "Album", [])))
        self.assertEqual(got, {"artist": "The Weeknd", "title": "Blinding Lights", "album": "After Hours", "by": "The Weeknd", "track": "9/14"})

    def test_another_length_title_or_artist_is_not_it(self):
        on = ("After Hours", "2020", "Album", [])
        self.assertEqual(self.ask(recording("Blinding Lights", "The Weeknd", 260, on), recording("Blinding Lights (Remix)", "The Weeknd", 200, on),
                                  recording("Blinding Lights", "Somebody", 200, on)), {})

    def test_no_answer_is_not_a_no(self):
        with mock.patch.object(sn.mc, "http_json", side_effect=RuntimeError("offline")), mock.patch.object(sn.time, "sleep"):
            self.assertIsNone(sn.lookup("A", "B", 1))


@unittest.skipUnless(mutagen and shutil.which("ffmpeg"), "needs mutagen and ffmpeg")
class Files(Base):
    def setUp(self):
        super().setUp()
        self.music, self.log = self.lib["music"], self.tmp / "trash.jsonl"
        env = mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": "music-cleanup-1", "HOMELAB_MEDIA_TRASH_LOG": str(self.log)})
        env.start()
        self.addCleanup(env.stop)
        self.answers = {}
        for on, name, new in ((cu, "need", None), (cu, "keep_awake", None), (cu, "heard", lambda p: None), (sn, "lookup", self.lookup)):
            p = mock.patch.object(on, name, **({"side_effect": new} if new else {}))
            p.start()
            self.addCleanup(p.stop)

    def lookup(self, artist, title, length):
        return self.answers.get((artist, title), {})

    def song(self, rel, **tags):
        p = self.music / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(["ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=duration=2", "-map_metadata", "-1", "-fflags", "+bitexact", str(p)], check=True)
        f = mutagen.File(str(p), easy=True)
        if f.tags is not None:
            f.delete()
            f = mutagen.File(str(p), easy=True)
        if tags:
            if f.tags is None:
                f.add_tags()
            for k, v in tags.items():
                f.tags[k] = [v]
            f.save()
        return p

    def says(self, p):
        r = ms.read(p)
        return r["artist"], r["by"], r["album"], r["title"], r["track"]

    def run_it(self, *paths):
        self.out.truncate(0)
        self.out.seek(0)
        cu.cleanup(SimpleNamespace(paths=list(paths), apply=bool(paths), yes=True, library=None))
        return self.results()[-1]

    def undo(self):
        thrown = trash_restore.thrown(self.log, "music-cleanup-1")
        for e in reversed(thrown):
            if e.get("was") is None and e["from"] != e["to"]:
                self.assertEqual(trash_restore.move_back(e), "")
        lst = self.tmp / "l.json"
        lst.write_text(json.dumps([{"path": e["from"], "was": e["was"], "now": e["now"]} for e in thrown if e.get("was") is not None]))
        cu.names_back(SimpleNamespace(paths=[str(lst)]))
        self.assertEqual(self.results()[-1]["stayed"], [])

    def test_a_signed_song_is_named_goes_to_its_album_and_undo_puts_it_back(self):
        for ext in (".mp3", ".m4a", ".flac", ".ogg"):
            with self.subTest(ext):
                p = self.song("The Weeknd [mp3xa.fm]/mp3xa.fm/Blinding Lights [mp3xa.fm]" + ext, artist="The Weeknd [mp3xa.fm]", albumartist="The Weeknd [mp3xa.fm]",
                              album="mp3xa.fm", title="Blinding Lights [mp3xa.fm]")
                self.answers["The Weeknd", "Blinding Lights"] = {"artist": "The Weeknd", "title": "Blinding Lights", "album": "After Hours", "by": "The Weeknd", "track": "9/14"}
                was = self.says(p)
                look = self.run_it()
                self.assertEqual([(r["artist"], r["name"], r["album"]) for r in look["names"]], [("The Weeknd", "Blinding Lights", "After Hours")])
                self.assertEqual(self.says(p), was, "a look changes nothing")
                did = self.run_it("names", look["names"][0]["id"])
                self.assertEqual((did["done"], did["failed"], did["names"], did["unnamed"]), (1, 0, [], []))
                new = self.music / "The Weeknd" / "After Hours" / ("09 Blinding Lights" + ext)
                self.assertEqual(self.says(new), ("The Weeknd", "The Weeknd", "After Hours", "Blinding Lights", 9))
                self.assertFalse(p.parent.exists())
                self.undo()
                self.assertEqual(self.says(p), was)
                shutil.rmtree(str(self.music))
                self.music.mkdir()
                self.log.unlink()

    def test_a_song_with_no_tags_at_all(self):
        for ext in (".mp3", ".m4a", ".flac", ".ogg"):
            with self.subTest(ext):
                p = self.song("ABBA - Waterloo" + ext)
                self.answers["ABBA", "Waterloo"] = {"artist": "ABBA", "title": "Waterloo", "album": "Waterloo", "by": "ABBA", "track": "1/11"}
                self.assertEqual(self.run_it("names")["done"], 1)
                self.assertEqual(self.says(self.music / "ABBA/Waterloo" / ("01 Waterloo" + ext)), ("ABBA", "ABBA", "Waterloo", "Waterloo", 1))
                self.undo()
                self.assertEqual(self.says(p), ("", "", "", "", 0))
                shutil.rmtree(str(self.music))
                self.music.mkdir()
                self.log.unlink()

    def test_one_nobody_knows_is_listed_and_left(self):
        p = self.song("New folder/track 7.mp3")
        look = self.run_it()
        self.assertEqual((look["names"], [r["name"] for r in look["unnamed"]]), ([], ["track 7.mp3"]))
        self.assertEqual(self.run_it("names")["done"], 0)
        self.assertTrue(p.exists())

    def test_a_song_really_called_untitled_is_left(self):
        # The owner, Dec 31: "[untitled]: Fixed, but it came back".
        for name in ("[untitled]", "Untitled"):
            with self.subTest(name):
                p = self.song("Sigur/( )/01 %s.mp3" % name, artist="Sigur", albumartist="Sigur", album="( ) One", title=name)
                look = self.run_it()
                self.assertEqual((look["names"], look["unnamed"]), ([], []))
                self.assertEqual(self.says(p)[3], name)
        p = self.song("Sigur/( )/02 Vaka.mp3", artist="Sigur", title="Untitled")
        self.answers["Sigur", "Vaka"] = {"artist": "Sigur", "title": "Vaka", "album": "( ) One", "by": "Sigur", "track": "2/8"}
        self.assertEqual([r["name"] for r in self.run_it()["names"]], ["Vaka"], "no album: still a missing name")

    def test_a_name_that_would_change_nothing_is_not_found(self):
        self.song("ABBA/Gold/01 Unknown.mp3", artist="ABBA", album="Gold", title="Unknown")
        self.answers["ABBA", "Unknown"] = {"artist": "ABBA", "title": "Unknown", "album": "Gold", "by": "ABBA", "track": ""}
        self.assertEqual(self.run_it()["names"], [])

    def test_the_albums_other_songs_say_which_it_is(self):
        for i in (1, 2):
            self.song("ABBA/Gold/%02d Song %d.mp3" % (i, i), artist="ABBA", album="Gold", title="Song %d" % i, tracknumber=str(i))
        p = self.song("ABBA/Gold/03 Fernando.mp3")
        self.assertEqual(self.run_it("names")["done"], 1)
        self.assertEqual(self.says(p)[:4], ("ABBA", "ABBA", "Gold", "Fernando"))

    def test_offline_waits_for_the_next_look(self):
        self.song("x.mp3", artist="ABBA", title="Waterloo")
        with mock.patch.object(sn, "lookup", return_value=None):
            look = self.run_it()
        self.assertEqual((look["names"], look["unnamed"]), ([], []))
        self.assertEqual([r["album"] for r in self.run_it()["names"]], ["Waterloo"], "on no album MusicBrainz knows: a single")

    def test_a_song_is_never_put_over_another(self):
        self.song("ABBA/Waterloo/01 Waterloo.mp3", artist="ABBA", album="Waterloo", title="Waterloo", tracknumber="1")
        p = self.song("ABBA - Waterloo.mp3")
        self.answers["ABBA", "Waterloo"] = {"artist": "ABBA", "title": "Waterloo", "album": "Waterloo", "by": "ABBA", "track": "1/11"}
        self.run_it("names")
        self.assertTrue(p.exists())
        self.assertEqual(self.says(p)[0], "ABBA", "named where it is; Music copies sees to the two")

    def test_a_clean_album_loses_the_word_and_is_still_found_to_swap(self):
        for ext in (".mp3", ".m4a", ".flac", ".ogg"):
            with self.subTest(ext):
                p = self.song("Drake/Maid of Honour/01 A" + ext, artist="Drake", album="Maid of Honour (clean)", title="A", tracknumber="1")
                look = self.run_it()
                self.assertEqual([(r["name"], r["to"]) for r in look["albums"]], [("Maid of Honour (clean)", "Maid of Honour")])
                self.assertEqual(self.run_it("albums")["done"], 1)
                self.assertEqual(self.says(p)[2], "Maid of Honour")
                self.assertEqual(ms.read(p)["advice"], "2")
                self.assertEqual([(a["shown"], a["album"]) for a in ex.clean_albums(self.music)], [("Maid of Honour (clean)", "Maid of Honour")])
                self.assertEqual(self.run_it()["albums"], [], "not found again")
                self.undo()
                self.assertEqual(self.says(p)[2], "Maid of Honour (clean)")
                self.assertEqual(ms.read(p)["advice"], "")
                p.unlink()
                self.log.unlink()


if __name__ == "__main__":
    unittest.main()
