"""Explicit albums: which are clean, who shares a whole explicit one, and the swap with its Undo. slskd is a stand-in
that answers as the real one does; songs are plain files, their tags and sound the fixture's."""
import json
import os
import signal
import sys
import unittest
import urllib.parse
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import music_tidy_explicit as ex  # noqa: E402
import soulseek  # noqa: E402
import trash_restore  # noqa: E402
from media_testbase import Base  # noqa: E402

SOUR = [("brutal", 143), ("traitor", 229), ("good 4 u", 178)]


class Slskd:
    """slskd's API over a folder: who shares what, and which of them send it."""
    def __init__(self, downloads):
        self.home, self.shares, self.sends, self.on_list = Path(downloads), {}, set(), {}
        self.searches, self.asked, self.refuse, self.searched = 0, [], None, []

    def share(self, user, folder, songs, sends=True, ext=".mp3", rate=320, **who):
        files = [{"filename": "%s\\%02d %s%s" % (folder, i, t, ext), "size": 1000 + i, "length": n, "bitRate": rate}
                 for i, (t, n) in enumerate(songs, 1)]
        self.shares[user] = dict({"username": user, "files": files, "hasFreeUploadSlot": True, "queueLength": 0, "uploadSpeed": 1}, **who)
        if sends:
            self.sends.add(user)

    def __call__(self, method, url, body=None, headers=None, timeout=30, **_):
        path = url.split("/api/v0/", 1)[1]
        assert headers["X-API-Key"] == "slskd-key"
        if self.refuse:
            raise RuntimeError("%s %s answered %d" % (method, url, self.refuse))
        if path.startswith("searches"):
            if method == "POST":
                self.searches += 1
                self.searched.append(body["searchText"])
                return {"id": "s1"}
            return list(self.shares.values()) if path.endswith("/responses") else {"state": "Completed, TimedOut"}
        if path.startswith("transfers"):
            user, _, one = path.partition("?")[0].split("/", 2)[2].partition("/")
            user = urllib.parse.unquote(user)
            if method == "POST":
                self.asked.append(user)
                good = user in self.sends
                self.on_list[user] = [{"id": str(i), "filename": f["filename"], "bytesTransferred": 9,
                                       "state": "Completed, Succeeded" if good else "Completed, Errored"} for i, f in enumerate(body)]
                for f in body if good else ():
                    folder, name = f["filename"].split("\\")[-2:]
                    p = self.home / folder / name
                    p.parent.mkdir(parents=True, exist_ok=True)
                    p.write_bytes((user[:1] * f["size"]).encode())
                return None
            if method == "DELETE":
                self.on_list[user] = [f for f in self.on_list[user] if f["id"] != one]
                return None
            return {"directories": [{"files": self.on_list.get(user, [])}]}
        return {}


