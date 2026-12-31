"""The inbox: Needs a look (what could not be filed, and why), naming one by hand, Keep both, Leave it, and Undo."""
import json
import os
import re
import shutil
import sys
import time
from pathlib import Path

import books_handoff
import comics_inbox
import games_file
import inbox_file
import media_common as mc
import music_tags
import trash_restore
from tv_organizer import parse_episode
from video_engine import SAMPLE_RE
from inbox_classify import classify, held_by_torrent, is_app_folder, leftovers_only, reads_like_music, settled, torrent_holds, unzip
from inbox_file import describe

mo = mc.mo
ui = mc.ui


MBID_RE = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")


def undo(entry_id):
    """Put what one entry filed back where it came from: a single file to its own name, a folder's files into
    that folder again; then the sweep leaves it until it changes."""
    entries = mc.filed_entries()
    entry = next((e for e in entries if e.get("id") == entry_id), None)
    if not entry:
        mc.die("Nothing filed today has that id: it may be older than the record keeps")
    if any(e.get("undone") == entry_id for e in entries):
        mc.die("%s was put back already" % entry["title"])
    if not entry.get("undo"):
        mc.die("%s can't be put back from here" % entry["title"])
    if entry.get("moved"):
        undo_moved(entry)
        return
    if entry.get("book"):
        undo_book(entry)
        return
    files = [Path(f) for f in entry.get("files") or [] if Path(f).exists()]
    if not files:
        mc.die("%s isn't in the library any more: nothing to put back" % entry["title"])
    src = Path(entry["from"])
    # The record is under data/, which a homelab moved in from someone else's file brings: only files in a
    # library go back, and only into an inbox folder, so a line can't move any other file, or put one anywhere.
    if not all(mc.inside(f, mc.library_roots()) for f in files) or not mc.inside(src, mc.inbox_roots()):
        mc.die("%s can't be put back from here: it isn't from an inbox folder into a library" % entry["title"])
    ui.title("Inbox", "putting %s back" % entry["title"])
    parts = parts_of_entry(entry)
    if parts:
        dest = parts_back(entry, parts)
        mc.trash(files[0])
    elif len(files) == 1 and not src.is_dir() and src.suffix.lower() == files[0].suffix.lower():
        dest = mc.unique_path(src)
        dest.parent.mkdir(parents=True, exist_ok=True)
        mc.move_file(files[0], dest)
    else:
        src.mkdir(parents=True, exist_ok=True)
        for f in files:
            mc.move_file(f, mc.unique_path(src / f.name))
        dest = src
    back = put_back_aside(entry)
    for f in files:
        mc.remove_empty_dirs(f.parent, keep_root=False) if f.parent.exists() else None
    tried = mc.load_state("inbox", {"failed": {}})
    tried.setdefault("kept", {})[str(dest)] = dest.stat().st_mtime
    # In Needs a look, in case it went to the wrong place: say what it is, or leave it.
    note_why(tried, dest, entry.get("kind") or "", "You put it back. Say what it is, or leave it.")
    save(tried)
    mc.note_filed({"undone": entry_id, "title": entry["title"]})
    ui.ok("Put %s back in %s" % (entry["title"], mc.pretty_path(dest.parent)))
    if back:
        ui.ok("The library's earlier copy is back in its place")
    ui.result(action="undo", ok=True, id=entry_id, to=str(dest), restored=back)


def thrown_by(run):
    """What one run put in the Trash: [{from, to}] (HOMELAB_MEDIA_TRASH_LOG)."""
    log = os.environ.get("HOMELAB_MEDIA_TRASH_LOG")
    return trash_restore.thrown(log, run) if log and run else []


