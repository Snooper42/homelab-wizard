#!/usr/bin/env python3
"""
The engine movies_organizer.py and tv_organizer.py share: find the videos that waste space, hand
them to Tdarr's queue, and when Tdarr is done, check its copy, put it in place of the original,
align the subtitles to it, tell the media servers about that one folder, and put the original in
the Trash. New downloads are filed the same way ("Shrink & Strip"): a copy that's leaner than the
one in the library replaces it, a bloated one goes through Tdarr before it enters the library, and
a duplicate that's no better goes to the Trash.

Tdarr is set up with an output folder (<library>/.tdarr-output), so it never overwrites anything:
this engine moves the result into place only after checking it plays as long as the original and
is smaller. Tdarr's own queue and its nodes' worker limits decide how many transcode at once.

VideoEngine is put together from one file per job: video_scan.py (what each video is, duplicates),
video_run.py (hand to Tdarr, collect its copies), video_file.py (new downloads), video_genres.py
(genres and posters), video_names.py (files named as the library names them), with what they share in video_common.py.
"""
import time

import media_common as mc
# What the organizers and the tests use from the engine, kept here by name (video_common holds them).
from video_common import EXTRA_DIRS, EXTRA_RE, JUNK_RE, OUTPUT_DIR, RETRY_COPY_AFTER, SAMPLE_RE, WORK_RE, eta_seconds, human, nfo_genres, tidy_title
from video_file import VideoFile
from video_genres import VideoGenres
from video_names import VideoNames
from video_run import VideoRun
from video_scan import VideoScan

ui = mc.ui
__all__ = ["VideoEngine", "EXTRA_DIRS", "EXTRA_RE", "WORK_RE", "JUNK_RE", "OUTPUT_DIR", "RETRY_COPY_AFTER", "SAMPLE_RE", "eta_seconds", "human", "nfo_genres", "tidy_title"]


class VideoEngine(VideoGenres, VideoScan, VideoRun, VideoFile, VideoNames):
    kind = "video"  # movies or tv
    section = "video"

    # ------------------------------------------------------------------ what subclasses provide
    def destination(self, path, lib):
        """Where a new video belongs in the library, or None when its name can't be read."""
        raise NotImplementedError

    def same_item(self, dest):
        """Videos already in the library that are the same film or episode as dest."""
        raise NotImplementedError

    # ------------------------------------------------------------------ settings and state
    def __init__(self):
        self.state = None
        self.lib = None

    @property
    def keep_langs(self):
        return [l.lower() for l in (mc.cfg(self.section, "keep_languages") or mc.cfg("video", "keep_languages") or ["eng"])]

    @property
    def target(self):
        return (mc.cfg("tdarr", "codec") or "hevc").lower()

    def tdarr(self):
        url = mc.cfg("tdarr", "url")
        if not url:
            return None
        return mc.tdarr(url)

    def tdarr_library(self):
        return (mc.cfg("tdarr", "libraries") or {}).get(self.kind) or ""

    def tdarr_path(self, p):
        return mc.Servers.server_path(p, mc.cfg("tdarr", "path_map") or [])

    def tdarr_sees(self, p):
        """Whether Tdarr's container can open p: its path there is under a folder Tdarr mounts. A path
        that isn't (a library outside the media drive's films or TV folder) would be handed to Tdarr
        and never found by it, so it is said instead."""
        inside = [str(i).rstrip("/") for _, i in (mc.cfg("tdarr", "path_map") or [])]
        if not inside:
            return True
        tp = self.tdarr_path(p)
        return any(tp == i or tp.startswith(i + "/") for i in inside)

    def tdarr_unseen(self, paths):
        if not paths:
            return
        mounts = [mc.pretty_path(h) for h, inside in (mc.cfg("tdarr", "path_map") or [])
                  if str(inside).rstrip("/").endswith("/" + self.kind)]
        ui.warn("Tdarr can't open %s %s: its container sees %s alone, and this library is %s. Keep the %s "
                "library in that folder (MEDIA_ROOT in Settings is the drive it's on), then run this again"
                % (mc.fmt_n(len(paths)), "video" if len(paths) == 1 else "videos",
                   " and ".join(mounts) or "the media drive", mc.pretty_path(self.lib), self.kind))

    def load(self):
        self.lib = mc.library_dir(self.section)
        self.state = mc.load_state(self.kind, {"files": {}, "pending": {}, "freed": 0, "history": []})
        return self.state

    def save(self):
        mc.save_state(self.kind, self.state)

    def note(self, what, **data):
        h = self.state.setdefault("history", [])
        h.append(dict(when=time.strftime("%Y-%m-%dT%H:%M:%S"), what=what, **data))
        del h[:-200]

    # ------------------------------------------------------------------ status
    def status(self, as_json):
        lib = mc.expand(mc.cfg(self.section, "library"))
        st = mc.load_state(self.kind, {"files": {}, "pending": {}, "freed": 0, "history": []})
        counts = {}
        for r in st["files"].values():
            counts[r.get("status")] = counts.get(r.get("status"), 0) + 1
        td = self.tdarr()
        info = {"kind": self.kind, "library": str(lib) if lib else None, "found": bool(lib and lib.is_dir()),
                "counts": counts, "pending": len(st.get("pending") or {}), "freed": st.get("freed", 0),
                "tdarr": {"url": td.url if td else None, "library": self.tdarr_library() or None,
                          "up": bool(td and td.ok())},
                "history": (st.get("history") or [])[-20:]}
        if as_json or ui.events:
            print(__import__("json").dumps(info))
            return
        ui.title("%s library" % self.kind.title(), "status")
        ui.kv("Library", lib or "not set")
        for k, v in sorted(counts.items()):
            ui.kv(k or "?", mc.fmt_n(v))
        ui.kv("Freed so far", human(info["freed"]))
        ui.kv("Tdarr", ("%s (up)" if info["tdarr"]["up"] else "%s (not answering)") % info["tdarr"]["url"]
              if td else "not set up")
