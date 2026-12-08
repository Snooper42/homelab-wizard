#!/usr/bin/env python3
"""Read-only survey of a music library: finds split albums and mislabeled songs.

Changes nothing. Writes a folder of text reports (default: ./library-survey-DATE) and prints a short
summary. Needs only Python 3.8+; with `pip install mutagen` it also reads the tags, without it it
judges from folder and file names alone.

    python3 library_survey.py "/Volumes/Media/music"
"""
import argparse
import collections
import os
import re
import sys
import time
import unicodedata

AUDIO = {".mp3", ".flac", ".m4a", ".mp4", ".ogg", ".opus", ".wma", ".wav", ".aac", ".ape", ".wv", ".aiff", ".aif"}
try:
    import mutagen
except ImportError:
    mutagen = None
try:  # the same genre rules the playlists use, so this shows what each playlist holds
    from music_tags import map_genre, raw_read
except Exception:
    map_genre = raw_read = None
SINGLE_NAME = re.compile(r"(?i)[\(\[\-]\s*(?:single|ep|remix(?:es)?|radio edit|live|acoustic|instrumental)\b|\bremix\)?\s*$")

DISC_DIR = re.compile(r"(?i)^(?:cd|dis[ck]|vol(?:ume)?)\s*\.?\s*(\d{1,2})\s*(?:[-–:].*)?$")  # the whole name: "Vol. 4 (2014 Remaster)" is an album
EDITION = re.compile(r"(?i)\s*[\(\[][^)\]]*(?:deluxe|remaster|edition|expanded|bonus|anniversary|"
                     r"special|disc|cd\s*\d|version|mono|stereo|(?:19|20)\d\d\s+mix)[^)\]]*[\)\]]")
TRAIL_DISC = re.compile(r"(?i)[\s\-_,:]*\b(?:cd|dis[ck])\s*\.?\s*\d{1,2}\s*$")
TRACK_PREFIX = re.compile(r"^\s*(?:\d{1,2}\s*[-.:]\s*)?\d{1,3}\s*[-._)\]]?\s+(?=\S)")
JUNK_TITLE = re.compile(r"(?i)(www\.|\.com\b|\.mp3\b|official (?:music )?video|lyrics?\)|\(hd\)|_{2,}|\bfree download\b|\bytmp3)")
PLACEHOLDER = re.compile(r"(?i)^(unknown( artist| album)?|untitled|track\s*\d+|audio\s*track|various|none|n/?a|artist|album)?$")
MOJIBAKE = re.compile(r"(?:Ã.|Â.|â€|ï¿½|�)")
FEAT = re.compile(r"(?i)\s*[\(\[]?\b(?:feat\.?|ft\.?|featuring|with)\b.*$")


def fold(s):
    s = unicodedata.normalize("NFKD", s or "")
    return "".join(c for c in s if not unicodedata.combining(c)).casefold()


def key(s):
    s = fold(s).replace("&", " and ")
    return re.sub(r"[^a-z0-9]+", "", s)


def artist_key(s):
    s = FEAT.sub("", fold(s))
    s = re.sub(r"^the\s+", "", s.strip())
    return key(s)


def album_key(s):
    s = TRAIL_DISC.sub("", EDITION.sub("", s or ""))
    return key(s) or s.strip().casefold()  # an album named "+" or "?" has no letters to compare


def first(v):
    if isinstance(v, (list, tuple)):
        v = v[0] if v else ""
    return str(v).strip() if v is not None else ""


def num(v):
    m = re.match(r"\s*(\d+)", first(v))
    return int(m.group(1)) if m else 0