def parts_of_entry(entry):
    """The parts a merged book was made from, as (where it was, where it is in the Trash): only when every one is
    still there, and may go back. [] otherwise. A record from before the parts were kept has them in the Trash's log."""
    src = Path(entry.get("from") or "")
    lines = entry.get("merged") or []
    if not lines and entry.get("kind") == "audiobooks":
        lines = [e for e in thrown_by(entry.get("run")) if Path(e["from"]).suffix.lower() in mc.MUSIC_EXT | mc.AUDIOBOOK_EXT]
    if not lines or not mc.inside(src, mc.inbox_roots()):
        return []
    out = []
    for e in lines:
        was, at = Path(e.get("from") or ""), Path(e.get("to") or ".")
        # From a zip, the parts were in the folder it was unpacked to; they go into one of the download's name.
        for top in (src, src.parent / ".tidy-unzip" / src.name):
            if top in was.parents or was == top:
                rel = was.relative_to(top)
                break
        else:
            if entry.get("merged"):
                return []
            continue  # another download's, filed in the same sweep
        if ".." in rel.parts or not e.get("to") or not mc.trashed_from(was, at) or not at.is_file():
            return []
        out.append((src / rel if rel.parts else src, at))
    return out


def parts_back(entry, parts):
    """The parts back in the inbox folder, each under its own name. Where the download is again."""
    for to, at in parts:
        to = mc.unique_path(to)
        to.parent.mkdir(parents=True, exist_ok=True)
        mc.move_file(at, to)
        info = at.parent.parent / "info" / (at.name + ".trashinfo")
        if at.parent.name == "files" and info.is_file():
            info.unlink()
    return Path(entry["from"])


# ============================================================== music filed as an audiobook
MUSIC_BOOK = "It's music, not a book."
MUSIC_BOOK_GONE = "It's music, not a book, and its songs are gone."


def music_books():
    """The audiobooks whose name is a music rip's (a box set, one long file a disc, taken for a book before Dec 27, 2026):
    [(folder, its record, its songs in the Trash)]."""
    lib = mc.expand(mc.cfg("audiobooks", "library") or "")
    if not lib or not lib.is_dir():
        return []
    try:
        found = [t for a in sorted(lib.iterdir()) if a.is_dir() and not mc.is_hidden(a)
                 for t in sorted(a.iterdir()) if t.is_dir() and reads_like_music(t.name)]
    except OSError:
        return []
    if not found:
        return []
    entries, out = mc.filed_entries(), []
    for t in found:
        entry = next((e for e in reversed(entries) if e.get("kind") == "audiobooks"
                      and any(t in Path(f).parents for f in e.get("files") or [])), None)
        out.append((t, entry, parts_of_entry(entry) if entry else []))
    return out


def to_music(path):
    """Move to Music: the songs as they came are taken from the Trash and filed as the album they are; the one long
    file made of them goes to the Trash. Nothing happens unless every song is still there."""
    folder, entry, parts = next((x for x in music_books() if str(x[0]) == str(Path(path))), (None, None, []))
    if not folder:
        mc.die("%s isn't there any more" % Path(path).name)
    if not parts:
        mc.die(MUSIC_BOOK_GONE)
    ui.title("Inbox", "moving %s to Music" % folder.name)
    tried = mc.load_state("inbox", {"failed": {}})
    item = parts_back(entry, parts)
    mc.trash(folder)
    mc.remove_empty_dirs(folder.parent, keep_root=False)
    mc.note_filed({"undone": entry["id"], "title": entry["title"]})
    mc.Servers().ping(folder, "audiobooks")
    ok, res = inbox_file.engine("music", [item], True)
    files = res.get("songs_filed") or res.get("filed") or []
    if ok and files:
        mc.note_filed(describe("music", item, files, res))
        if item.is_dir() and leftovers_only(item):
            mc.trash(item)
        elif item.is_dir():
            mc.remove_empty_dirs(item, keep_root=False)
        ui.ok("Moved %s to Music" % folder.name)
    elif item.exists():
        # Its songs are a download again, and Needs a look asks which album they are.
        tried.setdefault("failed", {})[str(item)] = item.stat().st_mtime
        note_why(tried, item, "music", friendly_why("music", res.get("why")))
        ui.ok("%s is out of your audiobooks. Which album it is comes next." % folder.name)
    save(tried)
    ui.result(action="music", ok=True, filed=files, path=str(item))


