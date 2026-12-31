#!/usr/bin/env python3
"""
What the Tidy Up engines share: the screen and app events, the settings file, the Trash, ffprobe,
Tdarr's API, the media servers' targeted refreshes, and subtitle alignment. The last four are in a
file a job (media_trash.py, media_probe.py, media_tdarr.py, media_servers.py), imported back at the
end of this one, so an engine reaches all of it as mc.<name>.

The screen/event code, the settings file and the confirmation prompt are the music organizer's
own (music_ui.py and music_config.py, imported, not copied; its settings are mo.config.CFG), so every engine speaks the same --events json as
music_organizer.py and books_organizer.py:
  {"type": "title"|"step"|"progress"|"working"|"ok"|"warn"|"fail"|"info"|"kv"|"cmd"|"result", ...}

Everything here uses pathlib and runs the same on macOS, Linux and Windows (E:\\ drives too).
Python 3.8 or newer, standard library only.
"""
import json
import os
import re
import shutil
import signal
import subprocess
import sys
import time
import unicodedata
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime
from pathlib import Path, PurePosixPath

HERE = Path(os.path.abspath(__file__)).parent
if str(HERE) not in sys.path:
    sys.path.insert(0, str(HERE))

import music_organizer as mo  # noqa: E402  (only its screen, settings and helpers are used)

ui = mo.ui
die = mo.die


class Expected(RuntimeError):
    """A stop that isn't a fault (Tdarr wants a sign-in): said as it is, without "Something unexpected
    went wrong" or a traceback."""


def run_main(main):
    """The organizers' run_main, with an Expected stop said plainly."""
    def guarded():
        try:
            main()
        except Expected as e:
            die(str(e))
    mo.run_main(guarded)
fmt_n = mo.fmt_n
fmt_time = mo.fmt_time
pretty_path = mo.pretty_path

IS_WINDOWS = os.name == "nt"
IS_MAC = sys.platform == "darwin"

VIDEO_EXT = {".mkv", ".mp4", ".m4v", ".avi", ".mov", ".wmv", ".ts", ".m2ts", ".webm", ".mpg", ".mpeg", ".flv"}
MUSIC_EXT = {".flac", ".mp3", ".m4a", ".aac", ".ogg", ".oga", ".opus", ".wav", ".aiff", ".aif", ".alac",
             ".wma", ".ape", ".wv", ".dsf"}
AUDIOBOOK_EXT = {".m4b"}
BOOK_EXT = {".epub", ".pdf", ".mobi", ".azw3", ".azw", ".cbz", ".cbr"}
SUB_EXT = {".srt", ".ass", ".ssa", ".sub", ".idx", ".vtt", ".sup"}
# Files a download is still writing; an item with one of these isn't finished.
PARTIAL_EXT = {".part", ".crdownload", ".download", ".!qb", ".partial", ".tmp", ".aria2", ".opdownload"}

# Folders the engines keep their own working files in; never scanned, never scrubbed.
WORK_DIRS = {".music-cleanup", ".homelab-comics", ".tdarr-output", ".tidy-staging", ".tidy-unzip", ".tidy-trash", ".Trashes", ".Trash",
             "$RECYCLE.BIN", "System Volume Information", "@eaDir", "lost+found", ".stfolder"}


# ============================================================== settings
def load_settings(path=None, yes=False, events=None):
    """Load homelab_media.json (the homelab writes it before each run) and the --yes/--events flags."""
    if events == "json":
        ui.use_events()
    mo.config.YES = bool(yes)
    mo.load_config(path)
    return mo.config.CFG


def cfg(section, key=None, default=None):
    sec = mo.config.CFG.get(section) or {}
    if key is None:
        return sec
    v = sec.get(key)
    return default if v in (None, "") else v


def expand(p):
    """A settings path: ~ and environment variables expanded, resolved where it exists."""
    if not p:
        return None
    path = Path(os.path.expandvars(os.path.expanduser(str(p))))
    try:
        return path.resolve() if path.exists() else path
    except OSError:
        return path


def library_dir(section):
    lib = expand(cfg(section, "library"))
    if not lib:
        die("Which %s folder?" % section, "Set it in Settings › Library, or pass --library.")
    if not lib.is_dir():
        die("Folder not found: %s" % lib, "Is the drive plugged in? Check the path and try again.")
    return lib


def state_file(name):
    """A small JSON record an engine keeps between runs (~/.homelab-media/<name>.json)."""
    return mo.state_dir() / ("%s.json" % name)


