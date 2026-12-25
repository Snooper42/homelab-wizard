"""Comics and manga filed where the scan planned them, with Comic Vine's details written in, and Undo.

    comics_organizer.py file [--apply]    build each matched comic's copy, then swap the copies in
    comics_organizer.py undo [--apply]    put every original back where it was

Build: each comic the scan matched is copied into the comics folder's hidden .homelab-comics/new, at
the place the scan planned. Without ComicTagger the app does this itself: ComicInfo.xml is written into the
.cbz (what was in it already is kept), and a .cbr is opened with what the machine has (bsdtar, on every Mac).
With ComicTagger installed it, offline, turns a .cbr into a .cbz there and writes
ComicInfo.xml from what Comic Vine said (the scan's record); it never looks anything up, and its own
settings folder is .homelab-comics/comictagger, so no key of anyone's is in it. A comic whose
ComicInfo.xml already names its Comic Vine issue is copied as it is.

Swap: with every container that reads the folder stopped (Komga's and Kavita's, found by their
mounts), each original goes to .homelab-comics/originals at its old place and its copy to the new
place. Every move is written down first (filed.json), so an interrupted swap is run again and Undo
knows what to put back. Komga and Kavita skip folders whose name starts with a dot, so the originals
and copies waiting there aren't shown twice.

Rescan: with Komga's or Kavita's API key in Settings › Library, each is asked to rescan once it is
back up (Komga: POST /api/v1/libraries/{id}/scan, its key in X-API-Key; Kavita: POST
/api/Library/scan-all, its key in x-api-key; read from Komga 1.6.4's and Kavita 0.9.1.4's code, Dec 11,
2026). Without a key each finds the changes on its own scheduled scan.

Undo: each copy goes to the Trash and each original back to where it was, for every comic filed so far."""
import json
import os
import shutil
import tempfile
import time
import xml.etree.ElementTree as ET
import zipfile
import zlib
from pathlib import Path

import media_common as mc
import comics_match

ui = mc.ui

WORK = ".homelab-comics"
JOURNAL = "filed.json"
APP_PATHS = ["/Applications/ComicTagger.app/Contents/MacOS/ComicTagger"]
RESCAN_TRIES = 12     # Komga and Kavita take a while to start again after the swap
RESCAN_WAIT = 5.0     # seconds between tries
TOOL_TIMEOUT = 300    # seconds for ComicTagger on one comic


def paths(lib):
    w = Path(lib) / WORK
    return {"work": w, "new": w / "new", "originals": w / "originals", "journal": w / JOURNAL,
            "building": w / "building", "ct": w / "comictagger"}


def manga_folder(lib):
    """The comics folder's own Manga folder, as it is spelled there (manga, MANGA); Manga without one."""
    try:
        for p in Path(lib).iterdir():
            if p.is_dir() and comics_match.plain(p.name) == "manga":
                return p.name
    except OSError:
        pass
    return "Manga"


def place(lib, to):
    """The scan's planned place, with manga in the folder's own Manga folder."""
    parts = to.split("/")
    if parts[0] == "Manga":
        parts[0] = manga_folder(lib)
    return "/".join(parts)


def comictagger():
    found = mc.which("comictagger", mc.cfg("comics", "comictagger"))
    if found:
        return found
    return next((p for p in APP_PATHS if Path(p).is_file()), None)


def metadata(p):
    """What ComicTagger writes into ComicInfo.xml, from the scan's record (JSON is YAML for its -m @file)."""
    md = {"series": p["series"], "issue": p["issue"],
          "web_links": ["https://comicvine.gamespot.com/issue/4000-%d/" % p["cv_issue"]]}
    if p.get("title"):
        md["title"] = p["title"]
    if p.get("publisher"):
        md["publisher"] = p["publisher"]
    if p.get("start_year"):
        md["volume"] = int(p["start_year"])
    y, m, d = ((p.get("date") or "") + "--").split("-")[:3]
    for k, v in (("year", y), ("month", m), ("day", d)):
        if v.isdigit():
            md[k] = int(v)
    if p.get("manga"):
        md["manga"] = "YesAndRightToLeft"
    return md


