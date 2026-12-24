"""cleanup: what's untidy in the music library, found in one look, and each part set right on its own.

  twice     the same album or song twice, heard to be the same recording: the lesser copy goes to the Trash
  artists   one artist under several names, put under the one picked: the tags and the folder change
  names     songs a download site signed, and ones with no artist, title or album (music_song_names.py)
  albums    album names with a note about the copy in them (explicit, clean, FLAC 24-96): the note goes from the tags
  missing   albums missing a song, with its name from MusicBrainz: only shown
  loose     a song away from its album goes to it; folders with nothing in them and a rip's own logs go to the Trash

A look changes nothing. Undo puts back what was thrown away, moved and renamed (trash_restore.py)."""
import hashlib
import os
import re
import sqlite3
import time
from collections import Counter, defaultdict
from pathlib import Path
from urllib.parse import quote

import media_common as mc
import music_album_names as an
from music_docker import keep_awake
from music_song_names import name_song, song_names
from music_songs import (SONGS, album_id, album_in, bare, disc_of, folder_of, fresh_key, library, lossless, names_in, plain, quality,
                         quality_words, set_names, song_in, under)
from music_tags import AUDIO_EXT, IMAGE_NAMES, akey, album_key
from music_tidy_album import MUSICBRAINZ, album_tracks
from music_tidy_common import USER_AGENT, mo, music_lib, need, ui
from music_tidy_explicit import CLEAN, differences, heard, unbroken
from music_tidy_file import SAME_SONG_SECONDS

PARTS = ("names", "twice", "artists", "albums", "missing", "loose")
STATE = "music_cleanup"
SHOWN = 400               # rows of one part in the result; the rest is counted
ASKED = 300               # albums asked about in one look; the answers are kept, so the next goes on from there
JUNK = {".ds_store", "thumbs.db", "desktop.ini"}
# What a rip or a download leaves beside its songs. A .cue is never one: a whole-disc rip is played by it.
STRAY = {".log", ".nfo", ".sfv", ".md5", ".ffp", ".accurip", ".url"}
LISTS = {".m3u", ".m3u8"}


def ident(*parts):
    return hashlib.sha1("\n".join(str(p) for p in parts).encode("utf-8", "surrogatepass")).hexdigest()[:12]


# ============================================================== the same thing twice
def same_recording(a, b, book):
    """Whether two songs sound the same, heard once and kept. A clean one and the explicit one don't."""
    if abs(a["len"] - b["len"]) > SAME_SONG_SECONDS or {a["advice"], b["advice"]} >= {"1", "2"}:
        return False
    key = ident(*sorted("%s %s" % (s["rel"], s["mark"]) for s in (a, b)))
    if key not in book:
        x, y = heard(a["p"]), heard(b["p"])
        if not x or not y:
            return False  # couldn't be heard this time: not said to be the same, and heard again next time
        # An interlude is too short to line up by itself: it's laid end to end until it isn't.
        times = 1 + 800 // min(len(x), len(y))
        n = differences(x * times, y * times)
        book[key] = n is not None and n < 2 * times
    return book[key]


def copies(songs):
    """[(keep, drop)] of songs lists that look like the same thing twice: a whole album in two folders, or a song twice in one."""
    by_album, out = defaultdict(list), []
    for s in songs:
        if album_id(s) and s["title"]:
            by_album[album_id(s)].append(s)
    for all_of in by_album.values():
        folders = defaultdict(list)
        for s in all_of:
            folders[folder_of(s)].append(s)
        # Twice in one folder: the same place on the album, or no place at all.
        for here in folders.values():
            places = defaultdict(list)
            for s in here:
                places[akey(s["title"]), disc_of(s), s["track"]].append(s)
            for same in places.values():
                best = max(same, key=quality)
                for s in same:
                    if s is not best:
                        out.append(([best], [s]))
                        here.remove(s)
        # The whole album in two folders: the lesser one goes only where the other has every song of it, none worse.
        whole = sorted(folders.values(), key=lambda v: (len(v), sum(map(quality_key, v))), reverse=True)
        gone = []
        for i, less in enumerate(whole):
            for more in whole[:i]:
                if any(more is g for g in gone):
                    continue
                pairs = matched(more, less)
                if pairs and all(quality(k)[:2] >= quality(d)[:2] or not lossless(d) and k["rate"] >= d["rate"] * 0.9 for k, d in pairs):
                    out.append(([k for k, _ in pairs], [d for _, d in pairs]))
                    gone.append(less)
                    break
    return out