def undo_moved(entry):
    """Undo for a download's games or comics (games_file.py, comics_inbox.py): each back where it was,
    whole; the sweep then leaves them."""
    ui.title("Inbox", "putting %s back" % entry["title"])
    kind = "comics" if entry.get("kind") == "comics" else "games"
    back = (comics_inbox if kind == "comics" else games_file).put_back(entry["moved"])
    if not back:
        mc.die("%s isn't in the library any more: nothing to put back" % entry["title"])
    src = Path(entry["from"])
    item = src if src.is_dir() and mc.inside(src, mc.inbox_roots()) else Path(back[0])
    tried = mc.load_state("inbox", {"failed": {}})
    tried.setdefault("kept", {})[str(item)] = item.stat().st_mtime
    note_why(tried, item, kind, "You put it back. Say what it is, or leave it.")
    save(tried)
    mc.note_filed({"undone": entry["id"], "title": entry["title"]})
    ui.ok("Put %s back in %s" % (entry["title"], mc.pretty_path(item.parent)))
    ui.result(action="undo", ok=True, id=entry["id"], to=str(item), restored=[])


def undo_book(entry):
    """Undo for a book Calibre-Web added: the download is back where it was, and the sweep then leaves it."""
    ui.title("Inbox", "putting %s back" % entry["title"])
    dest = books_handoff.take_back(entry)
    tried = mc.load_state("inbox", {"failed": {}})
    tried.setdefault("kept", {})[str(dest)] = dest.stat().st_mtime
    note_why(tried, dest, "books", "You put it back. Say what it is, or leave it.")
    save(tried)
    mc.note_filed({"undone": entry["id"], "title": entry["title"]})
    ui.ok("Put %s back in %s" % (entry["title"], mc.pretty_path(dest.parent)))
    ui.result(action="undo", ok=True, id=entry["id"], to=str(dest), restored=[])


def put_back_aside(entry):
    """The library's copies a download took the place of come back from the Trash, each to its own place:
    without this, Undo left the library with neither copy. Only from the Trash of that place's drive, only into
    a library, and never over something that's there now. What came back, as paths."""
    back = []
    for a in entry.get("put_aside") or []:
        src, at = Path(a.get("from") or ""), Path(a.get("to") or "")
        if not a.get("to") or not src.is_absolute() or not mc.inside(src, mc.library_roots()):
            continue
        if not mc.trashed_from(src, at) or not at.exists() or src.exists():
            ui.warn("%s stays in %s: put it back from there" % (src.name, mc.trash_words("%TRASH%")))
            continue
        src.parent.mkdir(parents=True, exist_ok=True)
        os.rename(str(at), str(src))
        info = at.parent.parent / "info" / (at.name + ".trashinfo")
        if at.parent.name == "files" and info.is_file():
            info.unlink()
        back.append(str(src))
    return back


# ============================================================== Needs a look
VIDEO_KINDS = ("movies", "tv")


def note_why(tried, path, kind, why):
    tried.setdefault("why", {})[str(path)] = {"kind": kind, "why": why, "at": time.strftime("%Y-%m-%dT%H:%M:%S")}


def friendly_why(kind, text):
    """The engine's warning, said for Needs a look."""
    if not text or "from its name" in text:
        return {"movies": "Couldn't tell which film it is from its name.",
                "tv": "Couldn't tell which show and episode it is from its name.",
                "music": "Couldn't tell which album these songs are."}.get(kind, "Couldn't file it.")
    return text


def album_guess(path):
    """The artist and album a folder's name says, and how many songs it holds: what Choose album starts from."""
    artist, album, _ = music_tags.parse_download_name(path.name if path.is_dir() else path.stem)
    songs = len(mc.walk_files(path, mc.MUSIC_EXT)) if path.is_dir() else 1
    return {k: v for k, v in (("artist", artist), ("album", album), ("songs", songs)) if v}


