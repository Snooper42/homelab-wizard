"""Every song of the music library as Music cleanup needs it: its names, place, length and quality, read once and kept
until its file changes; and the artist names inside a file, read and written whatever its format."""
import unicodedata
from pathlib import Path

import media_common as mc
from music_tags import DISC_DIR_RE, akey, album_key

ui = mc.ui
SONGS = {".mp3", ".m4a", ".flac", ".ogg", ".opus"}
LOSSLESS = {".flac"}
STATE = "music_songs"
# Where a file writes who it's by. ARTISTS and ALBUMARTISTS are what Navidrome reads first, where they're there.
NAMES = {"ARTIST", "ALBUMARTIST", "ALBUM ARTIST", "ALBUM_ARTIST", "ARTISTS", "ALBUMARTISTS"}
OF_THE_FILE = {"TPE1", "TPE2", "\xa9ART", "aART"}
VERSION = {"ALBUMVERSION", "MUSICBRAINZ_ALBUMCOMMENT", "MUSICBRAINZ ALBUM COMMENT"}
ALBUM_AT = {"TALB", "\xa9alb"}
ADVICE = {"ITUNESADVISORY", "RTNG"}
# The name a clean album had, kept in its songs once "(clean)" is off it: how the ones to swap are still found.
WAS_CLEAN = "HOMELABCLEAN"
# Where each kind of file writes a song's own names: ID3, MP4, and the rest.
PLACES = {"artist": ("TPE1", "\xa9ART", "artist"), "by": ("TPE2", "aART", "albumartist"), "album": ("TALB", "\xa9alb", "album"),
          "title": ("TIT2", "\xa9nam", "title"), "track": ("TRCK", "trkn", "tracknumber"),
          "clean": ("TXXX:" + WAS_CLEAN, "----:com.apple.iTunes:" + WAS_CLEAN, WAS_CLEAN.lower())}


def plain(s):
    """A name to compare by: accents, case, punctuation and "&" against "and" don't count; a leading "The" doesn't either."""
    s = "".join(c for c in unicodedata.normalize("NFKD", s or "") if not "\u0300" <= c <= "\u036f")
    words = s.casefold().replace("&", " and ").split()
    if len(words) > 1 and words[0] == "the":
        words = words[1:]
    return akey(" ".join(words))


def bare(key):
    k = str(key)
    for prefix in ("TXXX:", "----:com.apple.iTunes:"):
        if k.upper().startswith(prefix.upper()):
            return k[len(prefix):].upper()
    return k.upper()


def _texts(v):
    v = getattr(v, "text", v)
    v = v if isinstance(v, (list, tuple)) else [v]
    if v and isinstance(v[0], tuple):  # MP4's track number
        return ["%d/%d" % x if x[1] else "%d" % x[0] for x in v]
    return [bytes(x).decode("utf-8", "replace") if isinstance(x, (bytes, bytearray)) else str(x) for x in v]


def names_in(tags):
    """{where: [names]} of who a file's tags say it's by."""
    return {str(k): _texts(tags[k]) for k in list((tags or {}).keys()) if str(k) in OF_THE_FILE or bare(k) in NAMES}


def album_in(tags):
    """{where: [names]} of the album a file's tags say it's from, and of which version of it."""
    return {str(k): _texts(tags[k]) for k in list((tags or {}).keys()) if str(k) in ALBUM_AT or bare(k) == "ALBUM" or bare(k) in VERSION}


def song_in(tags):
    """{where: [names]} of everything Library may write in a song, as set_names writes it and Undo puts it back."""
    own = {k for w in ("title", "track") for k in PLACES[w]}
    return dict(names_in(tags), **album_in(tags),
                **{str(k): _texts(tags[k]) for k in list((tags or {}).keys()) if str(k) in own or bare(k) == WAS_CLEAN})


def fresh_key(f, what):
    """Where this file writes a song's artist, by, album, title, track or clean mark."""
    from mutagen.id3 import ID3
    from mutagen.mp4 import MP4
    if f.tags is None:
        f.add_tags()
    return PLACES[what][0 if isinstance(f.tags, ID3) else 1 if isinstance(f, MP4) else 2]


def _new_tag(tags, key, names):
    """A tag the file hasn't."""
    if key.startswith("TXXX:"):
        from mutagen.id3 import TXXX
        tags.add(TXXX(encoding=3, desc=key[5:], text=list(names)))
    elif key.startswith("----"):
        from mutagen.mp4 import MP4FreeForm
        tags[key] = [MP4FreeForm(n.encode("utf-8")) for n in names]
    elif key == "trkn":
        tags[key] = _numbers(names)
    elif hasattr(tags, "getall"):  # ID3
        from mutagen.id3 import Frames
        tags.add(Frames[key](encoding=3, text=list(names)))
    else:
        tags[key] = list(names)


def _numbers(names):
    return [_two(n) for n in names]