def readable(path):
    """A .cbz that opens and has pages."""
    try:
        with zipfile.ZipFile(path) as z:
            return any(not n.endswith("/") and n.lower().rsplit("/", 1)[-1] != "comicinfo.xml" for n in z.namelist())
    except (zipfile.BadZipFile, OSError):
        return False


INFO_ORDER = ["Title", "Series", "Number", "Count", "Volume", "Summary", "Notes", "Year", "Month", "Day", "Writer",
              "Penciller", "Inker", "Colorist", "Letterer", "CoverArtist", "Editor", "Publisher", "Imprint", "Genre",
              "Web", "PageCount", "LanguageISO", "Format", "BlackAndWhite", "Manga"]


def comicinfo_xml(p, old=None):
    """ComicInfo.xml from the scan's record, keeping whatever else an older one said."""
    md = metadata(p)
    ours = {"Series": md["series"], "Number": md["issue"], "Web": md["web_links"][0], "Title": md.get("title"),
            "Publisher": md.get("publisher"), "Volume": md.get("volume"), "Year": md.get("year"),
            "Month": md.get("month"), "Day": md.get("day"), "Manga": md.get("manga")}
    root = ET.Element("ComicInfo")
    try:
        if old:
            root = ET.fromstring(old)
    except ET.ParseError:
        pass
    for k, v in ours.items():
        if v is None:
            continue
        el = root.find(k)
        if el is None:
            el = ET.SubElement(root, k)
        el.text = str(v)
    at = {k: i for i, k in enumerate(INFO_ORDER)}
    root[:] = sorted(root, key=lambda e: at.get(e.tag, len(at)))
    return b'<?xml version="1.0" encoding="utf-8"?>\n' + ET.tostring(root, encoding="utf-8")


def write_info(cbz, p):
    """A .cbz's ComicInfo.xml written by the app: every page copied as it is, checked as it is read."""
    out = cbz.with_suffix(".tagging")
    with zipfile.ZipFile(str(cbz)) as src, zipfile.ZipFile(str(out), "w") as dst:
        old = None
        for i in src.infolist():
            if i.is_dir():
                continue
            data = src.read(i)
            if i.filename.lower().rsplit("/", 1)[-1] == "comicinfo.xml":
                old = old or data
                continue
            dst.writestr(i, data)
        dst.writestr("ComicInfo.xml", comicinfo_xml(p, old), zipfile.ZIP_DEFLATED)
    os.replace(str(out), str(cbz))


def opener():
    """What opens a .cbr here: (the program, its arguments before the file and the folder), or None."""
    for name, args in (("bsdtar", lambda f, d: ["-xf", f, "-C", d]), ("unar", lambda f, d: ["-q", "-D", "-o", d, f]),
                       ("7zz", lambda f, d: ["x", "-y", "-o" + d, f]), ("7z", lambda f, d: ["x", "-y", "-o" + d, f])):
        found = mc.which(name)
        if found:
            return found, args
    return None


def to_cbz(src, rel):
    """A comic that isn't a zip inside, as a .cbz beside it. The pages go in as they are."""
    out = src.with_suffix(".cbz")
    if zipfile.is_zipfile(str(src)):  # many a .cbr is a .cbz by another name
        if src != out:
            os.replace(str(src), str(out))
        return out
    o = opener()
    if not o:
        raise mc.Expected("%s: nothing here opens a .cbr" % rel)
    pages = src.parent / "pages"
    pages.mkdir()
    try:
        r = mc.run([o[0]] + o[1](str(src), str(pages)), timeout=TOOL_TIMEOUT)
    except RuntimeError:
        raise mc.Expected("%s couldn't be opened" % rel)
    if r.returncode != 0:
        raise mc.Expected("%s couldn't be opened: damaged, or not a comic" % rel)
    made = src.with_suffix(".making")
    with zipfile.ZipFile(str(made), "w", zipfile.ZIP_STORED) as z:
        for f in sorted(pages.rglob("*")):
            if f.is_file() and not f.is_symlink():
                z.write(str(f), f.relative_to(pages).as_posix())
    os.replace(str(made), str(out))
    return out


