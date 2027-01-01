"""names: songs a download site signed ("The Weeknd [mp3xa.fm]", an album called "mp3xa.fm"), and songs with no artist,
title or album. The site's name goes. What's missing comes from the album's other songs, or from MusicBrainz, and only
where the song has the length it says. A song nobody can name is listed, never guessed at."""
import hashlib
import re
import time
from collections import Counter, defaultdict
from urllib.parse import quote

import media_common as mc
from music_songs import album_id, bare, folder_of, fresh_key, names_in, plain, set_names, song_in
from music_tags import album_key
from music_tidy_album import MUSICBRAINZ
from music_tidy_common import USER_AGENT, ui

HOST = r"(?:https?://)?(?:www\.)?[a-z0-9][a-z0-9-]*(?:\.[a-z0-9-]+)*\.(?:fm|com|net|org|ru|me|cc|info|biz|co|to|io|su|ws|club|xyz|online|site|top|vip|pro|uz|tv|mobi|eu|pw|link|ng)/?"
# In brackets of its own, whichever site it is.
SIGNED = re.compile(r"(?i)\s*[(\[{]\s*(?:(?:free )?download(?:ed)?(?: from| at)?|from|by|via)?\s*:?\s*(%s)\s*[)\]}]" % HOST)
# Without brackets a name can look like a site ("Dot.com"), so only one that says what it is, or signed the song elsewhere.
SITE = re.compile(r"(?i)^(?:https?://|www\.)|mp3|music|muz|song|download|audio")
BARE = re.compile(r"(?i)(?:^|\s*[-|~_\u2013\u2014]\s*|\s+)(%s)(?=$|\s*[-|~_\u2013\u2014])" % HOST)
NOBODY = {"", "unknown", "unknownartist", "unknownalbum", "unknowntitle", "untitled"}
APART = 4               # seconds between a song and what MusicBrainz says it lasts
ASKED = 200             # songs asked about in one look; the answers are kept, so the next goes on from there
ASK_AGAIN = 14 * 86400


def signers(*texts):
    """The sites that signed any of these in brackets."""
    return {m.group(1).lower() for t in texts for m in SIGNED.finditer(t or "")}


def unsigned(text, sites=()):
    """The text without a site's name; "" where it was nothing else."""
    def gone(m):
        return "" if SITE.search(m.group(1)) or m.group(1).lower() in sites else m.group(0)
    while True:  # signed twice, one name is found only once the other is gone
        new = BARE.sub(gone, SIGNED.sub("", text or ""))
        if new == (text or ""):
            return new
        text = re.sub(r"\s{2,}", " ", new).strip(" -|~_\u2013\u2014")


def nobody(text):
    return plain(text) in NOBODY


def untitled(s, now):
    """A song its artist left without a title ("[untitled]", as MusicBrainz has them): that is its name, once the artist
    and the album are known. Taken for a missing one, it was named the same again at every look."""
    return bool(now["artist"] and now["album"]) and plain(s["title"]) == "untitled"


def from_file(stem, sites):
    """[(artist, title)] a file's name can mean; the artist "" where it says only a title."""
    s = unsigned(stem.replace("_", " "), sites)
    s = re.sub(r"^\s*(?:\d{1,2}-)?\d{1,3}(?:\s*[.\-)]\s*|\s+)(?=\D)", "", s).strip()
    a, dash, b = (x.strip() for x in s.partition(" - "))
    return [(a, b), (b, a)] if dash and a and b else [("", s)] if s else []


def said_title(t):
    return plain(re.sub(r"(?i)\s*[(\[](?:feat|ft|featuring|with)\b[^)\]]*[)\]]|\s+(?:feat|ft)\.? .*$", "", t or ""))


