"""Lyrics: time-synced ones from LRCLIB written into each song or a .lrc beside it, the songs' own set
right (two languages on one line set apart), and a count of what each song has."""
import json
import re
import time
import urllib.parse
from pathlib import Path

import media_common as mc
from music_tidy_common import USER_AGENT, mo, music_lib, need, ui

LRCLIB = "https://lrclib.net"
# A time-synced line: [mm:ss], [mm:ss.xx] or [mm:ss,xx] at its start (a byte-order mark or a
# carriage return before it is the file's, not the line's).
SYNCED_RE = re.compile(r"^[\s\ufeff]*\[\d{1,3}:\d{2}(?:[.:,]\d{1,3})?\]", re.M)
# Lyrics that carry a translation on each line, after a caret ("¡NUEVAYoL!^NEW YORK!"): players show
# the caret and both languages run together on one line. A line's times, before its words.
TIMES_RE = re.compile(r"^((?:\s*\[\d{1,3}:\d{2}(?:[.:,]\d{1,3})?\])*)(.*)$")
INSTRUMENTAL_RE = re.compile(r"(?i)[\(\[\-–\s]instrumental[\)\]\s]*$|^instrumental$")



# ============================================================== lyrics (LRCLIB)
def normalize_lyrics(text):
    """Lyrics as players read them best: one kind of line ending, no byte-order mark, and, when most lines
    carry a translation after a caret, each translation on a line of its own under its original, with
    the same time, so a player shows the two together as the song reaches them."""
    text = (text or "").replace("\ufeff", "").replace("\r\n", "\n").replace("\r", "\n")
    # Plain text only: they come from outside and every player shows them (a NUL ends some players' reading).
    text = re.sub(r"[\x00-\x08\x0b-\x1f\x7f]", "", text)
    # The words of each line: not its times, and not the file's own tags ([ar:...], [offset:...]).
    words = [re.sub(r"\[\d{1,3}:\d{2}(?:[.:,]\d{1,3})?\]|<\d{1,3}:\d{2}(?:[.:,]\d{1,3})?>", "", l).strip()
             for l in text.split("\n") if not re.match(r"^\s*\[[a-z#]+:", l, re.I)]
    lines = [w for w in words if w]
    if lines and sum("^" in l for l in lines) * 2 >= len(lines):
        out = []
        for l in text.split("\n"):
            times, words = TIMES_RE.match(l).groups()
            if "^" not in words:
                out.append(l)
                continue
            first, _, second = words.partition("^")
            out.append(times + first.strip())
            if second.strip():
                out.append(times + second.strip())
        text = "\n".join(out)
    return text


def has_translation(text):
    """Lyrics with a translation after a caret on most lines: normalize_lyrics puts each on its own line."""
    return bool(text) and normalize_lyrics(text) != (text or "").replace("\ufeff", "").replace("\r\n", "\n").replace("\r", "\n")


def is_synced(text):
    return bool(SYNCED_RE.search((text or "").replace("\r", "\n")))


def sidecars(path):
    """The lyrics files beside a song, in the order Navidrome reads them before the song's own tags
    (its LyricsPriority: .lrc, .txt, embedded): any of them hides lyrics written into the file."""
    return [q for q in (Path(path).with_suffix(".lrc"), Path(path).with_suffix(".txt")) if q.is_file()]


def read_lyrics(path):
    """(text, synced): the lyrics a player shows for this song: a .lrc beside it, else a .txt beside it,
    else the file's own tags."""
    for side in sidecars(path):
        t = side.read_text(encoding="utf-8", errors="replace")
        if t.strip():
            return t, is_synced(t)
    import mutagen
    try:
        f = mutagen.File(path)
    except Exception:
        return "", False
    if f is None or f.tags is None:
        return "", False
    tags, text = f.tags, ""
    if hasattr(tags, "getall"):
        for fr in tags.getall("USLT"):
            text = text or str(fr.text)
        if not text and tags.getall("SYLT"):
            return "[synced]", True
    elif type(tags).__name__ == "MP4Tags":
        text = "".join(tags.get("\xa9lyr", []) or [])
    else:
        for k in ("lyrics", "LYRICS", "unsyncedlyrics", "UNSYNCEDLYRICS"):
            try:
                v = tags.get(k)
            except Exception:
                v = None
            if v:
                text = v[0] if isinstance(v, list) else str(v)
                break
    return text, is_synced(text)


