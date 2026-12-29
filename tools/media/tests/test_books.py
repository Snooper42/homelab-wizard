"""Books and audiobooks: Calibre, genres, whole audiobooks."""
import json
import os
import sqlite3
import sys
import time
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402
import audiobook_organizer  # noqa: E402
import books_tidy  # noqa: E402
from media_testbase import Base, facts_info  # noqa: E402


class BooksRunWithLimits(Base):
    """The owner chose (Nov 12): the books engine, books_organizer.py, stays exactly as it is (vendored), and
    the jobs start it through books_run.py, which gives each tool it runs a time to finish in: sips on a
    cover, calibredb writing a book's metadata or cover. One that hangs on a crafted file can't hold Tidy Up."""

    def test_each_tool_the_books_engine_runs_has_a_time_limit(self):
        import books_organizer as bo
        import books_run
        import subprocess
        before = subprocess.run
        seen = []

        def fake(cmd, *a, **k):
            seen.append((Path(str(cmd[0])).name, k.get("timeout")))
            return mock.Mock(returncode=0, stdout="", stderr="")
        with mock.patch.object(books_run, "_real_run", side_effect=fake), books_run.limits():
            cover = self.touch(self.tmp / "cover.jpg")
            with mock.patch.dict(sys.modules, {"PIL": None}), mock.patch.object(bo.shutil, "which", return_value="/usr/bin/sips"):
                bo.thumb_pixels(str(cover))
            covers = self.tmp / "covers"
            (covers / "applied").mkdir(parents=True)
            bo.set_covers([self.touch(covers / "7 - Dune.jpg")], "calibredb", str(self.lib["books"]), covers)
            bo.embed([7], "calibredb", str(self.lib["books"]))
        self.assertEqual(dict(seen).get("sips"), 60)
        self.assertEqual([t for n, t in seen if n == "calibredb"], [3600, 3600])
        self.assertIs(bo.subprocess.run, before, "the limits end with the job's own run")

    def test_a_limit_the_engine_set_itself_is_kept(self):
        import books_run
        got = []
        with mock.patch.object(books_run, "_real_run", side_effect=lambda c, *a, **k: got.append(k.get("timeout"))), books_run.limits():
            import subprocess
            subprocess.run(["ebook-meta", "x"], timeout=60)
        self.assertEqual(got, [60])


class BookGenres(Base):
    def test_each_books_first_tag_from_calibre(self):
        db = self.lib["books"] / "metadata.db"
        con = sqlite3.connect(str(db))
        con.executescript("""
            CREATE TABLE books (id INTEGER PRIMARY KEY, title TEXT, path TEXT);
            CREATE TABLE tags (id INTEGER PRIMARY KEY, name TEXT);
            CREATE TABLE books_tags_link (id INTEGER PRIMARY KEY, book INTEGER, tag INTEGER);
            INSERT INTO books VALUES (1, 'Dune', 'Frank Herbert/Dune (1)'), (2, 'Emma', 'Jane Austen/Emma (2)'),
                (3, 'Untitled', 'Unknown/Untitled (3)'), (4, 'Foundation', 'Isaac Asimov/Foundation (4)');
            INSERT INTO tags VALUES (1, 'Science Fiction'), (2, 'Classics'), (3, 'Romance');
            INSERT INTO books_tags_link VALUES (1, 1, 1), (2, 2, 2), (3, 2, 3), (4, 4, 1);
        """)
        con.commit()
        con.close()
        before = db.read_bytes()
        mc.ui.events = True
        self.assertTrue(books_tidy.genre_counts())
        res = self.results()[-1]
        self.assertEqual(res["genres"], {"Science Fiction": 2, "Classics": 1})
        self.assertEqual((res["items"], res["unplaced"]), (4, 1))
        self.assertEqual(mc.load_state("genres-books"), {"Frank Herbert/Dune (1)": "Science Fiction", "Jane Austen/Emma (2)": "Classics",
                                                        "Unknown/Untitled (3)": "", "Isaac Asimov/Foundation (4)": "Science Fiction"})
        self.assertEqual(db.read_bytes(), before, "Calibre's database is only read")

    def test_not_a_calibre_library(self):
        with self.assertRaises(SystemExit):
            books_tidy.genre_counts()


