"""Genres as Navidrome reads them: every genre field a file has, the songs outside your genres, and fixing them.
"""

import re
from collections import Counter, defaultdict
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from music_ui import fmt_n, pretty_path, ui
from music_config import confirm
from music_tags import _GENRE_NAMES, akey, GENRES, HOLIDAY_RE, map_genre, scan_files
from music_setup import script_cmd


# ============================================================== genres: check & fix the finished library
# Navidrome splits genre tags on ";", "/" and "," ("R&B/Soul" shows as both R&B and Soul), and reads
# every genre field a file has. This reads them the same way, so what it reports is what Navidrome shows.
SEPARATORS = re.compile(r"\s*[;/,]\s*")


def _id3_genre_names():
    try:
        from mutagen.id3 import TCON
        return list(TCON.GENRES)
    except Exception:
        return []


def read_genre_fields(path):
    """Every genre value stored in the file, from every tag type it carries."""
    import mutagen
    vals = []
    try:
        f = mutagen.File(path)
    except Exception:
        return None
    if f is None:
        return None
    tags = f.tags
    if tags is not None:
        if hasattr(tags, "getall"):                       # ID3 (mp3, aiff, wav)
            for fr in tags.getall("TCON"):
                vals += [str(g) for g in (getattr(fr, "genres", None) or fr.text)]
        elif type(tags).__name__ == "MP4Tags":            # m4a / aac / alac
            names = _id3_genre_names()
            vals += [str(v) for v in tags.get("\xa9gen", [])]
            for v in tags.get("gnre", []):                # old iTunes numeric genre
                v = v[0] if isinstance(v, (list, tuple)) else v
                if isinstance(v, int) and 0 < v <= len(names):
                    vals.append(names[v - 1])
        elif type(tags).__name__ == "ASFTags":            # wma
            vals += [str(v) for v in tags.get("WM/Genre", [])]
        else:                                             # flac / ogg / opus (Vorbis comments), ape...
            try:
                vals += [str(v) for v in (tags.get("genre") or tags.get("GENRE") or [])]
            except Exception:
                pass
    if Path(path).suffix.lower() in (".mp3", ".ape", ".wv", ".mpc"):
        try:
            from mutagen.apev2 import APEv2
            ape = APEv2(path)
            if "Genre" in ape:
                vals += [v for v in str(ape["Genre"]).split("\0") if v]
        except Exception:
            pass
    return vals


def write_genre_fields(path, genre):
    """Set the genre to exactly one value in every genre field the file has."""
    import mutagen
    f = mutagen.File(path)
    if f is None:
        raise RuntimeError("can't read this file")
    if f.tags is None:
        f.add_tags()
    tags = f.tags
    if hasattr(tags, "getall"):
        from mutagen.id3 import TCON
        tags.setall("TCON", [TCON(encoding=3, text=[genre])])
        v3 = getattr(tags, "version", (2, 4, 0))[1] == 3  # beets writes ID3v2.3; keep it that way
        try:
            f.save(v2_version=3) if v3 else f.save()
        except TypeError:
            f.save()
    else:
        if type(tags).__name__ == "MP4Tags":
            tags["\xa9gen"] = [genre]
            if "gnre" in tags:
                del tags["gnre"]
        elif type(tags).__name__ == "ASFTags":
            tags["WM/Genre"] = [genre]
        else:
            for k in [k for k in list(tags.keys()) if str(k).lower() == "genre"]:
                del tags[k]
            tags["genre"] = [genre]
        f.save()
    if Path(path).suffix.lower() in (".mp3", ".ape", ".wv", ".mpc"):
        try:
            from mutagen.apev2 import APEv2
            ape = APEv2(path)
            if "Genre" in ape:
                ape["Genre"] = genre
                ape.save(path)
        except Exception:
            pass


def genre_tokens(vals):
    """Genres the way Navidrome lists them: split, and each one once ("Pop; Pop" is just Pop)."""
    return list(dict.fromkeys(t for v in vals or [] for t in SEPARATORS.split(v.strip()) if t))


APE_SUFFIXES = (".mp3",)


def has_ape(path):
    """MP3s sometimes carry an old APE tag next to the normal one. beets only rewrites the normal
    (ID3) tag, so the APE one keeps stale genres, names and albums, and Navidrome reads it."""
    if Path(path).suffix.lower() not in APE_SUFFIXES:
        return False
    try:
        from mutagen.apev2 import APEv2
        APEv2(path)
        return True
    except Exception:
        return False


def strip_ape(path):
    from mutagen.apev2 import delete
    delete(path)