# Longer than any song's lyrics, time-synced ones included (a few tens of thousands of characters at most).
MAX_LYRICS = 100000


def write_lyrics(path, text, where):
    """Into the file (every player reads it) or a .lrc beside it. The APE safety pass runs first:
    an old APE tag on an MP3 would otherwise keep its stale lyrics in front of Navidrome. A .lrc or .txt
    already beside the song is read before the file's tags, so lyrics written into the file would never
    show: the .lrc beside it gets them then (it comes first), and the file's tags are left as they are."""
    text = normalize_lyrics(text)
    if len(text) > MAX_LYRICS:
        raise RuntimeError("these lyrics are longer than any song's (%d characters)" % len(text))
    if where == "lrc" or sidecars(path):
        Path(path).with_suffix(".lrc").write_text(text, encoding="utf-8")
        return
    if mo.has_ape(path):
        mo.strip_ape(path)
    import mutagen
    f = mutagen.File(path)
    if f is None:
        raise RuntimeError("can't read this file")
    if f.tags is None:
        f.add_tags()
    tags = f.tags
    if hasattr(tags, "getall"):
        from mutagen.id3 import USLT
        tags.delall("USLT")
        tags.add(USLT(encoding=3, lang="eng", desc="", text=text))
        try:
            f.save(v2_version=3)
        except TypeError:
            f.save()
    elif type(tags).__name__ == "MP4Tags":
        tags["\xa9lyr"] = [text]
        f.save()
    else:
        for k in [k for k in list(tags.keys()) if str(k).lower() in ("lyrics", "unsyncedlyrics")]:
            del tags[k]
        tags["LYRICS"] = [text]
        f.save()


def song_info(path):
    import mutagen
    f = mutagen.File(path, easy=True)
    if f is None:
        return None
    g = lambda k: ((f.tags or {}).get(k) or [""])[0] if f.tags else ""
    return {"title": g("title"), "artist": g("artist") or g("albumartist"), "album": g("album"),
            "duration": int(round(getattr(f.info, "length", 0) or 0))}


def _lrclib_get(path, q):
    """One question to LRCLIB: its answer, None when it has nothing (404), and once more after a pause
    when it asks to slow down (429)."""
    url = LRCLIB + path + "?" + urllib.parse.urlencode(q)
    for attempt in (0, 1):
        try:
            return mc.http_json("GET", url, headers={"User-Agent": USER_AGENT}, timeout=20, max_bytes=2 * 1024 * 1024)
        except RuntimeError as e:
            if "answered 404" in str(e):
                return None
            if "answered 429" in str(e) and attempt == 0:
                time.sleep(5)
                continue
            raise


def _plain_title(s):
    """A title as LRCLIB and a tag can both write it: lower case, accents off, without (Remastered 2011),
    [Live], - 2009 Remaster, or feat. someone."""
    import unicodedata
    s = unicodedata.normalize("NFKD", s or "").encode("ascii", "ignore").decode().lower()
    s = re.sub(r"\s*[\(\[][^\)\]]*[\)\]]", "", s)
    s = re.sub(r"\s+-\s+.*(remaster|live|version|edit|mono|stereo|mix).*$", "", s)
    s = re.sub(r"\s+(feat|ft)\.?\s.*$", "", s)
    return re.sub(r"[^a-z0-9]+", " ", s).strip()


def lrclib(info):
    """LRCLIB's lyrics for a song: first its exact record (title, artist, album, and length, all four as
    /api/get asks), then, when that has nothing or the tags lack the album or length, a search by title
    and artist, taking the closest record: the same title, the artist named, and a length within 3
    seconds when the song's is known, time-synced ones first."""
    exact = None
    if info["title"] and info["artist"] and info["album"] and info["duration"]:
        exact = _lrclib_get("/api/get", {"track_name": info["title"], "artist_name": info["artist"],
                                         "album_name": info["album"], "duration": info["duration"]})
        # An exact record with time-synced lyrics (or one saying it's an instrumental) is the answer. One
        # with plain lyrics alone isn't the end: another record of the same song often has them synced.
        if exact and (exact.get("syncedLyrics") or exact.get("instrumental")):
            return exact
    hits = _lrclib_get("/api/search", {"track_name": info["title"], "artist_name": info["artist"]}) or []
    want, artist = _plain_title(info["title"]), _plain_title(info["artist"])
    best = None
    for h in hits if isinstance(hits, list) else []:
        if _plain_title(h.get("trackName")) != want:
            continue
        theirs = _plain_title(h.get("artistName"))
        if artist and artist not in theirs and theirs not in artist:
            continue
        if info["duration"] and h.get("duration") and abs(float(h["duration"]) - info["duration"]) > 3:
            continue
        rank = (bool(h.get("syncedLyrics")), bool(h.get("plainLyrics") or h.get("instrumental")),
                -abs(float(h.get("duration") or 0) - (info["duration"] or 0)))
        if best is None or rank > best[0]:
            best = (rank, h)
    if exact and (best is None or not best[1].get("syncedLyrics")):
        return exact
    return best[1] if best else None


