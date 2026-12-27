"""The inbox: what a download is, and whether it is ready: settled, not held by qBittorrent, unpacked."""
import json
import os
import re
import shutil
import time
import zipfile
from pathlib import Path

import comics_inbox
import games_file
import media_common as mc
from tv_organizer import parse_episode, PACK_RE, SEASON_DIR_RE
from video_engine import human

mo = mc.mo
ui = mc.ui


SPOKEN_GENRES = {"audiobook", "audiobooks", "audio book", "speech", "spoken", "spoken word", "books & spoken",
                 "podcast", "hörbuch", "audiolibro"}


NOT_BOOK_RE = re.compile(r"(?i)invoice|receipt|statement|ticket|boarding|order|bill|payslip|tax|form|contract|"
                         r"resume|cv[\W_]|letter|scan_|screenshot|manual|warranty|quote|policy")


# ============================================================== the apps' own folders in downloads
# Where an app's folder holds songs: each album in it is a download of its own.
ALBUM_FOLDERS = {"soulseek", "droppedneedle", "droppedneedle-usenet", "music"}


# One album over several discs (Album/CD1, Album/Disc 2): one download, not one for each disc.
DISC_RE = re.compile(r"(?i)^(cd|dis[ck]|vinyl|side)[\s._-]*([0-9]{1,2}|[a-d])\b")


def is_app_folder(p):
    """An app's own folder in downloads (slskd's soulseek, DroppedNeedle's, qBittorrent's tv…, as the homelab lists
    them): never a download itself, so never filed, trashed or listed whole; what's in it is."""
    key = os.path.normcase(str(p)).casefold()
    return any(os.path.normcase(str(mc.expand(f))).casefold() == key for f in mc.cfg("inbox", "app_folders") or [])


# Where Lidarr, Sonarr and Radarr put what they replaced (their recycling bin, downloads/recycle): the copy a better one
# took the place of, so filing it brings the old one back (the owner, Dec 23: clean songs back in Music).
RECYCLE = {"recycle", "recycled", "recycle bin", "recyclebin", ".recycle"}


def is_recycle(p, folder):
    """The apps' recycling bin, directly in an inbox folder, or anything in it. An album called Recycle deeper down isn't."""
    try:
        parts = Path(p).relative_to(folder).parts
    except ValueError:
        return False
    return bool(parts) and parts[0].casefold() in RECYCLE and (Path(folder) / parts[0]).is_dir()


def albums_in(d, depth=3):
    """The albums under one entry of an app's songs folder: DroppedNeedle files Artist/Album, so Artist isn't one."""
    if not d.is_dir() or d.is_symlink() or not depth:
        return [d]
    inside = [p for p in sorted(d.iterdir()) if not mc.is_hidden(p)]
    folders = [p for p in inside if p.is_dir()]
    if not folders or all(DISC_RE.match(p.name) for p in folders) or \
            any(p.is_file() and p.suffix.lower() in mc.MUSIC_EXT | mc.AUDIOBOOK_EXT for p in inside):
        return [d]
    return [a for p in folders for a in albums_in(p, depth - 1)]


def downloads_in(folder, holds=([], None)):
    """Each download in an inbox folder. An app's own folder stands for what's in it, or for nothing while the
    homelab leaves it whole to another app (slskd's, to DroppedNeedle): that isn't waiting on anyone."""
    out = []
    for item in sorted(folder.iterdir()):
        if is_recycle(item, folder):
            continue
        if not (is_app_folder(item) and item.is_dir()):
            out.append(item)
        elif not any(path == item for path, _ in holds[0]):
            albums = item.name.casefold() in ALBUM_FOLDERS
            if any(is_app_folder(p) for p in item.iterdir()):  # ROMarrNG's: a folder for each console, in its own
                out.extend(downloads_in(item, holds))
                continue
            for p in sorted(item.iterdir()):
                out.extend(albums_in(p) if albums and not mc.is_hidden(p) else [p])
    return out


# ============================================================== what's in a download
def settled(item, minutes):
    """Finished: nothing changed for N minutes, no partial files."""
    newest = item.stat().st_mtime
    if item.is_dir():
        for dirpath, dirnames, filenames in os.walk(str(item)):
            for fn in filenames:
                if Path(fn).suffix.lower() in mc.PARTIAL_EXT:
                    return False, "still downloading"
                if fn.startswith("._"):
                    continue
                try:
                    newest = max(newest, os.stat(os.path.join(dirpath, fn)).st_mtime)
                except OSError:
                    return False, "changing"
    elif item.suffix.lower() in mc.PARTIAL_EXT:
        return False, "still downloading"
    elif item.stat().st_size == 0 or any(item.with_name(item.name + e).exists() for e in mc.PARTIAL_EXT):
        # Firefox keeps an empty Movie.mkv beside Movie.mkv.part, aria2 a Movie.mkv.aria2 beside the
        # file it fills; neither file's own time changes while it downloads.
        return False, "still downloading"
    age = time.time() - newest
    if age < minutes * 60:
        return False, "waiting (%d min without changes needed)" % minutes
    return True, ""


