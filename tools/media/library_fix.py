#!/usr/bin/env python3
"""Fix one specific library: edition-split albums, artist spellings that differ, and genres that
scatter an album or artist across playlists.

    python3 library_fix.py plan  "/Volumes/Hobbies/music"            writes fix-plan/ and changes nothing
    python3 library_fix.py lookup "/Volumes/Hobbies/music" --only "Bruno Mars"   one-song downloads, matched to their real album
    python3 library_fix.py names "/Volumes/Hobbies/music" --out fix-names   edition words out of album names and folders
    python3 library_fix.py covers "/Volumes/Hobbies/music" --only "Bruno Mars" --out covers-report   albums whose songs carry different pictures
    python3 library_fix.py art "/Volumes/Hobbies/music" --only "Bruno Mars" --out fix-art   official covers from the Cover Art Archive
    python3 library_fix.py albums x --url http://localhost:4533 --out nav   what Navidrome shows, and which albums it shows twice
    python3 library_fix.py apply "/Volumes/Hobbies/music" --plan fix-plan/plan.json
    python3 library_fix.py undo  "/Volumes/Hobbies/music" --journal fix-plan/journal-DATE.jsonl

Nothing is ever deleted: a duplicate song moves to <library>/.homelab-quarantine. Every change is in
the journal, so `undo` puts files and tags back. Edit plan.json to drop anything you don't want
(delete its entry), then apply.
"""
import argparse
import collections
import difflib
import json
import os
import re
import shutil
import sys
import time

import library_survey as sv

# ---- the owner's decisions, edit here -------------------------------------------------------------
# Artists whose songs all belong in one playlist, whatever their tags say.
GENRE_ARTIST = {"johnwilliams": "Soundtrack", "hanszimmer": "Soundtrack",
                "chrisbrown": "R&B & Soul", "adele": "Pop", "weeknd": "R&B & Soul",
                "ericclapton": "Rock & Metal", "philcollins": "Pop", "goose": "Rock & Metal",
                "blackeyedpeas": "Hip-Hop & Rap", "usher": "R&B & Soul", "beckyg": "Latin"}
# Artists whose official spelling the majority vote gets wrong.
OFFICIAL_ARTIST = {"Commodores", "Goo Goo Dolls", "N*E*R*D", "RKM", "Ini Kamoze", "Vaughan Mason & Crew",
                   "Sebastián Yatra", "charli xcx", "OMI", "JAY-Z"}
# Songs in these playlists stay there: they are chosen by what the song is, not who sang it.
STICKY = {"Holiday", "Comedy", "Soundtrack"}
# A Christmas song is Holiday whoever sang it and however it was tagged: by its album or its title.
HOLIDAY_ALBUM = re.compile(r"(?i)\b(?:christmas|xmas|noel|noël|navidad|navideñ\w*|yuletide|mistletoe|sleigh|winter wonderland|"
                           r"holiday\s+(?:collection|album|songs?|season|wishes|classics|favou?rites|hits|cheer|spirit|party)|"
                           r"(?:a\s+)?very\s+merry|merry\s+(?:and|&)\s+bright)\b")
HOLIDAY_TITLE = re.compile(r"(?i)\b(?:christmas|xmas|navidad|noel|noël|santa\s+claus|santa\s+baby|jingle\s+bells?|silent\s+night|"
                           r"o\s+holy\s+night|little\s+drummer\s+boy|rudolph|frosty|sleigh\s+ride|winter\s+wonderland|let\s+it\s+snow|"
                           r"mistletoe|deck\s+the\s+halls?|joy\s+to\s+the\s+world|hark\s+the\s+herald|o\s+come\s+all\s+ye|"
                           r"away\s+in\s+a\s+manger|carol\s+of\s+the\s+bells|auld\s+lang\s+syne|jingle\s+bell\s+rock)\b")
SCREEN_ALBUM = re.compile(r"(?i)soundtrack|motion\s+picture|\bscore\b|cast\s+recording|original\s+(?:cast|series|television)|from\s+the\s+(?:film|movie)")


def is_holiday(r):
    if SCREEN_ALBUM.search(r.get("album") or ""):
        return False  # a film's Christmas songs stay with the film
    return bool(HOLIDAY_ALBUM.search(r.get("album") or "") or HOLIDAY_TITLE.search(r.get("title") or ""))
# Names that look like editions but are different recordings: never merged.
NOT_AN_EDITION = re.compile(r"(?i)mono\s*&\s*stereo|taylor|live|acoustic|instrumental|karaoke|remix|demo|tribute|piano|unplugged|sessions?|mtv")
EDITION_WORDS = re.compile(r"(?i)\b(?:deluxe|remaster(?:ed)?|edition|expanded|bonus|anniversary|special|"
                           r"international|complete|extended|version|mono|stereo|super|collector'?s?|reissue|(?:19|20)\d\d\s+mix)\b")
QUARANTINE = ".homelab-quarantine"
TAG_FIELDS = ("artist", "albumartist", "album", "genre", "date")


# ---- reading and writing tags ----------------------------------------------------------------------
# "releasedate" is the ID3 TDRL frame. Navidrome reads an .m4a's date as a release date but an .mp3's
# only as a recording date, so a folder that mixes the two shows as two albums until the mp3s carry it too.
def get_release(path):
    import mutagen
    f = mutagen.File(path)
    fr = f.tags.get("TDRL") if f is not None and f.tags is not None and hasattr(f.tags, "getall") else None
    return [str(t) for t in fr.text] if fr else []


def set_release(path, values):
    import mutagen
    from mutagen.id3 import TDRL
    f = mutagen.File(path)
    if f is None or f.tags is None:
        raise RuntimeError("cannot open " + path)
    f.tags.delall("TDRL")
    if values:
        f.tags.add(TDRL(encoding=3, text=list(values)))
    f.save()


def get_compilation(path):
    import mutagen
    f = mutagen.File(path)
    if f is None or f.tags is None:
        return []
    if hasattr(f.tags, "getall"):  # ID3
        return [str(t) for fr in f.tags.getall("TCMP") for t in fr.text]
    if "cpil" in f.tags:  # MP4
        v = f.tags["cpil"]  # mutagen gives a plain True/False here, older versions a list
        v = v[0] if isinstance(v, (list, tuple)) and v else v
        return ["1"] if v else []
    return [str(v) for v in f.tags.get("compilation", [])]


def set_compilation(path, values):
    import mutagen
    from mutagen.id3 import TCMP
    f = mutagen.File(path)
    if f is None or f.tags is None:
        raise RuntimeError("cannot open " + path)
    on = bool(values) and str(values[0]) not in ("", "0")
    if hasattr(f.tags, "getall"):
        f.tags.delall("TCMP")
        if on:
            f.tags.add(TCMP(encoding=3, text=["1"]))
    elif "cpil" in f.tags or f.__class__.__name__ == "MP4":
        f.tags["cpil"] = on
    else:
        if on:
            f.tags["compilation"] = ["1"]
        elif "compilation" in f.tags:
            del f.tags["compilation"]
    f.save()


RAW_FIELDS = ("releasedate", "compilation")


def write_tags(path, changes):
    import mutagen
    release = changes.get("releasedate")
    easy = {k: v for k, v in changes.items() if k not in RAW_FIELDS}
    if easy:
        f = mutagen.File(path, easy=True)
        if f is None:
            raise RuntimeError("cannot open " + path)
        for k, v in easy.items():
            f[k] = [v]
        f.save()
    if release:
        set_release(path, [release])
    if changes.get("compilation"):
        set_compilation(path, [changes["compilation"]])


def read_fields(path, fields):
    import mutagen
    f = mutagen.File(path, easy=True)
    out = {k: (list(f.tags.get(k, [])) if f and f.tags else []) for k in fields if k not in RAW_FIELDS}
    if "releasedate" in fields:
        out["releasedate"] = get_release(path)
    if "compilation" in fields:
        out["compilation"] = get_compilation(path)
    return out


# ---- planning -------------------------------------------------------------------------------------
def pick_spelling(counter):
    """The artist spelling to keep: the most used, and never one carrying a '_' stand-in or
    typographic hyphen when a plain one exists."""
    for name in counter:
        if name in OFFICIAL_ARTIST:
            return name

    def score(item):
        name, n = item
        return (name.isascii() or not re.search("[‐‑’]", name), "_" not in name, n, name != name.lower(), name)
    return max(counter.items(), key=score)[0]


def plan_artists(rows):
    spell = collections.defaultdict(collections.Counter)
    for r in rows:
        for f in ("artist", "albumartist"):
            if r[f]:
                spell[sv.artist_key(r[f]) if not re.search(r"(?i)\b(feat|ft)\b", r[f]) else None][r[f]] += 1
    spell.pop(None, None)
    actions = []
    for k, c in spell.items():
        if len(c) < 2 or not k:
            continue
        keep = pick_spelling(c)
        for r in rows:
            ch = {f: keep for f in ("artist", "albumartist") if r[f] and r[f] != keep and r[f] in c}
            if ch:
                actions.append({"kind": "artist", "path": r["rel"], "set": ch, "why": "%s -> %s" % (" | ".join(c), keep)})
    return actions


