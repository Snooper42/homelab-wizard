"""Planning the cleaned library: where each song goes, and copying or tagging one file.
"""

import re
import shutil
import subprocess
from collections import Counter, defaultdict
from pathlib import Path

from music_tags import akey, album_key, DISC_DIR_RE, DISC_SUFFIX_RE, EDITION_WORDS, folder_year, generic_dir, GENRES, HOLIDAY_RE, IMAGE_NAMES, map_genre, most_common, parse_folder_name, primary_artist, raw_delete, RAW_GROUP_KEYS, SOFT_RE, strip_feat, track_number_prefix, VA


# ============================================================== planning
def build_plan(source, tracks):
    known = set()
    for t in tracks:
        for a in (t["albumartist"], t["artist"]):
            s = strip_feat(a)
            if s and len(SOFT_RE.split(s)) == 1:
                known.add(akey(s))
    for i, t in enumerate(tracks):
        t["i"] = i
        t["edits"] = {}

    def root_of(t):
        d = Path(t["src"]).parent
        return d.parent if DISC_DIR_RE.match(d.name) and d != source else d

    by_root = defaultdict(list)
    for t in tracks:
        by_root[root_of(t)].append(t)

    groups, loose = [], []
    stats = Counter()
    for root, ts in sorted(by_root.items(), key=lambda kv: str(kv[0])):
        keyed, empty = defaultdict(list), []
        for t in ts:
            k = album_key(t["album"])
            (keyed[k] if k else empty).append(t)
        # "Album" and "Album (Deluxe Edition)" in one folder -> one album
        # (but never "Greatest Hits" and "Greatest Hits Vol 2")
        for a in sorted(keyed, key=len):
            for b in list(keyed):
                if a in keyed and b != a and b.startswith(a + " "):
                    extra = b[len(a):].split()
                    if all(w in EDITION_WORDS or re.fullmatch(r"\d+(?:st|nd|rd|th)?", w) for w in extra):
                        keyed[a] += keyed.pop(b)
        if not keyed:
            if len(empty) >= 2 and not generic_dir(root, source):
                artist, album = parse_folder_name(root.name)
                if not artist and not generic_dir(root.parent, source):
                    artist = root.parent.name
                yr = folder_year(root.name)
                for t in empty:
                    t["edits"]["album"] = album
                    if yr and not t["year"]:
                        t["year"] = yr
                        t["edits"]["year"] = yr
                groups.append({"root": str(root), "tracks": empty, "hint": artist, "from_folder": True})
                stats["albums named from folder"] += 1
            else:
                loose += empty
        elif len(keyed) == 1 and len(next(iter(keyed.values()))) >= 2:
            only = next(iter(keyed.values()))
            album = most_common([DISC_SUFFIX_RE.sub("", t["album"]) for t in only])[0]
            for t in empty:
                t["edits"]["album"] = album
            groups.append({"root": str(root), "tracks": only + empty, "hint": ""})
        else:
            for k, g in keyed.items():
                groups.append({"root": str(root), "tracks": g, "hint": ""})
            loose += empty

    # ---- album artist for every album (the fix for albums splitting apart)
    for g in groups:
        ts = g["tracks"]
        n = len(ts)
        g["album"] = most_common([DISC_SUFFIX_RE.sub("", t["edits"].get("album", t["album"])) for t in ts])[0] or ""
        g["key"] = album_key(g["album"])
        aa, c = most_common([strip_feat(t["albumartist"]) for t in ts])
        comp_flag = sum(t["comp"] for t in ts) * 2 > n
        if aa and c * 2 >= n:
            g["aa"] = aa
        else:
            prims = [primary_artist(t["artist"], known) for t in ts]
            by_key = defaultdict(list)
            for p in prims:
                if p:
                    by_key[akey(p)].append(p)
            if not by_key:
                g["aa"] = g["hint"] or ""
            else:
                best = max(by_key.values(), key=len)
                if len(best) * 2 >= n or n == 1:
                    g["aa"] = Counter(best).most_common(1)[0][0]
                elif len(by_key) >= 3 or comp_flag:
                    g["aa"] = VA
                else:
                    g["aa"] = Counter(best).most_common(1)[0][0]
        g["comp"] = akey(g["aa"]) == akey(VA) or (comp_flag and akey(g["aa"]) == akey(VA))
        if g["comp"]:
            g["aa"] = VA

    # ---- put albums back together when their tracks sit in different folders
    merged, index = [], {}
    for g in groups:
        k = (akey(g["aa"]), g["key"])
        tgt = index.get(k)
        if tgt is not None and g["key"] and not g["comp"] and tgt["root"] != g["root"]:
            ids_a = {t["mb_albumid"] for t in tgt["tracks"] if t["mb_albumid"]}
            ids_b = {t["mb_albumid"] for t in g["tracks"] if t["mb_albumid"]}
            seen = {(t["disc"], t["track"], akey(t["title"])) for t in tgt["tracks"]}
            dup = any((t["disc"], t["track"], akey(t["title"])) in seen for t in g["tracks"])
            if not dup and not (ids_a and ids_b and not ids_a & ids_b):
                tgt["tracks"] += g["tracks"]
                stats["albums pieced together from different folders"] += 1
                continue
        index.setdefault(k, g)
        merged.append(g)
    groups = merged

    # ---- exact duplicate tracks (same artist, album, title): keep the best copy
    best = {}
    for g in groups:
        for t in g["tracks"]:
            k = (akey(g["aa"]), g["key"], t["disc"], t["track"], akey(t["title"]))
            if not akey(t["title"]):
                continue
            rank = (len(g["tracks"]), Path(t["src"]).suffix.lower() in (".flac", ".alac", ".wav", ".aiff"),
                    t["size"])
            if k not in best or rank > best[k][0]:
                best[k] = (rank, t)
    dupes = []
    for g in groups:
        keep = []
        for t in g["tracks"]:
            k = (akey(g["aa"]), g["key"], t["disc"], t["track"], akey(t["title"]))
            if k in best and best[k][1] is not t:
                dupes.append(t)
            else:
                keep.append(t)
        g["tracks"] = keep
    groups = [g for g in groups if g["tracks"]]
    if dupes:
        stats["duplicate copies set aside"] = len(dupes)

    # ---- make album-level tags identical on every track of an album
    for g in groups:
        ts = g["tracks"]
        n = len(ts)
        changed = Counter()

        def setf(t, field, value):
            cur = t["edits"].get(field, t.get(field))
            if (cur or None) != (value or None):
                t["edits"][field] = value
                changed[field] += 1

        for t in ts:
            setf(t, "album", g["album"])
            setf(t, "albumartist", g["aa"])
            setf(t, "comp", g["comp"])
            if not t["artist"] and g["aa"] and not g["comp"]:
                setf(t, "artist", g["aa"])
        year, _ = most_common([t["year"] for t in ts])
        if year:  # majority year, plus the fullest date seen for that year
            md, _ = most_common([(t["month"], t["day"]) for t in ts if t["year"] == year and t["month"]])
            md = md or (0, 0)
            for t in ts:
                setf(t, "year", year)
                setf(t, "month", md[0])
                setf(t, "day", md[1])
        for field in ("mb_albumid", "mb_albumartistid", "mb_releasegroupid"):
            val, c = most_common([t[field] for t in ts])
            if val and c * 2 < n:
                val = ""  # too inconsistent to trust; players then group by name instead
            if val or any(t[field] for t in ts):
                for t in ts:
                    setf(t, field, val)
        lists = {tuple(t["albumartists"]) for t in ts}
        if any(lists - {()}) and (len(lists) > 1 or changed["albumartist"]):
            for t in ts:  # the multi-value album artist tag must agree too
                if tuple(t["albumartists"]) != (g["aa"],):
                    t["edits"]["albumartists"] = [g["aa"]]
                    changed["albumartists"] += 1
        sorts = {t["albumartist_sort"] for t in ts}
        if any(sorts) and (len(sorts) > 1 or changed["albumartist"]):
            for t in ts:
                if t["albumartist_sort"]:
                    t["edits"]["albumartist_sort"] = ""
        for key in RAW_GROUP_KEYS:
            vals = {t["raw"].get(key, "") for t in ts}
            if len(vals) > 1:  # differs between tracks -> drop it so the album stays together
                for t in ts:
                    if t["raw"].get(key):
                        t["edits"].setdefault("_rawdel", []).append(key)
                        changed["raw"] += 1
        for t in ts:  # disc numbers from "CD2" folders or "Album (Disc 2)" titles
            if not t["disc"]:
                m = DISC_DIR_RE.match(Path(t["src"]).parent.name) or DISC_SUFFIX_RE.search(t["album"])
                if m:
                    setf(t, "disc", int(m.group(1)))
        maxdisc = max([t["edits"].get("disc", t["disc"]) or 0 for t in ts] + [0])
        if maxdisc > 1:
            for t in ts:
                if not t["edits"].get("disc", t["disc"]):
                    setf(t, "disc", 1)
                setf(t, "disctotal", max(maxdisc, t["disctotal"]))
        if changed["albumartist"]:
            stats["albums given one consistent album artist"] += 1
        if changed["comp"]:
            stats['tracks with a wrong "compilation" flag fixed'] += changed["comp"]
        if changed["disc"] or changed["disctotal"]:
            stats["albums with disc numbers fixed"] += 1
        if g["comp"]:
            stats["albums marked Various Artists"] += 1
        if changed["year"] or changed["month"] or changed["day"] or changed["mb_albumid"] or changed["raw"]:
            stats["albums with mismatched dates/IDs unified"] += 1

    # ---- titles/track numbers from file names when tags are empty
    for t in tracks:
        stem = Path(t["src"]).stem
        m = track_number_prefix(stem)
        if not t["track"] and m:
            t["edits"]["track"] = int(m.group(2))
        if not t["title"]:
            rest = stem[m.end():] if m else stem
            if " - " in rest:
                artist, title = rest.split(" - ", 1)
                if not t["artist"]:
                    t["edits"]["artist"] = artist.strip()
                rest = title
            t["edits"]["title"] = rest.strip() or stem
            stats["tracks titled from file name"] += 1

    # ---- one broad genre per album (single value, so no more R&B/Soul doubles)
    genre_counts = defaultdict(Counter)
    artist_genres = defaultdict(Counter)  # tie-breaker: what this artist mostly is across the library
    for g in groups:
        for t in g["tracks"]:
            mg = map_genre(t["genres"])
            if mg:
                artist_genres[akey(g["aa"])][mg] += 1
    order = {name: i for i, (name, _) in enumerate(GENRES)}
    for g in groups + [{"tracks": [t]} for t in loose]:
        mapped = [map_genre(t["genres"]) for t in g["tracks"]]
        for t, mg in zip(g["tracks"], mapped):
            for raw in t["genres"] or ["(none)"]:
                genre_counts[raw][mg or "(no match)"] += 1
        counts = Counter(x for x in mapped if x)
        best = None
        if HOLIDAY_RE.search(g.get("album", "")) or counts.get("Holiday", 0) * 3 >= len(mapped) > 0 \
                and counts.get("Holiday"):
            best = "Holiday"  # Christmas albums stay Holiday even if some tracks say Pop
        elif counts:
            top = max(counts.values())
            tied = [x for x in counts if counts[x] == top]
            fav = artist_genres[akey(g.get("aa", ""))]
            best = sorted(tied, key=lambda x: (-fav[x], order.get(x, 99)))[0]
        g["genre"] = best or ""
        for t in g["tracks"]:
            if best and (t["genres"] != [best]):
                t["edits"]["genre"] = best
                stats["tracks moved into your broad genres"] += 1
            elif not best and t["genres"]:
                t["edits"]["genre"] = ""  # junk like "Other": cleared, then looked up online
                stats["junk genres cleared (looked up online instead)"] += 1

    # ---- cover art from image files in the album's folder, for tracks without art
    art_cache = {}
    for g in groups:
        missing = [t for t in g["tracks"] if not t["has_art"]]
        if not missing:
            continue
        img = None
        for d in [Path(t["src"]).parent for t in g["tracks"]] + [Path(g["root"])]:
            if d not in art_cache:
                art_cache[d] = find_folder_image(d)
            if art_cache[d]:
                img = art_cache[d]
                break
        if img:
            for t in missing:
                t["edits"]["_art"] = str(img)
            stats["albums getting artwork from their folder"] += 1

    return groups, loose, dupes, stats, genre_counts