def quality_key(s):
    return (10 ** 9 if lossless(s) else 0) + s["rate"]


def matched(more, less):
    """[(more's, less's)] with every song of less in it, or None."""
    left, pairs = list(more), []
    for s in less:
        hit = next((m for m in left if akey(m["title"]) == akey(s["title"]) and disc_of(m) == disc_of(s)
                    and abs(m["len"] - s["len"]) <= SAME_SONG_SECONDS), None)
        if not hit:
            return None
        left.remove(hit)
        pairs.append((hit, s))
    return pairs


def twice(songs, lib, book):
    maybe, out = copies(songs), []
    with ui.progress(sum(len(d) for _, d in maybe), "Comparing copies") as bar:
        for keep, drop in maybe:
            same = True
            for k, d in zip(keep, drop):
                bar.update(note=d["p"].name)
                same = same and same_recording(k, d, book)
            if same:
                whole = len(drop) > 1 or folder_of(keep[0]) != folder_of(drop[0])
                out.append({"id": ident("twice", *sorted(s["rel"] for s in drop)), "artist": drop[0]["by"],
                            "name": drop[0]["album"] if whole else drop[0]["title"], "songs": len(drop) if whole else 0,
                            "keep": quality_words(keep), "drop": quality_words(drop), "size": sum(s["size"] for s in drop),
                            "at": folder_of(drop[0]).relative_to(lib).as_posix(), "_keep": keep, "_drop": drop})
    return out


def bin_twice(row, lib, _):
    keep, drop = row["_keep"], row["_drop"]
    if not all(s["p"].is_file() for s in keep):
        return False
    folder = folder_of(drop[0])
    mine = {s["p"] for s in drop}
    rest = [f for f in every_file(folder) if f not in mine and not leftover(f)]
    with unbroken():
        if folder != lib and not rest and not any(under(s["p"], folder) for s in keep):
            mc.trash(folder)
        else:
            for s in drop:
                words = s["p"].with_suffix(".lrc")
                mc.trash(s["p"])
                if words.is_file() and not any(words.with_suffix(e).exists() for e in SONGS):
                    mc.trash(words)
    return True


# ============================================================== one name per artist
def artists(songs, _lib, _book):
    """[{id, names: [{name, songs}]}], the name most songs have first. Two artists MusicBrainz tells apart stay two."""
    used, ids, theirs, keys = defaultdict(Counter), defaultdict(lambda: defaultdict(set)), defaultdict(list), {}
    for s in songs:
        for name in s["names"]:
            if name not in keys:
                keys[name] = plain(name)
            key = keys[name]
            used[key][name] += 1
            if not theirs[key] or theirs[key][-1] is not s:
                theirs[key].append(s)
            if s["artist_id"] and name == s["by"]:
                ids[key][name].add(s["artist_id"])
    out = []
    for key, names in used.items():
        known = [ids[key][n] for n in names if ids[key][n]]
        if len(names) < 2 or not key or any(not a & b for a in known for b in known):
            continue
        order = sorted(names, key=lambda n: (-names[n], n.isupper() or n.islower(), n))
        out.append({"id": ident("artist", key), "names": [{"name": n, "songs": names[n]} for n in order], "_songs": theirs[key], "_key": key})
    return sorted(out, key=lambda r: r["names"][0]["name"].casefold())


def rename_artist(row, lib, name):
    """Every one of the artist's other names becomes name, in the tags and the folder."""
    import mutagen
    import trash_restore
    name = name or row["names"][0]["name"]
    if name not in [n["name"] for n in row["names"]]:
        return False
    changed = False
    for s in row["_songs"]:
        with unbroken():
            now = names_in(mutagen.File(str(s["p"])).tags)
            new = {k: list(dict.fromkeys(name if plain(v) == row["_key"] else v for v in vs)) for k, vs in now.items()}
            new = {k: v for k, v in new.items() if v != now[k]}
            if new:
                trash_restore.note_names(s["p"], {k: now[k] for k in new}, new)
                set_names(s["p"], new)
                changed = True
    others = {mc.safe_name(n["name"]) for n in row["names"]} - {mc.safe_name(name)}
    to = lib / mc.safe_name(name)
    for old in sorted(lib / o for o in others):
        # On a drive that takes both spellings as one folder, it's one folder already.
        if not old.is_dir() or old.is_symlink() or to.exists() and os.path.samefile(str(old), str(to)):
            continue
        for f in every_file(old):
            changed = move(f, to / f.relative_to(old)) or changed
        bin_empty(old, lib)
    if changed:
        follow_names(row, name)
    return changed