def load_state(name, default=None):
    p = state_file(name)
    if p.is_file():
        try:
            return json.loads(p.read_text(encoding="utf-8"))
        except ValueError:
            ui.warn("%s was damaged; starting a fresh record (the old one is kept beside it)." % pretty_path(p))
            p.replace(p.with_suffix(".damaged.json"))
    return json.loads(json.dumps(default if default is not None else {}))


def save_state(name, data):
    """Saved whole or not at all: through a temporary file of this save's own (two jobs can keep the same
    record: a film scan and Collect both keep movies.json), then renamed into place."""
    import tempfile
    p = state_file(name)
    fd, tmp = tempfile.mkstemp(dir=str(p.parent), prefix=p.stem + ".", suffix=".saving")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            f.write(json.dumps(data, indent=1, ensure_ascii=False, default=str))
        os.replace(tmp, str(p))
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


# ============================================================== files
def _real(p):
    """A path with its links, and Windows' short names, resolved: how the engines compare folders."""
    try:
        return os.path.realpath(str(p))
    except (OSError, ValueError):
        return str(p)


def is_hidden(p):
    return p.name.startswith(".") or p.name.startswith("._") or p.name in WORK_DIRS


def walk_files(root, exts=None, skip_hidden=True):
    """Every file under root (sorted, so runs are repeatable), skipping working folders and ._ files."""
    root = Path(root)
    out = []
    for dirpath, dirnames, filenames in os.walk(str(root)):
        dirnames[:] = sorted(d for d in dirnames if not (skip_hidden and (d.startswith(".") or d in WORK_DIRS)))
        for fn in sorted(filenames):
            if fn.startswith("._") or (skip_hidden and fn.startswith(".")):
                continue
            p = Path(dirpath) / fn
            if exts is None or p.suffix.lower() in exts:
                out.append(p)
    return out


# Windows' device names: a file named one of them, with any extension after it (nul.mkv,
# CON.Air (1997)), can't be made or opened there.
_RESERVED = re.compile(r"(?i)(CON|PRN|AUX|NUL|COM[0-9\u00b9\u00b2\u00b3]|LPT[0-9\u00b9\u00b2\u00b3])\s*(\..*)?")


def nfc(s):
    """One spelling for a name: a Mac writes é as e + accent (NFD), most else as one letter (NFC).
    Linux's file systems and Windows keep both, as two different names, so the engines write NFC."""
    return unicodedata.normalize("NFC", str(s))


def name_key(s):
    """How two names are compared as one: the same letters, whatever the case, punctuation, or spelling."""
    return re.sub(r"\W+", "", nfc(s)).casefold()


def safe_name(s, limit=180):
    """A file or folder name every file system takes (exFAT, NTFS, APFS, ext4): no characters any of
    them refuse, no Windows device name, no dot or space at the end, and at most limit bytes (ext4
    and APFS count a name's bytes, 255 at most, and one Chinese or Japanese letter is three)."""
    s = re.sub(r'[<>:"/\\|?*\x00-\x1f]', " ", nfc(s))
    s = re.sub(r"\s+", " ", s).strip().rstrip(".").strip()
    if _RESERVED.fullmatch(s):
        s = "_" + s
    s = s or "Unknown"
    if len(s.encode("utf-8")) > limit:
        s = s.encode("utf-8")[:limit].decode("utf-8", "ignore")
        # A letter's accent cut from it is dropped with it.
        while s and unicodedata.combining(s[-1]):
            s = s[:-1]
    return s.rstrip(" .") or "Unknown"


def same_volume(a, b):
    try:
        return os.stat(str(a)).st_dev == os.stat(str(b)).st_dev
    except OSError:
        return False


