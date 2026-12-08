"""The planners: pure functions from song rows to a list of actions. No disk, no network, no tags
read except through `tags` (fix_tags, or a stand-in in tests). Each action is
{id, kind, path, why, set?, move_to?, was?, image?}; kinds: artist, edition, duplicate, identity,
compilation, genre, name, title, cover. `rules` (fix_rules.Rules) holds the owner's own decisions."""
import collections
import hashlib
import os
import re

import fix_rules
import fix_tags
import library_survey as sv

QUARANTINE = ".homelab-quarantine"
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


# ---- planning -------------------------------------------------------------------------------------
def pick_spelling(counter, rules=None):
    """The artist spelling to keep: the most used, and never one carrying a '_' stand-in or
    typographic hyphen when a plain one exists."""
    for name in counter:
        if name in (rules or fix_rules.Rules()).official_artist:
            return name

    def score(item):
        name, n = item
        return (name.isascii() or not re.search("[‐‑’]", name), "_" not in name, n, name != name.lower(), name)
    return max(counter.items(), key=score)[0]


def plan_artists(rows, rules=None):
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
        keep = pick_spelling(c, rules)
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


def plan_identity(rows, tags=fix_tags):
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
        actions += plan_release_dates(ad, rs, tags)
    actions += plan_compilation_dates(rows, tags)
    return actions


def plan_release_dates(ad, rs, tags=fix_tags):
    """A folder with .m4a and .mp3 songs: give each .mp3 the release date the .m4a songs already show."""
    if not ({os.path.splitext(r["rel"])[1].lower() for r in rs} >= {".m4a", ".mp3"}):
        return []
    vals = collections.Counter(r["fulldate"] for r in rs if r["fulldate"] and not r["fulldate"].startswith("0000") and r["rel"].lower().endswith(".m4a"))
    if not vals or len({v[:4] for v in vals}) > 1:
        return []
    want = max(vals, key=lambda v: (len(v), vals[v]))
    out = []
    for r in rs:
        if r["rel"].lower().endswith(".mp3") and tags.get_release(r["path"]) != [want]:
            out.append({"kind": "identity", "path": r["rel"], "set": {"releasedate": want},
                        "why": "%s: release date %r -> %r (so mp3 and m4a songs count as one album)" % (ad, "".join(tags.get_release(r["path"])), want)})
    return out


def plan_compilation_dates(rows, tags=fix_tags):
    """A compilation (Various Artists) whose songs each carry their own recording year: Navidrome shows one
    album per year, wherever the songs are filed. Every song of one compilation gets the most common date,
    the earliest when they all differ."""
    by = collections.defaultdict(list)
    for r in rows:
        if r["album"] and (r["albumartist"] == "Various Artists" or r["rel"].split(os.sep)[0].casefold() == "various artists"):
            by[sv.album_key(r["album"])].append(r)
    out = []
    for ak, rs in sorted(by.items()):
        date = lambda r: r["fulldate"] or r["year"]
        dates = collections.Counter(date(r) for r in rs if date(r) and not date(r).startswith("0000"))
        if len(rs) < 2 or len({d[:4] for d in dates}) < 2:
            continue
        want = sorted(dates, key=lambda d: (-dates[d], d))[0]
        name = collections.Counter(r["album"] for r in rs).most_common(1)[0][0]
        for r in rs:
            ch = {}
            if date(r) != want:
                ch["date"] = want
            if r["rel"].lower().endswith(".mp3") and tags.get_release(r["path"]) != [want]:
                ch["releasedate"] = want
            if ch:
                out.append({"kind": "identity", "path": r["rel"], "set": ch,
                            "why": "%s: compilation date %r -> %r (so it counts as one album)" % (name, date(r), want)})
    return out


def plan_compilations(rows, tags=fix_tags):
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
            art = tags.embedded_art(r["path"])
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
                if tags.get_compilation(r["path"]) != ["1"]:
                    ch["compilation"] = "1"
                if ch:
                    actions.append({"kind": "compilation", "path": r["rel"], "set": ch,
                                    "why": "%s: one compilation across %d artists (%s)" % (name, len(gt), ", ".join(sorted(gt)[:4]))})
    return actions


def plan_genres(rows, moved, rules=None):
    """One genre per song, decided in this order: a named artist's override; Holiday, Comedy and
    Soundtrack songs stay as they are; an artist with one clear genre (70% of 8+ songs) gets it on
    every song; otherwise the album's own majority. `moved` maps an old path to the folder an edition
    merge puts it in, so merged albums count as one."""
    if not sv.map_genre:
        return []
    rules = rules or fix_rules.Rules()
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
        want = rules.genre_artist.get(ak)
        if want != "Soundtrack" and have in rules.sticky:  # a Christmas album stays Holiday whoever sang it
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
                            "why": "%s: %s -> %s" % (os.path.dirname(r["rel"]) if ak in rules.genre_artist else r["artist"], have, want)})
    return actions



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


