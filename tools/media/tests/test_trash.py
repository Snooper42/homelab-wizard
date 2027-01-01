"""Tidy Up's Trash: what goes to it, emptied, making room, undone; and the scrubber."""
import json
import os
import sys
from datetime import datetime, timedelta
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import media_trash  # noqa: E402
import movies_organizer  # noqa: E402
import music_tidy_file  # noqa: E402
import scrubber  # noqa: E402
import trash_restore  # noqa: E402
from media_testbase import Base  # noqa: E402


class Trash(Base):
    def setUp(self):
        super().setUp()
        # A drive with room, however full this machine's is: with little, today's trash would be emptied too.
        mock.patch.object(mc, "free_percent", return_value=50.0).start()

    def test_linux_trash_is_recoverable(self):
        self.trash.stop()
        if mc.IS_MAC or mc.IS_WINDOWS:
            self.skipTest("freedesktop Trash")
        f = self.touch(self.home / "a.mkv")
        g = self.touch(self.home / "sub" / "a.mkv")
        d1 = mc.trash(f)
        d2 = mc.trash(g)
        files = self.home / ".local" / "share" / "Trash" / "files"
        self.assertEqual(d1, files / "a.mkv")
        self.assertEqual(d2.parent, files)
        self.assertNotEqual(d2, d1)
        info = (self.home / ".local" / "share" / "Trash" / "info" / "a.mkv.trashinfo").read_text()
        self.assertIn("Path=", info)
        self.assertFalse(f.exists())
        self.assertIsNone(mc.trash(self.home / "missing"))
        self.trash.start()

    def test_undo_takes_back_only_from_where_things_are_thrown(self):
        film = self.lib["movies"] / "Gone (2001)" / "film.mkv"  # gone, and its folder too
        day = Path(self.tmp.anchor) / ".tidy-trash" / "2026-11-05"
        with mock.patch.object(mc, "IS_WINDOWS", True):  # a USB drive's own trash, a dated folder a day
            self.assertTrue(mc.trashed_from(film, day / "film.mkv"))
            self.assertFalse(mc.trashed_from(film, day / "deeper" / "film.mkv"))
            self.assertFalse(mc.trashed_from(film, self.tmp / "homelab" / "film.mkv"))
        if not mc.IS_WINDOWS and not mc.IS_MAC:  # the freedesktop Trash in this test's home
            files = self.home / ".local" / "share" / "Trash" / "files"
            self.assertTrue(mc.trashed_from(self.home / "film.mkv", files / "film.mkv"))
        self.assertFalse(mc.trashed_from(self.home / "film.mkv", self.home / "film 2.mkv"))
        self.assertFalse(mc.trashed_from("film.mkv", "film 2.mkv"), "a relative path is no one's")

    def test_windows_uses_the_recycle_bin(self):
        f = self.touch(self.tmp / "E" / "film.mkv")
        with mock.patch.object(mc.subprocess, "run") as run:
            run.side_effect = lambda *a, **k: (f.unlink(), mock.Mock(returncode=0, stdout="", stderr=""))[1]
            mc._trash_windows(f)
        cmd, env = run.call_args[0][0], run.call_args[1]["env"]
        self.assertEqual(cmd[0], "powershell.exe")
        self.assertIn("SendToRecycleBin", cmd[-1])
        self.assertEqual(env["TIDY_TRASH"], str(f), "the path travels in the environment, not the command")

    def test_windows_drives_without_a_recycle_bin_keep_what_goes(self):
        # A USB stick or a network share has no Recycle Bin: Explorer's call would delete for
        # good there, so it goes to a hidden .tidy-trash on the same drive instead.
        self.trash.stop()
        drive = self.tmp / "M"
        f = self.touch(drive / "Movies" / "Heat (1995)" / "Heat (1995).en.srt")
        g = self.touch(drive / "Movies" / "Alien (1979)" / "Heat (1995).en.srt")
        for kind in (mc.DRIVE_REMOVABLE, mc.DRIVE_REMOTE):
            with mock.patch.object(mc, "IS_WINDOWS", True), mock.patch.object(mc, "_drive_root", return_value=drive), \
                    mock.patch.object(mc, "_windows_drive_kind", return_value=kind), \
                    mock.patch.object(mc, "_trash_windows") as bin_:
                d = mc.trash(f if kind == mc.DRIVE_REMOVABLE else g)
            bin_.assert_not_called()
            self.assertEqual(d.parent.parent, drive / ".tidy-trash")
            self.assertTrue(d.exists(), "kept, not deleted")
        self.assertFalse(f.exists() or g.exists())
        self.assertEqual(len(list((drive / ".tidy-trash").rglob("*.srt"))), 2, "two files of one name both kept")
        self.assertIn(".tidy-trash", mc.WORK_DIRS, "never scanned or swept itself")
        self.trash.start()

    def test_a_mac_drive_whose_trash_macos_refuses_keeps_what_goes_on_that_drive(self):
        # A TV dedupe on a Mac: "[Errno 1] Operation not permitted: '/Volumes/Hobbies/.Trashes/501'",
        # and the run stopped. macOS keeps a drive's .Trashes from a program without Full Disk Access; what
        # goes is kept in Library's own .tidy-trash at the top of that same drive, Undo's log says where.
        self.trash.stop()
        drive = self.tmp / "Hobbies"
        f = self.touch(drive / "tv" / "Show" / "Season 01" / "Show - S01E01.mkv", size=7)
        log = self.tmp / "media-trash.jsonl"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": "r1", "HOMELAB_MEDIA_TRASH_LOG": str(log)}).start()
        real_mkdir = Path.mkdir

        def mkdir(self_, *a, **k):  # what macOS does: the drive's .Trashes, and only it, is refused
            if ".Trashes" in self_.parts:
                raise PermissionError(1, "Operation not permitted", str(self_))
            return real_mkdir(self_, *a, **k)
        with mock.patch.object(mc, "IS_MAC", True), mock.patch.object(mc, "IS_WINDOWS", False), \
                mock.patch.object(mc, "_trash_dir", return_value=(drive / ".Trashes" / "501", None)), \
                mock.patch.object(mc, "_volume_root", return_value=drive), mock.patch.object(Path, "mkdir", mkdir):
            d = mc.trash(f)
        self.assertFalse(f.exists())
        self.assertEqual(d.parent.parent, drive / ".tidy-trash", "on the same drive, never the system disk")
        self.assertEqual(d.read_bytes(), b"x" * 7, "kept, not deleted")
        noted = json.loads(log.read_text().splitlines()[-1])
        self.assertEqual((noted["from"], noted["to"]), (str(f), str(d)), "Undo can put it back")
        self.trash.start()

    def test_a_shrunk_songs_original_goes_where_library_empties_it(self):
        # 84 GB of FLAC originals sat in a Mac drive's own Trash, which nothing empties.
        self.trash.stop()
        drive = self.tmp / "Hobbies"
        song = self.touch(drive / "music" / "Album" / "01 Song.flac", size=9)
        log = self.tmp / "media-trash.jsonl"
        env = {"HOMELAB_MEDIA_RUN": "music-file-1", "HOMELAB_MEDIA_TRASH_LOG": str(log)}

        def ffmpeg(cmd, **k):
            Path(cmd[-1]).write_bytes(b"x")
            return mock.Mock(returncode=0)
        with mock.patch.dict(os.environ, env), mock.patch.object(mc, "IS_MAC", True), mock.patch.object(mc, "IS_WINDOWS", False), \
                mock.patch.object(mc, "_trash_dir", return_value=(drive / ".Trashes" / "501", None)), \
                mock.patch.object(mc, "_volume_root", return_value=drive), mock.patch.object(mc, "which", return_value="ffmpeg"), \
                mock.patch.object(mc, "run", side_effect=ffmpeg), mock.patch.object(mc, "ffprobe", return_value={}), \
                mock.patch.object(mc, "media_facts", return_value={"duration": 200.0}), \
                mock.patch.object(mc, "media_roots", return_value=[drive / "music"]):
            self.assertEqual(music_tidy_file.shrink_lossless([song]), [song.with_suffix(".m4a")])
            noted = json.loads(log.read_text().splitlines()[-1])
            at = Path(noted["to"])
            self.assertEqual((noted["from"], at.parent.parent, at.read_bytes()), (str(song), drive / ".tidy-trash", b"x" * 9))
            self.assertFalse((drive / ".Trashes").exists())
            self.assertTrue(mc.trashed_from(song, at), "Undo takes it back")
            for elsewhere in (drive / ".tidy-trash" / at.name, at.parent / "deeper" / at.name, drive / "2026-12-31" / at.name):
                self.assertFalse(mc.trashed_from(song, elsewhere), elsewhere)
            self.assertTrue(at.parent.name.endswith(media_trash.ORIGINALS))
            later = datetime.strptime(at.parent.name[:10], "%Y-%m-%d")
            self.assertEqual(mc.empty_old_tidy_trash(now=later + timedelta(days=7)), [])
            self.assertEqual(mc.empty_old_tidy_trash(now=later + timedelta(days=8)), [str(at.parent)])
        self.assertFalse(at.exists())
        self.trash.start()

    def test_an_original_on_the_macs_own_disk_goes_to_its_trash(self):
        song = self.touch(self.tmp / "Music" / "01 Song.flac")
        with mock.patch.object(mc, "IS_MAC", True), mock.patch.object(mc, "_trash_dir", return_value=(self.home / ".Trash", None)), \
                mock.patch.object(mc, "trash") as trash, mock.patch.object(mc, "_trash_beside") as beside:
            mc.trash_original(song)
        trash.assert_called_once_with(song)
        beside.assert_not_called()

    def test_a_mac_drive_whose_trash_works_still_uses_it(self):
        self.trash.stop()
        drive = self.tmp / "Hobbies"
        f = self.touch(drive / "movies" / "Heat (1995)" / "Heat (1995).en.srt")
        with mock.patch.object(mc, "IS_MAC", True), mock.patch.object(mc, "IS_WINDOWS", False), \
                mock.patch.object(mc, "_trash_dir", return_value=(drive / ".Trashes" / "501", None)):
            d = mc.trash(f)
        self.assertEqual(d.parent, drive / ".Trashes" / "501")
        self.assertFalse((drive / ".tidy-trash").exists(), "no .tidy-trash when the drive's Trash takes it")
        self.trash.start()

    def test_beside_is_the_drive_top_on_a_mac_not_the_system_disk(self):
        with mock.patch.object(mc, "IS_WINDOWS", False), mock.patch.object(mc, "_volume_root", return_value=Path("/Volumes/Hobbies")):
            self.assertEqual(mc._beside_root("/Volumes/Hobbies/tv/x.mkv"), Path("/Volumes/Hobbies"))
        with mock.patch.object(mc, "IS_WINDOWS", True), mock.patch.object(mc, "_drive_root", return_value=Path("M:/")):
            self.assertEqual(mc._beside_root("M:/tv/x.mkv"), Path("M:/"))

    def test_windows_fixed_drives_use_the_recycle_bin(self):
        self.trash.stop()
        f = self.touch(self.tmp / "D" / "film.mkv")
        with mock.patch.object(mc, "IS_WINDOWS", True), mock.patch.object(mc, "_windows_drive_kind", return_value=3), \
                mock.patch.object(mc, "_trash_windows", return_value=Path("C:/$Recycle.Bin")) as bin_:
            mc.trash(f)
        bin_.assert_called_once_with(f)
        self.trash.start()

    def test_remove_empty_dirs_can_keep_the_folders_at_the_top(self):
        root = self.tmp / "r"
        (root / "soulseek" / "user" / "album").mkdir(parents=True)
        gone = mc.remove_empty_dirs(root, keep_top=True)
        self.assertTrue((root / "soulseek").is_dir())
        self.assertFalse((root / "soulseek" / "user").exists())
        self.assertNotIn(root / "soulseek", gone)

    def test_remove_empty_dirs(self):
        root = self.tmp / "r"
        self.touch(root / "a" / "b" / ".DS_Store")
        self.touch(root / "keep" / "x.mkv")
        (root / "c").mkdir()
        gone = mc.remove_empty_dirs(root)
        self.assertFalse((root / "a").exists())
        self.assertFalse((root / "c").exists())
        self.assertTrue((root / "keep").exists())
        self.assertTrue(root.exists())
        self.assertEqual(len(gone), 3)


