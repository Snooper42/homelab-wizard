"""Reading the music: your genres, the words a tag or folder name is cleaned of, and each song's tags.
"""

import os
import re
import unicodedata
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from music_ui import fmt_n, ui


# Every genre in your library is folded into one of these. Edit freely:
# (genre name, words that map to it). Checked top to bottom; first match wins.
# Words of 4 letters or fewer must match a whole word; longer ones match word starts.
GENRES = [
    ("Holiday", ["christmas", "xmas", "holiday", "новогод", "рождеств"]),
    ("Comedy", ["comedy", "stand-up", "standup", "spoken word", "humor", "humour", "юмор"]),
    ("Soundtrack", ["soundtrack", "score", "ost", "film", "movie", "musical", "show tunes",
                    "video game", "game music", "anime", "саундтрек"]),
    ("Classical", ["classical", "baroque", "opera", "orchestra", "symphon", "chamber music",
                   "choral", "concerto", "sonata", "neoclassical", "классич"]),
    ("Latin", ["reggaeton", "latin", "salsa", "bachata", "cumbia", "merengue", "dembow", "tango",
               "flamenco", "mariachi", "corrido", "banda", "bossa nova", "samba", "mpb",
               "sertanejo", "urbano", "regional mexican"]),
    ("Reggae", ["reggae", "dancehall", "ska", "dub", "rocksteady", "регги"]),
    ("Hip-Hop & Rap", ["hip hop", "hip-hop", "hiphop", "rap", "trap", "drill", "grime", "phonk",
                       "boom bap", "g-funk", "gangsta", "crunk", "хип-хоп", "хип хоп", "рэп", "фонк"]),
    ("R&B & Soul", ["r&b", "rnb", "r and b", "rhythm and blues", "soul", "soulful", "funk", "funky",
                    "motown", "neo soul", "neo-soul", "new jack swing", "quiet storm", "gospel",
                    "соул", "фанк"]),
    ("Electronic & Dance", ["electronic", "electronica", "electro", "edm", "house", "techno",
                            "trance", "dance", "disco", "dubstep", "drum and bass", "drum & bass",
                            "dnb", "jungle", "breakbeat", "garage", "ambient", "downtempo",
                            "chillout", "chill out", "chill", "lo-fi", "lofi", "idm", "synthwave",
                            "hardstyle", "eurodance", "club", "trip hop", "trip-hop", "vaporwave",
                            "new age", "meditation", "relax", "sleep",
                            "электрон", "танцев", "техно", "хаус", "транс", "диско"]),
    ("Rock & Metal", ["metal", "rock", "rockabilly", "punk", "grunge", "emo", "hardcore",
                      "alternative", "indie", "shoegaze", "post-punk", "new wave", "britpop",
                      "psychedelic", "prog", "stoner", "рок", "метал", "панк"]),
    ("Jazz & Blues", ["jazz", "jazzy", "blues", "swing", "bebop", "big band", "fusion", "джаз", "блюз"]),
    ("Country & Folk", ["country", "bluegrass", "americana", "folk", "singer-songwriter",
                        "acoustic", "celtic", "кантри", "фолк"]),
    ("World", ["afrobeats", "afrobeat", "afro", "amapiano", "african", "world", "bollywood",
               "indian", "arabic", "middle eastern", "balkan", "highlife"]),
    ("Pop", ["pop", "k-pop", "kpop", "j-pop", "oldies", "adult contemporary", "easy listening",
             "vocal", "teen", "schlager", "chanson", "christian", "worship", "children",
             "поп", "эстрад", "шансон"]),
]
# Genres the word rules above would get wrong.
GENRE_EXACT = {
    "synthpop": "Pop", "synth-pop": "Pop", "synth pop": "Pop", "electropop": "Pop",
    "dance pop": "Pop", "dance-pop": "Pop", "indie pop": "Pop", "latin pop": "Latin",
    "latin trap": "Latin", "trap latino": "Latin", "pop rap": "Hip-Hop & Rap",
    "jazz rap": "Hip-Hop & Rap", "afro house": "Electronic & Dance",
    "electro swing": "Electronic & Dance", "dubstep": "Electronic & Dance",
    "country rock": "Country & Folk", "folk rock": "Country & Folk",
    "pop punk": "Rock & Metal", "pop-punk": "Rock & Metal", "ska punk": "Rock & Metal",
    "indietronica": "Electronic & Dance", "soul jazz": "Jazz & Blues", "acid jazz": "Jazz & Blues",
    "afrobeats": "World", "afropop": "World", "uk garage": "Electronic & Dance",
    "garage rock": "Rock & Metal", "garage punk": "Rock & Metal",
}
# Words that mark a different edition of the same album ("Album (Deluxe Edition)").
EDITION_WORDS = {"deluxe", "edition", "expanded", "remaster", "remastered", "bonus", "track", "tracks",
                 "version", "special", "anniversary", "extended", "explicit", "clean", "collector",
                 "collectors", "platinum", "complete", "super", "limited", "reissue", "digital",
                 "original", "international", "the", "s", "edit", "uncensored", "standard"}