# ============================================================== album names
def tidied(at):
    """{where: [names]} as they'd be without what's only about the copy; a version with nothing else to say goes."""
    return {k: [an.name(v) for v in vs] if bare(k) in ("ALBUM", "TALB", "\xa9ALB") else [v for v in map(an.version, vs) if v] for k, vs in at.items()}


def shown(at):
    """An album's name as Navidrome shows it, its version beside it."""
    said = {k: vs[0].strip() for k, vs in at.items() if vs and vs[0].strip()}
    names = [v for k, v in said.items() if bare(k) in ("ALBUM", "TALB", "\xa9ALB")]
    return (names[0] if names else "") + "".join(" (%s)" % v for v in sorted(set(said.values()) - set(names)))


def album_names(songs, lib, _book):
    """[{id, artist, name, to, songs}]. A clean version's songs keep that they are (WAS_CLEAN), so it's still
    found to swap. Two copies that would become one album are left alone."""
    groups, places = defaultdict(list), defaultdict(lambda: defaultdict(set))
    for s in songs:
        at = s.get("album_at") or {}
        old = shown(at)
        if not old:
            continue
        new = shown(tidied(at))
        groups[folder_of(s), old, new].append(s)
        places[plain(s["by"]), album_key(new)][old].add((disc_of(s), akey(s["title"])))
    out = []
    for (folder, old, new), v in groups.items():
        others = [there for s in v for name, there in places[plain(s["by"]), album_key(new)].items() if name != old]
        if new == old or any((disc_of(s), akey(s["title"])) in there for there in others for s in v):
            continue
        by = Counter(s["by"] for s in v).most_common()
        out.append({"id": ident("album", folder.relative_to(lib).as_posix(), old), "artist": by[0][0] if len(by) == 1 else "Various artists",
                    "name": old, "to": new, "songs": len(v), "_songs": v})
    return sorted(out, key=lambda r: (r["artist"].casefold(), r["name"].casefold()))


def rename_album(row, _lib, _):
    import mutagen
    import trash_restore
    changed = False
    for s in row["_songs"]:
        with unbroken():
            f = mutagen.File(str(s["p"]))
            now = album_in(f.tags)
            new = {k: v for k, v in tidied(now).items() if v != now[k]}
            if new and shown(now) == row["name"]:
                if CLEAN.search(row["name"]):
                    new[fresh_key(f, "clean")] = [row["name"]]
                trash_restore.note_names(s["p"], {k: now.get(k, []) for k in new}, new)
                set_names(s["p"], new)
                follow_album(s["p"], new)
                changed = True
    return changed


# ============================================================== albums missing a song
def missing(songs, _lib, book, ask=True):
    """Albums with a gap: more songs than half are there, and MusicBrainz names the ones that aren't (without ask, only
    where it already has)."""
    by_album, out = defaultdict(list), []
    for s in songs:
        if album_id(s) and s["track"]:
            by_album[album_id(s)].append(s)
    gaps = []
    for v in by_album.values():
        want = {}
        for d in {disc_of(s) for s in v}:
            here = [s for s in v if disc_of(s) == d]
            total = Counter(s["of"] for s in here if s["of"]).most_common(1)
            want[d] = max([s["track"] for s in here] + [t for t, _ in total])
        have = {(disc_of(s), s["track"]) for s in v}
        gone = [(d, n) for d, top in sorted(want.items()) for n in range(1, top + 1) if (d, n) not in have]
        if gone and len(gone) <= len(have):
            gaps.append((v, have, gone))
    known, asked, refused = book.setdefault("releases", {}), 0, 0 if ask else 2
    with ui.progress(len(gaps), "Naming the missing songs") as bar:
        for v, have, gone in gaps:
            s = v[0]
            bar.update(note=s["album"])
            key = Counter(x["release"] for x in v if x["release"]).most_common(1)
            key = key[0][0] if key else ident("release", *album_id(s))
            if key not in known and asked < ASKED and refused < 2:  # offline: the numbers alone
                asked += 1
                said = release(key if "-" in key else "", s, len(have) + len(gone))
                refused = refused + 1 if said is None else 0
                if said is not None:
                    known[key] = said
            titles = {(d, n): t for d, n, t in known.get(key) or []}
            # Another edition's list would name the wrong songs: most of the album's own must be in it, in their places.
            right = sum(1 for x in v if akey(titles.get((disc_of(x), x["track"]), "")) == akey(x["title"]))
            titles = titles if right * 5 >= len(v) * 4 else {}
            discs = len({d for d, _ in have}) > 1
            out.append({"id": ident("missing", *album_id(s)), "artist": s["by"], "name": s["album"], "have": len(have),
                        "of": len(have) + len(gone), "songs": ["%s%d%s" % ("%d-" % d if discs else "", n, ". " + titles[d, n] if (d, n) in titles else "")
                                                               for d, n in gone]})
    return sorted(out, key=lambda r: (len(r["songs"]), r["artist"].casefold(), r["name"].casefold()))