def needs_list(tried):
    """What's waiting for a person: downloads an engine couldn't place, and what Undo put back; not what
    Leave it left, nor what's gone."""
    out, left, why, waiting = [], tried.get("left") or {}, tried.get("why") or {}, tried.get("waiting") or {}
    for p in dict.fromkeys(list(tried.get("failed") or {}) + list(tried.get("kept") or {})):
        path = Path(p)
        if p in left or p in waiting or not path.exists():
            continue  # one that failed, then went on downloading, is said once: as waiting, below
        w = why.get(p) or {}
        n = {"path": p, "name": path.name, "kind": w.get("kind") or "", "why": w.get("why") or "Couldn't file it.",
             "since": w.get("at") or ""}
        if n["kind"] == "music":
            n.update(album_guess(path))
        out.append(n)
    for folder, _, parts in music_books():
        if str(folder) not in left:
            out.append({"path": str(folder), "name": folder.name, "kind": "audiobooks", "since": "",
                        "why": MUSIC_BOOK if parts else MUSIC_BOOK_GONE, **({"tomusic": True} if parts else {})})
    # What the sweep is waiting on, and has been for a while (a download that never finished, a torrent still
    # shared, qBittorrent unread): said here with its reason, rather than only as "2 waiting".
    seen = {n["path"] for n in out}
    for p, w in waiting.items():
        path = Path(p)
        if p in left or p in seen or not path.exists():
            continue
        out.append({"path": p, "name": path.name, "kind": w.get("kind") or "", "why": w.get("why") or "Waiting.",
                    "since": w.get("at") or "", "waiting": True})
    return out


# A download left this long without a change, and still not filed, is shown in Needs a look.
STUCK_MINUTES = 30


def waiting_words(why):
    """The sweep's reason for waiting, as Needs a look says it."""
    if why == "still downloading":
        return ("It still looks unfinished: it's empty, or a .part, .crdownload or .download file is beside it. "
                "If its download stopped, delete that file or download it again; or Leave it.")
    if why == "changing":
        return "It kept changing while Library looked. It's filed once it stays the same."
    if why.startswith("waiting: "):
        why = why[len("waiting: "):]
    if not why:
        return "Waiting."
    return why if why.startswith("qBittorrent") else why[:1].upper() + why[1:]


def note_waiting(tried, waiting, now=None):
    """tried["waiting"]: what this sweep left waiting for long enough to be worth a look, with why."""
    now = now or time.time()
    out = {}
    for w in waiting:
        p = Path(w["path"])
        try:
            age = now - p.stat().st_mtime
        except OSError:
            continue
        why = w.get("why") or ""
        if p.suffix.lower() in mc.PARTIAL_EXT and p.with_suffix("").exists():
            continue  # Song.mp3.crdownload beside Song.mp3: said once, on Song.mp3
        if why.startswith("waiting (") or age < STUCK_MINUTES * 60:
            continue  # it changed in the last minutes: filed on its own once it settles
        prev = (tried.get("waiting") or {}).get(str(p)) or {}
        out[str(p)] = {"kind": guess_kind(p), "why": waiting_words(why),
                       "at": prev.get("at") or time.strftime("%Y-%m-%dT%H:%M:%S")}
    tried["waiting"] = out


def guess_kind(p):
    try:
        kinds = classify(p)
    except OSError:
        return ""
    return next(iter(kinds), "")


def save(tried):
    """The inbox's record, and Needs a look's copy of it for the app (HOMELAB_MEDIA_NEEDS)."""
    for key in ("failed", "kept", "why", "left", "waiting"):
        tried[key] = {k: v for k, v in (tried.get(key) or {}).items() if Path(k).exists()}
    mc.save_state("inbox", tried)
    target = os.environ.get("HOMELAB_MEDIA_NEEDS")
    if target:
        t = Path(target)
        t.parent.mkdir(parents=True, exist_ok=True)
        tmp = t.with_suffix(".tmp")
        tmp.write_text(json.dumps(needs_list(tried), ensure_ascii=False), encoding="utf-8")
        os.replace(str(tmp), str(t))


def forget(tried, path):
    for key in ("failed", "kept", "why", "left", "waiting"):
        (tried.get(key) or {}).pop(str(path), None)


def waiting_item(path):
    """A download Needs a look offers, checked: still there, and in an inbox folder (never a library's file)."""
    item = Path(path)
    if not item.exists():
        mc.die("%s isn't there any more" % item.name)
    if not mc.inside(item, mc.inbox_roots()):
        mc.die("%s isn't in a folder Library files from" % item.name)
    if is_app_folder(item):
        mc.die("%s is an app's own folder: it stays" % item.name)
    return item


