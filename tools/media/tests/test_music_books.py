"""Music taken for an audiobook: told apart before it's filed, and one filed so before put back as music."""
import json
import os
import shutil
import sys
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import inbox  # noqa: E402
import inbox_classify  # noqa: E402
import inbox_file  # noqa: E402
import inbox_needs  # noqa: E402
from media_testbase import Base, facts_info  # noqa: E402

BOX = "The Paper Lanterns - Harbour Lights (1991) [3CD Box Set] [EAC-FLAC]"


class ToldApart(Base):
    def kind(self, folder, names, tags=None, each=4200):
        d = self.tmp / "Downloads" / folder
        for n in names:
            self.touch(d / n, age=600)
        with mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="", audio=("mp3",), duration=each, tags=tags or {})):
            return list(inbox_classify.classify(d))

    def test_a_box_set_with_one_long_file_a_disc_is_music(self):
        discs = ["CD1.flac", "CD2.flac", "CD3.flac"]
        self.assertEqual(self.kind(BOX, discs), ["music"], "its name says how it was ripped")
        self.assertEqual(self.kind("Harbour Lights", discs), ["music"], "a book isn't kept lossless")
        self.assertEqual(self.kind("Harbour Lights 2", ["1.mp3", "2.mp3", "3.mp3"], {"genre": "Rock"}), ["music"], "its songs say rock")
        self.assertEqual(self.kind("audiobooks/" + BOX, discs), ["music"], "an audiobooks folder doesn't make an album a book")

    def test_books_are_still_books(self):
        parts = ["01.mp3", "02.mp3", "03.mp3"]
        self.assertEqual(self.kind("Moby Dick", parts), ["audiobooks"], "long parts, and nothing says music")
        self.assertEqual(self.kind("Moby Dick Box Set", parts), ["audiobooks"], "books come in box sets too")
        self.assertEqual(self.kind("Moby Dick 2", parts, {"genre": "Audiobook"}, each=300), ["audiobooks"])
        self.assertEqual(self.kind("Moby Dick (Unabridged) [FLAC]", ["01.flac", "02.flac"], each=300), ["audiobooks"], "it says so itself")
        self.assertEqual(self.kind("audiobooks/Moby Dick", parts, each=300), ["audiobooks"], "from the audiobooks category")
        self.assertEqual(self.kind("Moby Dick 3", ["Moby Dick.m4b"]), ["audiobooks"])

    def test_a_lossless_book_dropped_on_audiobooks_is_one(self):
        d = self.tmp / "Desktop" / "Moby Dick"
        for n in ("1.flac", "2.flac", "3.flac"):
            self.touch(d / n)
        mock.patch.object(mc, "ffprobe", return_value=facts_info(codec="", audio=("flac",), duration=4200)).start()
        asked = []
        mock.patch.object(inbox_file, "engine", side_effect=lambda k, p, a: (asked.append(k), (True, {"filed": []}))[1]).start()
        inbox.organize("audiobooks", [str(d)], apply=True)
        self.assertEqual(asked, ["audiobooks"])