def release(mbid, s, total):
    """[[disc, number, title]] of the album, [] where MusicBrainz hasn't it, None where it couldn't be asked."""
    def ask(what):
        time.sleep(1)  # MusicBrainz answers one question a second
        return mc.http_json("GET", "%s/release/%s&fmt=json" % (MUSICBRAINZ, what), headers={"User-Agent": USER_AGENT}, timeout=30, max_bytes=8 * 1024 * 1024)

    def q(x):
        return '"%s"' % re.sub(r'(["\\])', r"\\\1", x)
    try:
        if not mbid:
            found = (ask("?query=%s&limit=1" % quote("release:%s AND artist:%s AND tracks:%d" % (q(s["album"]), q(s["by"]), total))) or {}).get("releases") or []
            if not found:
                return []
            mbid = found[0]["id"]
        return [[t["disc"], t["number"], t["title"]] for t in album_tracks(ask("%s?inc=recordings+artist-credits" % mbid) or {})]
    except (RuntimeError, KeyError) as e:
        ui.to_log("NOTE   MusicBrainz on %s: %s" % (s["album"], e))
        return [] if "answered 404" in str(e) else None


# ============================================================== loose songs and leftovers
def every_file(folder):
    return [Path(d) / f for d, _, fs in os.walk(str(folder)) for f in sorted(fs)]


def junk(f):
    return f.name.lower() in JUNK or f.name.startswith("._")


def leftover(f):
    """Nothing anyone would miss once the songs beside it are gone: a cover, or what a rip left."""
    return junk(f) or f.suffix.lower() in STRAY | LISTS or f.suffix.lower() in (".jpg", ".jpeg", ".png") and f.stem.lower() in IMAGE_NAMES


def own_list(f, names):
    """Whether a playlist only lists the songs of its own folder: the album again, not one somebody made."""
    try:
        lines = [l.strip() for l in f.read_text(encoding="utf-8", errors="replace").lstrip("\ufeff").splitlines()]
    except OSError:
        return False
    lines = [l for l in lines if l and not l.startswith("#")]
    return bool(lines) and all("/" not in l and "\\" not in l and Path(l).suffix.lower() in AUDIO_EXT for l in lines) and bool(names)


