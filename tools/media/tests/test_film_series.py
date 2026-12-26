"""Film series collected in Jellyfin, against stand-ins for it and Radarr: only collections Library made are ever changed
or deleted, and each run's Undo puts back exactly what it did."""
import os
import sys
import unittest
import urllib.parse
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import media_common as mc  # noqa: E402
import film_series as fs  # noqa: E402
import movies_organizer  # noqa: E402
from media_testbase import Base  # noqa: E402

HP = {"title": "Harry Potter Collection", "tmdbId": 1241, "movies": [{"tmdbId": 671}, {"tmdbId": 672}, {"tmdbId": 673}]}
DH = {"title": "Die Hard Collection", "tmdbId": 1570, "movies": [{"tmdbId": 562}, {"tmdbId": 1573}]}
ALIEN = {"title": "Alien Collection", "tmdbId": 8091, "movies": [{"tmdbId": 348}, {"tmdbId": 679}]}


class Collect(Base):
    def setUp(self):
        super().setUp()
        self.films = {"h1": "671", "h2": "672", "d1": "562", "d2": "1573", "a1": "348"}
        self.sets, self.seen, self.n, self.radarr_up = {}, [], 0, True
        self.http.stop()
        mock.patch.object(mc, "http_json", self.answer).start()
        self.addCleanup(mock.patch.stopall)
        mc.mo.config.CFG["arr"] = {"radarr": {"url": "http://radarr:7878"}}
        mock.patch.dict(os.environ, {"RADARR_API_KEY": "rk"}).start()

    def answer(self, method, url, body=None, headers=None, **kw):
        u = urllib.parse.urlparse(url)
        q = {k: v[0] for k, v in urllib.parse.parse_qs(u.query).items()}
        if u.netloc.startswith("radarr"):
            if not self.radarr_up:
                raise RuntimeError("can't reach it")
            return [HP, DH, ALIEN]
        self.seen.append((method, u.path))
        if u.path == "/Users":
            return [{"Id": "u1", "Policy": {"IsAdministrator": False}}, {"Id": "u2", "Policy": {"IsAdministrator": True}}]
        film = lambda i: {"Id": i, "Type": "Movie", "ProviderIds": {"Tmdb": self.films[i]}}
        if u.path == "/Items":
            assert q["userId"] == "u2"
            if "ParentId" in q:
                return {"Items": [film(i) for i in self.sets[q["ParentId"]]["films"] if i in self.films]}
            if q["IncludeItemTypes"] == "Movie":
                return {"Items": [film(i) for i in self.films]}
            return {"Items": [{"Id": c, "Type": "BoxSet", "Name": s["name"], "ProviderIds": {}} for c, s in self.sets.items()]}
        ids = q.get("ids", "").split(",")
        if u.path == "/Collections":
            self.n += 1
            self.sets["s%d" % self.n] = {"name": q["name"], "films": ids}
            return {"Id": "s%d" % self.n}
        part = u.path.split("/")
        if part[1] == "Items" and method == "DELETE":
            assert part[2] in self.sets, "a film would be deleted"
            del self.sets[part[2]]
            return None
        films = self.sets[part[2]]["films"]
        self.sets[part[2]]["films"] = films + [i for i in ids if i not in films] if method == "POST" else [i for i in films if i not in ids]

    def go(self, *only, apply=False, run="r1"):
        with mock.patch.dict(os.environ, {"HOMELAB_MEDIA_RUN": run}):
            fs.series(movies_organizer.Movies(), list(only), apply)
        return self.results()[-1]

    def undo(self, run="r1"):
        fs.undo(movies_organizer.Movies(), [run])

    def test_a_look_writes_nothing(self):
        res = self.go()
        self.assertEqual([r["name"] for r in res["rows"]], ["Die Hard Collection", "Harry Potter Collection"], "one film isn't a series here")
        self.assertTrue(all(m == "GET" for m, _ in self.seen))

    def test_made_kept_up_and_put_back(self):
        res = self.go(apply=True)
        self.assertEqual((res["done"], res["count"]), (2, 0))
        hp = next(s for s in self.sets.values() if s["name"].startswith("Harry"))
        self.assertEqual(hp["films"], ["h1", "h2"])
        self.assertEqual(self.go()["count"], 0)
        # A new film goes in; one you took out isn't put back; one with a better file, so a new id, is.
        hp["films"].remove("h1")
        self.films["h3"] = "673"
        del self.films["d2"]
        self.films["d2-better"] = "1573"
        res = self.go()
        self.assertEqual(res["count"], 2)
        self.go(*[r["id"] for r in res["rows"]], apply=True, run="r2")
        self.assertEqual(hp["films"], ["h2", "h3"])
        self.assertIn("d2-better", next(s for s in self.sets.values() if s["name"].startswith("Die"))["films"])
        self.undo("r2")
        self.assertEqual(hp["films"], ["h2"])
        hp["films"].append("a1")
        self.undo("r1")
        self.assertEqual([s["name"] for s in self.sets.values()], ["Harry Potter Collection"], "with a film of yours in it, it's yours")
        self.assertEqual(len(self.films), 6, "never a film")

    def test_one_that_is_there_is_left_alone_and_one_you_delete_stays_gone(self):
        self.sets["mine"] = {"name": "Harry Potter", "films": ["h1"]}
        self.go(apply=True)
        self.assertEqual(sorted(s["name"] for s in self.sets.values()), ["Die Hard Collection", "Harry Potter"])
        self.assertEqual(self.sets["mine"]["films"], ["h1"])
        del self.sets["s1"]
        self.assertEqual(self.go()["count"], 0)

    def test_without_radarr_it_says_so(self):
        self.radarr_up = False
        with self.assertRaises(mc.Expected):
            self.go(apply=True)
        self.assertEqual(self.sets, {})


if __name__ == "__main__":
    unittest.main()
