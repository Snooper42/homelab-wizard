"""The inbox: the videos an album comes with (a music video, a disc's bonus). They are part of the album, never a film
to look up, and stand beside its songs once those are filed."""
from pathlib import Path

import media_common as mc
import music_tags
from inbox_classify import reads_like_music

ui = mc.ui

# A film is longer than this; a music video, an interview or a disc's bonus isn't.
SHORT = 40 * 60


def short(videos):
    """Whether every one is known to be short. One that can't be read is never called an album's."""
    try:
        lengths = [mc.media_facts(mc.ffprobe(v))["duration"] for v in videos]
    except RuntimeError:
        return False
    return bool(lengths) and all(0 < s < SHORT for s in lengths)


def videos_in(item):
    """The videos in a download's folder; [] when one is a link, which is Decypharr's."""
    videos = mc.walk_files(item, mc.VIDEO_EXT) if item.is_dir() else []
    return [] if any(v.is_symlink() for v in videos) else videos


def with_album(item, kinds):
    """classify's answer, and the videos that belong to the album in it: a film's folder with its soundtrack still has a
    film in it, and one song beside a video says nothing unless the name reads like a rip's."""
    if "music" not in kinds or "movies" not in kinds:
        return kinds, []
    videos = videos_in(item)
    if not (len(mc.walk_files(item, mc.MUSIC_EXT)) >= 3 or reads_like_music(item.name)) or not short(videos):
        return kinds, []
    return {k: v for k, v in kinds.items() if k != "movies"}, videos


def album_folder(item):
    """The library's folder for the album whose songs left this download: the one the record says they went to, else the
    only one of the artist and album its name says. None when neither tells."""
    lib = mc.expand(mc.cfg("music", "library"))
    if not lib or not lib.is_dir():
        return None
    entries = mc.filed_entries()
    undone = {e.get("undone") for e in entries}
    for e in reversed(entries):
        if e.get("kind") == "music" and e.get("from") == str(item) and e.get("files") and e.get("id") not in undone:
            to = Path(e["files"][0]).parent
            if to.is_dir() and mc.inside(to, [lib]):
                return to
    artist, album, _ = music_tags.parse_download_name(item.name)
    key = music_tags.plain_key
    if not (artist and album):
        return None
    folders = lambda d: [p for p in d.iterdir() if p.is_dir() and not p.is_symlink() and not mc.is_hidden(p)]
    fits = [a for by in folders(lib) if key(by.name) == key(artist) for a in folders(by) if key(a.name) == key(album)]
    return fits[0] if len(fits) == 1 else None


def left_behind(item, kinds):
    """(the album's folder, the videos) when all that's left of a download is what came with an album filed before."""
    if set(kinds) != {"movies"} or not item.is_dir():
        return None, []
    videos = videos_in(item)
    to = album_folder(item) if videos else None
    return (to, videos) if to and short(videos) else (None, [])


def put_beside(videos, to):
    """The videos, moved into the album's folder: where each one is now."""
    out = []
    for v in videos:
        if v.is_file():
            dst = mc.unique_path(Path(to) / v.name)
            mc.move_file(v, dst)
            out.append(str(dst))
    if out:
        ui.ok("Put %s beside the album's songs" % ("its video" if len(out) == 1 else "its %d videos" % len(out)))
    return out


def noted(entry, videos):
    """What I did today's line for the album, with its videos: Undo puts them back too."""
    put = put_beside(videos, Path(entry["files"][0]).parent)
    if put:
        entry["files"] = entry["files"] + put
        entry["did"] = entry["did"] + ["its video kept beside it" if len(put) == 1 else "its %d videos kept beside it" % len(put)]
    return entry
