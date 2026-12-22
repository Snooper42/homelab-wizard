"""What is in a console's folder, as games: each one with every file that is its own (a .cue and its .bin tracks, an
.m3u and its discs, a Switch game and its updates, a folder dump), read from what the sheets say and never moved here.

Anything that isn't plainly a game is left where it is: in look (it needs a person, with why) or left (pictures, notes).
"""
import os
import re
import unicodedata
from pathlib import Path

import media_common as mc
from games_file import DISC_NO_RE, SAVE_RE

SHEETS = ("m3u", "cue", "gdi", "ccd", "mds")
JUNK = set("txt nfo xml jpg jpeg png pdf html url db ini dat cfg".split())
ROM = set("""gb gbc gba nds dsi 3ds cci cia cxi 3dsx nes fds unf unif sfc smc fig swc bs st n64 z64 v64 ndd gcm gcz rvz ciso
 iso wbfs wia wad wua wux wud nsp xci nsz xcz nro md gen smd bin 32x sg sms gg cdi chd cso pbp zso pkg a26 a52 a78 j64 jag lnx
 lyx rom xex atr msa stx d64 t64 tap tzx z80 sna adf adz ipf hdf lha pce sgx ws wsc ngp ngc ngpc vb vec min col int zip 7z rar
 dsk cas mx1 mx2 crt prg g64 nib p8 xiso vpk love wasm swf""".split())
PARTS = ROM | JUNK | {"cue", "gdi", "m3u", "ccd", "img", "sub", "mds", "mdf", "sbi", "raw", "wav", "ape"}
# Consoles whose games are discs: a .bin alone there is a track with its sheet gone, not a game.
# By games_file's names, and for the consoles it hasn't, the folders ES-DE, EmuDeck and RomM use.
DISCS = {"psx", "ps2", "psp", "segacd", "saturn", "dc", "ngc", "wii", "ps1", "pcenginecd", "tg-cd", "tg16cd", "turbografx-cd", "3do", "pcfx",
         "neogeocd", "neo-geo-cd", "cdi", "cdimono1", "atarijaguarcd", "xbox"}
# Arcade sets go by their file's name alone (sf2 and sf2ce are two games), and a folder beside one is its hard disk.
ARCADE = {"arcade", "mame", "fbneo", "fba", "neogeo", "neogeoaes", "neogeomvs", "cps", "cps1", "cps2", "cps3", "naomi", "naomi2", "naomigd",
          "atomiswave", "model2", "model3", "mame-advmame", "mame-mame4all", "mame2003", "mame2010", "daphne"}
PICTURES = {"media", "images", "videos", "manuals", "downloaded_images", "downloaded_media"}
NAMELESS = re.compile(r"(side|disk|disc|track|part|tape|cd|game|rom)( ?\w)?$")
# The folders RomM reads inside a game's own (docs.romm.app, Folder structure); games_file.py files updates and DLC in them.
WITH_GAME = {"dlc", "hack", "manual", "mod", "patch", "update", "demo", "translation", "prototype"}
UPDATE = re.compile(r"\bupd(ate)?\b|\bdlc\b|\[v(?!0\])\d+\]")


def fold(s):
    """A name as a drive that ignores case, and a person who skips accents, reads it."""
    return "".join(c for c in unicodedata.normalize("NFKD", str(s)) if not unicodedata.combining(c)).casefold()


def ext(name):
    return name.rsplit(".", 1)[1].lower() if "." in name[1:] else ""


def stem(name):
    """The name without a game file's extension; "Mario Bros." keeps its dot."""
    return name.rsplit(".", 1)[0] if ext(name) in ROM | set(SHEETS) else name


def title(name):
    """What a game is called, for telling two files of one game: no tags, disc number, article or punctuation."""
    t = re.sub(r"\([^)]*\)|\[[^\]]*\]", " ", DISC_NO_RE.sub(" ", fold(name))).replace("&", " and ")
    return " ".join(w for w in re.sub(r"\W+", " ", t.replace("'", "")).split() if w not in ("the", "and"))


class Game:
    """One game: its name, its files (or its one folder, whole), and the franchise folder it was in."""

    def __init__(self, name, parts, group="", whole=False):
        self.name, self.parts, self.group, self.whole = name, [Path(p) for p in parts], group, whole
        self.stays = False

    def places(self, folder):
        """Where each of its files goes in its platform's folder: a set in a folder of the game's name."""
        folder = Path(folder)
        if self.stays:
            return [(p, p) for p in self.parts]
        if not self.whole and len(self.parts) > 1:
            folder = folder / mc.safe_name(self.name)
        return [(p, folder / p.name) for p in self.parts]


