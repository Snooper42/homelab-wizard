"""An album's own videos: filed with it, never looked up as films (the owner, Dec 31: three albums waited as films)."""
import json
import os
import shutil
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import media_common as mc  # noqa: E402
import inbox  # noqa: E402
import inbox_check  # noqa: E402
import inbox_file  # noqa: E402
from media_testbase import Base, facts_info  # noqa: E402

OLD = 600
NAME = "Celine Dion - The Colour Of My Love - 1993"


class AlbumVideos(Base):
    def setUp(self):
        super().setUp()
        self.d = self.tmp / "Downloads"
        self.log = self.tmp / "filed.jsonl"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_FILED_LOG": str(self.log)}).start()
        self.length = 240
        mock.patch.object(mc, "ffprobe", side_effect=lambda f: facts_info(duration=self.length) if Path(f).suffix == ".mkv"
                          else facts_info(codec="", audio=("flac",), duration=200)).start()
        self.doubt = mock.patch.object(inbox_check, "doubt", side_effect=lambda kind, paths: "Radarr finds no film Celine Dion" if kind == "movies" else "").start()
        self.calls = []
        mock.patch.object(inbox_file, "engine", side_effect=self.engine).start()
        self.album = self.lib["music"] / "Céline Dion" / "The Colour of My Love (1993)"

    def engine(self, kind, paths, apply, extra=()):
        self.calls.append(kind)
        out = []
        if kind == "music":
            self.album.mkdir(parents=True, exist_ok=True)
            for f in mc.walk_files(paths[0], mc.MUSIC_EXT):
                shutil.move(str(f), str(self.album / f.name))
                out.append(str(self.album / f.name))
        return True, {"filed": [str(self.album)], "songs_filed": out}

    def download(self, name=NAME, songs=3, video="bonus.mkv"):
        for i in range(songs):
            self.touch(self.d / name / ("%02d Song.flac" % (i + 1)), age=OLD)
        self.touch(self.d / name / video, age=OLD)
        return self.d / name

    def needs(self):
        return mc.load_state("inbox", {"failed": {}})["failed"]

    def test_an_album_with_a_music_video_is_filed_whole_and_nothing_is_asked(self):
        item = self.download()
        inbox.sweep(apply=True)
        self.assertEqual(self.calls, ["music"])
        self.assertNotIn("movies", [c[0][0] for c in self.doubt.call_args_list])
        self.assertTrue((self.album / "bonus.mkv").exists(), "beside its songs")
        self.assertFalse(item.exists())
        self.assertFalse(self.needs())

    def test_undo_puts_the_video_back_with_the_songs(self):
        item = self.download()
        inbox.sweep(apply=True)
        entry = json.loads(self.log.read_text().splitlines()[0])
        inbox.undo(entry["id"])
        self.assertEqual(sorted(p.name for p in item.iterdir()), ["01 Song.flac", "02 Song.flac", "03 Song.flac", "bonus.mkv"])

    def test_a_video_left_by_an_album_filed_before_joins_it(self):
        # What waited on the owner's Mac: the songs were filed, and the video left was looked up as a film.
        self.touch(self.album / "01 Song.m4a")
        item = self.download(songs=0)
        mc.save_state("inbox", {"rules": 2, "failed": {str(item): item.stat().st_mtime},
                                "why": {str(item): {"kind": "movies", "why": "Radarr finds no film Celine Dion."}}})
        inbox.sweep(apply=True)
        self.assertTrue((self.album / "bonus.mkv").exists())
        self.assertFalse(item.exists())
        self.assertFalse(self.needs())
        self.assertEqual(self.calls, [])

    def test_the_record_says_which_album_when_the_name_does_not(self):
        self.touch(self.album / "01 Song.m4a")
        item = self.download(name="stuff", songs=0)
        self.log.write_text(json.dumps({"id": "a", "kind": "music", "from": str(item), "files": [str(self.album / "01 Song.m4a")]}) + "\n")
        inbox.sweep(apply=True)
        self.assertTrue((self.album / "bonus.mkv").exists())

    def test_a_video_with_no_such_album_is_still_asked_about(self):
        item = self.download(songs=0)
        inbox.sweep(apply=True)
        self.assertTrue((item / "bonus.mkv").exists())
        self.assertIn(str(item), self.needs())

    def test_a_film_with_its_soundtrack_is_still_a_film(self):
        self.length = 6000
        self.download()
        inbox.sweep(apply=True)
        self.assertIn("movies", [c[0][0] for c in self.doubt.call_args_list])

    def test_a_video_that_cant_be_read_is_never_moved_as_an_albums(self):
        self.length = 0
        item = self.download()
        inbox.sweep(apply=True)
        self.assertTrue((item / "bonus.mkv").exists())

    def test_the_library_dropped_on_decides(self):
        item = self.download()
        inbox.organize("movies", [str(item)], True)
        self.assertEqual(self.calls, ["movies"])
        self.calls.clear()
        inbox.organize("music", [str(item)], True)
        self.assertEqual(self.calls, ["music"])
        self.assertTrue((self.album / "bonus.mkv").exists())


if __name__ == "__main__":
    unittest.main()
