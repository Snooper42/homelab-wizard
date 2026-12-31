"""Choose album: the album picked on MusicBrainz, its songs paired with the files and its names
written onto them, before they are filed."""
import re
import time
import urllib.parse
from pathlib import Path

import media_common as mc
import music_tags
from music_tidy_common import USER_AGENT, ui

MUSICBRAINZ = "https://musicbrainz.org/ws/2"
MBID_RE = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
# A song's place on the album from its file's name: "01 Song", "1-03 Song", "Track 7", "07. Song".
TRACK_NO_RE = re.compile(r"(?i)^\s*(?:track\s*)?(?:(\d{1,2})\s*-\s*)?(\d{1,3})(?!\d)")
DISC_DIR_RE = re.compile(r"(?i)^\s*(?:cd|dis[ck])\s*(\d{1,2})\b")



def mb_release(mbid):
    """One release from MusicBrainz, with its songs; asked again once after a pause when it's busy (503)."""
    url = "%s/release/%s?inc=recordings+artist-credits&fmt=json" % (MUSICBRAINZ, mbid)
    for attempt in (0, 1):
        try:
            rel = mc.http_json("GET", url, headers={"User-Agent": USER_AGENT}, timeout=30, max_bytes=8 * 1024 * 1024)
            break
        except RuntimeError as e:
            if "answered 404" in str(e):
                mc.die("MusicBrainz has no album %s" % mbid, "Look the album up again, and pick one it found.")
            if ("answered 503" in str(e) or "answered 429" in str(e)) and attempt == 0:
                time.sleep(2)
                continue
            mc.die("Couldn't ask MusicBrainz about that album: %s" % e, "Is this computer online? Then try again.")
    if not isinstance(rel, dict) or not rel.get("media"):
        mc.die("MusicBrainz didn't say which songs that album has", "Pick another of the albums it found.")
    return rel


def credit(ac):
    return "".join((c.get("name") or (c.get("artist") or {}).get("name") or "") + (c.get("joinphrase") or "")
                   for c in ac or []).strip()


def album_tracks(rel):
    """The album's songs in order: disc, number, title, artist, length in seconds (or None), and their ids."""
    album_artist = credit(rel.get("artist-credit"))
    out = []
    for disc, m in enumerate(rel.get("media") or [], 1):
        for i, t in enumerate(m.get("tracks") or [], 1):
            rec = t.get("recording") or {}
            ms = t.get("length") or rec.get("length")
            out.append({"disc": int(m.get("position") or disc), "number": int(t.get("position") or i),
                        "title": t.get("title") or rec.get("title") or "", "length": ms / 1000.0 if ms else None,
                        "artist": credit(t.get("artist-credit") or rec.get("artist-credit")) or album_artist,
                        "track_id": t.get("id") or "", "recording_id": rec.get("id") or "",
                        "of": len(m.get("tracks") or [])})
    return out


def place_on_album(path, root):
    """(disc, number) a file's name and folder say, or None: "CD2/03 Song" is (2, 3), "1-07 Song" is (1, 7)."""
    m = TRACK_NO_RE.match(Path(path).stem)
    if not m:
        return None
    disc = int(m.group(1)) if m.group(1) else None
    if disc is None:
        for part in Path(path).relative_to(root).parts[:-1] if root != Path(path) else ():
            d = DISC_DIR_RE.match(part)
            if d:
                disc = int(d.group(1))
    return disc or 1, int(m.group(2))