def keep_both(path):
    """Keep both: songs that are in the library already are filed all the same (the library's copies stay)."""
    item = waiting_item(path)
    tried = mc.load_state("inbox", {"failed": {}})
    forget(tried, item)
    work, temp = item, None
    if item.is_file() and item.suffix.lower() == ".zip":
        temp = item.parent / ".tidy-unzip" / item.stem
        work = unzip(item, temp)
    try:
        ok, res = inbox_file.engine("music", [work], True, extra=["--keep-both"])
    finally:
        if temp is not None:
            shutil.rmtree(str(temp.parent), ignore_errors=True)
    files = res.get("songs_filed") or res.get("filed") or []
    if ok and files:
        entry = describe("music", item, files, res)
        if temp is None:
            mc.note_filed(entry)  # Undo moves these songs back to where they were
        if temp is not None:
            mc.trash(item)
        elif item.is_dir() and leftovers_only(item):
            mc.trash(item)
        elif item.is_dir():
            mc.remove_empty_dirs(item, keep_root=False)
    elif item.exists():
        tried.setdefault("failed", {})[str(item)] = item.stat().st_mtime
        note_why(tried, item, "music", "Still couldn't file it: " + friendly_why("music", res.get("why")))
    save(tried)
    if ok and files:
        ui.ok("Filed %s, beside the copies you had" % item.name)
    ui.result(action="keep", ok=bool(ok and files), filed=files, path=str(item), why=res.get("why") or "")
    if not (ok and files):
        sys.exit(1)


def discard(path):
    """Trash it: a download goes to the Trash (the Trash itself puts it back). So does music filed as an audiobook, the
    one thing of a library's that Needs a look lists."""
    book = any(str(folder) == str(Path(path)) for folder, _, _ in music_books())
    item = Path(path) if book else waiting_item(path)
    # One that failed, then went on downloading: the app's list may be from before that.
    if not book and (not settled(item, 0)[0] or held_by_torrent(item, torrent_holds())):
        mc.die("%s is still downloading or shared: it stays" % item.name)
    tried = mc.load_state("inbox", {"failed": {}})
    forget(tried, item)
    mc.trash(item)
    if book:
        mc.remove_empty_dirs(item.parent, keep_root=False)
        mc.Servers().ping(item, "audiobooks")
    save(tried)
    ui.ok(mc.trash_words("%s went to %TRASH%") % item.name)
    ui.result(action="discard", ok=True, path=str(item))


def leave(*paths):
    """Leave it, or Leave all: the sweep never files them, and Needs a look stops asking. No file is touched."""
    items = [p for p in map(Path, paths) if p.exists()]
    if not items:
        mc.die("%s isn't there any more" % Path(paths[0]).name)
    tried = mc.load_state("inbox", {"failed": {}})
    for item in items:
        forget(tried, item)
        tried.setdefault("kept", {})[str(item)] = item.stat().st_mtime
        tried.setdefault("left", {})[str(item)] = True
    save(tried)
    for item in items:
        ui.ok("Left %s where it is" % item.name)
    ui.result(action="leave", ok=True, path=str(items[0]))


def episode_name(show, season, ep):
    return "%s S%02dE%s" % (show, season, "E".join("%02d" % e for e in ep))


def name_album(item, words):
    """Choose album: the album the person picked (a MusicBrainz release) is written onto the songs, and
    they're filed as it. The files keep their place; only their tags change before beets files them."""
    mbid = (words[0] if words else "").strip().lower()
    if len(words) != 1 or not MBID_RE.match(mbid):
        mc.die("Which album? name <path> album <MusicBrainz release id>")
    ui.title("Inbox", "filing %s as the album you picked" % item.name)
    tried = mc.load_state("inbox", {"failed": {}})
    forget(tried, item)
    ok, res = inbox_file.engine("music", [item], True, extra=["--album", mbid])
    files = res.get("songs_filed") or res.get("filed") or []
    if ok and files:
        entry = describe("music", item, files, res)
        entry["did"] = ["named by you, then filed"] + entry["did"]
        mc.note_filed(entry)
        if item.is_dir() and leftovers_only(item):
            mc.trash(item)
        elif item.is_dir():
            mc.remove_empty_dirs(item, keep_root=False)
    elif item.exists():
        tried.setdefault("failed", {})[str(item)] = item.stat().st_mtime
        note_why(tried, item, "music", "Still couldn't file it: " + friendly_why("music", res.get("why")))
    save(tried)
    if ok and files:
        ui.ok("Filed %s as %s" % (item.name, entry["title"]))
    ui.result(action="name", ok=bool(ok and files), filed=files, path=str(item), why=res.get("why") or "")
    if not (ok and files):
        sys.exit(1)


