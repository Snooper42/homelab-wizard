"""Comics from Downloads: which files are comics, where each goes in Comics, and Undo's half.

A comic goes in its series' folder, Series (Year), under its own name: Kapowarr's, or whatever it was
downloaded as. A manga goes in the Manga folder. The Comics page's own check then matches it to Comic
Vine and says when a better place is known. Nothing is ever replaced."""
import uuid
from pathlib import Path

import comics_file
import comics_match
import games_file
import media_common as mc

ui = mc.ui


def library():
    """The comics folder, or None while there is none, or its drive is away."""
    p = mc.expand(mc.cfg("comics", "library"))
    return p if p and p.is_dir() else None


def find(files):
    """The comics among a download's files; none without a comics folder to put them in."""
    return [f for f in files if f.suffix.lower() in comics_match.EXTS] if library() else []


def folder_for(f, lib):
    """The folder in Comics for one comic: its series' own when it's there, else a new one of its name and year."""
    info = comics_match.comicinfo(f)
    manga = comics_match.is_manga(f, f.parent, info)
    read = comics_match.reading(f, manga)
    series = read["series"] or info.get("Series") or f.stem
    top = lib / comics_file.manga_folder(lib) if manga else lib
    name = mc.safe_name(series)
    if read["year"] and not manga:
        name = "%s (%s)" % (name, read["year"])
    if top.is_dir():
        for d in sorted(top.iterdir()):
            if d.is_dir() and not d.is_symlink() and comics_match.plain(d.name) == comics_match.plain(name):
                return d  # spelled another way there: Spider Man for Spider-Man
    return top / name


def file_comics(files, apply):
    """Each comic into its series' folder. (all went, a result as the engines give it.)"""
    lib = library()
    res = {"filed": [], "moved": [], "discarded": [], "why": ""}
    for f in files:
        folder = folder_for(f, lib)
        dest, why = folder / f.name, ""
        if not apply:
            ui.kv(f.name, "→ Comics › " + " › ".join(folder.relative_to(lib).parts))
            continue
        if dest.exists():
            if games_file.same(f, dest):
                mc.trash(f)
                res["discarded"].append(str(f))
                ui.ok(mc.trash_words("%s is in Comics already; the download went to %TRASH%") % f.name)
                continue
            why = "Comics has a different %s already." % f.name
        else:
            try:
                mc.move_file(f, dest)
            except OSError as e:
                why = "It couldn't be moved (%s)." % (e.strerror or e)
        if why:
            res["why"] = why
            ui.warn("%s: %s" % (f.name, why))
            continue
        res["filed"].append(str(dest))
        res["moved"].append([str(f), str(dest)])
        ui.ok("Filed %s in %s" % (f.name, folder.name))
    if res["filed"]:
        comics_file.rescan(tries=1)  # a reader that's asleep finds it on its own next scan
    return not res["why"], res


def describe(item, res, work):
    """What I did today's line for a download's comics, and what Undo needs: each one's old place and its new. From a
    zip, unpacked in work, the old place is a folder of the zip's name (item) beside where it was."""
    item, work = Path(item), Path(work)
    moved = [[str(item / Path(a).relative_to(work)) if Path(a) != work else str(item), b] for a, b in res["moved"]]
    names = [Path(f) for f in res["filed"]]
    folders = sorted({n.parent.name for n in names})
    one = len(names) == 1
    return {"id": uuid.uuid4().hex[:12], "kind": "comics", "title": names[0].stem if one else "%s · %d comics" % (item.name, len(names)),
            "where": "Comics" + (" › " + folders[0] if len(folders) == 1 else ""),
            "did": ["filed under its own name" if one else "filed under their own names"],
            "from": str(item), "files": res["filed"], "moved": moved, "undo": True}


def put_back(moved):
    """Undo's half for comics: each back in its old place; only from Comics into an inbox folder, as the record
    comes from under data/. What went back, as paths."""
    lib, back = library(), []
    for src, at in ((Path(a), Path(b)) for a, b in moved):
        if not lib or not mc.inside(at, [lib]) or not mc.inside(src, mc.inbox_roots()):
            mc.die("%s can't be put back from here: it isn't from an inbox folder into Comics" % at.name)
        if not at.exists():
            continue
        dest = mc.unique_path(src)
        mc.move_file(at, dest)
        back.append(str(dest))
        try:
            at.parent.rmdir()  # only when it's empty
        except OSError:
            pass
    return back
