"""
What a file holds (ffprobe), whether a new copy is better than the old, and lining subtitles up with a video.

Part of media_common, which imports it back: the engines use it as mc.<name>. It reaches
what media_common has through mc too, so a test that patches mc.<name> reaches every caller.
"""
import json
import os
from pathlib import Path

import media_common as mc

ui = mc.ui


# ============================================================== ffprobe
VIDEO_RANK = {"av1": 4, "hevc": 3, "h265": 3, "vp9": 3, "h264": 2, "avc": 2, "vc1": 1, "mpeg4": 1,
              "msmpeg4v3": 1, "mpeg2video": 1, "wmv3": 1, "mpeg1video": 0}
AUDIO_RANK = {"opus": 4, "aac": 3, "vorbis": 3, "eac3": 3, "ac3": 2, "mp3": 2, "dts": 1, "truehd": 0,
              "flac": 0, "alac": 0, "mlp": 0, "wmalossless": 0}
LOSSLESS_AUDIO = {"flac", "alac", "truehd", "mlp", "wmalossless", "ape", "wavpack", "tta"}


def ffprobe(path):
    tool = mc.which("ffprobe", mc.cfg("tools", "ffprobe"))
    if not tool:
        raise RuntimeError("ffprobe isn't installed (it comes with ffmpeg)")
    r = mc.run([tool, "-v", "error", "-print_format", "json", "-show_format", "-show_streams", str(path)], timeout=120)
    if r.returncode != 0:
        raise RuntimeError("ffprobe can't read %s: %s" % (Path(path).name, r.stderr.strip()[-200:]))
    return json.loads(r.stdout or "{}")


def _lang(s):
    return ((s.get("tags") or {}).get("language") or "und").lower()


def media_facts(info):
    """The parts of ffprobe's answer the engines decide with."""
    streams = info.get("streams") or []
    fmt = info.get("format") or {}
    video = [s for s in streams if s.get("codec_type") == "video" and not (s.get("disposition") or {}).get("attached_pic")]
    audio = [s for s in streams if s.get("codec_type") == "audio"]
    subs = [s for s in streams if s.get("codec_type") == "subtitle"]
    v = video[0] if video else {}
    codec = (v.get("codec_name") or "").lower()
    if codec == "pcm" or codec.startswith("pcm_"):
        codec = "pcm"
    a_codecs = []
    for s in audio:
        c = (s.get("codec_name") or "").lower()
        if c.startswith("pcm_"):
            c = "pcm"
        if c == "dts" and "MA" in (s.get("profile") or ""):
            c = "dts-hd ma"
        a_codecs.append(c)
    try:
        duration = float(fmt.get("duration") or v.get("duration") or 0)
    except ValueError:
        duration = 0.0
    try:
        size = int(fmt.get("size") or 0)
    except ValueError:
        size = 0
    try:
        bitrate = int(fmt.get("bit_rate") or 0)
    except ValueError:
        bitrate = 0
    a0 = audio[0] if audio else {}
    try:
        a_bitrate = int(a0.get("bit_rate") or 0) or (bitrate if not video else 0)
    except ValueError:
        a_bitrate = 0
    return {
        "video_codec": codec, "width": int(v.get("width") or 0), "height": int(v.get("height") or 0),
        "audio_codecs": a_codecs, "audio_langs": [mc._lang(s) for s in audio],
        "sub_langs": [mc._lang(s) for s in subs], "duration": duration, "size": size, "bitrate": bitrate,
        "audio_bitrate": a_bitrate, "audio_codec": a_codecs[0] if a_codecs else "",
        "embedded_art": sum(1 for s in streams if (s.get("disposition") or {}).get("attached_pic")),
        "tags": {k.lower(): v for k, v in (fmt.get("tags") or {}).items()},
        "chapters": len(info.get("chapters") or []),
    }


def bloat_reasons(facts, keep_langs=None, target="hevc"):
    """Why a video wastes space (empty: it's already lean). keep_langs: audio/subtitle languages to keep."""
    keep = {l.lower() for l in (keep_langs or ["eng"])} | {"und", "zxx", "mul"}
    reasons = []
    vr = mc.VIDEO_RANK.get(facts["video_codec"], 0)
    if facts["video_codec"] and vr < mc.VIDEO_RANK.get(target, 3):
        reasons.append("video is %s (%s is about half the size)" % (facts["video_codec"].upper(), target.upper()))
    heavy = [c for c in facts["audio_codecs"] if c in mc.LOSSLESS_AUDIO or c in ("pcm", "dts-hd ma")]
    if heavy:
        reasons.append("uncompressed or lossless audio (%s)" % ", ".join(sorted(set(heavy))))
    foreign = [l for l in facts["audio_langs"] if l not in keep]
    if foreign and len(facts["audio_langs"]) > 1:
        reasons.append("%d extra audio track%s (%s)" % (len(foreign), "" if len(foreign) == 1 else "s",
                                                     ", ".join(sorted(set(foreign)))))
    extra_subs = [l for l in facts["sub_langs"] if l not in keep]
    if extra_subs:
        reasons.append("%d extra subtitle track%s" % (len(extra_subs), "" if len(extra_subs) == 1 else "s"))
    return reasons