def base_title(name):
    s = re.sub(r"\s*[\(\[][^)\]]*\b(?:deluxe|remaster(?:ed)?|edition|expanded|bonus|anniversary|special|international|complete|"
               r"extended|version|mono|stereo|super|reissue|(?:19|20)\d\d\s+mix)\b[^)\]]*[\)\]]", "", name or "", flags=re.I)
    return re.sub(r"\s+", " ", s).strip() or name


def plan_editions(rows):
    folders = collections.defaultdict(list)
    for r in rows:
        folders[r["albumdir"]].append(r)
    groups = collections.defaultdict(list)
    for ad, rs in folders.items():
        parts = ad.split(os.sep)
        names = {r["album"] for r in rs if r["album"]} or {parts[-1]}
        name = collections.Counter(r["album"] for r in rs if r["album"]).most_common(1)[0][0] if any(r["album"] for r in rs) else parts[-1]
        if len(parts) < 2 or NOT_AN_EDITION.search(name):
            continue
        groups[(os.sep.join(parts[:-1]), sv.album_key(name))].append((ad, name, rs))
    actions, review = [], []
    for (artist_dir, ak), members in sorted(groups.items()):
        if len(members) < 2 or not ak:
            continue
        # keep the folder with the plain name (or the one with most songs); the rest move into it
        members.sort(key=lambda m: (bool(EDITION_WORDS.search(m[1])), -len(m[2])))
        keep_dir, keep_name, keep_rows = members[0]
        title = base_title(keep_name)
        years = [int(r["year"]) for _, _, rs in members for r in rs if r["year"].isdigit() and int(r["year"]) > 1900]
        year = min(years) if years else 0
        incoming = [r for _, _, rs in members[1:] for r in rs]
        taken = {}
        for r in keep_rows:
            taken[(r["disc"] or 1, r["track"])] = r
        plan, clash = [], False
        for r in incoming:
            slot = (r["disc"] or 1, r["track"])
            other = taken.get(slot)
            dup = next((x for x in list(taken.values()) + [p[0] for p in plan]
                        if sv.key(re.sub(r"\(.*?\)", "", x["title"])) == sv.key(re.sub(r"\(.*?\)", "", r["title"])) and abs(x["secs"] - r["secs"]) <= 2), None)
            if dup:
                plan.append((r, "duplicate", dup))
            elif other and r["track"]:
                clash = True
                break
            else:
                plan.append((r, "move", None))
                taken[slot] = r
        if clash:
            review.append("%s: %s  (different songs share a track number: left alone)" % (artist_dir, " + ".join(m[1] for m in members)))
            continue
        why = "%s: %s" % (artist_dir, " + ".join(m[1] for m in members))
        for _, _, rs in members:
            for r in rs:
                ch = {}
                if r["album"] != title:
                    ch["album"] = title
                if year and r["year"] != str(year):
                    ch["date"] = str(year)
                if ch:
                    actions.append({"kind": "edition", "path": r["rel"], "set": ch, "why": why})
        for r, how, dup in plan:
            dest = os.path.join(keep_dir, r["file"])
            if how == "duplicate":
                actions.append({"kind": "duplicate", "path": r["rel"], "move_to": os.path.join(QUARANTINE, r["rel"]),
                                "why": "same song as %s" % dup["rel"]})
            else:
                actions.append({"kind": "edition", "path": r["rel"], "move_to": dest, "why": why})
    return actions, review


def plan_identity(rows):
    """Songs in one folder that Navidrome would count as different albums because their release date
    (same year, different spelling or missing) or MusicBrainz id differ: made the same as the rest."""
    folders = collections.defaultdict(list)
    for r in rows:
        folders[r["albumdir"]].append(r)
    actions = []
    for ad, rs in folders.items():
        if len(rs) < 2 or os.sep not in ad:  # songs loose in an artist folder are different albums: left alone
            continue
        for field, tag, key in (("fulldate", "date", lambda v: v[:4]), ("mbid", "musicbrainz_albumid", lambda v: v)):
            vals = collections.Counter(r[field] for r in rs if r[field] and not r[field].startswith("0000"))  # 0000 is a downloader's blank
            if not vals or len({key(v) for v in vals}) > 1:
                continue  # nothing to copy, or the years really differ: left for a human
            want = max(vals, key=lambda v: (len(v), vals[v]) if field == "fulldate" else (vals[v], len(v)))
            for r in rs:
                if r[field] != want:
                    actions.append({"kind": "identity", "path": r["rel"], "set": {tag: want}, "why": "%s: %s %r -> %r" % (ad, tag, r[field], want)})
        actions += plan_release_dates(ad, rs)
    # a compilation the organizer filed in one folder per year ("Name (1997)", "Name (2019)") is one album
    same_name = collections.defaultdict(list)
    for ad, rs in folders.items():
        same_name[re.sub(r"\s*\((?:19|20)\d\d\)$", "", ad)].extend(rs)
    for name, rs in same_name.items():
        actions += plan_compilation_dates(name, rs)
    return actions


def plan_compilation_dates(ad, rs):
    """A compilation folder whose songs each carry their own recording year (Navidrome then shows one
    album per year): every song gets the most common date, the earliest when they all differ."""
    if len(rs) < 2 or not (ad.split(os.sep)[0].casefold() == "various artists" or
                           all(r["albumartist"] == "Various Artists" or get_compilation(r["path"]) == ["1"] for r in rs)):
        return []
    dates = collections.Counter(r["fulldate"] or r["year"] for r in rs if (r["fulldate"] or r["year"]) and not (r["fulldate"] or r["year"]).startswith("0000"))
    if len({d[:4] for d in dates}) < 2:
        return []
    want = sorted(dates, key=lambda d: (-dates[d], d))[0]
    out = []
    for r in rs:
        have = r["fulldate"] or r["year"]
        ch = {}
        if have != want:
            ch["date"] = want
        if r["rel"].lower().endswith(".mp3") and get_release(r["path"]) != [want]:
            ch["releasedate"] = want
        if ch:
            out.append({"kind": "identity", "path": r["rel"], "set": ch,
                        "why": "%s: compilation date %r -> %r (so it counts as one album)" % (ad, have, want)})
    return out


def plan_release_dates(ad, rs):
    """A folder with .m4a and .mp3 songs: give each .mp3 the release date the .m4a songs already show."""
    if not ({os.path.splitext(r["rel"])[1].lower() for r in rs} >= {".m4a", ".mp3"}):
        return []
    vals = collections.Counter(r["fulldate"] for r in rs if r["fulldate"] and not r["fulldate"].startswith("0000") and r["rel"].lower().endswith(".m4a"))
    if not vals or len({v[:4] for v in vals}) > 1:
        return []
    want = max(vals, key=lambda v: (len(v), vals[v]))
    out = []
    for r in rs:
        if r["rel"].lower().endswith(".mp3") and get_release(r["path"]) != [want]:
            out.append({"kind": "identity", "path": r["rel"], "set": {"releasedate": want},
                        "why": "%s: release date %r -> %r (so mp3 and m4a songs count as one album)" % (ad, "".join(get_release(r["path"])), want)})
    return out


def plan_compilations(rows):
    """One album, spread over several artists' folders by a downloader (each artist gets a copy of the
    cover and a song or two): the same name with the same picture under 3+ artists is one compilation."""
    by = collections.defaultdict(list)
    for r in rows:
        if r["albumdir"].count(os.sep) >= 1 and r["album"]:
            by[sv.album_key(r["album"])].append(r)
    actions = []
    for ak, rs in sorted(by.items()):
        tops = {r["albumdir"].split(os.sep)[0] for r in rs}
        if len(tops) < 3:
            continue
        pics = collections.defaultdict(list)
        for r in rs:
            art = embedded_art(r["path"])
            if art:
                pics[hashlib.sha1(art).hexdigest()].append(r)
        for group in pics.values():
            gt = {r["albumdir"].split(os.sep)[0] for r in group}
            if len(gt) < 3:
                continue
            name = collections.Counter(r["album"] for r in group).most_common(1)[0][0]
            for r in group:
                ch = {}
                if r["albumartist"] != "Various Artists":
                    ch["albumartist"] = "Various Artists"
                if get_compilation(r["path"]) != ["1"]:
                    ch["compilation"] = "1"
                if ch:
                    actions.append({"kind": "compilation", "path": r["rel"], "set": ch,
                                    "why": "%s: one compilation across %d artists (%s)" % (name, len(gt), ", ".join(sorted(gt)[:4]))})
    return actions


