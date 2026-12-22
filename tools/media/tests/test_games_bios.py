"""BIOS files known by what is in them: added from a folder or a zip under RomM's name for each, never over another."""
import hashlib
import os
import re
import sys
import unittest
import zipfile
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(Path(__file__).resolve().parent))

import games_bios as gb  # noqa: E402
import media_common as mc  # noqa: E402
from media_testbase import Base  # noqa: E402
import test_games_organizer  # noqa: E402

LIST = {("psx", "us.bin"): b"P" * 40, ("psx", "eu.bin"): b"Q" * 40, ("dc", "dc_boot.bin"): b"B" * 30, ("dc", "boot.bin"): b"B" * 30,
                    ("dc", "dc_flash.bin"): b"F" * 31, ("gba", "gba_bios.bin"): b"G" * 16, ("arcade", "neogeo.zip"): b"PKnot really" * 3}
KNOWN = [(p, n, str(len(d)), hashlib.sha1(d).hexdigest()) for (p, n), d in LIST.items()]


class Bios(Base):
    library, put, tree = (getattr(test_games_organizer.Organize, n) for n in ("library", "put", "tree"))

    def setUp(self):
        super().setUp()
        self.library(self.tmp / "Hobbies")

    def run(self, result=None):
        with mock.patch.object(gb, "KNOWN", KNOWN):
            return super().run(result)

    def stands(self):
        return {b["folder"]: (b["state"], b["have"], b["of"]) for b in gb.stands(self.roms, sorted(p.name for p in self.roms.iterdir()))}

    def add(self, *paths, apply=True):
        return gb.add(self.roms, sorted(p.name for p in self.roms.iterdir()), [str(p) for p in paths], apply)

    def pick(self):
        """A folder of them under any name, one wrong one by the right name, and one for a console with no games."""
        d = self.tmp / "picked" / "deep"
        d.mkdir(parents=True)
        for name, data in (("whatever.rom", b"P" * 40), ("a.bin", b"B" * 30), ("flash", b"F" * 31), ("gba_bios.bin", b"X" * 16), ("n.zip", b"PKnot really" * 3)):
            (d / name).write_bytes(data)
        return self.tmp / "picked"

    def test_each_console_says_how_it_stands(self):
        for p in ("psx/A.chd", "dreamcast/B.chd", "gba/C.gba", "snes/D.sfc"):
            self.put(p)
        self.assertEqual(self.stands(), {"psx": ("missing", 0, 1), "dreamcast": ("part", 0, 2), "gba": ("part", 0, 1)})
        # Any one of a region's will do, by whatever name; the same file by two names is one thing to have.
        self.put("../bios/psx/mine.bin", b"Q" * 40)
        self.put("../bios/dreamcast/dc_boot.bin", b"B" * 30)
        self.put("../bios/gba/gba_bios.bin", b"X" * 16)  # the name and size, not the file
        self.assertEqual(self.stands(), {"psx": ("complete", 1, 1), "dreamcast": ("part", 1, 2), "gba": ("part", 0, 1)})

    def test_adds_what_a_folder_has_for_the_consoles_with_games(self):
        for p in ("psx/A.chd", "dreamcast/B.chd", "gba/C.gba"):
            self.put(p)
        picked, before = self.pick(), self.tree()
        self.assertEqual(sorted(self.add(picked, apply=False)[0]), ["dreamcast/boot.bin", "dreamcast/dc_boot.bin", "dreamcast/dc_flash.bin", "psx/us.bin"])
        self.assertEqual(self.tree(), before)
        added, taken, failed = self.add(picked)
        self.assertEqual((len(added), taken, failed), (4, [], []))
        self.assertEqual((self.games / "bios/psx/us.bin").read_bytes(), b"P" * 40)
        self.assertFalse((self.games / "bios/arcade").exists())
        self.assertTrue((picked / "deep/whatever.rom").exists())
        after = self.tree()
        self.assertEqual(self.add(picked), ([], [], []))  # again: nothing
        self.assertEqual(self.tree(), after)

    def test_reads_a_zip_and_a_zip_in_a_folder(self):
        self.put("psx/A.chd")
        self.put("gba/C.gba")
        d = self.tmp / "zips"
        d.mkdir()
        with zipfile.ZipFile(str(d / "one.zip"), "w") as z:
            z.writestr("x/scph.bin", b"P" * 40)
            z.writestr("../../out.bin", b"G" * 16)
        self.assertEqual(sorted(self.add(d)[0]), ["gba/gba_bios.bin", "psx/us.bin"])
        self.assertEqual(sorted(p.name for p in (self.games / "bios").rglob("*") if p.is_file()), ["gba_bios.bin", "us.bin"])
        (self.tmp / "cut.zip").write_bytes((d / "one.zip").read_bytes()[:60])
        with self.assertRaisesRegex(mc.Expected, "isn't a whole zip"):
            self.add(self.tmp / "cut.zip")

    def test_never_over_another_and_never_half_a_file(self):
        self.put("psx/A.chd")
        self.put("dc/B.chd")
        mine = self.put("../bios/psx/us.bin", b"mine")
        added, taken, _ = self.add(self.pick())
        self.assertEqual((taken, mine.read_bytes()), (["psx/us.bin"], b"mine"))
        self.assertEqual(len(added), 3)
        self.library(self.tmp / "Second")
        self.put("psx/A.chd")
        with mock.patch.object(gb.shutil, "copyfileobj", lambda a, b, n: b.write(b"P" * 39)):  # a drive that loses a byte
            self.assertEqual(self.add(self.tmp / "picked"), ([], [], ["psx/us.bin"]))
        self.assertEqual([p for p in (self.games / "bios").rglob("*") if p.is_file()], [])

    def test_a_drive_pulled_part_way_stops_it(self):
        self.put("psx/A.chd")
        self.put("dc/B.chd")
        picked, real = self.pick(), gb.copy_in

        def pulled(*a):
            os.rename(str(self.drive), str(self.drive) + "-out")
            raise OSError(6, "Device not configured")
        with mock.patch.object(gb, "copy_in", pulled), self.assertRaisesRegex(mc.Expected, "went away"):
            self.add(picked)
        self.assertFalse(self.drive.exists())  # never a folder where it was mounted
        os.rename(str(self.drive) + "-out", str(self.drive))
        self.assertIs(gb.copy_in, real)
        self.assertEqual(len(self.add(picked)[0]), 4)


class TheList(unittest.TestCase):
    def test_every_line_is_a_name_a_size_and_a_fingerprint(self):
        self.assertEqual(len(gb.KNOWN), 377)
        for slug, name, size, sha in gb.KNOWN:
            self.assertTrue(re.fullmatch(r"[a-z0-9-]+", slug) and size.isdigit() and re.fullmatch(r"[0-9a-f]{40}", sha), name)
            self.assertNotRegex(name, r"[/\\:]|^\.")
        slugs = {k[0] for k in gb.KNOWN}
        self.assertEqual((gb.ONE_WILL_DO | gb.NEEDED) - slugs, set())


if __name__ == "__main__":
    unittest.main()