# Hidden tags some players (e.g. Navidrome) also use to tell albums apart.
RAW_GROUP_KEYS = ("RELEASEDATE", "ALBUMVERSION")

AUDIO_EXT = {".mp3", ".m4a", ".mp4", ".aac", ".flac", ".ogg", ".oga", ".opus", ".wma",
             ".wav", ".aif", ".aiff", ".ape", ".wv", ".mpc", ".alac", ".dsf"}
IMAGE_NAMES = ("cover", "folder", "front", "album", "albumart", "art")
GENERIC_DIRS = {"music", "downloads", "download", "itunes", "itunesmedia", "media", "unknown",
                "unknownalbum", "unknownartist", "newfolder", "misc", "various", "variousartists",
                "compilations", "singles", "mp3", "mp3s", "flac", "songs", "library", "tracks",
                "audio", "musiclibrary", "automaticallyaddtomusic", "incoming", "unsorted",
                "playlist", "playlists", "spotdl", "deemix", "tidal", "qobuz", "soulseek", "complete"}
WORK = ".music-cleanup"
NEEDS = "_Needs Attention"
VA = "Various Artists"
# Folders that hold system or app files, never music. Everything else is read, INCLUDING folders
# whose names start with a dot ("...And Out Come the Wolves", ".mp3"): the first version skipped
# those, which silently dropped whole albums from the cleaned library.
SYSTEM_DIRS = {WORK, NEEDS, ".Trashes", ".Trash", ".Spotlight-V100", ".fseventsd", ".TemporaryItems",
               ".DocumentRevisions-V100", ".AppleDouble", ".AppleDB", ".AppleDesktop", ".git", "@eaDir",
               "#recycle", "#snapshot", ".snapshot", ".snapshots", "$RECYCLE.BIN", "System Volume Information",
               "lost+found", ".stfolder", ".stversions", ".caltrash", ".calnotes"}


def is_audio_name(fn):
    """Music file by name; macOS "._" sidecar files on exFAT/NTFS drives are not music."""
    return not fn.startswith("._") and Path(fn).suffix.lower() in AUDIO_EXT


# ============================================================== text helpers
FEAT_RE = re.compile(r"\s*[\(\[]?\s*\b(?:feat\.?|ft\.?|featuring)(?:\s|$).*$", re.I)
MULTI_RE = re.compile(r"\s*(?:;|\s/\s|\s+x\s+|\s+vs\.?\s+|\s+with\s+)\s*", re.I)
SOFT_RE = re.compile(r"\s*(?:,|&|\band\b)\s*", re.I)
DISC_DIR_RE = re.compile(r"^\s*(?:cd|disc|disk)\s*[-_.]?\s*(\d+)\b", re.I)
DISC_SUFFIX_RE = re.compile(r"[\s\-:,]*[\(\[]?\s*(?:disc|disk|cd)\s*(\d+)(?:\s*(?:of|/)\s*\d+)?\s*[\)\]]?\s*$", re.I)
TRACKNUM_RE = re.compile(r"^\s*(?:(\d)[-.])?(\d{1,3})(?:\s*[-._)]\s*|\s+)")


def track_number_prefix(stem):
    """'01 Song' / '1. Song' / '1-05 Song' -> match; '50 Cent - Song' -> None."""
    m = TRACKNUM_RE.match(stem)
    if not m:
        return None
    trailing = stem[m.end(2):m.end()]
    if m.group(1) or m.group(2).startswith("0") or any(c in "-._)" for c in trailing):
        return m
    return None


def akey(s):
    """Compact key for comparing artist names."""
    k = re.sub(r"[\W_]+", "", (s or "").casefold())
    return k or (s or "").strip().casefold()  # names like "!!!" or "?" are real names


def album_key(s):
    raw = DISC_SUFFIX_RE.sub("", s or "")
    k = re.sub(r"[^\w\s]", " ", raw.casefold().replace("&", " and "))
    k = re.sub(r"\s+", " ", k).strip()
    return k or raw.strip().casefold()  # albums called "?" or "=" are real names


def strip_feat(a):
    a = FEAT_RE.sub("", a or "").strip()
    return MULTI_RE.split(a)[0].strip() if a else ""