def read_tags(path):
    t = {"artist": "", "albumartist": "", "album": "", "title": "", "track": 0, "disc": 0, "year": "", "fulldate": "", "mbid": "", "raw": {}, "genre": "", "genres": [], "secs": 0, "tagged": False}
    if not mutagen:
        return t
    try:
        f = mutagen.File(path, easy=True)
    except Exception:
        return t
    if f is None:
        return t
    tags = f.tags or {}
    g = lambda k: first(tags.get(k)) if hasattr(tags, "get") else ""
    t.update(artist=g("artist"), albumartist=g("albumartist"), album=g("album"), title=g("title"),
             track=num(g("tracknumber")), disc=num(g("discnumber")), year=g("date")[:4], fulldate=g("date"), mbid=g("musicbrainz_albumid"), genre=g("genre"),
             genres=[str(x).strip() for x in (tags.get("genre") or []) if str(x).strip()],
             tagged=bool(tags))
    if raw_read:
        t["raw"] = raw_read(path)
    try:
        t["secs"] = int(f.info.length)
    except Exception:
        pass
    return t


def scan(root):
    rows = []
    for dp, dns, fns in os.walk(root):
        dns[:] = sorted(d for d in dns if not d.startswith("."))
        for fn in sorted(fns):
            if fn.startswith(".") or os.path.splitext(fn)[1].lower() not in AUDIO:
                continue
            p = os.path.join(dp, fn)
            rel = os.path.relpath(p, root)
            r = {"path": p, "rel": rel, "dir": os.path.dirname(rel), "file": fn, "stem": os.path.splitext(fn)[0]}
            r.update(read_tags(p))
            rows.append(r)
            if len(rows) % 1000 == 0:
                print("  read %d files..." % len(rows), file=sys.stderr)
    return rows


