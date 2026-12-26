"""Music cleanup: what's there twice, artists under several names, albums missing a song, what's out of place; each set
right and put back by Undo. Songs are plain files; their tags and sound are the fixture's."""
import json
import os
import sys
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import music_album_names as an  # noqa: E402
import music_songs as ms  # noqa: E402
import music_tidy_cleanup as cu  # noqa: E402
import trash_restore  # noqa: E402
from media_testbase import Base  # noqa: E402

MAC = "Fleetwood Mac"
SONGS = ["Second Hand News", "Dreams", "Never Going Back", "Go Your Own Way"]


class Cleanup(Base):
    def setUp(self):
        super().setUp()
        self.music, self.tags, self.sounds = self.lib["music"], {}, {}
        self.log = self.tmp / "trash.jsonl"
        env = mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": "music-cleanup-1", "HOMELAB_MEDIA_TRASH_LOG": str(self.log)})
        env.start()
        self.addCleanup(env.stop)
        for name, new in (("need", None), ("keep_awake", None), ("library", self.library), ("names_in", lambda t: t), ("set_names", self.set_names),
                          ("heard", lambda p: [self.sounds[str(p)]] * 900), ("differences", lambda a, b: 0 if a[0] == b[0] else None)):
            mock.patch.object(cu, name, **({"side_effect": new} if new else {})).start()
        mock.patch.object(cu.mc, "which", return_value="ffmpeg").start()
        mock.patch.object(cu.time, "sleep").start()
        mock.patch.object(mc.mo, "confirm", return_value=True).start()
        mock.patch.dict(sys.modules, {"mutagen": SimpleNamespace(File=lambda p, **_: SimpleNamespace(tags=self.names(p)))}).start()

    def song(self, rel, title, track, album="Rumours", by=MAC, size=100, rate=256000, sound=None, **more):
        p = self.touch(self.music / rel, size)
        self.tags[str(p)] = dict({"artist": by, "by": by, "album": album, "title": title, "track": track, "of": 0, "disc": 0, "len": 200.0, "rate": rate,
                                  "alac": False, "release": "", "artist_id": "", "version": "", "advice": "", "names": [by]}, **more)
        self.sounds[str(p)] = sound or title
        return p

    def album(self, folder, ext=".mp3", titles=SONGS, **more):
        return [self.song("%s/%02d %s%s" % (folder, i, t, ext), t, i, **more) for i, t in enumerate(titles, 1)]

    def moved(self, p):
        """A song's tags and sound go with its file, by its name."""
        for old in list(self.tags):
            if Path(old).name == p.name and not Path(old).exists():
                self.tags[str(p)], self.sounds[str(p)] = self.tags[old], self.sounds[old]

    def library(self, lib):
        out = []
        for p in mc.walk_files(lib, ms.SONGS):
            if str(p) not in self.tags:
                self.moved(p)
            st = p.stat()
            out.append(dict(self.tags[str(p)], p=p, rel=p.relative_to(lib).as_posix(), size=st.st_size, mark=[st.st_size, 1]))
        return out

    def names(self, p):
        return dict({"TPE1": list(self.tags[str(p)]["names"])}, **self.tags[str(p)].get("album_at", {}))

    def set_names(self, p, values):
        if "TPE1" not in values:
            at = dict(self.tags[str(p)]["album_at"], **values)
            self.tags[str(p)].update(album_at={k: v for k, v in at.items() if v}, album=at["TALB"][0])
            return
        self.tags[str(p)].update(names=values["TPE1"], by=values["TPE1"][0], artist=values["TPE1"][0])

    def run_it(self, *paths, apply=True):
        self.out.truncate(0)
        self.out.seek(0)
        cu.cleanup(SimpleNamespace(paths=list(paths), apply=apply and bool(paths), yes=True, library=None))
        return self.results()[-1]

    def files(self):
        return sorted(p.relative_to(self.music).as_posix() for p in self.music.rglob("*") if p.is_file())

    def thrown(self):
        return [Path(t).relative_to(self.music).as_posix() for t in self.trashed]

    # ------------------------------------------------ twice
    def test_the_lesser_copy_of_an_album_goes_and_the_better_stays(self):
        self.album("Mac/Rumours (1977)", ".flac", rate=900000)
        self.album("Mac/Rumours", rate=128000)
        self.touch(self.music / "Mac/Rumours/cover.jpg")
        look = self.run_it()
        self.assertEqual([(r["name"], r["songs"], r["keep"], r["drop"]) for r in look["twice"]], [("Rumours", 4, "FLAC", "MP3 128")])
        self.assertEqual((look["part"], self.trashed), ("", []), "a look changes nothing")
        did = self.run_it("twice", look["twice"][0]["id"])
        self.assertEqual((did["done"], did["twice"]), (1, []))
        self.assertEqual(self.thrown(), ["Mac/Rumours"], "the folder goes whole, its cover with it")

    def test_a_live_remixed_deluxe_or_clean_version_is_not_a_copy(self):
        self.album("Mac/Rumours", rate=900000)
        self.album("Mac/Live", album="Rumours (Live)")
        self.album("Mac/Deluxe", album="Rumours (Deluxe Edition)")
        self.album("Mac/Remaster", version="2004 remaster")
        self.album("Mac/Other take", sound="another recording")
        self.album("Mac/Longer", len=230.0)
        self.assertEqual(self.run_it()["twice"], [])
        self.album("Mac/Clean", advice="2")
        for p in self.music.glob("Mac/Rumours/*"):
            self.tags[str(p)]["advice"] = "1"
        self.assertEqual(self.run_it()["twice"], [])

    def test_a_copy_goes_only_when_nothing_is_lost_with_it(self):
        self.album("Mac/A", rate=320000, titles=SONGS[:3])
        self.album("Mac/B", ".flac", rate=900000, titles=SONGS[:2])
        self.assertEqual(self.run_it()["twice"], [], "the better copy has fewer songs: both stay")
        self.album("Mac/C", rate=128000, titles=SONGS[1:])
        self.assertEqual(self.run_it()["twice"], [], "each has a song the other hasn't")

    def test_a_song_twice_in_its_folder(self):
        self.album("Mac/Rumours")
        self.song("Mac/Rumours/02 Dreams 1.mp3", "Dreams", 2, rate=64000)
        self.touch(self.music / "Mac/Rumours/02 Dreams 1.lrc")
        self.song("Mac/Rumours/09 Dreams.mp3", "Dreams", 9)  # listed twice on the album: its own song
        self.assertEqual([(r["name"], r["songs"]) for r in self.run_it()["twice"]], [("Dreams", 0)])
        self.run_it("twice")
        self.assertEqual(self.thrown(), ["Mac/Rumours/02 Dreams 1.mp3", "Mac/Rumours/02 Dreams 1.lrc"])

    def test_a_copy_that_could_not_be_heard_is_left_and_heard_again(self):
        self.album("Mac/A")
        self.album("Mac/B")
        with mock.patch.object(cu, "heard", return_value=None):
            self.assertEqual(self.run_it()["twice"], [])
        self.assertEqual(len(self.run_it()["twice"]), 1)
        with mock.patch.object(cu.mc, "which", return_value=None):
            self.assertIsNone(self.run_it()["twice"], "without ffmpeg it says it can't tell")

    # ------------------------------------------------ album names
    def named(self, folder, name, version="", titles=SONGS, **more):
        at = dict({"TALB": [name]}, **({"TXXX:ALBUMVERSION": [version]} if version else {}))
        return self.album(folder, titles=titles, album=name, album_at=at, **more)

    def test_only_what_is_about_the_copy_leaves_a_name(self):
        for was, now in (("Views (explicit)", "Views"), ("39/Smooth [FLAC 24-96]", "39/Smooth"), ("X (PBTHAL 24/96)", "X"),
                         ("1989 [Explicit] (Deluxe)", "1989 (Deluxe)"), ("Sweetener (Deluxe, Explicit)", "Sweetener (Deluxe)"), ("Y (Hi-Res)", "Y"),
                         ("SOUR (Clean)", "SOUR"), ("evermore (deluxe, clean)", "evermore (deluxe)"), ("X [Clean Version]", "X")):
            self.assertEqual(an.name(was), now)
        for stays in ("25", "19", "Gold: Greatest Hits", "Rumours (Live)", "Rumours (2004 Remaster)", "Red (Taylor\u2019s Version)", "Two  spaces", "[Explicit]",
                      "Album (24)", "Mixtape (Version)", "In the Zone (CD 1)", "Rap (Web of Lies)", ""):
            self.assertEqual(an.name(stays), stays)
        self.assertEqual([an.version(v) for v in ("explicit", "video album, explicit", "deluxe", "")], ["", "video album", "deluxe", ""])

    def test_an_album_loses_its_label_and_undo_puts_it_back(self):
        songs = self.named("Drake/Views", "Views", "explicit")
        self.named("Adele/25", "25", by="Adele")
        self.named("Mac/Rumours", "Rumours (Deluxe)", "2004 remaster")
        look = self.run_it()
        self.assertEqual([(r["name"], r["to"], r["songs"]) for r in look["albums"]], [("Views (explicit)", "Views", 4)], "a name with nothing to lose isn't listed")
        self.assertEqual(self.tags[str(songs[0])]["album_at"]["TXXX:ALBUMVERSION"], ["explicit"], "a look changes nothing")
        did = self.run_it("albums", look["albums"][0]["id"])
        self.assertEqual((did["done"], did["albums"], did["counts"]["albums"]), (1, [], 0))
        self.assertEqual([self.tags[str(p)]["album_at"] for p in songs], [{"TALB": ["Views"]}] * 4)
        self.assertEqual([(e["was"], e["now"]) for e in trash_restore.thrown(self.log, "music-cleanup-1")],
                         [({"TXXX:ALBUMVERSION": ["explicit"]}, {"TXXX:ALBUMVERSION": []})] * 4)
        lst = self.tmp / "l.json"
        lst.write_text(json.dumps([{"path": e["from"], "was": e["was"], "now": e["now"]} for e in trash_restore.thrown(self.log, "music-cleanup-1")]))
        cu.names_back(SimpleNamespace(paths=[str(lst)]))
        self.assertEqual(self.results()[-1]["stayed"], [])
        self.assertEqual(self.tags[str(songs[0])]["album_at"], {"TALB": ["Views"], "TXXX:ALBUMVERSION": ["explicit"]})

    def test_two_copies_that_would_become_one_album_stay_apart(self):
        self.named("Mac/D", "Tango (clean)")
        self.named("Mac/E", "Tango")
        self.named("Mac/A", "Rumours")
        self.named("Mac/B", "Rumours [FLAC]")
        self.assertEqual(self.run_it()["albums"], [])
        self.named("Mac/C", "Tusk", titles=SONGS[:2])
        self.song("Mac/C/09 Sara.mp3", "Sara", 9, album="Tusk [FLAC]", album_at={"TALB": ["Tusk [FLAC]"]})
        self.assertEqual([(r["name"], r["songs"]) for r in self.run_it()["albums"]], [("Tusk [FLAC]", 1)], "one album under two names becomes one")

    def test_an_album_renamed_since_the_look_is_left(self):
        song = self.named("Drake/Views", "Views (explicit)", titles=SONGS[:1])[0]
        row = cu.album_names(self.library(self.music), self.music, {})[0]
        self.tags[str(song)]["album_at"] = {"TALB": ["Views (explicit, live)"]}
        self.assertFalse(cu.rename_album(row, self.music, ""))
        self.assertEqual(trash_restore.thrown(self.log, "music-cleanup-1"), [])

    # ------------------------------------------------ artists
    def two_names(self):
        self.song("Jay-Z/Black/01 B.mp3", "B", 1, "Black", "Jay-Z")
        self.song("Jay-Z/Black/02 C.mp3", "C", 2, "Black", "Jay-Z")
        self.song("JAY Z/Blueprint/01 A.mp3", "A", 1, "Blueprint", "JAY Z")
        self.touch(self.music / "JAY Z/Blueprint/01 A.lrc")

    def test_an_artist_takes_the_name_picked_in_tags_and_folder_and_undo_puts_both_back(self):
        self.two_names()
        before = self.files()
        row = self.run_it()["artists"][0]
        self.assertEqual(row["names"], [{"name": "Jay-Z", "songs": 2}, {"name": "JAY Z", "songs": 1}])
        did = self.run_it("artists", row["id"] + "=JAY Z")
        self.assertEqual((did["done"], did["artists"]), (1, []))
        self.assertEqual(self.files(), ["JAY Z/Black/01 B.mp3", "JAY Z/Black/02 C.mp3", "JAY Z/Blueprint/01 A.lrc", "JAY Z/Blueprint/01 A.mp3"])
        put = {}

        def back(renamed):
            put.update({Path(r["path"]).name: r["was"]["TPE1"] for r in renamed})
            return []
        with mock.patch.object(trash_restore, "names_back", side_effect=back):
            trash_restore.restore("music-cleanup-1", str(self.log))
        self.assertEqual((self.files(), put), (before, {"01 B.mp3": ["Jay-Z"], "02 C.mp3": ["Jay-Z"]}))

    def test_a_name_that_was_not_found_is_never_written(self):
        self.two_names()
        row = self.run_it()["artists"][0]
        self.assertEqual(self.run_it("artists", row["id"] + "=Somebody Else")["done"], 0)
        self.assertIn("JAY Z/Blueprint/01 A.mp3", self.files())

    def test_accents_and_the_are_one_artist_and_two_known_apart_are_two(self):
        for i, n in enumerate(["Beyonc\u00e9", "Beyonce", "The Eagles", "Eagles"]):
            self.song("%d/a.mp3" % i, "s%d" % i, 0, "x%d" % i, n)
        self.song("8/a.mp3", "s", 0, "y", "Nirvana", artist_id="us")
        self.song("9/a.mp3", "s", 0, "z", "NIRVANA", artist_id="uk")
        self.assertEqual([len(r["names"]) for r in self.run_it()["artists"]], [2, 2])

    def test_a_file_already_there_is_never_replaced(self):
        self.two_names()
        self.song("Jay-Z/Blueprint/01 A.mp3", "A", 1, "Blueprint", "Jay-Z", sound="another take")
        self.run_it("artists")
        self.assertIn("JAY Z/Blueprint/01 A.mp3", self.files())

    # ------------------------------------------------ missing
    def release(self, titles):
        return {"media": [{"position": 1, "tracks": [{"position": i, "title": t, "length": 1000} for i, t in enumerate(titles, 1)]}]}

    def test_the_missing_song_is_named_and_asked_for_once(self):
        for p in self.album("Mac/Rumours", release="0e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d", of=4):
            if "Dreams" in p.name:
                p.unlink()
        self.http_mock.return_value = self.release(SONGS)
        row = self.run_it()["missing"][0]
        self.assertEqual((row["have"], row["of"], row["songs"]), (3, 4, ["2. Dreams"]))
        self.run_it()
        self.assertEqual(self.http_mock.call_count, 1)

    def test_a_fix_never_waits_on_musicbrainz(self):
        self.two_names()
        for p in self.album("Mac/Rumours", of=4):
            if "Dreams" in p.name:
                p.unlink()
        did = self.run_it("artists")
        self.assertEqual((did["done"], did["counts"]["missing"], self.http_mock.call_count), (1, 1, 0))

    def test_another_editions_list_names_nothing_and_offline_gives_the_number(self):
        for p in self.album("Mac/Rumours", of=4):
            if "Dreams" in p.name:
                p.unlink()
        self.http_mock.side_effect = RuntimeError("no network")
        self.assertEqual(self.run_it()["missing"][0]["songs"], ["2"])
        self.http_mock.side_effect = [{"releases": [{"id": "x-1"}]}, self.release(["Other", "Songs", "In", "Here"])]
        self.assertEqual(self.run_it()["missing"][0]["songs"], ["2"])

    def test_a_song_bought_alone_is_not_an_album_missing_eleven(self):
        self.song("Mac/Tusk/03 Sara.mp3", "Sara", 3, "Tusk", of=12)
        self.assertEqual(self.run_it()["missing"], [])

    # ------------------------------------------------ loose
    def test_a_stray_song_goes_home_and_undo_takes_it_back(self):
        self.album("Mac/Rumours", titles=SONGS[:3])
        self.song("Singles/04 Go.mp3", SONGS[3], 4)
        before = self.files()
        self.assertEqual([(r["kind"], r["name"]) for r in self.run_it()["loose"]], [("song", SONGS[3])])
        self.assertEqual(self.run_it("loose")["loose"], [])
        self.assertIn("Mac/Rumours/04 Go.mp3", self.files())
        trash_restore.restore("music-cleanup-1", str(self.log))
        self.assertEqual(self.files(), before)

    def test_only_what_a_rip_left_goes(self):
        self.album("Mac/Rumours")
        for f in ("rip.log", "album.cue", "booklet.pdf", "lyrics.txt", "back.jpg"):
            self.touch(self.music / "Mac/Rumours" / f)
        (self.music / "Mac/Rumours/own.m3u").write_text("01 Second Hand News.mp3\n")
        (self.music / "Mac/Rumours/mine.m3u").write_text("../Tusk/01 Over.mp3\n")
        self.touch(self.music / "Playlists/Party.m3u")
        (self.music / "Old/Nothing").mkdir(parents=True)
        self.touch(self.music / "Old/.DS_Store")
        self.touch(self.music / "Notes/tour.pdf")
        self.run_it("loose")
        self.assertEqual(sorted(self.thrown()), ["Mac/Rumours/own.m3u", "Mac/Rumours/rip.log", "Old"])

    def test_only_the_lines_ticked_are_done(self):
        for d in ("One", "Two"):
            (self.music / d).mkdir()
        row = next(r for r in self.run_it()["loose"] if r["name"] == "One")
        self.assertEqual(self.run_it("loose", row["id"])["done"], 1)
        self.assertEqual(self.thrown(), ["One"])

    def test_a_stop_tells_what_was_done(self):
        for d in ("One", "Two"):
            (self.music / d).mkdir()
        real = cu.tidy_loose
        with mock.patch.dict(cu.FIX, {"loose": mock.Mock(side_effect=[True, KeyboardInterrupt])}):
            did = self.run_it("loose")
        self.assertEqual((did["done"], did["stopped"], cu.FIX["loose"]), (1, True, real))