class Audiobooks(Base):
    def test_merges_parts_into_one_m4b_with_chapters(self):
        src = self.tmp / "Downloads" / "Frank Herbert - Dune"
        parts = [self.touch(src / ("%02d.mp3" % i), size=1000) for i in range(1, 4)]
        self.touch(src / "cover.jpg")
        meta = {}

        def probe(p):
            if p.name == "book.m4b":
                return facts_info(codec="", audio=("aac",), duration=3 * 600, size=1500, chapters=3)
            return facts_info(codec="", audio=("mp3",), duration=600, size=1000, art=1,
                              tags={"artist": "Frank Herbert", "album": "Dune (Unabridged)", "title": "Dune"})

        def run(cmd, **kw):
            if Path(cmd[0]).name == "ffmpeg":
                meta["cmd"] = cmd
                meta["text"] = Path(cmd[cmd.index("-i", cmd.index("-i") + 1) + 1]).read_text()
                Path(cmd[-1]).write_bytes(b"m" * 1500)
            return mock.Mock(returncode=0, stdout="", stderr="")
        mock.patch.object(mc, "ffprobe", side_effect=probe).start()
        mock.patch.object(mc, "run", side_effect=run).start()
        mock.patch.object(mc, "which", side_effect=lambda n, s=None: "/usr/bin/ffmpeg" if n == "ffmpeg" else None).start()
        audiobook_organizer.Audiobooks().file([src])
        final = self.lib["audiobooks"] / "Frank Herbert" / "Dune" / "Dune.m4b"
        self.assertTrue(final.exists())
        self.assertEqual(meta["text"].count("[CHAPTER]"), 3)
        self.assertIn("title=Chapter 2", meta["text"], "titles that repeat the book's name become Chapter N")
        cmd = meta["cmd"]
        self.assertIn("0:a", cmd, "only the audio from the parts: their embedded covers are dropped")
        self.assertIn("attached_pic", cmd, "one cover for the book")
        self.assertEqual(cmd[cmd.index("-b:a") + 1], "64k")
        for p in parts:
            self.assertIn(str(p), self.trashed)

    def test_a_short_merge_keeps_the_parts(self):
        src = self.lib["audiobooks"] / "Author" / "Book"
        parts = [self.touch(src / ("%02d.mp3" % i)) for i in range(1, 3)]
        mock.patch.object(mc, "ffprobe", side_effect=lambda p: facts_info(
            codec="", audio=("mp3",), duration=100 if p.name == "book.m4b" else 600)).start()
        mock.patch.object(mc, "run", side_effect=lambda cmd, **k: (Path(cmd[-1]).write_bytes(b"x") if "-f" in cmd else None,
                                                                    mock.Mock(returncode=0, stdout="", stderr=""))[1]).start()
        mock.patch.object(mc, "which", side_effect=lambda n, s=None: "/usr/bin/ffmpeg" if n == "ffmpeg" else None).start()
        audiobook_organizer.Audiobooks().run()
        self.assertEqual(self.trashed, [])
        for p in parts:
            self.assertTrue(p.exists())
        self.assertIn(str(src), mc.load_state("audiobooks")["failed"])

    def test_fragmented(self):
        self.touch(self.lib["audiobooks"] / "A" / "Split" / "CD1" / "01.mp3")
        self.touch(self.lib["audiobooks"] / "A" / "Split" / "CD2" / "01.mp3")
        self.touch(self.lib["audiobooks"] / "A" / "Whole" / "Whole.m4b")
        self.assertEqual(audiobook_organizer.fragmented(self.lib["audiobooks"]), [self.lib["audiobooks"] / "A" / "Split"])


