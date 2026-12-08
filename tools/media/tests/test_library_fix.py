"""The library-fix planners are pure: song rows in, actions out. Tags come from an in-memory stand-in."""
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import fix_plan as fp  # noqa: E402
import fix_rules  # noqa: E402


class FakeTags:
    def __init__(self, release=None, compilation=None, art=None):
        self.release, self.compilation, self.art = release or {}, compilation or {}, art or {}

    def get_release(self, path):
        return self.release.get(path, [])

    def get_compilation(self, path):
        return self.compilation.get(path, [])

    def embedded_art(self, path):
        return self.art.get(path)


def row(rel, artist="A", album="Alb", title="T", genres=(), albumartist=None):
    d = rel.rsplit("/", 1)[0]
    return {"rel": rel, "path": "/lib/" + rel, "dir": d, "albumdir": d, "discdir": None, "artist": artist,
            "albumartist": albumartist or artist, "album": album, "title": title, "genres": list(genres)}


class Rules(unittest.TestCase):
    def test_no_file_means_empty_rules(self):
        with mock.patch.object(fix_rules.os.path, "isfile", return_value=False):
            r = fix_rules.load()
        self.assertEqual((r.genre_artist, r.official_artist), ({}, frozenset()))

    def test_load_reads_a_file(self):
        import json
        import tempfile
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "r.json"
            p.write_text(json.dumps({"genre_artist": {"x": "Pop"}, "official_artist": ["Y"], "sticky": ["Holiday"]}))
            r = fix_rules.load(str(p))
        self.assertEqual(r.genre_artist, {"x": "Pop"})
        self.assertEqual(r.official_artist, {"Y"})
        self.assertEqual(r.sticky, {"Holiday"})

    def test_shipped_rules_file_parses(self):
        r = fix_rules.load(str(Path(fp.__file__).with_name("rules.json")))
        self.assertEqual(r.genre_artist["adele"], "Pop")
        self.assertIn("Holiday", r.sticky)


class Artists(unittest.TestCase):
    def test_majority_spelling_wins(self):
        rows = [row("a/x/1.m4a", artist="Beyonce"), row("a/x/2.m4a", artist="Beyonce"), row("a/x/3.m4a", artist="Beyoncé")]
        got = fp.plan_artists(rows)
        self.assertEqual({a["path"] for a in got}, {"a/x/3.m4a"})
        self.assertEqual(got[0]["set"]["artist"], "Beyonce")

    def test_official_spelling_overrides_the_vote(self):
        c = {"charli xcx": 1, "Charli XCX": 5}
        self.assertEqual(fp.pick_spelling(c), "Charli XCX")
        self.assertEqual(fp.pick_spelling(c, fix_rules.Rules(official_artist=frozenset({"charli xcx"}))), "charli xcx")

    def test_consistent_names_make_no_action(self):
        self.assertEqual(fp.plan_artists([row("a/x/1.m4a"), row("a/x/2.m4a")]), [])


class Genres(unittest.TestCase):
    def plan(self, rows, rules=None):
        with mock.patch.object(fp.sv, "map_genre", lambda g: g):
            return fp.plan_genres(rows, {}, rules or fix_rules.Rules())

    def test_christmas_song_by_anyone_is_holiday(self):
        got = self.plan([row("Mariah/Merry Christmas (1994)/1.m4a", artist="Mariah", album="Merry Christmas", genres=["Pop"])])
        self.assertEqual([x["set"] for x in got], [{"genre": "Holiday"}])

    def test_film_christmas_song_stays_with_the_film(self):
        self.assertFalse(fp.is_holiday({"album": "Home Alone (Original Motion Picture Soundtrack)", "title": "Christmas Star"}))

    def test_holiday_stays_holiday(self):
        self.assertEqual(self.plan([row("A/Alb/1.m4a", genres=["Holiday"])]), [])

    def test_artist_override(self):
        got = self.plan([row("Adele/21/1.m4a", artist="Adele", genres=["Rock"])],
                        fix_rules.Rules(genre_artist={"adele": "Pop"}))
        self.assertEqual([x["set"] for x in got], [{"genre": "Pop"}])

    def test_album_majority_fixes_the_odd_one(self):
        rows = [row("A/Alb/%d.m4a" % i, genres=["Rock"]) for i in range(3)] + [row("A/Alb/9.m4a", genres=["Pop"])]
        got = self.plan(rows)
        self.assertEqual([x["path"] for x in got], ["A/Alb/9.m4a"])


class Names(unittest.TestCase):
    def test_edition_word_comes_out_of_an_album_name(self):
        self.assertEqual(fp.clean_name("21 (Deluxe Edition)"), "21")

    def test_live_and_remix_stay(self):
        self.assertEqual(fp.clean_name("Dance (Remix)"), "Dance (Remix)")
        self.assertEqual(fp.clean_name("Live at Wembley"), "Live at Wembley")

    def test_plain_title_is_untouched(self):
        self.assertEqual(fp.clean_title("Digital Boy"), "Digital Boy")

    def test_remaster_noise_comes_out_of_a_title(self):
        self.assertEqual(fp.clean_title("Help! (Remastered 2009)"), "Help!")

    def test_live_version_stays(self):
        self.assertEqual(fp.clean_title("Help! (Live)"), "Help! (Live)")


class Identity(unittest.TestCase):
    def test_mp3_gets_the_release_date_its_m4a_neighbours_have(self):
        rows = [row("A/Alb (2010)/1.m4a"), row("A/Alb (2010)/2.mp3")]
        rows[0].update(fulldate="2010-05-01", mbid="")
        rows[1].update(fulldate="2010", mbid="")
        got = fp.plan_identity(rows, FakeTags())
        self.assertEqual([(x["path"], x["set"]) for x in got],
                         [("A/Alb (2010)/2.mp3", {"date": "2010-05-01"}), ("A/Alb (2010)/2.mp3", {"releasedate": "2010-05-01"})])

    def test_mp3_that_already_carries_it_is_left_alone(self):
        rows = [row("A/Alb (2010)/1.m4a"), row("A/Alb (2010)/2.mp3")]
        for r in rows:
            r.update(fulldate="2010-05-01", mbid="")
        tags = FakeTags(release={"/lib/A/Alb (2010)/2.mp3": ["2010-05-01"]})
        self.assertEqual(fp.plan_identity(rows, tags), [])

    def test_no_tags_no_actions_for_a_single_song(self):
        self.assertEqual(fp.plan_identity([row("A/Alb/1.mp3")], FakeTags()), [])

    def test_different_years_are_left_for_a_human(self):
        rows = [row("A/Alb/1.m4a"), row("A/Alb/2.m4a")]
        rows[0].update(fulldate="2010", mbid="")
        rows[1].update(fulldate="2011", mbid="")
        self.assertEqual(fp.plan_identity(rows, FakeTags()), [])


if __name__ == "__main__":
    unittest.main()
