"""What the video engine's files share: where Tdarr writes, how long it is given, and the helpers that name and size a video."""
import os
import re
from pathlib import Path

import media_common as mc

SAMPLE_RE = re.compile(r"(?i)(^|[\W_])(sample|trailer|featurette|behind[\W_]the[\W_]scenes)([\W_]|$)")
# An extra, not the film or episode itself (Jellyfin's own kinds of extra, by name or by its folder): two deleted
# scenes filed under one episode's number are never the same episode twice.
EXTRA_RE = re.compile(r"(?i)(^|[\W_])(deleted[\W_]scenes?|interviews?|bloopers?|gag[\W_]reel|outtakes?|extras?|bonus|"
                      r"making[\W_]of|commentary|featurettes?|behind[\W_]the[\W_]scenes|trailers?|shorts?|sample)([\W_]|$)")
EXTRA_DIRS = {"extras", "extra", "featurettes", "deleted scenes", "behind the scenes", "interviews", "scenes", "shorts",
              "trailers", "other", "bonus", "specials features", "special features"}
# The shrink's or the filing's work file: the new copy put in place a moment before the old one goes to the Trash.
# One left behind means that step was cut short; it is never a copy to keep or to throw away.
WORK_RE = re.compile(r"(?i)\.tidy-new(\.|$)")
OUTPUT_DIR = ".tdarr-output"
STAGING_DIR = ".tidy-staging"
# Tdarr records a file it was handed within seconds (it reads it first). One it still has no record of
# after this long never reached it (Tdarr was restarting, or its scan dropped it): it's handed again, up
# to HAND_TRIES times in all.
REHAND_AFTER = 20 * 60
HAND_TRIES = 3
# How long Shrink waits for Tdarr to record the videos it was handed, before saying which it has.
TAKE_WAIT = 30
# A staged video whose copy Tdarr couldn't put in place is tried again this long after the last try.
RETRY_COPY_AFTER = 20 * 60
# How long a video takes Tdarr: measured on the one it's on once this far in (its ETA steadies), and the
# last few kept, for roughly when all are done.
TOOK_FROM = 5
TOOK_KEPT = 20


def take_place(incoming, final, went):
    """The new copy gets its name, once what had it went to the Trash ([(where it was, where it is)]). If the rename
    fails (the drive unplugged, or the file held by another program), those come back under their names first."""
    try:
        os.replace(str(incoming), str(final))
    except OSError:
        for was, to in went:
            if to and Path(to).is_file() and not Path(was).exists():  # not the Recycle Bin, which doesn't say where
                try:
                    mc.move_file(to, was)
                except OSError as e:
                    mc.ui.warn("Couldn't put %s back from the Trash: %s" % (Path(was).name, e))
        raise


def estimate_saving(facts, size, target):
    """What a transcode usually saves: H.264 to HEVC about half, to AV1 about 60%; lossless audio
    and extra tracks a little more."""
    share = 0.0
    rank = mc.VIDEO_RANK.get(facts["video_codec"], 0)
    if rank < mc.VIDEO_RANK.get(target, 3):
        share = 0.6 if target == "av1" else 0.5
        if rank <= 1:
            share += 0.1
    if any(c in mc.LOSSLESS_AUDIO or c in ("pcm", "dts-hd ma") for c in facts["audio_codecs"]):
        share += 0.1
    if len(facts["audio_codecs"]) > 1:
        share += 0.03
    return int(size * min(share, 0.75))


def eta_seconds(eta):
    """Tdarr's ETA for a worker ("3:54:12", read from a real Tdarr 3.11) in seconds; None while it reads
    "Calc..." or anything else it can't say."""
    if not isinstance(eta, str) or not re.fullmatch(r"\d+(:\d{1,2}){1,2}", eta.strip()):
        return None
    total = 0
    for part in eta.strip().split(":"):
        total = total * 60 + int(part)
    return total


def minutes(seconds):
    return "%d min" % round((seconds or 0) / 60)


def _facts(rec):
    """A scan's record of a video, as media_facts gives it."""
    return {"duration": rec.get("duration") or 0, "height": rec.get("height") or 0,
            "video_codec": rec.get("codec") or "", "size": rec.get("size") or 0}


def _path_key(p):
    import unicodedata
    s = unicodedata.normalize("NFC", str(p).replace("\\", "/").rstrip("/"))
    return s.casefold() if mc.IS_WINDOWS else s


def nfo_genres(path):
    """The genres an .nfo lists, in order; a Kodi-style "Action / Adventure" is two."""
    import xml.etree.ElementTree as ET
    try:
        root = ET.parse(str(path)).getroot()
    except (ET.ParseError, OSError):
        return []
    out = []
    for g in root.findall("genre"):
        for part in re.split(r"\s*/\s*", (g.text or "").strip()):
            if part and part not in out:
                out.append(part)
    return out


def human(n):
    n = float(n or 0)
    for unit in ("bytes", "KB", "MB", "GB", "TB"):
        if abs(n) < 1000 or unit == "TB":
            return ("%d %s" % (n, unit)) if unit == "bytes" else ("%.1f %s" % (n, unit))
        n /= 1000.0


def glob_escape(s):
    return re.sub(r"([\[\]*?])", r"[\1]", s)


def safe_lang(s):
    s = re.sub(r"[^A-Za-z]", "", s).lower()
    return {"english": "en", "spanish": "es", "french": "fr", "german": "de", "italian": "it", "japanese": "ja",
            "portuguese": "pt", "russian": "ru", "chinese": "zh", "korean": "ko"}.get(s, s[:3] or "und")


# ------------------------------------------------------------------ release names
JUNK_RE = re.compile(r"(?i)[\s.\-_\[(]+(?:(?:19|20)\d{2}[\s.\-_\])]+)?(?:2160p|1080p|720p|576p|480p|4k|uhd|hdr10?\+?|dv|"
                     r"dolby[\s.]?vision|bluray|blu-ray|bdrip|brrip|web[\s.\-]?dl|webrip|web|hdtv|dvdrip|remux|x26[45]|"
                     r"h\.?26[45]|hevc|avc|av1|aac\d?(?:\.\d)?|ac3|eac3|ddp?\d?(?:\.\d)?|dts(?:-hd)?|truehd|atmos|"
                     r"10bit|8bit|proper|repack|extended|unrated|imax|multi|subbed|dubbed|hybrid|amzn|nf|dsnp|hmax|atvp)\b.*$")


def tidy_title(s):
    s = re.sub(r"^\[[^\]]*\]\s*", "", s)  # [Group] at the front
    s = re.sub(r"[._]+", " ", s)
    s = re.sub(r"\s*[\[(][^\])]*[\])]\s*$", "", s).strip()
    s = re.sub(r"\s+-\s*$", "", s)
    s = re.sub(r"\s+", " ", s).strip(" -([")
    if s and (s.islower() or s.isupper()):
        small = {"a", "an", "the", "and", "or", "of", "in", "on", "at", "to", "for", "by", "vs"}
        words = s.lower().split(" ")
        s = " ".join(w if (i and w in small) else w[:1].upper() + w[1:] for i, w in enumerate(words))
    return s