class BooksIntoCalibre(Base):
    """Books said the folder "isn't a Calibre library (no metadata.db)": it holds each
    book as Calibre exports them (Author/Title/Title.epub, .azw3, metadata.opf, cover.jpg) with no
    library database. Make a Calibre library moves those aside on the same drive, adds each folder as
    one book (its formats together, its metadata.opf read), checks every one came in, and keeps the
    copy aside. It only looks until it's confirmed; what isn't a book's stays where it was."""

    def setUp(self):
        super().setUp()
        self.books = self.lib["books"]
        self.made = []
        for author, title in (("Ann Author", "First Book"), ("Ann Author", "Second Book"), ("Bob Writer", "Third Book")):
            d = self.books / author / title
            self.touch(d / (title + ".epub"))
            self.touch(d / "metadata.opf")
            self.touch(d / "cover.jpg")
        self.touch(self.books / "Bob Writer" / "Third Book" / "Third Book.azw3")
        self.touch(self.books / ".calnotes" / "notes.db")
        self.touch(self.books / "my_script.py")
        self.touch(self.books / "Read me.txt")
        self.touch(self.books / "Loose One.epub")
        self.touch(self.books / "_Kindle_Ready_Sync" / "system" / "collections.json")
        mock.patch.object(books_tidy.mo, "docker_ok", return_value=False).start()
        mock.patch("books_organizer.find_bin", return_value="calibredb").start()
        self.loses = 0  # books Calibre leaves out

        def run(cmd, timeout=None, check=False, env=None):
            cmd = [str(c) for c in cmd]
            lib = Path(cmd[cmd.index("--library-path") + 1])
            db = lib / "metadata.db"
            if cmd[1] == "add":
                src = Path(cmd[-1])
                assert "--recurse" in cmd and "--one-book-per-directory" in cmd, cmd
                dirs = sorted({p.parent for p in src.rglob("*") if p.suffix in (".epub", ".azw3")})
                dirs = dirs[:len(dirs) - self.loses]
                con = sqlite3.connect(str(db))
                con.execute("CREATE TABLE IF NOT EXISTS books (id INTEGER PRIMARY KEY, path TEXT)")
                for i, d in enumerate(dirs, 1):
                    path = "%s/%s (%d)" % (d.parent.name, d.name, i)
                    (lib / path).mkdir(parents=True)
                    con.execute("INSERT INTO books (path) VALUES (?)", (path,))
                    self.made.append(path)
                con.commit()
                con.close()
                return mock.Mock(returncode=0, stdout="Added book ids: %s" % ", ".join(str(i) for i in range(1, len(dirs) + 1)), stderr="")
            if cmd[1] == "list":
                con = sqlite3.connect(str(db))
                ids = [r[0] for r in con.execute("SELECT id FROM books")]
                con.close()
                return mock.Mock(returncode=0, stdout=json.dumps([{"id": i} for i in ids]), stderr="")
            raise AssertionError(cmd)
        self.run = mock.patch.object(mc, "run", side_effect=run).start()

    def build(self, yes):
        mc.mo.config.YES = yes
        try:
            books_tidy.build()
        finally:
            mc.mo.config.YES = False
        return self.results()[-1]

    def test_it_only_looks_until_asked(self):
        r = self.build(False)
        self.assertEqual((r["books"], r["applied"]), (3, False))
        self.assertFalse((self.books / "metadata.db").exists())
        self.assertTrue((self.books / "Ann Author" / "First Book" / "First Book.epub").exists())
        self.assertEqual(self.run.call_count, 0)

    def test_a_library_is_made_and_the_old_copy_kept(self):
        r = self.build(True)
        self.assertTrue(r["ok"] and r["applied"])
        self.assertEqual((r["books"], r["added"]), (3, 3))
        self.assertTrue((self.books / "metadata.db").is_file())
        aside = self.books.parent / (self.books.name + " (before Calibre)")
        self.assertEqual(r["aside"], str(aside))
        # Every book's folder, and Calibre's old notes, went aside whole; what isn't a book's stayed.
        self.assertTrue((aside / "Ann Author" / "Second Book" / "metadata.opf").exists())
        self.assertTrue((aside / "Bob Writer" / "Third Book" / "Third Book.azw3").exists())
        self.assertTrue((aside / ".calnotes" / "notes.db").exists())
        self.assertTrue((self.books / "my_script.py").exists())
        self.assertTrue((self.books / "Read me.txt").exists() and (self.books / "Loose One.epub").exists())
        self.assertTrue((self.books / "_Kindle_Ready_Sync" / "system" / "collections.json").exists())
        self.assertFalse((self.books / "Ann Author" / "First Book" / "First Book.epub").exists())
        self.assertEqual(len(self.made), 3)

    def test_one_left_out_is_said(self):
        self.loses = 1
        r = self.build(True)
        self.assertFalse(r["ok"])
        self.assertEqual((r["books"], r["added"]), (3, 2))
        self.assertIn("2 of 3 books came in", self.out.getvalue())
        self.assertTrue((self.books.parent / (self.books.name + " (before Calibre)") / "Bob Writer" / "Third Book").exists())

    def test_a_library_already_is_left_alone(self):
        sqlite3.connect(str(self.books / "metadata.db")).close()
        r = self.build(True)
        self.assertTrue(r["ok"] and r.get("already"))
        self.assertEqual(self.run.call_count, 0)
        self.assertTrue((self.books / "Ann Author" / "First Book" / "First Book.epub").exists())

    def test_an_earlier_try_left_aside_stops_it(self):
        (self.books.parent / (self.books.name + " (before Calibre)")).mkdir()
        with self.assertRaises(SystemExit):
            self.build(True)
        self.assertIn("from an earlier try", self.out.getvalue())
        self.assertTrue((self.books / "Ann Author" / "First Book" / "First Book.epub").exists())


