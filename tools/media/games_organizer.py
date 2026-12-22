#!/usr/bin/env python3
"""Games already on the drive, put the way RomM reads them: roms/{platform}/{game}.

  python3 games_organizer.py status    where things stand (--json for an app)
  python3 games_organizer.py scan      what filing would move, and what needs a person; changes nothing
  python3 games_organizer.py file      file them (--apply; without it, a preview)
  python3 games_organizer.py undo      put back what the last filing moved (--apply)
  python3 games_organizer.py bios PATH…  add the BIOS files RomM knows from a folder or a zip (--apply); with no PATH,
                                       which consoles have theirs

RomM reads a folder inside a platform as one game, so games kept by franchise (gba/Mario/…) show as one game called
"Mario". Filing lifts each out, a set whole (games_units.py), and gives a loose set a folder of its own. A game's files
are never renamed, opened or thrown away, and one with a save beside it stays with its save.

Each filing has a record of its own, games/.romm-filing/filed-{when}.tsv, every move written down before it is made: a
pulled drive or a crash loses nothing, and the next filing first puts right a game that was cut off half-way. Undo
reads only these. moves.tsv there is another script's, and is never read or changed."""
import json
import os
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
if str(HERE) not in sys.path:
    sys.path.insert(0, str(HERE))

import games_bios  # noqa: E402
import games_file  # noqa: E402
import media_common as mc  # noqa: E402
from games_units import ROM, Reader, ext, fold  # noqa: E402

ui = mc.ui

RECORD = ".romm-filing"  # in games/, beside roms/: hidden, so RomM never reads it
# Folders EmuDeck and ES-DE keep under roms/ that aren't a console's.
NOT_CONSOLES = set("""steam desktop emulators cloud remoteplay generic-applications epic lutris android androidapps androidgames
 windows windows9x windows3x pc ports moonlight emulation kodi""".split())
SHOWN = 200  # moves a scan keeps for the preview
AWAY = "The games' drive isn't plugged in."


def lexists(p):
    return os.path.lexists(str(p))


class Journal:
    """One filing's record: made (a folder it made), move (old, new), done (a game's moves all made), end."""

    def __init__(self, path, games):
        self.path, self.games = Path(path), games

    def rel(self, p):
        return Path(p).relative_to(self.games).as_posix()

    def write(self, *lines):
        self.path.parent.mkdir(exist_ok=True)
        with open(str(self.path), "a", encoding="utf-8", errors="surrogateescape", newline="\n") as f:
            f.write("".join("\t".join(line) + "\n" for line in lines))
            f.flush()
            os.fsync(f.fileno())

    def read(self):
        """(made, groups, ended): each group a game's (old, new) pairs and whether it was finished. A last line cut
        short by a pulled drive was never acted on, so it is left out."""
        text = self.path.read_text(encoding="utf-8", errors="surrogateescape")
        made, groups, now, ended = [], [], [], False
        for line in text[:text.rfind("\n") + 1].split("\n"):
            parts = line.split("\t")
            if parts[0] == "made" and len(parts) == 2:
                made.append(self.at(parts[1]))
            elif parts[0] == "move" and len(parts) == 3:
                now.append((self.at(parts[1]), self.at(parts[2])))
            elif parts[0] == "done":
                groups.append((now, True))
                now = []
            elif parts[0] == "end":
                ended = True
        if now:
            groups.append((now, False))
        return made, groups, ended

    def at(self, rel):
        p = self.games / rel
        if not mc.inside(p, [self.games]):
            raise mc.Expected("The record of the last filing names a folder outside Games, so nothing was moved.")
        return p


class Plan:
    """What filing would do: a game's (old, new) pairs go together or not at all."""

    def __init__(self):
        self.moves, self.platforms, self.games = [], [], []
        self.reader = Reader()

    def looks(self):
        why = {}
        for reason, path in self.reader.look:
            why.setdefault(reason, []).append(path)
        return why


