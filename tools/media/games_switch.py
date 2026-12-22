"""Switch updates and DLC, for the inbox (games_file.py): what an .nsp is, and which game in RomM's folder it goes with.

RomM reads every file loose in roms/switch as a game of its own. An update belongs in {game}/update and DLC in
{game}/dlc (docs.romm.app, Folder structure). What a file is comes from the title ID in its ticket's name, which its
file list holds in the clear; without one, from an ID or the words in its own name.
"""
import re
import struct
import unicodedata

EXT = {".nsp", ".nsz", ".xci", ".xcz"}
KINDS = {"update": "an update", "dlc": "DLC"}
GAME_ID_RE = re.compile(r"\[(01[0-9a-fA-F]{14})\]")
TICKET_RE = re.compile(r"([0-9a-fA-F]{16})[0-9a-fA-F]{16}\.tik")
VERSION_RE = re.compile(r"(?i)[\[(]v(?!0+(\.0+)*[\])])\d[\d.]*[\])]")  # [v1.2], [v65536]; never [v0], a game's own


def ticket_ids(f):
    """The title IDs an .nsp or .nsz has tickets for. None in one without tickets, or one that isn't whole."""
    with open(str(f), "rb") as fh:
        magic, count, size, _ = struct.unpack("<4sIII", fh.read(16).ljust(16, b"\0"))
        if magic != b"PFS0" or count > 10000 or size > 1 << 22:
            return set()
        fh.seek(24 * count, 1)
        names = fh.read(size).decode("utf-8", "replace").split("\0")
    return {int(m.group(1), 16) for m in map(TICKET_RE.fullmatch, names) if m}


def id_kind(tid):
    return {0: "game", 0x800: "update"}.get(tid & 0xFFF, "dlc")


def id_game(tid):
    """The game's own ID, from its, its update's or its DLC's."""
    return (tid - 0x1000 if id_kind(tid) == "dlc" else tid) & ~0xFFF


def title(name):
    """A name to compare by: no tags, nothing after "update" or "DLC", no punctuation (' and \u2019 are one)."""
    name = re.sub(r"\[[^]]*\]|\([^)]*\)", " ", name)
    name = re.sub(r"(?i)\b(update|upd|dlc)\b.*", "", name)
    return "".join(c for c in unicodedata.normalize("NFKD", name).casefold() if c.isalnum())


def look(f):
    """(what it is, its game's ID or None): "game", "update", "dlc", or "" when only a version in its name says it
    may be an update: a whole game at that version is named the same."""
    ids = ticket_ids(f) if f.suffix.lower() in (".nsp", ".nsz") else set()
    ids = ids or {int(x, 16) for x in GAME_ID_RE.findall(f.name)}
    if ids:
        kinds, games = {id_kind(i) for i in ids}, {id_game(i) for i in ids}
        kind = next(k for k in ("game", "update", "dlc") if k in kinds)  # a game with its update in one file is a game
        return kind, games.pop() if len(games) == 1 else None
    if f.suffix.lower() in (".xci", ".xcz"):
        return "game", None  # a cartridge
    if re.search(r"(?i)\bdlc\b", f.stem):
        return "dlc", None
    if re.search(r"(?i)\b(update|upd)\b", f.stem):
        return "update", None
    return ("" if VERSION_RE.search(f.stem) else "game"), None


def files(d):
    return sorted(p for p in d.iterdir() if p.suffix.lower() in EXT and not p.name.startswith(".") and p.is_file())


def games_of(f, folder):
    """The games in Switch's folder that f goes with: by ID when both have one, else by name."""
    if not folder.is_dir():
        return []
    _, gid = look(f)
    by_id, by_name = [], []
    for d in [folder] + sorted(p for p in folder.iterdir() if p.is_dir() and not p.name.startswith(".")):
        for g in files(d):
            kind, own = look(g)
            if kind != "game":
                continue
            if gid and own:
                by_id += [g] if gid == own else []
            elif title(f.stem) and title(f.stem) in (title(g.stem), title(d.name) if d != folder else ""):
                by_name.append(g)
    return by_id or by_name
