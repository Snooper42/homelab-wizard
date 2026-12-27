"""Tidy Navidrome: an entry whose song is on the drive is never removed (the drive came back, Navidrome didn't see it)."""
import sys
import types
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import music_tidy_navidrome as mn  # noqa: E402
from media_testbase import Base  # noqa: E402


class TidyNavidrome(Base):
    def run_it(self, missing):
        self.settings["servers"]["navidrome"] = {"url": "http://nd:4533"}
        calls = []

        def http(method, url, *a, **k):
            calls.append((method, url))
            if "/auth/login" in url:
                return {"token": "t"}
            if "/api/missing" in url:
                return missing if method == "GET" else {}
            return {"subsonic-response": {"status": "ok", "scanStatus": {"scanning": False, "count": 3}}}
        with mock.patch.object(mn.mc, "cfg", side_effect=lambda *k: self.settings.get(k[0]) if len(k) == 1 else (self.settings.get(k[0]) or {}).get(k[1])), \
                mock.patch.object(mn.mc, "http_json", side_effect=http), mock.patch.object(mn.mc, "secret", return_value="x"), \
                mock.patch.object(mn.time, "sleep"):
            try:
                mn.navidrome_cleanup(types.SimpleNamespace(library=None))
                ended = True
            except SystemExit:
                ended = False
        return ended, [u for m, u in calls if m == "DELETE"], calls

    def test_songs_it_cant_see_on_the_drive_keep_their_entries(self):
        for n in ("A/1.mp3", "A/2.mp3"):
            self.touch(self.lib["music"] / n)
        whole = str(self.lib["music"] / "A" / "2.mp3")
        ended, removed, _ = self.run_it([{"id": "a", "path": "A/1.mp3"}, {"id": "b", "path": whole, "libraryPath": str(self.lib["music"])}, {"id": "c", "path": "Old/3.mp3"}])
        self.assertFalse(ended)
        self.assertEqual(removed, [])

    def test_only_what_is_gone_is_removed(self):
        self.touch(self.lib["music"] / "A/1.mp3")
        ended, removed, _ = self.run_it([{"id": "here", "path": "A/1.mp3"}, {"id": "g1", "path": "Old/1.mp3"}, {"id": "g2", "path": "Old/2.mp3"}])
        self.assertTrue(ended)
        self.assertEqual(len(removed), 1)
        self.assertIn("id=g1&id=g2", removed[0])
        self.assertNotIn("here", removed[0])

    def test_an_empty_library_asks_navidrome_nothing(self):
        ended, removed, calls = self.run_it([{"id": "a", "path": "A/1.mp3"}])
        self.assertFalse(ended)
        self.assertEqual((removed, calls), ([], []))
