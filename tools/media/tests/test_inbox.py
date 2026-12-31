"""The inbox: the sweep, What I did today, Needs a look, archives, Undo, Keep both."""
import json
import os
import shutil
import sys
import time
import unittest
import zipfile
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import inbox  # noqa: E402
import inbox_file  # noqa: E402
import inbox_needs  # noqa: E402
from media_testbase import Base, RUMOURS, facts_info  # noqa: E402


class Inbox(Base):
    def test_routing(self):
        d = self.tmp / "Downloads"
        old = 600
        self.touch(d / "Show.S03.1080p.WEB-GRP" / "Show.S03E01.mkv", age=old)
        self.touch(d / "Heat.1995.mkv", age=old)
        self.touch(d / "Fresh.2024.mkv")  # still settling
        self.touch(d / "Album" / "01.flac.part", age=old)  # still downloading
        self.touch(d / "Artist - Album" / "01 Song.mp3", age=old)
        self.touch(d / "Some Audiobook (Unabridged)" / "01.mp3", age=old)
        self.touch(d / "._Heat.1995.mkv", age=old)
        self.touch(d / "Music - Needs Attention" / "x.mp3", age=old)
        self.touch(d / "setup.dmg", age=old)
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="", audio=("mp3",), duration=200)).start()
        calls = []
        mock.patch.object(inbox_file, "engine", side_effect=lambda k, p, a: (calls.append((k, [x.name for x in p])), (True, {"filed": ["x"]}))[1]).start()
        inbox.sweep(apply=True)
        kinds = sorted(calls)
        self.assertEqual(kinds, [("audiobooks", ["Some Audiobook (Unabridged)"]), ("movies", ["Heat.1995.mkv"]),
                                 ("music", ["Artist - Album"]), ("tv", ["Show.S03.1080p.WEB-GRP"])])
        res = self.results()[-1]
        waiting = sorted(Path(w["path"]).name for w in res["waiting"])
        self.assertEqual(waiting, ["Album", "Fresh.2024.mkv"])
        self.assertTrue((d / "setup.dmg").exists(), "not media: left alone")

    def test_the_sweep_keeps_the_apps_empty_folders_in_downloads(self):
        # slskd's downloads folder (downloads/soulseek) is handed to its container. Emptied by DroppedNeedle and then
        # removed by the sweep, slskd found its /downloads gone, and every sign-in to its page failed (500, on the
        # owner's Mac, Dec 21). What's empty inside such a folder still goes.
        d = self.tmp / "Downloads"
        (d / "soulseek").mkdir(parents=True)
        (d / "droppedneedle" / "Artist" / "Album").mkdir(parents=True)
        self.touch(d / "sonarr" / ".DS_Store", age=600)
        inbox.sweep(apply=True)
        for name in ("soulseek", "droppedneedle", "sonarr"):
            self.assertTrue((d / name).is_dir(), name)
        self.assertFalse((d / "droppedneedle" / "Artist").exists(), "an empty folder inside still goes")

    def test_organize_files_what_was_dropped_into_the_library_asked_for(self):
        # Dropped on Library: no wait for it to settle, each through its engine, with Undo; a
        # file with none of the library asked for is left where it is, said, and not a failure of the rest.
        desk = self.tmp / "Desktop"
        self.touch(desk / "Artist - Album" / "01 Song.mp3")  # just made: a download would wait 5 minutes
        self.touch(desk / "Heat.1995.mkv")
        self.touch(desk / "notes.txt")
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="", audio=("mp3",), duration=200)).start()
        calls, noted = [], []
        mock.patch.object(inbox_file, "engine", side_effect=lambda k, p, a: (calls.append((k, [x.name for x in p])), (True, {"filed": ["x"]}))[1]).start()
        mock.patch.object(mc, "note_filed", side_effect=lambda e: noted.append(e)).start()
        inbox.organize("music", [str(desk / "Artist - Album"), str(desk / "Heat.1995.mkv")], apply=False)
        self.assertEqual(calls, [], "a preview files nothing")
        with self.assertRaises(SystemExit):
            inbox.organize("music", [str(desk / "Artist - Album"), str(desk / "notes.txt"), str(desk / "Gone.mp3")], apply=True)
        self.assertEqual(calls, [("music", ["Artist - Album"])])
        self.assertEqual(len(noted), 1, "Undo for what was filed")
        res = self.results()[-1]
        self.assertEqual(res["action"], "organize")
        self.assertEqual([Path(x).name for x in res["nothing"]], ["notes.txt"])
        self.assertEqual([Path(x).name for x in res["failed"]], ["Gone.mp3"], "a file that went away is said")
        self.assertTrue((desk / "notes.txt").exists())
        # A film dropped as music: none of it is music, so it isn't filed as music.
        calls.clear()
        inbox.organize("music", [str(desk / "Heat.1995.mkv")], apply=True)
        self.assertEqual(calls, [])
        # auto files each by what it is.
        inbox.organize("auto", [str(desk / "Heat.1995.mkv")], apply=True)
        self.assertEqual(calls, [("movies", ["Heat.1995.mkv"])])
        with self.assertRaises(SystemExit):
            inbox.organize("photos", [str(desk / "Heat.1995.mkv")], apply=True)

    def test_a_download_still_being_written_beside_its_placeholder_waits(self):
        # Firefox makes an empty Heat.1995.mkv as it starts, then fills Heat.1995.mkv.part; aria2 fills
        # the file itself beside a .aria2. Neither's own time moves, so only the sibling says so.
        d = self.tmp / "Downloads"
        self.touch(d / "Heat.1995.mkv", size=0, age=600)
        self.touch(d / "Heat.1995.mkv.part", age=600)
        self.touch(d / "Ronin.1998.mkv", age=600)
        self.touch(d / "Ronin.1998.mkv.aria2", age=600)
        calls = []
        mock.patch.object(inbox_file, "engine", side_effect=lambda k, p, a: (calls.append(k), (True, {"filed": ["x"]}))[1]).start()
        inbox.sweep(apply=True)
        self.assertEqual(calls, [])
        waiting = sorted(Path(w["path"]).name for w in self.results()[-1]["waiting"])
        self.assertEqual(waiting, ["Heat.1995.mkv", "Heat.1995.mkv.part", "Ronin.1998.mkv", "Ronin.1998.mkv.aria2"])

    def torrents(self, held=(), unread=None):
        """What the homelab read from qBittorrent before the sweep (HOMELAB_MEDIA_TORRENTS)."""
        p = self.tmp / "media-torrents.json"
        p.write_text(json.dumps({"held": [{"path": str(h), "why": why} for h, why in held], "unread": unread}))
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_TORRENTS": str(p)}).start()

    def test_a_torrent_qbittorrent_still_shares_waits_and_a_stopped_one_is_filed(self):
        # Both look finished on disk (no .!qB, unchanged for 10 minutes); only qBittorrent knows the
        # first is still being shared. Filing it would leave qBittorrent with Missing files.
        d = self.tmp / "Downloads"
        self.touch(d / "Heat.1995.mkv", age=600)
        self.touch(d / "Ronin.1998" / "Ronin.1998.mkv", age=600)
        self.torrents(held=[(d / "Ronin.1998", "qBittorrent is still sharing it")])
        calls = []
        mock.patch.object(inbox_file, "engine", side_effect=lambda k, p, a: (calls.append([x.name for x in p]), (True, {"filed": ["x"]}))[1]).start()
        inbox.sweep(apply=True)
        self.assertEqual(calls, [["Heat.1995.mkv"]])
        waiting = self.results()[-1]["waiting"]
        self.assertEqual(waiting, [{"path": str(d / "Ronin.1998"), "why": "qBittorrent is still sharing it"}])

    def test_a_category_folder_waits_while_a_torrent_in_it_is_held(self):
        d = self.tmp / "Downloads"
        self.touch(d / "tv" / "Show.S01E01.mkv", age=600)
        self.touch(d / "tv" / "Show.S01E02.mkv", age=600)
        self.torrents(held=[(d / "tv" / "Show.S01E02.mkv", "still downloading in qBittorrent")])
        calls = []
        mock.patch.object(inbox_file, "engine", side_effect=lambda k, p, a: (calls.append(k), (True, {"filed": ["x"]}))[1]).start()
        inbox.sweep(apply=True)
        self.assertEqual(calls, [])
        self.assertEqual(self.results()[-1]["waiting"][0]["why"], "still downloading in qBittorrent")

    def test_qbittorrent_unread_holds_its_folder_and_says_why(self):
        d = self.tmp / "Downloads"
        self.touch(d / "Heat.1995.mkv", age=600)
        why = "waiting: qBittorrent couldn't be read (sign-in refused), so its downloads stay put"
        self.torrents(unread={"root": str(d), "why": why})
        mock.patch.object(inbox_file, "engine", side_effect=AssertionError("nothing is filed")).start()
        inbox.sweep(apply=True)
        self.assertEqual(self.results()[-1]["waiting"], [{"path": str(d / "Heat.1995.mkv"), "why": why}])

    def test_without_a_torrents_file_the_inbox_files_as_before(self):
        d = self.tmp / "Downloads"
        self.touch(d / "Heat.1995.mkv", age=600)
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_TORRENTS": str(self.tmp / "absent.json")}).start()
        calls = []
        mock.patch.object(inbox_file, "engine", side_effect=lambda k, p, a: (calls.append(k), (True, {"filed": ["x"]}))[1]).start()
        inbox.sweep(apply=True)
        self.assertEqual(calls, ["movies"])

    def test_zip_is_unpacked_filed_and_removed(self):
        d = self.tmp / "Downloads"
        zp = d / "Heat.1995.zip"
        with zipfile.ZipFile(str(zp), "w") as z:
            z.writestr("Heat.1995/Heat.1995.mkv", "x")
            z.writestr("__MACOSX/._Heat.1995.mkv", "x")
        os.utime(str(zp), (time.time() - 600, time.time() - 600))
        seen = []
        mock.patch.object(mc, "ffprobe", return_value=facts_info()).start()
        mock.patch.object(inbox_file, "engine", side_effect=lambda k, p, a: (seen.append((k, [str(x) for x in p])), (True, {}))[1]).start()
        inbox.sweep(apply=True)
        self.assertEqual(seen[0][0], "movies")
        self.assertIn(".tidy-unzip", seen[0][1][0])
        self.assertFalse((d / ".tidy-unzip").exists(), "the temporary folder is removed")
        self.assertEqual(self.trashed, [str(zp)])

    def test_an_album_filed_from_a_zip_can_be_undone(self):
        # A film's .zip was filed with no What I did today entry, so no Undo.
        d = self.tmp / "Downloads"
        zp = d / "Mustard - Perfect Ten (2019).zip"
        with zipfile.ZipFile(str(zp), "w") as z:
            for n in ("01 Intro.mp3", "02 Ten.mp3"):
                z.writestr("Perfect Ten/" + n, "x")
        os.utime(str(zp), (time.time() - 600, time.time() - 600))
        log = self.tmp / "filed.jsonl"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_FILED_LOG": str(log), "HOMELAB_MEDIA_RUN": "run-1"}).start()
        lib = self.lib["music"] / "Mustard" / "Perfect Ten"

        def engine(kind, paths, apply):
            out = []
            for f in sorted(Path(paths[0]).rglob("*.mp3")):
                dest = lib / f.name
                dest.parent.mkdir(parents=True, exist_ok=True)
                shutil.move(str(f), str(dest))
                out.append(str(dest))
            return True, {"songs_filed": out, "filed": [str(lib)]}
        mock.patch.object(inbox_file, "engine", side_effect=engine).start()
        inbox.sweep(apply=True)
        entries = [json.loads(l) for l in log.read_text().splitlines()]
        self.assertEqual(len(entries), 1, "the album has its line in What I did today")
        self.assertEqual(entries[0]["from"], str(d / "Mustard - Perfect Ten (2019)"))
        inbox.undo(entries[0]["id"])
        self.assertEqual(sorted(p.name for p in (d / "Mustard - Perfect Ten (2019)").iterdir()), ["01 Intro.mp3", "02 Ten.mp3"])
        self.assertFalse(any(lib.glob("*.mp3")))

    def test_zip_slip_is_refused(self):
        zp = self.tmp / "evil.zip"
        with zipfile.ZipFile(str(zp), "w") as z:
            z.writestr("../../escape.txt", "x")
        with self.assertRaises(RuntimeError):
            inbox.unzip(zp, self.tmp / "into")
        self.assertFalse((self.tmp / "escape.txt").exists())

    def test_a_zip_too_big_for_the_drive_is_not_unpacked(self):
        # A download built to swell (a few KB that say gigabytes) would fill the drive it lands on. Python's
        # zipfile reads each file only to its listed size, so the listed sizes are added up first.
        zp = self.tmp / "swell.zip"
        with zipfile.ZipFile(str(zp), "w", zipfile.ZIP_DEFLATED) as z:
            z.writestr("film.mkv", b"\0" * (20 * 1024 * 1024))
        self.assertLess(zp.stat().st_size, 1024 * 1024, "small in the file")
        GiB = 1024 ** 3
        tight = shutil._ntuple_diskusage(100 * GiB, 99 * GiB - 10 * 1024 * 1024, GiB + 10 * 1024 * 1024)
        with mock.patch.object(inbox.shutil, "disk_usage", return_value=tight):
            with self.assertRaises(RuntimeError) as e:
                inbox.unzip(zp, self.tmp / "into")
        self.assertIn("free", str(e.exception))
        self.assertFalse((self.tmp / "into" / "film.mkv").exists(), "nothing written")
        roomy = shutil._ntuple_diskusage(100 * GiB, 50 * GiB, 50 * GiB)
        with mock.patch.object(inbox.shutil, "disk_usage", return_value=roomy):
            inbox.unzip(zp, self.tmp / "into2")
        self.assertEqual((self.tmp / "into2" / "film.mkv").stat().st_size, 20 * 1024 * 1024)

    def test_books_and_stragglers(self):
        d = self.tmp / "Downloads"
        (self.lib["books"] / "metadata.db").write_text("")
        ep = self.touch(d / "LazyLibrarian" / "deep" / "Dune.epub", age=600)
        inv = self.touch(d / "invoice-2026.pdf", age=600)
        calls = []

        def run(cmd, **kw):
            calls.append(cmd)
            return mock.Mock(returncode=0, stdout="Added book ids: 7", stderr="")
        mock.patch.object(mc, "run", side_effect=run).start()
        mock.patch.object(mc.mo, "docker_ok", return_value=False).start()
        import books_organizer
        mock.patch.object(books_organizer, "find_bin", return_value="calibredb").start()
        inbox.sweep(apply=True)
        self.assertEqual([c[:2] for c in calls], [["calibredb", "add"]])
        self.assertIn(str(ep), calls[0])
        self.assertIn(str(ep), self.trashed)
        self.assertTrue(inv.exists(), "an invoice is not a book")

    def test_a_duplicate_book_goes_to_the_trash(self):
        (self.lib["books"] / "metadata.db").write_text("")
        ep = self.touch(self.tmp / "Downloads" / "Dune.epub", age=600)
        mock.patch.object(mc, "run", return_value=mock.Mock(returncode=0, stdout="The following books were not added as they already exist in the database", stderr="")).start()
        mock.patch.object(mc.mo, "docker_ok", return_value=False).start()
        import books_organizer
        mock.patch.object(books_organizer, "find_bin", return_value="calibredb").start()
        inbox.sweep(apply=True)
        self.assertEqual(self.trashed, [str(ep)])

    def test_failed_downloads_wait_until_they_change(self):
        d = self.tmp / "Downloads"
        self.touch(d / "Heat.1995.mkv", age=600)
        mock.patch.object(mc, "ffprobe", return_value=facts_info()).start()
        eng = mock.patch.object(inbox_file, "engine", return_value=(False, {})).start()
        with self.assertRaises(SystemExit):
            inbox.sweep(apply=True)
        inbox.sweep(apply=True)
        self.assertEqual(eng.call_count, 1)


