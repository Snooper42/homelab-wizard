#!/usr/bin/env python3
"""
The inbox: watches Downloads, and files every finished download into the right library.

  python3 inbox.py scan              what's in the inbox and where each would go; changes nothing
  python3 inbox.py scan --apply      file what's ready (the homelab runs this every minute)
  python3 inbox.py undo <id>         put what one entry of What I did today filed back where it came
                                     from; the sweep then leaves it there until it changes
  python3 inbox.py name <path> movie "<title>" [<year>]
  python3 inbox.py name <path> episode "<show>" <season> [<episode>]
  python3 inbox.py name <path> album <MusicBrainz release id>
                                     a download Tidy Up couldn't place (Needs a look): rename it as you
                                     say, and file it
  python3 inbox.py leave <path>      Needs a look's Leave it: the sweep never touches it again
  python3 inbox.py organize <library> <path>... [--apply]
                                     files dropped on Library (or chosen with Choose files…) into that
                                     library now (music, movies, tv, books, audiobooks, or auto), with
                                     Undo in What I did today, as a download is

Before a film or an episode is filed, Radarr or Sonarr is asked what it is (inbox_check.py): one either reads
otherwise, or doesn't know, waits under Needs a look with both readings. Where the app isn't running, it's filed from
its name.

A download is ready once nothing in it has changed for 5 minutes and no partial file (.part,
.crdownload, .!qB...) is left; macOS's ._ files are ignored. In qBittorrent's downloads folder it
also waits until qBittorrent has finished the torrent and stopped sharing it (or it's gone), so the
file is moved once and qBittorrent never loses files it is still using. A .zip is unpacked into a hidden
temporary folder, filed from there, and the temporary folder removed.

Where things go:
  episodes and season packs (S01E04, 1x04, [Group] Show - 112)  → tv_organizer.py
  other videos                                                  → movies_organizer.py
  a short video that came with an album                         → beside the album's songs (inbox_bonus.py)
  books: .epub, and .pdf books, anywhere in a download           → the Calibre library
  spoken word (an .m4b, or many long tracks, or "audiobook")     → audiobook_organizer.py
  other audio                                                   → music_tidy.py (beets)
  games (cartridges, discs, sets)                               → RomM's roms/{platform} (games_file.py)
An app's own folder in downloads (slskd's soulseek, DroppedNeedle's, qBittorrent's tv) is never a download itself:
each download in it is, and the folder stays.

Every engine applies Shrink & Strip: a duplicate is kept only if it's leaner than the copy in the
library, and a bloated video goes through Tdarr before it's filed. Whatever a download leaves
behind once its media is filed (.nfo, .txt, samples, its empty folder) goes to the Trash.

For apps: --events json prints one JSON object per line; exit codes 0 ok, 1 error.

This file is the sweep, Library's organize, and the commands; inbox_classify.py says what a download
is and whether it's ready, inbox_file.py files it through each engine, inbox_bonus.py keeps an album's
videos with it, and inbox_needs.py keeps Needs a
look, naming by hand, Keep both, Leave it and Undo.
"""
import os
import shutil
import sys
import zipfile
from pathlib import Path

import books_handoff
import comics_inbox
import games_file
import inbox_bonus
import inbox_check
import inbox_file
import media_common as mc
from inbox_classify import (ARCHIVE_WHY, archive_in, classify, downloads_in, held_by_torrent, is_app_folder, is_book,
                            is_recycle, leftovers_only, said_book, settled, torrent_holds, unzip)
from inbox_file import KIND_TITLE, add_books, describe, plural
# put_back_aside is here for the tests, which call it as inbox.put_back_aside.
from inbox_needs import discard, put_back_aside, friendly_why, keep_both, leave, name_as, note_waiting, note_why, save, to_music, undo

mo = mc.mo
ui = mc.ui
__all__ = ["sweep", "organize", "main", "undo", "leave", "keep_both", "discard", "name_as", "to_music", "put_back_aside", "unzip", "note_why"]
SKIP_NAMES = {"music - needs attention", "incomplete", ".incomplete", "temp", "tmp", "torrents", "watch",
              "reports", "$recycle.bin"}
SKIP_PREFIX = ("music_cleanup_", "books_organizer", "calibre_cleanup", "navidrome-backup-", "cleanup_online_cache")

# Filed as they are, each with its own record of where it was: how, and the line that says so.
OWN_NAMES = {"games": (games_file.file_games, games_file.describe), "comics": (comics_inbox.file_comics, comics_inbox.describe)}


# ============================================================== the sweep
def inbox_folders():
    out = []
    for f in mc.cfg("inbox", "folders") or ["~/Downloads"]:
        p = mc.expand(f)
        if p and p.is_dir() and p not in out:
            out.append(p)
    return out