def album_dir(d):
    """The folder that is the album: a CD1/Disc 2 folder belongs to its parent."""
    parts = d.split(os.sep)
    if len(parts) > 2 and DISC_DIR.match(parts[-1]):  # Artist/Album/Disc 2: a disc folder is never straight under the artist
        return os.sep.join(parts[:-1]), int(DISC_DIR.match(parts[-1]).group(1))
    return d, 0


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("root", nargs="?", default=os.environ.get("MUSIC_LIBRARY") or "/Volumes/Hobbies/music")
    ap.add_argument("--out", default=os.path.join(os.path.expanduser("~"), "MusicFix", "survey"))
    a = ap.parse_args()
    if not os.path.isdir(a.root):
        sys.exit("Not a folder: " + a.root)
    os.makedirs(a.out, exist_ok=True)
    print("Reading %s%s" % (a.root, "" if mutagen else " (no mutagen: names only; `pip install mutagen` for tags)"), file=sys.stderr)
    rows = scan(a.root)
    rep = collections.OrderedDict((k, []) for k in (
        "split_albums", "mixed_folders", "numbering", "artist_variants", "album_variants", "title_problems",
        "placeholders", "folder_vs_tags", "encoding", "loose_files", "genres", "genre_artist_conflicts",
        "playlist_samples", "duplicate_songs", "singles_as_albums", "navidrome_splits"))

    # ---- per-folder (album dir) groups
    folders = collections.defaultdict(list)
    for r in rows:
        r["albumdir"], r["discdir"] = album_dir(r["dir"])
        folders[r["albumdir"]].append(r)

    # ---- split albums: one album, several folders
    by_album = collections.defaultdict(set)
    for ad, rs in folders.items():
        if not ad:
            continue
        for r in rs:
            ak = artist_key(r["albumartist"] or r["artist"] or ad.split(os.sep)[0])
            lk = album_key(r["album"] or os.path.basename(ad))
            if lk and not PLACEHOLDER.match(r["album"] or os.path.basename(ad)):
                by_album[(ak, lk)].add(ad)
    for (ak, lk), ds in sorted(by_album.items()):
        if len(ds) > 1:
            rep["split_albums"].append("SPLIT  %s | %s  (%d folders)\n%s" % (ak, lk, len(ds), "\n".join("    " + d for d in sorted(ds))))
    # same album folder name under several artist folders (compilation scattered by track artist)
    by_name = collections.defaultdict(set)
    for ad in folders:
        parts = ad.split(os.sep)
        if len(parts) >= 2:
            by_name[album_key(parts[-1])].add(ad)
    for lk, ds in sorted(by_name.items()):
        arts = {artist_key(d.split(os.sep)[-2]) for d in ds}
        if lk and len(ds) > 2 and len(arts) == len(ds) and not PLACEHOLDER.match(lk):
            rep["split_albums"].append("SCATTERED  \"%s\" is a folder under %d different artists (a compilation filed by track artist?)\n%s"
                                       % (lk, len(ds), "\n".join("    " + d for d in sorted(ds)[:12])))

    for ad, rs in sorted(folders.items()):
        n = len(rs)
        if not ad:
            rep["loose_files"].append("%d file(s) loose in the library root, e.g. %s" % (n, rs[0]["file"]))
            continue
        # mixed: tags in one folder disagree about the album
        albums = collections.Counter(album_key(r["album"]) for r in rs if r["album"])
        if len(albums) > 1 and n >= 3:
            rep["mixed_folders"].append("MIXED  %s  (%d files)\n%s" % (ad, n, "\n".join(
                "    %3d x %s" % (c, next(r["album"] for r in rs if album_key(r["album"]) == k)) for k, c in albums.most_common(6))))
        aas = collections.Counter(artist_key(r["albumartist"]) for r in rs if r["albumartist"])
        if len(aas) > 1:
            rep["mixed_folders"].append("ALBUM ARTIST DISAGREES  %s\n%s" % (ad, "\n".join(
                "    %3d x %s" % (c, next(r["albumartist"] for r in rs if artist_key(r["albumartist"]) == k)) for k, c in aas.most_common(5))))
        # numbering: per disc, duplicates and gaps
        disc_of = lambda r: r["disc"] or r["discdir"] or 1
        for d in sorted({disc_of(r) for r in rs}):
            ns = sorted(r["track"] for r in rs if disc_of(r) == d and r["track"])
            if not ns:
                continue
            dups = sorted({x for x in ns if ns.count(x) > 1})
            gaps = [x for x in range(1, ns[-1] + 1) if x not in ns]
            if dups or (gaps and len(gaps) <= 6 and ns[-1] <= 60):
                rep["numbering"].append("%s  disc %d: %s%s" % (ad, d, ("duplicate %s " % dups) if dups else "", ("missing %s" % gaps) if gaps else ""))
        # folder name vs tags
        parts = ad.split(os.sep)
        fa, fl = (parts[-2], parts[-1]) if len(parts) >= 2 else (parts[0], parts[0])
        top = collections.Counter(album_key(r["album"]) for r in rs if r["album"]).most_common(1)
        if top and album_key(re.sub(r"\(\d{4}\)\s*$|^\d{4}\s*[-.]\s*", "", fl)) != top[0][0] and top[0][0] and album_key(fl) not in top[0][0] and top[0][0] not in album_key(fl):
            rep["folder_vs_tags"].append("ALBUM  %s\n    folder: %s\n    tags:   %s" % (ad, fl, next(r["album"] for r in rs if album_key(r["album"]) == top[0][0])))
        tops = collections.Counter(artist_key(r["albumartist"] or r["artist"]) for r in rs if (r["albumartist"] or r["artist"])).most_common(1)
        if len(parts) >= 2 and tops and artist_key(fa) != tops[0][0] and not re.match(r"(?i)various|compilations?|soundtracks?", fa):
            rep["folder_vs_tags"].append("ARTIST  %s\n    folder: %s\n    tags:   %s" % (ad, fa, next((r["albumartist"] or r["artist"]) for r in rs if artist_key(r["albumartist"] or r["artist"]) == tops[0][0])))

    # ---- artist variants: same artist, different spelling
    spell = collections.defaultdict(collections.Counter)
    for r in rows:
        for name in (r["albumartist"], r["artist"]):
            if name:
                spell[artist_key(name)][name] += 1
    for k, c in sorted(spell.items()):
        if len(c) > 1 and k:
            rep["artist_variants"].append("ARTIST  " + "  |  ".join("%s (%d)" % (n, x) for n, x in c.most_common(6)))
    # near-duplicate artist folders
    tops = collections.Counter(r["dir"].split(os.sep)[0] for r in rows if r["dir"])
    byk = collections.defaultdict(list)
    for n in tops:
        byk[artist_key(n)].append(n)
    for k, ns in sorted(byk.items()):
        if len(ns) > 1:
            rep["artist_variants"].append("FOLDER  " + "  |  ".join("%s (%d)" % (n, tops[n]) for n in sorted(ns)))
    albsp = collections.defaultdict(collections.Counter)
    for r in rows:
        if r["album"]:
            albsp[(artist_key(r["albumartist"] or r["artist"]), album_key(r["album"]))][r["album"]] += 1
    for k, c in sorted(albsp.items()):
        if len(c) > 1:
            rep["album_variants"].append("%s:  " % (k[0] or "?") + "  |  ".join("%s (%d)" % (n, x) for n, x in c.most_common(6)))

    # ---- song-level
    for r in rows:
        t, st = r["title"], r["stem"]
        where = r["rel"]
        if t and (TRACK_PREFIX.match(t) and not re.match(r"^\d+\s*$", t) and re.match(r"^\s*\d{1,3}\s*[-._)]\s*\S", t)):
            rep["title_problems"].append("TRACK NO. IN TITLE  %s\n    title: %s" % (where, t))
        if t and r["artist"] and fold(t).startswith(fold(r["artist"]) + " - "):
            rep["title_problems"].append("ARTIST IN TITLE  %s\n    title: %s" % (where, t))
        if JUNK_TITLE.search(t or st):
            rep["title_problems"].append("JUNK IN NAME  %s\n    title: %s" % (where, t or st))
        if t:
            bare = TRACK_PREFIX.sub("", st)
            bare = re.sub(r"^.+? - ", "", bare) if fold(bare).startswith(fold(r["artist"] or "\0")) else bare
            if key(bare) and key(t) != key(bare) and key(t) not in key(bare) and key(bare) not in key(t):
                rep["title_problems"].append("FILE NAME vs TITLE  %s\n    title: %s" % (where, t))
        if not r["tagged"] and mutagen:
            rep["placeholders"].append("NO TAGS  " + where)
        for field in ("artist", "album", "title"):
            if mutagen and PLACEHOLDER.match(r[field] or "") and r["tagged"]:
                rep["placeholders"].append("%s = %r  %s" % (field.upper(), r[field], where))
        if MOJIBAKE.search(" ".join((r["artist"], r["album"], r["title"], r["rel"]))):
            rep["encoding"].append(where)
        if mutagen and r["artist"] and r["albumartist"] and not r["track"]:
            pass


    # ---- genres: what each playlist would hold, and why songs land where they do
    if mutagen and map_genre:
        raw = collections.defaultdict(collections.Counter)
        per_artist = collections.defaultdict(collections.Counter)
        in_list = collections.defaultdict(list)
        for r in rows:
            pl = map_genre(r["genres"]) if r["genres"] else None
            r["playlist"] = pl or "(none)"
            for g in r["genres"] or ["(empty)"]:
                raw[g][r["playlist"]] += 1
            per_artist[artist_key(r["albumartist"] or r["artist"])][r["playlist"]] += 1
            in_list[r["playlist"]].append(r)
        rep["genres"].append("PLAYLIST SIZES\n" + "\n".join("    %5d  %s" % (len(v), k) for k, v in sorted(in_list.items(), key=lambda kv: -len(kv[1]))))
        rep["genres"].append("RAW GENRE TAG -> PLAYLIST (every distinct value; more than one playlist means the rules disagree with themselves)")
        for g, c in sorted(raw.items(), key=lambda kv: -sum(kv[1].values())):
            rep["genres"].append("    %-34s %5d  -> %s" % (g[:34], sum(c.values()), ", ".join("%s %d" % kv for kv in c.most_common(3))))
        for k, c in sorted(per_artist.items(), key=lambda kv: -sum(kv[1].values())):
            if len(c) > 1 and k and sum(c.values()) >= 5:
                rep["genre_artist_conflicts"].append("%-28s %s" % (k[:28], ", ".join("%s %d" % kv for kv in c.most_common(5))))
        for pl, rs in sorted(in_list.items()):
            if len(rs) <= 400 or pl == "(none)":
                arts = collections.Counter((r["albumartist"] or r["artist"] or "?") for r in rs)
                rep["playlist_samples"].append("%s (%d)  top artists: %s" % (pl, len(rs), "; ".join("%s %d" % kv for kv in arts.most_common(12))))
    # ---- duplicates: the same song on two albums or in two folders
    seen = collections.defaultdict(list)
    for r in rows:
        if r["title"]:
            seen[(artist_key(r["artist"] or r["albumartist"]), key(re.sub(r"(?i)\s*[\(\[].*?[\)\]]", "", r["title"])))].append(r)
    for (ak, tk), rs in sorted(seen.items()):
        folders_ = {x["albumdir"] for x in rs}
        if len(rs) > 1 and len(folders_) > 1 and tk:
            near = [x for x in rs if abs(x["secs"] - rs[0]["secs"]) <= 2]
            if len(near) > 1:
                rep["duplicate_songs"].append("%s - %s  (%d copies)\n%s" % (rs[0]["artist"], rs[0]["title"], len(near), "\n".join("    [%s | %ds] %s" % (x["album"], x["secs"], x["rel"]) for x in near[:6])))
    # ---- albums that are really one song: singles, remixes, EPs
    for ad, rs in sorted(folders.items()):
        names = {r["album"] for r in rs if r["album"]} or {os.path.basename(ad)}
        if ad and (len(rs) <= 2 or any(SINGLE_NAME.search(n) for n in names)):
            rep["singles_as_albums"].append("%d song(s)  %s   [%s]" % (len(rs), ad, "; ".join(sorted(names))[:80]))

    # ---- what Navidrome counts as one album: album artist, album, release date, version, MusicBrainz id.
    # Two songs in one folder that differ in any of them show as two albums in the apps.
    for ad, rs in sorted(folders.items()):
        if len(rs) < 2 or not ad:
            continue
        fields = {"album artist": lambda r: artist_key(r["albumartist"] or r["artist"]), "album": lambda r: album_key(r["album"]),
                  "release date": lambda r: r["fulldate"] or r["raw"].get("RELEASEDATE", ""), "version": lambda r: r["raw"].get("ALBUMVERSION", ""),
                  "MusicBrainz id": lambda r: r["mbid"]}
        diff = []
        for name, fn in fields.items():
            c = collections.Counter(fn(r) for r in rs)
            if len(c) > 1:
                diff.append("%s: %s" % (name, " vs ".join("%s x%d" % (k or "(none)", n) for k, n in c.most_common(4))))
        if diff:
            rep["navidrome_splits"].append("%s  (%d songs, %s)\n    %s" % (ad, len(rs), "+".join(sorted({os.path.splitext(r["file"])[1] for r in rs})), "\n    ".join(diff)))

    # ---- write
    total = len(rows)
    lines = ["Library: %s" % a.root, "Songs: %d   Album folders: %d   Tags read: %s" % (total, len(folders), "yes" if mutagen else "NO (names only)"), ""]
    for k, v in rep.items():
        lines.append("%-16s %d" % (k, len(v)))
        with open(os.path.join(a.out, k + ".txt"), "w", encoding="utf-8") as f:
            f.write("\n".join(v) + ("\n" if v else ""))
    with open(os.path.join(a.out, "inventory.tsv"), "w", encoding="utf-8") as f:
        f.write("path\talbumartist\tartist\talbum\ttitle\tdisc\ttrack\tyear\tgenre\tsecs\n")
        for r in rows:
            f.write("\t".join(str(x).replace("\t", " ") for x in (r["rel"], r["albumartist"], r["artist"], r["album"], r["title"], r["disc"], r["track"], r["year"], r["genre"], r["secs"])) + "\n")
    lines += ["", "Reports are in %s" % os.path.abspath(a.out)]
    with open(os.path.join(a.out, "summary.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")
    print("\n".join(lines))


if __name__ == "__main__":
    main()
