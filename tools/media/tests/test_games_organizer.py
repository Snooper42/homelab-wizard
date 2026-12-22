"""Games already on the drive into RomM's folders: franchise folders opened, sets whole, saves left with their games,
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
        self.library(self.tmp / "Hobbies")

    def library(self, drive):
        self.drive, self.games = drive, drive / "games"
        self.roms = self.games / "roms"
        self.roms.mkdir(parents=True)
        self.settings["games"] = {"library": str(self.roms)}
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))

    def put(self, path, data="x" * 100):
        p = self.roms / path
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(data if isinstance(data, bytes) else data.encode())
        return p

    def tree(self):
        """Every file and what's in it, and every folder: all but the engine's own records."""
        return {p.relative_to(self.drive).as_posix(): hashlib.md5(p.read_bytes()).hexdigest() if p.is_file() else "folder"
                for p in self.drive.rglob("*") if go.RECORD not in p.parts}

    def held(self):
        """What every file holds, wherever it is: one set aside with an emptied folder too."""
        return sorted(hashlib.md5(p.read_bytes()).hexdigest() for p in self.drive.rglob("*") if p.is_file() and p.suffix != ".tsv")

    def now(self):
        return sorted(p.relative_to(self.roms).as_posix() for p in self.roms.rglob("*") if p.is_file())

    def file_them(self, stamp="now"):
        o = go.Organizer(stamp)
        plan = o.plan()
        o.apply(plan)
        return o, plan

    def why(self, plan=None):
        return {Path(p).name: w for w, p in (plan or go.Organizer().plan()).reader.look}

    def run_main(self, *argv):
        self.out.truncate(0)
        self.out.seek(0)
        with mock.patch.object(sys, "argv", ["games_organizer.py", *argv, "--config", str(self.cfg_path), "--events", "json", "--yes"]):
            go.main()
        return json.loads(self.out.getvalue().strip().splitlines()[-1])

    def test_franchise_folders_are_opened_and_undo_restores_them_exactly(self):
        self.put("gba/Mario/Mario Kart.gba")
        self.put("gba/Pokémon/Pokémon Ruby (USA).gba")
        self.put("gba/Loose.gba")
        (self.roms / "snes").mkdir()
        before = self.tree()
        plan = go.Organizer().plan()
        self.assertEqual((self.tree(), (self.games / go.RECORD).exists()), (before, False), "a preview changed something")
        self.assertEqual([g["to"] for g in plan.games], ["roms/gba/Mario Kart.gba", "roms/gba/Pokémon Ruby (USA).gba"])
        self.file_them()
        self.assertEqual(self.now(), ["gba/Loose.gba", "gba/Mario Kart.gba", "gba/Pokémon Ruby (USA).gba"])
        self.assertFalse((self.roms / "gba/Mario").exists(), "RomM would show the empty folder as a game")
        self.assertTrue((self.roms / "snes").is_dir(), "a folder that was empty already is not the filing's")
        self.assertEqual(self.file_them("again")[1].moves, [], "a second run has something to do")
        self.assertEqual([p.name for p in (self.games / go.RECORD).glob("*.tsv")], ["filed-now.tsv"])
        self.assertEqual(go.Organizer().undo(False), (2, 0))
        self.assertEqual(go.Organizer().undo(True), (2, 0))
        self.assertEqual(self.tree(), before)
        with self.assertRaisesRegex(mc.Expected, "nothing to undo"):
            go.Organizer().undo(True)

    def test_a_tidy_library_is_left_alone_with_nothing_to_say(self):
        self.put("gba/Mario Kart.gba")
        self.put("gba/Mario Kart.srm")
        self.put("gba/notes.xyz")
        self.put("gba/media/Mario Kart.png")
        self.put("ngc/Kirby Air Ride (USA).iso")
        self.put("psx/Track.bin")
        self.put("psx/FF7/FF7.m3u", "FF7 (Disc 1).chd\nFF7 (Disc 2).chd\n")
        self.put("psx/FF7/FF7 (Disc 1).chd")
        self.put("psx/FF7/FF7 (Disc 2).chd")
        self.put("psx/Crash (USA)/Crash.cue", 'FILE "Crash.bin" BINARY\n')
        self.put("psx/Crash (USA)/Crash.bin")
        self.put("wii/Okami/Okami.iso")
        self.put("mame/sf2.zip")
        self.put("mame/sf2/disk.chd")
        self.put("steam/Portal/portal.exe")
        # What games.py wrote, and what it set aside: not this engine's to read, undo, or touch.
        for f in (".romm-filing/moves.tsv", ".romm-filing/franchises.tsv", ".replaced/1/roms/gba/Kart.gba"):
            p = self.games / f
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text("games/roms/gba/Mario/Mario Kart.gba\tgames/roms/gba/Mario Kart.gba\n")
        whole = {p: p.read_bytes() for p in self.drive.rglob("*") if p.is_file()}
        r = self.run_main("file", "--apply")
        self.assertEqual((r["filed"], r["to_file"], r["look"], r["can_undo"]), (0, 0, [], False))
        self.assertEqual({p: p.read_bytes() for p in self.drive.rglob("*") if p.is_file()}, whole)
        self.assertFalse(self.run_main("status")["can_undo"], "games.py's whole filing was offered to Undo")
        with self.assertRaisesRegex(mc.Expected, "nothing to undo"):
            go.Organizer().undo(True)

    def test_a_game_with_its_updates_and_dlc_in_folders_is_in_place(self):
        # As the inbox files them, and RomM's own layout: a game, with folders for what goes with it.
        self.put("switch/Super Mario/Super Mario.nsp")
        self.put("switch/Super Mario/update/Patch 3.nsp")
        self.put("switch/Super Mario/dlc/Bee Suit.nsp")
        self.put("snes/Zelda/Zelda (USA).sfc")
        self.put("snes/Zelda/hack/Parallel Worlds.sfc")
        before = self.tree()
        _, plan = self.file_them()
        self.assertEqual((plan.games, plan.reader.look, self.tree()), ([], [], before))
        # In a series' folder, each goes up whole; a series with a folder of hacks isn't taken for one game.
        self.put("switch/Metroid/Dread/Dread.nsp")
        self.put("switch/Metroid/Dread/dlc/Art.nsp")
        self.put("gba/Kirby/Kirby One.gba")
        self.put("gba/Kirby/Kirby Two.gba")
        self.put("gba/Kirby/hack/Kirby Three.gba")
        self.file_them()
        now = self.now()
        for f in ("switch/Dread/Dread.nsp", "switch/Dread/dlc/Art.nsp", "gba/Kirby One.gba", "gba/Kirby Two.gba"):
            self.assertIn(f, now)

    def test_sets_stay_whole(self):
        self.put("psx/RPG/FF7 (Disc 1).cue", 'FILE "FF7 (Disc 1).bin" BINARY\n')
        self.put("psx/RPG/FF7 (Disc 1).bin")
        self.put("psx/RPG/FF7 (Disc 2).cue", 'FILE "FF7 (Disc 2).bin" BINARY\n')
        self.put("psx/RPG/FF7 (Disc 2).bin")
        self.put("dc/Racing/Crazy.gdi", '2\n1 0 4 2352 "track 1.bin" 0\n2 600 0 2352 track02.raw 0\n')
        self.put("dc/Racing/track 1.bin")
        self.put("dc/Racing/track02.raw")
        self.put("switch/Mario/Odyssey [0100000000010000][v0].nsp")
        self.put("switch/Mario/Odyssey [0100000000010800][v65536].nsp")
        self.put("ps3/Shooters/BLUS30000/PS3_GAME/USRDIR/EBOOT.BIN")
        self.put("ps2/Loose (Disc 1).iso")
        self.put("ps2/Loose (Disc 2).iso")
        before = self.tree()
        self.file_them()
        self.assertEqual(self.now(), [
            "dc/Crazy/Crazy.gdi", "dc/Crazy/track 1.bin", "dc/Crazy/track02.raw", "ps2/Loose/Loose (Disc 1).iso", "ps2/Loose/Loose (Disc 2).iso",
            "ps3/BLUS30000/PS3_GAME/USRDIR/EBOOT.BIN",
            "psx/FF7/FF7 (Disc 1).bin", "psx/FF7/FF7 (Disc 1).cue", "psx/FF7/FF7 (Disc 2).bin", "psx/FF7/FF7 (Disc 2).cue",
            "switch/Odyssey [0100000000010000][v0]/Odyssey [0100000000010000][v0].nsp",
            "switch/Odyssey [0100000000010000][v0]/Odyssey [0100000000010800][v65536].nsp"])
        go.Organizer().undo(True)
        self.assertEqual(self.tree(), before, "the folders made for the sets are still there")

    def test_what_needs_a_person_stays_and_says_why(self):
        self.put("gba/Mario/Mario Kart.srm")
        self.put("gba/Zelda/Minish Cap.gba")
        self.put("gba/Zelda/Minish Cap.sav")
        self.put("gba/Art/box.png")
        self.put("psx/Crash/Crash.cue", 'FILE "gone.bin" BINARY\n')
        self.put("snes/Odd/game.exe")
        self.put("gba/Kart.gba", "one")
        self.put("gba/Racing/Kart.gba", "another")
        self.put("Lost.gba")
        before = self.tree()
        _, plan = self.file_them()
        self.assertEqual(self.tree(), before)
        self.assertEqual(self.why(plan), {
            "Mario Kart.srm": "A save, left where it is", "Minish Cap.gba": "It has a save beside it", "Art": "Only pictures or notes are in it, and RomM shows it as a game",
            "Crash.cue": "Some of its disc's files are missing", "Odd": "It has files in it that no game here has", "Kart.gba": "Another has its name already",
            "Lost.gba": "It isn't in a console's folder"})

    def test_a_loose_set_with_a_save_stays_beside_it(self):
        self.put("psx/FF7 (Disc 1).chd")
        self.put("psx/FF7 (Disc 2).chd")
        self.put("psx/FF7.srm")
        self.assertEqual(self.file_them()[1].moves, [])

    def test_a_failed_move_leaves_the_set_whole(self):
        self.put("psx/RPG/A (Disc 1).chd")
        self.put("psx/RPG/A (Disc 2).chd")
        before, real = self.tree(), os.rename

        def fails(a, b):
            if str(a).endswith("(Disc 2).chd"):
                raise OSError(5, "I/O error")
            real(a, b)
        with mock.patch.object(os, "rename", fails):
            o, _ = self.file_them()
        self.assertEqual(self.tree(), before)
        self.assertEqual(o.failed, ["roms/psx/RPG/A (Disc 2).chd"])

    def test_stop_in_the_middle_of_a_set_puts_it_back(self):
        self.put("psx/RPG/A (Disc 1).chd")
        self.put("psx/RPG/A (Disc 2).chd")
        before, real, calls = self.tree(), os.rename, []

        def stops(a, b):
            calls.append(a)
            if len(calls) == 2:
                raise KeyboardInterrupt
            real(a, b)
        with mock.patch.object(os, "rename", stops), self.assertRaises(KeyboardInterrupt):
            self.file_them()
        self.assertEqual(self.tree(), before)

    def test_the_drive_pulled_in_the_middle_of_a_set(self):
        self.put("gba/Mario/Kart.gba")
        self.put("psx/RPG/A (Disc 1).chd")
        self.put("psx/RPG/A (Disc 2).chd")
        before, real, gone = self.tree(), os.rename, self.tmp / "unplugged"

        def pulled(a, b):
            if str(a).endswith("(Disc 2).chd"):
                real(str(self.drive), str(gone))
            real(a, b)
        with mock.patch.object(os, "rename", pulled), self.assertRaisesRegex(mc.Expected, "went away"):
            self.file_them()
        self.assertFalse(self.drive.exists(), "a folder was made where the drive was")
        self.assertEqual(self.run_main("scan"), {**self.run_main("scan"), "ok": True, "away": True})
        real(str(gone), str(self.drive))
        self.assertTrue(self.run_main("scan")["cut_off"])
        r = self.run_main("file", "--apply")
        self.assertEqual((r["ok"], r["cut_off"], r["to_file"]), (True, False, 0))
        self.assertEqual(self.now(), ["gba/Kart.gba", "psx/A/A (Disc 1).chd", "psx/A/A (Disc 2).chd"])
        self.assertEqual(sorted(p.name for p in self.roms.glob("*/*")), ["A", "Kart.gba"], "an emptied folder was left for RomM to show")
        go.Organizer().undo(True)
        go.Organizer().undo(True)
        self.assertEqual(self.tree(), before)

    def test_undo_never_covers_a_file_and_never_leaves_games(self):
        self.put("gba/Mario/Kart.gba", "game")
        o, _ = self.file_them()
        self.put("gba/Mario/Kart.gba", "someone else's")
        self.assertEqual(go.Organizer().undo(True), (0, 1))
        self.assertEqual((self.roms / "gba/Kart.gba").read_text(), "game")
        self.assertTrue(o.journal.path.exists(), "what wasn't put back stays in the record")
        o.journal.path.write_text("move\t../../out\troms/gba/Kart.gba\ndone\nend\n")
        with self.assertRaisesRegex(mc.Expected, "outside"):
            go.Organizer().undo(True)

    def test_undo_is_one_filing_at_a_time(self):
        self.put("gba/Mario/Kart.gba")
        self.file_them("1")
        first = self.tree()
        self.put("gba/Zelda/Minish Cap.gba")
        between = self.tree()
        self.file_them("2")
        go.Organizer().undo(True)
        self.assertEqual(self.tree(), between, "Undo went past the last filing")
        self.assertNotEqual(first, between)

    def test_a_folder_that_wont_be_written_to_stops_plainly(self):
        self.put("gba/Mario/Kart.gba")
        before = self.tree()
        with mock.patch.object(go.Journal, "write", side_effect=OSError(30, "Read-only file system")), self.assertRaisesRegex(mc.Expected, "can't be written to"):
            self.file_them()
        self.assertEqual(self.tree(), before)

    def test_the_finders_own_file_goes_with_its_game(self):
        self.put("gba/Mario/Kart.gba")
        self.put("gba/Mario/._Kart.gba", "notes")
        self.put("gba/Mario/.DS_Store", "finder")
        before = self.tree()
        self.file_them()
        self.assertEqual(self.now(), ["gba/._Kart.gba", "gba/Kart.gba"])
        go.Organizer().undo(True)
        self.assertEqual(self.tree(), before)

    def test_no_answer_moves_nothing(self):
        self.put("gba/Mario/Kart.gba")
        before = self.tree()
        with mock.patch.object(mc.mo.config, "confirm", return_value=False):
            self.assertEqual(self.run_main("file", "--apply")["filed"], 0)
            self.assertEqual(self.tree(), before)
            self.file_them()
            filed = self.tree()
            self.assertEqual(self.run_main("undo", "--apply")["restored"], 0)
            self.assertEqual(self.tree(), filed)

    def test_the_command_line(self):
        self.put("gba/Mario/Kart.gba")
        for argv, want in ((["scan"], {"to_file": 1, "away": False, "can_undo": False}), (["file"], {"applied": False, "to_file": 1, "filed": 0}),
                           (["file", "--apply"], {"applied": True, "filed": 1, "to_file": 0, "can_undo": True}), (["undo"], {"applied": False, "would_restore": 1}),
                           (["undo", "--apply"], {"restored": 1, "ok": True, "to_file": 1, "can_undo": False})):
            result = self.run_main(*argv)
            for k, v in want.items():
                self.assertEqual(result.get(k), v, (argv, k, result))
        with self.assertRaisesRegex(mc.Expected, "no paths"):
            self.run_main("file", "/somewhere")

    # ------------------------------------------------------ made-up libraries
    PLATFORMS = ["gba", "psx", "ps2", "gc", "ngc", "gamecube", "3ds", "n3ds", "switch", "mame", "ps3", "c64", "ports"]
    FOLDERS = ["", "Mario", "Pokémon", "Misc & 'Stuff'", "Mario/Deep", "Crash", "media", "A.cue"]
    NAMES = ["Mario Kart", "Zelda, The", "The Zelda", "Pokemon Y", "Pokémon Y", "FF7 (Disc 1)", "FF7 (Disc 2)", "ff7 (disc 3)", "Mario Bros.", "Crash",
             "A", "A (USA)", "A (Hack)", "B [v65536][UPD]", "B", "Disk 1", "._Mario Kart", ".DS_Store", "Mario"]
    TYPES = ["gba", "zip", "cue", "bin", "iso", "chd", "m3u", "srm", "txt", "nsp", "3ds", "exe", "gdi", "sbi", "ccd", "img", ""]

    def make_library(self, rnd):
        for _ in range(rnd.randint(5, 50)):
            name = "/".join(x for x in (rnd.choice(self.PLATFORMS), rnd.choice(self.FOLDERS),
                                        (rnd.choice(self.NAMES) + "." + rnd.choice(self.TYPES)).rstrip(".")) if x)
            refs = [rnd.choice(self.NAMES) + rnd.choice([".bin", ".chd", ".iso"]) for _ in range(rnd.randint(1, 3))]
            text = {"cue": "".join('FILE "%s" BINARY\n' % r for r in refs), "m3u": "\n".join(refs)}.get(name.rsplit(".", 1)[-1])
            if not os.path.lexists(str(self.roms / name)):
                try:
                    self.put(name, text or rnd.choice(["", name, name * 3, name * 9]))
                except OSError:
                    pass  # a file where this one's folder would be

    def test_no_made_up_library_loses_a_file(self):
        real, moved, cut = os.rename, 0, 0
        for seed in range(int(os.environ.get("GAMES_SEEDS", "0")), int(os.environ.get("GAMES_SEEDS", "0")) + 60):
            rnd = random.Random(seed)
            self.library(self.tmp / ("lib%d" % seed))
            self.make_library(rnd)
            before, held = self.tree(), self.held()
            stop = rnd.randint(1, 10)
            calls = []

            def rename(a, b):
                calls.append(a)
                if seed % 3 == 1 and rnd.random() < .15:
                    raise OSError(5, "I/O error")
                if seed % 3 == 2 and len(calls) >= stop:
                    raise KeyboardInterrupt  # the plug pulled: nothing after this runs
                real(a, b)
            try:
                with mock.patch.object(os, "rename", rename):
                    self.file_them()
            except KeyboardInterrupt:
                cut += 1
            after = self.tree()
            self.assertEqual(self.held(), held, "seed %d lost a file" % seed)
            moved += after != before
            if seed % 2 and go.Organizer().records():  # carried on, rather than undone where it stopped
                o = go.Organizer("then")
                if o.cut_off():
                    o.finish(o.cut_off())
                o.apply(o.plan())
                self.assertEqual(go.Organizer().plan().moves, [], "seed %d: a further run has something to do" % seed)
            while go.Organizer().records():
                self.assertEqual(go.Organizer().undo(True)[1], 0, "seed %d: undo was blocked" % seed)
            self.assertEqual(self.tree(), before, "seed %d: undo differs" % seed)
        self.assertGreater(moved, 40)
        self.assertGreater(cut, 5)


if __name__ == "__main__":
    unittest.main()
