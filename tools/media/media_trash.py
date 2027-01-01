"""
The Trash on each system, Library's own trash (.tidy-trash), and making room on a drive that is getting full.

Part of media_common, which imports it back: the engines use it as mc.<name>. It reaches
what media_common has through mc too, so a test that patches mc.<name> reaches every caller.
"""
import json
import os
import shutil
import subprocess
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

import media_common as mc

ui = mc.ui


# ============================================================== the Trash
TRASH = "the Recycle Bin" if mc.IS_WINDOWS else "the Trash"


def trash_words(text):
    """A message in this system's own word for the Trash."""
    return text.replace("%TRASH%", mc.TRASH)


def _volume_root(p):
    p = Path(p).resolve()
    dev = os.stat(str(p)).st_dev
    cur = p
    while cur.parent != cur:
        try:
            if os.stat(str(cur.parent)).st_dev != dev:
                return cur
        except OSError:
            return cur
        cur = cur.parent
    return cur


def _trash_dir(p):
    """Where the system keeps the Trash for p's drive, so trashing is a rename, never a copy."""
    p = Path(p).resolve()
    home = Path.home()
    uid = os.getuid() if hasattr(os, "getuid") else 0
    if mc.IS_MAC:
        if mc.same_volume(p, home):
            return home / ".Trash", None
        return mc._volume_root(p) / ".Trashes" / str(uid), None
    # Linux and the rest: the freedesktop.org Trash (what Files, Dolphin and the desktop's Trash show).
    data = Path(os.environ.get("XDG_DATA_HOME") or home / ".local" / "share")
    if mc.same_volume(p, home):
        return data / "Trash" / "files", data / "Trash" / "info"
    top = mc._volume_root(p) / (".Trash-%d" % uid)
    return top / "files", top / "info"


def trashed_from(src, at):
    """Whether at is where trash() would have put src: directly in the Trash of src's drive, or (on
    Windows and a Mac) in a dated folder of that drive's .tidy-trash. Undo moves only such a thing back, so a
    trash log that came with a homelab made elsewhere can't have it place any other file anywhere."""
    src, at = Path(src), Path(at)
    if not src.is_absolute() or not at.is_absolute():
        return False
    near = src.parent  # src is gone, and its folder may be: the nearest folder still there
    while not near.exists() and near.parent != near:
        near = near.parent
    try:
        if mc.IS_WINDOWS:
            return os.path.realpath(str(at.parent.parent)) == os.path.realpath(str(mc._drive_root(near) / ".tidy-trash"))
        files, _ = mc._trash_dir(near)
        if mc.IS_MAC and files.parent.name == ".Trashes":  # a drive of its own: Library's own trash there too
            top = mc._beside_root(near) / ".tidy-trash"
            if os.path.realpath(str(at.parent)) in [os.path.realpath(str(day)) for _, day in mc._trash_days(top)]:
                return True
    except OSError:
        return False
    return os.path.realpath(str(at.parent)) == os.path.realpath(str(files))


def library_roots():
    """Each library Tidy Up files into."""
    return [mc.expand(r) for r in (mc.cfg(sec, "library") for sec in ("music", "movies", "tv", "audiobooks", "books")) if r]


def inbox_roots():
    """The inbox folders the sweep files downloads from."""
    return [mc.expand(r) for r in (mc.cfg("inbox", "folders") or ["~/Downloads"]) if r]


def media_roots():
    """The folders Tidy Up throws things away from: each library, the inbox folders, the scrubber's
    own roots, and the reports folder (where a music cleanup sets duplicates aside)."""
    roots = list(mc.cfg("scrubber", "roots") or [])
    roots.append(os.environ.get("HOMELAB_MEDIA_REPORTS") or mc.mo.config.CFG.get("reports_dir") or "~/Downloads")
    return mc.library_roots() + mc.inbox_roots() + [mc.expand(r) for r in roots if r]


def inside(p, roots):
    """Whether p, with its links and any .. resolved, is inside one of roots (never one itself)."""
    p = Path(p)
    if not p.is_absolute():
        return False
    real = os.path.normcase(os.path.realpath(str(p)))
    for r in roots:
        root = os.path.normcase(os.path.realpath(str(r)))
        try:
            if real != root and os.path.commonpath([real, root]) == root:
                return True
        except ValueError:  # another drive on Windows
            continue
    return False


def in_media_root(p):
    """Whether p is inside one of media_roots(). Undo puts a thing back only there, so a line in the
    trash log can't name any other place."""
    return mc.inside(p, mc.media_roots())