def primary_artist(a, known):
    a1 = strip_feat(a)
    parts = [p for p in SOFT_RE.split(a1) if p.strip()]
    # "Drake, Future" -> "Drake", but only if Drake also appears on his own somewhere;
    # protects real names like "Simon & Garfunkel" or "Earth, Wind & Fire".
    if len(parts) > 1 and akey(parts[0]) in known:
        return parts[0].strip()
    return a1


def generic_dir(p, source):
    return p == source or akey(p.name) in GENERIC_DIRS or not akey(p.name)


def most_common(values):
    values = [v for v in values if v not in (None, "", 0)]
    return Counter(values).most_common(1)[0] if values else (None, 0)


HOLIDAY_RE = re.compile(r"\b(christmas|xmas|x-mas|holiday|navidad|no[eë]l|weihnacht|рождеств|новогод)", re.I)
_GENRE_RULES = [(g, [re.compile(r"(?<!\w)" + re.escape(w) + (r"(?!\w)" if len(w) <= 4 else ""))
                     for w in words]) for g, words in GENRES]
_GENRE_NAMES = {g for g, _ in GENRES}


def map_genre(values):
    """Raw genre tag values -> one broad genre (or None)."""
    parts = []
    for v in values or []:
        parts += [p.strip() for p in re.split(r"[;/|,]|\s-\s", v or "") if p.strip()]
    for p in parts:
        if p in _GENRE_NAMES:
            return p
        low = re.sub(r"\s+", " ", p.casefold().replace("_", " ")).strip()
        if low in GENRE_EXACT:
            return GENRE_EXACT[low]
        for g, pats in _GENRE_RULES:
            if any(pt.search(low) for pt in pats):
                return g
    return None


def folder_year(name):
    m = re.search(r"[\(\[]\s*((?:19|20)\d\d)\s*[\)\]]|^\s*((?:19|20)\d\d)\s*[-.]", name)
    return int(m.group(1) or m.group(2)) if m else 0


def parse_folder_name(name):
    """'Daft Punk - Discovery (2001) [FLAC]' -> ('Daft Punk', 'Discovery')"""
    n = re.sub(r"\[[^\]]*\]|\{[^}]*\}|\((?:19|20)\d\d[^)]*\)", " ", name)
    n = re.sub(r"\((?:flac|mp3|320|v0|web|cd|vinyl|24bit|16bit|hi-?res)[^)]*\)", " ", n, flags=re.I)
    n = re.sub(r"^\s*(?:19|20)\d\d\s*[-.]\s*", "", n)
    n = re.sub(r"\s+", " ", n).strip(" -_.")
    m = re.match(r"^(.+?)\s+-\s+(.+)$", n)
    return (m.group(1).strip(), m.group(2).strip()) if m else ("", n)


# What a download's name says of the files and who shared them, after the album: "[320] kbps Someone", "- FLAC".
RIP_END_RE = re.compile(r"(?i)\s*(?:\b\d{2,4}\s*|\b)kbps\b.*$|\s+-\s+(?:flac|mp3|m4a|aac|alac|wav|lossless)$")
RIP_TAG_RE = re.compile(r"(?i)[\[{(][^\])}]*(?:flac|mp3|m4a|aac|alac|\bwav\b|\b320\b|\bv0\b|lossless|kbps|\d ?-?bit)[^\])}]*[\])}]")
STAMP_RE = re.compile("(?<=[\\w)!?.'\"])\\s*[\u2600-\u27bf\u2b50\ufe0f\U0001f300-\U0001faff]+$")  # not the album called \u2605: a dash is before it


# The words a rip adds after the album with no brackets round them, and a year with them or after a dash:
# "Nine Track Mind 2016 flac 16-44", "The Colour Of My Love - 1993". A bare year at the end may be the album's own.
RIP_WORDS_RE = re.compile(r"(?i)\s+-?\s*(?:(?:19|20)\d\d\s+(?:\S+\s+){0,3}?)?(?:flac|eac|alac|wavpack)(?![^\W_]).*$")
END_YEAR_RE = re.compile(r"\s+-\s+(?:19|20)\d\d$")


def parse_download_name(name):
    """A download's name as (artist, album, whether it reads like a rip's): 'Paper Lanterns - Low Tide - FLAC' ->
    ('Paper Lanterns', 'Low Tide', True). With no dash between the two, the artist is "" and the album is both."""
    tag = RIP_TAG_RE.search(name)
    # What comes after the rip's own brackets is who made it: "Low Tide (1991) [EAC - FLAC] (oan)".
    said = name[:tag.start()] if tag and re.search(r"\w\W*\s-\s\W*\w", name[:tag.start()]) else name
    plain = STAMP_RE.sub("", re.sub(r"\s+", " ", re.sub(r"\[[^\]]*\]|\{[^}]*\}", " ", said)).strip())
    cut = RIP_END_RE.sub("", plain).strip()
    # Only after an artist and an album: nothing else says where the album's name ends.
    short = RIP_WORDS_RE.sub("", cut).strip()
    if short != cut and parse_folder_name(short)[0]:
        cut = short
    dated = END_YEAR_RE.sub("", cut).strip()
    rip = bool(tag) or bool(cut) and cut != plain
    if parse_folder_name(dated)[0]:
        cut = dated
    artist, album = parse_folder_name(cut or plain)
    return artist, album, rip