def name_as(path, what, words):
    """Rename a download as the person says (a film's title and year, a show's season and episode) so the
    engine can place it, and file it. A folder of episodes keeps each file's own episode number."""
    item = Path(path)
    if not item.exists():
        mc.die("%s isn't there any more" % item.name)
    # The path comes from Needs a look's record, under data/, which a homelab moved in from someone else's file
    # brings: only something inside an inbox folder (links and .. resolved) is renamed and filed.
    if not mc.inside(item, mc.inbox_roots()):
        mc.die("%s isn't in a folder Library watches for downloads" % item.name)
    if is_app_folder(item):
        mc.die("%s is an app's own folder: it stays" % item.name)
    if what == "album":
        return name_album(item, words)
    kind = {"movie": "movies", "episode": "tv"}.get(what)
    if not kind or not words or not mc.safe_name(words[0]).strip():
        mc.die('Say what it is: name <path> movie "<title>" [<year>], episode "<show>" <season> [<episode>], '
               'or album <MusicBrainz release id>')
    title = mc.safe_name(words[0]).strip()
    try:
        nums = [int(w) for w in words[1:3]]
    except ValueError:
        mc.die("The year, season and episode are numbers")
    if kind == "tv" and not nums:
        mc.die("Which season?")
    ui.title("Inbox", "filing %s as you named it" % item.name)
    videos = [item] if item.is_file() else [v for v in mc.walk_files(item, mc.VIDEO_EXT)
                                             if not SAMPLE_RE.search(v.stem)]
    if not videos:
        mc.die("There's no video in %s" % item.name)
    if kind == "movies":
        base = "%s (%d)" % (title, nums[0]) if nums else title
        renames = {max(videos, key=lambda v: v.stat().st_size): base}
    else:
        season = nums[0]
        if len(videos) == 1:
            ep = [nums[1]] if len(nums) > 1 else (parse_episode(videos[0].name, videos[0].parent) or {}).get("episodes")
            if not ep:
                mc.die("Which episode?")
            renames = {videos[0]: episode_name(title, season, ep)}
        else:
            renames = {}
            for v in videos:
                ep = (parse_episode(v.name, v.parent) or {}).get("episodes")
                if ep:
                    renames[v] = episode_name(title, season, ep)
            if not renames:
                mc.die("None of its videos says which episode it is")
        base = "%s S%02d" % (title, season)
    tried = mc.load_state("inbox", {"failed": {}})
    forget(tried, item)
    moved = {}
    for v, stem in renames.items():
        to = v.with_name(stem + v.suffix.lower())
        if to != v:
            to = mc.unique_path(to)
            os.rename(str(v), str(to))
        moved[v] = to
    work = moved.get(item, item)
    if item.is_dir():
        work = item.with_name(mc.safe_name(base)) if item.name != mc.safe_name(base) else item
        if work != item:
            work = mc.unique_path(work)
            os.rename(str(item), str(work))
    ok, res = inbox_file.engine(kind, [work], True)
    files = res.get("filed") or []
    if ok and files:
        entry = describe(kind, item, files, res)
        entry["did"] = ["named by you, then filed"] + [d for d in entry["did"] if d != "renamed and filed"]
        mc.note_filed(entry)
        if work.is_dir() and leftovers_only(work):
            mc.trash(work)
        elif work.is_dir():
            mc.remove_empty_dirs(work, keep_root=False)
    elif work.exists():
        tried.setdefault("failed", {})[str(work)] = work.stat().st_mtime
        note_why(tried, work, kind, "Still couldn't place it: " + friendly_why(kind, res.get("why")))
    save(tried)
    if ok and files:
        ui.ok("Filed %s as %s" % (item.name, base))
    ui.result(action="name", ok=bool(ok and files), filed=files, path=str(work), why=res.get("why") or "")
    if not (ok and files):
        sys.exit(1)