def plan_genre_fixes(source, tracks):
    """tracks: [(path, values)]. Returns (fixes, unplaceable) with one genre per album folder."""
    albums = defaultdict(list)
    for p, vals in tracks:
        albums[Path(p).parent].append((p, vals))
    artist_fav = defaultdict(Counter)
    for d, ts in albums.items():
        for p, vals in ts:
            mg = map_genre(vals)
            if mg:
                artist_fav[akey(d.parent.name)][mg] += 1
    order = {name: i for i, (name, _) in enumerate(GENRES)}
    fixes, unplaceable = [], []
    for d, ts in sorted(albums.items(), key=lambda kv: str(kv[0])):
        toks = [genre_tokens(v) for _, v in ts]
        stray = any(any(t not in _GENRE_NAMES for t in tk) for tk in toks)
        mixed = len({tuple(tk) for tk in toks}) > 1
        if not stray and not mixed:
            continue
        mapped = [map_genre(v) for _, v in ts]
        counts = Counter(m for m in mapped if m)
        if HOLIDAY_RE.search(d.name) or (counts.get("Holiday") and counts["Holiday"] * 3 >= len(ts)):
            target = "Holiday"
        elif counts:
            top = max(counts.values())
            tied = [g for g in counts if counts[g] == top]
            fav = artist_fav[akey(d.parent.name)]
            target = sorted(tied, key=lambda g: (-fav[g], order.get(g, 99)))[0]
        else:
            unplaceable.append((str(d), sorted({t for tk in toks for t in tk})))
            continue
        for (p, vals), tk in zip(ts, toks):
            if tk != [target]:
                fixes.append((p, "; ".join(vals), target))
    return fixes, unplaceable


def read_all_genres(files, label="Reading"):
    tracks, unreadable = [], []

    ape = []

    def one(p):
        try:
            return p, read_genre_fields(str(p)), has_ape(str(p))
        except Exception:
            return p, None, False

    with ui.progress(len(files), label) as bar, ThreadPoolExecutor(max_workers=8) as ex:
        for p, vals, a in ex.map(one, files):
            (unreadable.append(str(p)) if vals is None else tracks.append((str(p), vals)))
            if a:
                ape.append(str(p))
            bar.update(note=p.parent.name)
        bar.note = ""
        bar.summary = "Read the genres of %s songs" % fmt_n(len(files))
    return tracks, unreadable, ape


def genre_safety_pass(sp):
    """Last step of run: whatever slipped through (a second genre field, a tag beets didn't
    rewrite...), every song in the cleaned library ends up with one of your genres."""
    with ui.spinner("Finding music files") as s:
        files = scan_files(sp["cleaned"])
        s.summary = "Found %s music files" % fmt_n(len(files))
    if not files:
        return
    tracks, _, ape = read_all_genres(files, "Genre check")
    stripped = 0
    for p in ape:  # beets already wrote everything into the normal tag; the APE one is stale
        try:
            strip_ape(p)
            stripped += 1
            ui.to_log("       removed old APE tag: %s" % p)
        except Exception as e:
            ui.to_log("NOTE   couldn't remove the APE tag of %s: %s" % (p, e))
    if stripped:
        ui.ok("Removed stale APE tags from %s MP3s" % fmt_n(stripped))
        tracks = [(p, vals if p not in set(ape) else read_genre_fields(p) or []) for p, vals in tracks]
    fixes, unplaceable = plan_genre_fixes(sp["cleaned"], tracks)
    failed = 0
    for p, old, target in fixes:
        try:
            write_genre_fields(p, target)
            ui.to_log("       genre: %s  [%s] -> %s" % (p, old, target))
        except Exception as e:
            failed += 1
            ui.to_log("NOTE   couldn't fix the genre of %s: %s" % (p, e))
    if fixes:
        ui.ok("Folded the last %s songs with other genres into yours" % fmt_n(len(fixes) - failed))
    for d, g in unplaceable:
        ui.to_log("NOTE   can't place the genre of %s  [%s]" % (d, ", ".join(g)))
    if unplaceable:
        ui.warn("%s albums have genres that match none of your rules (listed in the log)" % fmt_n(len(unplaceable)))