# ============================================================== MusicBrainz
def lookup(artist, title, length):
    """{artist, title, album, by, track} of the song as it first came out; {} where MusicBrainz hasn't it; None where it
    couldn't be asked."""
    def q(x):
        return '"%s"' % re.sub(r'(["\\])', r"\\\1", x)
    time.sleep(1)  # it answers one question a second
    bare_title = re.sub(r"(?i)\s*[(\[](?:feat|ft|featuring|with)\b[^)\]]*[)\]]", "", title)
    try:
        said = mc.http_json("GET", "%s/recording/?query=%s&limit=50&fmt=json" % (MUSICBRAINZ, quote("recording:%s AND artist:%s" % (q(bare_title), q(artist)))),
                            headers={"User-Agent": USER_AGENT}, timeout=30, max_bytes=8 * 1024 * 1024) or {}
    except RuntimeError as e:
        ui.to_log("NOTE   MusicBrainz on %s: %s" % (title, e))
        return None
    best = None
    for r in said.get("recordings") or []:
        credit = [c for c in r.get("artist-credit") or [] if isinstance(c, dict)]
        who = {plain(n) for c in credit for n in (c.get("name"), (c.get("artist") or {}).get("name")) if n}
        lead = credit[0].get("name") or credit[0]["artist"]["name"] if credit else ""
        if said_title(r.get("title")) != said_title(title) or plain(artist) not in who | {plain("".join(c.get("name", "") + c.get("joinphrase", "") for c in credit))} \
                or not r.get("length") or abs(r["length"] / 1000 - length) > APART or re.search(r"(?i)\b(live|remix|demo|karaoke)\b", r.get("disambiguation") or ""):
            continue
        for rel in r.get("releases") or []:
            group = rel.get("release-group") or {}
            kind = {"Album": 0, "EP": 1, "Single": 2}.get(group.get("primary-type"), 9)
            by = [c for c in rel.get("artist-credit") or [] if isinstance(c, dict)]
            by = (by[0].get("name") or (by[0].get("artist") or {}).get("name") or "") if by else lead
            if kind == 9 or group.get("secondary-types") or rel.get("status") not in (None, "Official") or not rel.get("title") or plain(by) == "variousartists":
                continue
            disc = (rel.get("media") or [{}])[0]
            number = str(((disc.get("track") or [{}])[0]).get("number") or "")
            rank = (kind, rel.get("date") or "9999", rel["title"])
            if best is None or rank < best[0]:
                best = rank, {"artist": lead, "title": r["title"], "album": rel["title"], "by": by,
                              "track": "%s/%s" % (number, disc.get("track-count") or 0) if number.isdigit() else ""}
    return best[1] if best else {}


# ============================================================== what there is to name
def song_names(songs, lib, book, ask=True):
    """([{id, artist, name, album, was}], [the songs nobody can name])."""
    near, rows, lost, asked, offline = defaultdict(list), [], [], 0, 0 if ask else 2
    known = book.setdefault("named", {})
    for s in songs:
        near[folder_of(s)].append(s)
    todo = []
    for s in songs:
        sites = signers(s["artist"], s["by"], s["album"], s["title"], s["rel"])
        now = {k: unsigned(s[k], sites) for k in ("artist", "by", "album", "title")}
        signed = any(now[k] != s[k] for k in now) or any(unsigned(n, sites) != n for n in s["names"])
        said = {k: "" if nobody(v) else v for k, v in now.items()}
        now = dict(said, title=now["title"]) if untitled(s, said) else said
        if signed or not (now["artist"] and now["album"] and now["title"]):
            todo.append((s, sites, now, signed))
    with ui.progress(len(todo), "Naming songs") as bar:
        for s, sites, now, signed in todo:
            bar.update(note=s["p"].name)
            to = dict(now, track="")
            # The album it's in: the folder's other songs all say the same one.
            others = Counter((x["by"], x["album"]) for x in near[folder_of(s)] if x is not s and album_id(x) and unsigned(x["album"], sites) == x["album"]
                             and not nobody(x["album"]) and unsigned(x["by"], sites) == x["by"])
            if folder_of(s) != lib and len(others) == 1 and next(iter(others.values())) > 1:
                by, album = next(iter(others))
                to.update(album=to["album"] or album, by=to["by"] or by, artist=to["artist"] or by)
            tries = [(to["artist"], to["title"])] if to["artist"] and to["title"] else \
                [(a or to["artist"], to["title"] or t) for a, t in from_file(s["p"].stem, sites) if a or to["artist"]]
            if not (to["artist"] and to["title"] and to["album"]):
                found, unsure = {}, False
                for a, t in tries:
                    key = "%s\n%s\n%d" % (plain(a), plain(t), s["len"])
                    old = known.get(key)
                    if not old or not old["is"] and time.time() - old["at"] > ASK_AGAIN and offline < 2:
                        said = None
                        if asked < ASKED and offline < 2:
                            asked += 1
                            said = lookup(a, t, s["len"])
                            offline = offline + 1 if said is None else 0
                        if said is None:
                            unsure = True  # not asked, or no answer: again at the next look
                            continue
                        old = known[key] = {"is": said, "at": time.time()}
                    if old["is"]:
                        found = old["is"]
                        break
                if unsure and not found:
                    continue
                for k in ("artist", "title", "album"):
                    to[k] = to[k] or found.get(k, "")
                if found and plain(to["album"]) == plain(found["album"]):
                    to.update(by=to["by"] if to["by"] and now["album"] else found["by"], track=found["track"])
                if to["title"] == "" and to["artist"] and to["album"] and others and tries:
                    to["title"] = tries[0][1]  # its album is known by the songs beside it, and its file says its name
                if to["artist"] and to["title"] and not to["album"]:
                    to["album"] = to["title"]  # on no album MusicBrainz knows: a single, as the stores name one
            if not (to["artist"] and to["title"]):
                lost.append({"id": s["rel"], "name": s["p"].name, "sub": s["p"].parent.relative_to(lib).as_posix() if s["p"].parent != lib else ""})
                if not signed:
                    continue
            to["by"] = to["by"] or to["artist"]
            if not signed and all(to[k] == s[k] for k in ("artist", "album", "title")):
                continue  # what it says already: nothing to set right, and it would be found again after
            said = [x for x in (s["title"] or s["p"].stem, s["artist"], s["album"]) if x]
            rows.append({"id": ident_of(s["rel"]), "artist": to["artist"], "name": to["title"] or s["p"].stem, "album": to["album"], "was": " \u00b7 ".join(said),
                         "_song": s, "_to": to, "_sites": sites, "_near": near})
    book["named"] = dict(sorted(known.items(), key=lambda kv: kv[1]["at"])[-5000:])
    return sorted(rows, key=lambda r: (r["artist"].casefold(), r["name"].casefold())), lost