def same_cut(new, old):
    """The same film or episode by its length: within two minutes, or 5% (not another cut, or a sample)."""
    return not (old["duration"] and new["duration"] and abs(new["duration"] - old["duration"]) > max(120, 0.05 * old["duration"]))


def video_more_efficient(new, old):
    """Shrink & Strip: True when the inbound copy of the same film/episode costs less space for at
    least the same picture: a newer codec (AV1 > HEVC > H.264), or the same codec and smaller."""
    if not mc.same_cut(new, old):
        return False  # a different cut, or a sample: not the same thing
    if new["height"] and old["height"] and new["height"] < old["height"] * 0.7:
        return False  # 720p is smaller than 2160p, but it isn't better
    nr, orank = mc.VIDEO_RANK.get(new["video_codec"], 0), mc.VIDEO_RANK.get(old["video_codec"], 0)
    if nr != orank:
        return nr > orank and (not old["size"] or new["size"] <= old["size"] * 1.1)
    return bool(new["size"] and old["size"] and new["size"] < old["size"] * 0.95)


def audio_more_efficient(new, old, min_lossy_kbps=192):
    """Shrink & Strip for songs: high-quality Opus/AAC beats a massive FLAC; otherwise smaller wins
    at the same codec. A low-bitrate file never replaces a better one."""
    nc, oc = new["audio_codec"], old["audio_codec"]
    nk, ok_ = (new["audio_bitrate"] or 0) // 1000, (old["audio_bitrate"] or 0) // 1000
    if nc in mc.LOSSLESS_AUDIO and oc in mc.LOSSLESS_AUDIO:
        return bool(new["size"] and old["size"] and new["size"] < old["size"] * 0.95)
    if nc in mc.LOSSLESS_AUDIO:
        return False  # lossless in, lossy already here: the library copy is the lean one
    good = nk >= (min_lossy_kbps if nc != "opus" else min(min_lossy_kbps, 128))
    if oc in mc.LOSSLESS_AUDIO:
        return good
    if not good or nk < ok_ * 0.8:
        return False
    nr, orank = mc.AUDIO_RANK.get(nc, 1), mc.AUDIO_RANK.get(oc, 1)
    if nr != orank:
        return nr > orank
    return bool(new["size"] and old["size"] and new["size"] < old["size"] * 0.95)


def same_length(a, b, tolerance=2.0):
    return abs(a - b) <= max(tolerance, 0.005 * max(a, b))


# ============================================================== subtitles
def sync_subtitles(video, subs=None):
    """Align sidecar subtitles to the (new) audio with ffsubsync, or alass when that's what's
    installed, so a transcode never leaves them drifting. Returns how many were aligned."""
    video = Path(video)
    if subs is None:
        subs = sorted(p for p in video.parent.iterdir()
                      if p.suffix.lower() in (".srt", ".ass", ".ssa") and p.name.startswith(video.stem))
    fss = mc.which("ffsubsync", mc.cfg("tools", "ffsubsync"))
    alass = None if fss else (mc.which("alass-cli", mc.cfg("tools", "alass")) or mc.which("alass"))
    if not (fss or alass):
        if subs:
            ui.warn("ffsubsync isn't installed, so %d subtitle file%s kept their old timing" % (len(subs), "" if len(subs) == 1 else "s"))
        return 0
    done = 0
    for s in subs:
        out = s.with_name(s.stem + ".tidy-sync" + s.suffix)
        cmd = [fss, str(video), "-i", str(s), "-o", str(out)] if fss else [alass, str(video), str(s), str(out)]
        try:
            r = mc.run(cmd, timeout=1800)
        except RuntimeError as e:
            ui.warn("Couldn't align %s: %s" % (s.name, e))
            continue
        if r.returncode == 0 and out.is_file() and out.stat().st_size > 0:
            os.replace(str(out), str(s))
            done += 1
        else:
            if out.exists():
                out.unlink()
            ui.to_log("NOTE   subtitle alignment failed for %s: %s" % (s, (r.stderr or r.stdout)[-300:]))
    return done