class Organizer:
    def __init__(self, stamp=None):
        self.roms = games_file.roms()
        if self.roms is None:
            raise mc.Expected(AWAY)
        self.games = self.roms.parent
        self.folder = self.games / RECORD
        self.stamp = stamp or time.strftime("%Y%m%d-%H%M%S")
        self.failed, self.journal = [], None

    def rel(self, p):
        return Path(p).relative_to(self.games).as_posix()

    # ---------------------------------------------------------- the records
    def records(self):
        """This engine's own records, oldest first."""
        try:
            return [Journal(p, self.games) for p in sorted(self.folder.glob("filed-*.tsv"))]
        except OSError:
            return []

    def cut_off(self):
        """The last filing, when it never reached its end."""
        last = self.records()[-1:]
        return last[0] if last and not last[0].read()[2] else None

    # ---------------------------------------------------------- the plan
    def plan(self):
        plan = Plan()
        names = plan.reader.names(self.roms)
        for n in names:
            if (self.roms / n).is_file() and ext(n) in ROM:
                plan.reader.ask("It isn't in a console's folder", self.roms / n)
        folders = [self.roms / n for n in names if (self.roms / n).is_dir() and not (self.roms / n).is_symlink() and n.casefold() not in NOT_CONSOLES]
        with ui.progress(len(folders), "Reading your games") as bar:
            for folder in folders:
                self.platform(plan, folder)
                bar.update(1, folder.name)
        return plan

    def platform(self, plan, folder):
        slug = games_file.slug_of(folder.name)
        found, taken, to_file = plan.reader.games(folder, slug), set(), 0
        name = games_file.PLATFORMS[slug][0] if slug in games_file.PLATFORMS else folder.name
        placed = [(g, g.places(folder)) for g in found]
        # Those in their place already keep it, whatever else would like the name.
        for g, pairs in placed:
            if all(a == b for a, b in pairs):
                taken.update(fold(b) for _, b in pairs)
        for g, pairs in placed:
            moves = [(a, b) for a, b in pairs if a != b]
            if not moves:
                continue
            into = {b.parent for _, b in moves if b.parent != folder}
            if any(fold(b) in taken or lexists(b) for _, b in moves) or any(fold(d) in taken or lexists(d) and d not in {a.parent for a, _ in pairs} for d in into):
                plan.reader.ask("Another has its name already", moves[0][0])
                continue
            taken.update(fold(b) for _, b in pairs)
            taken.update(fold(d) for d in into)
            to_file += 1
            plan.moves.append(moves)
            whole = pairs[0][1] if len(pairs) == 1 else pairs[0][1].parent
            plan.games.append({"name": g.name, "platform": name, "from": self.rel(moves[0][0].parent), "to": self.rel(whole), "files": len(pairs)})
        if found:
            plan.platforms.append({"folder": folder.name, "name": name, "games": len(found), "to_file": to_file})

    # ---------------------------------------------------------- the moves
    def apply(self, plan):
        """Makes the plan's moves, each written down first. How many games went."""
        if not plan.moves:
            return 0
        self.journal, went = Journal(mc.unique_path(self.folder / ("filed-%s.tsv" % self.stamp)), self.games), 0
        with ui.progress(len(plan.moves), "Filing games") as bar:
            for pairs in plan.moves:
                if self.move(pairs):
                    went += 1
                else:
                    self.failed.append(self.rel(pairs[-1][0]))
                bar.update(1, pairs[-1][1].name)
        self.finish(self.journal)
        return went

    def there(self):
        """Stops when the drive went away: never a folder made where it was mounted."""
        if not self.roms.is_dir():
            raise mc.Expected("The games' drive went away part-way. Nothing is lost: plug it in, and file again.")

    def move(self, pairs):
        """One game, every file of it or none; never onto something that is there."""
        self.there()
        if any(not lexists(a) or lexists(b) or "\t" in str(a) + str(b) or "\n" in str(a) + str(b) for a, b in pairs):
            return False
        new = sorted({b.parent for _, b in pairs if not b.parent.is_dir()}, key=str)
        try:
            self.journal.write(*[("made", self.rel(d)) for d in new], *[("move", self.rel(a), self.rel(b)) for a, b in pairs])
        except OSError as e:
            self.there()
            raise mc.Expected("Nothing more was filed: the games' drive can't be written to (%s)." % (e.strerror or e))
        done = []
        try:
            for a, b in pairs:
                b.parent.mkdir(parents=True, exist_ok=True)
                rename(a, b)
                done.append((a, b))
        except BaseException as e:  # Stop too: a set is never left in two places
            back = put_back(reversed(done))
            self.there()
            for d in new:
                self.put_away(d)
            if back or not all(lexists(a) for a, _ in pairs):
                raise mc.Expected("A game is part-way: %s. File again, and it's put right first." % pairs[0][0].name)
            self.journal.write(("done",))
            if isinstance(e, OSError):
                return False
            raise
        self.journal.write(("done",))
        return True

    def finish(self, journal):
        """A game cut off half-way put back, the folders this filing emptied set aside (RomM would show each as a
        game), and the record closed."""
        made, groups, _ = journal.read()
        self.journal = journal
        if groups and not groups[-1][1]:
            stuck = put_back(reversed(groups[-1][0]))
            self.there()
            if stuck:
                raise mc.Expected("A game from the last filing is part-way, and couldn't be put right: %s." % groups[-1][0][0][0].name)
            journal.write(("done",))
        for d in made:
            self.put_away(d)
        reader = Reader()
        emptied = {}
        for pairs, _ in groups:
            for a, _ in pairs:
                inside = a.relative_to(self.games).parts  # roms, the platform, the folder it was in, …
                if len(inside) > 3:
                    emptied[self.games.joinpath(*inside[:3])] = True
        for d in emptied:
            if d.is_dir() and not reader.has_files(d):
                self.move([(d, self.folder / ("emptied-" + journal.path.stem[6:]) / d.parent.name / d.name)])
        journal.write(("end",))

    def put_away(self, d):
        """A folder the engine made, gone when nothing is in it; one with only the Finder's own files is set aside."""
        if not mc.inside(d, [self.roms]) or not d.is_dir() or Reader().has_files(d) or any(p.is_dir() for p in d.iterdir()):
            return
        try:
            d.rmdir()
        except OSError:
            aside = self.folder / "emptied"
            aside.mkdir(parents=True, exist_ok=True)
            rename(d, mc.unique_path(aside / d.name))

    def undo(self, apply):
        """The last filing's moves put back, newest first. (games put back, not put back); those stay in the record."""
        records = self.records()
        if not records:
            raise mc.Expected("There's nothing to undo.")
        journal = records[-1]
        made, groups, _ = journal.read()
        games = [pairs for pairs, _ in groups if not mc.inside(pairs[0][1], [self.folder])]
        if not apply:
            return sum(any(lexists(b) for _, b in pairs) for pairs in games), 0
        back = stuck = 0
        with ui.progress(len(groups), "Putting them back") as bar:
            for pairs, _ in reversed(groups):
                self.there()
                was = any(lexists(b) for _, b in pairs)
                left = put_back(reversed(pairs))
                if pairs in games:
                    back += was and not left
                    stuck += left
                bar.update(1, pairs[0][0].name)
        for d in reversed(made):
            self.put_away(d)
        if not stuck:
            os.rename(str(journal.path), str(mc.unique_path(journal.path.with_name("undone-" + journal.path.name))))
        return back, stuck