class InboxCounts(Base):
    """An album's finished lyrics, 15 of 15, stayed up as the whole job's bar while the next download was filed, for
    so long it read as stuck (the owner, Dec 26)."""

    def stand_in(self, code):
        script = self.tmp / "engine.py"
        script.write_text(code, encoding="utf-8")
        mock.patch.dict(inbox_file.ENGINES, {"music": str(script)}).start()

    def bars(self):
        lines = [json.loads(l) for l in self.out.getvalue().splitlines() if l.startswith("{")]
        return [(e["label"], e["done"], e["total"], e["note"]) for e in lines if e["type"] == "progress"]

    def test_the_bar_counts_downloads_and_names_the_one_in_hand(self):
        d = self.tmp / "Downloads"
        for album in ("A - One", "B - Two"):
            self.touch(d / album / "01 Song.mp3", age=600)
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="", audio=("mp3",), duration=200)).start()
        self.stand_in("""import json
for e in ({"type": "step", "n": 1, "total": 1, "text": "x"}, {"type": "progress", "label": "Lyrics", "done": 7, "total": 15},
          {"type": "progress", "label": "Lyrics", "done": 15, "total": 15}, {"type": "ok", "text": "Filed"},
          {"type": "result", "ok": True, "filed": []}):
    print(json.dumps(e), flush=True)
""")
        inbox.sweep(apply=True)
        self.assertEqual(self.bars(), [
            ("Downloads", 0, 2, "A - One"), ("Downloads", 0, 2, "A - One · Lyrics 7 of 15"), ("Downloads", 0, 2, "A - One"),
            ("Downloads", 1, 2, "B - Two"), ("Downloads", 1, 2, "B - Two · Lyrics 7 of 15"), ("Downloads", 1, 2, "B - Two"),
            ("Downloads", 2, 2, "")])
        self.assertNotIn('"step"', self.out.getvalue(), "one download's step isn't the job's")

    def test_one_thing_dropped_keeps_its_engines_own_bar(self):
        self.touch(self.tmp / "A - One" / "01 Song.mp3")
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="", audio=("mp3",), duration=200)).start()
        self.stand_in("""import json
print(json.dumps({"type": "progress", "label": "Lyrics", "done": 1, "total": 2, "note": "x"}))
print(json.dumps({"type": "result", "ok": True, "filed": []}))
""")
        inbox.organize("music", [str(self.tmp / "A - One")], apply=True)
        self.assertEqual(self.bars(), [("Lyrics", 1, 2, "x")])

    def test_stop_lets_the_engine_reach_its_safe_point(self):
        if os.name == "nt":
            self.skipTest("Windows ends the engine outright")
        back = self.tmp / "songs are back"
        self.stand_in("""import pathlib, time
print('{"type": "ok"}', flush=True)
try:
    time.sleep(60)
except KeyboardInterrupt:
    time.sleep(1)
    pathlib.Path(%r).touch()
""" % str(back))
        with mock.patch.object(inbox_file, "heard", side_effect=KeyboardInterrupt), self.assertRaises(KeyboardInterrupt):
            inbox_file.engine("music", [self.tmp], True)
        self.assertTrue(back.exists(), "the engine was cut off with the library's songs still set aside")


