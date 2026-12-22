"""BIOS files in RomM's folders, bios/{platform}: which consoles have what they need, and adding the ones found in a
folder or a zip the person picks.

A file is known by its SHA-1 and size, never by its name alone. Adding only copies: nothing is replaced or moved, a
name that is taken is left as it is, and no BIOS file comes with this app or is fetched by it."""
import contextlib
import hashlib
import os
import shutil
import zipfile

import games_file
import media_common as mc
from games_known_bios import KNOWN

ui = mc.ui
CHUNK = 1 << 20
# Consoles whose listed files are versions of one thing (a region's, a model's): any one of them will do.
ONE_WILL_DO = {"psx", "ps2", "3do", "saturn", "segacd", "sms", "ngc", "tg16", "amiga", "gb", "gbc", "atari7800", "pc-fx", "satellaview",
               "videopac-g7400", "j2me", "atari8bit", "acpc", "sharp-x68000", "x1"}
# Consoles whose games don't start without one; for the others it is an extra.
NEEDED = {"psx", "ps2", "3do", "saturn", "segacd", "fds", "lynx", "neo-geo-cd", "xbox", "colecovision", "atari5200", "intellivision", "pc-fx"}


def known():
    """{platform: {sha1: [names]}}: the same file by two names is one thing to have."""
    out = {}
    for slug, name, _, sha in KNOWN:
        out.setdefault(slug, {}).setdefault(sha, []).append(name)
    return out


def sizes():
    return {int(size) for _, _, size, _ in KNOWN}


def sha1(f):
    h = hashlib.sha1()  # RomM's list names them by it: a fingerprint, not a secret
    for block in iter(lambda: f.read(CHUNK), b""):
        h.update(block)
    return h.hexdigest()


def here(folder, wanted):
    """The SHA-1s of a platform's BIOS files that are any on the list by size."""
    out = set()
    if not folder.is_dir():
        return out
    for root, dirs, files in os.walk(str(folder)):
        dirs[:] = [d for d in dirs if not d.startswith(".")]
        for n in files:
            p = os.path.join(root, n)
            try:
                if not n.startswith(".") and os.path.getsize(p) in wanted:
                    with open(p, "rb") as f:
                        out.add(sha1(f))
            except OSError:
                continue  # one that can't be read isn't had
    return out


def bios_dir(roms, folder):
    """A console's BIOS folder, by the name its games' folder has: the one there already in any case."""
    root, name = roms.parent / "bios", folder.casefold()
    have = [p for p in root.iterdir() if p.is_dir() and p.name.casefold() == name] if root.is_dir() else []
    return have[0] if have else root / folder


def stands(roms, folders):
    """How each console with games stands: {folder, state, have, of, missing}, those with none listed left out."""
    listed, wanted, out = known(), sizes(), []
    for folder in folders:
        slug = games_file.slug_of(folder)
        files = listed.get(slug)
        if not files:
            continue
        had = here(bios_dir(roms, folder), wanted) & set(files)
        whole = len(had) == len(files) or bool(had) and slug in ONE_WILL_DO
        out.append({"folder": folder, "state": "complete" if whole else "missing" if slug in NEEDED and not had else "part",
                    "have": len(had), "of": 1 if slug in ONE_WILL_DO else len(files),
                    "missing": [] if whole else [names[0] for sha, names in files.items() if sha not in had][:20]})
    return out


def sources(paths):
    """Each file in the folders and zips picked: (name, size, how to open it)."""
    for path in paths:
        p = mc.expand(path)
        if p.is_dir():
            for root, dirs, files in os.walk(str(p)):
                dirs[:] = sorted(d for d in dirs if not d.startswith("."))
                for n in sorted(files):
                    f = os.path.join(root, n)
                    if not n.startswith(".") and os.path.isfile(f):
                        yield n, os.path.getsize(f), lambda f=f: open(f, "rb")
                        if n.lower().endswith(".zip"):
                            yield from inside(f)
        elif p.is_file():
            yield p.name, p.stat().st_size, lambda p=p: open(str(p), "rb")
            if p.suffix.lower() == ".zip":
                yield from inside(str(p), True)
        else:
            raise mc.Expected("%s isn't there." % p.name)


def inside(path, picked=False):
    try:
        with zipfile.ZipFile(path) as z:
            entries = z.infolist()
    except (zipfile.BadZipFile, OSError):
        if picked:
            raise mc.Expected("%s isn't a whole zip: download it again." % os.path.basename(path)) from None
        return
    for i in entries:
        if not i.is_dir() and not i.flag_bits & 1:  # one with a password can't be read
            yield os.path.basename(i.filename), i.file_size, lambda i=i: entry(path, i)


@contextlib.contextmanager
def entry(path, info):
    """One file in a zip, the zip open only meanwhile: a folder can hold hundreds."""
    with zipfile.ZipFile(path) as z, z.open(info) as f:
        yield f


def find(paths, wanted):
    """The known files in what was picked: {sha1: how to open it}."""
    look = [s for s in sources(paths) if s[1] in wanted]
    found, sizes_of = {}, {sha: int(size) for _, _, size, sha in KNOWN}
    with ui.progress(len(look), "Looking for BIOS files") as bar:
        for name, _, how in look:
            try:
                with how() as f:
                    sha = sha1(f)
                if sha in sizes_of:
                    found.setdefault(sha, how)
            except (OSError, zipfile.BadZipFile, NotImplementedError, RuntimeError):
                ui.warn("%s couldn't be read" % name)
            bar.update(1, name)
    return found


def copy_in(how, sha, to):
    """One file, checked once it's written and never over another: a drive pulled part-way leaves no half file."""
    part = to.with_name("." + to.name + ".part")
    try:
        with how() as a, open(str(part), "wb") as b:
            shutil.copyfileobj(a, b, CHUNK)
            b.flush()
            os.fsync(b.fileno())
        with open(str(part), "rb") as f:
            if sha1(f) != sha:
                raise OSError(5, "it didn't copy cleanly")
        if os.path.lexists(str(to)):
            return False
        os.rename(str(part), str(to))
        return True
    finally:
        if os.path.lexists(str(part)):
            os.remove(str(part))  # our own half copy, never anything of the person's


def add(roms, folders, paths, apply):
    """Copies the known files the consoles with games lack out of paths. (added, taken, failed): names."""
    listed, wanted = known(), sizes()
    found = find(paths, wanted)
    todo, added, taken, failed = [], [], [], []
    for folder in folders:
        files, into = listed.get(games_file.slug_of(folder), {}), bios_dir(roms, folder)
        had = here(into, wanted) if found else set()
        for sha, names in files.items():
            for n in names if sha in found and sha not in had else ():
                label = "%s/%s" % (into.name, n)
                if os.path.lexists(str(into / n)):
                    taken.append(label)
                else:
                    todo.append((sha, into / n, label))
    if not apply:
        return [t[2] for t in todo], taken, failed
    with ui.progress(len(todo), "Adding BIOS files") as bar:
        for sha, to, label in todo:
            if not roms.is_dir():
                raise mc.Expected("The games' drive went away part-way. What was added is whole: plug it in, and add the rest.")
            try:
                to.parent.mkdir(parents=True, exist_ok=True)
                (added if copy_in(found[sha], sha, to) else taken).append(label)
            except OSError:
                failed.append(label)
            bar.update(1, to.name)
    return added, taken, failed
