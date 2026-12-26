"""Books, audiobooks and podcasts: Calibre, genres, whole audiobooks."""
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


class FakeShelf:
    """Audiobookshelf 2.38's podcast API as read from a running copy (Dec 3, 2026), and its own check's rules,
    proven there: it looks only for episodes dated after the newest it holds, takes at most 3 a check, and turns
    auto-download off after 24 failed checks in a row. Episodes come newest first, as the feed lists them."""

    def __init__(self):
        self.feed, self.held, self.queue, self.down, self.broken = [], [], [], False, set()
        self.auto, self.keep, self.added = True, 0, (time.time() - 30 * 86400) * 1000
        self.asked, self.patched = [], []

    def ep(self, n, at=None):
        e = {"title": "Episode %d" % n, "guid": "g%d" % n, "enclosure": {"url": "http://feed/%d.mp3" % n}, "publishedAt": at and at * 1000}
        self.feed.insert(0, e)
        return e

    def check(self):
        """Audiobookshelf's own hourly check."""
        if self.down:
            return
        newest = max([e["publishedAt"] or 0 for e in self.held] or [0])
        have = {k for e in self.held for k in (e["guid"], e["enclosure"]["url"])}
        new = [e for e in self.feed if (e["publishedAt"] or 0) > newest and e["guid"] not in have][:3]
        self.got(new)

    def got(self, eps):
        for e in eps:
            if e["guid"] not in self.broken and e not in self.held:
                self.held.append(e)

    def __call__(self, method, url, body=None, headers=None, **kw):
        assert headers == {"Authorization": "Bearer abs-key"}, headers
        path = url.split("http://abs:13378", 1)[1]
        if path == "/api/libraries":
            return {"libraries": [{"id": "L", "mediaType": "podcast"}, {"id": "B", "mediaType": "book"}]}
        if path.startswith("/api/libraries/L/items"):
            return {"results": [{"id": "P"}]}
        if path == "/api/items/P?expanded=1":
            return {"id": "P", "addedAt": self.added, "media": {"metadata": {"title": "Daily", "feedUrl": "http://feed/rss"},
                    "autoDownloadEpisodes": self.auto, "maxEpisodesToKeep": self.keep, "episodes": list(self.held)}}
        if path == "/api/podcasts/feed":
            if self.down:
                raise RuntimeError("HTTP 500")
            return {"podcast": {"episodes": list(self.feed)}}
        if path == "/api/podcasts/P/downloads":
            return {"downloads": [{"url": e["enclosure"]["url"], "guid": e["guid"]} for e in self.queue]}
        if path == "/api/podcasts/P/download-episodes":
            self.asked.append([e["title"] for e in body])
            self.got(body)
            return "OK"
        if path == "/api/items/P/media":
            self.patched.append(body)
            self.auto = body.get("autoDownloadEpisodes", self.auto)
            return {}
        raise AssertionError("not Audiobookshelf's: %s %s" % (method, path))