def _trash_windows(p):
    """The Recycle Bin, through the same call Explorer uses (recoverable with Restore)."""
    is_dir = Path(p).is_dir()
    ps = ("Add-Type -AssemblyName Microsoft.VisualBasic; "
          "[Microsoft.VisualBasic.FileIO.FileSystem]::%s($env:TIDY_TRASH, 'OnlyErrorDialogs', 'SendToRecycleBin')"
          % ("DeleteDirectory" if is_dir else "DeleteFile"))
    env = dict(os.environ, TIDY_TRASH=str(p))  # the path travels in the environment: no quoting to get wrong
    r = subprocess.run(["powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps], env=env,
                       capture_output=True, text=True)
    if r.returncode != 0 or Path(p).exists():
        raise OSError("the Recycle Bin refused %s: %s" % (p, (r.stderr or r.stdout).strip()[-300:]))
    return Path(os.environ.get("SystemDrive", "C:") + "\\$Recycle.Bin")


# What Windows' GetDriveTypeW says a drive is: a USB stick or SD card (removable) and a network
# share keep no Recycle Bin, so sending a file there deletes it for good, without a word.
DRIVE_REMOVABLE, DRIVE_REMOTE = 2, 4


def _drive_root(p):
    """The drive (M:\\) or network share (\\\\server\\share\\) p is on."""
    return Path(Path(p).resolve().anchor)


def _windows_drive_kind(p):
    root = str(mc._drive_root(p))
    if root.startswith("\\\\"):
        return mc.DRIVE_REMOTE
    try:
        import ctypes
        return ctypes.windll.kernel32.GetDriveTypeW(root)
    except (ImportError, AttributeError, OSError):
        return 0


def _beside_root(p):
    """The top of the drive p is on, where Library keeps its own .tidy-trash: the drive letter or share on
    Windows, the volume's mount point elsewhere (/Volumes/Media on a Mac, never / for a drive plugged in)."""
    return mc._drive_root(p) if mc.IS_WINDOWS else mc._volume_root(p)


def _trash_beside(p, original=False):
    """A drive whose Trash can't be used: Tidy Up's own hidden trash at the top of that drive, a dated
    folder a day, so nothing is ever deleted outright. (Still a rename: nothing is copied.) On Windows, a
    drive with no Recycle Bin; on a Mac, a drive whose .Trashes macOS refuses. original: a shrunk file's, in a
    folder of its own that day, as it goes first when the drive needs room."""
    top = mc._beside_root(p) / ".tidy-trash"
    day = top / (mc.datetime.now().strftime("%Y-%m-%d") + (ORIGINALS if original else ""))
    day.mkdir(parents=True, exist_ok=True)
    if mc.IS_WINDOWS:
        try:
            import ctypes
            ctypes.windll.kernel32.SetFileAttributesW(str(top), 0x2)  # hidden, as $RECYCLE.BIN is
        except (ImportError, AttributeError, OSError):
            pass
    dest = day / p.name
    n = 1
    while dest.exists():
        n += 1
        dest = day / ("%s %d%s" % (p.stem if p.is_file() else p.name, n, p.suffix if p.is_file() else ""))
    os.rename(str(p), str(dest))
    mc.make_room(top)
    return dest


# How long a day's folder in .tidy-trash is kept: a week (it was 30 days, and shrinking once put 72 GB
# of originals there in two days on a drive with 71 GB free). The settings carry it (trash.keep_days, from
# internal/media's TrashKeepDays), as long as the trash log keeps Undo's lines.
TIDY_TRASH_DAYS = 7
# What a day's folder of shrunk files' originals is called after its date: each has its smaller copy in the library.
ORIGINALS = " originals"


def trash_keep_days():
    try:
        return max(1, int(mc.cfg("trash", "keep_days", mc.TIDY_TRASH_DAYS)))
    except (TypeError, ValueError):
        return mc.TIDY_TRASH_DAYS


def undoable_run(run):
    """Whether Undo can put back what a run threw away (internal/media's undoable): not a Tdarr copy's
    original (collect, and a film or TV run), nor the old music library. A run is <kind>-<action>-<time>."""
    parts = (run or "").split("-")
    kind, action = (parts[0], "-".join(parts[1:-1])) if len(parts) >= 3 else ("", "")
    return not (action == "collect" or action == "run" and kind in ("movies", "tv") or kind == "music" and action == "free-space")


def _undo_reaches():
    """The day folders a line of the trash log, of a run Undo can put back, points into."""
    reached = set()
    log = os.environ.get("HOMELAB_MEDIA_TRASH_LOG")
    if log and Path(log).is_file():
        for line in Path(log).read_text(encoding="utf-8", errors="replace").splitlines():
            try:
                e = json.loads(line)
            except ValueError:
                continue
            to = e.get("to") or ""
            if to and mc.undoable_run(e.get("run")):
                reached.add(os.path.normcase(os.path.realpath(str(Path(to).parent))))
    return reached


def _trash_days(top):
    """A .tidy-trash's day folders, oldest first, as (date, folder): only real folders named for a date."""
    if top.is_symlink() or not top.is_dir():
        return []
    out = []
    for day in sorted(top.iterdir()):
        try:
            when = mc.datetime.strptime(day.name[:-len(ORIGINALS)] if day.name.endswith(ORIGINALS) else day.name, "%Y-%m-%d")
        except ValueError:
            continue
        if not day.is_symlink() and day.is_dir():
            out.append((when, day))
    return out


def _tidy_trash_tops():
    tops = set()
    for r in mc.media_roots():
        try:
            if r and Path(r).exists():
                tops.add(mc._beside_root(r) / ".tidy-trash")
        except OSError:
            continue
    return sorted(tops)


def empty_old_tidy_trash(now=None):
    """On a drive with no Recycle Bin, Tidy Up keeps what it throws away in .tidy-trash at the drive's top,
    a folder a day (_trash_beside). Days older than a week (trash_keep_days) go for good, unless a line of
    the trash log Undo can still put back points into one; only real folders named for a date, never
    through a link. What went, as paths."""
    now = now or mc.datetime.now()
    keep = mc.trash_keep_days()
    reached = mc._undo_reaches()
    gone = []
    for top in mc._tidy_trash_tops():
        for when, day in mc._trash_days(top):
            if (now - when).days <= keep or \
                    os.path.normcase(os.path.realpath(str(day))) in reached and not day.name.endswith(ORIGINALS):
                continue
            try:
                shutil.rmtree(str(day))
            except OSError as e:
                ui.to_log("NOTE   couldn't empty %s: %s" % (day, e))
                continue
            gone.append(str(day))
    return gone


ROOM_MARGIN = 5  # making room goes on until the drive is this many points above getting full
NO_ROOM = 10  # percent free under which even a shrunk file's original from today goes: its smaller copy is in the library


def free_percent(p):
    u = shutil.disk_usage(str(p))
    return 100.0 * u.free / u.total if u.total else 100.0


def make_room(path, now=None):
    """Library's trash must never fill a drive. While the drive path is on is getting full
    (free under the watchdog's percent, trash.room_percent) or filling fast (its runway, trash.filling), its
    .tidy-trash is emptied oldest day first: shrunk files' originals first, then the days Undo can't reach, then
    the rest, until the drive is ROOM_MARGIN points above getting full. What was thrown away today or yesterday
    stays, whatever the room: a run may still need it back (an album beets then failed on was gone for good). So do
    originals, unless the drive has little left (NO_ROOM). What went, as (folder, bytes); said as a warning."""
    try:
        top = mc._beside_root(Path(path)) / ".tidy-trash"
    except OSError:
        return []
    days = mc._trash_days(top)
    if not days:
        return []
    try:
        pct = float(mc.cfg("trash", "room_percent", 15))
    except (TypeError, ValueError):
        pct = 15.0
    filling = bool(mc.cfg("trash", "filling", False))
    try:
        free = mc.free_percent(top.parent)
    except OSError:
        return []
    if free >= pct and not filling:
        return []
    now = now or mc.datetime.now()
    today = now.strftime("%Y-%m-%d")
    reached = mc._undo_reaches()
    held = lambda d: os.path.normcase(os.path.realpath(str(d))) in reached
    older = [d for when, d in days if (now.date() - when.date()).days > 1]
    originals = [d for _, d in days if d.name.endswith(ORIGINALS) and (d in older or free < NO_ROOM)]
    others = [d for d in older if not d.name.endswith(ORIGINALS)]
    order = originals + [d for d in others if not held(d)] + [d for d in others if held(d)]
    roomy = free >= pct + mc.ROOM_MARGIN
    if roomy:  # filling fast, room enough for now: all but today's
        order = [d for d in order if not d.name.startswith(today)]
    gone = []
    for day in order:
        if not roomy and free >= pct + mc.ROOM_MARGIN:
            break
        size = mc.folder_size(day)
        try:
            shutil.rmtree(str(day))
        except OSError as e:
            ui.to_log("NOTE   couldn't empty %s: %s" % (day, e))
            continue
        gone.append((str(day), size))
        try:
            free = mc.free_percent(top.parent)
        except OSError:
            break
    if gone:
        ui.warn("%s was getting full: emptied %s of Library's trash (%s) to make room"
                % (top.parent.name or str(top.parent), "%d %s" % (len(gone), "day" if len(gone) == 1 else "days"),
                   ", ".join(Path(d).name for d, _ in gone)))
    return gone


def note_thrown(src, dest, by=None):
    """Note what went to the Trash under this run (the app's HOMELAB_MEDIA_RUN), for Undo: where it
    was, and where it is now (none for the Recycle Bin, which doesn't say). by: what took its place, which
    Undo puts in the Trash first."""
    run, log = os.environ.get("HOMELAB_MEDIA_RUN"), os.environ.get("HOMELAB_MEDIA_TRASH_LOG")
    if not run or not log:
        return
    try:
        Path(log).parent.mkdir(parents=True, exist_ok=True)
        with open(log, "a", encoding="utf-8") as f:
            f.write(json.dumps({"run": run, "from": str(src), "to": str(dest) if dest else "", **({"by": str(by)} if by else {}),
                                "at": mc.datetime.now().strftime("%Y-%m-%dT%H:%M:%S")}) + "\n")
    except OSError as e:
        ui.to_log("NOTE   couldn't note %s for Undo: %s" % (src, e))


def trash(p, dry_run=False, by=None):
    """Move a file or folder to the system Trash (Recycle Bin on Windows). Never deletes outright.
    Returns where it went. by: the file about to take its place. Everything the engines throw away goes through here."""
    p = Path(p)
    if not p.exists() and not p.is_symlink():
        return None
    if dry_run:
        return p
    src = Path(os.path.abspath(str(p)))
    dest = mc._trash(p)
    mc.note_thrown(src, None if mc.IS_WINDOWS and dest and dest.name == "$Recycle.Bin" else dest, *([by] if by else []))
    return dest


def trash_original(p):
    """trash(), for a big original whose smaller copy was made and checked. On a Mac's other drive, and a Windows
    one with no Recycle Bin, it goes in .tidy-trash, which empties itself (empty_old_tidy_trash, make_room): macOS
    never empties a drive's own Trash, and originals there fill the drive."""
    p = Path(p)
    if mc.IS_WINDOWS:
        beside = p.exists() and mc._windows_drive_kind(p) in (mc.DRIVE_REMOVABLE, mc.DRIVE_REMOTE)
    else:
        beside = mc.IS_MAC and mc._trash_dir(p)[0].parent.name == ".Trashes"
    if beside:
        src = Path(os.path.abspath(str(p)))
        try:
            dest = mc._trash_beside(p, original=True)
        except OSError as e:  # a drive's top that can't be written: its Trash, as before
            ui.to_log("NOTE   no .tidy-trash for %s (%s)" % (p, e))
        else:
            mc.note_thrown(src, dest)
            return dest
    return mc.trash(p)


def _trash(p):
    if mc.IS_WINDOWS:
        if mc._windows_drive_kind(p) in (mc.DRIVE_REMOVABLE, mc.DRIVE_REMOTE):
            return mc._trash_beside(p)
        return mc._trash_windows(p)
    files, info = mc._trash_dir(p)
    if mc.IS_MAC and files.parent.name == ".Trashes":
        try:
            return mc._trash_mac_volume(p, files)
        except PermissionError as e:
            # macOS keeps a drive's .Trashes from a program without Full Disk Access ("Operation not
            # permitted"): Library's own trash on the same drive instead.
            ui.to_log("NOTE   %s refused (%s): kept in .tidy-trash on the same drive" % (files, e))
            return mc._trash_beside(p)
    files.mkdir(parents=True, exist_ok=True)
    dest = files / p.name
    n = 1
    while dest.exists() or (info and (info / (dest.name + ".trashinfo")).exists()):
        n += 1
        dest = files / ("%s %d%s" % (p.stem if p.is_file() else p.name, n, p.suffix if p.is_file() else ""))
    if info:
        info.mkdir(parents=True, exist_ok=True)
        (info / (dest.name + ".trashinfo")).write_text(
            "[Trash Info]\nPath=%s\nDeletionDate=%s\n" % (urllib.parse.quote(str(p.resolve())),
                                                         mc.datetime.now().strftime("%Y-%m-%dT%H:%M:%S")),
            encoding="utf-8")
    try:
        os.rename(str(p), str(dest))
    except OSError:
        # A Trash on another drive (a read-only volume root, say): the home Trash, by copy.
        shutil.move(str(p), str(dest))
    return dest


def _trash_mac_volume(p, files):
    """A drive's own Trash on a Mac (.Trashes/<uid> at its top), by rename. PermissionError when macOS
    refuses it, before anything is moved."""
    files.mkdir(parents=True, exist_ok=True)
    try:
        os.chmod(str(files), 0o700)
    except OSError:
        pass
    dest = files / p.name
    n = 1
    while dest.exists():
        n += 1
        dest = files / ("%s %d%s" % (p.stem if p.is_file() else p.name, n, p.suffix if p.is_file() else ""))
    os.rename(str(p), str(dest))
    return dest
