"""The inbox: games into RomM's folders, roms/{platform}/, by what each file says it is, never by its name alone.

A game keeps its name as it is ("(USA)", "[!]": RomM reads them) and is never taken apart: a set (.cue with its .bin,
an .m3u and its discs, a game with its updates) goes in whole, as the folder it came in. A download with a save or a
BIOS in it is left as it is. A Switch update or DLC on its own goes in its game's folder (games_switch.py). One in
already goes to the Trash; a different one by the same name waits in Needs a look.
"""
import filecmp
import os
import re
import shutil
import uuid
import zipfile
from pathlib import Path

import games_switch
import media_common as mc

mo = mc.mo
ui = mc.ui

# RomM's folder for each platform, its name, and the other folder names RomM reads as the same platform
# (docs.romm.app, Supported platforms, read Dec 21, 2026): one of those there already is used.
PLATFORMS = {
    "nes": ("NES", ()), "famicom": ("Famicom", ()), "fds": ("Famicom Disk System", ()), "snes": ("SNES", ("sfam", "sfc")),
    "gb": ("Game Boy", ()), "gbc": ("Game Boy Color", ()), "gba": ("Game Boy Advance", ()), "nds": ("Nintendo DS", ()),
    "3ds": ("Nintendo 3DS", ("n3ds",)), "n64": ("Nintendo 64", ()), "ngc": ("GameCube", ("gamecube", "gc")),
    "wii": ("Wii", ()), "switch": ("Switch", ()), "genesis": ("Sega Genesis", ("megadrive", "genesis-slash-megadrive")),
    "sega32": ("Sega 32X", ("sega32x",)), "segacd": ("Sega CD", ("megacd",)), "sms": ("Master System", ("mastersystem", "mark3")),
    "gamegear": ("Game Gear", ()), "saturn": ("Sega Saturn", ()), "dc": ("Dreamcast", ("dreamcast",)),
    "psx": ("PlayStation", ("ps",)), "ps2": ("PlayStation 2", ()), "psp": ("PSP", ()), "tg16": ("TurboGrafx-16", ("pcengine", "turbografx16--1")),
    "lynx": ("Atari Lynx", ("atarilynx",)), "atari2600": ("Atari 2600", ()), "atari7800": ("Atari 7800", ()),
    "neo-geo-pocket": ("Neo Geo Pocket", ("ngp",)), "neo-geo-pocket-color": ("Neo Geo Pocket Color", ("ngpc",)),
}

LOGO = bytes.fromhex("ceed6666cc0d000b")  # Nintendo's, in every Game Boy cartridge
LOGO_GBA = bytes.fromhex("24ffae51699aa221")  # and in every GBA and DS one
N64 = tuple(bytes.fromhex(h) for h in ("80371240", "37804012", "40123780"))

# A cartridge's file: its platform, and where in it the platform's mark is (none: the name has to do, as these
# extensions are nothing else's).
CARTS = {
    ".nes": ("nes", 0, (b"NES\x1a",)), ".fds": ("fds", 0, (b"FDS\x1a", b"\x01*NINTENDO")),
    ".sfc": ("snes", 0, ()), ".smc": ("snes", 0, ()), ".gb": ("gb", 0x104, (LOGO,)), ".gbc": ("gbc", 0x104, (LOGO,)),
    ".gba": ("gba", 4, (LOGO_GBA,)), ".nds": ("nds", 0xC0, (LOGO_GBA,)), ".n64": ("n64", 0, N64), ".z64": ("n64", 0, N64),
    ".v64": ("n64", 0, N64), ".gen": ("genesis", 0x100, (b"SEGA", b" SEGA")), ".md": ("genesis", 0x100, (b"SEGA", b" SEGA")),
    ".32x": ("sega32", 0x100, (b"SEGA",)), ".sms": ("sms", 0, ()), ".gg": ("gamegear", 0, ()), ".pce": ("tg16", 0, ()),
    ".lnx": ("lynx", 0, (b"LYNX",)), ".a26": ("atari2600", 0, ()), ".a78": ("atari7800", 1, (b"ATARI7800",)),
    ".ngp": ("neo-geo-pocket", 0, (b"COPYRIGHT BY SNK", b" LICENSED BY SNK")),
    ".ngc": ("neo-geo-pocket-color", 0, (b"COPYRIGHT BY SNK", b" LICENSED BY SNK")),
}
# Ones that come with updates and extras of their own: more than one file is one game.
SETS = {".3ds": ("3ds", 0x100, (b"NCSD",)), ".cci": ("3ds", 0x100, (b"NCSD",)), ".cia": ("3ds", 0, (b"\x20\x20\x00\x00",)),
        ".nsp": ("switch", 0, (b"PFS0",)), ".nsz": ("switch", 0, (b"PFS0",)), ".xci": ("switch", 0x100, (b"HEAD",)),
        ".xcz": ("switch", 0x100, (b"HEAD",)), ".wbfs": ("wii", 0, (b"WBFS",))}
