"""Looking books up online: Calibre's own browser, close to 1 GB each, is never open twice."""
import sys
import threading
import time
import unittest
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import books_calibre as bc  # noqa: E402

OPF = '<package><metadata><title>%s</title></metadata></package>'


class Online(unittest.TestCase):
    def setUp(self):
        self.asked, self.open, self.most, self.light = [], 0, 0, True
        self.guard = threading.Lock()
        p = mock.patch.object(bc, "run", side_effect=self.run_it)
        p.start()
        self.addCleanup(p.stop)

    def run_it(self, cmd, timeout=0):
        browser = "--allowed-plugin" not in cmd
        with self.guard:
            self.asked.append(browser)
            self.open += browser
            self.most = max(self.most, self.open)
        time.sleep(0.02)
        with self.guard:
            self.open -= browser
        if not browser and not self.light:
            raise RuntimeError("No results found")
        return OPF % cmd[cmd.index("--title") + 1]

    def test_one_browser_at_a_time_however_many_are_asked(self):
        with ThreadPoolExecutor(4) as ex:
            got = list(ex.map(lambda i: bc.fetch_online("f", "Book %d" % i, "A"), range(8)))
        self.assertEqual([g["title"] for g in got], ["Book %d" % i for i in range(8)])
        self.assertEqual((self.most, len(self.asked)), (1, 8))

    def test_a_book_with_its_series_opens_none(self):
        self.assertEqual(bc.fetch_online("f", "It", "Stephen King", "Derry")["title"], "It")
        self.assertEqual(self.asked, [False])

    def test_one_the_light_sources_lack_is_asked_for_in_full(self):
        self.light = False
        self.assertEqual(bc.fetch_online("f", "It", "Stephen King", "Derry")["title"], "It")
        self.assertEqual(self.asked, [False, True])


if __name__ == "__main__":
    unittest.main()