def move_file(src, dst):
    """Move a file, making the folders; a rename on the same drive, a verified copy across drives."""
    src, dst = Path(src), Path(dst)
    dst.parent.mkdir(parents=True, exist_ok=True)
    if dst.exists():
        if str(src) != str(dst) and _same_file(src, dst) and not _same_file(src.parent, dst.parent):
            # Two names for one file in two folders (a hard link: how a download and its library copy share
            # their bytes): the library has it already, so this name goes. A rename between them does
            # nothing at all, and left the download's name in the library as .tidy-rename.
            src.unlink()
            return dst
        if str(src) != str(dst) and _same_file(src, dst):
            # A new spelling of the same name (heat → Heat, or é spelled another way) on a drive that
            # treats them as one (a Mac's, Windows'): through a name of its own, so the new one shows.
            step = unique_path(dst.with_name(dst.name + ".tidy-rename"))
            os.rename(str(src), str(step))
            os.rename(str(step), str(dst))
            return dst
        raise FileExistsError(str(dst))
    try:
        os.rename(str(src), str(dst))
        return dst
    except OSError:
        pass
    # Another drive (EXDEV: the Mac's own disk to /Volumes/...): copied beside its new place under a name of
    # its own, checked, then renamed into place, and only then is the original removed. A copy that fails
    # part-way (the drive full, or unplugged) is removed rather than left in the library, and if the new
    # name was taken meanwhile, nothing is overwritten.
    tmp = unique_path(dst.with_name(dst.name + ".tidy-copy"))
    try:
        shutil.copy2(str(src), str(tmp))
        if tmp.stat().st_size != src.stat().st_size:
            raise IOError("copy of %s came out a different size" % src)
        if dst.exists():
            raise FileExistsError(str(dst))
        os.replace(str(tmp), str(dst))
    except BaseException:
        try:
            tmp.unlink()
        except OSError:
            pass
        raise
    src.unlink()
    return dst


def _same_file(a, b):
    try:
        return os.path.samefile(str(a), str(b))
    except OSError:
        return False


def unique_path(p):
    p = Path(p)
    if not p.exists():
        return p
    for i in range(2, 10000):
        cand = p.with_name("%s (%d)%s" % (p.stem, i, p.suffix))
        if not cand.exists():
            return cand
    raise FileExistsError(str(p))


def remove_empty_dirs(root, keep_root=True, keep_top=False):
    """Remove folders with nothing in them (or only .DS_Store/Thumbs.db/._ files), deepest first. keep_top keeps the
    folders directly in root too: in an inbox folder those are apps' own (slskd's soulseek, DroppedNeedle's,
    Decypharr's sonarr), handed to their containers, and a container whose folder goes from under it breaks."""
    root = Path(root)
    removed = []
    if not root.is_dir():
        return removed
    junk = {".DS_Store", "Thumbs.db", "desktop.ini"}
    for dirpath, dirnames, filenames in sorted(os.walk(str(root)), key=lambda t: -t[0].count(os.sep)):
        d = Path(dirpath)
        if any(part in WORK_DIRS for part in d.relative_to(root).parts):
            continue
        if keep_root and d == root or keep_top and d.parent == root:
            continue
        try:
            entries = list(d.iterdir())
        except OSError:
            continue
        if all(e.is_file() and (e.name in junk or e.name.startswith("._")) for e in entries):
            for e in entries:
                try:
                    e.unlink()
                except OSError:
                    pass
            try:
                d.rmdir()
                removed.append(d)
            except OSError:
                pass
    return removed


def folder_size(p):
    p = Path(p)
    if p.is_file():
        return p.stat().st_size
    return sum(f.stat().st_size for f in p.rglob("*") if f.is_file())


# ============================================================== commands
def run(cmd, timeout=None, check=False, env=None):
    """Run a command quietly; its output goes to the log. Tests replace subprocess.run."""
    ui.to_log("       $ " + " ".join(str(c) for c in cmd))
    try:
        r = subprocess.run([str(c) for c in cmd], capture_output=True, text=True, encoding="utf-8",
                           errors="replace", timeout=timeout, env=env, stdin=subprocess.DEVNULL)
    except FileNotFoundError:
        raise RuntimeError("%s isn't installed" % cmd[0])
    except subprocess.TimeoutExpired:
        raise RuntimeError("%s took longer than %ds" % (Path(str(cmd[0])).name, timeout))
    if check and r.returncode != 0:
        raise RuntimeError("%s failed: %s" % (Path(str(cmd[0])).name, (r.stderr or r.stdout).strip()[-400:]))
    return r


def stop_child(p):
    """Ctrl-C or the app's Stop, for an engine another one runs: it stops at its own safe point (songs set aside for
    a replacement go back), rather than being killed in the middle. In a terminal it heard Ctrl-C itself."""
    try:
        p.wait(timeout=1)
        return
    except subprocess.TimeoutExpired:
        pass
    if IS_WINDOWS:
        p.terminate()
    else:
        p.send_signal(signal.SIGINT)
    try:
        p.wait(timeout=12)
        return
    except subprocess.TimeoutExpired:
        pass
    p.kill()