SINGLE_DISC = {".iso", ".gcm", ".rvz", ".wia", ".chd", ".cso", ".pbp"}  # a whole disc in one file
UNREADABLE = (".chd", ".cso", ".pbp")  # packed: nothing in it can be read plainly
TRACKS = {".bin", ".img"}  # a disc's data, beside the sheet that says how to read it
SHEETS = {".cue", ".gdi", ".ccd"}
SET_EXT = SHEETS | TRACKS | {".m3u", ".sub", ".wbf1", ".wbf2", ".wbf3"}
JUNK = {".nfo", ".txt", ".sfv", ".md5", ".sha1", ".url", ".diz", ".html", ".htm", ".jpg", ".jpeg", ".png", ".gif", ".webp"}

SAVE_RE = re.compile(r"(?i)\.(sav|srm|dsv|eep|sra|fla|mcr|mcd|mpk|vmu|ps2|state\d*|st\d)$")
BIOS_RE = re.compile(r"(?i)\bbios\b|_bios|bios_|^scph\d|^syscard|^disksys|^dc_(boot|flash)|^(prod|title)\.keys$|^firmware\.bin$")
DISC_NO_RE = re.compile(r"(?i)[\s._-]*[(\[]?\b(dis[ck]|cd|dvd)[\s._-]*([0-9]{1,2}|[a-d])\b(\s*of\s*\d+)?[)\]]?")
# For a disc no plain reading tells apart (a compressed .chd or .cso, an .pbp): only a name that says it.
NAMED = [("ps2", r"\bps2\b|playstation\s*2"), ("psp", r"\bpsp\b|playstation\s*portable"), ("psx", r"\bps1\b|\bpsx\b|\bpsone\b|playstation(?!\s*(\d|portable|vita))"),
         ("dc", r"\bdreamcast\b"), ("segacd", r"\b(sega|mega)[\s-]*cd\b"), ("saturn", r"\bsega[\s-]*saturn\b|[(\[]saturn[)\]]")]


# ============================================================== where they go
def roms():
    """RomM's roms folder, when it's there: no RomM, or its drive out, and no download is a game."""
    p = mc.expand(mc.cfg("games", "library"))
    return p if p and p.is_dir() else None


def slug_of(folder):
    """RomM's platform for a folder's name, by any name RomM reads as it; one not in PLATFORMS as it is."""
    name = folder.casefold()
    return next((slug for slug, (_, others) in PLATFORMS.items() if name == slug or name in others), name)


def platform_dir(slug):
    """The platform's folder: the one there already, by any name RomM reads as it, else a new one by RomM's own."""
    have = {p.name.casefold(): p for p in roms().iterdir() if p.is_dir()}
    for name in (slug,) + PLATFORMS[slug][1]:
        if name in have:
            return have[name]
    return roms() / slug


# ============================================================== what a file is
def _at(f, offset, size):
    with open(str(f), "rb") as fh:
        fh.seek(offset)
        return fh.read(size)


def _marked(f, table):
    """The platform a file is for by its extension in table, when the platform's mark is in it."""
    slug, offset, marks = table[f.suffix.lower()]
    if not marks:
        return slug if f.stat().st_size >= 1024 else ""
    head = _at(f, offset, 32)
    return slug if any(head.startswith(m) for m in marks) else ""