# Songs LRCLIB had nothing for, by path, with when it was asked: not asked again for a month (its
# library grows), so a second run is quick, and Overview counts only the songs still worth asking about.
NOT_FOUND_DAYS = 30


def _not_found_path():
    return mo.state_dir() / "lyrics-not-found.json"


# Raised when the lookup learns to find more: songs remembered by an older one are asked again now.
NOT_FOUND_VERSION = 2


def _load_not_found():
    try:
        data = json.loads(_not_found_path().read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    if not isinstance(data, dict) or data.get("version") != NOT_FOUND_VERSION:
        return {}
    songs = data.get("songs")
    return songs if isinstance(songs, dict) else {}


def _save_not_found(seen):
    try:
        body = {"version": NOT_FOUND_VERSION, "songs": seen}
        _not_found_path().write_text(json.dumps(body, indent=0, sort_keys=True) + "\n", encoding="utf-8")
    except OSError as e:
        ui.to_log("NOTE   couldn't keep the songs LRCLIB has no lyrics for: %s" % e)


def _songs_path():
    """Each song's lyrics word, by path, for Library's albums table (~/.homelab-media/lyrics-songs.json)."""
    return mo.state_dir() / "lyrics-songs.json"


def _save_songs(songs, lib):
    """Merged into what an earlier run kept (a run over a few files keeps the rest); songs gone from the
    library dropped. Written whole to a new file, then put in place."""
    p = _songs_path()
    try:
        old = json.loads(p.read_text(encoding="utf-8"))
        old = old if isinstance(old, dict) else {}
    except (OSError, ValueError):
        old = {}
    old.update(songs)
    keep = {k: v for k, v in old.items() if Path(k).exists()}
    tmp = p.with_suffix(".tmp")
    try:
        tmp.write_text(json.dumps(keep, sort_keys=True), encoding="utf-8")
        tmp.replace(p)
    except OSError as e:
        ui.to_log("NOTE   couldn't keep each song's lyrics word: %s" % e)


def lyrics(args, files=None):
    need(["mutagen"])
    lib = music_lib(args)
    where = mc.cfg("lyrics", "where") or "embed"
    prefer_synced = mc.cfg("lyrics", "prefer_synced", True) is not False
    skip_instr = mc.cfg("lyrics", "skip_instrumentals", True) is not False
    check = getattr(args, "check", False)
    # --tidy: only the songs' own lyrics set right (two languages on one line set apart), on this computer,
    # asking LRCLIB nothing, so thousands of songs never wait on the network.
    tidy_only = getattr(args, "tidy", False) is True and not check
    files = files if files is not None else [p for p in mc.walk_files(lib, mo.AUDIO_EXT)]
    ui.title("Lyrics", "coverage" if check else "two languages set apart" if tidy_only else "time-synced from LRCLIB")
    # none: songs still worth asking LRCLIB about. not_found: asked, and it had nothing (asked again after
    # a month). plain: plain lyrics LRCLIB has no time-synced ones for. untagged: no title to ask with.
    counts = {"synced": 0, "plain": 0, "none": 0, "instrumental": 0, "not_found": 0, "untagged": 0}
    # to_clean: songs a check found with a translation after a caret on each line, which a run sets apart.
    added = upgraded = failed = already = cleaned = to_clean = 0
    seen = _load_not_found()
    # Each song's word, for Library's albums table (how many of an album's songs have lyrics): synced, plain,
    # instrumental, or none. Kept in this engine's own folder, never beside the music.
    songs = {}

    def tidy(p, text):
        """The song's own lyrics, each translation after a caret on a line of its own. Whether it was."""
        nonlocal cleaned, failed, to_clean
        if not has_translation(text):
            return False
        if check:
            to_clean += 1
            return False
        try:
            write_lyrics(p, text, where)
        except Exception as e:
            ui.to_log("NOTE   couldn't write lyrics to %s: %s" % (p, e))
            failed += 1
            return False
        cleaned += 1
        return True

    now = time.time()
    fresh = lambda p: now - float(seen.get(str(p), 0)) < NOT_FOUND_DAYS * 86400
    with ui.progress(len(files), "Checking" if check else "Lyrics") as bar:
        for p in files:
            bar.update(note=p.name)
            info = song_info(p)
            if not info or not info["title"]:
                counts["untagged"] += 1
                songs[str(p)] = "none"
                continue
            if skip_instr and INSTRUMENTAL_RE.search(info["title"]):
                counts["instrumental"] += 1
                songs[str(p)] = "instrumental"
                continue
            text, synced = read_lyrics(p)
            songs[str(p)] = "synced" if synced else "plain" if text.strip() else "none"
            # The song's own lyrics are set right first, whatever LRCLIB answers, or if it doesn't (a check
            # only counts them).
            if tidy(p, text):
                text = normalize_lyrics(text)
            if synced:
                counts["synced"] += 1
                already += 1
                continue
            if fresh(p):
                counts["plain" if text.strip() else "not_found"] += 1
                continue
            if check or tidy_only:
                counts["plain" if text.strip() else "none"] += 1
                continue
            try:
                found = lrclib(info)
            except RuntimeError as e:
                ui.to_log("NOTE   LRCLIB: %s" % e)
                failed += 1
                counts["plain" if text.strip() else "none"] += 1
                continue
            time.sleep(0.2)  # LRCLIB is free: one question at a time
            if found and found.get("instrumental"):
                counts["instrumental"] += 1
                songs[str(p)] = "instrumental"
                continue
            new = (found or {}).get("syncedLyrics") if prefer_synced else None
            new = new or (None if text.strip() else (found or {}).get("plainLyrics"))
            if not new:
                seen[str(p)] = now
                counts["plain" if text.strip() else "not_found"] += 1
                continue
            try:
                write_lyrics(p, new, where)
            except Exception as e:
                ui.to_log("NOTE   couldn't write lyrics to %s: %s" % (p, e))
                failed += 1
                continue
            seen.pop(str(p), None)
            songs[str(p)] = "synced" if is_synced(new) else "plain"
            counts["synced" if is_synced(new) else "plain"] += 1
            if text.strip():
                upgraded += 1  # plain lyrics replaced by time-synced ones
            else:
                added += 1
    _save_songs(songs, lib)
    if tidy_only:
        ui.ok("Two languages on one line set apart in %s songs" % mc.fmt_n(cleaned))
        if failed:
            ui.warn("Couldn't write the lyrics of %s songs: the log says which" % mc.fmt_n(failed))
    elif not check:
        _save_not_found(seen)
        ui.ok("Lyrics added to %s songs; %s plain ones replaced by time-synced" % (mc.fmt_n(added), mc.fmt_n(upgraded)))
        # Every other song, said: why it has none, or why it kept what it had.
        for n, words in ((already, "already had time-synced lyrics"),
                         (cleaned, "had a translation after a caret on each line: each is on its own line under its original now"),
                         (counts["plain"], "keep plain lyrics: LRCLIB has no time-synced ones for them"),
                         (counts["instrumental"], "are instrumentals"),
                         (counts["not_found"], "aren't on LRCLIB yet: asked again in a month"),
                         (counts["untagged"], "have no title tag to look them up by")):
            if n > 0:
                text = "%s %s" % (mc.fmt_n(n), words)
                ui.line("  " + text, "NOTE   " + text, kind="note", text=text)
        if failed:
            ui.warn("LRCLIB didn't answer for %s songs: run it again later" % mc.fmt_n(failed))
    if check and to_clean:
        text = "%s songs have a translation after a caret on each line: adding lyrics puts each on a line of its own" % mc.fmt_n(to_clean)
        ui.line("  " + text, "NOTE   " + text, kind="note", text=text)
    if not check and (added or upgraded or cleaned):
        mc.Servers().ping(lib, "music")
    ui.result(action="lyrics", ok=True, check=check, tidy=tidy_only, songs=len(files), added=added, upgraded=upgraded,
              cleaned=cleaned, to_clean=to_clean, failed=failed, **counts)
