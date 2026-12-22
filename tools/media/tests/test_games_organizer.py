"""Games already on the drive into RomM's folders: franchise folders opened, another machine's copy merged in, sets whole,
nothing lost, and everything put back by undo, also after a move that failed or a run that was cut off."""
import hashlib
import json
import os
import random
import sys
import unittest
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import games_organizer as go  # noqa: E402
import media_common as mc  # noqa: E402
from media_testbase import Base  # noqa: E402


class Organize(Base):
    def setUp(self):
        super().setUp()
        self.drive = self.tmp / "Hobbies"
        self.games = self.drive / "games"
        self.roms = self.games / "roms"
        self.roms.mkdir(parents=True)
        self.card = self.drive / "card" / "Emulation"
        self.settings["games"] = {"library": str(self.roms)}
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))

    def put(self, path, data="x" * 100):
        p = self.drive / path
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(data if isinstance(data, bytes) else data.encode())
        return p

    def files(self, under=None):
        root = under or self.drive
        return {p.relative_to(root).as_posix(): hashlib.md5(p.read_bytes()).hexdigest()
                for p in root.rglob("*") if p.is_file() and go.RECORD not in p.parts}

    def run_it(self, *sources, apply=True):
        o = go.Organizer(sources, stamp="now")
        plan = o.plan()
        if apply:
            o.apply(plan)
        return o, plan

    def roms_now(self):
        return sorted(self.files(self.roms))

    def why(self, plan):
        return {Path(p).name: w for w, p in plan.reader.look}

    def test_franchise_folders_are_opened_and_remembered(self):
        self.put("games/roms/gba/Mario/Mario Kart.gba")
        self.put("games/roms/gba/Pokémon/Pokémon Ruby (USA).gba")
        self.put("games/roms/gba/Loose.gba")
        before = self.files()
        o, plan = self.run_it(apply=False)
        self.assertEqual(self.files(), before, "a preview moved something")
        self.assertFalse((self.games / go.RECORD).exists())
        o, plan = self.run_it()
        self.assertEqual(self.roms_now(), ["gba/Loose.gba", "gba/Mario Kart.gba", "gba/Pokémon Ruby (USA).gba"])
        self.assertFalse((self.roms / "gba" / "Mario").exists(), "RomM would show the empty folder as a game")
        kept = (self.games / go.RECORD / "franchises.tsv").read_text(encoding="utf-8").splitlines()
        self.assertEqual(sorted(kept), ["gba\tMario\tgames/roms/gba/Mario Kart.gba", "gba\tPokémon\tgames/roms/gba/Pokémon Ruby (USA).gba"])
        self.assertEqual(self.run_it()[1].moves, [], "a second run has nothing to do")
        self.assertEqual(go.Organizer().undo(True), (len(before) - 1 + 2, 0))  # two games, two emptied folders
        self.assertEqual(self.files(), before)

    def test_sets_stay_whole(self):
        self.put("games/roms/psx/RPG/FF7 (Disc 1).cue", 'FILE "FF7 (Disc 1).bin" BINARY\n')
        self.put("games/roms/psx/RPG/FF7 (Disc 1).bin")
        self.put("games/roms/psx/RPG/FF7 (Disc 2).cue", 'FILE "FF7 (Disc 2).bin" BINARY\n')
        self.put("games/roms/psx/RPG/FF7 (Disc 2).bin")
        self.put("games/roms/dc/Racing/Crazy.gdi", '2\n1 0 4 2352 "track 1.bin" 0\n2 600 0 2352 track02.raw 0\n')
        self.put("games/roms/dc/Racing/track 1.bin")
        self.put("games/roms/dc/Racing/track02.raw")
        self.put("games/roms/switch/Mario/Odyssey [0100000000010000][v0].nsp")
        self.put("games/roms/switch/Mario/Odyssey [0100000000010800][v65536].nsp")
        self.put("games/roms/ps3/Shooters/BLUS30000/PS3_GAME/USRDIR/EBOOT.BIN")
        self.run_it()
        self.assertEqual(self.roms_now(), [
            "dc/Crazy/Crazy.gdi", "dc/Crazy/track 1.bin", "dc/Crazy/track02.raw",
            "ps3/BLUS30000/PS3_GAME/USRDIR/EBOOT.BIN",
            "psx/FF7/FF7 (Disc 1).bin", "psx/FF7/FF7 (Disc 1).cue", "psx/FF7/FF7 (Disc 2).bin", "psx/FF7/FF7 (Disc 2).cue",
            "switch/Odyssey [0100000000010000][v0]/Odyssey [0100000000010000][v0].nsp",
            "switch/Odyssey [0100000000010000][v0]/Odyssey [0100000000010800][v65536].nsp"])

    def test_the_other_copy_wins_unless_it_is_worse(self):
        self.put("games/roms/gc/Kirby/Kirby Air Ride.iso", "old" * 50)
        self.put("games/roms/gc/Metroid Prime.iso", "o" * 1000)
        self.put("games/roms/gc/Empty.iso", "o" * 10)
        self.put("games/roms/gc/Luigi.iso", "o" * 10)
        for name, data in (("Kirby Air Ride (USA).iso", "new" * 60), ("Metroid Prime.iso", "n"), ("Empty.iso", ""), ("Luigi [Hack].iso", "h" * 10),
                           ("New One.rvz", "n" * 9)):
            self.put("card/Emulation/roms/gamecube/" + name, data)
        _, plan = self.run_it(self.card)
        self.assertEqual(self.roms_now(), ["gc/Empty.iso", "gc/Kirby Air Ride (USA).iso", "gc/Luigi [Hack].iso", "gc/Luigi.iso", "gc/Metroid Prime.iso",
                                           "gc/New One.rvz"])
        self.assertEqual((self.games / ".replaced/now/roms/gc/Kirby/Kirby Air Ride.iso").read_text(), "old" * 50)
        why = self.why(plan)
        self.assertIn("much smaller", why["Metroid Prime.iso"])
        self.assertIn("empty", why["Empty.iso"])
        self.assertIn("both are kept", why["Luigi [Hack].iso"])
        kept = (self.games / go.RECORD / "franchises.tsv").read_text().splitlines()
        self.assertEqual(kept, ["gc\tKirby\tgames/roms/gc/Kirby Air Ride (USA).iso"], "the newer copy keeps the franchise")

    def test_what_isnt_plainly_a_game_stays(self):
        self.put("games/roms/gba/Mario/Mario Kart.srm")
        self.put("games/roms/psx/Crash/Crash.cue", 'FILE "gone.bin" BINARY\n')
        self.put("games/roms/psx/Track.bin")
        self.put("games/roms/snes/Odd/game.exe")
        before = self.files()
        _, plan = self.run_it()
        self.assertEqual(self.files(), before)
        self.assertEqual(self.why(plan), {"Mario Kart.srm": "A save, left beside its game", "Crash.cue": "Some of its disc's files are missing",
                                          "Track.bin": "It isn't plainly a game", "Odd": "It has files in it that no game here has"})

    def test_one_console_with_two_folders_becomes_one(self):
        (self.roms / "ngc").mkdir()
        self.put("games/roms/gc/Star Fox/Star Fox.ciso")
        self.run_it()
        self.assertEqual(sorted(p.name for p in self.roms.iterdir()), ["gc"])

    def test_bios_goes_where_romm_looks(self):
        self.put("games/roms/psx/Crash.chd")
        self.put("card/Emulation/bios/scph5501.bin", b"b" * 512 * 1024)
        self.put("card/Emulation/bios/scph39001.bin", b"b" * 4 * 1024 * 1024)
        self.put("card/Emulation/bios/gba_bios.bin")
        self.put("card/Emulation/bios/readme.txt")
        self.put("games/bios/gba/gba_bios.bin", "mine")
        _, plan = self.run_it(self.card)
        self.assertEqual(sorted(self.files(self.games / "bios")), ["gba/gba_bios.bin", "ps2/scph39001.bin", "psx/scph5501.bin"])
        self.assertEqual((self.games / "bios/gba/gba_bios.bin").read_text(), "mine")
        self.assertIn("BIOS", self.why(plan)["gba_bios.bin"])

    def test_a_copy_that_isnt_ready_is_refused(self):
        self.put("card/Emulation/roms/gba/A.gba")
        info = self.put("card-info/copy-state.txt", "damaged")
        with self.assertRaisesRegex(mc.Expected, "isn't finished"):
            go.Organizer([self.card])
        info.write_text("compared")
        go.Organizer([self.card])
        for bad in (self.drive / "nowhere", self.games, self.roms, self.drive):
            with self.assertRaises(mc.Expected):
                go.Organizer([bad])
        with mock.patch.object(mc, "same_volume", return_value=False), self.assertRaisesRegex(mc.Expected, "another drive"):
            go.Organizer([self.card])

    def test_a_failed_move_leaves_the_set_whole(self):
        self.put("games/roms/psx/RPG/A (Disc 1).chd")
        self.put("games/roms/psx/RPG/A (Disc 2).chd")
        before, real = self.files(), os.rename

        def fails(a, b):
            if str(a).endswith("(Disc 2).chd"):
                raise OSError(5, "I/O error")
            real(a, b)
        with mock.patch.object(os, "rename", fails):
            o, _ = self.run_it()
        self.assertEqual(self.files(), before)
        self.assertEqual(o.failed, ["games/roms/psx/RPG/A (Disc 2).chd"])

    def test_cut_off_before_a_replacement(self):
        self.put("games/roms/gba/Kart.gba", "old!")
        self.put("card/Emulation/roms/gba/Kart.gba", "new!")
        before = self.files()
        with mock.patch.object(os, "rename", side_effect=KeyboardInterrupt), self.assertRaises(KeyboardInterrupt):
            self.run_it(self.card)
        self.assertEqual(go.Organizer().undo(True), (0, 0))
        self.assertEqual(self.files(), before)

    def test_undo_never_covers_a_file_and_never_leaves_the_drive(self):
        self.put("games/roms/gba/Mario/Kart.gba", "game")
        self.run_it()
        self.put("games/roms/gba/Mario/Kart.gba", "someone else's")
        back, stuck = go.Organizer().undo(True)
        self.assertEqual(stuck, 1 + 1)  # the game, and the folder made again
        self.assertEqual((self.roms / "gba/Kart.gba").read_text(), "game")
        self.assertTrue((self.games / go.RECORD / "moves.tsv").exists(), "what wasn't put back stays in the record")
        (self.games / go.RECORD / "moves.tsv").write_text("../../out\tgames/roms/gba/Kart.gba\n")
        with self.assertRaisesRegex(mc.Expected, "outside"):
            go.Organizer().undo(True)

    def test_the_command_line(self):
        self.put("games/roms/gba/Mario/Kart.gba")
        for argv, want in ((["organize"], {"applied": False, "moves": 1, "moved": 0}), (["organize", "--apply"], {"applied": True, "moved": 1}),
                           (["undo"], {"applied": False, "would_restore": 2}), (["undo", "--apply"], {"restored": 2, "ok": True})):
            self.out.truncate(0)
            self.out.seek(0)
            with mock.patch.object(sys, "argv", ["games_organizer.py", *argv, "--config", str(self.cfg_path), "--events", "json"]):
                go.main()
            result = json.loads(self.out.getvalue().strip().splitlines()[-1])
            for k, v in want.items():
                self.assertEqual(result.get(k), v, (argv, k, result))

    # ------------------------------------------------------ made-up libraries
    PLATFORMS = ["gba", "psx", "ps2", "gc", "ngc", "gamecube", "3ds", "n3ds", "switch", "mame", "ps3", "c64", "ports"]
    FOLDERS = ["", "Mario", "Pokémon", "Misc & 'Stuff'", "Mario/Deep", "Crash", "media", "A.cue"]
    NAMES = ["Mario Kart", "Zelda, The", "The Zelda", "Pokemon Y", "Pokémon Y", "FF7 (Disc 1)", "FF7 (Disc 2)", "ff7 (disc 3)", "Mario Bros.", "Crash",
             "A", "A (USA)", "A (Hack)", "B [v65536][UPD]", "B", "Disk 1", "._Mario Kart", ".DS_Store", "Mario"]
    TYPES = ["gba", "zip", "cue", "bin", "iso", "chd", "m3u", "srm", "txt", "nsp", "3ds", "exe", "gdi", "sbi", "ccd", "img", ""]

    def make_library(self, rnd):
        for _ in range(rnd.randint(5, 50)):
            where = rnd.choice(["games/roms", "card/Emulation/roms", "card/Emulation/bios"])
            name = "/".join(x for x in (where, rnd.choice(self.PLATFORMS), rnd.choice(self.FOLDERS),
                                        (rnd.choice(self.NAMES) + "." + rnd.choice(self.TYPES)).rstrip(".")) if x)
            refs = [rnd.choice(self.NAMES) + rnd.choice([".bin", ".chd", ".iso"]) for _ in range(rnd.randint(1, 3))]
            text = {"cue": "".join('FILE "%s" BINARY\n' % r for r in refs), "m3u": "\n".join(refs)}.get(name.rsplit(".", 1)[-1])
            if not os.path.lexists(str(self.drive / name)):
                try:
                    self.put(name, text or rnd.choice(["", name, name * 3, name * 9]))
                except OSError:
                    pass  # a file where this one's folder would be

    def test_no_made_up_library_loses_a_file(self):
        real, moved, cut = os.rename, 0, 0
        for seed in range(int(os.environ.get("GAMES_SEEDS", "0")), int(os.environ.get("GAMES_SEEDS", "0")) + 60):
            rnd = random.Random(seed)
            self.drive = self.tmp / ("lib%d" % seed)
            self.games, self.card = self.drive / "games", self.drive / "card" / "Emulation"
            self.roms = self.games / "roms"
            self.roms.mkdir(parents=True)
            self.card.mkdir(parents=True)
            mc.mo.config.CFG["games"] = {"library": str(self.roms)}
            self.make_library(rnd)
            before = self.files()
            stop = rnd.randint(1, 10)
            calls = []

            def rename(a, b):
                calls.append(a)
                if seed % 3 == 1 and rnd.random() < .15:
                    raise OSError(5, "I/O error")
                if seed % 3 == 2 and len(calls) == stop:
                    raise KeyboardInterrupt  # the plug pulled: nothing after this runs
                real(a, b)
            try:
                with mock.patch.object(os, "rename", rename):
                    self.run_it(self.card)
            except KeyboardInterrupt:
                cut += 1
            after = self.files()
            self.assertEqual(sorted(before.values()), sorted(after.values()), "seed %d lost a file" % seed)
            moved += after != before
            if (self.games / go.RECORD / "moves.tsv").exists():
                self.assertEqual(go.Organizer().undo(True)[1], 0, "seed %d: undo was blocked" % seed)
            self.assertEqual(self.files(), before, "seed %d: undo differs" % seed)
        self.assertGreater(moved, 40)
        self.assertGreater(cut, 5)


if __name__ == "__main__":
    unittest.main()