def _cnf(f, start, size):
    """A PlayStation disc's SYSTEM.CNF, by its ISO 9660 folder: the first PlayStation's says BOOT, the second's BOOT2."""
    def sector(n, count=1):
        return b"".join(_at(f, (n + i) * size + start, 2048) for i in range(count))
    top = sector(16)
    lba, length = int.from_bytes(top[158:162], "little"), int.from_bytes(top[166:170], "little")
    listing = sector(lba, min(length // 2048 + 1, 32))
    at = listing.find(b"SYSTEM.CNF")
    if at < 33:
        return b""
    return sector(int.from_bytes(listing[at - 31:at - 27], "little"))


def disc_platform(f):
    """The console a disc image is for, by what every disc of its says in its first sectors; "" when it's no game's."""
    head = _at(f, 0, 0x60)
    if head[0x1C:0x20] == b"\xc2\x33\x9f\x3d":
        return "ngc"
    if head[0x18:0x1C] == b"\x5d\x1c\x9e\xa3":
        return "wii"
    if head[:4] in (b"RVZ\x01", b"WIA\x01"):
        return {1: "ngc", 2: "wii"}.get(int.from_bytes(head[0x48:0x4C], "big"), "")
    for mark, slug in ((b"SEGA SEGASATURN", "saturn"), (b"SEGA SEGAKATANA", "dc"), (b"SEGADISCSYSTEM", "segacd")):
        if head[:16].startswith(mark) or head[16:32].startswith(mark):
            return slug
    # An ISO 9660 disc says whose system it is for in sector 16: plain, or raw with the sector's own header first.
    for start, size in ((0, 2048), (24, 2352), (16, 2352)):
        top = _at(f, 16 * size + start, 40)
        if top[1:6] != b"CD001":
            continue
        system = top[8:40].strip()
        if system == b"PSP GAME":
            return "psp"
        if system == b"PLAYSTATION":
            cnf = _cnf(f, start, size)
            return "ps2" if b"BOOT2" in cnf else "psx"
    return ""


def named_platform(text):
    said = [slug for slug, pattern in NAMED if re.search("(?i)" + pattern, text.replace("_", " ").replace(".", " "))]
    return said[0] if len(said) == 1 else ""


def asked_for(item):
    """The platform of a game ROMarrNG fetched, by the folder it put it in: each console's own, inside its own. Only
    for a file nothing can be read from; what's in a file counts before where it is."""
    folders = {str(mc.expand(f)) for f in mc.cfg("inbox", "app_folders") or []}
    at = item.parent
    slug = slug_of(at.name) if str(at) in folders and str(at.parent) in folders else ""
    return slug if slug in PLATFORMS else ""


def zipped_platform(f):
    """The platform of a .zip that is one cartridge's file, which RomM and its players open as it is. By its name
    alone: nothing is unpacked to look."""
    try:
        with zipfile.ZipFile(str(f)) as z:
            inside = [i for i in z.infolist() if not i.is_dir() and "__MACOSX" not in i.filename and Path(i.filename).suffix.lower() not in JUNK]
            if len(inside) != 1:
                return ""
            ext = Path(inside[0].filename).suffix.lower()
            if ext not in CARTS or BIOS_RE.search(Path(inside[0].filename).name):
                return ""
            slug, offset, marks = CARTS[ext]
            with z.open(inside[0]) as fh:
                head = fh.read(offset + 32)[offset:]
            return slug if not marks or any(head.startswith(m) for m in marks) else ""
    except (OSError, zipfile.BadZipFile, RuntimeError, NotImplementedError, EOFError):
        return ""


def platform_of(f, name=""):
    """The platform one file is a game for, or "": told by what's in it, or for a disc nothing can be read from, by
    a name that says it (its own, or name, its download's)."""
    ext = f.suffix.lower()
    try:
        if BIOS_RE.search(f.name):
            return ""
        if ext == ".zip":
            return zipped_platform(f)
        if ext in CARTS:
            return _marked(f, CARTS)
        if ext in SETS:
            return _marked(f, SETS)
        if ext in UNREADABLE:
            return named_platform(f.stem) or named_platform(name)
        if ext in SINGLE_DISC or ext in TRACKS:
            return disc_platform(f)
    except OSError:
        pass
    return ""


# ============================================================== what a download is
class Find:
    """A download's games: each (path, platform) to go in as it is, or why they can't be filed."""

    def __init__(self, games=(), why=""):
        self.games, self.why = list(games), why


def find(item):
    """What games a download is, or None when it's none: a file, or a folder of them, or one game in many files."""
    if roms() is None or item.is_symlink():
        return None
    return _loose(item) if item.is_file() else _folder(item)


def _by_folder(f, item):
    return asked_for(item) if f.suffix.lower() in UNREADABLE and not BIOS_RE.search(f.name) else ""


def _loose(f):
    if f.suffix.lower() in SET_EXT:
        return None  # one piece of a set, loose: nothing says which others are its own
    slug = platform_of(f) or _by_folder(f, f)
    if not slug:
        return None
    beside = [p for p in f.parent.iterdir() if p != f and p.stem == f.stem and p.suffix.lower() in SET_EXT]
    if beside or (DISC_NO_RE.search(f.stem) and f.suffix.lower() in SINGLE_DISC):
        return Find(why="It's one part of a game. Put all its parts in one folder, and it's filed whole.")
    return Find([(f, slug)])


def _folder(item):
    everything = [p for p in item.rglob("*") if not p.is_dir() or p.is_symlink()]
    if any(p.is_symlink() for p in everything):
        return None  # Decypharr's links
    files = [f for f in everything if not mc.is_hidden(f) and f.suffix.lower() not in JUNK]
    known = {f: platform_of(f, item.name) or _by_folder(f, item) for f in files}
    games = {f: slug for f, slug in known.items() if slug}
    if not games:
        return None
    ext = {f.suffix.lower() for f in games}
    if ext <= TRACKS and not any(f.suffix.lower() in SHEETS for f in files):
        return None  # a disc's data with nothing to say how to read it
    if any(SAVE_RE.search(f.name) for f in files) or any(BIOS_RE.search(p.name) for f in files for p in (f, f.parent)):
        return Find(why="It has saves or BIOS files in it, which Library leaves alone. File it by hand.")
    alone = set(CARTS) | {".zip"}
    if len(games) == len(files) and (ext <= alone or len(files) == 1):
        return Find(sorted(games.items()))  # cartridges, each a game of its own; or one game and its notes
    slugs = set(games.values())
    if len(slugs) > 1:
        return Find(why="It has games for more than one system. Put each in a folder of its own.")
    if slugs == {"switch"} and len(games) == len(files) and all(games_switch.look(f)[0] in games_switch.KINDS for f in games):
        return Find(sorted(games.items()))  # updates and DLC without their game: each goes to it
    discs = {DISC_NO_RE.sub("", f.stem).casefold().strip() for f in files if f.suffix.lower() in SHEETS | SINGLE_DISC}
    if len(discs) > 1 and not any(f.suffix.lower() == ".m3u" for f in files):
        return Find(why="It has several games in it. Put each in a folder of its own.")
    return Find([(item, slugs.pop())])


# ============================================================== filing
def same(a, b):
    """Whether two files, or two folders whole, hold the same."""
    if a.is_file() != b.is_file():
        return False
    if a.is_file():
        return a.stat().st_size == b.stat().st_size and filecmp.cmp(str(a), str(b), shallow=False)

    def listed(d):
        return sorted(p.relative_to(d).as_posix() for p in d.rglob("*") if p.is_file() and not mc.is_hidden(p))
    names = listed(a)
    return names == listed(b) and all(same(a / n, b / n) for n in names)


def move_whole(src, dst):
    """A game's folder into the library in one step: renamed on one drive; across two, copied beside its place under
    a hidden name, read back, and given its name only then, the download's own going to the Trash."""
    dst.parent.mkdir(parents=True, exist_ok=True)
    if mc.same_volume(src, dst.parent):
        os.rename(str(src), str(dst))
        return
    part = dst.with_name(".tidy-new-" + uuid.uuid4().hex[:8])
    try:
        shutil.copytree(str(src), str(part))
        if not same(src, part):
            raise OSError("the copy came out different")
        os.rename(str(part), str(dst))
    finally:
        if part.exists():
            shutil.rmtree(str(part), ignore_errors=True)  # our own unfinished copy
    mc.trash(src)


def room_for(path, folder):
    size = mc.folder_size(path) if path.is_dir() else path.stat().st_size
    at = folder if folder.is_dir() else roms()
    return mc.same_volume(path, at) or shutil.disk_usage(str(at)).free > size + 1024 ** 3


NO_GAME = "It's %s for a Switch game that isn't in Games yet. It's filed once the game is."


def with_its_game(f, folder):
    """Where a Switch file goes: (its place, the game to put in a folder of its own first or None, why not)."""
    kind, _ = games_switch.look(f)
    if kind == "game":
        own = folder / f.stem / f.name  # in already, in the folder an update gave it
        return own if own.is_file() else folder / f.name, None, ""
    hits = games_switch.games_of(f, folder)
    if not kind:
        if not hits:
            return folder / f.name, None, ""
        return None, None, "It may be an update for %s, or the whole game. Put it in the game's update folder if it's an update." % hits[0].stem
    if not hits:
        return None, None, NO_GAME % games_switch.KINDS[kind]
    if len(hits) > 1:
        return None, None, "It's %s, and Games has more than one %s for Switch." % (games_switch.KINDS[kind], hits[0].stem)
    game = hits[0]
    if game.parent != folder:
        return game.parent / kind / f.name, None, ""
    own = folder / game.stem
    if own.exists():
        return None, None, "It's %s for %s, and Games has a folder by that name without the game in it." % (games_switch.KINDS[kind], game.stem)
    return own / kind / f.name, game, ""


def game_came(item, why):
    """Whether a Switch update left waiting for its game can be filed now."""
    if why not in {NO_GAME % k for k in games_switch.KINDS.values()} or roms() is None:
        return False
    found = find(item)
    return bool(found) and any(slug == "switch" and with_its_game(f, platform_dir(slug))[0] for f, slug in found.games)


def file_games(found, apply):
    """Put a download's games in their platforms' folders. (all went, a result as the engines give it.)"""
    res = {"filed": [], "moved": [], "discarded": [], "why": found.why, "platforms": []}
    if found.why:
        ui.warn(found.why)
        return False, res
    for path, slug in found.games:
        folder = platform_dir(slug)
        dest, loose, why = folder / path.name, None, ""
        if slug == "switch" and path.is_file():
            dest, loose, why = with_its_game(path, folder)
        if not apply:
            ui.kv(path.name, why or "→ Games › " + " › ".join([PLATFORMS[slug][0]] + list(dest.relative_to(folder).parts[:-1])))
            continue
        if why:
            pass
        elif dest.exists():
            if same(path, dest):
                mc.trash(path)
                res["discarded"].append(str(path))
                ui.ok(mc.trash_words("%s is in Games already; the download went to %TRASH%") % path.name)
                continue
            why = "Games has a different %s for %s already." % (path.name, PLATFORMS[slug][0])
        elif not room_for(path, folder):
            why = "There isn't room for it on the games' drive."
        else:
            try:
                if loose:
                    mc.move_file(loose, folder / loose.stem / loose.name)
                (move_whole if path.is_dir() else mc.move_file)(path, dest)
            except OSError as e:
                why = "It couldn't be moved (%s)." % (e.strerror or e)
        if why:
            res["why"] = why
            ui.warn("%s: %s" % (path.name, why))
            continue
        res["filed"].append(str(dest))
        res["moved"].append([str(path), str(dest)])
        res["platforms"].append(slug)
        ui.ok("Filed %s in %s" % (path.name, PLATFORMS[slug][0]))
    return not res["why"], res


def describe(item, res, work):
    """What I did today's line for a download's games, and what Undo needs: each one's old place and its new. From a
    zip, unpacked in work, the old place is a folder of the zip's name (item) beside where it was."""
    item, work = Path(item), Path(work)
    moved = [[str(item / Path(a).relative_to(work)) if Path(a) != work else str(item), b] for a, b in res["moved"]]
    names = [Path(f) for f in res["filed"]]
    slugs = sorted(set(res["platforms"]))
    one = len(names) == 1
    title = (names[0].name if names[0].is_dir() else names[0].stem) if one else "%s · %d games" % (item.name, len(names))
    where = "Games" + (" › " + PLATFORMS[slugs[0]][0] if len(slugs) == 1 else "")
    return {"id": uuid.uuid4().hex[:12], "kind": "games", "title": title, "where": where, "did": ["filed under its own name" if one else "filed under their own names"],
            "from": str(item), "files": res["filed"], "moved": moved, "undo": True}


def put_back(moved):
    """Undo's half for games: each back in its old place, whole; only from RomM's folder into an inbox folder, as
    the record comes from under data/. What went back, as paths."""
    root, back = roms(), []
    for src, at in ((Path(a), Path(b)) for a, b in moved):
        if not root or not mc.inside(at, [root]) or not mc.inside(src, mc.inbox_roots()):
            mc.die("%s can't be put back from here: it isn't from an inbox folder into Games" % at.name)
        own = at.parent / at.stem
        if not at.exists() and at.suffix.lower() in games_switch.EXT and (own / at.name).is_file() and len(list(own.iterdir())) == 1:
            at = own / at.name  # a Switch game given a folder for an update that has gone again
        if not at.exists():
            continue
        dest = mc.unique_path(src)
        (move_whole if at.is_dir() else mc.move_file)(at, dest)
        back.append(str(dest))
        if at.parent.name in games_switch.KINDS or at.parent == own:
            try:
                at.parent.rmdir()  # only when it's empty
            except OSError:
                pass
    return back