def torrent_holds():
    """What qBittorrent still has in hand, as the homelab read it just before this sweep
    (HOMELAB_MEDIA_TORRENTS): each torrent still downloading or sharing ("held", its folder or file
    here), and, when qBittorrent couldn't be read, its whole downloads folder ("unread"). No file: no
    qBittorrent running, nothing held."""
    p = os.environ.get("HOMELAB_MEDIA_TORRENTS")
    if not p:
        return [], None
    try:
        data = json.loads(Path(p).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return [], None
    held = [(Path(h["path"]), h.get("why") or "qBittorrent still has it") for h in data.get("held") or [] if h.get("path")]
    unread = data.get("unread")
    if unread and unread.get("root"):
        unread = (Path(unread["root"]), unread.get("why") or "waiting: qBittorrent couldn't be read")
    else:
        unread = None
    return held, unread


def _within(p, root):
    try:
        p.relative_to(root)
        return True
    except ValueError:
        return False


def held_by_torrent(item, holds):
    """Why qBittorrent keeps an item for now, or "": a torrent still downloading or sharing is the item,
    sits inside it (a category folder such as tv/), or holds it. Filed now, qBittorrent would lose its
    files (Missing files), or the item would be filed half-done."""
    held, unread = holds
    if unread and _within(item, unread[0]):
        return unread[1]
    for path, why in held:
        if _within(item, path) or _within(path, item):
            return why
    return ""


def pdf_pages(p):
    tool = mc.which("pdfinfo")
    if tool:
        r = mc.run([tool, str(p)], timeout=30)
        m = re.search(r"(?m)^Pages:\s+(\d+)", r.stdout)
        if m:
            return int(m.group(1))
    try:
        data = p.read_bytes()[:50 * 1024 * 1024]
    except OSError:
        return 0
    m = re.findall(rb"/Count\s+(\d+)", data)
    if m:
        return max(int(x) for x in m)
    return len(re.findall(rb"/Type\s*/Page[^s]", data))


def is_book(p):
    """An .epub is a book; a .pdf only when it reads like one: long, and not an invoice or a form."""
    ext = p.suffix.lower()
    if ext in (".epub", ".mobi", ".azw3", ".azw"):
        return True
    if ext != ".pdf" or NOT_BOOK_RE.search(p.stem):
        return False
    return p.stat().st_size >= 512 * 1024 and pdf_pages(p) >= int(mc.cfg("inbox", "pdf_min_pages") or 50)


BOOK_WORDS_RE = re.compile(r"(?i)audio[\s_.-]?books?|unabridged|narrated|h[öo]rbuch")


# How a CD, vinyl or studio rip names itself, as a book never does. Not "box set": books come in those too.
RIP_RE = re.compile(r"(?i)(?<![^\W_])(?:flac|alac|eac|xld|wavpack|24[\s_-]?bits?|discography|vinyl[\s_-]?rip)(?![^\W_])")


LOSSLESS_EXT = {".flac", ".wav", ".aiff", ".aif", ".alac", ".ape", ".wv"}


def reads_like_music(name):
    """Whether a download's or a book's name is a music rip's: "Some Album (1991) [3CD] [EAC-FLAC]"."""
    return bool(RIP_RE.search(name)) and not BOOK_WORDS_RE.search(name)


def spoken_word(files, item):
    """Whether songs are a book. A box set kept as one long file for each disc is as long as a book in parts, and one
    was filed, and merged, as an audiobook (the owner, Dec 27): length alone says so only when nothing says music."""
    if any(f.suffix.lower() == ".m4b" for f in files) or BOOK_WORDS_RE.search(item.name):
        return True
    try:
        facts = [mc.media_facts(mc.ffprobe(f)) for f in files[:12]]
    except RuntimeError:
        return bool(BOOK_WORDS_RE.search(str(item)))
    genres = {(f["tags"].get("genre") or "").strip().lower() for f in facts}
    if genres & SPOKEN_GENRES:
        return True
    if RIP_RE.search(item.name) or all(f.suffix.lower() in LOSSLESS_EXT for f in files):
        return False
    if BOOK_WORDS_RE.search(str(item)):  # the folder it came in: an audiobooks category
        return True
    if mo.map_genre(sorted(genres - {""})):
        return False
    return long_parts(files, facts)


def long_parts(files, facts):
    durs = [f["duration"] for f in facts if f["duration"]]
    # A book in many long parts: tracks of 15 minutes and more, hours in all.
    return len(files) >= 3 and bool(durs) and sum(durs) / len(durs) >= 900 and sum(durs) * len(files) / len(durs) >= 3 * 3600


def said_book(files):
    """Songs dropped on Audiobooks: a book when their length allows it, whatever they are kept as (FLAC). Short
    ones with no other sign stay a question."""
    try:
        return long_parts(files, [mc.media_facts(mc.ffprobe(f)) for f in files[:12]])
    except RuntimeError:
        return False


def classify(item):
    """{kind: [paths]} for one download (a file or a folder); for games, what games_file found in it."""
    # A link is Decypharr's, to a film or an episode it streams: Sonarr and Radarr file those, never the sweep.
    # A folder with one in it goes to its engine file by file, so the link stays.
    found = [item] if item.is_file() else mc.walk_files(item)
    files = [f for f in found if not f.is_symlink()]
    whole = item.is_dir() and len(files) == len(found)
    out = {}
    games = games_file.find(item)
    if games:
        # A game's own notes, sound and film go in with it: nothing else in the download is filed apart.
        return {"games": games}
    books = [f for f in files if f.suffix.lower() in mc.BOOK_EXT and is_book(f)]
    if books:
        out["books"] = books
    comics = comics_inbox.find(files)
    if comics:
        out["comics"] = comics
    videos = [f for f in files if f.suffix.lower() in mc.VIDEO_EXT]
    if videos:
        episodic = any(parse_episode(v.name, v.parent) for v in videos) or \
            bool(PACK_RE.search(item.name)) or any(SEASON_DIR_RE.match(v.parent.name) for v in videos)
        out["tv" if episodic else "movies"] = [item] if whole else videos
    audio = [f for f in files if f.suffix.lower() in mc.MUSIC_EXT | mc.AUDIOBOOK_EXT]
    if audio:
        if spoken_word(audio, item):
            out["audiobooks"] = [item] if whole else audio
        else:
            out["music"] = [item] if whole else audio
    return out


ARCHIVES = {".rar": ".rar", ".7z": ".7z"}


# A .rar's later parts (.r00, .r01…) and .7z's (.7z.001): one archive, said once.
ARCHIVE_PART_RE = re.compile(r"(?i)\.(r\d{2}|7z\.\d{3}|\d{3})$")


ARCHIVE_WHY = ("It's packed in a %s file, which Library doesn't open. Open it (double-click it), and what's inside "
               "is filed next time; or Leave it.")


def archive_in(item):
    """The kind of archive a download is or holds (".rar", ".7z"), or "": a .zip is unpacked by the sweep itself."""
    files = [item] if item.is_file() else [p for p in item.rglob("*") if p.is_file() and not p.name.startswith("._")]
    for f in files:
        suffix = f.suffix.lower()
        if suffix in ARCHIVES:
            return ARCHIVES[suffix]
        if ARCHIVE_PART_RE.search(f.name):
            return ".7z" if ".7z." in f.name.lower() else ".rar"
    return ""


def leftovers_only(item):
    """True when what's left of a download is nothing worth keeping."""
    if not item.exists():
        return False
    if item.is_symlink() or (item.is_dir() and any(p.is_symlink() for p in item.rglob("*"))):
        return False  # Decypharr's links
    files = [item] if item.is_file() else [p for p in item.rglob("*") if p.is_file()]
    keep = mc.VIDEO_EXT | mc.MUSIC_EXT | mc.AUDIOBOOK_EXT | {".epub", ".mobi", ".azw3", ".cbz", ".cbr", ".zip", ".rar", ".7z", ".dmg",
                                                              ".exe", ".msi", ".pkg", ".iso", ".docx", ".xlsx"}
    return all(f.suffix.lower() not in keep and (f.suffix.lower() != ".pdf") for f in files)


# ============================================================== zip files
UNZIP_SPARE = 1024 ** 3  # what a drive keeps free after a zip is unpacked


def unzip(zp, into):
    """Unpack safely: nothing may land outside the folder (no '../', no absolute paths)."""
    into.mkdir(parents=True, exist_ok=True)
    root = into.resolve()
    with zipfile.ZipFile(str(zp)) as z:
        # A download built to swell (a few KB that say gigabytes) would fill the drive. zipfile reads each file
        # only to its listed size, so the listed sizes are added up first, and the drive keeps UNZIP_SPARE free.
        need = sum(i.file_size for i in z.infolist() if not i.is_dir())
        free = shutil.disk_usage(str(root)).free
        if need > free - UNZIP_SPARE:
            raise RuntimeError("%s unpacks to %s, and its drive has %s free; not unpacked"
                               % (zp.name, human(need), human(max(free, 0))))
        for info in z.infolist():
            name = info.filename.replace("\\", "/")
            if name.startswith("/") or re.match(r"^[A-Za-z]:", name):
                raise RuntimeError("%s holds an absolute path; not unpacked" % zp.name)
            target = (into / name).resolve()
            if not (target == root or str(target).startswith(str(root) + os.sep)):
                raise RuntimeError("%s tries to write outside its folder; not unpacked" % zp.name)
            if Path(name).name.startswith("._") or "__MACOSX" in name:
                continue
            if info.is_dir():
                target.mkdir(parents=True, exist_ok=True)
                continue
            target.parent.mkdir(parents=True, exist_ok=True)
            with z.open(info) as src, open(str(target), "wb") as dst:
                shutil.copyfileobj(src, dst)
    return into
