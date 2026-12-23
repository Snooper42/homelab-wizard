"""What the tests of Tidy Up's engines share: a temporary home (Base), a video's ffprobe facts, an album's MusicBrainz release."""
import io
import json
import os
import shutil
import sys
import tempfile
import time
import unittest
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402


def facts_info(codec="h264", audio=("aac",), langs=("eng",), subs=(), duration=3600.0, size=4_000_000_000,
               height=1080, audio_bitrate=None, tags=None, chapters=0, art=0):
    streams = [{"codec_type": "video", "codec_name": codec, "width": 1920, "height": height}] if codec else []
    for c, l in zip(audio, list(langs) + ["eng"] * len(audio)):
        s = {"codec_type": "audio", "codec_name": c, "tags": {"language": l}}
        if audio_bitrate:
            s["bit_rate"] = str(audio_bitrate)
        streams.append(s)
    streams += [{"codec_type": "subtitle", "codec_name": "subrip", "tags": {"language": l}} for l in subs]
    streams += [{"codec_type": "video", "codec_name": "mjpeg", "disposition": {"attached_pic": 1}}] * art
    return {"streams": streams, "chapters": [{}] * chapters,
            "format": {"duration": str(duration), "size": str(size), "bit_rate": "8000000", "tags": tags or {}}}


class Base(unittest.TestCase):
    """A temporary home with a settings file, the Trash recorded instead of used, quiet output."""

    def setUp(self):
        # The real path, as the engines see it: a Mac's temp folder is /var behind /private/var,
        # and Windows' can be a short name (RUNNER~1).
        self.tmp = Path(os.path.realpath(tempfile.mkdtemp(prefix="tidy-test-")))
        self.home = self.tmp / "home"
        self.home.mkdir()
        self.env = mock.patch.dict(os.environ, {"HOME": str(self.home), "USERPROFILE": str(self.home),
                                                "XDG_DATA_HOME": str(self.home / ".local" / "share"),
                                                "HOMELAB_MEDIA_ALLOW_BATTERY": "1",
                                                "JELLYFIN_API_KEY": "jf-key"})
        self.env.start()
        self.out = io.StringIO()
        self.stdout = mock.patch.object(sys, "stdout", self.out)
        self.stdout.start()
        mc.ui.use_events()  # results come as JSON lines, as the app reads them
        self.lib = {k: self.tmp / "Hobbies" / k for k in ("music", "movies", "tv", "audiobooks", "books")}
        for p in self.lib.values():
            p.mkdir(parents=True)
        self.settings = {
            "reports_dir": str(self.tmp / "reports"),
            "music": {"library": str(self.lib["music"])},
            "movies": {"library": str(self.lib["movies"])},
            "tv": {"library": str(self.lib["tv"])},
            "audiobooks": {"library": str(self.lib["audiobooks"]), "bitrate": "64k"},
            "books": {"library": str(self.lib["books"])},
            "video": {"keep_languages": ["eng"]},
            "tdarr": {"url": "http://tdarr:8265", "codec": "hevc", "libraries": {"movies": "LIBM", "tv": "LIBT"},
                      "path_map": [[str(self.lib["movies"]), "/media/movies"], [str(self.lib["tv"]), "/media/tv"]]},
            "servers": {"jellyfin": {"url": "http://jf:8096", "kinds": ["movies", "tv"],
                                     "path_map": [[str(self.tmp / "Hobbies"), "/media"]]}},
            "inbox": {"folders": [str(self.tmp / "Downloads")], "settle_minutes": 5},
        }
        (self.tmp / "Downloads").mkdir()
        self.cfg_path = self.tmp / "homelab_media.json"
        self.cfg_path.write_text(json.dumps(self.settings))
        mc.load_settings(str(self.cfg_path))
        self.trashed = []
        self.trash_dir = self.tmp / "Trash"
        self.trash_dir.mkdir()

        def fake_trash(p, dry_run=False, by=None):
            p = Path(p)
            if not p.exists() or dry_run:
                return None
            self.trashed.append(str(p))
            dest = self.trash_dir / ("%d-%s" % (len(self.trashed), p.name))
            shutil.move(str(p), str(dest))
            return dest

        self.trash = mock.patch.object(mc, "trash", side_effect=fake_trash)
        self.trash.start()
        self.http = mock.patch.object(mc, "http_json", return_value={})
        self.http_mock = self.http.start()

    def tearDown(self):
        mock.patch.stopall()
        mc.ui.events = False
        self.env.stop()
        shutil.rmtree(str(self.tmp), ignore_errors=True)
        mc.mo.config.CFG = json.loads(json.dumps(mc.mo.DEFAULT_CONFIG))

    def touch(self, path, size=10, age=0):
        p = Path(path)
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(b"x" * size)
        if age:
            t = time.time() - age
            os.utime(str(p), (t, t))
            for d in p.parents:  # a finished download's folders stopped changing too
                if d == self.tmp:
                    break
                os.utime(str(d), (t, t))
        return p

    def results(self):
        return [json.loads(l) for l in self.out.getvalue().splitlines() if l.startswith("{") and '"result"' in l]


RUMOURS = "0e7f9bd8-ae28-3d16-8c3e-5b0c0c8e5a3d"


def rumours(tracks=(("Second Hand News", 163000), ("Dreams", 257000), ("Never Going Back Again", 134000)), discs=1):
    """A MusicBrainz release as /ws/2/release/<id>?inc=recordings+artist-credits answers it."""
    per = [tracks] * discs
    return {"id": RUMOURS, "title": "Rumours", "date": "1977-02-04",
            "artist-credit": [{"name": "Fleetwood Mac", "joinphrase": ""}],
            "media": [{"position": d, "format": "CD", "tracks": [
                {"id": "t%d-%d" % (d, i), "position": i, "title": t, "length": ms,
                 "recording": {"id": "r%d-%d" % (d, i), "title": t, "length": ms}}
                for i, (t, ms) in enumerate(ts, 1)]} for d, ts in enumerate(per, 1)]}