class TidyTrashEmptied(Base):
    """On a drive with no Recycle Bin (a USB drive, an SD card, a share, a Mac drive whose .Trashes macOS
    refuses), what Library threw into its own .tidy-trash goes for good after a week (it was
    30 days), past Undo's reach; a day Undo still points into stays. The scrubber's nightly run does it."""

    def test_old_days_go_and_what_undo_reaches_stays(self):
        drive = self.tmp / "usb"
        top = drive / ".tidy-trash"
        old = self.touch(top / "2026-09-01" / "a.mkv").parent
        undo = self.touch(top / "2026-09-02" / "b.mkv").parent
        recent = self.touch(top / "2026-11-08" / "c.mkv").parent
        last_week = self.touch(top / "2026-11-05" / "f.mkv").parent
        odd = self.touch(top / "keep me" / "d.mkv").parent
        outside = self.touch(self.tmp / "elsewhere" / "e.mkv").parent
        (top / "2026-08-01").symlink_to(outside)
        log = self.tmp / "media-trash.jsonl"
        shrunk = self.touch(top / "2026-09-03" / "g.mkv").parent
        log.write_text(json.dumps({"run": "scrubber-scan-1", "from": "/x/b.mkv", "to": str(undo / "b.mkv")}) + "\n"
                       # A shrunk film's original: Undo never offers it, so it holds nothing back.
                       + json.dumps({"run": "movies-collect-2", "from": "/x/g.mkv", "to": str(shrunk / "g.mkv")}) + "\n")
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_TRASH_LOG": str(log)}).start()
        mock.patch.object(mc, "_beside_root", return_value=drive).start()
        gone = mc.empty_old_tidy_trash(now=datetime(2026, 11, 13))
        self.assertEqual([Path(g).name for g in gone], ["2026-09-01", "2026-09-03", "2026-11-05"])
        self.assertFalse(old.exists() or shrunk.exists() or last_week.exists(), "over a week, and a shrunk film's original")
        self.assertTrue(undo.exists() and recent.exists() and odd.exists(), "Undo's, this week's and an odd name stay")
        self.assertTrue((outside / "e.mkv").exists(), "never through a link")

    def test_the_nightly_scrub_empties_them(self):
        called = mock.patch.object(mc, "empty_old_tidy_trash", return_value=[]).start()
        scrubber.scrub([("Movies", self.lib["movies"])], True)
        called.assert_called_once()
        called.reset_mock()
        scrubber.scrub([("Movies", self.lib["movies"])], False)
        called.assert_not_called()


