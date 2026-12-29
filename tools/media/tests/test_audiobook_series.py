"""Audiobooks in their right series, against a stand-in Audiobookshelf whose finder answers in the shape its code gives
(server/providers/Audible.js: series as [{series, sequence}], the first the main one). The books are made up."""
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import audiobook_match as am  # noqa: E402
import audiobook_series as se  # noqa: E402
import audiobook_shelf as sh  # noqa: E402
import books_hardcover as bh  # noqa: E402
import media_common as mc  # noqa: E402
import test_audiobook_shelf as base  # noqa: E402

ANN = "Ann Harbor"


class SeriesTest(base.ShelfBase):
    def setUp(self):
        super().setUp()
        self.n, self.hc = 0, {}
        for p in (mock.patch.object(bh, "key", side_effect=lambda: "made-key" if self.hc else ""),
                  mock.patch.object(bh, "find", side_effect=lambda title, authors: self.hc.get(title))):
            p.start()
            self.addCleanup(p.stop)

    def book(self, title, now=(), audible=None, author=ANN, narrator="Nora Reed", asin=True, **more):
        """One on the shelf, and what Audible says of its series: None is no answer."""
        self.n += 1
        iid, code = "b%d" % self.n, "B%09d" % self.n if asin else None
        self.abs.add(iid, title, [author], (), [narrator], asin=code, series=now, **more)
        if audible is not None:
            self.abs.audible[code or title] = [{"title": title, "asin": code or "B0FOUND", "author": author, "narrator": narrator,
                                                "series": [{"series": n, "sequence": s} for n, s in audible] or None}]
        return iid

    def hard(self, title, name, place):
        self.hc[title] = {"title": title, "featured_series": {"position": place, "series": {"name": name}}}

    def now(self, iid):
        return [(n, s or "") for n, s in self.abs.books[iid]["series"]]

    def fix(self, run="r1"):
        res = self.apply("series", run=run)
        self.assertEqual(res["counts"]["series"], 0, "nothing is left to do after")
        return res["done"]

    def test_a_book_without_its_series_gets_it(self):
        a = self.book("Low Water", [("River Saga", "1")], [("River Saga", "1")])
        b = self.book("High Water", [], [("River Saga", "2")])
        alone = self.book("A Book Alone", [], [])
        self.assertEqual(self.look()["rows"]["series"], [{"id": b, "name": "High Water", "author": ANN, "was": "", "to": "River Saga #2"}])
        self.assertEqual([m for m, _ in self.abs.seen if m != "GET"], [], "a look writes nothing")
        self.assertEqual(self.fix(), 1)
        self.assertEqual((self.now(a), self.now(b), self.now(alone)), ([("River Saga", "1")], [("River Saga", "2")], []))

    def test_an_edition_a_genre_or_a_publisher_is_no_series(self):
        known = self.book("Low Water", [("Unabridged", "3")], [("Unabridged", "3"), ("River Saga", "1")])
        genre = self.book("Night Train", [("Thriller Series", "")], [])
        house = self.book("Old Roads", [("Quill Press", "7")], [], publisher="Quill Press")
        self.assertEqual(self.fix(), 3)
        self.assertEqual(self.now(known), [("River Saga", "1")])
        self.assertEqual((self.now(genre), self.now(house)), ([], []))

    def test_words_that_only_look_like_one(self):
        b = {"publisher": "Quill Press", "author": [ANN]}
        for name in ("Unabridged", "The Classics", "Full Cast Edition", "Science Fiction Series", "Penguin Classics", "Ann Harbor", "quill press"):
            self.assertTrue(se.no_series(name, b), name)
        for name in ("Saga", "The Fantasy Hotel", "River Saga", "Classic Cars of Mars", "Дозоры", "Crime and the Duke"):
            self.assertFalse(se.no_series(name, b), name)

    def test_one_name_for_a_series(self):
        ids = [self.book("Part %d" % i, [(n, str(i))], [("The River Saga Series", str(i))])
               for i, n in enumerate(("The River Saga", "River Saga Series", "The River Saga", "The River Saga (Series)"), 1)]
        self.fix()
        self.assertEqual([self.now(i) for i in ids], [[("The River Saga", str(i))] for i in range(1, 5)])

    def test_two_authors_series_of_one_name_stay_two(self):
        a = self.book("Ash", [("Legacy", "1")], [("Legacy", "1")])
        b = self.book("Bone", [("The Legacy Series", "1")], [("The Legacy Series", "1")], author="Bob Vale")
        c = self.book("Coal", [("Legacy Series", "1")], [("Legacy Series", "1")], author="Cy Moor")
        self.fix()
        self.assertEqual(self.now(a), [("Legacy", "1")])
        self.assertEqual(self.now(b), [("The Legacy", "1")])
        self.assertEqual(self.now(c), [("Legacy Series", "1")], "Audiobookshelf has one series a name: this would join another author's")

    def test_a_full_cast_edition_keeps_its_own(self):
        a = self.book("Low Water", [], [("River Saga", "1")])
        b = self.book("Low Water", [], [("River Saga (Full-Cast Edition)", "1")], narrator="A Full Cast")
        self.fix()
        self.assertEqual((self.now(a), self.now(b)), ([("River Saga", "1")], [("River Saga (Full-Cast Edition)", "1")]))

    def test_the_number_audible_has_for_this_recording(self):
        wrong = self.book("Two", [("River Saga", "7")], [("River Saga", "2")])
        none = self.book("Three", [("River Saga", None)], [("River Saga", "3")])
        same = self.book("Four", [("River Saga", "04")], [("River Saga", "4.0")])
        boxed = self.book("One to Three", [("River Saga", "1-3")], [("River Saga", "1")])
        silent = self.book("Five", [("River Saga", "5")], [("River Saga", "")])
        by_title = self.book("Six", [("River Saga", "6")], [("River Saga", "9")], asin=False)
        self.assertEqual(self.fix(), 2)
        got = [self.now(i)[0][1] for i in (wrong, none, same, boxed, silent, by_title)]
        self.assertEqual(got, ["2", "3", "04", "1-3", "5", "6"])

    def test_two_answers_are_left_unless_hardcover_settles_it(self):
        left = self.book("Low Water", [("Harbor Tales", "1")], [("River Saga", "1")])
        self.assertEqual(self.look()["counts"]["series"], 0)
        settled = self.book("High Water", [("Harbor Tales", "2")], [("River Saga", "2")])
        kept = self.book("Neap Tide", [("Harbor Tales", "3")], [("River Saga", "3")])
        number = self.book("Spring Tide", [("River Saga", "5")], [("River Saga", "4")])
        self.hard("High Water", "River Saga", 2.0)
        self.hard("Neap Tide", "Harbor Tales", 3.0)
        self.hard("Spring Tide", "The River Saga", 5.0)
        self.assertEqual(self.fix(), 1)
        self.assertEqual(self.now(settled), [("River Saga", "2")])
        self.assertEqual((self.now(left), self.now(kept), self.now(number)),
                         ([("Harbor Tales", "1")], [("Harbor Tales", "3")], [("River Saga", "5")]))

    def test_hardcover_fills_in_but_never_a_second_recording(self):
        self.book("Low Water", [("River Saga", "1")], [("River Saga", "1")])
        again = self.book("Low Water", [], [], narrator="Someone Else")
        new = self.book("High Water", [], [])
        self.hard("Low Water", "River Saga", 1.0)
        self.hard("High Water", "River Saga", 2.0)
        self.fix()
        self.assertEqual(self.now(new), [("River Saga", "2")])
        self.assertEqual(self.now(again), [], "that place is another recording's")

    def bars(self):
        """Each progress bar a look draws: its name, how many, and every count it said."""
        out = []

        class Bar:
            def __init__(self, total, label):
                self.label, self.total, self.said = label, total, []
                out.append(self)

            def __enter__(self):
                return self

            def __exit__(self, *a):
                return False

            def update(self, n=1, note=None, done=None):
                self.said.append(done if done is not None else (self.said or [0])[-1] + n)
        with mock.patch.object(mc.ui, "progress", side_effect=Bar):
            self.look()
        return {b.label: b for b in out}

    def test_the_count_ends_when_the_last_book_is_asked_of(self):
        for i in range(5):
            self.book("Tide %d" % i, [], [])
        self.hard("Tide 1", "River Saga", 1.0)
        asked = []
        with mock.patch.object(bh, "find", side_effect=lambda title, authors: asked.append(title)):
            bar = self.bars()["Audiobook series"]
        self.assertEqual(len(asked), 5)
        self.assertEqual((bar.total, bar.said), (5, [0, 1, 1, 2, 2, 3, 3, 4, 4, 5]), "it was full with every book still to ask Hardcover of")

    def test_a_finder_that_does_not_answer_is_not_waited_for_with_each_book(self):
        ids = [self.book("Tide %d" % i, [("River Saga", str(i))], [("River Saga", str(i))]) for i in range(1, 13)]
        with mock.patch.object(am.Shelf, "find", side_effect=RuntimeError("timed out")) as find:
            self.assertEqual(self.look()["counts"]["series"], 0, "no answer changes nothing")
        self.assertEqual(find.call_count, sh.MISSES)
        self.assertEqual(self.now(ids[0]), [("River Saga", "1")])
        self.look()
        self.assertEqual(len(self.abs.asked), 12, "the next look asks of them all")

    def test_no_answer_from_hardcover_is_not_kept_as_none(self):
        new = self.book("High Water", [], [])
        self.hard("High Water", "River Saga", 2.0)
        with mock.patch.object(bh, "find", return_value=None), mock.patch.object(bh, "missed", [1]):
            self.assertEqual(self.look()["counts"]["series"], 0)
        self.fix()
        self.assertEqual(self.now(new), [("River Saga", "2")])

    def test_a_world_and_the_series_in_it(self):
        world = [("The Wide World", "")]
        ids = [self.book("Tide %d" % i, [], [("River Saga", str(i))] + world) for i in (1, 2)]
        # Audible names the world first on one of them.
        odd = self.book("Tide 3", [], world + [("River Saga", "3")])
        others = [self.book("Hill %d" % i, [], [("Hill Songs", str(i))] + world) for i in (1, 2, 3)]
        self.fix()
        self.assertEqual([self.now(i) for i in ids + [odd]], [[("River Saga", str(i))] for i in (1, 2, 3)])
        self.assertEqual([self.now(i) for i in others], [[("Hill Songs", str(i))] for i in (1, 2, 3)])

    def test_what_one_book_leads_to_is_done_in_the_same_go(self):
        """Another book goes in the world, so the first is in it too: found with it, not at the next look."""
        for i in range(2):
            self.book("Rain %d" % i, [("River Saga", str(i + 1))], [("River Saga", str(i + 1))])
        both = self.book("Low Water", [("River Saga", "3")], [("River Saga", "3"), ("World of Rain", "5")])
        other = self.book("High Water", [], [("World of Rain", "1")])
        self.assertEqual(self.fix(), 2)
        self.assertEqual((self.now(both), self.now(other)), ([("River Saga", "3"), ("World of Rain", "5")], [("World of Rain", "1")]))

    def test_one_series_said_twice_is_the_first(self):
        a = self.book("Low Water", [], [("River Saga", "2"), ("The River Saga", "4")])
        self.assertEqual(self.fix(), 1)
        self.assertEqual(self.now(a), [("River Saga", "2")])

    def test_a_book_in_the_world_alone_joins_its_series(self):
        both = [("River Saga", "1"), ("The Wide World", "4")]
        self.book("Tide 1", both, both)
        b = self.book("Tide 2", [("The Wide World", "5")], [("River Saga", "2"), ("The Wide World", "5")])
        self.fix()
        self.assertEqual(sorted(self.now(b)), [("River Saga", "2"), ("The Wide World", "5")])

    def test_what_you_set_by_hand_stays(self):
        a = self.book("Low Water", [("River Saga", "1")], [("River Saga", "1")])
        b = self.book("High Water", [], [("River Saga", "2")])
        self.fix()
        self.abs.books[a]["series"] = [["My Rivers", "10"]]
        self.assertEqual(self.look()["counts"]["series"], 0)
        self.assertEqual(self.look()["counts"]["series"], 0, "nor at the look after that")
        self.assertEqual((self.now(a), self.now(b)), ([("My Rivers", "10")], [("River Saga", "2")]))
        # A name you gave one of them is the one the others take.
        self.abs.books[a]["series"] = [["river saga series", "1"]]
        self.fix(run="r2")
        self.assertEqual(self.now(b), [("river saga series", "2")])

    def test_what_the_match_set_is_not_yours(self):
        a = self.book("Low Water", [], None)
        self.look()
        self.abs.books[a]["series"] = [["Unabridged", "1"]]
        mc.save_state(am.STATE, {"matched": {a: {"at": 9e12}}, "needs": {}, "batches": []})
        self.book("Other", [], [("Hill Songs", "1")])
        self.fix()
        self.assertEqual(self.now(a), [])

    def test_undo_puts_back_all_but_what_changed_since(self):
        a = self.book("Low Water", [("Unabridged", None)], [("River Saga", "1")])
        b = self.book("High Water", [], [("River Saga", "2")])
        self.fix()
        self.abs.books[b]["series"] = [["My Rivers", "1"]]
        sh.shelf_undo(["r1"])
        self.assertEqual((self.now(a), self.now(b)), ([("Unabridged", "")], [("My Rivers", "1")]))
        self.assertEqual(self.look()["rows"]["series"], [{"id": a, "name": "Low Water", "author": ANN, "was": "Unabridged", "to": "River Saga #1"}], "put back isn't by hand: it can be set right again")

    def test_with_nothing_answering_no_book_leaves_its_series(self):
        a = self.book("Low Water", [("Unabridged", "1")], None)
        self.assertEqual(self.look()["counts"]["series"], 0)
        self.assertEqual(self.now(a), [("Unabridged", "1")])

    def test_a_book_the_finder_fails_on_is_left_as_it_is(self):
        self.book("Low Water", [("River Saga", "1")], [("River Saga", "1")])   # one it does answer for
        b = self.book("Night Train", [("Thriller Series", "")], [])
        real = am.Shelf.find

        def find(api, title, *rest):
            if title == self.abs.books[b]["asin"]:
                raise RuntimeError("it didn't answer")
            return real(api, title, *rest)
        with mock.patch.object(am.Shelf, "find", find):
            self.assertEqual(self.look()["rows"]["series"], [])
        self.assertEqual([r["id"] for r in self.look()["rows"]["series"]], [b], "asked for again at the next look")

    def test_another_books_answer_is_no_answer(self):
        a = self.book("Low Water", [], [("River Saga", "1")])
        self.abs.audible[self.abs.books[a]["asin"]][0]["asin"] = "B0OTHER000"
        b = self.book("High Water", [], [("River Saga", "2")])
        self.abs.audible[self.abs.books[b]["asin"]][0]["author"] = "Somebody Else"
        c = self.book("Neap Tide", [], [("River Saga", "3")], asin=False)
        self.abs.audible["Neap Tide"][0]["narrator"] = "Another Reader"
        self.assertEqual(self.look()["counts"]["series"], 0, (a, b, c))

    def test_each_book_is_asked_for_once_from_its_own_store(self):
        self.book("Low Water", [], [("River Saga", "1")])
        with mock.patch.object(self.abs, "answer", side_effect=self.uk(self.abs.answer)):
            self.look()
            self.look()
        self.assertEqual(self.abs.asked, [("audible.uk", "B000000001")])

    @staticmethod
    def uk(real):
        def answer(method, path, body):
            r = real(method, path, body)
            if path == "/api/libraries":
                r["libraries"][0]["provider"] = "audible.uk"
            return r
        return answer

    def test_a_key_that_may_not_change_things_says_so(self):
        self.book("Low Water", [], [("River Saga", "1")])
        self.abs.refuse = True
        with self.assertRaises(mc.Expected):
            self.apply("series")
        self.assertEqual(sh.mc.load_state(sh.STATE, {}).get("runs"), {})


if __name__ == "__main__":
    unittest.main()