def genres_cmd(source, sp, apply=False):
    ui.step(1, 2, "Reading every file's genre tags")
    with ui.spinner("Finding music files") as s:
        files = scan_files(source)
        s.summary = "Found %s music files" % fmt_n(len(files))
    tracks, unreadable, ape = read_all_genres(files)

    seen = Counter(t for _, v in tracks for t in genre_tokens(v))
    stray = {g: n for g, n in seen.items() if g not in _GENRE_NAMES}
    no_genre = sum(1 for _, v in tracks if not genre_tokens(v))
    fixes, unplaceable = plan_genre_fixes(source, tracks)

    ui.step(2, 2, "What I found")
    ui.kv("Genres in files", "%d  (%d of them yours)" % (len(seen), len(set(seen) & _GENRE_NAMES)), 18)
    if stray:
        ui.say(ui.bold("Not one of your genres:"), log=False)
        for g, n in sorted(stray.items(), key=lambda kv: -kv[1])[:25]:
            ui.say("  %-28s %7s song%s" % (g, fmt_n(n), "" if n == 1 else "s"))
    if no_genre:
        ui.kv("No genre at all", "%s songs (left alone)" % fmt_n(no_genre), 18)
    csv_path = sp["out"] / "music_genre_fixes.csv"
    import csv
    with open(str(csv_path), "w", newline="", encoding="utf-8") as fh:
        w = csv.writer(fh)
        w.writerow(["file", "genre now", "genre after"])
        w.writerows(fixes)
    albums_fixed = len({str(Path(p).parent) for p, _, _ in fixes})
    ui.kv("To fix", "%s songs in %s albums  (list: %s)" % (fmt_n(len(fixes)), fmt_n(albums_fixed),
                                                          pretty_path(csv_path)), 18)
    if ape:
        ui.kv("Old APE tags", "%s MP3s also carry a stale APE tag that Navidrome reads (removed on --apply)"
              % fmt_n(len(ape)), 18)
        for p in ape:
            ui.to_log("       APE tag: %s" % p)
    if unplaceable:
        ui.kv("Can't place", "%s albums whose genres match none of your rules (left alone):"
              % fmt_n(len(unplaceable)), 18)
        for d, g in unplaceable[:10]:
            ui.say("  %s  [%s]" % (pretty_path(d), ", ".join(g)))
        for d, g in unplaceable[10:]:
            ui.to_log("       can't place: %s  [%s]" % (d, ", ".join(g)))
        if len(unplaceable) > 10:
            ui.say(ui.dim("  ...and %d more (in the log)" % (len(unplaceable) - 10)), log=False)
    result = dict(action="genres", files=len(files), unreadable=len(unreadable), stray=stray,
                  no_genre=no_genre, to_fix=len(fixes), albums=albums_fixed,
                  unplaceable=[d for d, _ in unplaceable], fixes_csv=str(csv_path), ape_tags=len(ape))

    if not fixes and not ape:
        ui.say()
        if unplaceable:
            ui.ok("Nothing more to fix automatically. The albums above need a genre set by hand.")
        else:
            ui.ok("Every file already uses your genres.")
        ui.say("If Navidrome still lists other old genres, they belong to entries for files that moved:")
        ui.say("remove them from Missing Files in Navidrome's user menu, then run a full scan.")
        ui.result(ok=True, applied=0, **result)
        return
    if not apply:
        ui.say()
        ui.ok("Nothing was changed. To fix them:")
        ui.cmd(script_cmd(source, "genres") + " --apply")
        ui.result(ok=True, applied=0, **result)
        return
    what = " and ".join(x for x in ("rewrite the genre of %s songs" % fmt_n(len(fixes)) if fixes else "",
                                     "remove %s stale APE tags" % fmt_n(len(ape)) if ape else "") if x)
    if not confirm(what[0].upper() + what[1:] + "?"):
        ui.ok("Nothing changed")
        return
    failed = []
    if ape:
        with ui.progress(len(ape), "APE tags") as bar:
            for p in ape:
                try:
                    strip_ape(p)
                except Exception as e:
                    failed.append((p, "APE tag: %s" % e))
                bar.update(note=Path(p).parent.name)
            bar.note = ""
            bar.summary = "Removed stale APE tags from %s MP3s" % fmt_n(len(ape) - len(failed))
    if fixes:
        with ui.progress(len(fixes), "Fixing") as bar:
            for p, _, target in fixes:
                try:
                    write_genre_fields(p, target)
                except Exception as e:
                    failed.append((p, str(e)))
                bar.update(note=Path(p).parent.name)
            bar.note = ""
            bar.summary = "Set %s songs to one of your genres" % fmt_n(len(fixes) - len(failed))
    for p, e in failed[:5]:
        ui.warn("Couldn't fix %s: %s" % (pretty_path(p), e))
    for p, e in failed[5:]:
        ui.to_log("NOTE   couldn't fix %s: %s" % (p, e))
    ui.say()
    ui.say("Now in Navidrome: run a full scan, then remove what's left under Missing Files.")
    ui.result(ok=not failed, applied=len(fixes) + len(ape) - len(failed), failed=len(failed), **result)