class TrashMakesRoom(Base):
    """Library's trash must never fill a drive (shrinking once put 72 GB of originals in .tidy-trash in
    two days, with 71 GB free left). While the drive is getting full (the watchdog's percent) or
    filling fast (its runway), Library empties its own trash there, oldest day first, until there's room."""

    def setUp(self):
        super().setUp()
        self.drive = self.tmp / "Hobbies"
        self.top = self.drive / ".tidy-trash"
        mock.patch.object(mc, "_beside_root", return_value=self.drive).start()
        mc.mo.config.CFG["trash"] = {"keep_days": 7, "room_percent": 15, "filling": False}
        self.days = {}
        for day, gb in (("2026-12-01", 10), ("2026-12-02", 36), ("2026-12-03", 36)):
            self.days[day] = self.touch(self.top / day / ("film %s.mkv" % day)).parent
            self.days[day + "gb"] = gb
        # A 931 GB drive with 71 GB free (7.6%): each day emptied gives its gigabytes back.
        self.total, self.free = 931.0, 71.0

        def free_percent(p):
            gone = sum(self.days[d + "gb"] for d in self.days if not d.endswith("gb") and not self.days[d].exists())
            return 100.0 * (self.free + gone) / self.total
        mock.patch.object(mc, "free_percent", side_effect=free_percent).start()

    def left(self):
        return sorted(d for d in ("2026-12-01", "2026-12-02", "2026-12-03") if self.days[d].exists())

    def test_getting_full_empties_oldest_first_until_there_is_room(self):
        gone = mc.make_room(self.drive / "movies", now=datetime(2026, 12, 5, 12))
        # 71 GB free (7.6%): +10 → 8.7%, +36 → 12.6%, +36 → 16.5%; room is 20% (15 + 5): all three go.
        self.assertEqual([Path(d).name for d, _ in gone], ["2026-12-01", "2026-12-02", "2026-12-03"])
        self.free = 150.0  # 16.1% free: below the margin, so the oldest goes, and 17.2% is still under 20%
        for d in ("2026-12-01", "2026-12-02", "2026-12-03"):
            self.days[d] = self.touch(self.top / d / "x.mkv").parent
        gone = mc.make_room(self.drive / "movies", now=datetime(2026, 12, 5, 12))
        self.assertEqual(gone, [], "16.1% free isn't getting full: nothing goes")

    def test_stops_once_there_is_room(self):
        self.days["2026-12-01gb"] = 60
        self.free = 100.0  # 10.7% free: getting full; +60 → 17.2%, +36 → 21.1% ≥ 20%: the newest stays
        gone = mc.make_room(self.drive, now=datetime(2026, 12, 5, 12))
        self.assertEqual([Path(d).name for d, _ in gone], ["2026-12-01", "2026-12-02"])
        self.assertEqual(self.left(), ["2026-12-03"])
        self.assertEqual(gone[0][1], 10, "what each day held, in bytes, is said")
        self.assertIn("Hobbies was getting full: emptied 2 days of Library's trash (2026-12-01, 2026-12-02) to make room", self.out.getvalue())

    def test_undo_s_days_go_last(self):
        log = self.tmp / "media-trash.jsonl"
        log.write_text(json.dumps({"run": "movies-dedupe-1", "to": str(self.days["2026-12-01"] / "film 2026-12-01.mkv")}) + "\n"
                       + json.dumps({"run": "movies-collect-2", "to": str(self.days["2026-12-02"] / "film 2026-12-02.mkv")}) + "\n")
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_TRASH_LOG": str(log)}).start()
        self.free = 150.0  # 16.1%... getting full at 17
        mc.mo.config.CFG["trash"]["room_percent"] = 17
        gone = mc.make_room(self.drive, now=datetime(2026, 12, 5, 12))
        # The shrunk originals (Dec 2) first, then Dec 3: +36 → 20.0, +36 → 23.9 ≥ 22: Undo's Dec 1 stays.
        self.assertEqual([Path(d).name for d, _ in gone], ["2026-12-02", "2026-12-03"])
        self.assertEqual(self.left(), ["2026-12-01"])

    def test_filling_fast_with_room_leaves_the_newest(self):
        self.free = 300.0  # 32% free, but the runway says full within two weeks
        mc.mo.config.CFG["trash"]["filling"] = True
        gone = mc.make_room(self.drive, now=datetime(2026, 12, 4, 12))
        self.assertEqual([Path(d).name for d, _ in gone], ["2026-12-01", "2026-12-02"])
        self.assertEqual(self.left(), ["2026-12-03"])

    def test_what_was_just_thrown_away_is_never_emptied_for_room(self):
        # An album's songs were thrown away one by one, beets failed, and Undo found none: each had gone for good at once.
        self.free = 20.0
        gone = mc.make_room(self.drive, now=datetime(2026, 12, 3, 12))
        self.assertEqual([Path(d).name for d, _ in gone], ["2026-12-01"])
        self.assertEqual(self.left(), ["2026-12-02", "2026-12-03"], "today's and yesterday's stay on a full drive")

    def test_an_album_that_couldnt_be_replaced_comes_back_on_a_full_drive(self):
        songs = [self.touch(self.drive / "music" / "Album" / ("%02d.m4a" % n)) for n in range(1, 4)]
        self.free = 20.0
        aside = [(s, mc._trash_beside(s)) for s in songs]
        self.assertEqual(music_tidy_file.put_back(aside), 3)
        self.assertTrue(all(s.exists() for s in songs))

    def test_originals_go_first_and_todays_only_from_a_drive_with_little_left(self):
        today = self.touch(self.top / ("2026-12-03" + media_trash.ORIGINALS) / "01 Song.flac").parent
        self.days[today.name] = today
        self.days[today.name + "gb"] = 200
        self.free = 112.0  # 12%, as the owner's drive: getting full, but not so full that a day's thought is refused
        self.assertEqual([Path(d).name for d, _ in mc.make_room(self.drive, now=datetime(2026, 12, 3, 12))], ["2026-12-01"])
        self.assertTrue(today.exists(), "a film shrunk today can still be put back by hand")
        self.days["2026-12-01"] = self.touch(self.top / "2026-12-01" / "x.mkv").parent
        self.free = 75.6  # 8%, as the owner's drive with 32 GB of the day's originals on it
        gone = mc.make_room(self.drive, now=datetime(2026, 12, 3, 12))
        self.assertEqual([Path(d).name for d, _ in gone], [today.name], "before older days of what Undo can put back")
        self.assertEqual(self.left(), ["2026-12-01", "2026-12-02", "2026-12-03"])

    def test_plenty_of_room_empties_nothing(self):
        self.free = 300.0
        self.assertEqual(mc.make_room(self.drive), [])
        self.assertEqual(len(self.left()), 3)

    def test_each_thing_put_in_the_trash_makes_room(self):
        self.trash.stop()  # the real trash, into .tidy-trash, as on a real drive
        mock.patch.object(mc, "IS_WINDOWS", False).start()
        film = self.touch(self.drive / "movies" / "Heat (1995)" / "Heat (1995).mkv")
        made = mock.patch.object(mc, "make_room", wraps=mc.make_room).start()

        class Dec4(datetime):
            @classmethod
            def now(cls, tz=None):
                return datetime(2026, 12, 4, 9)
        mock.patch.object(mc, "datetime", Dec4).start()
        self.days["2026-12-01gb"] = self.days["2026-12-02gb"] = 60
        dest = mc._trash_beside(film)
        made.assert_called_once()
        self.assertEqual(dest, self.top / "2026-12-04" / "Heat (1995).mkv")
        self.assertTrue(dest.exists(), "today's, the newest, waits until last")
        # 71 GB free on 931 (7.6%): +60 → 14.0%, +60 → 20.4%: the two oldest days went, then there was room.
        self.assertEqual(self.left(), ["2026-12-03"])

    def test_shrinking_and_collecting_make_room_first(self):
        made = mock.patch.object(mc, "make_room", return_value=[]).start()
        eng = movies_organizer.Movies()
        mock.patch.object(eng, "tdarr", return_value=None).start()
        mock.patch.object(eng, "clear_leftovers").start()
        with self.assertRaises(SystemExit):
            eng.run()  # Tdarr isn't set up here: it stops, after making room
        made.assert_called_with(self.lib["movies"])
        made.reset_mock()
        try:
            eng.collect()
        except (SystemExit, AttributeError, TypeError):
            pass
        made.assert_called_with(self.lib["movies"])