def plan_genres(rows, moved):
    """One genre per song, decided in this order: a named artist's override; Holiday, Comedy and
    Soundtrack songs stay as they are; an artist with one clear genre (70% of 8+ songs) gets it on
    every song; otherwise the album's own majority. `moved` maps an old path to the folder an edition
    merge puts it in, so merged albums count as one."""
    if not sv.map_genre:
        return []
    first = lambda r: r["genres"][0] if r["genres"] else None
    album = collections.defaultdict(collections.Counter)
    artist = collections.defaultdict(collections.Counter)
    for r in rows:
        album[moved.get(r["rel"], r["albumdir"])][first(r)] += 1
        artist[sv.artist_key(r["albumartist"] or r["artist"])][first(r)] += 1
    actions = []
    for r in rows:
        ak = sv.artist_key(r["albumartist"] or r["artist"])
        have = first(r)
        want = GENRE_ARTIST.get(ak)
        if want != "Soundtrack" and have in STICKY:  # a Christmas album stays Holiday whoever sang it
            continue
        if want != "Soundtrack" and is_holiday(r):
            if have != "Holiday":
                actions.append({"kind": "genre", "path": r["rel"], "set": {"genre": "Holiday"}, "was": have,
                                "why": "%s: Christmas song %s -> Holiday" % (r["artist"], have)})
            continue
        if not want:
            named = collections.Counter({g: n for g, n in artist[ak].items() if g})
            total = sum(artist[ak].values())
            if total >= 8 and named and named.most_common(1)[0][1] >= 0.7 * total:
                want = named.most_common(1)[0][0]
        if not want:
            counts = collections.Counter({g: n for g, n in album[moved.get(r["rel"], r["albumdir"])].items() if g})
            top = counts.most_common(1)[0] if counts else None
            if top and top[1] * 2 > sum(counts.values()):
                want = top[0]
        if want and have != want:
            actions.append({"kind": "genre", "path": r["rel"], "set": {"genre": want}, "was": have,
                            "why": "%s: %s -> %s" % (os.path.dirname(r["rel"]) if ak in GENRE_ARTIST else r["artist"], have, want)})
    return actions


def cmd_plan(a):
    rows = sv.scan(a.root)
    for r in rows:
        r["albumdir"], r["discdir"] = sv.album_dir(r["dir"])
    for r in rows:
        r["genres"] = r.get("genres") or []
    art = plan_artists(rows)
    for r in rows:  # later steps see the corrected names
        for x in art:
            if x["path"] == r["rel"]:
                r.update(x["set"])
    ed, review = plan_editions(rows)
    moved = {x["path"]: os.path.dirname(x["move_to"]) for x in ed if x.get("move_to") and x["kind"] == "edition"}
    gen = plan_genres(rows, moved)
    ident = plan_identity(rows)
    comp = plan_compilations(rows)
    actions = art + ed + ident + comp + gen
    os.makedirs(a.out, exist_ok=True)
    for i, x in enumerate(actions):
        x["id"] = i
    with open(os.path.join(a.out, "plan.json"), "w", encoding="utf-8") as f:
        json.dump({"root": a.root, "actions": actions}, f, ensure_ascii=False, indent=1)
    kinds = collections.Counter(x["kind"] for x in actions)
    with open(os.path.join(a.out, "plan.txt"), "w", encoding="utf-8") as f:
        for kind in ("artist", "edition", "duplicate", "identity", "compilation", "genre"):
            f.write("== %s (%d)\n" % (kind, kinds[kind]))
            seen = set()
            for x in actions:
                if x["kind"] == kind and x["why"] not in seen:
                    seen.add(x["why"])
                    f.write("  %s\n" % x["why"])
        f.write("== left alone, needs a human (%d)\n" % len(review))
        for l in review:
            f.write("  %s\n" % l)
    print("Plan for %d songs: %s" % (len(rows), ", ".join("%d %s" % (n, k) for k, n in kinds.items()) or "nothing to fix"))
    print("%d album groups left alone. Read %s, then apply." % (len(review), os.path.join(a.out, "plan.txt")))



# ---- lookup: one-song downloads, matched to the album they really belong to ------------------------
import urllib.parse
import urllib.request

MB_AGENT = "HomelabLibraryFix/0.1 (personal music library tidy)"
BAD_SECONDARY = {"Compilation", "Live", "Remix", "DJ-mix", "Mixtape/Street", "Demo", "Spokenword", "Interview"}
UNSAFE = re.compile(r'[\\/:*?"<>|]')


def mb_search(artist, title):
    """MusicBrainz recordings for this artist and title (None when the service can't be reached)."""
    q = 'recording:"%s" AND artist:"%s"' % (title.replace('"', ""), artist.replace('"', ""))
    url = "https://musicbrainz.org/ws/2/recording?query=%s&fmt=json&limit=15" % urllib.parse.quote(q)
    for attempt in range(3):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": MB_AGENT})
            with urllib.request.urlopen(req, timeout=30) as r:
                return json.load(r)
        except Exception as e:
            if attempt == 2:
                print("  lookup failed for %s - %s: %s" % (artist, title, e), file=sys.stderr)
                return None
            time.sleep(3 * (attempt + 1))


def releases_of(data, artist, title):
    """Every official album or EP the song is on: title, year, its place (disc, track) and size."""
    out = []
    tk = sv.key(re.sub(r"\(.*?\)|\[.*?\]", "", title))
    for rec in (data or {}).get("recordings", []):
        credit = "".join((c.get("name") or "") + (c.get("joinphrase") or "") for c in rec.get("artist-credit", []))
        if sv.key(re.sub(r"\(.*?\)|\[.*?\]", "", rec.get("title", ""))) != tk:
            continue
        if sv.artist_key(artist) not in sv.artist_key(credit) and sv.artist_key(credit) not in sv.artist_key(artist):
            continue
        for rel in rec.get("releases", []):
            rg = rel.get("release-group") or {}
            if rel.get("status") not in (None, "Official") or rg.get("primary-type") not in ("Album", "EP"):
                continue
            if BAD_SECONDARY & set(rg.get("secondary-types") or []):
                continue
            media = rel.get("media") or [{}]
            m = media[0]
            trk = (m.get("track") or [{}])[0].get("number") or ""
            place = int(trk) if str(trk).isdigit() else int(m.get("track-offset", -1)) + 1
            if place < 1:
                continue
            out.append({"album": rel.get("title", ""), "year": (rel.get("date") or "")[:4], "disc": int(m.get("position") or 1),
                        "track": place, "discs": len(media), "primary": rg.get("primary-type"), "rid": rel.get("id", "")})
    return out


def choose(found, votes, existing):
    """The release for one song: the album most of the artist's songs share, one already in the
    library first, a real album before an EP, the earliest."""
    def score(r):
        k = sv.album_key(r["album"])
        return (votes[k] + (2 if k in existing else 0), r["primary"] == "Album", -(int(r["year"]) if r["year"].isdigit() else 9999))
    return max(found, key=score) if found else None


def single_like(r):
    """A song filed as its own album: the album tag is the song's title (or "Title - Single")."""
    strip = lambda t: re.sub(r"(?i)\s*-\s*(?:single|ep)$", "", t or "")
    return bool(r["album"]) and sv.key(strip(r["album"])) == sv.key(strip(r["title"]))


