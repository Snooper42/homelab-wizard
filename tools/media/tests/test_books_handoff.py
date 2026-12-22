"""New books handed to Calibre-Web Automated: the download is kept until the book is in the library, and Undo."""
import json
import os
import sqlite3
import sys
import time
import unittest
import zipfile
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import books_handoff as bh  # noqa: E402
import books_organizer  # noqa: E402
import inbox  # noqa: E402
import media_common as mc  # noqa: E402
from media_testbase import Base  # noqa: E402


class Handoff(Base):
    def setUp(self):
        super().setUp()
        self.into, self.gave_up = self.tmp / "ingest", self.tmp / "cwa" / "failed"
        self.into.mkdir()
        self.gave_up.mkdir(parents=True)
        self.settings["books"].update(ingest=str(self.into), ingest_failed=str(self.gave_up))
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))
        self.log, self.needs = self.tmp / "filed.jsonl", self.tmp / "needs.json"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_FILED_LOG": str(self.log), "HOMELAB_MEDIA_RUN": "r",
                                     "HOMELAB_MEDIA_NEEDS": str(self.needs)}).start()
        mock.patch.object(mc.mo, "docker_ok", return_value=False).start()
        mock.patch.object(bh, "find_bin", return_value=None).start()
        self.calls = []

        def run(cmd, **kw):
            self.calls.append(cmd)
            return mock.Mock(returncode=0, stdout="", stderr="")
        mock.patch.object(mc, "run", side_effect=run).start()
        mock.patch.object(books_organizer, "find_bin", return_value="calibredb").start()
        self.addCleanup(mock.patch.stopall)
        db = sqlite3.connect(self.lib["books"] / "metadata.db")
        db.executescript("CREATE TABLE books (id INTEGER PRIMARY KEY, title TEXT); CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT);"
                         "CREATE TABLE books_authors_link (book INTEGER, author INTEGER);")
        db.close()
        self.in_library("Emma", "Jane Austen")
        self.d = self.tmp / "Downloads"

    def in_library(self, title, author):
        db = sqlite3.connect(self.lib["books"] / "metadata.db")
        b = db.execute("INSERT INTO books (title) VALUES (?)", (title,)).lastrowid
        a = db.execute("INSERT INTO authors (name) VALUES (?)", (author,)).lastrowid
        db.execute("INSERT INTO books_authors_link VALUES (?, ?)", (b, a))
        db.commit()
        db.close()
        return b

    def epub(self, p, title="Dune", author="Frank Herbert"):
        p.parent.mkdir(parents=True, exist_ok=True)
        with zipfile.ZipFile(p, "w") as z:
            z.writestr("META-INF/container.xml", '<?xml version="1.0"?><container xmlns="urn:x"><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>')
            z.writestr("c.opf", '<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" xmlns:dc="http://purl.org/dc/elements/1.1/">'
                       "<metadata><dc:title>%s</dc:title><dc:creator>%s</dc:creator></metadata></package>" % (title, author))
        old = time.time() - 7200
        os.utime(p, (old, old))
        if p.parent != self.tmp:
            os.utime(p.parent, (old, old))  # a folder just made is still settling
        return p

    def handed(self):
        return sorted(p.name for p in (self.into / bh.FOLDER).glob("*")) if (self.into / bh.FOLDER).is_dir() else []

    def takes(self, title="Dune", author="Frank Herbert", add=True):
        """Calibre-Web takes what is in its folder, and adds it."""
        for p in (self.into / bh.FOLDER).glob("*"):
            p.unlink()
        return self.in_library(title, author) if add else None

    def entries(self):
        return [json.loads(x) for x in self.log.read_text().splitlines()] if self.log.exists() else []

    def test_the_download_stays_until_the_book_is_in_the_library(self):
        b = self.epub(self.d / "dune.epub")
        whole = b.read_bytes()
        inbox.sweep(apply=False)
        self.assertEqual(self.handed(), [], "a preview hands nothing over")
        inbox.sweep(apply=True)
        self.assertEqual(self.handed(), ["dune.epub"])
        self.assertEqual((self.into / bh.FOLDER / "dune.epub").read_bytes(), whole)
        inbox.sweep(apply=True)  # Calibre-Web is off
        self.assertEqual(self.handed(), ["dune.epub"], "handed over once")
        self.assertTrue(b.exists())
        self.assertEqual((self.trashed, self.entries()), ([], []))
        self.takes()
        inbox.sweep(apply=True)
        self.assertEqual(self.trashed, [str(b)])
        e = self.entries()[0]
        self.assertEqual((e["title"], e["kind"], e["undo"], e["from"]), ("Dune", "books", True, str(b)))
        self.assertEqual(self.calls, [], "Calibre's own tools aren't used, and nothing is paused")

    def test_a_book_that_waits_long_is_said(self):
        self.epub(self.d / "dune.epub")
        inbox.sweep(apply=True)
        self.assertEqual(json.loads(self.needs.read_text()), [], "just handed over: nothing to say")
        with mock.patch.object(bh, "PATIENCE", -1):
            inbox.sweep(apply=True)
        self.assertEqual([n["why"] for n in json.loads(self.needs.read_text())], [bh.WAITING])

    def test_what_calibre_web_cant_add_is_kept_and_said_once(self):
        b = self.epub(self.d / "dune.epub")
        inbox.sweep(apply=True)
        (self.gave_up / "20261222_dune.epub").write_text("x")
        self.takes(add=False)
        inbox.sweep(apply=True)
        inbox.sweep(apply=True)
        self.assertTrue(b.exists())
        self.assertEqual((self.trashed, self.handed()), ([], []), "not tried again until it changes")
        self.assertEqual([n["why"] for n in json.loads(self.needs.read_text())], [bh.FAILED])

    def test_taken_but_not_in_the_library_is_not_done(self):
        b = self.epub(self.d / "dune.epub")
        inbox.sweep(apply=True)
        self.takes(add=False)
        inbox.sweep(apply=True)  # the library may take a moment to list it
        self.assertTrue(b.exists())
        self.assertEqual(json.loads(self.needs.read_text()), [])
        with mock.patch.object(bh, "SETTLE", -1):
            inbox.sweep(apply=True)
        self.assertTrue(b.exists())
        self.assertEqual([n["why"] for n in json.loads(self.needs.read_text())], [bh.UNSEEN])

    def test_one_the_library_has_is_not_handed_over(self):
        b = self.epub(self.d / "emma.epub", "Emma", "Jane Austen")
        other = self.epub(self.d / "emma2.epub", "Emma", "Someone Else")
        inbox.sweep(apply=True)
        self.assertEqual(self.trashed, [str(b)])
        self.assertEqual(self.handed(), ["emma2.epub"])
        self.assertTrue(other.exists())

    def test_two_of_one_name_never_meet(self):
        self.epub(self.d / "a" / "book.epub", "One", "A")
        self.epub(self.d / "b" / "book.epub", "Two", "B")
        inbox.sweep(apply=True)
        self.assertEqual(len(self.handed()), 2)

    def test_a_copy_that_isnt_whole_is_never_handed_over(self):
        b = self.epub(self.d / "dune.epub")
        with mock.patch.object(bh.shutil, "copyfile", side_effect=lambda a, c: Path(c).write_bytes(b"half")):
            inbox.sweep(apply=True)
        self.assertTrue(b.exists())
        self.assertTrue(all(n.endswith(bh.UPLOADING) for n in self.handed()))

    def test_undo_puts_the_download_back_then_takes_the_book_out(self):
        b = self.epub(self.d / "dune.epub")
        whole = b.read_bytes()
        inbox.sweep(apply=True)
        n = self.takes()
        inbox.sweep(apply=True)
        with mock.patch.object(mc, "trashed_from", return_value=True):
            inbox.undo(self.entries()[0]["id"])
        self.assertEqual(b.read_bytes(), whole)
        self.assertEqual(self.calls, [["calibredb", "remove", "--library-path", str(self.lib["books"]), str(n)]])
        self.assertEqual(self.entries()[-1]["undone"], self.entries()[0]["id"])
        inbox.sweep(apply=True)
        self.assertEqual(self.handed(), [], "left where Undo put it")

    def test_undo_touches_nothing_when_a_copy_would_be_lost(self):
        self.epub(self.d / "dune.epub")
        inbox.sweep(apply=True)
        self.takes()
        inbox.sweep(apply=True)
        for p in self.trash_dir.iterdir():
            p.unlink()  # the Trash was emptied
        with mock.patch.object(mc, "trashed_from", return_value=True), self.assertRaises(SystemExit):
            inbox.undo(self.entries()[0]["id"])
        self.assertEqual(self.calls, [])

    def test_undo_never_removes_another_book(self):
        b = self.epub(self.d / "dune.epub")
        inbox.sweep(apply=True)
        n = self.takes()
        inbox.sweep(apply=True)
        db = sqlite3.connect(self.lib["books"] / "metadata.db")
        db.execute("UPDATE books SET title = 'Another' WHERE id = ?", (n,))
        db.commit()
        db.close()
        with mock.patch.object(mc, "trashed_from", return_value=True), self.assertRaises(SystemExit):
            inbox.undo(self.entries()[0]["id"])
        self.assertEqual(self.calls, [])
        self.assertFalse(b.exists())

    def test_one_from_a_zip(self):
        b = self.epub(self.tmp / "dune.epub")
        z = self.d / "Dune.zip"
        with zipfile.ZipFile(z, "w") as f:
            f.write(b, "dune.epub")
        old = time.time() - 7200
        os.utime(z, (old, old))
        inbox.sweep(apply=True)
        inbox.sweep(apply=True)
        self.assertEqual(self.handed(), ["dune.epub"], "unpacked again each time, handed over once")
        self.assertTrue(z.exists())
        self.takes()
        inbox.sweep(apply=True)
        self.assertFalse(z.exists())
        self.assertIn(str(z), self.trashed)
        self.assertEqual(self.entries()[0]["from"], str(self.d / "dune.epub"))

    def test_one_dropped_from_elsewhere_is_finished_by_the_sweep(self):
        b = self.epub(self.tmp / "Desktop" / "dune.epub")
        inbox.organize("books", [str(b)], apply=True)
        self.assertEqual((self.handed(), b.exists()), (["dune.epub"], True))
        self.takes()
        inbox.sweep(apply=True)
        self.assertFalse(b.exists())
        self.assertEqual((self.entries()[0]["title"], self.entries()[0]["undo"]), ("Dune", False))


if __name__ == "__main__":
    unittest.main()