def skip(p):
    n = p.name.lower()
    return (p.name.startswith(".") or p.name.startswith("._") or n in SKIP_NAMES or n.startswith(SKIP_PREFIX)
            or n.endswith("_tidy_log.txt") or n == "desktop.ini" or n == "thumbs.db")


def stragglers(folder, minutes, holds=([], None)):
    """Loose books anywhere in an inbox folder, however deep (a manual download, LazyLibrarian's
    leftovers), that aren't inside a download still being written."""
    out = []
    for p in mc.walk_files(folder, {".epub", ".pdf", ".mobi", ".azw3"}):
        if any(skip(Path(part)) for part in p.relative_to(folder).parts[:-1]):
            continue
        if is_recycle(p, folder):
            continue
        parts = p.relative_to(folder).parts
        top = folder / parts[0]
        if is_app_folder(top) and len(parts) > 1:
            top = top / parts[1]  # the download it's in, not the app's whole folder
        if p.is_symlink():
            continue
        if p.parent != folder and settled(top, minutes)[0] and not held_by_torrent(top, holds) and is_book(p):
            out.append(p)
    return out


# Raised when the sweep learns to place what it once couldn't: what waits for one of these reasons is tried once more.
RULES = 3
OLD_WORDS = ("These songs don't say which artist", "The library has ", "Already in your library, as other songs",
             "Radarr finds no film ", "Which album is it?")


def look_again(tried):
    if (tried.get("rules") or 1) >= RULES:
        return
    tried["rules"] = RULES
    for p, w in list((tried.get("why") or {}).items()):
        if (w.get("why") or "").startswith(OLD_WORDS) and p in tried["failed"]:
            del tried["failed"][p], tried["why"][p]