class AudiobooksAlreadyWhole(Base):
    """Audiobooks' scan said 0 books, of 177 that are one
    .m4b each already (Author/Title/Title.m4b, as Audiobookshelf keeps them). The scan counts those as
    whole, so the screen can say there's nothing to merge rather than a bare 0."""

    def test_whole_books_are_counted(self):
        lib = self.lib["audiobooks"]
        for author, title in (("Ann Author", "One"), ("Ann Author", "Two"), ("Bob Writer", "Three")):
            self.touch(lib / author / title / (title + ".m4b"))
            self.touch(lib / author / title / "metadata.json")
        self.touch(lib / "Cat Reader" / "Split" / "01.mp3")
        self.touch(lib / "Cat Reader" / "Split" / "02.mp3")
        audiobook_organizer.Audiobooks().scan()
        r = self.results()[-1]
        self.assertEqual((r["books"], r["whole"]), (1, 3))


class OneApplyIsEnough(Base):
    """The owner, Dec 28: the list of fixes "will become smaller and smaller and eventually there'll be no more files
    left". Looked at again as Calibre has them after one apply, the books need nothing."""

    HEADS = ["River Saga", "the quiet coast", "GLASS HARBOR", "Low Water", "Stars_ North", "Catch-22", "Winter",
             "The Making Of Things", "Harbor (A Novel)", "Anna Bell - Night Trains"]
    TAILS = ["", ": A Novel", " A Memoir", ": A Brief History of the Long Coast", " (Kindle Edition)", " [Unabridged]",
             ": Low Tide", ": How the World Was Won: And Lost", " [07]: The Glass Harbor", ", Book 9 - Low Water",
             " (River Saga Series)", " #3: Deep: A Novel", " - An Edition [epub] (novel)", "_ A History Of Rain and Snow",
             " A Short Guide to Remove Distractions and Get Your Brain Back", " 05 - The Salt Road", " - 09 - Cold Harbor",
             " 12 - Low Tide", " 12", " Book Four of 'The River Saga'", ": Book Six of the River Saga", " (The River Saga, #4)"]

    def look(self, books, cache):
        import argparse
        import books_plan
        return books_plan.plan_details(books, cache, argparse.Namespace(no_online=False, keep_subtitles=False), set())[0]

    def test_a_second_look_finds_nothing(self):
        import books_plan
        import random
        r = random.Random(4)
        for _ in range(400):
            books, cache = [], {}
            for i in range(6):
                t = r.choice(self.HEADS) + r.choice(self.TAILS)
                books.append({"id": i, "title": t, "authors": r.choice(["Anna Bell", "Unknown", "Ben Ode & Cy Dee"]),
                              "tags": r.choice([[], ["Fiction & Literary"], ["Romance", "beach"]]), "series_index": 1.0,
                              "series": r.choice([None, "S"]), "publisher": r.choice([None, "unknown", "Tor"])})
                short = t.split(":")[0]
                cache[str(i)] = r.choice([None, {
                    "title": r.choice([t, t + ": A Novel", short + ": A Short Guide to X", short]),
                    "publisher": r.choice([None, "unknown", "Tor  Books", "libgen x"]),
                    "subjects": r.choice([[], ["Fiction"], ["History / Rome"]]),
                    "series": r.choice([None, "River Saga", "Winter Series"]), "series_index": r.choice([None, "3", "x"])}])
            plan = self.look(books, cache)
            after = [books_plan.with_changes(b, plan.get(b["id"], {})) for b in books]
            self.assertEqual(self.look(after, cache), {}, [b["title"] for b in books])

    def test_one_junk_publisher_is_never_swapped_for_another(self):
        book = {"id": 1, "title": "Low Water", "authors": "Anna Bell", "tags": ["x"], "publisher": "Unknown"}
        for found in ("unknown", "Z-Library", " "):
            self.assertEqual(self.look([book], {"1": {"title": "Low Water", "publisher": found}}), {})
        self.assertEqual(self.look([book], {"1": {"title": "Low Water", "publisher": "Tor"}})[1]["publisher"][:2],
                         ("Unknown", "Tor"))