def mmss(sec):
    return "%d:%02d" % (int(sec) // 60, int(round(sec)) % 60)


def match_tracks(files, tracks, root, length):
    """Pair each file with its song on the album: by the track numbers in their names when every file has
    one, else in order when the counts agree. A file whose length is far from its song's says so: it's
    likely another edition of the album, and filing it under the wrong names is worse than asking."""
    discs = {t["disc"] for t in tracks}
    by_place = {(t["disc"], t["number"]): t for t in tracks}
    places = [place_on_album(f, root) for f in files]
    if len(discs) == 1:
        places = [(min(discs), p[1]) if p else None for p in places]
    pairs = None
    if all(places) and len(set(places)) == len(places) and all(p in by_place for p in places):
        pairs = [(f, by_place[p]) for f, p in zip(files, places)]
    elif len(files) == len(tracks):
        pairs = list(zip(files, tracks))
    if pairs is None:
        raise RuntimeError("That album has %d songs and this has %d, with no track numbers to match them by. "
                           "Try another edition, or Leave it." % (len(tracks), len(files)))
    for f, t in pairs:
        have = length(f)
        if have and t["length"] and abs(have - t["length"]) > 30:
            raise RuntimeError("%s is %s long, but that album's song %d, “%s”, is %s: probably another edition. "
                               "Try another." % (f.name, mmss(have), t["number"], t["title"], mmss(t["length"])))
    return pairs


def song_length(p):
    import mutagen
    try:
        f = mutagen.File(str(p))
    except Exception:
        return None
    return getattr(getattr(f, "info", None), "length", None) or None


def tag_as_album(pairs, rel):
    """Write the album's names onto its songs (title, artist, album, year, track and disc), and its
    MusicBrainz ids so beets matches it at once. A format that can't hold an id just goes without it."""
    import mutagen
    album, year = rel.get("title") or "", (rel.get("date") or "")[:4]
    album_artist = credit(rel.get("artist-credit"))
    discs = len({t["disc"] for _, t in pairs})
    for f, t in pairs:
        song = mutagen.File(str(f), easy=True)
        if song is None:
            raise RuntimeError("Can't write names onto %s" % f.name)
        if song.tags is None:
            song.add_tags()
        tags = {"title": t["title"], "artist": t["artist"], "album": album, "albumartist": album_artist,
                "tracknumber": "%d/%d" % (t["number"], t["of"]), "discnumber": "%d/%d" % (t["disc"], max(discs, 1))}
        if year:
            tags["date"] = year
        for k, v in tags.items():
            song[k] = v
        for k, v in (("musicbrainz_albumid", rel.get("id")), ("musicbrainz_releasetrackid", t["track_id"]),
                     ("musicbrainz_trackid", t["recording_id"])):
            if v:
                try:
                    song[k] = v
                except (KeyError, ValueError):
                    pass  # not every format has a place for it
        song.save()


# How far a song may be from its length on the album when no person picked it.
SURE_SECONDS = 4


def album_by_name(item, files):
    """The MusicBrainz id of the album a download's own name says it is, or "": the same artist and title, as many
    songs, and every song its length. Anything less sure is the person's to pick. Only the two names are sent, and a name
    with no dash between them only when it reads like a rip's ("[FLAC]", "320 kbps"): never any folder's."""
    artist, album, rip = music_tags.parse_download_name(item.name) if item.is_dir() else ("", "", False)
    lengths = {f: song_length(f) for f in files} if album and (artist or rip) and len(files) > 1 else {}
    if not lengths or not all(lengths.values()):
        return ""
    quote = lambda s: s.replace("\\", "\\\\").replace('"', '\\"')
    words = " ".join(re.findall(r"\w+", album.casefold()))
    if not artist and not words:
        return ""
    title = re.sub(r"\s*\([^)]*\)\s*$", "", album) or album  # MusicBrainz keeps an edition's name apart
    ask = 'release:"%s" AND artist:"%s"' % (quote(title), quote(artist)) if artist else "release:(%s) AND artist:(%s)" % (words, words)
    q = urllib.parse.urlencode({"query": ask, "fmt": "json", "limit": "25"})
    try:
        found = mc.http_json("GET", MUSICBRAINZ + "/release/?" + q, headers={"User-Agent": USER_AGENT}, timeout=30)
    except RuntimeError as e:
        ui.to_log("NOTE   album by name: %s" % e)
        return ""
    def named(by, title):
        if artist:
            # Its accents and its edition aside: how many songs it has, and how long each is, tell the editions apart.
            return music_tags.plain_key(title) == music_tags.plain_key(album) and music_tags.plain_key(by) == music_tags.plain_key(artist)
        return bool(by and title) and music_tags.akey(by + title) == music_tags.akey(album)
    alike = [r for r in (found or {}).get("releases") or [] if MBID_RE.match(r.get("id") or "") and r.get("track-count") == len(files)
             and named(credit(r.get("artist-credit")), r.get("title") or "")]
    for r in alike[:6]:
        time.sleep(1.1)  # MusicBrainz allows one question a second
        try:
            pairs = match_tracks(in_order(files, item), album_tracks(mb_release(r["id"])), item, lengths.get)
        except (RuntimeError, SystemExit):
            continue
        if all(t["length"] and abs(lengths[f] - t["length"]) <= SURE_SECONDS for f, t in pairs):
            return r["id"]
    return ""


def in_order(files, root):
    return sorted(files, key=lambda p: [int(s) if s.isdigit() else s.casefold() for s in re.split(r"(\d+)", str(p.relative_to(root)))])


def name_album(item, files, mbid, apply):
    """Choose album: the album the person picked, its songs paired with the files and written onto them."""
    rel = mb_release(mbid)
    tracks = album_tracks(rel)
    root = item if item.is_dir() else item.parent
    try:
        pairs = match_tracks(in_order(files, root), tracks, root, song_length)
    except RuntimeError as e:
        mc.die(str(e))
    what = "%s · %s" % (rel.get("title") or "", credit(rel.get("artist-credit")))
    if not apply:
        for f, t in pairs:
            ui.kv(f.name, "→ %d. %s" % (t["number"], t["title"]))
        return what
    try:
        tag_as_album(pairs, rel)
    except Exception as e:
        mc.die("Couldn't write the album's names onto the songs: %s" % e)
    ui.ok("Named %s as %s" % (mc.fmt_n(len(pairs)) + (" song" if len(pairs) == 1 else " songs"), what))
    return what