class Scrubber(Base):
    def test_orphans(self):
        m, t, mu, b = self.lib["movies"], self.lib["tv"], self.lib["music"], self.lib["books"]
        keep = [self.touch(m / "A (2000)" / "A (2000).mkv"), self.touch(m / "A (2000)" / "poster.jpg"),
                self.touch(m / "A (2000)" / "A (2000).en.forced.srt"), self.touch(m / "A (2000)" / "A (2000)-fanart.jpg"),
                self.touch(m / "B (2003)" / "B (2003).mp4"), self.touch(m / "B (2003)" / "folder.jpg"),
                self.touch(t / "Show" / "tvshow.nfo"), self.touch(t / "Show" / "poster.jpg"),
                self.touch(t / "Show" / "Season 01" / "Show - S01E01.mkv"),
                self.touch(mu / "Artist" / "Album" / "01 Song.mp3"), self.touch(mu / "Artist" / "Album" / "cover.jpg"),
                self.touch(mu / "Artist" / "Album" / "Booklet 01.jpg"),
                self.touch(b / "metadata.db"), self.touch(b / "Author" / "Gone (1)" / "cover.jpg"),
                self.touch(m / ".tdarr-output" / "x.nfo")]
        gone = [self.touch(m / "A (2000)" / "Old Cut (1999).srt"), self.touch(m / "Gone (2001)" / "poster.jpg"),
                self.touch(m / "Gone (2001)" / "movie.nfo"), self.touch(m / "Gone (2001)" / "Subs" / "eng.srt"),
                self.touch(t / "Show" / "Season 01" / "Show - S01E02.en.srt"),
                self.touch(t / "Show" / "Season 01" / "Show - S01E02-thumb.jpg"),
                self.touch(mu / "Old" / "Album" / "cover.jpg"), self.touch(mu / "Artist" / "Album" / "02 Gone.lrc")]
        scrubber.scrub(scrubber.roots_from_settings(), apply=False)
        res = self.results()[-1]
        self.assertEqual(sorted(res["sample"]), sorted(str(p) for p in gone))
        self.assertEqual(self.trashed, [])
        scrubber.scrub(scrubber.roots_from_settings(), apply=True)
        self.assertEqual(sorted(self.trashed), sorted(str(p) for p in gone))
        for p in keep:
            self.assertTrue(p.exists(), p)
        self.assertFalse((m / "Gone (2001)").exists(), "its empty folder goes too")
        self.assertFalse((mu / "Old").exists())
        self.assertTrue((b / "Author" / "Gone (1)").exists(), "Calibre's folders are Calibre's")


    def test_a_folder_the_drive_fails_on_isnt_taken_for_empty(self):
        # A show's season that can't be listed just now (Bad file descriptor on an exFAT drive): its poster stays.
        t = self.lib["tv"]
        self.touch(t / "Show" / "Season 01" / "Show - S01E01.mkv")
        keep = [self.touch(t / "Show" / "poster.jpg"), self.touch(t / "Show" / "tvshow.nfo")]
        gone = self.touch(t / "Gone" / "poster.jpg")
        real = os.scandir

        def failing(path="."):
            if str(path).endswith("Season 01"):
                raise OSError(9, "Bad file descriptor", str(path))
            return real(path)
        with mock.patch("os.scandir", failing):
            scrubber.scrub(scrubber.roots_from_settings(), apply=True)
        self.assertEqual(self.trashed, [str(gone)])
        for p in keep:
            self.assertTrue(p.exists(), p)

    def test_a_films_own_subtitles_stay(self):
        # Subs/2_English.srt beside its film, and a subtitle in other capitals (made on Windows): the film's.
        m = self.lib["movies"]
        self.touch(m / "A (2000)" / "A (2000).mkv")
        keep = [self.touch(m / "A (2000)" / "Subs" / "2_English.srt"), self.touch(m / "A (2000)" / "a (2000).EN.srt"),
                self.touch(m / "A (2000)" / "SUBS" / "3_French.srt")]
        scrubber.scrub(scrubber.roots_from_settings(), apply=True)
        self.assertEqual(self.trashed, [])
        for p in keep:
            self.assertTrue(p.exists(), p)