def plain_key(s):
    """A name to compare by, without its accents or what stands in brackets after it: "Céline Dion" is Celine Dion,
    and "Low Tide (Deluxe Edition)" is Low Tide. Only where something else tells the editions apart."""
    base = re.sub(r"\s*[\[(][^\])]*[\])]\s*$", "", s or "").strip() or (s or "")
    flat = "".join(c for c in unicodedata.normalize("NFKD", base) if not unicodedata.combining(c))
    return akey(album_key(flat))


# ============================================================== reading
def _raw_keys(tags, key):
    """Matching keys for a free-form tag across ID3 / MP4 / Vorbis / APE."""
    out = []
    for k in list(tags.keys()):
        name = str(k)
        for prefix in ("TXXX:", "----:com.apple.iTunes:"):
            if name.upper().startswith(prefix.upper()):
                name = name[len(prefix):]
        if name.upper() == key:
            out.append(k)
    return out


def raw_read(path):
    import mutagen
    out = {}
    try:
        f = mutagen.File(path)
        if f is None or f.tags is None:
            return out
        for key in RAW_GROUP_KEYS:
            for k in _raw_keys(f.tags, key):
                v = f.tags[k]
                v = getattr(v, "text", v)
                if isinstance(v, (list, tuple)):
                    v = v[0] if v else ""
                if isinstance(v, bytes):
                    v = v.decode("utf-8", "ignore")
                out[key] = str(v)
                break
    except Exception:
        pass
    return out


def raw_delete(path, keys):
    import mutagen
    f = mutagen.File(path)
    if f is None or f.tags is None:
        return
    hit = False
    for key in keys:
        for k in _raw_keys(f.tags, key):
            del f.tags[k]
            hit = True
    if hit:
        f.save()


def read_track(path):
    from mediafile import MediaFile
    f = MediaFile(str(path))
    try:
        genres = list(f.genres or [])
    except Exception:
        genres = [f.genre] if f.genre else []
    return {
        "title": f.title or "", "artist": f.artist or "", "albumartist": f.albumartist or "",
        "album": f.album or "", "genres": [g for g in genres if g],
        "year": f.year or 0, "month": f.month or 0, "day": f.day or 0,
        "disc": f.disc or 0, "disctotal": f.disctotal or 0, "track": f.track or 0,
        "comp": bool(f.comp), "mb_albumid": f.mb_albumid or "",
        "mb_albumartistid": f.mb_albumartistid or "", "mb_releasegroupid": f.mb_releasegroupid or "",
        "has_art": bool(f.images),
        "albumartists": list(getattr(f, "albumartists", None) or []),
        "albumartist_sort": getattr(f, "albumartist_sort", None) or "",
        "raw": raw_read(str(path)),
    }


def scan_files(source):
    files = []
    for dirpath, dirnames, filenames in os.walk(source):
        dirnames[:] = sorted(d for d in dirnames if d not in SYSTEM_DIRS)
        for fn in sorted(filenames):
            if is_audio_name(fn):
                files.append(Path(dirpath) / fn)
    return files


def stage_name(src):
    """File name for the staging copy. beets ignores names starting with a dot, so: "...Ready" -> "…Ready"."""
    name = Path(src).name
    if name.startswith("."):
        name = re.sub(r"^\.\.\.", "\u2026", name).lstrip(".")
        if not Path(name).suffix or not Path(name).stem:
            name = "track" + Path(src).suffix
    return name


def read_all(files):
    tracks, unreadable = [], []

    def one(p):
        try:
            return p, read_track(p)
        except Exception:
            return p, None

    with ui.progress(len(files), "Reading") as bar, ThreadPoolExecutor(max_workers=8) as ex:
        for p, t in ex.map(one, files):
            if t is None:
                unreadable.append(str(p))
            else:
                t["src"] = str(p)
                t["size"] = p.stat().st_size
                tracks.append(t)
            bar.update(note=p.parent.parent.name + " / " + p.parent.name)
        bar.note = ""
        bar.summary = "Read %s music files" % fmt_n(len(files))
    return tracks, unreadable
