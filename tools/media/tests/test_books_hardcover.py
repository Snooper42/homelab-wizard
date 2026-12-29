"""Books looked up without Calibre's hidden browser: the sources it is told to use, and the series and cover from Hardcover."""
import io
import json
import os
import sys
import unittest
import urllib.error
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import books_calibre  # noqa: E402
import books_covers  # noqa: E402
import books_hardcover as bh  # noqa: E402
from media_testbase import Base  # noqa: E402

EMPIRE = {"title": "Mistborn: The Final Empire", "author_names": ["Brandon Sanderson"], "alternative_titles": ["The Final Empire"],
          "featured_series": {"position": 1.0, "series": {"name": "The Mistborn Saga"}},
          "image": {"url": "https://assets.hardcover.app/edition/1/a.jpg"}}
OPF = '<?xml version="1.0"?><package><metadata><title>%s</title>%s</metadata></package>'


class Hardcover(Base):
    def setUp(self):
        super().setUp()
        for p in (mock.patch.dict(os.environ, {"HARDCOVER_API_KEY": "Bearer made-key"}), mock.patch.object(bh.time, "sleep"),
                  mock.patch.object(bh, "refused", []), mock.patch.object(bh, "missed", [0])):
            p.start()
            self.addCleanup(p.stop)
        self.docs, self.asked = [EMPIRE], []
        p = mock.patch.object(bh.urllib.request, "urlopen", side_effect=self.answer)
        p.start()
        self.addCleanup(p.stop)

    def answer(self, req, timeout=None):
        self.asked.append(req)
        if req.full_url != bh.URL:
            return io.BytesIO(b"a picture")
        return io.BytesIO(json.dumps({"data": {"search": {"results": {"hits": [{"document": d} for d in self.docs]}}}}).encode())

    def look(self, title="The Final Empire", authors="Brandon Sanderson", series="", opf=None):
        self.ran = []

        def run(cmd, timeout=None):
            self.ran.append(cmd)
            if opf is None:
                raise RuntimeError("No results found")
            return opf
        with mock.patch.object(books_calibre, "run", side_effect=run):
            return books_calibre.fetch_online("fetch", title, authors, series)

    def test_no_browser_is_ever_opened(self):
        self.look()
        allowed = [self.ran[0][i + 1] for i, a in enumerate(self.ran[0]) if a == "--allowed-plugin"]
        self.assertEqual(allowed, ["Google", "Open Library"])

    def test_the_series_comes_from_hardcover(self):
        got = self.look(opf=OPF % ("The Final Empire", ""))
        self.assertEqual((got["title"], got["series"], got["series_index"]), ("The Final Empire", "The Mistborn Saga", "1.0"))
        self.assertEqual(self.asked[0].get_header("Authorization"), "Bearer made-key")
        # Known to Hardcover alone, it still counts as found.
        self.assertEqual(self.look()["series"], "The Mistborn Saga")

    def test_a_title_that_is_only_a_number_is_found_by_its_place(self):
        book = lambda title, place, who="Anna Bell", **more: dict({"title": title, "author_names": [who],  # noqa: E731
                                                                   "featured_series": {"position": place, "series": {"name": "The River Saga"}}}, **more)
        self.docs = [book("Salt Road", 11.0), book("Low Tide", 12.0), book("Low Tide: A River Saga Novel", 12.0),
                     book("River Saga Box Set", 12.0), book("Twelve", 12.0, "Ben Ode"), book("All of It", 12.0, compilation=True)]
        got = self.look("River Saga 12", "Anna Bell", opf=OPF % ("Low Tide", "<publisher>Tor</publisher>"))
        self.assertEqual((got["title"], got["series"], got["series_index"], got["publisher"], got["named"]),
                         ("Low Tide", "The River Saga", "12.0", "Tor", "River Saga 12"))
        import argparse
        import books_plan
        shelf = [{"id": 1, "title": "River Saga 12", "authors": "Anna Bell", "tags": ["x"], "series_index": 1.0}]
        args = argparse.Namespace(no_online=False, keep_subtitles=False)
        plan = books_plan.plan_details(shelf, {"1": got}, args, set())[0]
        self.assertEqual({f: c[1] for f, c in plan[1].items()}, {"title": "Low Tide", "series": "The River Saga", "series_index": 12, "publisher": "Tor"})
        self.assertEqual(books_plan.plan_details([books_plan.with_changes(shelf[0], plan[1])], {"1": got}, args, set())[0], {})
        # Two different books at that place, or none: it keeps the title it has.
        self.docs.append(book("Another Tide", 12.0))
        self.assertNotIn("named", self.look("River Saga 12", "Anna Bell", opf=OPF % ("Something Else", "")))
        self.docs = [book("Catch-22", 1.0, "Joseph Heller")]
        self.assertNotIn("named", self.look("Catch 22", "Joseph Heller", opf=OPF % ("Catch-22", "")))

    def test_what_was_looked_up_by_the_wrong_name_is_asked_again_once(self):
        import argparse
        import books_plan
        cache = self.tmp / "cache.json"
        cache.write_text(json.dumps({"1": None, "2": {"title": "Night Ferry"}, "3": None}))
        shelf = [{"id": 1, "title": "River Saga 05 - The Salt Road", "authors": "Anna Bell"}, {"id": 2, "title": "Night Ferry", "authors": "Anna Bell"},
                 {"id": 3, "title": "River Saga 12", "authors": "Anna Bell"}]
        args = argparse.Namespace(refetch=False, calibre_dir=None, workers=1)
        for want in (["River Saga 12", "The Salt Road"], []):
            with mock.patch.object(books_plan, "find_bin", return_value="fetch"), mock.patch.object(books_plan, "fetch_online", return_value=None) as fetch:
                books_plan.online_lookups(args, shelf, cache)
            self.assertEqual(sorted(c.args[1] for c in fetch.call_args_list), want)

    def test_a_book_that_has_its_series_is_not_asked_for(self):
        self.look(series="Mistborn", opf=OPF % ("The Final Empire", ""))
        self.look(opf=OPF % ("The Final Empire", '<meta name="calibre:series" content="Mistborn"/>'))
        self.assertEqual(self.asked, [])

    def test_never_the_nearest_book(self):
        self.docs = [dict(EMPIRE, author_names=["Someone Else"]), dict(EMPIRE, title="The Well of Ascension", alternative_titles=[])]
        self.assertIsNone(self.look())
        # Hardcover lists "Dune" among God Emperor of Dune's other titles, and sets that hold a book.
        self.docs = [dict(EMPIRE, title="God Emperor of Dune", alternative_titles=["The Final Empire"]),
                     dict(EMPIRE, title="The Final Empire, The Well of Ascension, 2 Books Collection Set"), dict(EMPIRE, compilation=True),
                     dict(EMPIRE, title="The Final Empire: история")]
        self.assertIsNone(self.look())
        self.docs = [dict(EMPIRE, featured_series={"position": 9, "series": {"name": "Another"}}), dict(EMPIRE, title="The Final Empire")]
        self.assertEqual(self.look()["series"], "The Mistborn Saga")  # the title itself before one like it
        self.docs = [EMPIRE]
        self.assertIsNone(self.look(authors="Unknown"))
        self.docs = [dict(EMPIRE, featured_series={"collection": True, "position": 3, "series": {"name": "Best of 2006"}})]
        self.assertIsNone(self.look())

    def test_its_title_alone_finds_what_its_author_hides(self):
        def answer(req, timeout=None):
            q = json.loads(req.data)["variables"]["q"]
            self.docs = [dict(EMPIRE, title="Dune: An interview", featured_series=None)] if "Sanderson" in q else [dict(EMPIRE, title="Dune")]
            return self.answer(req)
        with mock.patch.object(bh.urllib.request, "urlopen", side_effect=answer):
            self.assertEqual(self.look("Dune")["series"], "The Mistborn Saga")

    def test_a_refused_key_is_asked_with_once(self):
        with mock.patch.object(bh.urllib.request, "urlopen", side_effect=urllib.error.HTTPError(bh.URL, 401, "no", {}, None)) as http:
            self.assertIsNone(self.look())
            self.assertIsNone(self.look())
        self.assertEqual(http.call_count, 1)

    def test_too_many_questions_waits_and_asks_once_more(self):
        busy = urllib.error.HTTPError(bh.URL, 429, "slow down", {}, None)
        with mock.patch.object(bh.urllib.request, "urlopen", side_effect=[busy] + [self.answer(bh.urllib.request.Request(bh.URL)) for _ in "12"]):
            self.assertEqual(self.look()["series"], "The Mistborn Saga")
        with mock.patch.object(bh.urllib.request, "urlopen", side_effect=busy) as http:
            self.assertIsNone(self.look())
        self.assertEqual(http.call_count, 2)

    def test_one_that_never_answers_is_not_waited_for_again(self):
        for gone in (TimeoutError("timed out"), urllib.error.URLError("no route"), urllib.error.HTTPError(bh.URL, 502, "down", {}, None)):
            bh.refused.clear()
            bh.missed[0] = 0
            with mock.patch.object(bh.urllib.request, "urlopen", side_effect=gone) as http:
                for _ in range(20):
                    self.assertIsNone(self.look())
            self.assertEqual(http.call_count, 2, gone)

    def test_one_missed_answer_does_not_end_it(self):
        first = [TimeoutError("timed out")]

        def answer(req, timeout=None):
            if first:
                raise first.pop()
            return self.answer(req)
        with mock.patch.object(bh.urllib.request, "urlopen", side_effect=answer):
            self.assertEqual(self.look()["series"], "The Mistborn Saga")
        self.assertEqual((bh.refused, bh.missed), ([], [0]))

    def test_without_a_key_nothing_is_asked(self):
        for none in ("", "__REPLACE_ME__"):
            with mock.patch.dict(os.environ, {"HARDCOVER_API_KEY": none}):
                self.assertIsNone(self.look())
        self.assertEqual(self.asked, [])

    def test_a_cover_comes_from_hardcover_when_the_others_have_none(self):
        import argparse
        covers = self.tmp / "covers"
        (covers / "new").mkdir(parents=True)
        book = {"id": 7, "title": "The Final Empire", "authors": "Brandon Sanderson", "cover": self.touch(self.tmp / "old.jpg"), "identifiers": {}}
        with mock.patch.object(books_covers, "find_bin", return_value="fetch"), \
                mock.patch.object(books_covers.subprocess, "run") as run, \
                mock.patch.object(books_covers, "cover_problems", side_effect=lambda p: [] if "new" in str(p) else ["blank"]):
            swaps, none = books_covers.propose_covers(argparse.Namespace(calibre_dir=None, workers=1, covers_for=""), [book], covers, set(), {})
        self.assertTrue(all("--allowed-plugin" in c.args[0] for c in run.call_args_list) and run.call_args_list)
        self.assertEqual((len(swaps), none), (1, []))
        self.assertEqual(next((covers / "new").iterdir()).read_bytes(), b"a picture")
        # Only from Hardcover's own pictures.
        self.assertFalse(bh.cover({"image": {"url": "http://elsewhere.test/a.jpg"}}, str(covers / "x")))

    def test_a_cover_with_none_better_is_not_looked_for_at_every_review(self):
        import argparse
        import time
        covers, came = self.tmp / "covers", [True]
        books = [{"id": i, "title": t, "authors": "Ann Bell", "cover": self.touch(self.tmp / ("%d.jpg" % i)), "identifiers": {}} for i, t in enumerate(["Low Water", "Deep"])]

        def fetch(cmd, **_):
            if came[0]:
                Path(cmd[cmd.index("--cover") + 1]).write_bytes(b"small")

        def review(titles=None, wanted=""):
            with mock.patch.object(books_covers, "find_bin", return_value="fetch"), mock.patch.object(bh, "cover"), \
                    mock.patch.object(books_covers.subprocess, "run", side_effect=fetch) as run, \
                    mock.patch.object(books_covers, "cover_problems", return_value=["blank"]):
                swaps, none = books_covers.propose_covers(argparse.Namespace(calibre_dir=None, workers=1, covers_for=wanted), books, covers, set(), titles or {})
            self.assertEqual((swaps, len(none)), ([], 2), "still said to have none better")
            return run.call_count
        came[0] = False
        self.assertEqual((review(), review()), (2, 2), "offline says nothing of a book")
        came[0] = True
        self.assertEqual((review(), review()), (2, 0))
        self.assertEqual(review({1: "Deep Water"}), 1, "under another title it is looked for")
        books[0]["cover"] = self.touch(self.tmp / "other.jpg", 500)
        books[1]["title"] = "Deep Water"
        self.assertEqual((review(), review()), (1, 0), "another picture is another question")
        with mock.patch.object(books_covers.time, "time", return_value=time.time() + 31 * 86400):
            self.assertEqual(review(), 2)


if __name__ == "__main__":
    unittest.main()