def which(name, setting=None):
    """A tool from the settings, from PATH, or from the usual install places (Homebrew, winget, Tidy Up's Install)."""
    if setting and Path(os.path.expanduser(setting)).exists():
        return str(Path(os.path.expanduser(setting)))
    found = shutil.which(name)
    if found:
        return found
    extra = ["/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", str(Path.home() / ".local" / "bin"),
             # What Tidy Up's Install fetched (ffmpeg, ffprobe): after PATH, so one installed another way comes first.
             str(Path.home() / ".homelab-media" / "bin"),
             # Homebrew and Nix on Linux: how a SteamOS Deck, whose / is read-only, gets ffmpeg.
             str(Path.home() / ".nix-profile" / "bin"), "/nix/var/nix/profiles/default/bin", "/home/linuxbrew/.linuxbrew/bin"]
    if IS_WINDOWS:
        extra += [r"C:\ffmpeg\bin", str(Path(os.environ.get("LOCALAPPDATA", "")) / "Microsoft" / "WinGet" / "Links")]
    for d in extra:
        for cand in (Path(d) / name, Path(d) / (name + ".exe")):
            if cand.is_file():
                return str(cand)
    return None


# ============================================================== HTTP
def _origin(url):
    u = urllib.parse.urlsplit(url)
    return (u.scheme.lower(), (u.hostname or "").lower(), u.port or {"http": 80, "https": 443}.get(u.scheme.lower()))