class PutRight(Base):
    """A box set merged into one .m4b in Audiobooks, its discs in the Trash, as versions up to 0.76.7 left it."""

    def setUp(self):
        super().setUp()
        self.log, self.thrown = self.tmp / "media-filed.jsonl", self.tmp / "media-trash.jsonl"
        self.needs = self.tmp / "media-needs.json"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_FILED_LOG": str(self.log), "HOMELAB_MEDIA_RUN": "inbox-scan-2",
                                     "HOMELAB_MEDIA_TRASH_LOG": str(self.thrown), "HOMELAB_MEDIA_NEEDS": str(self.needs)}).start()
        self.src = self.tmp / "Downloads" / BOX
        self.src.parent.mkdir(exist_ok=True)
        self.book = self.lib["audiobooks"] / "Unknown Author" / BOX
        self.touch(self.book / (BOX + ".m4b"))
        self.touch(self.lib["audiobooks"] / "Herman Melville" / "Moby Dick" / "Moby Dick.m4b")
        lines = []
        for i in (1, 2, 3):
            at = self.touch(self.trash_dir / ("CD%d.flac" % i))
            lines.append({"run": "inbox-scan-1", "from": str(self.src / ("CD%d.flac" % i)), "to": str(at)})
        lines.append({"run": "inbox-scan-1", "from": str(self.tmp / "Downloads" / "Other" / "x.flac"), "to": str(self.trash_dir / "x.flac")})
        self.thrown.write_text("".join(json.dumps(l) + "\n" for l in lines))
        self.entry = {"id": "abc123def456", "run": "inbox-scan-1", "kind": "audiobooks", "title": BOX, "undo": True,
                      "from": str(self.src), "files": [str(self.book / (BOX + ".m4b"))]}
        self.log.write_text(json.dumps(self.entry) + "\n")
        mock.patch.object(mc, "trashed_from", side_effect=lambda src, at: Path(at).parent == self.trash_dir).start()

    def listed(self):
        inbox_needs.save({"failed": {}})
        return json.loads(self.needs.read_text())

    def test_needs_you_offers_music_and_never_a_real_book(self):
        got = self.listed()
        self.assertEqual([(n["path"], n["kind"], n.get("tomusic")) for n in got], [(str(self.book), "audiobooks", True)])
        self.assertEqual(got[0]["why"], inbox_needs.MUSIC_BOOK)

    def test_moved_to_music_from_the_songs_as_they_came(self):
        given = []

        def engine(kind, paths, apply):
            given.append((kind, sorted(p.name for p in Path(paths[0]).iterdir())))
            out = []
            for f in sorted(Path(paths[0]).iterdir()):
                dest = self.lib["music"] / "The Paper Lanterns" / "Harbour Lights" / f.name
                dest.parent.mkdir(parents=True, exist_ok=True)
                shutil.move(str(f), str(dest))
                out.append(str(dest))
            return True, {"songs_filed": out}
        mock.patch.object(inbox_file, "engine", side_effect=engine).start()
        inbox_needs.to_music(str(self.book))
        self.assertEqual(given, [("music", ["CD1.flac", "CD2.flac", "CD3.flac"])], "each disc, and nothing of another download")
        self.assertFalse(self.book.exists())
        self.assertIn(str(self.book), self.trashed, "the long file made of them is in the Trash, not deleted")
        self.assertTrue((self.lib["audiobooks"] / "Herman Melville" / "Moby Dick" / "Moby Dick.m4b").exists())
        self.assertEqual(json.loads(self.needs.read_text()), [])
        entries = [json.loads(l) for l in self.log.read_text().splitlines()]
        self.assertEqual([e.get("undone") for e in entries], [None, self.entry["id"], None])
        self.assertEqual((entries[-1]["kind"], entries[-1]["undo"]), ("music", True))

    def test_an_album_music_cant_place_waits_with_its_name_and_artist(self):
        mock.patch.object(inbox_file, "engine", return_value=(False, {"why": "Which album is it?"})).start()
        inbox_needs.to_music(str(self.book))
        self.assertFalse(self.book.exists())
        n, = json.loads(self.needs.read_text())
        self.assertEqual((n["path"], n["kind"], n["artist"], n["album"], n["songs"]),
                         (str(self.src), "music", "The Paper Lanterns", "Harbour Lights", 3))

    def test_a_song_gone_from_the_trash_moves_nothing(self):
        (self.trash_dir / "CD2.flac").unlink()
        n, = self.listed()
        self.assertNotIn("tomusic", n)
        self.assertEqual(n["why"], inbox_needs.MUSIC_BOOK_GONE)
        with self.assertRaises(SystemExit):
            inbox_needs.to_music(str(self.book))
        self.assertTrue(self.book.exists())
        self.assertTrue((self.trash_dir / "CD1.flac").exists())

    def test_only_an_audiobook_that_reads_like_music_is_moved(self):
        with self.assertRaises(SystemExit):
            inbox_needs.to_music(str(self.lib["audiobooks"] / "Herman Melville" / "Moby Dick"))
        self.assertEqual(self.trashed, [])

    def test_trash_it_takes_the_long_file_away_and_nothing_else_of_the_library(self):
        moby = self.lib["audiobooks"] / "Herman Melville" / "Moby Dick"
        with self.assertRaises(SystemExit):
            inbox_needs.discard(str(moby))
        self.assertEqual(self.trashed, [], "a real book is never thrown away from here")
        inbox_needs.discard(str(self.book))
        self.assertEqual(self.trashed, [str(self.book)])
        self.assertEqual(json.loads(self.needs.read_text()), [])
        self.assertFalse(self.book.parent.exists(), "its empty author folder stayed")
        self.assertTrue(moby.exists())

    def test_leave_it_stops_asking(self):
        inbox_needs.leave(str(self.book))
        self.assertEqual(json.loads(self.needs.read_text()), [])
        self.assertTrue(self.book.exists())

    def test_undo_of_a_merged_book_brings_its_parts_back(self):
        # It put the one merged file back, at 64k, and left the parts it came as in the Trash.
        entry = dict(self.entry, merged=[{"from": str(self.src / ("CD%d.flac" % i)), "to": str(self.trash_dir / ("CD%d.flac" % i))}
                                         for i in (1, 2, 3)])
        self.log.write_text(json.dumps(entry) + "\n")
        inbox_needs.undo(entry["id"])
        self.assertEqual(sorted(p.name for p in self.src.iterdir()), ["CD1.flac", "CD2.flac", "CD3.flac"])
        self.assertFalse((self.book / (BOX + ".m4b")).exists())
        self.assertEqual([Path(t).suffix for t in self.trashed], [".m4b"])

    def test_a_crafted_record_brings_nothing_from_elsewhere(self):
        key = self.touch(self.home / ".ssh" / "id_ed25519")
        for line in ({"from": str(self.src / "CD1.flac"), "to": str(key)},
                     {"from": str(self.src / ".." / ".." / "evil.flac"), "to": str(self.trash_dir / "CD1.flac")}):
            self.assertEqual(inbox_needs.parts_of_entry(dict(self.entry, merged=[line])), [], line)
        self.assertEqual(inbox_needs.parts_of_entry(dict(self.entry, **{"from": str(self.home / "x")})), [])