def run_tool(ct, sp, args):
    try:
        r = mc.run([ct, "--no-gui", "--config", str(sp["ct"])] + args, timeout=TOOL_TIMEOUT)
    except RuntimeError as e:
        raise mc.Expected("ComicTagger didn't run: %s" % e)
    if r.returncode != 0:
        tail = ((r.stderr or "") + (r.stdout or "")).strip().splitlines()[-1:] or ["no reason given"]
        raise mc.Expected("ComicTagger stopped: %s" % tail[0][:200])


def build_one(ct, sp, lib, rel, p):
    """The copy, at .homelab-comics/new/<place>. Returns its path."""
    src = Path(lib) / rel
    dest = sp["new"] / place(lib, p["to"])
    sp["building"].mkdir(parents=True, exist_ok=True)
    work = Path(tempfile.mkdtemp(dir=str(sp["building"])))
    try:
        copy = work / ("comic" + src.suffix.lower())
        shutil.copy2(str(src), str(copy))
        if not ct:
            try:
                copy = to_cbz(copy, rel)
                if not p.get("known"):
                    write_info(copy, p)
            except (zipfile.BadZipFile, zlib.error, EOFError, NotImplementedError):
                raise mc.Expected("%s couldn't be opened: damaged, or not a comic" % rel)
        elif copy.suffix == ".cbr":
            run_tool(ct, sp, ["-e", "--abort-on-conflict", "--delete-original", str(copy)])
            copy = copy.with_suffix(".cbz")
        if ct and not p.get("known"):
            md = work / "metadata.json"
            md.write_text(json.dumps(metadata(p)), encoding="utf-8")
            run_tool(ct, sp, ["-s", "--tags-write", "cr", "-m", "@" + str(md), str(copy)])
        if not readable(copy):
            raise mc.Expected("%s didn't come out as a readable .cbz" % rel)
        dest.parent.mkdir(parents=True, exist_ok=True)
        os.replace(str(copy), str(dest))  # over one an interrupted run left: always built from this original
        return dest
    finally:
        shutil.rmtree(str(work), ignore_errors=True)


def to_file(lib, plan):
    """The plan's comics still where the scan saw them, and not already where they belong."""
    out = {}
    for rel, p in sorted(plan.items()):
        if not (Path(lib) / rel).is_file():
            continue
        if rel == place(lib, p["to"]) and p.get("known"):
            continue
        out[rel] = p
    return out


def file(apply=False):
    lib = mc.library_dir("comics")
    sp = paths(lib)
    earlier = []
    if sp["journal"].exists():
        j = json.loads(sp["journal"].read_text(encoding="utf-8"))
        if not j.get("done"):
            ui.warn("Finishing the filing that was interrupted")
            return swap(lib, sp, j["new"], j["moves"], apply)
        earlier = j["moves"]  # filed before: Undo puts those back too
    st = mc.load_state(comics_match.STATE, {"plan": {}})
    todo = to_file(lib, st.get("plan") or {})
    if not todo:
        ui.say("Nothing to file: scan first, or every matched comic is where it belongs.")
        ui.result(action="file", ok=True, media="comics", filed=0, applied=apply)
        return
    ct = comictagger()
    size = sum((Path(lib) / rel).stat().st_size for rel in todo)
    if not apply:
        for rel, p in list(todo.items())[:20]:
            ui.say("%s  →  %s" % (rel, place(lib, p["to"])))
        if len(todo) > 20:
            ui.say("… and %s more" % mc.fmt_n(len(todo) - 20))
        ui.result(action="file", ok=True, media="comics", filed=0, would_file=len(todo), applied=False)
        return
    free = shutil.disk_usage(str(lib)).free
    if free < size * 1.1:
        raise mc.Expected("Not enough room: the copies need %s and the drive has %s free. Nothing was changed."
                          % (human(size), human(free)))
    if not mc.mo.config.confirm("File %s comics?" % mc.fmt_n(len(todo))):
        ui.ok("Nothing changed")
        ui.result(action="file", ok=True, media="comics", filed=0, applied=False)
        return
    moves, failed = [], []
    with ui.progress(len(todo), "Building the copies") as bar:
        for rel, p in todo.items():
            try:
                build_one(ct, sp, lib, rel, p)
                moves.append({"from": rel, "to": place(lib, p["to"])})
            except mc.Expected as e:
                failed.append(str(e))  # one bad comic stays as it is; the rest are filed
                ui.warn("Left as it was: %s" % e)
            bar.update(note=rel)
        bar.summary = "%s copies built" % mc.fmt_n(len(moves))
    if not moves:
        raise mc.Expected("%s Nothing was changed." % (failed[0].rstrip(".") + "."))
    write_journal(sp, earlier + moves, moves, done=False)
    return swap(lib, sp, moves, earlier + moves, apply=True, asked=True, failed=failed)