class OneSeriesReadsAsOne(Base):
    """The owner's shelf, Dec 29: one series had its books named five ways ("Saga 05 - Name", "Name Book Four of 'Saga'",
    "Saga - 09 - Name", plain, and only "Saga 12")."""

    def look(self, titles, author="Anna Bell", **more):
        import argparse
        import books_plan
        books = [dict({"id": i, "title": t, "authors": author, "tags": ["x"], "series_index": 1.0}, **more) for i, t in enumerate(titles)]
        plan = books_plan.plan_details(books, {}, argparse.Namespace(no_online=False, keep_subtitles=False), set())[0]
        after = [books_plan.with_changes(b, plan.get(b["id"], {})) for b in books]
        return [(b["title"], b.get("series"), b["series_index"]) for b in after]

    def test_each_has_its_own_name_and_its_place(self):
        saga = "The River Saga"
        self.assertEqual(
            self.look(["River Saga 05 - The Salt Road", "The Glass Harbor Book Four of 'The River Saga'", "River Saga - 09 - Cold Harbor",
                       "Low Tide: Book Six of \u2018The River Saga\u2019", "Night Ferry (The River Saga, #2)", "River Saga 11 - The Long Bridge",
                       "Anna Bell - River Saga 07 - Dry Dock", "First Light (Book One of the River Saga)", "High Water"]),
            [("The Salt Road", saga, 5), ("The Glass Harbor", saga, 4), ("Cold Harbor", saga, 9), ("Low Tide", saga, 6),
             ("Night Ferry", saga, 2), ("The Long Bridge", saga, 11), ("Dry Dock", saga, 7), ("First Light", saga, 1),
             ("High Water", None, 1.0)])

    def test_a_number_that_is_the_title_stays(self):
        for t in ("Apollo 13 - The Long Way Home", "Fahrenheit 451", "Catch 22", "Ocean 11: A Heist", "1984", "Blade Runner 2049 - The Art",
                  "The Book of Two Rivers", "A Book in Seven Days", "Highway 61 (Live)"):
            title, series, _ = self.look([t])[0]
            self.assertIsNone(series, t)
            self.assertIn(title.split(":")[0].split(" - ")[0], t)
            self.assertTrue(title.startswith(t.split(":")[0].split(" - ")[0]), (t, title))

    def test_another_authors_series_proves_nothing(self):
        import argparse
        import books_plan
        books = [{"id": 1, "title": "Harbor 05 - Dawn", "authors": "Anna Bell", "tags": ["x"]},
                 {"id": 2, "title": "Harbor 12 - A Life", "authors": "Ben Ode", "tags": ["x"]}]
        plan = books_plan.plan_details(books, {}, argparse.Namespace(no_online=False, keep_subtitles=False), set())[0]
        self.assertEqual((plan[1]["title"][1], 2 in plan), ("Dawn", False))

    def test_a_place_someone_gave_is_kept(self):
        self.assertEqual(self.look(["River Saga 05 - The Salt Road"], series="River Saga"), [("The Salt Road", "River Saga", 5)])
        self.assertEqual(self.look(["River Saga 05 - The Salt Road"], series="River Saga", series_index=4.0), [("The Salt Road", "River Saga", 4.0)])