def ident_of(rel):
    return hashlib.sha1(("song names\n" + rel).encode("utf-8", "surrogatepass")).hexdigest()[:12]


def place(row, lib):
    """Where the song goes: one a site's name brought into its path, or that lies loose, goes to its album's folder."""
    s, to = row["_song"], row["_to"]
    rel = s["p"].relative_to(lib)
    parts = [unsigned(x, row["_sites"]) for x in rel.parent.parts] + [unsigned(s["p"].stem, row["_sites"])]
    if parts == list(rel.parent.parts) + [s["p"].stem] and len(rel.parts) > 1 and not any(nobody(x) for x in rel.parent.parts):
        return s["p"]
    if not (to["title"] and to["album"] and to["by"]):
        return s["p"]
    home = next((folder_of(x) for v in row["_near"].values() for x in v if x is not s and album_id(x) and x["album"] and folder_of(x) != lib
                 and (plain(x["by"]), album_key(x["album"])) == (plain(to["by"]), album_key(to["album"])) and album_key(x["album"])
                 and unsigned(str(folder_of(x).relative_to(lib)), row["_sites"]) == str(folder_of(x).relative_to(lib))), None)
    number = to["track"].partition("/")[0] or (str(s["track"]) if s["track"] else "")
    name = ("%02d " % int(number) if number else "") + to["title"]
    return (home or lib / mc.safe_name(to["by"]) / mc.safe_name(to["album"])) / (mc.safe_name(name) + s["p"].suffix)


def write(row):
    """{where: [names]} it had and has now; nothing where it's right already."""
    import mutagen
    s, to = row["_song"], row["_to"]
    f = mutagen.File(str(s["p"]))
    now = song_in(f.tags)
    new = {k: [unsigned(v, row["_sites"]) for v in vs] for k, vs in now.items() if k in names_in(f.tags)}
    new = {k: [v for v in vs if v] for k, vs in new.items()}
    for what, value in (("artist", to["artist"]), ("by", to["by"]), ("album", to["album"]), ("title", to["title"]), ("track", "" if s["track"] else to["track"])):
        if value and (what in ("track",) or value != s[what] or what == "by"):
            new[fresh_key(f, what)] = [value]
        elif not value and what != "track" and s[what]:
            new[fresh_key(f, what)] = []
    new = {k: v for k, v in new.items() if v != now.get(k, [])}
    return {k: now.get(k, []) for k in new}, new


def name_song(row, lib, _):
    import music_tidy_cleanup as cu
    import trash_restore
    p = row["_song"]["p"]
    if not p.is_file():
        return False
    was, new = write(row)
    with cu.unbroken():
        if new:
            trash_restore.note_names(p, was, new)
            set_names(p, new)
            follow(p, new)
    to = place(row, lib)
    moved = to != p and cu.move(p, to)
    if moved:
        words = p.with_suffix(".lrc")
        if words.is_file():
            cu.move(words, to.with_suffix(".lrc"))
        cu.bin_empty(p.parent, lib)
    return bool(new) or moved


def follow(p, now):
    import music_tidy_cleanup as cu
    cu.follow_album(p, now)
    for k, v in now.items():
        column = {"TPE1": "artist", "\xa9ART": "artist", "ARTIST": "artist", "TPE2": "albumartist", "AART": "albumartist", "ALBUMARTIST": "albumartist",
                  "TIT2": "title", "\xa9nam": "title", "TITLE": "title"}.get(k if k in ("\xa9ART", "\xa9nam") else bare(k))
        if column:
            cu._beets("UPDATE items SET %s=? WHERE path=?" % column, [(v[0] if v else "", cu.os.fsencode(str(p)))])