def write_journal(sp, moves, new, done):
    """Every move filed so far (Undo's), the ones this filing makes, and whether it finished."""
    tmp = sp["journal"].with_suffix(".tmp")
    tmp.write_text(json.dumps({"moves": moves, "new": new, "at": time.time(), "done": done}), encoding="utf-8")
    os.replace(str(tmp), str(sp["journal"]))


def human(n):
    for unit in ("bytes", "KB", "MB", "GB", "TB"):
        if n < 1000 or unit == "TB":
            return ("%d %s" % (n, unit)) if unit == "bytes" else ("%.1f %s" % (n, unit))
        n /= 1000.0


def readers(lib):
    import music_docker
    if not music_docker.docker_ok():
        return []
    return music_docker.containers_using(lib, mc.cfg("comics", "pause_containers", "auto"))


def swap(lib, sp, moves, every, apply, asked=False, failed=()):
    """Originals out, copies in, with the readers stopped."""
    import music_docker
    if not apply:
        ui.say("%s comics to put in place." % mc.fmt_n(len(moves)))
        ui.result(action="file", ok=True, media="comics", filed=0, would_file=len(moves), applied=False)
        return
    if not asked and not mc.mo.config.confirm("Finish filing %s comics?" % mc.fmt_n(len(moves))):
        ui.ok("Nothing changed")
        return
    conts = readers(lib)
    music_docker.announce_pause(conts, "while the comics move")
    filed = 0
    # Something else at a comic's new place (not a comic this filing moves away): that comic stays as it is.
    leaving = {m["from"].casefold() for m in moves}
    skipped = [m["to"] for m in moves if (sp["new"] / m["to"]).is_file() and (Path(lib) / m["to"]).exists()
               and m["to"].casefold() not in leaving]
    moving = [m for m in moves if m["to"] not in skipped]
    with music_docker.Paused(conts):
        # Every original out first, then every copy in: one comic's new place can be another's old one.
        for m in moving:
            src, kept = Path(lib) / m["from"], sp["originals"] / m["from"]
            if src.is_file() and not kept.exists():
                mc.move_file(src, kept)
        for m in moving:
            dest, copy = Path(lib) / m["to"], sp["new"] / m["to"]
            if copy.is_file() and not dest.exists():
                mc.move_file(copy, dest)
            if dest.is_file():
                filed += 1
        mc.remove_empty_dirs(lib)
        write_journal(sp, every, moves, done=True)
    st = mc.load_state(comics_match.STATE, {"plan": {}})
    st["plan"] = {k: v for k, v in (st.get("plan") or {}).items() if k not in {m["from"] for m in moving}}
    st["filed"] = time.time()
    mc.save_state(comics_match.STATE, st)
    for t in skipped:
        ui.warn("Something else is already at %s: that one is left for you" % t)
    told = rescan()
    ui.ok("%s comics filed. Undo puts them back." % mc.fmt_n(filed))
    ui.result(action="file", ok=True, media="comics", filed=filed, skipped=skipped, failed=list(failed), applied=True,
              paused=[c["name"] for c in conts], rescanned=told, waiting_for_own_scan=not_told(told))


