"""file: new music from the inbox, shrunk if lossless, compared with the library's copy, filed by beets,
its genres set and its lyrics added."""
import os
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

import media_common as mc
from music_tidy_album import MBID_RE, album_by_name, name_album
from music_tidy_common import mo, music_lib, need, ui
from music_tidy_genres import write_genre_fields
from music_tidy_lyrics import lyrics

LOSSLESS_EXT = {".flac", ".wav", ".aiff", ".aif", ".alac", ".ape", ".wv"}
UNNAMED = "Which album is it?"
# One song of an album was filed, then the album's zip was compared with that one song alone and
# went to the Trash as "the library's copy is as good". Songs are counted first now.
DUPE = "Already in your library: %s."
# How far apart two copies' lengths may be and still be the one song (a second or two of silence either end).
SAME_SONG_SECONDS = 2.5
# A download that is to replace an album the library has must hold each of the library's songs (the same title, the
# same length within SAME_SONG_SECONDS): another edition, a live album or a mistagged one never takes a rip's place.
OTHER_EDITION = "You have another edition of it: %s isn't in this download."
PARTIAL = "Part of an album you have: %d of its %d songs."



# ============================================================== file: new music from the inbox
def beets_dir():
    d = mo.state_dir() / "beets"
    d.mkdir(parents=True, exist_ok=True)
    return d


def write_inbox_beets_config(lib):
    """The organizer's own beets settings (same layout, same matching rules), kept in one persistent
    library.blb so every import knows what's already in the library."""
    import yaml
    d = beets_dir()
    log = mo.reports_dir() / "music_inbox_import.log"
    mo.write_beets_config(d, lib, False, log)
    conf = yaml.safe_load((d / "config.yaml").read_text())
    conf["library"] = str(d / "library.blb")
    conf["import"].update({"duplicate_action": "keep", "move": True, "quiet": True, "quiet_fallback": "asis"})
    (d / "config.yaml").write_text(yaml.safe_dump(conf, allow_unicode=True, sort_keys=False))
    return d


def can_fingerprint():
    """Whether beets can tell songs by their sound (its chroma plugin: AcoustID's fpcalc and the acoustid module)."""
    return bool(shutil.which("fpcalc")) and mo.has_module("acoustid")


def skip_unmatched():
    """A beets settings layer (beet -c, on top of the inbox's own) that leaves songs it can't match where they are,
    rather than filing them as they are: for songs with no names, tried by their sound."""
    p = beets_dir() / "skip-unmatched.yaml"
    p.write_text("import:\n  quiet_fallback: skip\n", encoding="utf-8")
    return p