def sweep(apply):
    minutes = float(mc.cfg("inbox", "settle_minutes") or 5)
    ui.title("Inbox", ", ".join(mc.pretty_path(f) for f in inbox_folders()) + ("" if apply else " (preview)"))
    if apply and os.environ.get("HOMELAB_MEDIA_ALLOW_BATTERY") != "1" and mc.on_battery():
        ui.say("On battery: new downloads wait until this computer is plugged in.")
        ui.result(action="inbox", ok=True, paused="battery", filed={}, waiting=[])
        return
    filed, waiting, failed, trashed, waiting_on_you, doubted = {}, [], [], [], [], []
    # A download that failed once waits until it changes, rather than failing every minute.
    tried = mc.load_state("inbox", {"failed": {}})
    for key in ("failed", "why", "waiting"):  # an app's folder, listed whole by an earlier version
        tried[key] = {k: v for k, v in (tried.get(key) or {}).items()
                      if not is_app_folder(k) and not any(is_recycle(k, f) for f in inbox_folders())}
    look_again(tried)
    holds = torrent_holds()
    found = [(f, downloads_in(f, holds)) for f in inbox_folders()]
    looked = inbox_file.counting(sum(len(items) for _, items in found) if apply else 0)
    for folder, items in found:
        temp_root = folder / ".tidy-unzip"
        for item in items:
            looked += 1
            if skip(item) or item.is_symlink() or not item.exists():
                continue
            ok, why = settled(item, minutes)
            if ok:
                why = held_by_torrent(item, holds)
                ok = not why
            if not ok:
                waiting.append({"path": str(item), "why": why})
                continue
            if tried["failed"].get(str(item)) == item.stat().st_mtime:
                # A Switch update that waited for its game goes in once the game has.
                if not games_file.game_came(item, (tried["why"].get(str(item)) or {}).get("why")):
                    continue
                del tried["failed"][str(item)], tried["why"][str(item)]
            # Put back by Undo: left alone until it changes.
            if (tried.get("kept") or {}).get(str(item)) == item.stat().st_mtime or str(item) in (tried.get("left") or {}):
                continue
            work, zipped = item, False
            if item.is_file() and item.suffix.lower() == ".zip" and not games_file.find(item):
                if not apply:
                    ui.kv(item.name, "→ unpacked, then filed")
                    continue
                try:
                    work = unzip(item, temp_root / item.stem)
                    zipped = True
                except (RuntimeError, zipfile.BadZipFile, OSError) as e:
                    ui.warn("%s: %s" % (item.name, e))
                    failed.append(str(item))
                    continue
            kinds, bonus = inbox_bonus.with_album(work, classify(work))
            if not kinds:
                if zipped:
                    shutil.rmtree(str(work), ignore_errors=True)
                packed = archive_in(item)
                if packed and apply:
                    # Packed in a .rar or .7z, which Tidy Up doesn't open: Needs a look says so, once.
                    tried["failed"][str(item)] = item.stat().st_mtime
                    note_why(tried, item, "", ARCHIVE_WHY % packed)
                    waiting_on_you.append(str(item))
                elif packed:
                    ui.kv(item.name, "→ packed (%s): open it, and what's inside is filed" % packed)
                continue  # not media: an installer, a document. Left alone.
            all_ok = True
            inbox_file.next_up(item.name, looked - 1)
            album, rest = inbox_bonus.left_behind(work, kinds) if apply else (None, [])
            if album:
                put = inbox_bonus.put_beside(rest, album)
                filed.setdefault("music", []).append(str(album))
                mc.note_filed(dict(describe("music", item.with_suffix("") if zipped else item, put, {}),
                                   did=["came with this album, so it's kept beside it"]))
                kinds = {}
            for kind, paths in kinds.items():
                if kind == "books":
                    added, dupes = add_books(paths, apply, tried, waiting, item if zipped else None)
                    if apply and len(added) + len(dupes) < len(paths):
                        all_ok = False
                    filed.setdefault("books", []).extend(added)
                    continue
                if kind in OWN_NAMES:
                    ok, res = OWN_NAMES[kind][0](paths, apply)
                    all_ok = all_ok and ok
                    filed.setdefault(kind, []).extend(res["filed"])
                    if res["filed"]:
                        mc.note_filed(OWN_NAMES[kind][1](item.with_suffix("") if zipped else item, res, work))
                    if apply and not ok:
                        doubted.append(str(item))
                        if item.exists():
                            tried["failed"][str(item)] = item.stat().st_mtime
                            note_why(tried, item, kind, res["why"])
                    continue
                if not apply:
                    ui.kv(item.name, "→ %s" % kind)
                    continue
                # A film or episode Radarr or Sonarr reads otherwise, or doesn't know, isn't filed under a guess.
                why = inbox_check.doubt(kind, paths)
                if why:
                    all_ok = False
                    tried["failed"][str(item)] = item.stat().st_mtime
                    note_why(tried, item, kind, why + ".")
                    doubted.append(str(item))
                    ui.warn("%s: %s" % (item.name, why))
                    continue
                ok, res = inbox_file.engine(kind, paths, apply)
                all_ok = all_ok and ok
                filed.setdefault(kind, []).extend(res.get("filed") or [])
                files = res.get("songs_filed") or res.get("filed") or []
                if ok and files:
                    # A zip's songs go back, on Undo, into a folder of the zip's name beside where it was (the zip
                    # itself goes to the Trash once filed): before, an album filed from a zip had no Undo at all.
                    entry = describe(kind, item.with_suffix("") if zipped else item, files, res)
                    mc.note_filed(inbox_bonus.noted(entry, bonus) if kind == "music" else entry)
                if not ok:
                    failed.append(str(item))
                    tried["failed"][str(item)] = item.stat().st_mtime
                    note_why(tried, item, kind, friendly_why(kind, res.get("why")))
            if not apply:
                continue
            if zipped:
                shutil.rmtree(str(work), ignore_errors=True)  # our own temporary folder
                if all_ok:
                    mc.trash(item)
                    trashed.append(str(item))
            elif all_ok and leftovers_only(item):
                mc.trash(item)  # the .nfo, samples, and folder a download leaves behind
                trashed.append(str(item))
        if apply and temp_root.is_dir():
            shutil.rmtree(str(temp_root), ignore_errors=True)
        loose = stragglers(folder, minutes, holds)
        if loose:
            added, _ = add_books(loose, apply, tried, waiting)
            filed.setdefault("books", []).extend(added)
        if apply:
            for d in mc.remove_empty_dirs(folder, keep_root=True, keep_top=True):
                ui.to_log("       removed empty folder %s" % d)
    if apply:
        rest = books_handoff.elsewhere(tried, inbox_folders()) if books_handoff.ingest() else []
        if rest:
            filed.setdefault("books", []).extend(add_books(rest, apply, tried, waiting)[0])
        note_waiting(tried, waiting)
        save(tried)
        inbox_file.next_up("", looked)
    n = sum(len(v) for v in filed.values())
    if apply:
        ui.ok("Filed %s from the inbox%s" % (mc.fmt_n(n), "; %d waiting" % len(waiting) if waiting else ""))
    ui.result(action="inbox", ok=not failed, applied=apply, filed=filed, waiting=waiting, failed=failed,
              trashed=trashed, packed=waiting_on_you, doubted=doubted)
    if failed:
        sys.exit(1)