class Reader:
    """Reads platforms' folders into games, keeping what it left and why."""

    def __init__(self):
        self.look, self.left = [], []

    def ask(self, why, path):
        self.look.append((why, str(path)))

    def ask_in(self, group, why, path):
        """A question about something inside a franchise folder; in the platform's own folder it is in place already."""
        if group:
            self.ask(why, path)

    def names(self, folder):
        try:
            return sorted(p.name for p in Path(folder).iterdir() if not mc.is_hidden(p))
        except OSError:
            self.ask("It can't be read", folder)
            return []

    def has_files(self, folder):
        """Whether anything is in it; a folder that can't be read is never taken for an empty one."""
        def fail(e):
            raise e
        try:
            return any(not f.startswith(".") for _, _, files in os.walk(str(folder), onerror=fail) for f in files)
        except OSError:
            return True

    def one_game(self, folder):
        """Whether a folder is one game as it is: a dump with its console's own layout, or a folder named as a game."""
        if ext(folder.name) in {"m3u", "cue", "ps3", "pc", "dos", "daphne", "scummvm", "psvita", "wiiu"}:
            return True
        names = self.names(folder)
        if any(n.lower() in WITH_GAME and (folder / n).is_dir() for n in names):
            loose = {title(stem(n)) for n in names if ext(n) in ROM and (folder / n).is_file() and not UPDATE.search(fold(n))}
            if len(loose) == 1:
                return True  # a game with its updates or DLC beside it
        inside = {n.lower() for n in names}
        dump = {"ps3_game", "ps3_disc.sfb", "usrdir", "eboot.pbp", "eboot.bin", "default.xex", "default.xbe", "sce_sys"}
        return bool(inside & dump) or {"code", "content", "meta"} <= inside or any(ext(n) in ("scummvm", "svm") for n in inside)

    def games(self, folder, platform, group=""):
        """The games in folder: loose ones, sets, and those in the franchise folders under it."""
        folder, names, out, files = Path(folder), self.names(folder), [], {}
        held = self.playlist_folders(folder, names)
        for n in names:
            p = folder / n
            if p.is_symlink():
                self.ask_in(group, "It's a link to somewhere else", p)
            elif p.is_dir():
                out += self.in_folder(p, platform, fold(n) in held)
            else:
                files[fold(n)] = n
        sets, used = self.sets(folder, files)
        here = self.join(folder, platform, group, sets + self.singles(folder, platform, files, used, group))
        return out + self.with_saves(folder, files, here, group)

    def with_saves(self, folder, files, games, group):
        """An emulator finds a save by its game's place, so a game with one beside it stays, and so does the save."""
        saves = {fold(SAVE_RE.sub("", n)): n for n in files.values() if SAVE_RE.search(n)}
        for g in games:
            own = {fold(x) for x in [g.name] + [y for p in g.parts for y in (stem(p.name), p.name)]} & set(saves)
            if own:
                g.stays = True
                self.ask_in(group, "It has a save beside it", g.parts[0])
                for k in own:
                    saves.pop(k)
        for n in saves.values():
            self.ask_in(group, "A save, left where it is", folder / n)
        return games

    def playlist_folders(self, folder, names):
        """Folders an .m3u beside them takes its discs from: both stay as they are."""
        held = set()
        for n in names:
            if ext(n) == "m3u" and (folder / n).is_file():
                for ref in read_refs(folder / n):
                    ref = re.sub(r"^(\./)+", "", ref.replace("\\", "/"))
                    if "/" in ref:
                        held.add(fold(ref.split("/")[0]))
        return held

    def in_folder(self, p, platform, held):
        if not self.has_files(p):
            return []
        if held:
            self.ask("A playlist beside it reads its discs", p)
            return []
        if fold(p.name) in PICTURES:
            self.left.append(str(p))
            return []
        if platform in ARCADE or self.one_game(p):
            return [Game(p.name, [p], whole=True)]
        strange = [f for f in self.names(p) if (p / f).is_file() and ext(f) not in PARTS and not SAVE_RE.search(f)]
        if strange:
            self.ask("It has files in it that no game here has", p)
            return []
        mark = len(self.look)
        sub = self.games(p, platform, p.name)
        if not sub and len(self.look) == mark:
            self.ask("Only pictures or notes are in it, and RomM shows it as a game", p)
            return []
        if len(sub) == 1 and len(self.look) == mark and not sub[0].stays and title(sub[0].name) == title(p.name) and all(x.parent == p for x in sub[0].parts):
            return [Game(p.name, [p], whole=True)]  # one game in a folder of its name: as RomM reads it
        if any(not title(g.name) or NAMELESS.match(title(g.name)) for g in sub):
            del self.look[mark:]
            self.ask("Its files don't say which game they are", p)
            return []
        return sub

    def sets(self, folder, files):
        """Each sheet with all it points at; two that share a track are one game."""
        used, sets = set(), []
        for want in SHEETS:
            for key, n in list(files.items()):
                if ext(n) != want or key in used:
                    continue
                if want in ("ccd", "mds"):
                    refs = [stem(n) + e for e in (".img", ".sub", ".mdf") if fold(stem(n) + e) in files]
                else:
                    refs = read_refs(folder / n)
                got, missing = self.follow(folder, files, n, refs)
                used |= {fold(g) for g in got}
                shared = [s for s in sets if set(s[1]) & set(got)]
                for s in shared:
                    sets.remove(s)
                    got = s[1] + [g for g in got if g not in s[1]]
                    missing = missing or s[2]
                sets.append((shared[0][0] if shared else stem(n), got, missing))
        for _, got, missing in sets:
            if missing:
                self.ask("Some of its disc's files are missing", folder / got[0])
        return [(name, got) for name, got, missing in sets if not missing], used

    @staticmethod
    def follow(folder, files, sheet, refs):
        got, todo, missing = [sheet], list(refs), not refs
        while todo:
            ref = todo.pop().replace("\\", "/")
            f = files.get(fold(ref.split("/")[-1]))
            if not f or "/" in ref.lstrip("./"):
                missing = True
            elif f not in got:
                got.append(f)
                if ext(f) in ("cue", "gdi"):
                    todo += read_refs(folder / f)
        return got, missing

    def singles(self, folder, platform, files, used, group):
        out = []
        for key, n in files.items():
            if key in used:
                continue
            e = ext(n)
            if SAVE_RE.search(n):
                continue  # with_saves
            elif e == "sbi" or e in JUNK:
                self.left.append(str(folder / n))
            elif e not in ROM or (e == "bin" and platform in DISCS):
                self.ask_in(group, "It isn't plainly a game", folder / n)
            else:
                out.append((stem(n), [n]))
        return out

    def join(self, folder, platform, group, found):
        """Discs of one game, and a Switch game with its updates, made one."""
        by, out = {}, []
        for name, files in found:
            if platform == "switch":
                base = title(re.sub(r"(?i)\b(update|upd|dlc)\b.*", "", name))
                by.setdefault(("switch", base), []).append((name, files, bool(UPDATE.search(fold(name)))))
            elif platform not in ARCADE and DISC_NO_RE.search(name):
                by.setdefault(("disc", fold(DISC_NO_RE.sub("", name)).strip()), []).append((name, files, False))
            else:
                by.setdefault((name, files[0]), []).append((name, files, False))
        for key, group_of in by.items():
            whole = [x for x in group_of if not x[2]]
            if key[0] == "switch" and (not whole or len(whole) > 1 and len(group_of) > len(whole)):
                for _, files, _ in group_of:
                    for f in files:
                        self.ask_in(group, "An update with no one game to go with", folder / f)
            elif key[0] == "switch" and len(group_of) == len(whole):
                out += [Game(n, [folder / f for f in files], group) for n, files, _ in group_of]
            else:
                name = whole[0][0]
                if key[0] == "disc" and len(group_of) > 1:
                    name = DISC_NO_RE.sub("", name).strip()
                out.append(Game(name, [folder / f for _, files, _ in group_of for f in files], group))
        return out


def read_refs(sheet):
    """The files a .cue, .gdi or .m3u names, as it writes them."""
    try:
        text = Path(sheet).read_bytes().decode("utf-8", "replace")
    except OSError:
        return []
    if ext(sheet.name) == "cue":
        return [a or b for a, b in re.findall(r'(?mi)^\s*FILE\s+(?:"([^"]+)"|(\S+))', text)]
    if ext(sheet.name) == "gdi":
        return [a or b for a, b in re.findall(r'(?m)^[ \t]*\d+[ \t]+\d+[ \t]+\d+[ \t]+\d+[ \t]+(?:"([^"]+)"|(\S+))', text)]
    return [line.strip() for line in text.splitlines() if line.strip() and not line.startswith("#")]