class Beet:
    def __init__(self, d):
        self.env = dict(os.environ, BEETSDIR=str(d))
        self.wait = 3600
        self.cmd = [sys.executable, "-c", "import sys; from beets.ui import main; sys.exit(main())"]

    def __call__(self, *args):
        try:  # ten minutes and half a minute a song: every lookup has time, and one album never holds the rest for an hour
            r = subprocess.run(self.cmd + list(args), env=self.env, stdin=subprocess.DEVNULL, capture_output=True,
                               text=True, encoding="utf-8", errors="replace", timeout=self.wait)
        except subprocess.TimeoutExpired:
            raise RuntimeError("beet %s took longer than %s" % (args[0], "an hour" if self.wait >= 3600 else "%d minutes" % (self.wait // 60)))
        ui.to_log("       $ beet %s\n%s" % (" ".join(args), (r.stdout + r.stderr)[-2000:]))
        if r.returncode != 0:
            raise RuntimeError("beet %s failed: %s" % (args[0], (r.stderr or r.stdout).strip()[-300:]))
        return [l for l in r.stdout.splitlines() if l.strip()]


def shrink_lossless(files):
    """A massive lossless file becomes high-quality AAC (256k) before it enters the library."""
    ffmpeg = mc.which("ffmpeg", mc.cfg("tools", "ffmpeg"))
    if not ffmpeg:
        return files
    enc = "aac_at" if mc.IS_MAC else "aac"
    kbps = str(mc.cfg("music", "shrink_bitrate") or "256k")
    out = []
    for p in files:
        if p.suffix.lower() not in LOSSLESS_EXT:
            out.append(p)
            continue
        dst = mc.unique_path(p.with_suffix(".m4a"))
        cmd = [ffmpeg, "-y", "-v", "error", "-i", str(p), "-map", "0:a:0", "-map", "0:v?", "-c:a", enc, "-b:a", kbps,
               "-c:v", "copy", "-disposition:v", "attached_pic", "-map_metadata", "0", "-movflags", "+faststart", str(dst)]
        r = mc.run(cmd, timeout=1800)
        if r.returncode != 0 and enc != "aac":
            cmd[cmd.index(enc)] = "aac"
            r = mc.run(cmd, timeout=1800)
        try:
            ok = r.returncode == 0 and mc.same_length(mc.media_facts(mc.ffprobe(dst))["duration"],
                                                      mc.media_facts(mc.ffprobe(p))["duration"])
        except RuntimeError:
            ok = False
        if ok and dst.stat().st_size < p.stat().st_size:
            mc.trash_original(p)
            out.append(dst)
        else:
            if dst.exists():
                dst.unlink()
            out.append(p)
    return out


def album_key(files):
    """The artist and album the songs say: the first song that says both, for one with no tags isn't all of them."""
    first = None
    for f in files:
        t = mc.media_facts(mc.ffprobe(f))["tags"]
        said = (t.get("album_artist") or t.get("albumartist") or t.get("artist") or "").strip(), (t.get("album") or "").strip()
        if all(said):
            return said
        first = first or said
    return first


def videos_among(files):
    """The .mp4s that are music videos: an .mp4 can be a song too, and only what's in it tells."""
    out = []
    for f in files:
        try:
            if f.suffix.lower() == ".mp4" and mc.media_facts(mc.ffprobe(f))["video_codec"]:
                out.append(f)
        except RuntimeError:
            pass
    return out


def past_videos(videos, layer):
    """A beets settings layer (on top of layer's own, if any) that leaves an album's videos where they are."""
    import yaml
    conf = (yaml.safe_load(Path(layer).read_text(encoding="utf-8")) or {}) if layer else {}
    base = yaml.safe_load((beets_dir() / "config.yaml").read_text(encoding="utf-8")).get("ignore") or []
    conf["ignore"] = base + [re.sub(r"([\[*?])", r"[\1]", v.name) for v in videos]
    p = beets_dir() / "past-videos.yaml"
    p.write_text(yaml.safe_dump(conf, allow_unicode=True), encoding="utf-8")
    return p


def song_facts(f):
    """A song's artist, title and length, from its own tags ("" and 0 where it doesn't say)."""
    try:
        facts = mc.media_facts(mc.ffprobe(f))
    except RuntimeError:
        return "", "", 0.0
    t = facts.get("tags") or {}
    artist = (t.get("artist") or t.get("album_artist") or t.get("albumartist") or "").strip()
    return artist, (t.get("title") or "").strip(), float(facts.get("duration") or 0)


def put_back(aside):
    """The library's songs a download was to replace, back from the Trash to their own places (never over what's
    there now). How many came back."""
    back = 0
    for was, at in aside:
        if not at or not Path(at).exists() or Path(was).exists():
            continue
        Path(was).parent.mkdir(parents=True, exist_ok=True)
        os.rename(str(at), str(was))
        back += 1
    return back


def beets_seconds(text):
    """beets' $length ("3:41", "1:02:03", or seconds) in seconds; None for anything else."""
    try:
        total = 0.0
        for part in text.strip().split(":"):
            total = total * 60 + float(part)
        return total
    except ValueError:
        return None


def songs_already_here(beet, files):
    """When every song of a download is in the library already (the same artist and title, the same length within
    SAME_SONG_SECONDS, on any album), the first one as "Title (Album)"; else "". A song without an artist, a title or
    a length is never called a copy: it's filed. Before this, only album was checked
    against album."""
    first = ""
    for f in files:
        artist, title, length = song_facts(f)
        if not (artist and title and length):
            return ""
        match = ""
        for line in beet("ls", "-f", "$length\t$album\t$path", "artist:=~" + artist, "title:=~" + title):
            parts = (line.split("\t") + ["", "", ""])[:3]
            theirs = beets_seconds(parts[0])
            if theirs is None:
                continue
            if abs(theirs - length) <= SAME_SONG_SECONDS and Path(parts[2]).exists():
                match = "%s (%s)" % (title, parts[1] or Path(parts[2]).parent.name)
                break
        if not match:
            return ""
        first = first or match
    if len(files) > 1:
        first += " and %d more" % (len(files) - 1)
    return first



def same_title(a, b):
    return " ".join(a.casefold().split()) == " ".join(b.casefold().split())


def verified_pairs(existing, files):
    """Each of the library's songs with the download's song that is the same one (its title, and its length within
    SAME_SONG_SECONDS): (pairs, ""), or ([], the first library song with no such match, as "Title"). A library song
    whose title or length can't be read is never matched: what can't be checked isn't replaced."""
    theirs = [(f,) + song_facts(f)[1:] for f in files]
    pairs, used = [], set()
    for e in existing:
        _, title, length = song_facts(e)
        hit = None
        if title and length:
            hit = next((f for f, t, l in theirs if f not in used and t and l and same_title(t, title)
                        and abs(l - length) <= SAME_SONG_SECONDS), None)
        if hit is None:
            return [], "\u201c%s\u201d" % (title or e.stem)
        used.add(hit)
        pairs.append((e, hit))
    return pairs, ""


def leaner_everywhere(pairs):
    """Every song of the download is a leaner copy of the library's (Shrink & Strip, song by song)."""
    for old, new in pairs:
        try:
            if not mc.audio_more_efficient(mc.media_facts(mc.ffprobe(new)), mc.media_facts(mc.ffprobe(old))):
                return False
        except RuntimeError:
            return False
    return True


def file_music(args):
    need(["beets", "mutagen", "yaml"])
    lib = music_lib(args)
    apply = args.apply or args.yes
    ui.title("New music", "filing into %s" % mc.pretty_path(lib))
    beet = Beet(write_inbox_beets_config(lib))
    filed, replaced, discarded, unnamed, partial, partial_why = [], 0, 0, [], [], ""
    dupes, dupe_why = [], ""
    keep_both = bool(getattr(args, "keep_both", False))
    started = time.strftime("%Y-%m-%dT%H:%M:%S", time.localtime(time.time() - 2))
    shrink = mc.cfg("music", "shrink_lossless", True) is not False
    album_id = getattr(args, "album", None)
    if album_id and not MBID_RE.match(album_id):
        mc.die("That isn't a MusicBrainz album: %s" % album_id)
    picked = album_id
    for item in [Path(p) for p in args.paths]:
        album_id = picked
        files = [item] if item.is_file() else mc.walk_files(item, mo.AUDIO_EXT)
        files = [f for f in files if f.suffix.lower() in mo.AUDIO_EXT]
        videos = videos_among(files) if item.is_dir() else []
        files = [f for f in files if f not in videos]
        if not files:
            continue
        if album_id:
            name_album(item, files, album_id, apply)
        beet.wait = min(3600, 600 + 30 * len(files))
        artist, album = album_key(files)
        by_sound = False
        if not (artist and album) and not album_id:
            # Its folder often says ("Artist - Album (1999)"): the album MusicBrainz has by that name, when every
            # song's length is that album's too.
            album_id = album_by_name(item, files)
            if album_id:
                name_album(item, files, album_id, apply)
                if apply:
                    artist, album = album_key(files)
        if not (artist and album) and not album_id:
            # Filed as they are, they'd land in a folder with no name. With AcoustID, beets tries them by their
            # sound first (and leaves what it can't match where it is); otherwise, or if it can't, Needs a look asks.
            if not (apply and can_fingerprint()):
                ui.warn(UNNAMED)
                unnamed.append(str(item))
                continue
            by_sound = True
        existing = []
        # A download's tags are whoever made it's: beets reads "albumartist:X" as "contains X", and an X starting
        # with ":" as a pattern (":." is every album), so ask for exactly these names (=~, any case).
        exact = ["albumartist:=~" + artist, "album:=~" + album]
        if artist and album:
            for line in beet("ls", "-f", "$albumartist\t$album\t$path", *exact):
                aa, al, path = (line.split("\t") + ["", "", ""])[:3]
                if aa.casefold() == artist.casefold() and al.casefold() == album.casefold() and Path(path).exists():
                    existing.append(Path(path))
        if not existing and not album_id and not keep_both:
            have = songs_already_here(beet, files)
            if have:
                dupe_why = DUPE % have
                ui.warn(dupe_why)
                dupes.append(str(item))
                continue
        if existing and len(files) < len(existing) and not keep_both:
            # A part of an album the library has more of (one song of it, say): neither the library's copy nor
            # the download is a better copy of the other, so neither goes anywhere. Needs a look says so.
            partial_why = PARTIAL % (len(files), len(existing))
            ui.warn(partial_why)
            partial.append(str(item))
            continue
        if existing and keep_both:
            existing = []  # Keep both: filed beside the library's copy, which stays
        pairs = []
        if existing:
            pairs, missing = verified_pairs(existing, files)
            if not pairs:
                dupe_why = OTHER_EDITION % missing
                ui.warn(dupe_why)
                dupes.append(str(item))
                continue
        fuller = bool(existing) and len(files) > len(existing)
        if existing and not fuller:
            if not leaner_everywhere(pairs):
                ui.ok(mc.trash_words("%s — %s: the library's copy is leaner or as good; the download went to %TRASH%") % (artist, album))
                if apply:
                    mc.trash(item)
                discarded += 1
                continue
        if not apply:
            ui.kv(item.name, "→ beets%s" % (" (replaces the library's copy)" if existing else ""))
            continue
        if shrink and not by_sound:  # a download that may stay where it is isn't changed
            files = shrink_lossless(files)
        aside = []
        if existing:
            for e in existing:
                aside.append((e, mc.trash(e)))
            beet("rm", "-f", *exact)
            replaced += 1
        try:
            layer = skip_unmatched() if by_sound else None
            if videos:
                layer = past_videos(videos, layer)
            with_layer = ["-c", str(layer)] if layer else []
            if by_sound:
                beet(*with_layer, "import", str(item))
            else:
                # The album the person picked: beets takes that one, not a guess of its own.
                beet(*(with_layer + ["import"] + (["--search-id", album_id] if album_id else []) + [str(item)]))
        except BaseException:
            put_back(aside)  # beets stopped (crashed, timed out, its container gone): the library keeps what it had
            raise
        if all(f.exists() for f in files):
            # beets took none of it: the songs the library had come back from the Trash rather than leave neither.
            if put_back(aside):
                replaced -= 1
                ui.warn("%s — %s couldn't be filed, so the songs you had are back in their place" % (artist, album))
            if by_sound:
                ui.warn(UNNAMED)
                unnamed.append(str(item))
            elif aside:
                partial_why = partial_why or "beets didn't take this album, so the songs you had stay."
                partial.append(str(item))
            continue
        if item.is_dir():
            mc.remove_empty_dirs(item, keep_root=False)
    if not apply:
        ui.result(action="file", ok=not (unnamed or partial or dupes), media="music", preview=True, unnamed=unnamed, partial=partial, dupes=dupes)
        return
    beet.wait = 3600
    new_paths = [Path(l.split("\t", 1)[1]) for l in beet("ls", "-f", "$id\t$path", "added:%s.." % started)
                 if "\t" in l]
    regenred = 0
    for p in new_paths:
        vals = mo.read_genre_fields(str(p)) or []
        target = mo.map_genre(vals) or None
        if target and vals != [target]:
            try:
                write_genre_fields(p, target)
                regenred += 1
            except Exception as e:
                ui.to_log("NOTE   genre of %s: %s" % (p, e))
        filed.append(str(p))
    if mc.cfg("lyrics", "on_new_music", True) is not False and new_paths:
        lyrics(args, files=new_paths)
    folders = sorted({str(Path(p).parent) for p in filed})
    servers = mc.Servers()
    for f in folders:
        servers.ping(f, "music")
    if filed or not unnamed:
        ui.ok("Filed %s songs (%s albums)" % (mc.fmt_n(len(filed)), mc.fmt_n(len(folders))))
    # The songs themselves too: Undo (What I did today) moves exactly those back, never an album folder that
    # holds songs that were there before.
    # Songs with no names, and nothing else filed: not done, and Needs a look says why.
    stuck = unnamed or partial or dupes
    ui.result(action="file", ok=not (stuck and not filed), media="music", filed=folders, songs=len(filed),
              songs_filed=filed, replaced=replaced, discarded=discarded, genres_fixed=regenred, told=servers.sent,
              unnamed=unnamed, partial=partial, dupes=dupes, why=UNNAMED if unnamed else (partial_why or dupe_why))