class TitlesKeepWhatTellsThemApart(Base):
    """The owner's books, Dec 24: "Star Wars_ The Thrawn Trilogy III_ The Last Command" gets its colons back, and is
    never cut to "Star Wars", as two of them would have been."""

    def plan(self, titles, online=None):
        import argparse
        import books_plan
        books = [{"id": i, "title": t, "authors": "Someone", "tags": [], "formats": []} for i, t in enumerate(titles)]
        args = argparse.Namespace(no_online=not online, keep_subtitles=False)
        plan = books_plan.plan_details(books, online or {}, args, set())[0]
        return [plan.get(b["id"], {}).get("title", ("", b["title"]))[1] for b in books]

    def test_colons_come_back(self):
        self.assertEqual(self.plan(["Star Wars_ The Thrawn Trilogy III_ The Last Command", "Thrawn_ Alliances (Star Wars)",
                                    "Thrawn_ Treason", "Snake_Case and _This_ Too"]),
                         ["Star Wars: The Thrawn Trilogy III: The Last Command", "Thrawn: Alliances (Star Wars)",
                          "Thrawn: Treason", "Snake_Case and _This_ Too"])

    def test_a_name_is_never_cut(self):
        for t in ("Star Wars: The Thrawn Trilogy II: Dark Force Rising", "The Lord of the Rings: The Return of the King",
                  "Dune: The Battle of Corrin", "Star Wars: A New Hope"):
            self.assertEqual(self.plan([t]), [t])

    def test_only_a_description_goes_and_not_from_a_series(self):
        self.assertEqual(self.plan(["Sapiens: A Brief History of Humankind"]), ["Sapiens"])
        both = ["Rome: A History of the City", "Rome: A History of the Empire"]
        self.assertEqual(self.plan(both), both)

    def test_a_numbered_series_is_not_the_title(self):
        """The owner's test run, Dec 26: "River Saga [07]: The Glass Harbor" was to be "River Saga [07]"."""
        import books_plan
        for title, want in {"River Saga [07]: The Glass Harbor": ("The Glass Harbor", "River Saga", 7),
                            "River Saga [07]_ The Glass Harbor": ("The Glass Harbor", "River Saga", 7),
                            "Mistborn, Book 2 - The Well of Ascension": ("The Well of Ascension", "Mistborn", 2),
                            "Discworld #13: Small Gods": ("Small Gods", "Discworld", 13)}.items():
            changes = books_plan.plan_book({"title": title, "authors": "Someone", "tags": []}, None, False)[0]
            self.assertEqual((changes["title"][1], changes["series"][1], changes["series_index"][1]), want, title)
        # Its own series, chosen before, stays; one alone keeps its number.
        kept = books_plan.plan_book({"title": "Discworld #13: Small Gods", "authors": "Someone", "tags": [], "series": "Gods"}, None, False)[0]
        self.assertNotIn("series", kept)
        for t in ("Fahrenheit 451: The Authorized Adaptation", "Catch-22: 50th Anniversary", "1984: Deluxe", "Blade Runner 2049: Interlinked", "The 48 Laws of Power"):
            changes = books_plan.plan_book({"title": t, "authors": "Someone", "tags": []}, None, False)[0]
            self.assertNotIn("series", changes, t)
            self.assertNotIn("title", changes, t)

    def test_the_author_is_not_in_the_title(self):
        import books_plan
        plan = lambda t, a: books_plan.plan_book({"title": t, "authors": a, "tags": []}, None, False)[0].get("title", ("", t))[1]  # noqa: E731
        self.assertEqual(plan("Maria Elana Lopez - Letters From the Quiet Coast", "Maria Elena L\u00f3pez"), "Letters from the Quiet Coast")
        # Someone else's name, or a title of its own before the dash, stays.
        for t in ("Alex Jordan - The Whole Story", "Harbor Lights - An Oral History"):
            self.assertEqual(plan(t, "Walter Isaacson"), t)