def put_back(pairs):
    """Each of a game's files back in its old place, never over something there. Whether any couldn't go."""
    pairs = list(pairs)
    if any(lexists(a) and lexists(b) for a, b in pairs):
        return True  # something took an old place: the set stays whole where it is
    for a, b in pairs:
        if lexists(b):
            try:
                a.parent.mkdir(parents=True, exist_ok=True)
                rename(b, a)
            except OSError:
                return True
    return False


def rename(a, b):
    """A rename on one drive, with the ._ file a Mac keeps beside it on exFAT."""
    if lexists(b):
        raise FileExistsError(str(b))
    os.rename(str(a), str(b))
    x, y = (p.with_name("._" + p.name) for p in (Path(a), Path(b)))
    try:
        if x.is_file() and not y.exists():
            os.rename(str(x), str(y))
    except OSError:
        pass  # it holds the Finder's notes, never the game


# ============================================================== the commands
def stands(o, plan):
    """How things stand, as the screen keeps it: what's left to file, and what needs a person."""
    look = plan.looks()
    return {"to_file": len(plan.moves), "games": sum(p["games"] for p in plan.platforms), "platforms": plan.platforms, "moves": plan.games[:SHOWN],
            "look": [{"why": r, "n": len(p), "paths": [o.rel(x) for x in p[:50]]} for r, p in look.items()], "cut_off": bool(o.cut_off()),
            "can_undo": bool(o.records())}


