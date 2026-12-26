"""explicit: the albums whose name says they're the clean version, and each swapped for the explicit one from Soulseek.

A copy goes in only when every song of the album is in it, at its length, and it isn't the clean one again: it says it's
explicit, or it sounds different where words were taken out. It takes the clean song's tags, place and name; the clean
songs go to the Trash, and Undo puts them back."""
import array
import contextlib
import math
import os
import re
import shutil
import signal
import subprocess
import sys
import threading
import time
from collections import defaultdict
from pathlib import Path

import media_common as mc
import soulseek
from music_docker import keep_awake
from music_songs import WAS_CLEAN
from music_tidy_common import music_lib, need, ui
from music_tidy_lyrics import lyrics

SONGS = {".mp3", ".m4a", ".flac", ".ogg", ".opus"}
# Only as a label: "SOUR (Clean)", "evermore (deluxe, clean)", never "Come Clean".
CLEAN = re.compile(r"(?i)[(\[](?:[^()\[\]]*[\s,;/])?(?:clean|censored|edited)(?: version)?\s*(?:[,;/][^()\[\]]*)?[)\]]")
# Where a song says which version its album is, as Navidrome shows beside the album's name.
VERSION = {"ALBUMVERSION", "MUSICBRAINZ_ALBUMCOMMENT", "MUSICBRAINZ ALBUM COMMENT"}
KEPT = ("title", "artist", "albumartist", "date", "originaldate", "tracknumber", "discnumber", "genre", "composer",
        "compilation", "artistsort", "albumartistsort", "titlesort", "musicbrainz_artistid", "musicbrainz_albumartistid",
        "musicbrainz_releasegroupid")
STATE = "music_explicit"
COPIES = 5             # copies of one album tried in one run
LONGEST_RUN = 2 * 3600  # it holds the libraries: what's left waits for the next run
DAY = 86400


def without_label(name):
    """The name without its clean label; what else its brackets say (deluxe) stays."""
    def rest(m):
        said = [w.strip() for w in re.split(r"[,;/]", m.group(0)[1:-1])]
        said = [w for w in (re.sub(r"(?i)\s*\b(clean|censored|edited)( version)?$", "", w) for w in said) if w]
        return "(%s)" % ", ".join(said) if said else ""
    return re.sub(r"\s{2,}", " ", CLEAN.sub(rest, name)).strip() or name


# ============================================================== reading songs
def _text(v):
    v = getattr(v, "text", v)
    v = v[0] if isinstance(v, (list, tuple)) and v else v
    return bytes(v).decode("utf-8", "replace") if isinstance(v, (bytes, bytearray)) else str(v or "")


def _bare(key):
    k = str(key)
    for prefix in ("TXXX:", "----:com.apple.iTunes:"):
        if k.upper().startswith(prefix.upper()):
            k = k[len(prefix):]
    return k.upper()


def album_of(path):
    """(artist, album, what else it says of its version), or None for a song that can't be read."""
    import mutagen
    try:
        easy, full = mutagen.File(str(path), easy=True), mutagen.File(str(path))
        if easy is None or not easy.tags:
            return None

        def get(k):
            try:
                return ((easy.tags.get(k) or [""])[0] or "").strip()
            except KeyError:
                return ""
        said = sorted({_text(full.tags[k]).strip() for k in full.tags.keys() if _bare(k) in VERSION} - {""})
        if not CLEAN.search(" ".join([get("album")] + ["(%s)" % s for s in said])) and any(_bare(k) == WAS_CLEAN for k in full.tags.keys()):
            said.append("clean")  # Library took the word off its name, and kept that it is
        return get("albumartist") or get("artist"), get("album"), ", ".join(said)
    except Exception:
        return None


def song(path):
    """What the swap goes by: {p, tags, len, advice}. advice: 1 says it's explicit, 2 says it's clean, 0 says neither."""
    import mutagen
    f, tags = mutagen.File(str(path), easy=True), {}
    for k in KEPT + ("album",):
        try:
            v = [str(x) for x in (f.tags or {}).get(k) or [] if str(x).strip()]
        except KeyError:
            v = []
        if v:
            tags[k] = v
    full = mutagen.File(str(path)).tags or {}
    says = [_text(full[k]) for k in full.keys() if _bare(k) in ("ITUNESADVISORY", "RTNG")]
    return {"p": str(path), "tags": tags, "len": f.info.length, "advice": 2 if "2" in says else 1 if {"1", "4"} & set(says) else 0}