LIBRARY_KINDS = ("music", "movies", "tv", "books", "audiobooks")


def organize(want, paths, apply):
    """Files what was dropped on Library into the library asked for, now: no wait for it to settle (the person
    chose it), each through the same engine a download goes through, with its Undo. auto files each by what it is."""
    if want != "auto" and want not in LIBRARY_KINDS:
        mc.die("Which library? %s, or auto" % ", ".join(LIBRARY_KINDS))
    filed, failed, nothing = {}, [], []
    # One thing dropped shows its engine's own bar; several, how many of them are done.
    inbox_file.counting(len(paths) if apply and len(paths) > 1 else 0)
    for n, raw in enumerate(paths):
        item = Path(raw).expanduser()
        if not item.exists():
            ui.warn("%s isn't there any more" % item.name)
            failed.append(str(item))
            continue
        inbox_file.next_up(item.name, n)
        kinds = classify(item)
        if want == "audiobooks" and want not in kinds and "music" in kinds:
            songs = [item] if item.is_file() else mc.walk_files(item, mc.MUSIC_EXT)
            if said_book(songs):  # length alone can't say; the person just did
                kinds = {want: kinds["music"]}
        bonus = []
        if want in ("auto", "music"):
            kinds, bonus = inbox_bonus.with_album(item, kinds)
        if want != "auto":
            kinds = {want: kinds[want]} if want in kinds else {}
        if not kinds:
            what = KIND_TITLE.get(want, "").lower() or "music, films, shows or books"
            ui.warn("%s has no %s in it: it's left where it is" % (item.name, what))
            nothing.append(str(item))
            continue
        for kind, files in kinds.items():
            if kind in OWN_NAMES:
                ok, res = OWN_NAMES[kind][0](files, apply)
                filed.setdefault(kind, []).extend(res["filed"])
                if res["filed"]:
                    mc.note_filed(OWN_NAMES[kind][1](item, res, item))
                if not ok:
                    failed.append(str(item))
                continue
            if kind == "books":
                held = []  # with Calibre-Web now: the next sweeps finish it
                added, dupes = add_books(files, apply, None, held)
                filed.setdefault("books", []).extend(added + [h["path"] for h in held])
                if apply and len(added) + len(dupes) + len(held) < len(files):
                    failed.append(str(item))
                continue
            if not apply:
                ui.kv(item.name, "→ %s" % KIND_TITLE[kind])
                continue
            ok, res = inbox_file.engine(kind, files, apply)
            filed.setdefault(kind, []).extend(res.get("filed") or [])
            done = res.get("songs_filed") or res.get("filed") or []
            if ok and done:
                entry = describe(kind, item, done, res)
                mc.note_filed(inbox_bonus.noted(entry, bonus) if kind == "music" else entry)
            if not ok:
                failed.append(str(item))
                ui.warn("%s: %s" % (item.name, friendly_why(kind, res.get("why"))))
    n = sum(len(v) for v in filed.values())
    if apply:
        ui.ok("Filed %s into %s" % (plural(n, "item"), KIND_TITLE.get(want, "your libraries")))
    ui.result(action="organize", ok=not failed, applied=apply, library=want, filed=filed, failed=failed, nothing=nothing)
    if failed:
        sys.exit(1)


def main():
    ap = mc.base_parser("inbox.py", __doc__, ["scan", "undo", "name", "leave", "keep", "discard", "music", "organize"])
    args = ap.parse_args()
    mc.begin(args, "inbox", "inbox %s" % (args.action if args.action != "scan" else "apply" if args.apply else "preview"))
    if args.action == "undo":
        if not args.paths:
            mc.die("Which one? inbox.py undo <id>")
        undo(args.paths[0])
        return
    if args.action == "leave":
        if not args.paths:
            mc.die("Which one? inbox.py leave <path>")
        leave(*args.paths)
        return
    if args.action in ("keep", "discard", "music"):
        if not args.paths:
            mc.die("Which one? inbox.py %s <path>" % args.action)
        {"keep": keep_both, "discard": discard, "music": to_music}[args.action](args.paths[0])
        return
    if args.action == "name":
        if len(args.paths) < 3:
            mc.die('inbox.py name <path> movie "<title>" [<year>], episode "<show>" <season> [<episode>], '
                   'or album <MusicBrainz release id>')
        name_as(args.paths[0], args.paths[1], args.paths[2:])
        return
    if args.action == "organize":
        if len(args.paths) < 2:
            mc.die("inbox.py organize <library> <path>...")
        organize(args.paths[0], args.paths[1:], args.apply)
        return
    sweep(args.apply)


if __name__ == "__main__":
    mc.run_main(main)