class _KeysStayHome(urllib.request.HTTPRedirectHandler):
    """A redirect is followed, but to another host (or scheme, or port) only Accept and User-Agent go along:
    urlopen would carry every header, a server's key (X-Emby-Token, x-api-key, Authorization) included."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        new = super().redirect_request(req, fp, code, msg, headers, newurl)
        if new is not None and _origin(newurl) != _origin(req.full_url):
            keep = {"accept", "user-agent"}
            new.headers = {k: v for k, v in new.headers.items() if k.lower() in keep}
        return new


_opener = urllib.request.build_opener(_KeysStayHome)


# The most any answer is read to: room for a large library's list from Jellyfin, never without end. A call to an
# outside service (lrclib.net, MusicBrainz) asks for far less with max_bytes.
MAX_ANSWER = 64 * 1024 * 1024


def http_json(method, url, body=None, headers=None, timeout=30, form=False, max_bytes=MAX_ANSWER):
    data = None
    h = {"Accept": "application/json"}
    if body is not None:
        if form:
            data = urllib.parse.urlencode(body).encode()
            h["Content-Type"] = "application/x-www-form-urlencoded"
        else:
            data = json.dumps(body).encode()
            h["Content-Type"] = "application/json"
    h.update(headers or {})
    req = urllib.request.Request(url, data=data, method=method, headers=h)
    try:
        with _opener.open(req, timeout=timeout) as r:
            raw = r.read(max_bytes + 1)
        if len(raw) > max_bytes:
            raise RuntimeError("%s %s answered too large a reply (over %d MB)" % (method, re.sub(r"[?].*", "", url),
                                                                               max_bytes // (1024 * 1024)))
    except urllib.error.HTTPError as e:
        raise RuntimeError("%s %s answered %d" % (method, re.sub(r"[?].*", "", url), e.code))
    except (urllib.error.URLError, OSError) as e:
        raise RuntimeError("can't reach %s (%s)" % (re.sub(r"[?].*", "", url), getattr(e, "reason", e)))
    if not raw.strip():
        return None
    try:
        return json.loads(raw.decode("utf-8", "replace"))
    except ValueError:
        return raw.decode("utf-8", "replace")


def secret(name):
    """A key or password: from the environment the homelab passes (never on a command line)."""
    return os.environ.get(name) or ""


# ============================================================== what the inbox filed
def note_filed(entry):
    """One line in the record of what was filed from a watched folder (HOMELAB_MEDIA_FILED_LOG, the app's
    data/media-filed.jsonl), for What I did today and its Undo: the run, the time, and the entry's own
    fields. None without the record (a run from Terminal)."""
    log = os.environ.get("HOMELAB_MEDIA_FILED_LOG")
    if not log:
        return None
    entry = dict(entry, run=os.environ.get("HOMELAB_MEDIA_RUN", ""), at=datetime.now().isoformat(timespec="seconds"))
    Path(log).parent.mkdir(parents=True, exist_ok=True)
    with open(log, "a", encoding="utf-8") as f:
        f.write(json.dumps(entry, ensure_ascii=False) + "\n")
    return entry


def filed_entries():
    """Every line of the record, oldest first; [] without one."""
    log = os.environ.get("HOMELAB_MEDIA_FILED_LOG")
    out = []
    if log and Path(log).is_file():
        for line in Path(log).read_text(encoding="utf-8").splitlines():
            try:
                out.append(json.loads(line))
            except ValueError:
                continue
    return out


# ============================================================== power
def on_battery():
    """True when a laptop runs on battery now (the homelab checks too; this guards a run started by hand)."""
    try:
        if IS_MAC:
            r = run(["pmset", "-g", "batt"], timeout=10)
            return "Battery Power" in r.stdout
        if IS_WINDOWS:
            r = run(["powershell.exe", "-NoProfile", "-Command",
                     "(Get-CimInstance -ClassName BatteryStatus -Namespace root/wmi -ErrorAction SilentlyContinue).PowerOnline"],
                    timeout=20)
            return r.stdout.strip().lower() == "false"
        for ps in Path("/sys/class/power_supply").glob("*"):
            t = (ps / "type").read_text().strip() if (ps / "type").exists() else ""
            if t == "Mains" and (ps / "online").exists():
                return (ps / "online").read_text().strip() == "0"
    except (OSError, RuntimeError):
        pass
    return False


def stop_if_on_battery():
    if os.environ.get("HOMELAB_MEDIA_ALLOW_BATTERY") != "1" and on_battery():
        ui.warn("On battery: paused. It carries on where it stopped once this computer is plugged in.")
        ui.result(ok=False, paused="battery")
        sys.exit(130)


# ============================================================== shared CLI bits
def base_parser(prog, doc, actions):
    import argparse
    ap = argparse.ArgumentParser(prog=prog, description=doc, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("action", choices=actions)
    ap.add_argument("paths", nargs="*", help="file: the files or folders to file into the library")
    ap.add_argument("--config", help="settings file (homelab_media.json)")
    ap.add_argument("--library", help="the library folder (overrides the settings file)")
    ap.add_argument("--yes", action="store_true", help="don't ask for confirmation")
    ap.add_argument("--apply", action="store_true", help="make the changes (without it: a preview)")
    ap.add_argument("--events", choices=["text", "json"], help="json: one JSON object per line, for apps")
    ap.add_argument("--json", action="store_true", help="status: print it as JSON")
    # "shelf pictures --apply <id>": what comes after an option belongs to paths too. argparse's own way refuses it.
    ap.parse_args = ap.parse_intermixed_args
    return ap


def begin(args, section, banner):
    load_settings(args.config, yes=args.yes, events=args.events)
    if args.library:
        mo.config.CFG.setdefault(section, {})["library"] = args.library
    log = mo.reports_dir() / ("%s_tidy_log.txt" % section)
    ui.open_log(log, banner)
    return log


# The rest of what the engines share, one file a job; each is imported back here, so mc.<name> is still it.
from media_trash import (  # noqa: E402,F401
    TRASH, trash_words, _volume_root, _trash_dir, trashed_from, library_roots,
    inbox_roots, media_roots, inside, in_media_root, _trash_windows, DRIVE_REMOVABLE,
    DRIVE_REMOTE, _drive_root, _windows_drive_kind, _beside_root, _trash_beside, trash_original, TIDY_TRASH_DAYS,
    trash_keep_days, undoable_run, _undo_reaches, _trash_days, _tidy_trash_tops, empty_old_tidy_trash,
    ROOM_MARGIN, free_percent, make_room, note_thrown, trash, _trash,
    _trash_mac_volume,
)
from media_probe import (  # noqa: E402,F401
    VIDEO_RANK, AUDIO_RANK, LOSSLESS_AUDIO, ffprobe, _lang, media_facts,
    bloat_reasons, same_cut, video_more_efficient, audio_more_efficient, same_length, sync_subtitles,
)
from media_tdarr import (  # noqa: E402,F401
    tdarr, PACES, tdarr_pace, pace_tdarr, pace_words, Tdarr,
    TDARR_WORKDIR, LEFTOVER_AFTER, _newest, _size, COPY_FAILED, STILL_MAKING,
    STAGED_DONE, COPYING, staged_copy_there, staged_lost, staged_dead, clear_tdarr_leftovers,
    plugin_stack, plugins_in_step, tdarr_in_step,
)
from media_servers import (  # noqa: E402,F401
    Servers, navidrome_auth,
)