def clean_albums(lib):
    """[{artist, album (without the label), shown, songs}] whose name or version says clean. A song unchanged since the
    last look isn't read again."""
    state = mc.load_state(STATE, {}) or {}
    known, seen, albums = state.get("songs") or {}, {}, defaultdict(list)
    files = mc.walk_files(lib, SONGS)
    with ui.progress(len(files), "Reading albums") as bar:
        for f in files:
            bar.update(note=f.name)
            try:
                st = f.stat()
            except OSError:
                continue
            rel, mark = f.relative_to(lib).as_posix(), [st.st_size, st.st_mtime_ns]
            old = known.get(rel)
            says = old["says"] if old and old.get("mark") == mark else album_of(f)
            seen[rel] = {"mark": mark, "says": says}
            if says and says[1]:
                artist, album, version = says
                shown = album + (" (%s)" % version if version else "")
                if CLEAN.search(shown):
                    albums[artist, shown].append((without_label(album), f))
        bar.summary = "Read %s songs" % mc.fmt_n(len(files))
    state["songs"] = seen
    mc.save_state(STATE, state)
    return [{"artist": a, "shown": s, "album": v[0][0], "songs": sorted(f for _, f in v)} for (a, s), v in sorted(albums.items())]


# ============================================================== is it another version?
def loudness(pcm, hop=400):
    """How loud each 50 ms is, in dB (8 kHz, 16-bit, one channel)."""
    a = array.array("h")
    a.frombytes(pcm[:len(pcm) // 2 * 2])
    if sys.byteorder == "big":
        a.byteswap()
    return [10 * math.log10(sum(x * x for x in a[i:i + hop]) / hop + 30) for i in range(0, len(a) - hop, hop)]


def heard(path):
    """A song as sound, the voices' range only; None where it can't be decoded."""
    cmd = [mc.which("ffmpeg", mc.cfg("tools", "ffmpeg")), "-v", "error", "-i", str(path), "-vn", "-af", "highpass=f=400,lowpass=f=3400",
           "-ac", "1", "-ar", "8000", "-f", "s16le", "-"]
    try:
        r = subprocess.run(cmd, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, timeout=180)
    except (OSError, subprocess.TimeoutExpired):
        return None
    return loudness(r.stdout) if r.returncode == 0 and len(r.stdout) > 80000 else None


def differences(a, b):
    """How many moments one has and the other hasn't: words taken out or put back. None when they aren't the same recording."""
    def fit(lag, step):
        xs = [(a[i], b[i + lag]) for i in range(max(0, -lag), min(len(a), len(b) - lag), step)]
        if len(xs) < 100:
            return -1
        ma, mb = sum(x for x, _ in xs) / len(xs), sum(y for _, y in xs) / len(xs)
        va, vb = sum((x - ma) ** 2 for x, _ in xs), sum((y - mb) ** 2 for _, y in xs)
        return sum((x - ma) * (y - mb) for x, y in xs) / math.sqrt(va * vb) if va and vb else -1
    lag = max(range(-160, 161), key=lambda n: fit(n, 7))
    if fit(lag, 1) < 0.6:
        return None
    pairs = [(a[i], b[i + lag]) for i in range(max(0, -lag), min(len(a), len(b) - lag))]
    level = sorted(x - y for x, y in pairs)[len(pairs) // 2]
    loud = sorted(max(x, y + level) for x, y in pairs)[len(pairs) // 2] - 12
    n = run = 0
    for x, y in pairs:
        run = run + 1 if abs(x - y - level) > 7 and max(x, y + level) > loud else 0
        n += run == 3
    return n


def why_not(tracks, new, says):
    """Why a downloaded copy isn't the explicit album, or ""."""
    marked = says
    for t in tracks:
        try:
            x = song(new[t["p"]])
        except Exception:
            return "a song is broken"
        if abs(x["len"] - t["len"]) > soulseek.LENGTH_APART:
            return "a song has another length"
        if x["advice"] == 2:
            return "it's the clean one too"
        marked = marked or x["advice"] == 1
    found = told = 0
    for t in tracks:
        a, b = heard(t["p"]), heard(new[t["p"]])
        if a is None or b is None:
            continue
        n = differences(a, b)
        if n is None:
            return "a song is another recording"
        told, found = told + 1, found + min(n, 5)
    if found >= 3 or marked:
        return ""
    return "it sounds the same as the clean one" if told else "it doesn't say whether it's explicit"


# ============================================================== the swap
@contextlib.contextmanager
def unbroken():
    """A Stop pressed inside waits until the end of it: an album is never left half swapped."""
    if threading.current_thread() is not threading.main_thread():
        yield
        return
    pressed = []
    was = signal.signal(signal.SIGINT, lambda *_: pressed.append(1))
    try:
        yield
    finally:
        signal.signal(signal.SIGINT, was)
    if pressed:
        raise KeyboardInterrupt


def _cover(path):
    import mutagen
    from mutagen.id3 import ID3
    from mutagen.mp4 import MP4Cover
    f = mutagen.File(str(path))
    t = f.tags if f is not None else None
    if isinstance(t, ID3):
        x = next(iter(t.getall("APIC")), None)
        return (x.data, x.mime) if x else None
    if t and "covr" in t and t["covr"]:
        return bytes(t["covr"][0]), "image/png" if t["covr"][0].imageformat == MP4Cover.FORMAT_PNG else "image/jpeg"
    pics = getattr(f, "pictures", None)
    return (pics[0].data, pics[0].mime) if pics else None


def dress(new, old, tmp, album):
    """The new song as a file of its own beside the old one: the old one's tags, a cover, and marked explicit."""
    import mutagen
    from mutagen.id3 import APIC, TXXX
    from mutagen.mp4 import MP4, MP4Cover
    tags, pic = dict(old["tags"]), _cover(new) or _cover(old["p"])
    tags["album"] = [album]
    tags["title"] = [without_label(x) for x in tags["title"]]
    shutil.copyfile(str(new), str(tmp))
    f = mutagen.File(str(tmp))
    long = f.info.length
    if f.tags is not None:
        f.delete()
    f = mutagen.File(str(tmp), easy=True)
    if f.tags is None:
        f.add_tags()
    for k, v in tags.items():
        try:
            f.tags[k] = v
        except (KeyError, ValueError):
            pass  # not every format has a place for it
    f.save()
    f = mutagen.File(str(tmp))
    if isinstance(f, MP4):
        f.tags["rtng"] = [1]
        if pic:
            f.tags["covr"] = [MP4Cover(pic[0], MP4Cover.FORMAT_PNG if "png" in pic[1] else MP4Cover.FORMAT_JPEG)]
    else:
        f.tags.add(TXXX(encoding=3, desc="ITUNESADVISORY", text=["1"]))
        if pic:
            f.tags.add(APIC(encoding=3, mime=pic[1], type=3, desc="Cover", data=pic[0]))
    f.save()
    now = song(tmp)
    if abs(now["len"] - long) > 1 or any(now["tags"].get(k) != tags[k] for k in ("title", "album", "artist") if k in tags):
        raise RuntimeError("the album's names didn't take")


def swap(tracks, new, album, put):
    """All of an album's songs made ready first, then put in place and added to put. One that can't be, and nothing
    changes."""
    ready = []
    try:
        for n, t in enumerate(tracks):
            old, ext = Path(t["p"]), Path(new[t["p"]]).suffix.lower()
            to = old.with_suffix(ext)
            if to.name.lower() != old.name.lower() and os.path.lexists(str(to)):
                raise RuntimeError("a song with that name is there already")
            tmp = old.with_name(".explicit-%d%s" % (n, ext))
            ready.append((tmp, old, to))
            dress(new[t["p"]], t, tmp, album)
        with unbroken():
            done = []
            try:
                for tmp, old, to in ready:
                    at = mc.trash(old, by=to)
                    done.append((old, to, at))
                    os.replace(str(tmp), str(to))
            except Exception:
                for old, to, at in reversed(done):
                    # In Windows' Recycle Bin (it doesn't say where): the new song stays.
                    if at and Path(at).name != "$Recycle.Bin" and Path(at).exists():
                        if to.exists():
                            to.unlink()
                        shutil.move(str(at), str(old))
                raise
            put += [to for _, _, to in ready]
    finally:
        for tmp, _, _ in ready:
            if tmp.exists():
                tmp.unlink()


def tracks_of(album):
    out = []
    for f in album["songs"]:
        try:
            t = song(f)
        except Exception:
            return None
        if not t["tags"].get("title"):
            return None
        n = re.match(r"\d+", (t["tags"].get("tracknumber") or [""])[0])
        out.append(dict(t, title=t["tags"]["title"][0], n=int(n.group()) if n else -1))
    return out


def one(album, book, note, put):
    """Swaps one album, its new songs added to put: "", or why not."""
    tracks = tracks_of(album)
    if not tracks:
        return "Its songs can't be read"
    note("%s: looking on Soulseek" % album["album"])
    copies, answers = soulseek.offers(album["artist"], album["album"], tracks)
    if not answers:
        return "Soulseek shows nothing for it"

    def name(c):
        return "%s|%s" % (c["user"], c["folder"])
    copies = [c for c in copies if name(c) not in book["bad"]]
    if not copies:
        return "Nobody shares a whole one now"
    # Who didn't send within a day comes last.
    copies.sort(key=lambda c: time.time() - book["slow"].get(name(c), 0) < DAY)
    for c in copies[:COPIES]:
        with soulseek.Fetch(c, lambda n, of: note("%s: %d of %d songs" % (album["album"], n, of))) as got:
            if not got.songs:
                book["slow"][name(c)] = time.time()
                continue
            note("%s: comparing" % album["album"])
            why = why_not(tracks, got.songs, c["says"])
            if not why:
                swap(tracks, got.songs, album["album"], put)
                return ""
            ui.to_log("NOTE   not this copy of %s: %s" % (album["album"], why))
            book["bad"].append(name(c))
    return "None of the copies was right"


def explicit(args):
    need(["mutagen"])
    lib = music_lib(args)
    apply = args.apply or args.yes
    ui.title("Explicit albums", "the clean ones swapped" if apply else "which are the clean version")
    found = clean_albums(lib)
    left = [{"artist": a["artist"], "album": a["album"], "songs": len(a["songs"])} for a in found]
    if not apply or not found:
        ui.ok("%s clean %s" % (mc.fmt_n(len(found)) if found else "No", "album" if len(found) == 1 else "albums"))
        return ui.result(action="explicit", ok=True, swapped=0, clean=left)
    if not mc.which("ffmpeg", mc.cfg("tools", "ffmpeg")):
        mc.die("ffmpeg isn't installed: it compares the songs.")
    soulseek.ready()
    keep_awake()
    state = mc.load_state(STATE, {}) or {}
    book = {"bad": state.get("bad") or [], "slow": state.get("slow") or {}}
    songs, stopped, start = [], False, time.time()
    with ui.progress(len(found), "Finding explicit albums") as bar:
        try:
            for i, album in enumerate(found):
                if time.time() - start > LONGEST_RUN:
                    break
                had = len(songs)
                try:
                    left[i]["why"] = one(album, book, lambda s: bar.update(0, note=s), songs)
                except mc.Expected:
                    raise
                except (RuntimeError, OSError) as e:
                    ui.to_log("NOTE   %s: %s" % (album["album"], e))
                    left[i]["why"] = "Couldn't be swapped"
                finally:
                    left[i]["done"] = len(songs) > had  # a Stop during the swap waits for it: it counts
                bar.update()
        except KeyboardInterrupt:
            stopped = True  # what was swapped is told, and its Undo stays
        except mc.Expected as e:
            if not songs:
                raise
            ui.warn(str(e))
        finally:
            state = mc.load_state(STATE, {}) or {}
            now = time.time()
            state.update(bad=book["bad"][-500:], slow={k: v for k, v in book["slow"].items() if now - v < DAY})
            mc.save_state(STATE, state)
    swapped = sum(1 for x in left if x.get("done"))
    left = [{k: v for k, v in x.items() if k != "done"} for x in left if not x.get("done")]
    ui.ok("%s explicit now" % ("1 album is" if swapped == 1 else "%s albums are" % (mc.fmt_n(swapped) if swapped else "No")))
    if left:
        ui.say("%s still clean" % mc.fmt_n(len(left)))
    told = []
    if songs:
        servers = mc.Servers()
        for f in sorted({str(p.parent) for p in songs}):
            servers.ping(f, "music")
        told = servers.sent
        if not stopped and mc.cfg("lyrics", "on_new_music", True) is not False:
            lyrics(args, files=songs)
    ui.result(action="explicit", ok=True, swapped=swapped, songs=len(songs), clean=left, stopped=stopped, told=told)