class Reading(Base):
    def test_a_read_stopped_part_way_goes_on_from_there(self):
        for i in range(4):
            self.touch(self.lib["music"] / ("%d.mp3" % i))
        read = mock.Mock(side_effect=[{"n": 0, "album_at": {}}, {"n": 1, "album_at": {}}, KeyboardInterrupt])
        with mock.patch.object(ms, "read", read), self.assertRaises(KeyboardInterrupt):
            ms.library(self.lib["music"])
        with mock.patch.object(ms, "read", return_value={"n": 2}) as again:
            self.assertEqual(len(ms.library(self.lib["music"])), 4)
        self.assertEqual(again.call_count, 2)

    def test_a_song_read_before_its_albums_tags_were_kept_is_read_once_more(self):
        self.touch(self.lib["music"] / "a.mp3")
        with mock.patch.object(ms, "read", return_value={"n": 1}):
            ms.library(self.lib["music"])
        with mock.patch.object(ms, "read", return_value={"n": 1, "album_at": {}}) as again:
            ms.library(self.lib["music"])
            ms.library(self.lib["music"])
        self.assertEqual(again.call_count, 1)


class Undo(Base):
    def test_a_move_naming_a_place_outside_the_library_is_refused(self):
        inside, outside = self.touch(self.lib["music"] / "a.mp3"), self.tmp / "elsewhere.mp3"
        self.assertIn("not in a folder", trash_restore.move_back({"from": str(outside), "to": str(inside)}))
        self.assertIn("not in a folder", trash_restore.move_back({"from": str(inside), "to": str(self.touch(outside))}))
        self.assertTrue(inside.exists())

    def test_names_are_put_back_only_where_nobody_changed_them_since(self):
        p, q = self.touch(self.lib["music"] / "a.mp3"), self.touch(self.lib["music"] / "b.mp3")
        now = {str(p): {"TPE1": ["Jay-Z"]}, str(q): {"TPE1": ["Shawn"]}}
        wrote = []
        lst = self.tmp / "l.json"
        lst.write_text(json.dumps([{"path": str(x), "was": {"TPE1": ["JAY Z"]}, "now": {"TPE1": ["Jay-Z"]}} for x in (p, q)]))
        with mock.patch.object(cu, "need"), mock.patch.object(cu, "names_in", side_effect=lambda t: t), \
                mock.patch.object(cu, "set_names", side_effect=lambda f, v: wrote.append((f.name, v))), \
                mock.patch.dict(sys.modules, {"mutagen": SimpleNamespace(File=lambda f: SimpleNamespace(tags=now[f]))}):
            cu.names_back(SimpleNamespace(paths=[str(lst)]))
        self.assertEqual(wrote, [("a.mp3", {"TPE1": ["JAY Z"]})])
        self.assertEqual(len(self.results()[-1]["stayed"]), 1)


if __name__ == "__main__":
    unittest.main()