class InboxToday(Base):
    """What I did today: a plain line for each thing the inbox filed, with Undo. Each
    download filed leaves one record: what it is, where it went, what was done; Undo puts its files back
    where they came from (a folder as a folder), and the sweep leaves them there until they change."""

    def setUp(self):
        super().setUp()
        self.log = self.tmp / "media-filed.jsonl"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_FILED_LOG": str(self.log), "HOMELAB_MEDIA_RUN": "run-1"}).start()
        self.d = self.tmp / "Downloads"
        movies, tv = self.lib["movies"], self.lib["tv"]

        def engine(kind, paths, apply):
            out = []
            for p in paths:
                if kind == "movies":
                    dest = movies / "Heat (1995)" / "Heat (1995).mkv"
                    dest.parent.mkdir(parents=True, exist_ok=True)
                    shutil.move(str(p), str(dest))
                    out.append(str(dest))
                elif kind == "tv":
                    for i, ep in enumerate(sorted(p.rglob("*.mkv")), 1):
                        dest = tv / "Show" / "Season 03" / ("Show - S03E%02d.mkv" % i)
                        dest.parent.mkdir(parents=True, exist_ok=True)
                        shutil.move(str(ep), str(dest))
                        out.append(str(dest))
            return True, {"filed": out, "replaced": 0, "discarded": 0, "shrinking": 1 if kind == "movies" else 0}
        mock.patch.object(inbox_file, "engine", side_effect=engine).start()
        self.touch(self.d / "Heat.1995.1080p.mkv", age=600)
        self.touch(self.d / "Show.S03.WEB" / "Show.S03E01.mkv", age=600)
        self.touch(self.d / "Show.S03.WEB" / "Show.S03E02.mkv", age=600)
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="h264", size=9_000_000_000)).start()

    def entries(self):
        return [json.loads(l) for l in self.log.read_text().splitlines()]

    def test_each_download_filed_leaves_a_plain_record(self):
        inbox.sweep(apply=True)
        got = {e["kind"]: e for e in self.entries()}
        film, show = got["movies"], got["tv"]
        self.assertEqual((film["title"], film["where"]), ("Heat (1995)", "Movies › Heat (1995)"))
        self.assertIn("too big, so Tdarr is shrinking it first", film["did"])
        self.assertEqual(film["from"], str(self.d / "Heat.1995.1080p.mkv"))
        self.assertEqual((show["title"], show["where"]), ("Show · 2 episodes", "TV › Show › Season 03"))
        self.assertTrue(film["id"] and film["run"] == "run-1" and film["at"] and film["undo"])

    def test_undo_puts_them_back_and_the_sweep_leaves_them(self):
        inbox.sweep(apply=True)
        show = [e for e in self.entries() if e["kind"] == "tv"][0]
        film = [e for e in self.entries() if e["kind"] == "movies"][0]
        inbox.undo(show["id"])
        inbox.undo(film["id"])
        self.assertTrue((self.d / "Show.S03.WEB" / "Show - S03E01.mkv").exists())
        self.assertTrue((self.d / "Show.S03.WEB" / "Show - S03E02.mkv").exists())
        self.assertTrue((self.d / "Heat.1995.1080p.mkv").exists())
        self.assertFalse((self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv").exists())
        undone = [e["undone"] for e in self.entries() if "undone" in e]
        self.assertEqual(sorted(undone), sorted([show["id"], film["id"]]))
        inbox_file.engine.reset_mock()
        inbox.sweep(apply=True)
        self.assertEqual(inbox_file.engine.call_count, 0, "put back by Undo, then filed again")

    def test_what_waited_for_an_old_reason_is_tried_once_more(self):
        old, new = self.d / "old", self.d / "new"
        for d in (old, new):
            self.touch(d / "1.mp3")
        tried = {"failed": {str(old): 1, str(new): 1}, "why": {str(old): {"why": "The library has 49 songs of this album"}, str(new): {"why": "Part of an album you have: 1 of its 9 songs."}}}
        inbox.look_again(tried)
        self.assertEqual((list(tried["failed"]), list(tried["why"])), ([str(new)], [str(new)]))
        tried["failed"][str(old)], tried["why"][str(old)] = 1, {"why": "The library has 49 songs of this album"}
        inbox.look_again(tried)
        self.assertIn(str(old), tried["failed"], "once, not at every sweep")

    def test_undo_of_one_already_undone_or_unknown_says_so(self):
        inbox.sweep(apply=True)
        film = [e for e in self.entries() if e["kind"] == "movies"][0]
        inbox.undo(film["id"])
        with self.assertRaises(SystemExit):
            inbox.undo(film["id"])
        with self.assertRaises(SystemExit):
            inbox.undo("nope")

    def test_a_crafted_record_moves_only_library_files_into_an_inbox_folder(self):
        # The record is under data/, which a homelab moved in from someone else's file brings. A line
        # naming any file of the account, or any place to put one, must move nothing: Undo takes only
        # files in a library and puts them only into an inbox folder (links and .. resolved).
        key = self.touch(self.home / ".ssh" / "id_ed25519")
        film = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv")
        autostart = self.home / ".config" / "autostart" / "evil.mkv"
        lines = [{"id": "a", "title": "A", "undo": True, "files": [str(key)], "from": str(self.d / "key")},
                 {"id": "b", "title": "B", "undo": True, "files": [str(film)], "from": str(autostart)},
                 {"id": "c", "title": "C", "undo": True, "files": [str(film)],
                  "from": str(self.d / ".." / "home" / ".profile.mkv")}]
        self.log.write_text("".join(json.dumps(l) + "\n" for l in lines))
        for i in ("a", "b", "c"):
            with self.assertRaises(SystemExit):
                inbox.undo(i)
        self.assertTrue(key.exists() and film.exists(), "nothing moved")
        self.assertFalse(autostart.exists() or (self.d / "key").exists() or (self.home / ".profile.mkv").exists())

    def test_no_log_no_record(self):
        os.environ.pop("HOMELAB_MEDIA_FILED_LOG")
        inbox.sweep(apply=True)
        self.assertFalse(self.log.exists())


class InboxNeeds(Base):
    """Downloads Tidy Up couldn't place wait in Needs a look, with why, until a person says
    what each one is (a film, an episode) or leaves it; what Undo put back shows there too."""

    def setUp(self):
        super().setUp()
        self.needs = self.tmp / "media-needs.json"
        self.log = self.tmp / "media-filed.jsonl"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_NEEDS": str(self.needs), "HOMELAB_MEDIA_FILED_LOG": str(self.log),
                                     "HOMELAB_MEDIA_RUN": "run-1"}).start()
        self.d = self.tmp / "Downloads"
        self.calls = []
        movies, tv = self.lib["movies"], self.lib["tv"]

        def engine(kind, paths, apply):
            self.calls.append((kind, [Path(p) for p in paths]))
            p = Path(paths[0])
            if kind == "movies" and p.stem == "Heat (1995)":
                dest = movies / "Heat (1995)" / "Heat (1995).mkv"
                dest.parent.mkdir(parents=True, exist_ok=True)
                shutil.move(str(p), str(dest))
                return True, {"filed": [str(dest)]}
            if kind == "tv" and p.name == "Show S03":
                out = []
                for ep in sorted(p.glob("*S03E*.mkv")):  # the engine trashes the sample
                    dest = tv / "Show" / "Season 03" / ep.name
                    dest.parent.mkdir(parents=True, exist_ok=True)
                    shutil.move(str(ep), str(dest))
                    out.append(str(dest))
                return True, {"filed": out}
            return False, {"filed": [], "why": "Can't tell what %s is from its name; left where it is" % p.name}
        mock.patch.object(inbox_file, "engine", side_effect=engine).start()
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="h264", size=9_000_000_000)).start()
        self.touch(self.d / "vid_0042.mkv", age=600)

    def sweep(self):
        try:
            inbox.sweep(apply=True)
        except SystemExit:
            pass  # a download it couldn't place: exit 1

    def listed(self):
        return json.loads(self.needs.read_text())

    def test_a_download_no_engine_could_place_waits_with_why(self):
        self.sweep()
        got = self.listed()
        self.assertEqual([(n["name"], n["kind"]) for n in got], [("vid_0042.mkv", "movies")])
        self.assertEqual(got[0]["why"], "Couldn't tell which film it is from its name.")
        self.calls.clear()
        self.sweep()
        self.assertEqual(self.calls, [], "tried again every minute")

    def test_named_as_a_film_it_is_renamed_and_filed(self):
        self.sweep()
        inbox.name_as(str(self.d / "vid_0042.mkv"), "movie", ["Heat", "1995"])
        self.assertEqual(self.calls[-1], ("movies", [self.d / "Heat (1995).mkv"]))
        self.assertTrue((self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv").exists())
        self.assertEqual(self.listed(), [])
        entry = json.loads(self.log.read_text().splitlines()[-1])
        self.assertEqual(entry["from"], str(self.d / "vid_0042.mkv"))
        self.assertIn("named by you, then filed", entry["did"])

    def test_a_folder_of_episodes_keeps_each_ones_number(self):
        self.touch(self.d / "stuff" / "a.S03E01.mkv", age=600)
        self.touch(self.d / "stuff" / "b.S03E02.mkv", age=600)
        self.touch(self.d / "stuff" / "sample.mkv", age=600)
        inbox.name_as(str(self.d / "stuff"), "episode", ["Show", "3"])
        kind, paths = self.calls[-1]
        self.assertEqual((kind, paths), ("tv", [self.d / "Show S03"]))
        tv = self.lib["tv"] / "Show" / "Season 03"
        self.assertEqual(sorted(p.name for p in tv.iterdir()), ["Show S03E01.mkv", "Show S03E02.mkv"])

    def test_one_that_still_cant_be_placed_says_so(self):
        self.sweep()
        with self.assertRaises(SystemExit):
            inbox.name_as(str(self.d / "vid_0042.mkv"), "movie", ["Nonesuch"])
        got = self.listed()
        self.assertEqual([n["name"] for n in got], ["Nonesuch.mkv"])
        self.assertTrue(got[0]["why"].startswith("Still couldn't place it"))

    def test_leave_it_is_never_filed_and_not_asked_again(self):
        self.sweep()
        inbox.leave(str(self.d / "vid_0042.mkv"))
        self.assertEqual(self.listed(), [])
        self.touch(self.d / "vid_0042.mkv", size=20, age=600)  # changed since
        self.calls.clear()
        self.sweep()
        self.assertEqual(self.calls, [])

    def test_leave_all_leaves_each_and_touches_no_file(self):
        more = [self.d / n for n in ("clip1.mkv", "clip2.mkv")]
        for p in more:
            self.touch(p, size=20, age=600)
        self.sweep()
        every = [n["path"] for n in self.listed()]
        self.assertGreaterEqual(len(every), 3)
        inbox.leave(*every, str(self.d / "gone.mkv"))  # one gone meanwhile stops none of the rest
        self.assertEqual(self.listed(), [])
        self.assertTrue(all(Path(p).exists() for p in every))
        self.calls.clear()
        self.sweep()
        self.assertEqual(self.calls, [])

    def test_what_undo_put_back_shows_there(self):
        self.sweep()
        inbox.name_as(str(self.d / "vid_0042.mkv"), "movie", ["Heat", "1995"])
        entry = json.loads(self.log.read_text().splitlines()[-1])
        inbox.undo(entry["id"])
        got = self.listed()
        self.assertEqual([(n["name"], n["kind"]) for n in got], [("vid_0042.mkv", "movies")])
        self.assertIn("You put it back", got[0]["why"])

    def test_only_what_is_in_an_inbox_folder_is_named_and_filed(self):
        # Needs a look lists what the needs record says, and the record is under data/, which a homelab
        # moved in from someone else's file brings. Naming one must never move a video or songs from
        # anywhere else in the account into a library.
        private = self.touch(self.home / "Videos" / "private.mkv", age=600)
        songs = self.touch(self.home / "Music Projects" / "demo" / "01.flac", age=600).parent
        escape = self.d / ".." / "home" / "Videos" / "private.mkv"
        for path, words in ((private, ["movie", "Heat", "1995"]), (escape, ["movie", "Heat", "1995"]),
                            (songs, ["album", RUMOURS])):
            with self.assertRaises(SystemExit):
                inbox.name_as(str(path), words[0], words[1:])
        self.assertEqual(self.calls, [], "no engine was asked to file it")
        self.assertTrue(private.exists() and (songs / "01.flac").exists(), "nothing moved")

    def test_asks_for_what_it_needs(self):
        for words in (["movie"], ["film", "Heat"], ["episode", "Show"], ["movie", "Heat", "soon"]):
            with self.assertRaises(SystemExit):
                inbox.name_as(str(self.d / "vid_0042.mkv"), words[0], words[1:])


class InboxArchives(Base):
    """A .rar or .7z in a watched folder isn't passed over in silence: Needs a
    look says it's packed and what to do (open it; what's inside is filed next time), once, until it changes."""

    def setUp(self):
        super().setUp()
        self.needs = self.tmp / "media-needs.json"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_NEEDS": str(self.needs)}).start()
        self.d = self.tmp / "Downloads"
        self.calls = []
        mock.patch.object(inbox_file, "engine", side_effect=lambda *a, **k: self.calls.append(a) or (True, {"filed": []})).start()

    def sweep(self):
        try:
            inbox.sweep(apply=True)
        except SystemExit:
            pass
        return json.loads(self.needs.read_text()) if self.needs.exists() else []

    def test_a_rar_and_a_scene_folder_of_rar_parts_wait_with_why(self):
        self.touch(self.d / "Heat.1995.rar", age=600)
        self.touch(self.d / "Show.S01.WEB" / "show.s01.rar", age=600)
        self.touch(self.d / "Show.S01.WEB" / "show.s01.r00", age=600)
        self.touch(self.d / "Show.S01.WEB" / "show.s01.nfo", age=600)
        self.touch(self.d / "Album.7z.001", age=600)
        got = {n["name"]: n for n in self.sweep()}
        self.assertEqual(sorted(got), ["Album.7z.001", "Heat.1995.rar", "Show.S01.WEB"])
        self.assertTrue(got["Heat.1995.rar"]["why"].startswith("It's packed in a .rar file"))
        self.assertIn("a .7z file", got["Album.7z.001"]["why"])
        self.assertEqual(got["Heat.1995.rar"]["kind"], "", "no film or episode buttons: it isn't one yet")
        self.assertEqual(self.calls, [])
        self.assertTrue((self.d / "Heat.1995.rar").exists(), "left where it is")

    def test_said_once_and_left_be_until_it_changes(self):
        self.touch(self.d / "Heat.1995.rar", age=600)
        self.sweep()
        with mock.patch.object(inbox, "note_why", wraps=inbox.note_why) as noted:
            self.sweep()
        noted.assert_not_called()
        inbox.leave(str(self.d / "Heat.1995.rar"))
        self.assertEqual(self.sweep(), [])

    def test_a_download_with_its_film_and_a_rar_of_extras_is_filed_as_usual(self):
        self.touch(self.d / "Heat.1995" / "Heat.1995.mkv", size=2000, age=600)
        self.touch(self.d / "Heat.1995" / "Subs.rar", age=600)
        mock.patch.object(mc, "ffprobe", return_value=facts_info()).start()
        self.assertEqual(self.sweep(), [])
        self.assertEqual([c[0] for c in self.calls], ["movies"])

    def test_the_preview_says_so_and_changes_nothing(self):
        self.touch(self.d / "Heat.1995.rar", age=600)
        inbox.sweep(apply=False)
        self.assertIn("packed (.rar)", self.out.getvalue())
        self.assertFalse(self.needs.exists())


class InboxUndoOfAReplacement(Base):
    """Undo of a download that took the place of the library's copy put the download
    back and left the old copy in the Trash, so the library had neither."""

    def setUp(self):
        super().setUp()
        self.trash.stop()  # the real Trash (in this test's home): Undo reads where things went

    def thrown(self, p):
        """Where Library's Trash puts p, and Undo can take it back from: on Windows, the Recycle Bin can't be (it
        says so), so Library's own .tidy-trash, as on a drive without one, here at this test's folder."""
        if mc.IS_WINDOWS:
            mock.patch.object(mc, "_drive_root", return_value=self.tmp).start()
            return mc._trash_beside(Path(p))
        return mc.trash(p)

    def test_the_earlier_copy_comes_back(self):
        have = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv", size=30)
        at = self.thrown(have)
        self.assertFalse(have.exists())
        back = inbox.put_back_aside({"put_aside": [{"from": str(have), "to": str(at)}]})
        self.assertEqual(back, [str(have)])
        self.assertEqual(have.read_bytes(), b"x" * 30)
        self.assertFalse(at.exists())

    def test_nothing_is_put_over_what_is_there_now_or_outside_a_library(self):
        have = self.touch(self.lib["movies"] / "Heat (1995)" / "Heat (1995).mkv", size=30)
        at = self.thrown(have)
        self.touch(have, size=5)  # something new in its place
        outside = self.touch(self.tmp / "elsewhere" / "x.mkv")
        at2 = self.thrown(outside)
        self.assertEqual(inbox.put_back_aside({"put_aside": [{"from": str(have), "to": str(at)},
                                                             {"from": str(outside), "to": str(at2)}]}), [])
        self.assertEqual(have.read_bytes(), b"x" * 5)
        self.assertTrue(at.exists() and at2.exists())


class InboxWaitingIsShown(Base):
    """It said "Filed 0 from the inbox; 2 waiting", and neither was in Needs your OK."""

    def setUp(self):
        super().setUp()
        self.needs = self.tmp / "media-needs.json"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_NEEDS": str(self.needs)}).start()
        self.d = self.tmp / "Downloads"
        mock.patch.object(inbox_file, "engine", return_value=(True, {"filed": []})).start()

    def got(self):
        return {Path(n["path"]).name: n for n in json.loads(self.needs.read_text())}

    def test_a_download_stuck_unfinished_is_in_needs_a_look_saying_why(self):
        self.touch(self.d / "Song.mp3", age=7200)
        self.touch(self.d / "Song.mp3.crdownload", age=7200)  # the browser's, left when it stopped
        self.touch(self.d / "Empty Film (2020).mkv", size=0, age=7200)
        inbox.sweep(apply=True)
        got = self.got()
        self.assertEqual(sorted(got), ["Empty Film (2020).mkv", "Song.mp3"])
        self.assertTrue(all(n["waiting"] for n in got.values()))
        self.assertIn("unfinished", got["Song.mp3"]["why"])
        self.assertEqual(got["Song.mp3"]["kind"], "music")

    def test_one_that_changed_in_the_last_minutes_is_not(self):
        self.touch(self.d / "Song.mp3", age=60)
        inbox.sweep(apply=True)
        self.assertEqual(self.got(), {})

    def test_a_torrent_still_shared_says_so_and_leave_it_clears_it(self):
        item = self.touch(self.d / "Heat.1995.mkv", age=7200)
        held = self.tmp / "torrents.json"
        held.write_text(json.dumps({"held": [{"path": str(item), "why": "qBittorrent is still sharing it"}]}))
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_TORRENTS": str(held)}):
            inbox.sweep(apply=True)
            self.assertEqual(self.got()["Heat.1995.mkv"]["why"], "qBittorrent is still sharing it")
            inbox.leave(str(item))
            self.assertEqual(self.got(), {})


class InboxAppFolders(Base):
    """An app's own folder in downloads is never a download: slskd's soulseek stood in Needs you as one to tidy
    (the owner, Dec 21), and a folder whose every song was filed went from under its container."""

    def setUp(self):
        super().setUp()
        self.d = self.tmp / "Downloads"
        self.needs = self.tmp / "media-needs.json"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_NEEDS": str(self.needs)}).start()
        self.settings["inbox"]["app_folders"] = [str(self.d / n) for n in ("soulseek", "droppedneedle", "tv", "sonarr")]
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="", audio=("mp3",), duration=200)).start()
        self.calls = []
        self.fails = set()

        def engine(kind, paths, apply, extra=()):
            self.calls.append((kind, [str(Path(p).relative_to(self.d)) for p in paths]))
            if Path(paths[0]).name in self.fails:
                return False, {"why": "The library has more of this album."}
            for p in map(Path, paths):  # filed: its songs are in the library now
                for f in [p] if p.is_file() else mc.walk_files(p, mc.MUSIC_EXT | mc.VIDEO_EXT):
                    f.unlink()
            return True, {"filed": ["x"]}
        mock.patch.object(inbox_file, "engine", side_effect=engine).start()

    def sweep(self):
        try:
            inbox.sweep(apply=True)
        except SystemExit:
            pass

    def held(self, path, why):
        p = self.tmp / "torrents.json"
        p.write_text(json.dumps({"held": [{"path": str(path), "why": why}]}))
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_TORRENTS": str(p)}).start()

    def test_each_album_is_filed_on_its_own_and_the_folder_stays(self):
        self.touch(self.d / "droppedneedle" / "Artist" / "First" / "01.mp3", age=7200)
        self.touch(self.d / "droppedneedle" / "Artist" / "Second" / "CD1" / "01.mp3", age=7200)
        self.touch(self.d / "droppedneedle" / "Artist" / "Second" / "CD2" / "01.mp3", age=7200)
        self.touch(self.d / "soulseek" / "Third" / "01.mp3", age=7200)
        self.touch(self.d / "soulseek" / "single.mp3", age=7200)
        self.touch(self.d / "tv" / "Show.S01" / "Show.S01E01.mkv", age=7200)
        self.sweep()
        got = sorted(p for _, ps in self.calls for p in ps)
        want = [Path("droppedneedle/Artist/First"), Path("droppedneedle/Artist/Second"), Path("soulseek/Third"),
                Path("soulseek/single.mp3"), Path("tv/Show.S01")]
        self.assertEqual(got, sorted(map(str, want)))
        for name in ("soulseek", "droppedneedle", "tv"):
            self.assertTrue((self.d / name).is_dir(), name)
            self.assertNotIn(str(self.d / name), self.trashed)

    def test_what_the_apps_replaced_is_never_filed_back(self):
        # Lidarr's recycling bin is downloads/recycle: the clean copy an explicit one replaced went back into Music.
        old = self.touch(self.d / "recycle" / "Artist" / "Album" / "01.mp3", age=7200)
        book = self.touch(self.d / "Recycle Bin" / "Author" / "A Book.epub", age=7200)
        self.touch(self.d / "soulseek" / "Recycle" / "01.mp3", age=7200)  # an album of that name is an album
        mc.save_state("inbox", {"failed": {str(self.d / "recycle"): 1}, "why": {str(self.d / "recycle"): {"why": "?"}}})
        self.sweep()
        self.assertEqual(self.calls, [("music", [str(Path("soulseek/Recycle"))])])
        self.assertTrue(old.exists() and book.exists())
        self.assertEqual([t for t in self.trashed if Path(t).relative_to(self.d).parts[0] != "soulseek"], [])
        self.assertEqual(self.results()[-1]["waiting"], [])
        self.assertEqual(json.loads(self.needs.read_text()), [])

    def test_one_album_that_cant_be_filed_holds_up_no_other_and_is_named_itself(self):
        self.touch(self.d / "droppedneedle" / "Artist" / "First" / "01.mp3", age=7200)
        self.touch(self.d / "droppedneedle" / "Artist" / "Second" / "01.mp3", age=7200)
        self.fails = {"First"}
        self.sweep()
        self.assertEqual(len(self.calls), 2)
        self.assertEqual([n["name"] for n in json.loads(self.needs.read_text())], ["First"])

    def test_slskds_folder_left_to_droppedneedle_isnt_waiting_on_anyone(self):
        self.touch(self.d / "soulseek" / "Third" / "01.mp3", age=7200)
        self.held(self.d / "soulseek", "waiting: DroppedNeedle takes slskd's downloads")
        self.sweep()
        self.assertEqual(self.calls, [])
        self.assertEqual(self.results()[-1]["waiting"], [])
        self.assertEqual(json.loads(self.needs.read_text()), [])

    def test_a_folder_an_earlier_version_listed_goes_from_needs_a_look(self):
        app = self.d / "soulseek"
        app.mkdir()
        mc.save_state("inbox", {"failed": {str(app): 1}, "why": {str(app): {"why": "?"}}})
        self.sweep()
        self.assertEqual(json.loads(self.needs.read_text()), [])

    def test_a_torrent_still_shared_holds_itself_not_the_rest_of_its_category(self):
        self.touch(self.d / "tv" / "Show.S01E01.mkv", age=7200)
        shared = self.touch(self.d / "tv" / "Show.S01E02.mkv", age=7200)
        self.held(shared, "qBittorrent is still sharing it")
        self.sweep()
        self.assertEqual(self.calls, [("tv", [str(Path("tv/Show.S01E01.mkv"))])])
        self.assertTrue(shared.exists())

    def test_no_answer_in_needs_a_look_trashes_or_files_the_folder(self):
        song = self.touch(self.d / "soulseek" / "Third" / "01.mp3", age=7200)
        for act in (inbox.discard, inbox.keep_both, lambda p: inbox.name_as(p, "album", [RUMOURS])):
            with self.assertRaises(SystemExit):
                act(str(self.d / "soulseek"))
        self.assertTrue(song.exists())
        self.assertEqual((self.calls, self.trashed), ([], []))

    @unittest.skipIf(os.name == "nt", "links need an administrator on Windows")
    def test_decypharrs_links_are_never_filed_or_trashed(self):
        film = self.touch(self.tmp / "stream" / "Show.S01E01.mkv", age=7200)
        link = self.d / "sonarr" / "Show.S01" / "Show.S01E01.mkv"
        link.parent.mkdir(parents=True)
        link.symlink_to(film)
        beside = self.touch(self.d / "sonarr" / "Mixed" / "Show.S01E02.mkv", age=7200)
        (beside.parent / "Show.S01E03.mkv").symlink_to(film)
        for p in (link.parent, beside.parent, self.d / "sonarr"):
            os.utime(str(p), (time.time() - 7200,) * 2)
        self.sweep()
        self.assertTrue(link.is_symlink() and film.exists())
        self.assertTrue((beside.parent / "Show.S01E03.mkv").is_symlink())
        self.assertEqual(self.trashed, [])