class Explicit(Base):
    def setUp(self):
        super().setUp()
        self.downloads = self.tmp / "downloads" / "soulseek"
        self.downloads.mkdir(parents=True)
        self.settings["soulseek"] = {"url": "http://localhost:5030", "downloads": str(self.downloads)}
        self.settings["lyrics"] = {"on_new_music": False}
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))
        self.env2 = mock.patch.dict(os.environ, {"SLSKD_API_KEY": "slskd-key"})
        self.env2.start()
        self.addCleanup(self.env2.stop)
        self.slskd = Slskd(self.downloads)
        self.http_mock.side_effect = self.slskd
        mock.patch.object(soulseek, "POLL", 0).start()
        mock.patch.object(mc, "which", return_value="ffmpeg").start()
        for name in ("need", "keep_awake"):
            mock.patch.object(ex, name).start()
        self.album = self.lib["music"] / "Olivia Rodrigo" / "SOUR (2021)"
        self.facts, self.differ = {}, 4
        for i, (title, n) in enumerate(SOUR, 1):
            self.song(self.album / ("%02d %s.m4a" % (i, title)), "SOUR (Clean)", title, i, n)
        mock.patch.object(ex, "album_of", side_effect=self.album_of).start()
        mock.patch.object(ex, "song", side_effect=self.read).start()
        mock.patch.object(ex, "heard", side_effect=lambda p: [str(p)]).start()
        mock.patch.object(ex, "differences", side_effect=lambda a, b: self.differ).start()
        mock.patch.object(ex, "dress", side_effect=lambda new, old, tmp, album: Path(tmp).write_bytes(Path(new).read_bytes())).start()

    def song(self, p, album, title, n, length, artist="Olivia Rodrigo"):
        self.touch(p)
        self.facts[str(p)] = (artist, album, title, n, length)

    def album_of(self, p):
        artist, album = self.facts[str(p)][:2]
        return [artist, album, ""]

    def read(self, p):
        if str(p) in self.facts:
            artist, album, title, n, length = self.facts[str(p)]
        else:  # a downloaded one: what its share said
            title, length = next((t, n) for t, n in SOUR if Path(p).stem.endswith(t))
            artist, album, n = "", "", 1
        return {"p": str(p), "tags": {"title": [title], "album": [album], "artist": [artist], "tracknumber": [str(n)]}, "len": length,
                "advice": getattr(self, "advice", 0) if str(p) not in self.facts else 0}

    def run_explicit(self, apply=True):
        ex.explicit(SimpleNamespace(apply=apply, yes=False, library=None))
        return self.results()[-1]

    def names(self):
        return sorted(p.name for p in self.album.iterdir())

    # which are clean
    def test_only_a_label_is_clean(self):
        for name in ("SOUR (Clean)", "evermore (deluxe, clean)", "X [Clean Version]", "Midnights (3am edition; edited)"):
            self.assertTrue(ex.CLEAN.search(name), name)
        for name in ("Come Clean", "Clean Bandit", "Clean, Pt. 2", "New Eyes (Cleaner)", "Songs (Explicit)"):
            self.assertFalse(ex.CLEAN.search(name), name)
        self.assertEqual(ex.without_label("SOUR (Clean)"), "SOUR")
        self.assertEqual(ex.without_label("evermore (deluxe, clean)"), "evermore (deluxe)")
        self.assertEqual(ex.without_label("Come Clean"), "Come Clean")

    def test_a_look_lists_them_and_changes_nothing(self):
        self.song(self.lib["music"] / "Hilary Duff" / "Metamorphosis" / "01 Come Clean.mp3", "Come Clean", "Come Clean", 1, 200, "Hilary Duff")
        before = self.names()
        r = self.run_explicit(apply=False)
        self.assertEqual(r["clean"], [{"artist": "Olivia Rodrigo", "album": "SOUR", "songs": 3}])
        self.assertEqual((r["ok"], r["swapped"], self.names(), self.slskd.searches), (True, 0, before, 0))
        ex.album_of.reset_mock()
        self.run_explicit(apply=False)
        ex.album_of.assert_not_called()  # nothing changed: no song is read again

    # the swap
    def test_swapped_and_the_clean_songs_in_the_trash(self):
        self.slskd.share("ann", "Music\\Olivia Rodrigo - SOUR", SOUR)
        r = self.run_explicit()
        self.assertEqual((r["swapped"], r["songs"], r["clean"]), (1, 3, []))
        self.assertEqual(self.names(), ["01 brutal.mp3", "02 traitor.mp3", "03 good 4 u.mp3"])
        self.assertTrue((self.album / "01 brutal.mp3").read_bytes().startswith(b"aaa"))
        self.assertEqual(len(self.trashed), 3)
        self.assertEqual(list(self.downloads.rglob("*")), [], "what it downloaded is cleared")
        self.assertEqual(self.slskd.on_list["ann"], [], "and off slskd's list")

    def test_undo_puts_the_clean_songs_back(self):
        if mc.IS_WINDOWS or mc.IS_MAC:
            trash = self.tmp / "bin"
            mock.patch.object(mc, "_trash_dir", return_value=(trash, None)).start()
            mock.patch.object(mc, "IS_WINDOWS", False).start()
        self.trash.stop()
        log = self.tmp / "trash.jsonl"
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": "music-explicit-1", "HOMELAB_MEDIA_TRASH_LOG": str(log)}):
            self.slskd.share("ann", "SOUR", SOUR, ext=".mp3")
            self.run_explicit()
            self.assertEqual(self.names()[0], "01 brutal.mp3")
            with mock.patch.object(mc.mo, "confirm", return_value=True):
                trash_restore.restore("music-explicit-1", str(log))
        self.assertEqual(self.names(), ["01 brutal.m4a", "02 traitor.m4a", "03 good 4 u.m4a"])
        self.assertEqual((self.album / "01 brutal.m4a").read_bytes(), b"x" * 10)
        self.assertEqual(self.results()[-1]["restored"], 3)

    def test_undo_under_the_same_name(self):
        if mc.IS_WINDOWS or mc.IS_MAC:
            mock.patch.object(mc, "_trash_dir", return_value=(self.tmp / "bin", None)).start()
            mock.patch.object(mc, "IS_WINDOWS", False).start()
        self.trash.stop()
        log = self.tmp / "trash.jsonl"
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": "music-explicit-2", "HOMELAB_MEDIA_TRASH_LOG": str(log)}):
            self.slskd.share("ann", "SOUR", SOUR, ext=".m4a")
            self.run_explicit()
            self.assertTrue((self.album / "01 brutal.m4a").read_bytes().startswith(b"aaa"))
            with mock.patch.object(mc.mo, "confirm", return_value=True):
                trash_restore.restore("music-explicit-2", str(log))
        self.assertEqual((self.album / "01 brutal.m4a").read_bytes(), b"x" * 10)
        self.assertEqual(len(self.names()), 3)

    def test_the_same_clean_album_again_is_never_taken(self):
        self.slskd.share("bob", "SOUR", SOUR)
        self.differ = 0
        before = self.names()
        r = self.run_explicit()
        self.assertEqual((r["swapped"], r["clean"][0]["why"], self.names()), (0, "None of the copies was right", before))
        self.assertEqual((self.trashed, list(self.downloads.rglob("*"))), ([], []))
        self.assertEqual(self.run_explicit()["clean"][0]["why"], "Nobody shares a whole one now")
        self.assertEqual(self.slskd.asked, ["bob"], "a copy that was wrong isn't downloaded twice")

    def test_one_marked_clean_or_another_recording_is_refused(self):
        self.slskd.share("bob", "SOUR explicit", SOUR)
        self.advice = 2
        self.assertEqual(self.run_explicit()["swapped"], 0)
        self.advice, self.differ = 0, None
        self.slskd.share("cat", "SOUR explicit 2", SOUR)
        self.assertEqual(self.run_explicit()["swapped"], 0)
        self.assertEqual(self.trashed, [])

    def test_only_a_whole_copy_at_its_length_counts(self):
        self.slskd.share("part", "SOUR", SOUR[:2])
        self.slskd.share("long", "SOUR", [(t, n + 30) for t, n in SOUR])
        self.slskd.share("clean", "SOUR (Clean)", SOUR)
        self.slskd.share("low", "SOUR", SOUR, rate=128)
        self.slskd.share("flac", "SOUR", SOUR, ext=".flac")
        self.assertEqual(self.run_explicit()["clean"][0]["why"], "Nobody shares a whole one now")
        self.assertEqual(self.slskd.asked, [])

    def test_the_next_person_when_one_does_not_send(self):
        self.slskd.share("slow", "SOUR [Explicit]", SOUR, sends=False)
        self.slskd.share("ann", "SOUR", SOUR)
        self.assertEqual(self.run_explicit()["swapped"], 1)
        self.assertEqual(self.slskd.asked, ["slow", "ann"], "the one that says explicit first")

    def test_a_song_already_in_downloads_stays(self):
        mine = self.touch(self.downloads / "SOUR" / "mine.mp3", size=1001)
        self.slskd.share("ann", "SOUR", SOUR)
        self.assertEqual(self.run_explicit()["swapped"], 1)
        self.assertTrue(mine.exists())

    def test_nothing_shown_is_said(self):
        self.assertEqual(self.run_explicit()["clean"][0]["why"], "Soulseek shows nothing for it")

    def test_a_swap_that_fails_leaves_the_album_whole(self):
        self.slskd.share("ann", "SOUR", SOUR)
        before, real, n = self.names(), os.replace, []

        def fails(a, b):
            if ".explicit-" in str(a):
                n.append(1)
                if len(n) == 2:
                    raise OSError("the drive went")
            return real(a, b)
        with mock.patch.object(ex.os, "replace", side_effect=fails):
            r = self.run_explicit()
        self.assertEqual((r["swapped"], r["clean"][0]["why"], self.names()), (0, "Couldn't be swapped", before))
        self.assertEqual((self.album / "01 brutal.m4a").read_bytes(), b"x" * 10)

    def test_stop_keeps_what_was_swapped(self):
        self.song(self.lib["music"] / "Zed" / "Z" / "01 brutal.m4a", "Z (clean)", "brutal", 1, 143, "Zed")
        self.slskd.share("ann", "SOUR", SOUR)
        real = soulseek.offers

        def offers(artist, *a):
            if artist == "Zed":
                raise KeyboardInterrupt
            return real(artist, *a)
        with mock.patch.object(soulseek, "offers", side_effect=offers):
            r = self.run_explicit()
        self.assertEqual((r["ok"], r["stopped"], r["swapped"]), (True, True, 1))
        self.assertEqual([a["album"] for a in r["clean"]], ["Z"])

    @unittest.skipIf(os.name == "nt", "a Ctrl-C can't be sent to one process there")
    def test_stop_during_the_swap_finishes_the_album_and_counts_it(self):
        self.slskd.share("ann", "SOUR", SOUR)
        real, n = os.replace, []

        def pressed(a, b):
            if ".explicit-" in str(a) and not n:
                n.append(1)
                signal.raise_signal(signal.SIGINT)
            return real(a, b)
        with mock.patch.object(ex.os, "replace", side_effect=pressed):
            r = self.run_explicit()
        self.assertEqual((r["ok"], r["stopped"], r["swapped"], r["clean"]), (True, True, 1, []))
        self.assertEqual(self.names(), ["01 brutal.mp3", "02 traitor.mp3", "03 good 4 u.mp3"])

    def test_a_failed_swap_never_moves_the_recycle_bin(self):
        bin_ = self.tmp / "$Recycle.Bin"
        bin_.mkdir()
        self.slskd.share("ann", "SOUR", SOUR)

        def binned(p, by=None):
            Path(p).unlink()
            return bin_
        real, n = os.replace, []

        def fails(a, b):
            if ".explicit-" in str(a):
                n.append(1)
                if len(n) == 2:
                    raise OSError("the drive went")
            return real(a, b)
        with mock.patch.object(mc, "trash", side_effect=binned), mock.patch.object(ex.os, "replace", side_effect=fails):
            self.assertEqual(self.run_explicit()["swapped"], 0)
        self.assertTrue(bin_.is_dir())
        self.assertIn("01 brutal.mp3", self.names(), "the new song stays where the old one can't come back")

    def test_slskd_not_signed_in_or_refusing_is_said(self):
        for code, words in ((409, "isn't signed in"), (401, "turned down its key")):
            self.slskd.refuse = code
            with self.assertRaisesRegex(mc.Expected, words):
                self.run_explicit()
        self.assertNotIn("slskd-key", self.out.getvalue())

    def test_apostrophes_and_accents_are_searched_without(self):
        self.assertEqual(soulseek._queries("Beyoncé", "Man's Best (Deluxe)"), ["Beyoncé Best", "Beyonce Best", "Beyonce Best explicit"])


class Sound(unittest.TestCase):
    def test_words_put_back_are_heard(self):
        a = [40 + 15 * ((i * 7919) % 97) / 97 for i in range(2000)]
        muted = list(a)
        for at in (300, 900, 1500):
            muted[at:at + 6] = [15] * 6
        self.assertEqual(ex.differences(a, a), 0)
        self.assertEqual(ex.differences(muted, a), 3)
        self.assertEqual(ex.differences(muted[5:], a), 3, "a second of silence more at its start")
        self.assertIsNone(ex.differences(a, [40 + 15 * ((i * 5077) % 89) / 89 for i in range(2000)]))


if __name__ == "__main__":
    unittest.main()