class Podcasts(Base):
    """Podcasts keep getting their new episodes untouched (left alone, they drift and
    stall)."""

    def setUp(self):
        super().setUp()
        import podcasts
        self.p = podcasts
        os.environ["AUDIOBOOKSHELF_API_KEY"] = "abs-key"
        mc.mo.config.CFG.setdefault("servers", {})["audiobookshelf"] = {"url": "http://abs:13378", "kinds": ["audiobooks"]}
        self.abs = FakeShelf()
        self.http_mock.side_effect = self.abs
        self.now = time.time()

    def tend(self, later=0):
        with mock.patch.object(self.p.time, "time", return_value=self.now + later):
            self.p.tend(apply=True)
        return self.results()[-1]

    def titles(self):
        return sorted(e["title"] for e in self.abs.held)

    def test_a_burst_of_more_than_three_all_comes(self):
        self.abs.ep(1, self.now - 7200); self.abs.check(); self.tend()
        for n in range(2, 7):
            self.abs.ep(n, self.now - 3600 + n)
        self.abs.check()  # Audiobookshelf takes the newest three, and never the other two
        self.abs.check()
        self.assertEqual(self.titles(), ["Episode 1", "Episode 4", "Episode 5", "Episode 6"])
        r = self.tend(60)
        self.assertEqual(r["fetched"], [{"title": "Daily", "episodes": ["Episode 3", "Episode 2"]}])
        self.assertEqual(len(self.titles()), 6)

    def test_back_dated_undated_and_failed_episodes_come(self):
        self.abs.ep(1, self.now - 7200); self.abs.check(); self.tend()
        self.abs.broken = {"g2"}
        self.abs.ep(2, self.now - 3000); self.abs.ep(3, self.now - 2000); self.abs.check()  # 2 fails, 3 lands
        self.abs.ep(4, self.now - 6 * 3600)  # dated before the newest held
        self.abs.ep(5)                        # no date
        self.abs.broken = set(); self.abs.check()
        self.assertEqual(self.titles(), ["Episode 1", "Episode 3"], "Audiobookshelf alone never gets 2, 4 or 5")
        self.tend(60)
        self.assertEqual(self.titles(), ["Episode %d" % n for n in range(1, 6)])

    def test_a_failed_download_is_asked_again_later_then_said(self):
        self.abs.ep(1, self.now - 7200); self.abs.check(); self.tend()
        self.abs.broken = {"g2"}; self.abs.ep(2, self.now - 60)
        self.tend(60)
        self.tend(120)  # asked a minute ago: not again yet
        self.assertEqual(self.abs.asked, [["Episode 2"]])
        self.tend(3700); self.tend(7400)
        self.assertEqual(len(self.abs.asked), 3)
        r = self.tend(11100)  # three tries: said, and asked again once a day
        self.assertEqual(r["behind"], [{"title": "Daily", "why": "1 episode won't download"}])
        self.assertEqual(len(self.abs.asked), 3)
        self.abs.broken = set()
        self.tend(11100 + 86400)
        self.assertEqual(self.titles(), ["Episode 1", "Episode 2"])
        self.assertEqual(self.tend(11100 + 86500)["behind"], [])

    def test_what_was_removed_or_came_before_isnt_brought_back(self):
        self.abs.ep(1, self.now - 40 * 86400)  # before the podcast was added
        self.abs.ep(2, self.now - 20 * 86400)  # before Library's first look, past its two weeks
        self.abs.ep(3, self.now - 3 * 86400)   # a gap in the two weeks before: filled
        self.abs.ep(4, self.now - 3600); self.abs.got([self.abs.feed[0]])
        self.tend()
        self.assertEqual(self.titles(), ["Episode 3", "Episode 4"])
        self.abs.held = [e for e in self.abs.held if e["guid"] != "g4"]  # someone removed it in Audiobookshelf
        self.assertEqual(self.tend(3600)["fetched"], [])
        self.assertEqual(self.titles(), ["Episode 3"])

    def test_the_newest_kept_only_where_the_podcast_keeps_a_few(self):
        self.abs.keep = 2
        for n in range(1, 5):
            self.abs.ep(n, self.now - 86400 + n)
        self.tend()
        self.assertEqual(self.titles(), ["Episode 3", "Episode 4"])

    def test_queued_isnt_asked_twice(self):
        self.tend()
        e = self.abs.ep(1, self.now - 60); self.abs.queue = [e]
        self.assertEqual(self.tend(60)["fetched"], [])

    def test_auto_download_turned_off_by_a_failing_feed_goes_back_on(self):
        self.tend()
        self.abs.down = True
        self.assertEqual(self.tend(1800)["behind"], [])  # not said for a short while
        self.abs.auto = False  # Audiobookshelf, after 24 failed checks
        r = self.tend(7 * 3600)
        self.assertEqual(self.abs.patched, [{"autoDownloadEpisodes": True}])
        self.assertEqual(r["put_back"], ["Daily"])
        self.assertEqual(r["behind"], [{"title": "Daily", "why": "Feed not answering"}])
        self.abs.down = False
        self.assertEqual(self.tend(8 * 3600)["behind"], [])

    def test_turned_off_with_the_feed_answering_is_left_off(self):
        self.tend()
        self.abs.auto = False  # the person did
        self.tend(1800); self.tend(3600)
        self.assertEqual(self.abs.patched, [])

    def test_status_changes_nothing(self):
        self.abs.ep(1, self.now - 60)
        self.p.tend(apply=False)
        self.assertEqual((self.abs.asked, self.abs.patched), ([], []))
        self.assertFalse(mc.state_file("podcasts").exists())

    def test_without_audiobookshelf_it_says_so(self):
        del mc.mo.config.CFG["servers"]["audiobookshelf"]
        self.p.tend(apply=True)
        self.assertTrue(self.results()[-1]["skipped"])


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