def say(plan):
    for p in plan.platforms:
        ui.kv(p["name"], "%s · %s" % (mc.fmt_n(p["games"]), "%s to file" % mc.fmt_n(p["to_file"]) if p["to_file"] else "in place"))
    for g in plan.games[:10]:
        ui.say("%s → %s" % (g["from"] + "/" + g["name"], g["to"]))
    if len(plan.games) > 10:
        ui.say("and %s more" % mc.fmt_n(len(plan.games) - 10))
    for reason, paths in plan.looks().items():
        ui.warn("%s: %s" % (reason, mc.fmt_n(len(paths))))


def status(as_json):
    info = {"library": mc.cfg("games", "library"), "found": games_file.roms() is not None, "can_undo": False, "cut_off": False}
    if info["found"]:
        o = Organizer()
        info.update(can_undo=bool(o.records()), cut_off=bool(o.cut_off()))
    if as_json or ui.events:
        print(json.dumps(info))
        return
    ui.title("Games", "status")
    ui.kv("Folder", info["library"] or "not set")
    if not info["found"]:
        ui.say(AWAY)
    ui.kv("Undo", "the last filing" if info["can_undo"] else "nothing to undo")


def scan():
    ui.title("Games", "what filing would do")
    if games_file.roms() is None:
        ui.say(AWAY)  # a calm state, not a failure: the drive can be anywhere
        return ui.result(action="scan", ok=True, media="games", away=True)
    o = Organizer()
    plan = o.plan()
    say(plan)
    if o.cut_off():
        ui.warn("The last filing was cut off. Filing puts that right first.")
    held = consoles(o, plan)
    ui.ok("%s to file" % mc.fmt_n(len(plan.moves)) if plan.moves else "Every game is in place")
    return ui.result(action="scan", ok=True, media="games", away=False, bios=held, **stands(o, plan))


def consoles(o, plan):
    """How each console with games stands for BIOS files, said when one has none it needs."""
    held = games_bios.stands(o.roms, [p["folder"] for p in plan.platforms])
    names = {p["folder"]: p["name"] for p in plan.platforms}
    for h in held:
        if h["state"] == "missing":
            ui.warn("%s has no BIOS file, and its games need one" % names[h["folder"]])
    return held