class UndoTrash(Base):
    """What a run puts in the Trash is noted under its id, and Undo puts it back where it was."""

    def setUp(self):
        super().setUp()
        if mc.IS_WINDOWS:
            self.skipTest("the Recycle Bin doesn't say where a file went; those are named, not put back")
        self.trash.stop()  # the real Trash, in this test's home
        self.log = self.tmp / "data" / "media-trash.jsonl"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": "scrubber-scan-1", "HOMELAB_MEDIA_TRASH_LOG": str(self.log)}).start()
        mock.patch.object(mc.mo.config, "YES", True).start()

    def test_a_run_put_back(self):
        a = self.touch(self.lib["movies"] / "Gone (2001)" / "poster.jpg")
        b = self.touch(self.lib["movies"] / "Gone (2001)" / "movie.nfo")
        mc.trash(a)
        mc.trash(b)
        self.assertFalse(a.exists() or b.exists())
        notes = [json.loads(l) for l in self.log.read_text().splitlines()]
        self.assertEqual([(n["run"], n["from"]) for n in notes], [("scrubber-scan-1", str(a)), ("scrubber-scan-1", str(b))])
        self.assertTrue(all(Path(n["to"]).exists() for n in notes))
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": "trash-restore-2"}):
            self.assertTrue(trash_restore.restore("scrubber-scan-1", str(self.log)))
        self.assertTrue(a.exists() and b.exists())
        self.assertEqual(self.results()[-1]["restored"], 2)
        self.assertFalse(any(Path(n["to"]).exists() for n in notes), "out of the Trash")
        if not mc.IS_MAC:
            self.assertEqual(list((self.home / ".local" / "share" / "Trash" / "info").glob("*.trashinfo")), [], "nor listed in it")

    def test_only_this_runs_and_never_over_something_new(self):
        a = self.touch(self.lib["movies"] / "A.nfo")
        b = self.touch(self.lib["movies"] / "B.nfo")
        mc.trash(a)
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": "other-run"}):
            mc.trash(b)
        a.write_text("a new one")  # something in its place since
        trash_restore.restore("scrubber-scan-1", str(self.log))
        res = self.results()[-1]
        self.assertEqual(res["restored"], 0)
        self.assertEqual(a.read_text(), "a new one", "the new one stays")
        self.assertIn("A.nfo: something else is in its place", res["stayed"])
        self.assertFalse(b.exists(), "another run's stays in the Trash")

    def test_a_crafted_log_moves_nothing_that_is_not_in_the_trash(self):
        # A homelab moved in from a file someone else made brings its data/ (this log, and the run
        # Undo offers). A line whose "to" is a file it brought, and whose "from" is where a login
        # item goes, would have Undo plant it there. Only what sits where trash() puts things goes back.
        planted = self.touch(self.tmp / "homelab" / "appdata" / "evil.plist")
        nested = self.touch(self.home / ".local" / "share" / "Trash" / "files" / "dir" / "evil.sh")
        agent = self.home / "Library" / "LaunchAgents" / "com.evil.plist"
        rc = self.home / ".config" / "autostart" / "evil.desktop"
        lines = [{"run": "scrubber-scan-1", "from": str(agent), "to": str(planted)},
                 {"run": "scrubber-scan-1", "from": str(rc), "to": str(nested)},
                 {"run": "scrubber-scan-1", "from": "Library/LaunchAgents/rel.plist", "to": "appdata/evil.plist"}]
        self.log.parent.mkdir(parents=True, exist_ok=True)
        self.log.write_text("".join(json.dumps(l) + "\n" for l in lines))
        trash_restore.restore("scrubber-scan-1", str(self.log))
        res = self.results()[-1]
        self.assertEqual(res["restored"], 0)
        self.assertFalse(agent.exists() or rc.exists(), "nothing planted")
        self.assertTrue(planted.exists() and nested.exists(), "nothing moved")
        self.assertIn("com.evil.plist: not where Library puts what it throws away", res["stayed"])

    def test_a_crafted_log_puts_back_only_into_a_folder_tidy_up_looks_after(self):
        # A line can name a real thing in the Trash (the household's own, or one a crafted homelab
        # brought there) and an old place anywhere: a login item, the shell's start file. Undo puts
        # back only into a library, an inbox folder, a scrubber root or the reports folder.
        trash = (self.home / ".Trash") if mc.IS_MAC else (self.home / ".local" / "share" / "Trash" / "files")
        outside = self.touch(trash / "evil.desktop")
        dotdot = self.touch(trash / "profile")
        linked = self.touch(trash / "via-link.sh")
        (self.lib["movies"] / "Elsewhere").symlink_to(self.home)
        rc = self.home / ".config" / "autostart" / "evil.desktop"
        profile = self.lib["movies"] / ".." / ".." / "home" / ".profile"
        through = self.lib["movies"] / "Elsewhere" / "via-link.sh"
        lines = [{"run": "scrubber-scan-1", "from": str(rc), "to": str(outside)},
                 {"run": "scrubber-scan-1", "from": str(profile), "to": str(dotdot)},
                 {"run": "scrubber-scan-1", "from": str(through), "to": str(linked)}]
        self.log.parent.mkdir(parents=True, exist_ok=True)
        self.log.write_text("".join(json.dumps(l) + "\n" for l in lines))
        trash_restore.restore("scrubber-scan-1", str(self.log))
        res = self.results()[-1]
        self.assertEqual(res["restored"], 0)
        self.assertFalse(rc.exists() or (self.home / ".profile").exists() or (self.home / "via-link.sh").exists(),
                         "nothing put back outside the libraries")
        self.assertTrue(outside.exists() and dotdot.exists() and linked.exists(), "each stays in the Trash")
        self.assertIn("evil.desktop: not in a folder Library looks after", res["stayed"])

    def test_the_inbox_and_the_reports_folder_are_put_back_too(self):
        # A download thrown away from the inbox, and the duplicates a music cleanup set aside in
        # the reports folder, are Tidy Up's own: Undo still puts them back.
        dl = self.touch(self.tmp / "Downloads" / "Album" / "01.flac")
        dupe = self.touch(self.tmp / "reports" / "Music - Needs Attention" / "duplicates" / "02.flac")
        mc.trash(dl)
        mc.trash(dupe)
        trash_restore.restore("scrubber-scan-1", str(self.log))
        self.assertEqual(self.results()[-1]["restored"], 2)
        self.assertTrue(dl.exists() and dupe.exists())

    def test_without_a_run_nothing_is_noted(self):
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": ""}):
            mc.trash(self.touch(self.lib["movies"] / "A.nfo"))
        self.assertFalse(self.log.exists())
