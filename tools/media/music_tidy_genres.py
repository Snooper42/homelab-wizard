"""Genres: a smart playlist (.nsp) for each of yours, how many songs each holds (for Library's chart),
and a song's genre written as one of yours."""
import json

import media_common as mc
from music_tidy_common import mo, music_lib, need, ui



# ============================================================== smart playlists (.nsp)
def playlists(args):
    lib = music_lib(args)
    ui.title("Playlists", "one for each of your genres")
    folder = lib / (mc.cfg("music", "playlists_folder") or "Playlists")
    folder.mkdir(parents=True, exist_ok=True)
    written = []
    for name, _ in mo.GENRES:
        nsp = {
            "name": name,
            "comment": "Every song in %s. Made by Homelab Wizard; it fills itself as music is added." % name,
            "all": [{"is": {"genre": name}}],
            "sort": "albumartist",
            "order": "asc",
            "limit": 100000,
        }
        p = folder / (mc.safe_name(name.replace("&", "and")) + ".nsp")
        text = json.dumps(nsp, indent=2, ensure_ascii=False) + "\n"
        if not p.exists() or p.read_text(encoding="utf-8") != text:
            p.write_text(text, encoding="utf-8")
        written.append(p.name)
    for old in folder.glob("*.m3u"):  # the .m3u files these replace, if the homelab wrote them before
        if old.read_text(encoding="utf-8", errors="replace").startswith("#EXTM3U\n#HOMELAB"):
            mc.trash(old)
    ui.ok("%d smart playlists in %s" % (len(written), mc.pretty_path(folder)))
    told = mc.Servers().ping(folder, "music")
    ui.result(action="playlists", ok=True, folder=str(folder), playlists=written, told=told)


# ============================================================== genre counts (for Tidy Up's chart)
def genre_counts(args):
    """How many songs are in each of your genres, read from the songs' own tags (what Navidrome
    shows), each folded into one of yours as the organizer would. Changes nothing."""
    need(["mutagen"])
    lib = music_lib(args)
    files = mc.walk_files(lib, mo.AUDIO_EXT)
    ui.title("Genres", "how many songs are in each of yours")
    counts = {name: 0 for name, _ in mo.GENRES}
    other = 0
    with ui.progress(len(files), "Reading genres") as bar:
        for f in files:
            bar.update(note=f.name)
            g = genre_of(f)
            if g in counts:
                counts[g] += 1
            else:
                other += 1
    shown = {g: n for g, n in sorted(counts.items(), key=lambda kv: (-kv[1], kv[0])) if n}
    ui.ok("%s songs in %d of your genres" % (mc.fmt_n(len(files) - other), len(shown)))
    if other:
        ui.say("%s songs have no genre the organizer can place" % mc.fmt_n(other))
    ui.result(action="genre-counts", ok=True, songs=len(files), genres=shown, unplaced=other)


def genre_of(path):
    """A song's genre, folded into one of yours; None when its tags name none."""
    try:
        vals = mo.read_genre_fields(str(path)) or []
    except Exception:
        return None
    return mo.map_genre(vals)


def write_genre_fields(p, target):
    if mo.has_ape(str(p)):
        mo.strip_ape(str(p))
    mo.write_genre_fields(str(p), target)
