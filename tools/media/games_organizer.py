#!/usr/bin/env python3
"""Games already on the drive, put the way RomM reads them: roms/{platform}/{game}.

    games_organizer.py organize [FOLDER…] [--apply]   a preview, or the moves
    games_organizer.py undo [--apply]                 every move put back, newest first

RomM reads a folder inside a platform as one game, so games kept by franchise (gba/Mario/…) show as one game called
"Mario". organize lifts each out, sets whole, and keeps which franchise it was in for RomM's collections. FOLDER is a
copy of another machine's games on the same drive (an EmuDeck card's Emulation folder): its games come in too, and its
copy of a game wins, except one that is empty, much smaller, short a disc, or marked as a hack. Its BIOS files go to
bios/{platform}.

Nothing is thrown away: a game another copy replaced waits in games/.replaced, and every move is written down before it
is made, so undo works after a crash or a pulled cable too. Names never change, and saves are never moved."""
import os
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
if str(HERE) not in sys.path:
    sys.path.insert(0, str(HERE))

import games_file  # noqa: E402
import media_common as mc  # noqa: E402
from games_units import ARCADE, ROM, Reader, ext, fold, odd_tags, stem, title  # noqa: E402

ui = mc.ui

RECORD = ".romm-filing"    # in games/: moves.tsv (old, new) and franchises.tsv (platform, franchise, game)
REPLACED = ".replaced"
# One console by several names, beyond games_file's: the ones ES-DE and EmuDeck use.
MORE = [{"psx", "ps1", "ps", "playstation"}, {"jaguar", "atarijaguar"}, {"psvita", "vita"}, {"nds", "ds"}, {"snes", "snesna"}]
# EmuDeck's folders under roms/ that aren't a console's.
NOT_CONSOLES = set("""steam desktop emulators cloud remoteplay generic-applications epic lutris android androidapps androidgames
 windows windows9x windows3x pc ports moonlight emulation kodi""".split())
# BIOS files by the names emulators ask for: the platform, and the size when two consoles share a name.
BIOS = {
    "gba_bios.bin": "gba", "gb_bios.bin": "gb", "dmg_boot.bin": "gb", "gbc_bios.bin": "gbc", "cgb_boot.bin": "gbc",
    "bios7.bin": "nds", "bios9.bin": "nds", "dc_boot.bin": "dc", "dc_flash.bin": "dc", "bios_cd_u.bin": "segacd", "bios_cd_e.bin": "segacd",
    "bios_cd_j.bin": "segacd", "sega_101.bin": "saturn", "mpr-17933.bin": "saturn", "saturn_bios.bin": "saturn", "lynxboot.img": "lynx",
    "disksys.rom": "fds", "syscard1.pce": "tg16", "syscard2.pce": "tg16", "syscard3.pce": "tg16", "7800 bios (u).rom": "atari7800",
    "bios.gg": "gamegear", "bios_e.sms": "sms", "bios_u.sms": "sms", "bios_j.sms": "sms",
}
SCPH = {512 * 1024: "psx", 4 * 1024 * 1024: "ps2"}


def names_of(platform):
    """Every folder name RomM reads as this console."""
    p = platform.casefold()
    for slug, (_, others) in games_file.PLATFORMS.items():
        if p == slug or p in others:
            found = {slug, *others}
            break
    else:
        found = {p}
    return found.union(*(s for s in MORE if s & found))


def bios_platform(f):
    name = f.name.casefold()
    if name in BIOS:
        return BIOS[name]
    if name.startswith(("scph", "ps1", "ps2")) and ext(name) == "bin":
        return SCPH.get(f.stat().st_size, "")
    return ""


class Plan:
    """What organize would do: moves, each a game's (old, new) pairs that go together or not at all."""

    def __init__(self):
        self.moves, self.platforms, self.franchises, self.examples = [], [], [], []
        self.reader = Reader()


