"""beets: its settings for a run, and running it on chosen songs.
"""

import os
import shutil
import subprocess
import sys
import time

from music_tags import VA


# ============================================================== beets
def has_module(name):
    import importlib.util
    try:
        return importlib.util.find_spec(name) is not None
    except Exception:
        return False


def write_beets_config(beetsdir, cleaned, offline, import_log):
    import yaml
    pillow = has_module("PIL")
    plugins = ["inline", "ftintitle"]
    if not offline:
        plugins += ["fetchart", "embedart", "lastgenre"]
        if has_module("beetsplug.musicbrainz"):
            plugins.insert(0, "musicbrainz")
        if shutil.which("fpcalc") and has_module("acoustid"):
            plugins.append("chroma")
    cfg = {
        "directory": str(cleaned),
        "library": str(beetsdir / "library.db"),
        "plugins": plugins,
        "threaded": True,
        "per_disc_numbering": True,
        "id3v23": True,
        "art_filename": "cover",
        "ui": {"color": False},
        # read everything handed over (staging names never start with a dot anyway)
        "ignore": ["._*", ".DS_Store", "*~", "System Volume Information", "lost+found"],
        "ignore_hidden": False,
        # beets' own defaults, plus: "...Album" becomes "…Album" (not a hidden "_..Album" folder)
        "replace": {r"^\.\.\.": "\u2026", r"\.\.\.$": "\u2026", r"[\\/]": "_", r"^\.": "_",
                    r"[\x00-\x1f]": "_", r'[<>:"\?\*\|]': "_", r"\.$": "_", r"\s+$": "", r"^\s+": "",
                    r"^-": "_"},
        "import": {
            "move": True, "copy": False, "write": True, "quiet": True, "quiet_fallback": "asis",
            "incremental": True, "resume": True, "timid": False, "group_albums": False,
            "duplicate_action": "keep", "languages": ["en"], "detail": False, "bell": False,
            "log": str(import_log),
        },
        "match": {
            "strong_rec_thresh": 0.04,
            # never auto-accept an online match whose track list doesn't line up
            # (stops deluxe/remaster/wrong-album matches)
            "max_rec": {"missing_tracks": "medium", "unmatched_tracks": "medium"},
            "preferred": {"media": ["Digital Media|File", "CD"], "original_year": True},
            "ignored_media": ["Data CD", "DVD", "DVD-Video", "Blu-ray", "HD-DVD", "VCD",
                              "SVCD", "UMD", "VHS"],
            "ignore_video_tracks": True,
        },
        "musicbrainz": {"genres": False},
        "ftintitle": {"auto": True, "drop": False},
        "fetchart": {"auto": False, "minwidth": 300, "cautious": False,
                     "sources": ["coverart", "itunes", "amazon", "albumart"]},
        "embedart": {"auto": False, "ifempty": True, "remove_art_file": False},
        "lastgenre": {"auto": False, "canonical": True, "count": 1, "source": "album",
                      "force": True, "whitelist": True, "prefer_specific": False},
        "item_fields": {
            "disc_and_track": "(u'%i-%02i ' % (disc, track) if disctotal > 1 else u'%02i ' % track) if track else u''",
            # "Album (2013)", matching the usual Artist/Album (Year) layout
            "album_dir": "(album or u'Unknown Album') + (u' (%i)' % year if year else u'')",
        },
        "paths": {
            "default": "%if{$albumartist,$albumartist,Unknown Artist}/"
                       "$album_dir%aunique{}/$disc_and_track%if{$title,$title,Track}",
            "comp": VA + "/$album_dir%aunique{}/$disc_and_track%if{$title,$title,Track}",
            "singleton": "%if{$artist,$artist,Unknown Artist}/Singles/%if{$title,$title,Track}",
        },
    }
    if pillow:
        cfg["fetchart"]["maxwidth"] = 1200
        cfg["embedart"]["maxwidth"] = 1200
    beetsdir.mkdir(parents=True, exist_ok=True)
    (beetsdir / "config.yaml").write_text(yaml.safe_dump(cfg, allow_unicode=True, sort_keys=False))


def genre_field():
    try:
        from beets.library import Item
        return "genres" if "genres" in Item._fields else "genre"
    except Exception:
        return "genre"


class Beets:
    """Runs beets quietly; everything it says goes to the details log in Downloads."""
    def __init__(self, sp):
        self.env = dict(os.environ, BEETSDIR=str(sp["beets"]))
        self.cmd = [sys.executable, "-c", "import sys; from beets.ui import main; sys.exit(main())"]
        self.details = sp["details"]

    def _header(self, args):
        return "\n%s  $ beet %s\n" % (time.strftime("%Y-%m-%d %H:%M:%S"), " ".join(args))

    def run(self, *args, check=False):
        r = subprocess.run(self.cmd + list(args), env=self.env, stdin=subprocess.DEVNULL,
                           stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
                           encoding="utf-8", errors="replace")
        if args and args[0] != "ls":
            try:
                with open(str(self.details), "a", encoding="utf-8") as f:
                    f.write(self._header(args) + r.stdout)
            except OSError:
                pass
        if check and r.returncode != 0:
            raise RuntimeError("beet %s failed: %s" % (args[0], r.stdout.strip()[-500:]))
        return r

    def lines(self, *args):
        return [l for l in self.run(*args, check=True).stdout.splitlines() if "\t" in l]

    def run_watching(self, args, done_fn, bar):
        """Run a long beets command, moving the progress bar as files get organized."""
        with open(str(self.details), "a", encoding="utf-8") as f:
            f.write(self._header(args))
            f.flush()
            p = subprocess.Popen(self.cmd + list(args), env=self.env, stdin=subprocess.DEVNULL,
                                 stdout=f, stderr=subprocess.STDOUT)
            try:
                while p.poll() is None:
                    time.sleep(1.5)
                    bar.update(done=done_fn())
            except KeyboardInterrupt:
                p.wait()
                raise
            bar.update(done=done_fn())
        return p.returncode


def id_query(ids):
    q = []
    for i in ids:
        q += ["id:%s" % i, ","]
    return q[:-1]


def chunks(xs, n=200):
    for i in range(0, len(xs), n):
        yield xs[i:i + n]