class InboxKeepOrDiscard(Base):
    """Needs a look's answers for songs already in the library: Keep both, or Trash it."""

    def setUp(self):
        super().setUp()
        self.d = self.tmp / "Downloads"
        self.song = self.touch(self.d / "01. Mustard - Intro.mp3", age=7200)

    def test_trash_it_sends_the_download_to_the_trash(self):
        inbox.discard(str(self.song))
        self.assertEqual(self.trashed, [str(self.song)])

    def test_trash_it_leaves_what_went_on_downloading(self):
        # It stalled, couldn't be filed, then went on: still listed as failed, with Trash it beside it.
        album = self.d / "Low Tide"
        song, part = self.touch(album / "01.mp3", age=7200), self.touch(album / "02.mp3.part", age=7200)
        tried = {"failed": {str(album): album.stat().st_mtime}, "why": {str(album): {"kind": "music", "why": "Couldn't file it."}},
                 "waiting": {str(album): {"kind": "music", "why": "It still looks unfinished."}}}
        needs = [n for n in inbox_needs.needs_list(tried) if n["path"] == str(album)]
        self.assertEqual([(n.get("waiting"), n["why"]) for n in needs], [(True, "It still looks unfinished.")])
        with self.assertRaises(SystemExit):
            inbox.discard(str(album))
        self.assertTrue(song.exists() and part.exists())
        self.assertEqual(self.trashed, [])
        part.unlink()
        holds = self.tmp / "torrents.json"
        holds.write_text(json.dumps({"held": [{"path": str(album), "why": "qBittorrent is still sharing it"}]}), encoding="utf-8")
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_TORRENTS": str(holds)}), self.assertRaises(SystemExit):
            inbox.discard(str(album))
        self.assertEqual(self.trashed, [])
        inbox.discard(str(album))
        self.assertEqual(self.trashed, [str(album)], "once it is done, it goes")

    def test_keep_both_files_it_with_keep_both(self):
        with mock.patch.object(inbox_file, "engine", return_value=(True, {"songs_filed": [str(self.lib["music"] / "a.mp3")]})) as eng:
            inbox.keep_both(str(self.song))
        self.assertEqual(eng.call_args[1]["extra"], ["--keep-both"])

    def test_only_a_download_in_an_inbox_folder(self):
        mine = self.touch(self.lib["music"] / "Mustard" / "01 Intro.mp3")
        for act in (inbox.discard, inbox.keep_both):
            with self.assertRaises(SystemExit):
                act(str(mine))
        self.assertTrue(mine.exists())
        self.assertEqual(self.trashed, [])