class Organizer:
    def __init__(self, sources=(), stamp=None):
        self.roms = games_file.roms()
        if self.roms is None:
            raise mc.Expected("RomM's games folder isn't there: is its drive plugged in?")
        self.games = self.roms.parent
        self.top = self.games.parent
        self.record = self.games / RECORD
        self.log = self.record / "moves.tsv"
        self.aside = self.games / REPLACED / (stamp or time.strftime("%Y%m%d-%H%M%S"))
        self.sources = [self.source(Path(s)) for s in sources]
        self.failed = []

    def source(self, folder):
        folder = Path(os.path.realpath(str(folder)))
        if not folder.is_dir():
            raise mc.Expected("%s isn't there." % folder)
        if folder == Path(os.path.realpath(str(self.games))) or mc.inside(folder, [self.games]) or mc.inside(self.games, [folder]):
            raise mc.Expected("%s is in the games folder already." % folder)
        if not mc.same_volume(folder, self.games):
            raise mc.Expected("%s is on another drive. Copy it onto the games' drive first." % folder)
        # A copy still being made, or one a compare found damaged (its record is beside it), is never filed.
        for at in [folder] + list(folder.parents):
            state = at.with_name(at.name + "-info") / "copy-state.txt" if at.name else None
            if state and state.is_file() and state.read_text(encoding="utf-8").strip() not in ("copied", "compared"):
                raise mc.Expected("The copy in %s isn't finished, or didn't match. Copy it again first." % at.name)
        return folder

    def rel(self, p):
        return Path(p).relative_to(self.top).as_posix()

    # ---------------------------------------------------------- the plan
    def plan(self):
        plan = Plan()
        have = {n.casefold(): self.roms / n for n in plan.reader.names(self.roms) if (self.roms / n).is_dir()}
        homes, taken = {}, set()

        def home(platform):
            """The console's one folder: of the names it has here, the one with the most in it."""
            here = [k for k in have if k in names_of(platform)]
            if not here:
                return self.roms / platform
            return have[max(here, key=lambda k: (sum(len(f) for _, _, f in os.walk(str(have[k]))), k == platform, k))]
        for k, d in have.items():
            homes.setdefault(home(k), ([], []))[0].append(d)
        for k, d in self.consoles(plan):
            homes.setdefault(home(k), ([], []))[1].append(d)
        for folder in sorted(homes):
            self.platform(plan, folder, *homes[folder], taken)
        for source in self.sources:
            self.bios(plan, source, home, taken)
        return plan

    def consoles(self, plan):
        """Each console's folder in the other machine's copy: those in a folder called roms."""
        found = []
        for source in self.sources:
            for at, dirs, files in os.walk(str(source)):
                at = Path(at)
                dirs[:] = sorted(d for d in dirs if not d.startswith(".") and d.lower() != "steamapps")
                if at.name.lower() == "roms":
                    for d in dirs:
                        if d.lower() in NOT_CONSOLES:
                            plan.reader.left.append(str(at / d))
                        else:
                            found.append((d.casefold(), at / d))
                    dirs[:] = []
                elif not any("bios" in part.lower() for part in at.relative_to(source).parts):
                    for f in files:
                        if not f.startswith(".") and ext(f) in ROM - {"bin", "zip", "7z", "rar", "rom"}:
                            plan.reader.ask("A game outside the roms folder", at / f)
        return found

    def platform(self, plan, folder, mine, theirs, taken):
        key, ask = folder.name.casefold(), plan.reader.ask
        old = [g for d in mine for g in plan.reader.games(d, key)]
        new = []
        for g in (g for d in theirs for g in plan.reader.games(d, key)):
            if g.size():
                new.append(g)
            else:
                ask("The other copy's file is empty", g.parts[0])
        goes, held = {}, []   # goes: the index of a game here -> the one that takes its place
        for n in new:
            for i, o in enumerate(old):
                if not same_game(n, o, key):
                    continue
                why = worse(n, o)
                if why:
                    ask("Not replaced: " + why, n.parts[0])
                    held.append(n)
                elif fold(stem(n.name)) == fold(stem(o.name)) or not odd_tags(n.name) and not odd_tags(o.name):
                    goes[i] = n
                else:
                    ask("Maybe a game you have, so both are kept", n.parts[0])
        new = [n for n in new if not any(n is h for h in held)]
        goes = {i: n for i, n in goes.items() if not any(n is h for h in held)}
        blocked, placed = set(), []
        for fresh, games in ((True, new), (False, [o for i, o in enumerate(old) if i not in goes])):
            for g in games:
                pairs = g.places(folder)
                moves = [(a, b) for a, b in pairs if a != b]
                leaving = {fold(p) for i, n in goes.items() if id(n) not in blocked for p in old[i].parts}
                if any(fold(b) in taken or os.path.lexists(str(b)) and fold(b) not in leaving for _, b in moves):
                    ask("Another has its name already", moves[0][0])
                    blocked.add(id(g))
                    continue
                taken.update(fold(b) for _, b in pairs)
                placed.append((fresh, g, pairs, moves))
        count = {"added": 0, "replaced": 0, "lifted": 0}
        for fresh, g, pairs, moves in placed:
            away = [i for i, n in goes.items() if n is g]
            gone = [(p, self.aside / p.relative_to(self.games)) for i in away for p in old[i].parts]
            if gone + moves:
                plan.moves.append(gone + moves)
                plan.examples.append((self.rel(moves[0][0]), self.rel(moves[0][1])) if moves else None)
            count["added"] += fresh
            count["replaced"] += len(away)
            count["lifted"] += bool(moves) and not fresh
            group = g.group if not fresh else next((old[i].group for i in away if old[i].group), g.group)
            if group and moves:
                plan.franchises.append((folder.name, group, self.rel(pairs[0][1] if len(pairs) == 1 else pairs[0][1].parent)))
        if old or new:
            slug = next((s for s in games_file.PLATFORMS if s in names_of(key)), key)
            plan.platforms.append(dict(count, folder=folder.name, name=games_file.PLATFORMS.get(slug, (folder.name,))[0], games=len(placed)))

    def bios(self, plan, source, home, taken):
        for f in mc.walk_files(source):
            if not any("bios" in part.lower() for part in f.relative_to(source).parts[:-1]) or f.is_symlink():
                continue
            slug = bios_platform(f)
            if not slug:
                continue
            dest = self.games / "bios" / home(slug).name / f.name
            if fold(dest) in taken:
                continue
            taken.add(fold(dest))
            if not dest.exists():
                plan.moves.append([(f, dest)])
            elif not games_file.same(f, dest):
                plan.reader.ask("Another BIOS has its name already", f)

    # ---------------------------------------------------------- the moves
    def apply(self, plan):
        """Makes the plan's moves, writing each down first. Returns how many games and BIOS files went."""
        self.record.mkdir(parents=True, exist_ok=True)
        went = 0
        with ui.progress(len(plan.moves), "Filing games") as bar:
            for pairs in plan.moves:
                if self.move(pairs):
                    went += 1
                else:
                    self.failed.append(self.rel(pairs[-1][0]))
                bar.update(1)
        self.clear_empty(plan)
        moved = [f for f in plan.franchises if (self.top / f[2]).exists()]
        if moved:
            with open(str(self.record / "franchises.tsv"), "a", encoding="utf-8", errors="surrogateescape") as f:
                f.write("".join("\t".join(row) + "\n" for row in moved))
        return went

    def move(self, pairs):
        """One game, every file of it or none; never onto something that is there."""
        leaving = {fold(a) for a, _ in pairs}
        if any(not os.path.lexists(str(a)) or "\t" in str(a) + str(b) or "\n" in str(a) + str(b) for a, b in pairs):
            return False
        if any(os.path.lexists(str(b)) and fold(b) not in leaving for _, b in pairs):
            return False
        with open(str(self.log), "a", encoding="utf-8", errors="surrogateescape") as f:
            f.write("".join("%s\t%s\n" % (self.rel(a), self.rel(b)) for a, b in pairs))
            f.flush()
            os.fsync(f.fileno())
        done = []
        try:
            for a, b in pairs:
                b.parent.mkdir(parents=True, exist_ok=True)
                rename(a, b)
                done.append((a, b))
        except OSError:
            for a, b in reversed(done):
                try:
                    rename(b, a)
                except OSError:
                    ui.to_log("NOTE   %s is still in its new place: undo puts it back" % b)
            return False
        return True

    def clear_empty(self, plan):
        """Franchise folders with nothing left, and a console's second name with nothing in it, set aside: RomM
        would show the first as games, and the inbox could file into the second."""
        reader = Reader()
        folders = [d for d in self.roms.iterdir() if d.is_dir() and not mc.is_hidden(d)]
        for d in folders:
            for sub in [s for s in d.iterdir() if s.is_dir() and not mc.is_hidden(s)]:
                if not reader.has_files(sub):
                    self.move([(sub, self.aside / "empty-folders" / d.name / sub.name)])
        for d in folders:
            twin = any(o != d and o.name.casefold() in names_of(d.name) and reader.has_files(o) for o in folders)
            if twin and not reader.has_files(d):
                self.move([(d, self.aside / "empty-folders" / "consoles" / d.name)])

    def undo(self, apply):
        """Every move put back, newest first. (put back, not put back); those stay in the record."""
        if not self.log.is_file():
            raise mc.Expected("There's nothing to undo.")
        lines = self.log.read_text(encoding="utf-8", errors="surrogateescape").splitlines()
        moves = [line.split("\t") for line in reversed(lines) if line.count("\t") == 1]
        moves = [(self.top / a, self.top / b) for a, b in moves]
        if any(not mc.inside(p, [self.top]) for pair in moves for p in pair):
            raise mc.Expected("The record of moves names a folder outside the games' drive, so nothing was put back.")
        if not apply:
            return sum(os.path.lexists(str(b)) for _, b in moves), 0
        back = stuck = 0
        aside = {a: b for a, b in moves}
        for a, b in moves:
            if not os.path.lexists(str(b)):
                continue  # written down, and never made
            if os.path.lexists(str(a)) and b in aside and not os.path.lexists(str(aside[b])):
                continue  # cut off before the game in its place was set aside: never made either
            try:
                if os.path.lexists(str(a)):
                    raise FileExistsError(str(a))
                a.parent.mkdir(parents=True, exist_ok=True)
                rename(b, a)
                back += 1
            except OSError:
                stuck += 1
        if not stuck:
            stamp = time.strftime("%Y%m%d-%H%M%S")
            for name in ("franchises.tsv", "moves.tsv"):
                if (self.record / name).exists():
                    os.rename(str(self.record / name), str(mc.unique_path(self.record / ("%s.undone-%s" % (name, stamp)))))
        return back, stuck