def find_folder_image(d):
    try:
        imgs = [p for p in d.iterdir() if p.suffix.lower() in (".jpg", ".jpeg", ".png")
                and not p.name.startswith(".") and p.stat().st_size < 4_000_000]
    except OSError:
        return None
    for name in IMAGE_NAMES:
        for p in imgs:
            if p.stem.casefold() == name or p.stem.casefold().startswith(name):
                return p
    return imgs[0] if len(imgs) == 1 else None


# ============================================================== staging copy
def copy_file(src, dst, mode):
    if mode == "clone":
        r = subprocess.run(["cp", "-c", "-p", src, dst], capture_output=True)
        if r.returncode == 0:
            return
    elif mode == "reflink":
        r = subprocess.run(["cp", "--reflink=always", "-p", src, dst], capture_output=True)
        if r.returncode == 0:
            return
    shutil.copy2(src, dst)


def apply_edits(path, edits):
    if not edits:
        return
    from mediafile import MediaFile, Image, ImageType
    f = MediaFile(path)
    for field, value in edits.items():
        if field == "_rawdel":
            continue
        if field == "_art":
            try:
                data = Path(value).read_bytes()
                f.images = [Image(data=data, desc="", type=ImageType.front)]
            except Exception:
                pass
            continue
        if field in ("mb_albumid", "mb_albumartistid", "mb_releasegroupid", "genre",
                     "albumartist_sort") and not value:
            value = None
        try:
            setattr(f, field, value)
        except Exception:
            pass
    f.save()
    if edits.get("_rawdel"):
        raw_delete(path, edits["_rawdel"])