def loose(songs, lib, _book):
    out, homes = [], defaultdict(lambda: defaultdict(list))
    for s in songs:
        if album_id(s):
            homes[album_id(s)][folder_of(s)].append(s)
    for places in homes.values():
        if len(places) < 2:
            continue
        home, there = max(places.items(), key=lambda kv: (len(kv[1]), str(kv[0])))
        for at, here in places.items():
            if at == home or at == lib and home == lib or len(there) < 3 or len(here) * 3 > len(there):
                continue
            for s in here:
                taken = any(akey(x["title"]) == akey(s["title"]) or s["track"] and (disc_of(x), x["track"]) == (disc_of(s), s["track"]) for x in there)
                other = s["release"] and any(x["release"] and x["release"] != s["release"] for x in there)
                disc = next((x["p"].parent for x in there if disc_of(x) == disc_of(s)), home)
                to = disc / s["p"].name
                if not taken and not other and not to.exists():
                    out.append({"id": ident("song", s["rel"]), "kind": "song", "name": s["title"] or s["p"].name, "sub": s["album"], "_from": s["p"], "_to": to})
    lists = mc.nfc(mc.cfg("music", "playlists_folder") or "Playlists")
    empty = []
    for dirpath, dirs, files in os.walk(str(lib)):
        d = Path(dirpath)
        dirs[:] = sorted(x for x in dirs if not x.startswith(".") and x not in mc.WORK_DIRS and not (d / x).is_symlink() and not (d == lib and mc.nfc(x) == lists))
        if d == lib:
            continue
        if all(leftover(f) for f in every_file(d)) and not any((Path(a) / x).is_symlink() for a, ds, _ in os.walk(dirpath) for x in ds):
            empty.append(d)
            dirs[:] = []
            continue
        played = [f for f in files if Path(f).suffix.lower() in AUDIO_EXT and not f.startswith("._")]
        for name in sorted(files) if played else ():
            f = d / name
            if not junk(f) and (f.suffix.lower() in STRAY or f.suffix.lower() in LISTS and own_list(f, played)):
                out.append({"id": ident("stray", f.relative_to(lib).as_posix()), "kind": "stray", "name": name, "sub": d.name, "_from": f})
    out += [{"id": ident("empty", d.relative_to(lib).as_posix()), "kind": "empty", "name": d.name, "sub": "" if d.parent == lib else d.parent.name, "_from": d} for d in empty]
    return out


def tidy_loose(row, lib, _):
    f = row["_from"]
    if row["kind"] == "song":
        done = move(f, row["_to"])
        words = f.with_suffix(".lrc")
        if done and words.is_file():
            move(words, row["_to"].with_suffix(".lrc"))
        bin_empty(f.parent, lib)
        return done
    if row["kind"] == "empty" and not all(leftover(x) for x in every_file(f)):
        return False
    with unbroken():
        return bool(mc.trash(f))


# ============================================================== moving, with Undo
def move(f, to):
    """A file to a place of its own, never over another; Undo is told first."""
    import trash_restore
    if not f.is_file() or os.path.lexists(str(to)):
        return False
    to.parent.mkdir(parents=True, exist_ok=True)
    with unbroken():
        trash_restore.note_moved(f, to)
        os.rename(str(f), str(to))
        follow(f, to)
    return True


def bin_empty(d, lib):
    """A folder its songs just left, and the one it was in, where nothing is left in them."""
    while d != lib and under(d, lib) and d.is_dir() and all(leftover(f) for f in every_file(d)):
        mc.trash(d)
        d = d.parent


def beets_db():
    return mo.state_dir() / "beets" / "library.blb"


def _beets(sql, rows):
    """The inbox's record of what's in the library follows, so a song isn't filed again as new. Never worth failing for."""
    if not beets_db().is_file():
        return
    try:
        con = sqlite3.connect(str(beets_db()), timeout=10)
        try:
            with con:
                con.executemany(sql, rows)
        finally:
            con.close()
    except sqlite3.Error as e:
        ui.to_log("NOTE   beets' record didn't follow: %s" % e)


def follow(f, to):
    _beets("UPDATE items SET path=? WHERE path=?", [(os.fsencode(str(to)), os.fsencode(str(f)))])


def follow_names(row, name):
    olds = [n["name"] for n in row["names"] if n["name"] != name]
    for sql in ("UPDATE items SET artist=? WHERE artist=?", "UPDATE items SET albumartist=? WHERE albumartist=?", "UPDATE albums SET albumartist=? WHERE albumartist=?"):
        _beets(sql, [(name, o) for o in olds])


def follow_album(p, now):
    name = next((v[0] for k, v in now.items() if v and bare(k) in ("ALBUM", "TALB", "\xa9ALB")), "")
    if name:
        at = os.fsencode(str(p))
        _beets("UPDATE items SET album=? WHERE path=?", [(name, at)])
        _beets("UPDATE albums SET album=? WHERE id=(SELECT album_id FROM items WHERE path=?)", [(name, at)])


