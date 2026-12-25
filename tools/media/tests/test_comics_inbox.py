"""Comics from Downloads into their series' folder, names as they are, never over another, with Undo."""
import json
import os
import sys
import unittest
import zipfile
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import comics_file  # noqa: E402
import inbox  # noqa: E402
import media_common as mc  # noqa: E402
from media_testbase import Base  # noqa: E402

# As Kapowarr names them: its series' folder, the volume's, then the issue.
ISSUE = "Batman/Volume 03 (2016)/Batman (2016) Volume 03 Issue 001.cbz"
NEXT = "Batman/Volume 03 (2016)/Batman (2016) Volume 03 Issue 002.cbz"


class ComicsInbox(Base):
    def setUp(self):
        super().setUp()
        self.d = self.tmp / "Downloads"
        self.kapowarr = self.d / "kapowarr"
        self.kapowarr.mkdir(parents=True)
        self.comics = self.tmp / "comics"
        self.comics.mkdir()
        self.settings["comics"] = {"library": str(self.comics)}
        self.settings.setdefault("inbox", {})["app_folders"] = [str(self.kapowarr)]
        self.log = self.tmp / "filed.jsonl"
        self.needs = self.tmp / "needs.json"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_NEEDS": str(self.needs), "HOMELAB_MEDIA_FILED_LOG": str(self.log)}).start()
        self.rescan = mock.patch.object(comics_file, "rescan", return_value=[]).start()
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))

    def put(self, name, page=b"page", info="", age=600):
        p = self.d / name
        p.parent.mkdir(parents=True, exist_ok=True)
        with zipfile.ZipFile(str(p), "w") as z:
            z.writestr("001.jpg", page)
            if info:
                z.writestr("ComicInfo.xml", "<ComicInfo>%s</ComicInfo>" % info)
        self.age(p, age)
        return p

    def age(self, p, by=600):
        old = p.stat().st_mtime - by
        for f in [p] + [q for q in p.parents if mc.inside(q, [self.d])]:
            os.utime(str(f), (old, old))

    def tree(self, d):
        return sorted(p.relative_to(d).as_posix() for p in d.rglob("*") if p.is_file())

    def filed(self):
        return [json.loads(l) for l in self.log.read_text().splitlines()] if self.log.exists() else []

    def test_kapowarrs_go_in_their_series_folder_and_its_own_folder_stays(self):
        self.put("kapowarr/" + ISSUE)
        self.put("kapowarr/" + NEXT)
        inbox.sweep(True)
        self.assertEqual(self.tree(self.comics), ["Batman (2016)/" + Path(ISSUE).name, "Batman (2016)/" + Path(NEXT).name])
        self.assertTrue(self.kapowarr.is_dir())
        self.assertEqual(list(self.kapowarr.iterdir()), [], "no empty series folder left behind")
        self.assertEqual(self.filed()[0]["where"], "Comics › Batman (2016)")
        self.rescan.assert_called_once_with(tries=1)

    def test_one_still_downloading_waits(self):
        self.put("kapowarr/" + ISSUE, age=0)
        inbox.sweep(True)
        self.assertEqual(self.tree(self.comics), [])

    def test_a_preview_moves_nothing(self):
        self.put("kapowarr/" + ISSUE)
        inbox.sweep(False)
        self.assertEqual((self.tree(self.comics), len(self.tree(self.d))), ([], 1))

    def test_a_folder_already_there_is_used_however_its_spelled(self):
        (self.comics / "Spider Man (2018)").mkdir()
        self.put("Spider-Man (2018) #004.cbz")
        inbox.sweep(True)
        self.assertEqual(self.tree(self.comics), ["Spider Man (2018)/Spider-Man (2018) #004.cbz"])

    def test_the_same_series_of_another_year_isnt_its_folder(self):
        (self.comics / "Batman (1940)").mkdir()
        self.put("Batman (2016) #001.cbz")
        inbox.sweep(True)
        self.assertEqual(self.tree(self.comics), ["Batman (2016)/Batman (2016) #001.cbz"])

    def test_manga_goes_with_the_manga(self):
        (self.comics / "manga").mkdir()
        self.put("Berserk v01 (2003).cbz", info="<Manga>YesAndRightToLeft</Manga>")
        inbox.sweep(True)
        self.assertEqual(self.tree(self.comics), ["manga/Berserk/Berserk v01 (2003).cbz"])

    def test_never_over_another_and_the_same_one_twice_is_let_go(self):
        self.put("Batman (2016) #001.cbz", b"mine")
        inbox.sweep(True)
        first = (self.comics / "Batman (2016)" / "Batman (2016) #001.cbz").read_bytes()
        other = self.put("Batman (2016) #001.cbz", b"another scan")
        inbox.sweep(True)
        self.assertEqual((self.comics / "Batman (2016)" / other.name).read_bytes(), first)
        self.assertTrue(other.exists(), "a different one stays where it was")
        self.assertIn("different", json.loads(self.needs.read_text())[0]["why"])
        other.write_bytes(first)
        self.age(other, 900)
        inbox.sweep(True)
        self.assertEqual(self.trashed, [str(other)])

    def test_undo_puts_each_back_and_the_sweep_leaves_it(self):
        self.put("kapowarr/" + ISSUE)
        self.put("kapowarr/" + NEXT)
        inbox.sweep(True)
        inbox.undo(self.filed()[0]["id"])
        self.assertEqual(self.tree(self.kapowarr), [ISSUE, NEXT])
        self.assertEqual(list(self.comics.iterdir()), [])
        inbox.sweep(True)
        self.assertEqual(self.tree(self.comics), [])

    def test_undo_moves_only_from_comics_into_an_inbox(self):
        inside = self.comics / "A.cbz"
        inside.write_bytes(b"x")
        song = self.lib["music"] / "song.mp3"
        song.write_bytes(b"x")
        for n, moved in enumerate(([str(self.d / "song.mp3"), str(song)], [str(self.tmp / "elsewhere.cbz"), str(inside)])):
            mc.note_filed({"id": "x%d" % n, "kind": "comics", "title": "T", "from": str(self.d / "T"), "files": [], "moved": [moved], "undo": True})
            with self.assertRaises(SystemExit):
                inbox.undo("x%d" % n)
        self.assertTrue(song.exists() and inside.exists())

    def test_with_the_comics_drive_away_a_comic_is_never_a_leftover(self):
        self.comics.rmdir()
        comic = self.put("Mix/Batman (2016) #001.cbz")
        notes = self.d / "Mix" / "notes.nfo"
        notes.write_text("x")
        self.age(notes)
        inbox.sweep(True)
        self.assertTrue(comic.exists())
        self.assertFalse(inbox.leftovers_only(self.d / "Mix"))
        self.assertEqual(self.trashed, [])

    def test_dropped_on_library(self):
        f = self.put("Desktop/Batman (2016) #001.cbz")
        inbox.organize("auto", [str(f)], apply=True)
        self.assertEqual(self.tree(self.comics), ["Batman (2016)/Batman (2016) #001.cbz"])


if __name__ == "__main__":
    unittest.main()