def undo(apply=False):
    lib = mc.library_dir("comics")
    sp = paths(lib)
    if not sp["journal"].exists():
        raise mc.Expected("There's nothing to undo.")
    moves = json.loads(sp["journal"].read_text(encoding="utf-8"))["moves"]
    if not apply:
        ui.say("%s comics would go back where they were." % mc.fmt_n(len(moves)))
        ui.result(action="undo", ok=True, media="comics", restored=0, would_restore=len(moves), applied=False)
        return
    missing = [m["from"] for m in moves if not (sp["originals"] / m["from"]).is_file()
               and not (Path(lib) / m["from"]).is_file()]
    if missing:
        raise mc.Expected("%s originals aren't in %s, so nothing was put back." % (mc.fmt_n(len(missing)), WORK))
    if not mc.mo.config.confirm("Put %s comics back where they were?" % mc.fmt_n(len(moves))):
        ui.ok("Nothing changed")
        return
    import music_docker
    conts = readers(lib)
    music_docker.announce_pause(conts, "while the comics move back")
    restored = 0
    with music_docker.Paused(conts):
        # Every copy out first, then every original back, for the same reason as filing.
        for m in moves:
            dest, kept = Path(lib) / m["to"], sp["originals"] / m["from"]
            if dest.is_file() and kept.is_file():
                mc.trash(dest)
        for m in moves:
            kept = sp["originals"] / m["from"]
            if kept.is_file() and not (Path(lib) / m["from"]).exists():
                mc.move_file(kept, Path(lib) / m["from"])
            if (Path(lib) / m["from"]).is_file():
                restored += 1
        mc.remove_empty_dirs(lib)
        mc.remove_empty_dirs(sp["originals"])
        sp["journal"].unlink()
    told = rescan()
    ui.ok("%s comics are back where they were." % mc.fmt_n(restored))
    ui.result(action="undo", ok=True, media="comics", restored=restored, applied=True,
              paused=[c["name"] for c in conts], rescanned=told, waiting_for_own_scan=not_told(told))


# ============================================================== telling the readers
READERS = {"komga": "KOMGA_API_KEY", "kavita": "KAVITA_API_KEY"}


def not_told(told):
    servers = mc.cfg("servers") or {}
    return [n for n in READERS if (servers.get(n) or {}).get("url") and n not in told]


def rescan(tries=None):
    """Komga and Kavita asked to rescan, where Settings has their key. Returns those told."""
    servers = mc.cfg("servers") or {}
    told = []
    for name, env in READERS.items():
        url = (servers.get(name) or {}).get("url")
        key = mc.secret(env)
        if not url:
            continue
        if not key:
            ui.say("%s finds the changes on its own next scan." % name.title())
            continue
        last = None
        for i in range(tries or RESCAN_TRIES):
            try:
                if name == "komga":
                    libs = mc.http_json("GET", url.rstrip("/") + "/api/v1/libraries", headers={"X-API-Key": key})
                    for l in libs or []:
                        mc.http_json("POST", url.rstrip("/") + "/api/v1/libraries/%s/scan" % l["id"],
                                     headers={"X-API-Key": key})
                else:
                    mc.http_json("POST", url.rstrip("/") + "/api/Library/scan-all", headers={"x-api-key": key})
                told.append(name)
                last = None
                break
            except RuntimeError as e:
                last = e
                if i + 1 < (tries or RESCAN_TRIES):
                    time.sleep(RESCAN_WAIT)
        if last is not None:
            ui.warn("Couldn't ask %s to rescan (%s): it finds the changes on its own next scan." % (name.title(), last))
    return told