def names_back(args):
    """Undo's list (trash_restore.names_back): each song's names as they were, where nothing has renamed it since."""
    need(["mutagen"])
    import json

    import mutagen
    stayed = []
    for e in json.loads(Path(args.paths[0]).read_text(encoding="utf-8")):
        p = Path(e["path"])
        try:
            there = p.is_file() and mc.in_media_root(p)
            tags = mutagen.File(str(p)).tags if there else {}
            now = song_in(tags)
            back = {k: v for k, v in e["was"].items() if there and now.get(k, []) == e["now"].get(k)}
            if back:
                set_names(p, back)
                follow_album(p, back)
                for k, v in back.items():
                    column = "artist" if k in ("TPE1", "\xa9ART") or bare(k) == "ARTIST" else "albumartist" if k in ("TPE2", "aART") or bare(k) == "ALBUMARTIST" else ""
                    if column and v:
                        _beets("UPDATE items SET %s=? WHERE path=?" % column, [(v[0], os.fsencode(str(p)))])
            elif any(now.get(k, []) != v for k, v in e["was"].items()):
                stayed.append("%s: its names changed since" % p.name)
        except Exception as x:
            stayed.append("%s: %s" % (p.name, x))
    ui.result(action="names", ok=True, stayed=stayed)


# ============================================================== the job
FIND = {"twice": twice, "artists": artists, "albums": album_names, "missing": missing, "loose": loose}
FIX = {"names": name_song, "twice": bin_twice, "artists": rename_artist, "albums": rename_album, "loose": tidy_loose}
DOING = {"names": "Naming songs", "twice": "Removing copies", "artists": "Renaming artists", "albums": "Renaming albums", "loose": "Putting songs in place"}


def look(lib, parts=PARTS, ask=True):
    """{part: [rows]}, a part None where it can't be looked for (no ffmpeg to hear two copies by)."""
    songs, book = library(lib), mc.load_state(STATE, {}) or {}
    found = {}
    try:
        for part in parts:
            if part == "twice" and not mc.which("ffmpeg", mc.cfg("tools", "ffmpeg")):
                found[part] = None
                continue
            if part == "names":
                found[part], found["unnamed"] = song_names(songs, lib, book, ask)
                continue
            if part == "missing":
                found[part] = missing(songs, lib, book, ask)
                continue
            found[part] = FIND[part](songs, lib, book.setdefault("heard", {}) if part == "twice" else book)
    finally:
        mc.save_state(STATE, book)
    return found


def cleanup(args):
    """cleanup: the look. cleanup <part> --apply [id...]: those rows set right (every one without an id); an artist's
    id may say the name to keep, id=Name."""
    need(["mutagen"])
    lib, part = music_lib(args), args.paths[0] if args.paths else ""
    if part and part not in FIX:
        mc.die("No %s in Music cleanup" % part, "names, twice, artists, albums or loose")
    ui.title("Music cleanup", DOING[part].lower() if part and args.apply else "copies, names, gaps and leftovers")
    keep_awake()
    done, stopped, size, failed = 0, False, 0, []
    if part and args.apply:
        asked = dict((a.partition("=")[0], a.partition("=")[2]) for a in args.paths[1:])
        rows = [r for r in look(lib, (part,))[part] or [] if not asked or r["id"] in asked]
        with ui.progress(len(rows), DOING[part]) as bar:
            try:
                for r in rows:
                    try:
                        if FIX[part](r, lib, asked.get(r["id"], "")):
                            done, size = done + 1, size + r.get("size", 0)
                    except (RuntimeError, OSError, ValueError) as e:
                        ui.to_log("NOTE   %s: %s" % (r["id"], e))
                        failed.append({"id": r["id"], "name": r.get("name") or r.get("album") or r.get("artist") or "", "why": getattr(e, "strerror", None) or str(e)})
                    bar.update()
            except KeyboardInterrupt:
                stopped = True  # what's done is told, and its Undo stays
        if failed:
            ui.warn("%s couldn't be changed" % mc.fmt_n(len(failed)))
    found = look(lib, ask=not (part and args.apply))  # after a fix nothing new is asked: its result shouldn't wait
    told = []
    if done:
        servers = mc.Servers()
        servers.ping(lib, "music")
        told = servers.sent
    res = {p: None if rows is None else [{k: v for k, v in r.items() if k[0] != "_"} for r in rows[:SHOWN]] for p, rows in found.items()}
    counts = {p: len(rows or []) for p, rows in found.items()}
    ui.ok("%s songs to name, %s twice, %s with several names, %s album names to tidy, %s missing songs, %s out of place" % tuple(mc.fmt_n(counts[p]) for p in PARTS))
    ui.result(action="cleanup", ok=True, part=part if args.apply else "", done=done, size=size, counts=counts, stopped=stopped, failed=len(failed), stuck=failed[:SHOWN],
              told=told, **res)