class InboxAsksTheArrApps(Base):
    """Before a film or episode is filed, Radarr or Sonarr is asked what it is (/api/v3/parse): agreeing, it's filed
    as its name says; reading it otherwise, or not knowing it, it waits under Needs a look with both readings; not
    there to ask (not installed, no key, not answering), it's filed from its name as before."""

    RADARR_KEY, SONARR_KEY = "radarr-test-key-41c2", "sonarr-test-key-7f3a"

    def setUp(self):
        super().setUp()
        self.needs = self.tmp / "media-needs.json"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_NEEDS": str(self.needs)}).start()
        self.d = self.tmp / "Downloads"
        self.calls = []

        def engine(kind, paths, apply):
            self.calls.append((kind, [Path(p).name for p in paths]))
            for p in paths:  # filed: gone from Downloads
                shutil.rmtree(str(p)) if Path(p).is_dir() else Path(p).unlink()
            return True, {"filed": []}
        mock.patch.object(inbox_file, "engine", side_effect=engine).start()
        mock.patch.object(mc, "ffprobe", return_value=facts_info()).start()
        self.answers, self.seen = {}, []

    def serve(self, radarr=True, sonarr=True):
        """A Radarr and a Sonarr in one stub: each path's answer from self.answers, the key checked per app."""
        import http.server
        import threading
        import urllib.parse as up
        test = self

        class Answer(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                u = up.urlparse(self.path)
                test.seen.append((u.path, dict(up.parse_qsl(u.query)), self.headers.get("X-Api-Key"), self.path))
                app = u.path.split("/")[1]
                want = {"radarr": test.RADARR_KEY, "sonarr": test.SONARR_KEY}.get(app)
                if self.headers.get("X-Api-Key") != want:
                    self.send_response(401)
                    self.end_headers()
                    return
                body = json.dumps(test.answers.get(u.path[len(app) + 1:], {})).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *a):
                pass

        srv = http.server.HTTPServer(("127.0.0.1", 0), Answer)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        base = "http://127.0.0.1:%d" % srv.server_port
        self.use({**({"radarr": {"url": base + "/radarr"}} if radarr else {}),
                  **({"sonarr": {"url": base + "/sonarr"}} if sonarr else {})})

    def use(self, arr):
        self.http.stop()  # the real http_json, to the stub
        mc.mo.config.CFG["arr"] = arr
        mock.patch.dict(os.environ, {"RADARR_API_KEY": self.RADARR_KEY, "SONARR_API_KEY": self.SONARR_KEY}).start()

    def sweep(self):
        inbox.sweep(apply=True)
        return self.results()[-1]

    def listed(self):
        return json.loads(self.needs.read_text()) if self.needs.exists() else []

    @staticmethod
    def movie(title, year, alternates=()):
        return {"title": title, "year": year, "originalTitle": title, "alternateTitles": [{"title": a} for a in alternates]}

    # ------------------------------------------------------------------ films, Radarr
    def test_a_film_radarr_agrees_with_is_filed(self):
        self.serve()
        self.answers["/api/v3/parse"] = {"title": "x", "movie": self.movie("Heat", 1995)}
        self.touch(self.d / "Heat.1995.1080p.BluRay.x264-GRP.mkv", age=600)
        res = self.sweep()
        self.assertEqual(self.calls, [("movies", ["Heat.1995.1080p.BluRay.x264-GRP.mkv"])])
        self.assertEqual((res["doubted"], self.listed()), ([], []))
        path, query, key, raw = self.seen[0]
        self.assertEqual((path, query["title"], key), ("/radarr/api/v3/parse", "Heat.1995.1080p.BluRay.x264-GRP.mkv", self.RADARR_KEY))
        self.assertNotIn(self.RADARR_KEY, raw, "the key goes in a header, never the address")

    def test_a_film_radarr_reads_otherwise_waits_with_both_readings(self):
        self.serve()
        self.answers["/api/v3/parse"] = {"title": "x", "movie": self.movie("Heat", 1986)}
        item = self.touch(self.d / "Heat.1995.1080p.mkv", age=600)
        res = self.sweep()
        self.assertEqual(self.calls, [], "filed under a guess")
        self.assertTrue(item.exists())
        self.assertEqual(res["doubted"], [str(item)])
        self.assertTrue(res["ok"], "waiting for a person isn't a failure")
        self.assertEqual([(n["name"], n["kind"], n["why"]) for n in self.listed()],
                         [("Heat.1995.1080p.mkv", "movies", "Radarr says Heat\u00a0(1986), not Heat\u00a0(1995).")])
        asked = len(self.seen)
        self.sweep()
        self.assertEqual((self.calls, len(self.seen)), ([], asked), "asked again every minute")

    def test_a_film_known_by_another_title_is_filed(self):
        self.serve()
        self.answers["/api/v3/parse"] = {"title": "x", "movie": self.movie("Spirited Away", 2001, ["Sen to Chihiro no Kamikakushi"])}
        self.touch(self.d / "Sen.to.Chihiro.no.Kamikakushi.2001.mkv", age=600)
        self.sweep()
        self.assertEqual([k for k, _ in self.calls], ["movies"])

    def test_a_film_not_in_radarrs_list_is_searched_for_in_its_catalogue(self):
        self.serve()
        self.answers["/api/v3/parse"] = {"title": "x", "parsedMovieInfo": {"movieTitles": ["Arrival"], "year": 2016}}
        self.answers["/api/v3/movie/lookup"] = [self.movie("Arrival", 2016), self.movie("The Arrival", 1996)]
        self.touch(self.d / "Arrival (2016)" / "arrival.2016.mkv", age=600)
        self.sweep()
        self.assertEqual([k for k, _ in self.calls], ["movies"])
        lookup = [q for p, q, _, _ in self.seen if p.endswith("/movie/lookup")]
        self.assertEqual(lookup, [{"term": "Arrival (2016)"}])

    def test_a_film_no_catalogue_knows_waits(self):
        self.serve()
        self.answers["/api/v3/movie/lookup"] = []
        self.touch(self.d / "Holiday.Clips.2019.mkv", age=600)
        self.sweep()
        self.assertEqual(self.calls, [])
        self.assertEqual([n["why"] for n in self.listed()], ["Radarr finds no film Holiday Clips\u00a0(2019)."])

    def test_a_catalogue_film_of_another_year_says_which(self):
        self.serve()
        self.answers["/api/v3/movie/lookup"] = [self.movie("Dune", 2021), self.movie("Dune", 1984)]
        self.touch(self.d / "Dune.2020.mkv", age=600)
        self.sweep()
        self.assertEqual([n["why"] for n in self.listed()], ["Radarr says Dune\u00a0(2021), not Dune\u00a0(2020)."])

    # ------------------------------------------------------------------ not there to ask: as before
    def test_radarr_not_answering_files_from_the_name(self):
        import socket
        s = socket.socket()
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
        s.close()  # nothing listens there: Radarr resting
        self.use({"radarr": {"url": "http://127.0.0.1:%d" % port}})
        self.touch(self.d / "Heat.1995.mkv", age=600)
        res = self.sweep()
        self.assertEqual([k for k, _ in self.calls], ["movies"])
        self.assertEqual(res["doubted"], [])

    def test_a_wrong_key_files_from_the_name(self):
        self.serve()
        self.RADARR_KEY = "another-key"  # Radarr answers 401 to what the homelab sends
        mock.patch.dict(os.environ, {"RADARR_API_KEY": "radarr-test-key-41c2"}).start()
        self.touch(self.d / "Heat.1995.mkv", age=600)
        self.sweep()
        self.assertEqual([k for k, _ in self.calls], ["movies"])

    def test_not_installed_or_no_key_asks_nothing(self):
        self.serve(radarr=False)
        self.touch(self.d / "Heat.1995.mkv", age=600)
        self.sweep()
        self.assertEqual(([k for k, _ in self.calls], self.seen), (["movies"], []))
        self.calls.clear()
        self.serve()
        os.environ.pop("RADARR_API_KEY")
        self.touch(self.d / "Ronin.1998.mkv", age=600)
        self.sweep()
        self.assertEqual(([k for k, _ in self.calls], self.seen), (["movies"], []))

    # ------------------------------------------------------------------ episodes, Sonarr
    @staticmethod
    def office(*eps, season=2):
        return {"title": "x", "series": {"title": "The Office (US)", "year": 2005, "path": "/tv/The Office (US)",
                                         "alternateTitles": [{"title": "The Office US"}]},
                "episodes": [{"seasonNumber": season, "episodeNumber": e} for e in eps]}

    def test_an_episode_sonarr_agrees_with_is_filed(self):
        self.serve()
        self.answers["/api/v3/parse"] = self.office(4)
        item = self.touch(self.d / "The.Office.US.S02E04.720p.mkv", age=600)
        self.sweep()
        self.assertEqual([k for k, _ in self.calls], ["tv"])
        path, query, key, _ = self.seen[0]
        self.assertEqual((path, query, key), ("/sonarr/api/v3/parse", {"title": item.name, "path": str(item)}, self.SONARR_KEY))

    def test_an_episode_sonarr_numbers_otherwise_waits_with_both_readings(self):
        self.serve()
        self.answers["/api/v3/parse"] = self.office(3)
        self.touch(self.d / "The.Office.US.S02E04.720p.mkv", age=600)
        self.sweep()
        self.assertEqual(self.calls, [])
        self.assertEqual([(n["kind"], n["why"]) for n in self.listed()],
                         [("tv", "Sonarr says The Office (US)\u00a0S02E03, not The Office US\u00a0S02E04.")])

    def test_another_show_waits(self):
        self.serve()
        self.answers["/api/v3/parse"] = {"title": "x", "series": {"title": "Parks and Recreation", "path": "/tv/Parks and Recreation"},
                                         "episodes": [{"seasonNumber": 2, "episodeNumber": 4}]}
        self.touch(self.d / "The.Office.US.S02E04.mkv", age=600)
        self.sweep()
        self.assertEqual([n["why"] for n in self.listed()], ["Sonarr says Parks and Recreation, not The Office US."])

    def test_an_episode_sonarr_doesnt_have_waits(self):
        self.serve()
        self.answers["/api/v3/parse"] = self.office()
        self.touch(self.d / "The.Office.US.S02E40.mkv", age=600)
        self.sweep()
        self.assertEqual([n["why"] for n in self.listed()], ["Sonarr finds no The Office US\u00a0S02E40."])

    def test_a_season_pack_is_asked_episode_by_episode(self):
        self.serve()
        self.answers["/api/v3/parse"] = self.office(1)  # every episode answered as E01: the second disagrees
        self.touch(self.d / "The.Office.US.S02.720p" / "The.Office.US.S02E01.mkv", age=600)
        self.touch(self.d / "The.Office.US.S02.720p" / "The.Office.US.S02E02.mkv", age=600)
        self.touch(self.d / "The.Office.US.S02.720p" / "Sample" / "the.office.s02e01.sample.mkv", age=600)
        self.sweep()
        self.assertEqual(self.calls, [], "half a season filed")
        self.assertEqual(len(self.seen), 2, "the sample was asked about")
        self.assertEqual([n["why"] for n in self.listed()], ["Sonarr says The Office (US)\u00a0S02E01, not The Office US\u00a0S02E02."])

    def test_a_show_not_in_sonarrs_list_is_searched_for_in_its_catalogue(self):
        self.serve()
        self.answers["/api/v3/series/lookup"] = [{"title": "Severance", "year": 2022}]
        self.touch(self.d / "Severance.S01E01.mkv", age=600)
        self.sweep()
        self.assertEqual([k for k, _ in self.calls], ["tv"])
        self.calls.clear()
        self.answers["/api/v3/series/lookup"] = []
        self.touch(self.d / "Grandmas.Birthday.S01E01.mkv", age=600)
        self.sweep()
        self.assertEqual(self.calls, [])
        self.assertEqual([n["why"] for n in self.listed()], ["Sonarr finds no show Grandmas Birthday."])

    def test_anime_numbered_from_the_first_episode_compares_that_number(self):
        self.serve()
        self.answers["/api/v3/parse"] = {"title": "x", "series": {"title": "One Piece", "path": "/tv/One Piece"},
                                         "episodes": [{"seasonNumber": 5, "episodeNumber": 12, "absoluteEpisodeNumber": 112}]}
        self.touch(self.d / "[Group] One Piece - 112 [1080p].mkv", age=600)
        self.sweep()
        self.assertEqual([k for k, _ in self.calls], ["tv"])

    def test_sonarr_alone_leaves_films_as_before(self):
        self.serve(radarr=False)
        self.answers["/api/v3/parse"] = self.office(3)
        self.touch(self.d / "Heat.1995.mkv", age=600)
        self.touch(self.d / "The.Office.US.S02E04.mkv", age=600)
        self.sweep()
        self.assertEqual([k for k, _ in self.calls], ["movies"])
        self.assertEqual([n["kind"] for n in self.listed()], ["tv"])