def same_game(a, b, platform):
    if fold(stem(a.name)) == fold(stem(b.name)):
        return True
    return platform not in ARCADE and bool(title(a.name)) and title(a.name) == title(b.name)


def worse(new, old):
    """Why the other machine's copy shouldn't take this one's place, or ""."""
    if old.discs() - new.discs():
        return "the other copy has fewer discs"
    if {ext(p.name) for p in new.parts} == {ext(p.name) for p in old.parts} and new.size() < old.size() / 2:
        return "the other copy is much smaller"
    return ""


def rename(a, b):
    """A rename on one drive, with the ._ file a Mac keeps beside it on exFAT."""
    if os.path.lexists(str(b)):
        raise FileExistsError(str(b))
    os.rename(str(a), str(b))
    x, y = (p.with_name("._" + p.name) for p in (Path(a), Path(b)))
    try:
        if x.is_file() and not y.exists():
            os.rename(str(x), str(y))
    except OSError:
        pass  # it holds the Finder's notes, never the game


def organize(sources, apply):
    ui.title("Games", "into RomM's folders" + ("" if apply else " (preview)"))
    o = Organizer(sources)
    plan = o.plan()
    went = o.apply(plan) if apply else 0
    for p in plan.platforms:
        said = [w % p[k] for k, w in (("added", "%d in"), ("replaced", "%d replaced"), ("lifted", "%d out of franchise folders")) if p[k]]
        ui.kv(p["name"], " · ".join(said) or "%d, as they are" % p["games"])
    why = {}
    for reason, path in plan.reader.look:
        why.setdefault(reason, []).append(path)
    for reason, paths in why.items():
        ui.warn("%s: %d" % (reason, len(paths)))
    if o.failed:
        ui.warn("%d couldn't be moved, and are where they were" % len(o.failed))
    if apply:
        ui.ok("Filed %s of %s" % (mc.fmt_n(went), mc.fmt_n(len(plan.moves))))
    ui.result(action="organize", ok=not o.failed, media="games", applied=apply, moves=len(plan.moves), moved=went, platforms=plan.platforms,
              examples=[list(e) for e in plan.examples if e][:20], look=[{"why": r, "paths": p[:50], "n": len(p)} for r, p in why.items()],
              failed=o.failed[:50], franchises=len({f[1] for f in plan.franchises}), replaced=str(o.aside) if o.aside.is_dir() else "")


def undo(apply):
    ui.title("Games", "putting them back" + ("" if apply else " (preview)"))
    back, stuck = Organizer().undo(apply)
    if stuck:
        ui.warn("%d couldn't be put back: something is in their old place" % stuck)
    ui.say("%d put back" % back if apply else "%d would be put back" % back)
    ui.result(action="undo", ok=not stuck, media="games", applied=apply, restored=back if apply else 0, would_restore=0 if apply else back, stuck=stuck)


def main():
    ap = mc.base_parser("games_organizer.py", __doc__, ["organize", "undo"])
    args = ap.parse_args()
    mc.begin(args, "games", "games " + args.action)
    if args.action == "undo":
        undo(args.apply)
    else:
        organize(args.paths, args.apply)


if __name__ == "__main__":
    os.environ.setdefault("PYTHONIOENCODING", "utf-8")
    mc.run_main(main)