def cmd_lookup(a):
    rows = sv.scan(a.root)
    for r in rows:
        r["albumdir"], r["discdir"] = sv.album_dir(r["dir"])
    only = {n.strip().casefold() for n in (a.only or "").split(";") if n.strip()}
    folders = collections.defaultdict(list)
    for r in rows:
        folders[r["albumdir"]].append(r)
    existing = collections.defaultdict(set)
    for ad, rs in folders.items():
        real = len(rs) >= 2 and not all(single_like(r) for r in rs)
        if real and os.sep in ad:
            existing[ad.split(os.sep)[0].casefold()].add(sv.album_key(rs[0]["album"] or os.path.basename(ad)))
    cands = []
    for ad, rs in folders.items():
        if not ad or ad.split(os.sep)[0].casefold() not in only and only:
            continue
        for r in rs:
            odd = single_like(r) or r["file"].lower().endswith(".mp3") or r["track"] >= 14 or r["year"] in ("", "0000")
            top_no = max(x["track"] for x in rs)
            playlist_pos = top_no >= 30 and top_no > 2 * len(rs)  # track numbers copied from a streaming playlist
            if (len(rs) <= 3 or playlist_pos) and (odd or playlist_pos) and r["title"] and (r["albumartist"] or r["artist"]):
                cands.append(r)
    os.makedirs(a.out, exist_ok=True)
    cpath = os.path.join(a.out, "lookup-cache.json")
    cache = json.load(open(cpath)) if os.path.isfile(cpath) else {}
    print("Looking up %d songs (about %d minutes)" % (len(cands), len(cands) * 1.2 // 60 + 1), file=sys.stderr)
    found = {}
    for i, r in enumerate(cands):
        artist = (r["albumartist"] or r["artist"]).split(";")[0]
        k = "%s|%s" % (artist, r["title"])
        if k not in cache:
            data = mb_search(artist, r["title"])
            if data is None:
                continue
            cache[k] = releases_of(data, artist, r["title"])
            time.sleep(1.1)
            if i % 25 == 0:
                json.dump(cache, open(cpath, "w"))
        found[r["rel"]] = (artist, cache[k])
    json.dump(cache, open(cpath, "w"))
    votes = collections.defaultdict(collections.Counter)
    for rel, (artist, rels) in found.items():
        for k in {sv.album_key(x["album"]) for x in rels}:
            votes[artist.casefold()][k] += 1
    actions, review, nomatch = [], [], 0
    for r in cands:
        if r["rel"] not in found:
            continue
        artist, rels = found[r["rel"]]
        best = choose(rels, votes[artist.casefold()], existing[artist.casefold()])
        if not best:
            nomatch += 1  # a real single, or MusicBrainz doesn't know it: leave it be
            continue
        k = sv.album_key(best["album"])
        sure = votes[artist.casefold()][k] >= 2 or k in existing[artist.casefold()]
        num = ("%d-%02d" % (best["disc"], best["track"])) if best["discs"] > 1 else "%02d" % best["track"]
        year = " (%s)" % best["year"] if best["year"] else ""
        top = r["rel"].split(os.sep)[0]
        dest = os.path.join(top, UNSAFE.sub("_", best["album"]) + year, "%s %s%s" % (num, UNSAFE.sub("_", r["title"]), os.path.splitext(r["file"])[1]))
        if dest == r["rel"] or (k == sv.album_key(r["album"]) and len(folders[r["albumdir"]]) >= 2 and best["track"] == r["track"]):
            continue
        line = "%s  -> %s #%d (%s)   [%s]" % (r["rel"], best["album"], best["track"], best["year"], "sure" if sure else "maybe")
        if not sure:
            review.append("MAYBE  " + line)
            continue
        sets = {"album": best["album"], "tracknumber": str(best["track"]), "discnumber": str(best["disc"])}
        if best["year"]:
            sets["date"] = best["year"]
        actions.append({"kind": "lookup", "path": r["rel"], "set": sets, "move_to": dest, "why": line})
    for i, x in enumerate(actions):
        x["id"] = i
    # information only: a one-song copy of a song that is already on a bigger album, and albums that
    # are really a streaming playlist (track numbers far past the songs you have)
    onbig = collections.defaultdict(list)
    for ad, rs in folders.items():
        if len(rs) >= 4:
            for x in rs:
                onbig[(x["rel"].split(os.sep)[0].casefold(), sv.key(re.sub(r"\(.*?\)", "", x["title"])))].append(x)
    info = []
    for ad, rs in sorted(folders.items()):
        for r in rs:
            if len(rs) <= 2:
                twin = next((x for x in onbig.get((r["rel"].split(os.sep)[0].casefold(), sv.key(re.sub(r"\(.*?\)", "", r["title"]))), []) if abs(x["secs"] - r["secs"]) <= 3), None)
                if twin and twin["albumdir"] != ad:
                    info.append("STRAY COPY  %s  (also on %s)" % (r["rel"], twin["albumdir"]))
        if len(rs) >= 3 and os.sep in ad and max(x["track"] for x in rs) >= 40 and len(rs) < 0.5 * max(x["track"] for x in rs):
            info.append("PLAYLIST AS ALBUM  %s  (%d songs, track numbers up to %d)" % (ad, len(rs), max(x["track"] for x in rs)))
    with open(os.path.join(a.out, "plan.json"), "w", encoding="utf-8") as f:
        json.dump({"root": a.root, "actions": actions}, f, ensure_ascii=False, indent=1)
    with open(os.path.join(a.out, "plan.txt"), "w", encoding="utf-8") as f:
        f.write("== sure (%d), in plan.json\n" % len(actions))
        f.writelines("  %s\n" % x["why"] for x in actions)
        f.write("== needs a look, not in the plan (%d)\n" % len(review))
        f.writelines("  %s\n" % l for l in review)
        f.write("== for your eyes only, nothing changes (%d)\n" % len(info))
        f.writelines("  %s\n" % l for l in info)
    print("%d sure matches, %d to review, %d left as singles. Read %s" % (len(actions), len(review), nomatch, os.path.join(a.out, "plan.txt")))



# ---- names: edition words out of album names ---------------------------------------------------------
# A bracket is edition noise only when it holds an edition word and nothing that makes it a different
# recording or a different person's version.
EDITION_BRACKET = re.compile(
    r"\s*[\(\[]([^()\[\]]*)[\)\]]")
EDITION_KEYWORD = re.compile(
    r"(?i)\b(?:deluxe|remaster(?:ed)?|edition|expanded|bonus|anniversary|special|international|complete|extended|"
    r"super|reissue|re-?release|legacy|platinum|collector'?s?|standard|mono|stereo|"
    r"(?:19|20)\d\d\s+mix|(?:deluxe|expanded|bonus track|international|explicit|clean|itunes|digital|ultimate|japanese)\s+version)\b")
KEEP_BRACKET = re.compile(r"(?i)taylor|live|remix|acoustic|instrumental|demo|karaoke|tribute|piano|unplugged|sessions?|"
                          r"feat|with |from |soundtrack|score|cast|film|motion|picture|original|mtv|\bvs\b")


def clean_name(name):
    """The name without its edition brackets: "Frank (Deluxe Edition)" -> "Frank"; the name itself when
    nothing is edition noise or nothing would be left."""
    def drop(m):
        inner = m.group(1)
        return "" if EDITION_KEYWORD.search(inner) and not KEEP_BRACKET.search(inner) else m.group(0)
    out = name or ""
    for _ in range(3):  # nested brackets: "[(Deluxe Edition) [Remastered]]" empties from the inside out
        new = re.sub(r"\s*[\(\[]\s*[\)\]]", "", EDITION_BRACKET.sub(drop, out))
        if new == out:
            break
        out = new
    out = re.sub(r"\s+", " ", out).strip()
    return out if out and out != name else (name or "")


def cmd_names(a):
    rows = sv.scan(a.root)
    for r in rows:
        r["albumdir"], r["discdir"] = sv.album_dir(r["dir"])
    folders = collections.defaultdict(list)
    for r in rows:
        folders[r["albumdir"]].append(r)
    actions, review = [], []
    # the name each album would have afterwards; a name that two albums of one artist would share is left alone
    would = collections.defaultdict(collections.Counter)
    for ad, rs in folders.items():
        p = ad.split(os.sep)
        if len(p) >= 2:
            t = collections.Counter(r["album"] for r in rs if r["album"]).most_common(1)
            would[os.sep.join(p[:-1])][clean_name(t[0][0] if t else p[-1]).casefold()] += 1
    names_taken = collections.defaultdict(set, {k: {n for n, c in v.items() if c > 1} for k, v in would.items()})
    for ad, rs in sorted(folders.items()):
        parts = ad.split(os.sep)
        if len(parts) < 2:
            continue
        old_tag = collections.Counter(r["album"] for r in rs if r["album"]).most_common(1)
        tag_new = clean_name(old_tag[0][0]) if old_tag else ""
        folder_new = clean_name(parts[-1])
        tag_change = bool(old_tag) and tag_new != old_tag[0][0]
        folder_change = folder_new != parts[-1]
        if not (tag_change or folder_change):
            continue
        target = os.sep.join(parts[:-1] + [folder_new])
        final = (tag_new if tag_change else (old_tag[0][0] if old_tag else parts[-1])).casefold()
        # two different albums of one artist must not end up with the same name
        if final in names_taken[os.sep.join(parts[:-1])] and (tag_change or folder_change):
            review.append("%s -> %s  (another album of theirs would have the same name: left as it is)" % (ad, tag_new or folder_new))
            continue
        if folder_change and os.path.isdir(os.path.join(a.root, target)):
            review.append("%s -> %s  (that folder already exists: merge it with the edition step first)" % (ad, folder_new))
            folder_change = False
        why = "%s: %s -> %s" % (os.sep.join(parts[:-1]), old_tag[0][0] if old_tag else parts[-1], tag_new or folder_new)
        for r in rs:
            act = {"kind": "name", "path": r["rel"], "why": why}
            if tag_change and r["album"] == old_tag[0][0]:
                act["set"] = {"album": tag_new}
            if folder_change:
                act["move_to"] = os.path.join(target, os.path.relpath(r["rel"], ad))
            if act.get("set") or act.get("move_to"):
                actions.append(act)
        if folder_change:  # the cover, lyrics and anything else that lives beside the songs goes too
            base = os.path.join(a.root, ad)
            for dp, _, fns in os.walk(base):
                for fn in fns:
                    if os.path.splitext(fn)[1].lower() not in sv.AUDIO and not fn.startswith("."):
                        rel = os.path.relpath(os.path.join(dp, fn), a.root)
                        actions.append({"kind": "name", "path": rel, "why": why, "move_to": os.path.join(target, os.path.relpath(rel, ad))})
    for i, x in enumerate(actions):
        x["id"] = i
    os.makedirs(a.out, exist_ok=True)
    with open(os.path.join(a.out, "plan.json"), "w", encoding="utf-8") as fh:
        json.dump({"root": a.root, "actions": actions}, fh, ensure_ascii=False, indent=1)
    with open(os.path.join(a.out, "plan.txt"), "w", encoding="utf-8") as fh:
        seen = []
        for x in actions:
            if x["why"] not in seen:
                seen.append(x["why"])
        fh.write("== album names cleaned (%d albums, %d file changes)\n" % (len(seen), len(actions)))
        fh.writelines("  %s\n" % w for w in seen)
        fh.write("== left alone, needs a human (%d)\n" % len(review))
        fh.writelines("  %s\n" % l for l in review)
    print("%d albums renamed (%d file changes), %d left for you. Read %s" % (len(seen), len(actions), len(review), os.path.join(a.out, "plan.txt")))



# ---- titles: version text out of song titles ----------------------------------------------------------
# "Break Away (original 1969 single mix)" -> "Break Away". Only remaster / single / album / mono / stereo
# / explicit / clean wording goes; anything that is a different recording (live, remix, acoustic, demo,
# radio edit, extended, instrumental, feat., "original version", "2012 version") stays.
TITLE_NOISE = re.compile(
    r"(?i)\b(?:remaster(?:ed)?|(?:single|album|mono|stereo|explicit|clean|lp)\s+(?:mix|version|edit|recording)|"
    r"(?:mono|stereo)|(?:19|20)\d\d\s+(?:mix|stereo|mono)|bonus track)\b")
TITLE_KEEP = re.compile(
    r"(?i)live|remix|acoustic|instrumental|demo|karaoke|radio|extended|edit\b|feat|ft\.|with |from |reprise|cover|piano|"
    r"unplugged|sessions?|a cappella|\bvs\b|dub|club|orchestral|version \d|\bpart\b|medley|rehearsal|alternate|alt\.|take \d|outtake")
TITLE_DASH = re.compile(
    r"(?i)\s+-\s+(?:(?:19|20)\d\d\s*-\s*)?(?:remaster(?:ed)?(?:\s+(?:19|20)\d\d)?|(?:19|20)\d\d\s+remaster(?:ed)?|"
    r"(?:mono|stereo|single|album)\s+(?:version|mix))\s*$")


def clean_title(title):
    def drop(m):
        inner = m.group(1)
        return "" if TITLE_NOISE.search(inner) and not TITLE_KEEP.search(inner) else m.group(0)
    out = TITLE_DASH.sub("", title or "")
    out = EDITION_BRACKET.sub(drop, out)
    out = re.sub(r"\s+", " ", out).strip()
    return out if out and out != title else (title or "")


def cmd_titles(a):
    rows = sv.scan(a.root)
    for r in rows:
        r["albumdir"], r["discdir"] = sv.album_dir(r["dir"])
    folders = collections.defaultdict(list)
    for r in rows:
        folders[r["albumdir"]].append(r)
    actions, review = [], []
    for ad, rs in sorted(folders.items()):
        titles = collections.Counter(r["title"].casefold() for r in rs if r["title"])
        new_titles = collections.Counter(clean_title(r["title"]).casefold() for r in rs if r["title"])
        for r in sorted(rs, key=lambda x: (x["disc"], x["track"], x["rel"])):
            new = clean_title(r["title"])
            if not r["title"] or new == r["title"]:
                continue
            label = "%s: %s -> %s" % (ad, r["title"], new)
            if new_titles[new.casefold()] > 1 and titles[new.casefold()] == 0:  # two songs would become one name
                review.append(label + "  (another song here would have the same title: left as it is)")
                continue
            actions.append({"kind": "title", "path": r["rel"], "why": label, "set": {"title": new}})
    for i, x in enumerate(actions):
        x["id"] = i
    os.makedirs(a.out, exist_ok=True)
    with open(os.path.join(a.out, "plan.json"), "w", encoding="utf-8") as fh:
        json.dump({"root": a.root, "actions": actions}, fh, ensure_ascii=False, indent=1)
    with open(os.path.join(a.out, "plan.txt"), "w", encoding="utf-8") as fh:
        fh.write("== song titles cleaned (%d songs)\n" % len(actions))
        fh.writelines("  %s\n" % x["why"] for x in actions)
        fh.write("== left alone, needs a human (%d)\n" % len(review))
        fh.writelines("  %s\n" % l for l in review)
    print("%d song titles cleaned, %d left for you. Read %s" % (len(actions), len(review), os.path.join(a.out, "plan.txt")))


# ---- merge: folders you name become one album ----------------------------------------------------------
# groups.txt, one album per line: the folder that stays, then the folders that move into it, separated by " ; "
#   Juice WRLD/Fighting Demons ; Juice WRLD/Fighting Demons (Extended Edition)
def cmd_merge(a):
    groups_file = a.groups or os.path.join(HOME_OUT, "merge", "groups.txt")
    if not os.path.isfile(groups_file):
        sys.exit("Write the albums to merge into %s, one line each: keep ; move ; move" % groups_file)
    rows = sv.scan(a.root)
    for r in rows:
        r["albumdir"], r["discdir"] = sv.album_dir(r["dir"])
    folders = collections.defaultdict(list)
    for r in rows:
        folders[r["albumdir"]].append(r)
    actions, review = [], []
    by_name = collections.defaultdict(list)  # "Artist/Album" without the "(year)" the folder may end with
    for ad in folders:
        by_name[re.sub(r"\s*\((?:19|20)\d\d\)$", "", ad)].append(ad)
    for line in open(groups_file, encoding="utf-8"):
        names = [n.strip().strip("/") for n in line.split(" ; ") if n.strip()]
        if len(names) < 2 or line.lstrip().startswith("#"):
            continue
        names = [n if n in folders else (by_name[n][0] if len(by_name.get(n, [])) == 1 else n) for n in names]
        missing = [n for n in names if n not in folders]
        if missing:
            near = sorted(f for f in folders if any(os.path.dirname(m) == os.path.dirname(f) and
                          sv.album_key(os.path.basename(m)) == sv.album_key(os.path.basename(f)) for m in missing))
            review.append("%s  (no such folder: %s; folders like it: %s)" % (line.strip(), "; ".join(missing), "; ".join(near) or "none"))
            continue
        keep, others = names[0], names[1:]
        keep_rows = folders[keep]
        keep_name = collections.Counter(r["album"] for r in keep_rows if r["album"]).most_common(1)
        title = clean_name(keep_name[0][0] if keep_name else keep.split(os.sep)[-1])
        dates = collections.Counter(r["fulldate"] or r["year"] for r in keep_rows if (r["fulldate"] or r["year"]) and not (r["fulldate"] or r["year"]).startswith("0000"))
        want = dates.most_common(1)[0][0] if dates else ""
        taken = {(r["disc"] or 1, r["track"]): r for r in keep_rows}
        mine = list(keep_rows)
        moves, clash, discs = [], None, {}  # discs: a song's new disc number when its folder goes on as a bonus disc

        def plain(t):  # "Heatin Up (feat. Gunna)" and "Heatin Up feat. Gunna" are one song
            return sv.key(re.sub(r"[\(\[]?\s*(?:feat|ft)\.?\s.*$", "", re.sub(r"\((?!\s*(?:feat|ft)).*?\)", "", t), flags=re.I))

        def same_song(r, slot):
            # the same title (or, in the same track slot, nearly the same title) and nearly the same length;
            # never another song from the folder it is moving out of
            return next((x for x in mine if x["albumdir"] != r["albumdir"] and abs(x["secs"] - r["secs"]) <= 10 and
                         (plain(x["title"]) == plain(r["title"]) or
                          (slot == (x["disc"] or 1, x["track"]) and r["track"] and
                           difflib.SequenceMatcher(None, sv.key(x["title"]), sv.key(r["title"])).ratio() >= 0.6))), None)

        for o in others:
            songs = folders[o]
            dups = {id(r): same_song(r, (r["disc"] or 1, r["track"])) for r in songs}
            fresh = [r for r in songs if not dups[id(r)]]
            clashing = any(r["track"] and (r["disc"] or 1, r["track"]) in taken for r in fresh)
            offset = max([d for d, _ in taken] or [1]) if clashing else 0  # different songs on the same numbers: a bonus disc
            placed, bad = {}, None
            for r in fresh:
                slot = ((r["disc"] or 1) + offset, r["track"])
                if r["track"] and slot in taken:  # songs of this one folder sharing a number already live together
                    bad = "%s and %s both have track %s" % (r["title"], taken[slot]["title"], r["track"])
                    break
                placed[slot] = r
            if bad:
                clash = bad
                break
            for r in songs:
                if dups[id(r)]:
                    moves.append((r, "duplicate", dups[id(r)]))
                else:
                    moves.append((r, "move", None))
                    mine.append(r)
                    if offset:
                        discs[id(r)] = (r["disc"] or 1) + offset
            taken.update(placed)
        if clash:
            review.append("%s  (different songs share a track number: %s)" % (line.strip(), clash))
            continue
        why = "%s: %s" % (keep, " + ".join(names[1:]))
        for r in keep_rows + [m[0] for m in moves if m[1] == "move"]:
            ch = {}
            if r["album"] != title:
                ch["album"] = title
            if want and (r["fulldate"] or r["year"]) != want:
                ch["date"] = want
            if want and r["rel"].lower().endswith(".mp3") and get_release(r["path"]) != [want]:
                ch["releasedate"] = want
            move = next((m for m in moves if m[0] is r), None)
            if id(r) in discs:
                ch["discnumber"] = str(discs[id(r)])
            act = {"kind": "edition", "path": r["rel"], "why": why + ("  (bonus disc: track numbers overlap)" if id(r) in discs else "")}
            if ch:
                act["set"] = ch
            if move:
                act["move_to"] = os.path.join(keep, r["file"])
            if act.get("set") or act.get("move_to"):
                actions.append(act)
        for r, how, same in moves:
            if how == "duplicate":
                actions.append({"kind": "duplicate", "path": r["rel"], "move_to": os.path.join(QUARANTINE, r["rel"]),
                                "why": "%s: same song as %s" % (why, same["rel"])})
    for i, x in enumerate(actions):
        x["id"] = i
    os.makedirs(a.out, exist_ok=True)
    with open(os.path.join(a.out, "plan.json"), "w", encoding="utf-8") as fh:
        json.dump({"root": a.root, "actions": actions}, fh, ensure_ascii=False, indent=1)
    with open(os.path.join(a.out, "plan.txt"), "w", encoding="utf-8") as fh:
        seen = []
        for x in actions:
            if x["why"] not in seen:
                seen.append(x["why"])
        fh.write("== albums merged (%d)\n" % len({x["why"].split(": same song")[0] for x in actions}))
        fh.writelines("  %s\n" % w for w in seen)
        fh.write("== left alone, needs a human (%d)\n" % len(review))
        fh.writelines("  %s\n" % l for l in review)
    print("%d changes, %d groups left for you. Read %s" % (len(actions), len(review), os.path.join(a.out, "plan.txt")))


# ---- covers: which picture each song carries, and the one the album should show --------------------------
import hashlib

COVER_NAMES = ("cover", "folder", "front", "albumart", "album")


def embedded_art(path):
    """The picture inside a song (bytes), or None."""
    import mutagen
    try:
        f = mutagen.File(path)
    except Exception:
        return None
    if f is None:
        return None
    tags = f.tags
    if tags is not None and hasattr(tags, "getall"):  # ID3
        pics = tags.getall("APIC")
        return pics[0].data if pics else None
    if tags is not None and "covr" in tags and tags["covr"]:  # MP4
        return bytes(tags["covr"][0])
    pics = getattr(f, "pictures", None)  # FLAC
    return pics[0].data if pics else None


def folder_cover(d):
    for fn in sorted(os.listdir(d)) if os.path.isdir(d) else []:
        stem, ext = os.path.splitext(fn)
        if stem.lower() in COVER_NAMES and ext.lower() in (".jpg", ".jpeg", ".png"):
            return fn
    return None


def image_ext(data):
    return ".png" if data[:4] == b"\x89PNG" else ".jpg"


def cmd_covers(a):
    """Report: albums whose songs carry different pictures, and the pictures themselves to look at."""
    rows = sv.scan(a.root)
    only = {n.strip().casefold() for n in (a.only or "").split(";") if n.strip()}
    folders = collections.defaultdict(list)
    for r in rows:
        ad = os.path.dirname(r["rel"])
        if ad and (not only or ad.split(os.sep)[0].casefold() in only):
            folders[ad].append(r)
    os.makedirs(a.out, exist_ok=True)
    lines, shown = [], 0
    for ad, rs in sorted(folders.items()):
        by = collections.defaultdict(list)
        for r in rs:
            data = embedded_art(r["path"])
            by[hashlib.sha1(data).hexdigest()[:8] if data else "none"].append((r, data))
        cover = folder_cover(os.path.join(a.root, ad))
        if len(by) <= 1 and (cover or "none" not in by):
            continue
        lines.append("%s%s" % (ad, "   [folder picture: %s]" % cover if cover else "   [no folder picture]"))
        for h, items in sorted(by.items(), key=lambda kv: -len(kv[1])):
            shown += 1
            name = "%03d-%s%s" % (shown, h, image_ext(items[0][1]) if items[0][1] else "")
            if items[0][1]:
                open(os.path.join(a.out, name), "wb").write(items[0][1])
            lines.append("    %s  %d song(s): %s" % (name if items[0][1] else "(no picture)", len(items), ", ".join(os.path.basename(r["rel"]) for r, _ in items[:3])))
    with open(os.path.join(a.out, "covers.txt"), "w", encoding="utf-8") as fh:
        fh.write("\n".join(lines) + "\n")
    print("\n".join(lines[:60]) or "Every album's songs carry the same picture.")
    print("\nPictures to look at are in %s. Set one with: library_fix.py cover ROOT --folder \"Artist/Album\" --from \"path/to/song\"" % os.path.abspath(a.out))


def cmd_cover(a):
    """Put the picture from one song into the album's folder as cover.jpg: what Navidrome prefers."""
    src = os.path.join(a.root, a.from_song)
    dest_dir = os.path.join(a.root, a.folder)
    data = embedded_art(src)
    if not data:
        sys.exit("That song has no picture inside it.")
    for fn in os.listdir(dest_dir):
        if os.path.splitext(fn)[0].lower() in COVER_NAMES and os.path.splitext(fn)[1].lower() in (".jpg", ".jpeg", ".png"):
            os.replace(os.path.join(dest_dir, fn), os.path.join(dest_dir, fn + ".old"))  # kept, not deleted
    out = os.path.join(dest_dir, "cover" + image_ext(data))
    open(out, "wb").write(data)
    print("Wrote %s. Rescan Navidrome, and refresh the app." % out)



# ---- art: the official front cover from the Cover Art Archive, written as the album's folder picture ----
def mb_release_search(artist, album):
    q = 'release:"%s" AND artist:"%s"' % (album.replace('"', ""), artist.replace('"', ""))
    url = "https://musicbrainz.org/ws/2/release?query=%s&fmt=json&limit=10" % urllib.parse.quote(q)
    for attempt in range(3):
        try:
            with urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": MB_AGENT}), timeout=30) as r:
                return json.load(r)
        except Exception as e:
            if attempt == 2:
                print("  search failed for %s - %s: %s" % (artist, album, e), file=sys.stderr)
                return None
            time.sleep(3 * (attempt + 1))


def fetch_front(kind, mbid):
    """The front cover (500 px) the Cover Art Archive holds for a release or release group, or None."""
    url = "https://coverartarchive.org/%s/%s/front-500" % (kind, mbid)
    try:
        with urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": MB_AGENT}), timeout=45) as r:
            data = r.read(8 * 1024 * 1024)
    except Exception:
        return None
    return data if data[:3] == b"\xff\xd8\xff" or data[:4] == b"\x89PNG" else None


def pick_releases(data, artist, album):
    """Releases of this album by this artist, best first: official, with a date, the earliest."""
    want = sv.album_key(clean_name(album)) or sv.album_key(album)
    out = []
    for rel in (data or {}).get("releases", []):
        if sv.album_key(clean_name(rel.get("title", ""))) != want:
            continue
        credit = "".join((c.get("name") or "") + (c.get("joinphrase") or "") for c in rel.get("artist-credit", []))
        if sv.artist_key(artist) not in sv.artist_key(credit) and sv.artist_key(credit) not in sv.artist_key(artist):
            continue
        out.append((rel.get("status") != "Official", not rel.get("date"), rel.get("date") or "9999", rel))
    return [x[3] for x in sorted(out, key=lambda t: t[:3])]


def cmd_art(a):
    rows = sv.scan(a.root)
    only = {n.strip().casefold() for n in (a.only or "").split(";") if n.strip()}
    folders = collections.defaultdict(list)
    for r in rows:
        ad = os.path.dirname(r["rel"])
        if ad and os.sep in ad and (not only or ad.split(os.sep)[0].casefold() in only):
            folders[ad].append(r)
    os.makedirs(a.out, exist_ok=True)
    cpath = os.path.join(a.out, "art-cache.json")
    cache = json.load(open(cpath)) if os.path.isfile(cpath) else {}
    actions, notes, n = [], [], 0
    todo = []
    for ad, rs in sorted(folders.items()):
        arts = {hashlib.sha1(d).hexdigest() if d else None for d in (embedded_art(r["path"]) for r in rs)}
        has_cover = folder_cover(os.path.join(a.root, ad))
        if a.all or (not has_cover and (len(arts) > 1 or arts == {None})):
            todo.append((ad, rs))
    print("Finding covers for %d albums (about %d minutes)" % (len(todo), len(todo) * 3 // 60 + 1), file=sys.stderr)
    for ad, rs in todo:
        artist = (rs[0]["albumartist"] or rs[0]["artist"]).split(";")[0]
        album = collections.Counter(r["album"] for r in rs if r["album"]).most_common(1)[0][0] if any(r["album"] for r in rs) else os.path.basename(ad)
        key = "%s|%s" % (artist, album)
        if key not in cache:
            data = mb_release_search(artist, album)
            time.sleep(1.1)
            if data is None:
                continue
            found = None
            for rel in pick_releases(data, artist, album)[:3]:
                for kind, mbid in (("release", rel.get("id")), ("release-group", (rel.get("release-group") or {}).get("id"))):
                    img = fetch_front(kind, mbid) if mbid else None
                    if img:
                        n += 1
                        fn = "%03d %s.%s" % (n, re.sub(r"[\\/:*?\"<>|]", "_", "%s - %s" % (artist, album))[:80], "png" if img[:4] == b"\x89PNG" else "jpg")
                        open(os.path.join(a.out, fn), "wb").write(img)
                        found = {"file": fn, "release": rel.get("title"), "date": rel.get("date", ""), "id": rel.get("id")}
                        break
                if found:
                    break
            cache[key] = found or {}
            json.dump(cache, open(cpath, "w"))
        hit = cache[key]
        if not hit:
            notes.append("NO COVER FOUND  %s" % ad)
            continue
        ext = os.path.splitext(hit["file"])[1]
        actions.append({"kind": "cover", "path": os.path.join(ad, "cover" + ext), "image": hit["file"],
                        "why": "%s  <-  %s (%s)  [%s]" % (ad, hit["release"], hit["date"][:4], hit["file"])})
    for i, x in enumerate(actions):
        x["id"] = i
    with open(os.path.join(a.out, "plan.json"), "w", encoding="utf-8") as fh:
        json.dump({"root": a.root, "actions": actions}, fh, ensure_ascii=False, indent=1)
    with open(os.path.join(a.out, "plan.txt"), "w", encoding="utf-8") as fh:
        fh.write("== covers to write (%d): look at the pictures in this folder first\n" % len(actions))
        fh.writelines("  %s\n" % x["why"] for x in actions)
        fh.write("== not found (%d)\n" % len(notes))
        fh.writelines("  %s\n" % l for l in notes)
    print("%d covers found, %d albums without one. Look at the pictures in %s, then read plan.txt" % (len(actions), len(notes), os.path.abspath(a.out)))



# ---- albums: what Navidrome itself shows, to check the plan against ---------------------------------------
def cmd_albums(a):
    """Export Navidrome's album list (names, artists, song counts, years) and the albums it shows twice.
    The password is read from NAVIDROME_ADMIN_PASSWORD or asked for; it is never printed or saved."""
    import getpass
    import hashlib as hl
    import secrets
    user = a.user or os.environ.get("NAVIDROME_ADMIN_USER") or input("Navidrome user: ")
    pw = os.environ.get("NAVIDROME_ADMIN_PASSWORD") or getpass.getpass("Navidrome password (not shown): ")
    base = a.url.rstrip("/")
    albums, offset = [], 0
    while True:
        salt = secrets.token_hex(6)
        q = urllib.parse.urlencode({"u": user, "t": hl.md5((pw + salt).encode()).hexdigest(), "s": salt, "v": "1.16.1", "c": "library-fix",
                                    "f": "json", "type": "alphabeticalByName", "size": 500, "offset": offset})
        with urllib.request.urlopen("%s/rest/getAlbumList2?%s" % (base, q), timeout=60) as r:
            body = json.load(r).get("subsonic-response", {})
        if body.get("status") != "ok":
            sys.exit("Navidrome said no: %s" % (body.get("error") or {}).get("message", "check the user and password"))
        page = (body.get("albumList2") or {}).get("album", [])
        albums += page
        if len(page) < 500:
            break
        offset += 500
    os.makedirs(a.out, exist_ok=True)
    with open(os.path.join(a.out, "navidrome-albums.tsv"), "w", encoding="utf-8") as fh:
        fh.write("artist\talbum\tsongs\tyear\tgenre\n")
        for x in albums:
            fh.write("\t".join(str(x.get(k, "")).replace("\t", " ") for k in ("artist", "name", "songCount", "year", "genre")) + "\n")
    by = collections.defaultdict(list)
    for x in albums:
        by[(sv.artist_key(x.get("artist", "")), sv.album_key(x.get("name", "")))].append(x)
    dup = [v for v in by.values() if len(v) > 1]

    def get_album(album_id):
        salt = secrets.token_hex(6)
        q = urllib.parse.urlencode({"u": user, "t": hl.md5((pw + salt).encode()).hexdigest(), "s": salt, "v": "1.16.1",
                                    "c": "library-fix", "f": "json", "id": album_id})
        with urllib.request.urlopen("%s/rest/getAlbum?%s" % (base, q), timeout=60) as r:
            return (json.load(r).get("subsonic-response") or {}).get("album") or {}

    # What Navidrome keeps apart: these fields, plus which files sit in each copy.
    FIELDS = ("artist", "musicBrainzId", "version", "year", "originalReleaseDate", "releaseDate", "isCompilation", "genre")
    with open(os.path.join(a.out, "navidrome-duplicates.txt"), "w", encoding="utf-8") as fh:
        for v in sorted(dup, key=lambda v: v[0].get("artist", "")):
            fh.write("%s - %s\n" % (v[0].get("artist"), v[0].get("name")))
            detail = []
            for x in v:
                full = get_album(x.get("id"))
                detail.append(full)
                songs = full.get("song") or []
                fh.write("  copy %s: %s, %s songs\n" % (x.get("id"), x.get("name"), x.get("songCount")))
                for k in FIELDS:
                    val = full.get(k, x.get(k))
                    if k == "releaseDate" or k == "originalReleaseDate":
                        val = "-".join(str(val.get(p)) for p in ("year", "month", "day") if val.get(p)) if isinstance(val, dict) else val
                    fh.write("      %s = %s\n" % (k, val))
                for s in songs:
                    fh.write("      %s  [%s, track %s, disc %s]\n" % (s.get("path"), s.get("suffix"), s.get("track"), s.get("discNumber")))
            fh.write("  differs: %s\n\n" % (", ".join(k for k in FIELDS if len({json.dumps(d.get(k)) for d in detail}) > 1) or "none of the fields above"))
    print("%d albums in Navidrome; %d are shown more than once. Read %s" % (len(albums), len(dup), os.path.join(a.out, "navidrome-duplicates.txt")))


# ---- applying and undoing --------------------------------------------------------------------------
def free_name(path):
    if not os.path.exists(path):
        return path
    base, ext = os.path.splitext(path)
    n = 2
    while os.path.exists("%s (%d)%s" % (base, n, ext)):
        n += 1
    return "%s (%d)%s" % (base, n, ext)


def cmd_apply(a):
    plan = json.load(open(a.plan, encoding="utf-8"))
    root = a.root
    top = lambda x: x["path"].split(os.sep)[0].casefold()
    only = {n.strip().casefold() for n in (a.only or "").split(";") if n.strip()}
    skip = {n.strip().casefold() for n in (a.skip_genre or "").split(";") if n.strip()}
    plan["actions"] = [x for x in plan["actions"]
                       if (not only or top(x) in only) and not (x["kind"] == "genre" and ("all" in skip or top(x) in skip))]
    print("Applying %d planned changes%s" % (len(plan["actions"]), " (only: %s)" % a.only if only else ""))
    jpath = os.path.join(os.path.dirname(os.path.abspath(a.plan)), "journal-%s.jsonl" % time.strftime("%Y%m%d-%H%M%S"))
    done = 0
    where = {}  # where each planned file is now, after an earlier move
    with open(jpath, "a", encoding="utf-8") as j:
        for x in plan["actions"]:
            if x["kind"] == "cover":
                target = os.path.join(root, x["path"])
                entry = {"id": x["id"], "path": x["path"], "kind": "cover", "at": x["path"]}
                try:
                    if os.path.isfile(target):
                        os.replace(target, target + ".old")  # kept, not deleted
                        entry["backup"] = x["path"] + ".old"
                    shutil.copyfile(os.path.join(os.path.dirname(os.path.abspath(a.plan)), x["image"]), target)
                except Exception as e:
                    print("FAILED %s: %s" % (x["path"], e), file=sys.stderr)
                    continue
                j.write(json.dumps(entry, ensure_ascii=False) + "\n")
                j.flush()
                done += 1
                continue
            src = os.path.join(root, where.get(x["path"], x["path"]))
            if not os.path.isfile(src):
                print("skip (gone): " + x["path"], file=sys.stderr)
                continue
            entry = {"id": x["id"], "path": x["path"], "kind": x["kind"], "at": os.path.relpath(src, root)}
            try:
                if x.get("set"):
                    entry["before"] = read_fields(src, x["set"])
                    write_tags(src, x["set"])
                    entry["set"] = x["set"]
                if x.get("move_to"):
                    dest = free_name(os.path.join(root, x["move_to"]))
                    os.makedirs(os.path.dirname(dest), exist_ok=True)
                    shutil.move(src, dest)
                    entry["from"], entry["to"] = os.path.relpath(src, root), os.path.relpath(dest, root)
                    where[x["path"]] = entry["to"]
                    try:
                        os.rmdir(os.path.dirname(src))  # only if it is now empty
                    except OSError:
                        pass
            except Exception as e:
                print("FAILED %s: %s" % (x["path"], e), file=sys.stderr)
                continue
            j.write(json.dumps(entry, ensure_ascii=False) + "\n")
            j.flush()
            done += 1
    print("Applied %d changes. To put them back: fixmusic undo --journal %s" % (done, jpath))
    print("Then run a full scan in Navidrome and pull-to-refresh in Arpeggi. Everything this tool wrote is in %s" % HOME_OUT)


def cmd_undo(a):
    entries = [json.loads(l) for l in open(a.journal, encoding="utf-8") if l.strip()]
    for e in reversed(entries):
        if e.get("kind") == "cover":
            target = os.path.join(a.root, e["at"])
            if os.path.isfile(target):
                os.remove(target)
            if e.get("backup") and os.path.isfile(os.path.join(a.root, e["backup"])):
                os.replace(os.path.join(a.root, e["backup"]), target)
            continue
        cur = os.path.join(a.root, e.get("to") or e.get("at") or e["path"])
        if e.get("to") and os.path.isfile(cur):
            os.makedirs(os.path.dirname(os.path.join(a.root, e["from"])), exist_ok=True)
            shutil.move(cur, os.path.join(a.root, e["from"]))
            cur = os.path.join(a.root, e["from"])
        if e.get("before") and os.path.isfile(cur):
            import mutagen
            f = mutagen.File(cur, easy=True)
            for k, v in e["before"].items():
                if k in RAW_FIELDS:
                    continue
                if v:
                    f[k] = v
                elif k in f:
                    del f[k]
            f.save()
            for k in RAW_FIELDS:  # after the save: these reopen the file
                if k in e["before"]:
                    (set_release if k == "releasedate" else set_compilation)(cur, e["before"][k])
    print("Undid %d changes." % len(entries))


HOME_OUT = os.path.join(os.path.expanduser("~"), "MusicFix")  # everything this tool writes lands here
DEFAULT_LIBRARY = os.environ.get("MUSIC_LIBRARY") or "/Volumes/Hobbies/music"
PLAN_KINDS = ("plan", "lookup", "names", "titles", "merge", "art")


SKIP_FRAMES = re.compile(r"(?i)^(APIC|covr|USLT|\xa9lyr|GEOB|PRIV|COMM|SYLT|PCNT|POPM|WXXX|TXXX:(?:ENCODER|ENCODING|SOFTWARE))")


def dump_tags(path):
    """Every tag that could make Navidrome see a different album, as {name: short text}."""
    import mutagen
    out = {}
    try:
        f = mutagen.File(path)
    except Exception as e:
        return {"(unreadable)": str(e)[:60]}
    if f is None or not f.tags:
        return out
    for k, v in f.tags.items():
        if SKIP_FRAMES.match(str(k)):
            continue
        v = getattr(v, "text", v)
        if not isinstance(v, (list, tuple)):
            v = [v]
        parts = []
        for x in v:
            x = x.decode("utf-8", "ignore") if isinstance(x, bytes) else str(x)
            parts.append(x[:80])
        out[str(k)] = " | ".join(parts)
    return out


def cmd_inspect(a):
    """Show every tag of an artist's songs, and which tags differ inside each album folder."""
    names = [n.strip() for n in (a.only or "").split(";") if n.strip()]
    if not names:
        sys.exit('inspect needs --only "Artist" (or "Artist;Artist")')
    os.makedirs(a.out, exist_ok=True)
    for name in names:
        top = os.path.join(a.root, name)
        if not os.path.isdir(top):
            print("No folder %s" % top)
            continue
        folders = collections.defaultdict(list)
        for dp, dns, fns in os.walk(top):
            dns[:] = sorted(d for d in dns if not d.startswith("."))
            for fn in sorted(fns):
                if os.path.splitext(fn)[1].lower() in sv.AUDIO and not fn.startswith("."):
                    folders[os.path.relpath(dp, a.root)].append(fn)
        out = os.path.join(a.out, re.sub(r"[^\w.-]+", "_", name) + ".txt")
        with open(out, "w", encoding="utf-8") as fh:
            for fd, fns in sorted(folders.items()):
                fh.write("\n=== %s  (%d songs)\n" % (fd, len(fns)))
                tags = {fn: dump_tags(os.path.join(a.root, fd, fn)) for fn in fns}
                keys = sorted({k for t in tags.values() for k in t})
                fh.write("-- tags that differ between songs of this folder:\n")
                diff = 0
                for k in keys:
                    vals = collections.Counter(t.get(k, "(none)") for t in tags.values())
                    if len(vals) > 1 and not re.match(r"(?i)(TRCK|trkn|TIT2|\xa9nam|TPOS|disk|TLEN|TXXX:(?:ISRC|BARCODE)|TSRC|TSOT|TSOP)", k):
                        diff += 1
                        fh.write("   %s: %s\n" % (k, "; ".join("%s x%d" % (v, n) for v, n in vals.most_common())))
                if not diff:
                    fh.write("   (none)\n")
                fh.write("-- first song, all tags: %s\n" % fns[0])
                for k, v in sorted(tags[fns[0]].items()):
                    fh.write("   %s = %s\n" % (k, v))
                fh.write("-- files: %s\n" % ", ".join("%s(%s)" % (fn, os.path.splitext(fn)[1][1:]) for fn in fns))
        print("Wrote %s" % out)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("action", choices=["plan", "lookup", "names", "titles", "merge", "covers", "cover", "art", "albums", "inspect", "apply", "undo"])
    ap.add_argument("root", nargs="?", default=DEFAULT_LIBRARY, help="the music folder (default: %s)" % DEFAULT_LIBRARY)
    ap.add_argument("--out", help="where reports go (default: ~/MusicFix/<command>)")
    ap.add_argument("--plan")
    ap.add_argument("--journal")
    ap.add_argument("--groups", help="merge: the file listing the albums to merge (default ~/MusicFix/merge/groups.txt)")
    ap.add_argument("--url", default="http://localhost:4533", help="albums: where Navidrome is")
    ap.add_argument("--user", help="albums: the Navidrome user")
    ap.add_argument("--all", action="store_true", help="art: also albums that already have a folder picture")
    ap.add_argument("--folder", help="cover: the album folder, relative to the library")
    ap.add_argument("--from", dest="from_song", help="cover: the song, relative to the library, whose picture the album should show")
    ap.add_argument("--only", help='apply only to these artist folders, e.g. "Bruno Mars;Drake"')
    ap.add_argument("--skip-genre", help='leave these artists\' genres alone, e.g. "Usher;Becky G"; "all" leaves every genre alone')
    a = ap.parse_args()
    if not a.out:
        a.out = os.path.join(HOME_OUT, a.action)
    if a.plan in PLAN_KINDS:  # "apply --plan names" means ~/MusicFix/names/plan.json
        a.plan = os.path.join(HOME_OUT, a.plan, "plan.json")
    if a.action != "albums" and not os.path.isdir(a.root):
        sys.exit("Not a folder: " + a.root)
    if a.action == "plan":
        cmd_plan(a)
    elif a.action == "lookup":
        cmd_lookup(a)
    elif a.action == "names":
        cmd_names(a)
    elif a.action == "titles":
        cmd_titles(a)
    elif a.action == "merge":
        cmd_merge(a)
    elif a.action == "covers":
        cmd_covers(a)
    elif a.action == "art":
        cmd_art(a)
    elif a.action == "albums":
        cmd_albums(a)
    elif a.action == "inspect":
        cmd_inspect(a)
    elif a.action == "cover":
        if not (a.folder and a.from_song):
            sys.exit('cover needs --folder "Artist/Album" and --from "Artist/Album/song file"')
        cmd_cover(a)
    elif a.action == "apply":
        if not a.plan:
            sys.exit("apply needs --plan fix-plan/plan.json")
        cmd_apply(a)
    else:
        if not a.journal:
            sys.exit("undo needs --journal <file>")
        cmd_undo(a)


if __name__ == "__main__":
    main()