def bios(paths, apply):
    ui.title("Games", "BIOS files" + ("" if apply or not paths else " (preview)"))
    o = Organizer()
    plan = o.plan()
    folders = [p["folder"] for p in plan.platforms]
    if not paths:
        held = games_bios.stands(o.roms, folders)
        for h in held:
            ui.kv(h["folder"], "complete" if h["state"] == "complete" else "%s of %s" % (h["have"], h["of"]))
        return ui.result(action="bios", ok=True, media="games", applied=False, added=0, bios=held)
    added, taken, failed = games_bios.add(o.roms, folders, paths, apply)
    for name in added[:10]:
        ui.say(name)
    if taken:
        ui.warn("%s left as they are: another file has the name" % mc.fmt_n(len(taken)))
    if failed:
        ui.warn("%s couldn't be copied" % mc.fmt_n(len(failed)))
    many = "%s BIOS file%s" % (mc.fmt_n(len(added)), "" if len(added) == 1 else "s")
    if not added:
        ui.ok("Nothing new in there")
    elif apply:
        ui.ok(many + " added")
    else:
        ui.say("%s would be added. To add them: --apply" % many)
    return ui.result(action="bios", ok=not failed, media="games", applied=apply, added=len(added) if apply else 0, would_add=0 if apply else len(added),
                     files=added[:200], taken=taken[:50], failed=failed[:50], bios=games_bios.stands(o.roms, folders))


def file(apply):
    ui.title("Games", "into RomM's folders" + ("" if apply else " (preview)"))
    o = Organizer()
    cut = o.cut_off()
    if apply and cut:
        o.finish(cut)
        ui.ok("The last filing was cut off; it's put right")
    plan = o.plan()
    if apply and plan.moves:
        say(plan)
        if not mc.mo.config.confirm("File %s games?" % mc.fmt_n(len(plan.moves))):
            ui.say("Nothing was moved.")
            return ui.result(action="file", ok=True, media="games", applied=False, filed=0, **stands(o, plan))
    if not apply:
        say(plan)
        ui.say("Nothing was moved. To file them: --apply")
        return ui.result(action="file", ok=True, media="games", applied=False, filed=0, **stands(o, plan))
    went = o.apply(plan)
    if o.failed:
        ui.warn("%s couldn't be moved, and are where they were" % mc.fmt_n(len(o.failed)))
    ui.ok("%s filed" % mc.fmt_n(went) if plan.moves else "Every game is in place")
    return ui.result(action="file", ok=not o.failed, media="games", applied=True, filed=went, failed=o.failed[:50], **stands(o, o.plan() if plan.moves else plan))


def undo(apply):
    ui.title("Games", "putting them back" + ("" if apply else " (preview)"))
    o = Organizer()
    if apply:
        n = o.undo(False)[0]
        if not mc.mo.config.confirm("Put %s games back where they were?" % mc.fmt_n(n)):
            ui.say("Nothing was moved.")
            return ui.result(action="undo", ok=True, media="games", applied=False, restored=0, would_restore=n)
    back, stuck = o.undo(apply)
    if stuck:
        ui.warn("%s couldn't be put back: something is in their old place" % mc.fmt_n(stuck))
    ui.say("%s put back" % mc.fmt_n(back) if apply else "%s would be put back. To do it: --apply" % mc.fmt_n(back))
    more = stands(o, o.plan()) if apply else {}
    return ui.result(action="undo", ok=not stuck, media="games", applied=apply, restored=back if apply else 0, would_restore=0 if apply else back, stuck=stuck, **more)


def main():
    ap = mc.base_parser("games_organizer.py", __doc__, ["status", "scan", "file", "undo", "bios"])
    args = ap.parse_args()
    if args.action == "status":
        mc.load_settings(args.config, events=args.events)
        if args.library:
            mc.mo.config.CFG.setdefault("games", {})["library"] = args.library
        return status(args.json)
    mc.begin(args, "games", "games " + args.action)
    if args.action == "bios":
        return bios(args.paths, args.apply)
    if args.paths:
        raise mc.Expected("Games files what's in RomM's folder already, so it takes no paths.")
    if args.action == "scan":
        return scan()
    return file(args.apply) if args.action == "file" else undo(args.apply)


if __name__ == "__main__":
    os.environ.setdefault("PYTHONIOENCODING", "utf-8")
    mc.run_main(main)
