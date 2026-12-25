"""Games into RomM's folders: told by what's in a file, sets whole, names as they are, saves and BIOS left alone."""
import json
import os
import sys
import unittest
import zipfile
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import games_file  # noqa: E402
import inbox  # noqa: E402
import inbox_file  # noqa: E402
import media_common as mc  # noqa: E402
from media_testbase import Base  # noqa: E402

NES = b"NES\x1a" + b"\0" * 2000


def at(offset, mark, size=4096):
    return b"\0" * offset + mark + b"\0" * (size - offset - len(mark))


def iso(system, cnf=b"", start=0, size=2048):
    """A small ISO 9660 disc: whose system it is for, and a SYSTEM.CNF; raw when size is 2352."""
    top = bytearray(2048)
    top[0:6] = b"\x01CD001"
    top[8:40] = system.ljust(32)
    top[158:162], top[166:170] = (18).to_bytes(4, "little"), (2048).to_bytes(4, "little")
    entry = bytearray(33)
    entry[2:6], entry[10:14] = (19).to_bytes(4, "little"), len(cnf).to_bytes(4, "little")
    folder = (bytes(68) + bytes(entry) + b"SYSTEM.CNF;1").ljust(2048, b"\0")
    sectors = [bytes(2048)] * 16 + [bytes(top), bytes(2048), folder, cnf.ljust(2048, b"\0")]
    return b"".join((bytes(start) + s).ljust(size, b"\0") for s in sectors)


PS1 = iso(b"PLAYSTATION", b"BOOT = cdrom:\\SLUS_000.01;1", 24, 2352)
PS2 = iso(b"PLAYSTATION", b"BOOT2 = cdrom0:\\SLUS_200.01;1")


MARIO = 0x010028600EBDA000


def nsp(*ids, body=b""):
    """A small .nsp: its file list has a ticket for each title ID, or none."""
    names = b"".join(b"%016x%016x.tik\0" % (i, 5) for i in ids) or b"a.nca\0"
    count = len(ids) or 1
    return b"PFS0" + count.to_bytes(4, "little") + len(names).to_bytes(4, "little") + bytes(4 + 24 * count) + names + body