def set_names(path, values):
    """Writes {where: [names]} into the file, and reads it back; no names takes the tag out."""
    import mutagen
    f = mutagen.File(str(path))
    if f.tags is None:
        f.add_tags()
    for k, names in values.items():
        if k not in f.tags:
            if names:
                _new_tag(f.tags, k, names)
            continue
        if not names:
            del f.tags[k]
            continue
        old = f.tags[k]
        if k == "trkn":
            f.tags[k] = _numbers(names)
            continue
        if hasattr(old, "text"):
            old.text = list(names)
        elif isinstance(old, (list, tuple)) and old and isinstance(old[0], bytes):  # MP4's own-named tags are bytes
            f.tags[k] = [type(old[0])(n.encode("utf-8")) for n in names]
        else:
            f.tags[k] = list(names)
    f.save()
    tags = mutagen.File(str(path)).tags
    now = song_in(tags)
    if any(now.get(k, []) != list(v) for k, v in values.items()):
        raise RuntimeError("the names didn't take")


def _first(tags, *keys):
    for k in keys:
        try:
            v = [str(x).strip() for x in (tags.get(k) or []) if str(x).strip()]
        except (KeyError, ValueError):
            v = []
        if v:
            return v[0]
    return ""


def _two(s):
    """"3/12" as (3, 12); 0 where it doesn't say."""
    a, _, b = (s or "").partition("/")
    return tuple(int(x) if x.strip().isdigit() else 0 for x in (a, b))


def read(path):
    import mutagen
    easy, full = mutagen.File(str(path), easy=True), mutagen.File(str(path))
    if easy is None or full is None:
        return None
    t, raw = easy.tags or {}, full.tags or {}
    track, of = _two(_first(t, "tracknumber"))
    disc, _ = _two(_first(t, "discnumber"))
    of = of or _two(_first(t, "tracktotal", "totaltracks"))[0]
    said = {bare(k): _texts(raw[k])[0].strip() for k in raw.keys() if bare(k) in VERSION | ADVICE and _texts(raw[k])}
    info = full.info
    return {"artist": _first(t, "artist"), "by": _first(t, "albumartist") or _first(t, "artist"), "album": _first(t, "album"),
            "title": _first(t, "title"), "track": track, "of": of, "disc": disc, "len": round(info.length, 2),
            "rate": int(getattr(info, "bitrate", 0) or 0), "alac": getattr(info, "codec", "") == "alac",
            "names": sorted({n for v in names_in(raw).values() for n in v if n.strip()}),
            "album_at": album_in(raw), "release": _first(t, "musicbrainz_albumid"), "artist_id": _first(t, "musicbrainz_albumartistid"),
            "version": " ".join(said[k] for k in sorted(said) if k in VERSION),
            "advice": next((said[k] for k in sorted(said) if k in ADVICE), "") or ("2" if any(bare(k) == WAS_CLEAN for k in raw.keys()) else "")}


def library(lib):
    """[song] of every song that can be read, each with p (its Path), rel, size and mark (what it was when read)."""
    state = mc.load_state(STATE, {}) or {}
    known, seen, out = state if isinstance(state, dict) else {}, {}, []
    files = mc.walk_files(lib, SONGS)
    whole = False
    try:
        with ui.progress(len(files), "Reading songs") as bar:
            for f in files:
                bar.update(note=f.name)
                try:
                    st = f.stat()
                except OSError:
                    continue
                rel, mark = f.relative_to(lib).as_posix(), [st.st_size, st.st_mtime_ns]
                old = known.get(rel)
                # Read before the album's own tags were kept: read again, once.
                if old and old.get("mark") == mark and (not old["says"] or "album_at" in old["says"]):
                    says = old["says"]
                else:
                    try:
                        says = read(f)
                    except Exception as e:  # a broken file is Damaged files' to say, not this one's
                        ui.to_log("NOTE   %s can't be read: %s" % (rel, e))
                        says = None
                seen[rel] = {"mark": mark, "says": says}
                if says:
                    out.append(dict(says, p=f, rel=rel, size=st.st_size, mark=mark))
            bar.summary = "Read %s songs" % mc.fmt_n(len(files))
        whole = True
    finally:  # stopped part way: what was read is kept, and the next look goes on from there
        mc.save_state(STATE, seen if whole else dict(known, **seen))
    return out


def lossless(s):
    return s["p"].suffix.lower() in LOSSLESS or s["alac"]


def quality(s):
    """Better sorts higher: lossless, then the bitrate, then the size."""
    return (lossless(s), s["rate"], s["size"])


def quality_words(songs):
    s = min(songs, key=quality)
    kind = "FLAC" if s["p"].suffix.lower() == ".flac" else "ALAC" if s["alac"] else {".mp3": "MP3", ".m4a": "AAC", ".ogg": "Ogg", ".opus": "Opus"}[s["p"].suffix.lower()]
    return kind if lossless(s) else "%s %d" % (kind, round(s["rate"] / 1000))


def folder_of(s):
    """The album's folder: a disc's own folder (CD1) counts as the one it's in."""
    d = s["p"].parent
    return d.parent if DISC_DIR_RE.match(d.name) else d


def disc_of(s):
    m = DISC_DIR_RE.match(s["p"].parent.name)
    return s["disc"] or (int(m.group(1)) if m else 1)


def album_id(s):
    """What makes two songs of one album: who it's by, its whole name (deluxe and live are others), and its version."""
    return (plain(s["by"]), album_key(s["album"]), plain(s["version"])) if s["album"] and s["by"] else None


def under(p, folder):
    return Path(folder) == Path(p) or Path(folder) in Path(p).parents