class Games(Base):
    def setUp(self):
        super().setUp()
        self.d = self.tmp / "Downloads"
        self.roms = self.tmp / "Hobbies" / "games" / "roms"
        self.roms.mkdir(parents=True)
        self.settings["games"] = {"library": str(self.roms)}
        self.needs, self.log = self.tmp / "needs.json", self.tmp / "filed.jsonl"
        mock.patch.dict(os.environ, {"HOMELAB_MEDIA_NEEDS": str(self.needs), "HOMELAB_MEDIA_FILED_LOG": str(self.log)}).start()
        self.load()
        self.engine = mock.patch.object(inbox_file, "engine", return_value=(True, {"filed": ["x"]})).start()

    def load(self):
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))

    def put(self, name, data=b"x" * 2000, age=600):
        p = self.d / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(data)
        old = p.stat().st_mtime - age
        for f in [p] + [q for q in p.parents if mc.inside(q, [self.d])]:
            os.utime(str(f), (old, old))
        return p

    def sweep(self, apply=True):
        try:
            inbox.sweep(apply=apply)
        except SystemExit:
            pass

    def tree(self, root):
        return sorted(p.relative_to(root).as_posix() for p in root.rglob("*") if p.is_file())

    def why(self):
        return {n["name"]: n["why"] for n in json.loads(self.needs.read_text())} if self.needs.exists() else {}

    def filed(self):
        return [json.loads(line) for line in self.log.read_text().splitlines()]

    def test_each_goes_to_its_platform_under_its_own_name(self):
        for name, data in {
            "Zelda (USA) (Rev 1) [!].nes": NES, "Metroid.sfc": b"x" * 2000, "Red (USA).gb": at(0x104, games_file.LOGO),
            "Fire.gba": at(4, games_file.LOGO_GBA), "Mario.z64": at(0, games_file.N64[0]), "Sonic (World).md": at(0x100, b"SEGA GENESIS"),
            "Wind.iso": at(0x1C, b"\xc2\x33\x9f\x3d"), "Party.iso": at(0x18, b"\x5d\x1c\x9e\xa3"), "Shadow.iso": PS2,
            "Crisis.iso": iso(b"PSP GAME"), "Tekken (PSX).chd": b"MComprHD" + b"x" * 2000,
        }.items():
            self.put(name, data)
        self.sweep()
        self.assertEqual(self.tree(self.roms), sorted([
            "nes/Zelda (USA) (Rev 1) [!].nes", "snes/Metroid.sfc", "gb/Red (USA).gb", "gba/Fire.gba", "n64/Mario.z64", "genesis/Sonic (World).md",
            "ngc/Wind.iso", "wii/Party.iso", "ps2/Shadow.iso", "psp/Crisis.iso", "psx/Tekken (PSX).chd"]))
        self.assertEqual(self.why(), {})

    def test_what_isnt_plainly_a_game_stays(self):
        # A page of notes, a Linux disc, a virtual machine's, a disc nothing says the console of.
        for name, data in {"README.md": b"# Notes\n" * 400, "ubuntu.iso": iso(b"LINUX"), "backup.img": b"x" * 9000,
                           "model.3ds": b"MM" + b"x" * 3000, "Mystery.chd": b"MComprHD" + b"x" * 2000, "empty.nes": b"\0" * 10,
                           "gba_bios.bin": b"x" * 16384, "syscard3.pce": b"x" * 2000}.items():
            self.put(name, data)
        before = self.tree(self.d)
        self.sweep()
        self.assertEqual(self.tree(self.d), before)
        self.assertEqual((self.tree(self.roms), self.why(), self.trashed), ([], {}, []))

    def test_a_set_goes_in_whole(self):
        self.put("Ridge (USA)/Ridge (USA).cue", b"FILE")
        self.put("Ridge (USA)/Ridge (USA) (Track 1).bin", PS1)
        self.put("Ridge (USA)/Ridge (USA) (Track 2).bin")
        for n in (1, 2):
            self.put("Final/Final (Disc %d).chd" % n, b"MComprHD" + b"x" * 2000)
        self.put("Final/Final [PS1].m3u", b"Final (Disc 1).chd")
        self.put("Game/Game.nsp", b"PFS0" + b"x" * 2000)
        self.put("Game/update/Game [v1].nsp", b"PFS0" + b"y" * 2000)
        os.rename(str(self.d / "Final"), str(self.d / "Final (PS1)"))
        self.sweep()
        self.assertEqual(self.tree(self.roms), sorted([
            "psx/Ridge (USA)/Ridge (USA).cue", "psx/Ridge (USA)/Ridge (USA) (Track 1).bin", "psx/Ridge (USA)/Ridge (USA) (Track 2).bin",
            "psx/Final (PS1)/Final (Disc 1).chd", "psx/Final (PS1)/Final (Disc 2).chd", "psx/Final (PS1)/Final [PS1].m3u",
            "switch/Game/Game.nsp", "switch/Game/update/Game [v1].nsp"]))
        self.assertEqual(self.engine.call_count, 0, "a game's parts are never filed as anything else")
        self.assertEqual(self.tree(self.d), [])

    def test_a_loose_piece_of_a_set_isnt_taken_from_the_rest(self):
        self.put("Ridge.cue", b"FILE")
        self.put("Ridge.bin", PS1)
        self.put("Shadow (Disc 1).iso", PS2)
        self.put("Big.wbfs", b"WBFS" + b"x" * 2000)
        self.put("Big.wbf1")
        self.sweep()
        self.assertEqual(self.tree(self.roms), [])
        self.assertEqual(sorted(self.why()), ["Big.wbfs", "Shadow (Disc 1).iso"])
        self.assertEqual(len(self.tree(self.d)), 5)

    def test_saves_and_bios_are_never_touched(self):
        self.put("With save/Zelda.nes", NES)
        self.put("With save/Zelda.sav")
        self.put("With bios/Ridge.cue", b"FILE")
        self.put("With bios/Ridge.bin", PS1)
        self.put("With bios/scph1001.bin")
        self.put("Red.gb", at(0x104, games_file.LOGO))
        self.put("Red.sav")
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["gb/Red.gb"])
        self.assertEqual(sorted(self.why()), ["With bios", "With save"])
        self.assertTrue((self.d / "Red.sav").exists())
        self.assertEqual(self.trashed, [])

    def test_a_pack_of_cartridges_is_filed_each_and_its_notes_go_to_the_trash(self):
        self.put("Pack/NES/A.nes", NES)
        self.put("Pack/NES/B.nes", NES + b"b")
        self.put("Pack/SNES/C.sfc")
        self.put("Pack/readme.txt")
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["nes/A.nes", "nes/B.nes", "snes/C.sfc"])
        self.assertEqual(self.trashed, [str(self.d / "Pack")])
        self.assertEqual([(e["title"], e["where"]) for e in self.filed()], [("Pack · 3 games", "Games")])

    def test_a_hacks_patch_keeps_its_game(self):
        self.put("Hack/Zelda.nes", NES)
        self.put("Hack/patch/new.ips")
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["nes/Hack/Zelda.nes", "nes/Hack/patch/new.ips"])

    def test_several_games_or_systems_in_one_folder_wait(self):
        for g in ("One", "Two"):
            self.put("Discs/%s.iso" % g, PS2)
        self.put("Mixed/Ridge.cue", b"FILE")
        self.put("Mixed/Ridge.bin", PS1)
        self.put("Mixed/Zelda.nes", NES)
        self.sweep()
        self.assertEqual(self.tree(self.roms), [])
        self.assertEqual(sorted(self.why()), ["Discs", "Mixed"])

    def test_a_console_folder_of_romarrngs_names_a_packed_disc_and_stays(self):
        self.settings["inbox"]["app_folders"] = [str(self.d / n) for n in (
            "romarrng", "romarrng-downloads", "romarrng/psx", "romarrng/genesis-slash-megadrive", "romarrng/turbografx16--1")]
        self.load()
        packed = b"MComprHD" + b"x" * 2000
        self.put("romarrng/psx/Ridge Racer (USA).chd", packed)
        self.put("romarrng/psx/Tekken 3 (USA)/Tekken 3 (USA).chd", packed)
        self.put("romarrng/genesis-slash-megadrive/Sonic (World).md", at(0x100, b"SEGA MEGA DRIVE "))
        self.put("romarrng/turbografx16--1/Bonk (USA).pce")
        self.put("romarrng/psx/scph1001.bin")  # a console's own file, never a game
        self.put("Mystery (USA).chd", packed)  # from nowhere that says it
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["genesis/Sonic (World).md", "psx/Ridge Racer (USA).chd",
                                                "psx/Tekken 3 (USA).chd", "tg16/Bonk (USA).pce"])
        self.assertEqual(self.tree(self.d), ["Mystery (USA).chd", "romarrng/psx/scph1001.bin"])
        self.assertTrue((self.d / "romarrng").is_dir())

    def test_zips(self):
        # One cartridge zipped stays zipped, as RomM plays it; a set is unpacked into a folder of the zip's name.
        self.d.mkdir(exist_ok=True)
        for name, files in {"Zelda (USA).zip": {"Zelda (USA).nes": NES}, "Ridge (USA).zip": {"Ridge.cue": b"FILE", "Ridge.bin": PS1}}.items():
            with zipfile.ZipFile(str(self.d / name), "w") as z:
                for n, data in files.items():
                    z.writestr(n, data)
            os.utime(str(self.d / name), (1e9, 1e9))
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["nes/Zelda (USA).zip", "psx/Ridge (USA)/Ridge.bin", "psx/Ridge (USA)/Ridge.cue"])
        self.assertEqual(self.trashed, [str(self.d / "Ridge (USA).zip")])
        self.assertEqual(self.tree(self.d), [])
        entry = next(e for e in self.filed() if e["title"] == "Ridge (USA)")
        inbox.undo(entry["id"])
        self.assertEqual(self.tree(self.d), ["Ridge (USA)/Ridge.bin", "Ridge (USA)/Ridge.cue"])

    def test_one_in_already(self):
        for sub, data in (("nes", NES), ("snes", b"other" * 400)):
            (self.roms / sub).mkdir()
        (self.roms / "nes" / "Zelda.nes").write_bytes(NES)
        (self.roms / "snes" / "Metroid.sfc").write_bytes(b"other" * 400)
        self.put("Zelda.nes", NES)
        self.put("Metroid.sfc")
        self.sweep()
        self.assertEqual(self.trashed, [str(self.d / "Zelda.nes")])
        self.assertEqual((self.roms / "snes" / "Metroid.sfc").read_bytes(), b"other" * 400, "never written over")
        self.assertIn("different Metroid.sfc", self.why()["Metroid.sfc"])

    def test_the_platforms_folder_there_already_is_used(self):
        (self.roms / "megadrive").mkdir()
        self.put("Sonic.md", at(0x100, b"SEGA MEGA DRIVE"))
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["megadrive/Sonic.md"])

    def test_undo_puts_each_back_where_it_was(self):
        self.put("Pack/NES/A.nes", NES)
        self.put("Pack/SNES/A.sfc")
        self.sweep()
        self.assertEqual(self.tree(self.d), [])
        inbox.undo(self.filed()[0]["id"])
        self.assertEqual(self.tree(self.d), ["Pack/NES/A.nes", "Pack/SNES/A.sfc"])
        self.assertEqual(self.tree(self.roms), [])
        self.sweep()
        self.assertEqual(self.tree(self.roms), [], "put back, it's left until it changes")
        with self.assertRaises(SystemExit):
            inbox.undo(self.filed()[0]["id"])

    def test_undo_moves_only_from_games_into_an_inbox(self):
        (self.roms / "nes").mkdir()
        (self.roms / "nes" / "A.nes").write_bytes(NES)
        song = self.lib["music"] / "song.mp3"
        song.write_bytes(b"x")
        for n, moved in enumerate(([str(self.d / "song.mp3"), str(song)], [str(self.tmp / "elsewhere.nes"), str(self.roms / "nes" / "A.nes")])):
            mc.note_filed({"id": "x%d" % n, "kind": "games", "title": "T", "from": str(self.d / "T"), "files": [], "moved": [moved], "undo": True})
            with self.assertRaises(SystemExit):
                inbox.undo("x%d" % n)
        self.assertTrue(song.exists() and (self.roms / "nes" / "A.nes").exists())

    def test_across_drives_the_set_is_whole_or_not_there(self):
        self.put("Ridge/Ridge.cue", b"FILE")
        self.put("Ridge/Ridge.bin", PS1)
        with mock.patch.object(mc, "same_volume", return_value=False):
            with mock.patch.object(games_file.shutil, "copytree", side_effect=OSError(28, "No space left on device")):
                self.sweep()
            self.assertEqual((self.tree(self.roms), len(self.tree(self.d))), ([], 2))
            self.assertIn("No space left", self.why()["Ridge"])
            os.utime(str(self.d / "Ridge"), (1e9, 1e9))  # changed: tried again
            self.sweep()
        self.assertEqual(self.tree(self.roms), ["psx/Ridge/Ridge.bin", "psx/Ridge/Ridge.cue"])
        self.assertEqual(self.trashed, [str(self.d / "Ridge")])

    def test_without_romm_or_its_drive_nothing_is_a_game(self):
        self.put("Zelda.nes", NES)
        self.settings["games"]["library"] = str(self.tmp / "unplugged" / "roms")
        self.load()
        self.sweep()
        del self.settings["games"]
        self.load()
        self.sweep()
        self.assertEqual(self.tree(self.d), ["Zelda.nes"])
        self.assertFalse((self.tmp / "unplugged").exists())

    def test_links_and_the_preview_move_nothing(self):
        self.put("Zelda.nes", NES)
        try:
            (self.d / "Pack").mkdir()
            os.symlink(str(self.d / "Zelda.nes"), str(self.d / "Pack" / "Link.nes"))
        except OSError:
            self.skipTest("no symlinks here")
        self.sweep(apply=False)
        self.assertEqual(self.tree(self.roms), [])
        self.assertIsNone(games_file.find(self.d / "Pack"))

    def test_a_switch_update_and_dlc_go_in_their_games_folder(self):
        self.put("Super Mario's World.nsp", nsp(MARIO))
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["switch/Super Mario's World.nsp"])
        self.put("Super Mario\u2019s World [v1.2].nsp", nsp(MARIO + 0x800))
        self.put("Bee Suit.nsp", nsp(MARIO + 0x1001))  # its name says nothing: its ID does
        self.sweep()
        self.assertEqual(self.tree(self.roms), sorted([
            "switch/Super Mario's World/Super Mario's World.nsp", "switch/Super Mario's World/dlc/Bee Suit.nsp",
            "switch/Super Mario's World/update/Super Mario\u2019s World [v1.2].nsp"]))
        self.assertEqual((self.why(), self.tree(self.d)), ({}, []))
        self.put("Super Mario's World.nsp", nsp(MARIO))
        self.sweep()
        self.assertEqual(self.trashed, [str(self.d / "Super Mario's World.nsp")], "in already, in its own folder")
        self.assertEqual(len(self.tree(self.roms)), 3)

    def test_a_switch_update_waits_for_its_game(self):
        self.put("Mario [v1.2].nsp", nsp(MARIO + 0x800))
        self.put("Other.nsp", nsp(0x0100AAAAAAAAA000))
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["switch/Other.nsp"])
        self.assertIn("isn't in Games yet", self.why()["Mario [v1.2].nsp"])
        self.sweep()
        self.assertEqual(self.tree(self.d), ["Mario [v1.2].nsp"])
        self.put("Zz.nsp", nsp(MARIO))
        self.sweep()
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["switch/Other.nsp", "switch/Zz/Zz.nsp", "switch/Zz/update/Mario [v1.2].nsp"])
        self.assertEqual(self.why(), {})

    def test_a_folder_of_switch_updates_goes_to_each_ones_game(self):
        folder = self.roms / "switch" / "Mario"
        folder.mkdir(parents=True)
        (folder / "Mario.nsp").write_bytes(nsp(MARIO))
        self.put("Extras/A.nsp", nsp(0x0100AAAAAAAAA800))  # its game isn't here
        self.put("Extras/B.nsp", nsp(MARIO + 0x800))
        self.put("Extras/C.nsp", nsp(MARIO + 0x1002))
        self.sweep()
        self.assertEqual(self.tree(self.roms), ["switch/Mario/Mario.nsp", "switch/Mario/dlc/C.nsp", "switch/Mario/update/B.nsp"])
        self.assertEqual(self.tree(self.d), ["Extras/A.nsp"])
        self.assertIn("isn't in Games yet", self.why()["Extras"])
        self.assertEqual(len(self.filed()[0]["moved"]), 2, "Undo knows each that went, though one didn't")

    def test_switch_files_without_tickets_go_by_name_and_a_guess_waits(self):
        self.put("Kart.xci", b"\0" * 0x100 + b"HEAD" + bytes(500))
        self.put("Golf.nsp", nsp())
        self.put("Whole [v2.0].nsp", nsp())  # nothing here by that name: a game
        self.put("Both [v1.3].nsp", nsp(0x0100BBBBBBBBA000, 0x0100BBBBBBBBA800))
        self.sweep()
        self.put("Kart Update (v3).nsp", nsp())
        self.put("Golf [v1.1].nsp", nsp())
        self.sweep()
        self.assertEqual(self.tree(self.roms), sorted(["switch/Both [v1.3].nsp", "switch/Golf.nsp", "switch/Kart/Kart.xci",
                                                       "switch/Kart/update/Kart Update (v3).nsp", "switch/Whole [v2.0].nsp"]))
        self.assertEqual(list(self.why()), ["Golf [v1.1].nsp"])
        self.assertIn("or the whole game", self.why()["Golf [v1.1].nsp"])

    def test_a_switch_update_never_takes_a_folder_or_picks_between_games(self):
        switch = self.roms / "switch"
        (switch / "Mario").mkdir(parents=True)
        (switch / "Mario" / "notes.txt").write_bytes(b"x")
        for name, tid in (("Mario.nsp", MARIO), ("One.nsp", 0x0100AAAAAAAAA000), ("Two.nsp", 0x0100AAAAAAAAA000)):
            (switch / name).write_bytes(nsp(tid))
        before = self.tree(self.roms)
        self.put("M.nsp", nsp(MARIO + 0x800))
        self.put("T.nsp", nsp(0x0100AAAAAAAAA800))
        self.sweep()
        self.assertEqual(self.tree(self.roms), before)
        self.assertEqual(sorted(self.why()), ["M.nsp", "T.nsp"])

    def test_undo_a_switch_update_then_its_game(self):
        self.put("Mario.nsp", nsp(MARIO))
        self.sweep()
        self.put("Update.nsp", nsp(MARIO + 0x800))
        self.sweep(apply=False)
        self.assertEqual(self.tree(self.roms), ["switch/Mario.nsp"], "a preview moves nothing")
        self.sweep()
        game, update = self.filed()
        with self.assertRaises(SystemExit):
            inbox.undo(game["id"])  # not from under its update
        inbox.undo(update["id"])
        self.assertEqual((self.tree(self.d), self.tree(self.roms)), (["Update.nsp"], ["switch/Mario/Mario.nsp"]))
        inbox.undo(game["id"])
        self.assertEqual(self.tree(self.d), ["Mario.nsp", "Update.nsp"])
        self.assertEqual(list((self.roms / "switch").iterdir()), [], "no empty folder left for RomM to show")

    def test_dropped_on_library(self):
        f = self.tmp / "Desktop" / "Zelda.nes"
        f.parent.mkdir()
        f.write_bytes(NES)
        inbox.organize("auto", [str(f)], apply=True)
        self.assertEqual(self.tree(self.roms), ["nes/Zelda.nes"])


if __name__ == "__main__":
    unittest.main()
