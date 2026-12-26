"""names: film and episode files on the drive that still have their download's name, given the library's.

  Heat.1995.1080p.BluRay.x264-GRP.mkv   →  Heat (1995).mkv
  the.bear.s01e02.hands.1080p.web.mkv   →  The Bear - S01E02 - Hands.mkv

A file takes its name from the folder it's already in, and only where the file's own name agrees with it: nothing
moves to another folder, and one that says something else is left alone. What goes with it (subtitles, .nfo, pictures)
is renamed with it. A streamed film's link (.strm) keeps its release's name: that's how a dropped one is found again.
A look changes nothing; Undo puts the old names back (trash_restore.py)."""
import hashlib
import os

import media_common as mc
import video_arr
from video_common import EXTRA_DIRS, EXTRA_RE, WORK_RE

ui = mc.ui
SHOWN = 400


def row_id(kind, rel):
    return hashlib.sha1(("%s\n%s" % (kind, rel)).encode("utf-8", "surrogatepass")).hexdigest()[:12]


def beside(video):
    """Its files: those with its name and an ending of their own (.en.srt, .nfo, -poster.jpg)."""
    stem = video.stem
    return sorted(p for p in video.parent.iterdir() if p != video and p.is_file() and not p.is_symlink() and p.name.startswith(stem)
                  and p.name[len(stem):][:1] in (".", "-") and p.suffix.lower() not in mc.VIDEO_EXT)


class VideoNames:
    # ------------------------------------------------------------------ what subclasses provide
    def proper_name(self, video, others):
        """The name this file should have, without its ending: "" when it's right already, None when it can't be
        told for sure. others are the videos in its folder."""
        raise NotImplementedError

    def untidy(self):
        """([{id, name, to, at, _from, _to}], how many were left because their name says something else)."""
        here, rows, unsure = {}, [], 0
        for p in self.videos():
            if not p.is_symlink() and not WORK_RE.search(p.name):
                here.setdefault(p.parent, []).append(p)
        for folder, videos in sorted(here.items(), key=lambda kv: str(kv[0])):
            if folder.name.casefold() in EXTRA_DIRS:
                continue
            main = [p for p in videos if not EXTRA_RE.search(p.stem) or len(videos) == 1]
            want = {}
            for p in main:
                name = self.proper_name(p, main)
                if name is None:
                    unsure += 1
                elif name and mc.nfc(name) != mc.nfc(p.stem):
                    want.setdefault(mc.name_key(name), []).append((p, name))
            for same in want.values():
                p, name = same[0]
                to = p.with_name(name + p.suffix.lower())
                if len(same) > 1 or to.exists() and not mc._same_file(p, to):
                    unsure += len(same)  # two files for one name: which is which is a person's to say
                    continue
                rel = p.relative_to(self.lib).as_posix()
                rows.append({"id": row_id(self.kind, rel), "name": p.name, "to": to.name, "at": folder.relative_to(self.lib).as_posix(),
                             "_from": p, "_to": to})
        return rows, unsure

    def rename_one(self, row):
        """Whether the file has its new name now, and what goes with it."""
        import trash_restore
        src, to = row["_from"], row["_to"]
        if (self.state["files"].get(str(src)) or {}).get("status") == "queued":
            raise OSError("Tdarr is working on it")
        pairs = [(src, to)] + [(s, s.with_name(to.stem + s.name[len(src.stem):])) for s in beside(src)]
        for a, b in pairs:
            if b.exists() and not mc._same_file(a, b):
                if a is src:
                    raise OSError("another file has that name")
                continue  # another file has that name: this one keeps its own
            trash_restore.note_moved(a, b)
            os.rename(str(a), str(b))
        rec = self.state["files"].pop(str(src), None)
        if rec is not None:
            self.state["files"][str(to)] = rec
        self.note("renamed", path=str(to), was=src.name)
        return to.is_file()

    def names(self, ids=(), apply=False):
        self.load()
        ui.title("%s names" % self.kind.title(), "tidying" if apply else "looking")
        rows, unsure = self.untidy()
        done, failed, folders, stopped, stuck = 0, 0, set(), False, []
        arr, why = video_arr.ArrFiles(self.kind, self.lib), ""
        if apply:
            by_title = {}
            for r in rows:
                if not ids or r["id"] in ids:
                    by_title.setdefault(r["_from"].relative_to(self.lib).parts[0], []).append(r)
            with ui.progress(sum(map(len, by_title.values())), "Renaming") as bar:
                try:
                    for asked in by_title.values():
                        try:
                            arr.before([(r["_from"], r["_to"]) for r in asked])
                        except video_arr.Unanswered as e:
                            why = str(e)
                            break  # renamed now, it would count them as poor copies and fetch them again
                        for r in asked:
                            try:
                                ok = self.rename_one(r)
                            except OSError as e:
                                ok = False
                                stuck.append({"id": r["id"], "name": r["name"], "why": e.strerror or str(e)})
                                ui.to_log("NOTE   %s: %s" % (r["name"], e))
                            done, failed = done + ok, failed + (not ok)
                            if ok:
                                folders.add(r["_to"])
                            bar.update(note=r["to"])
                        self.save()
                        arr.after()
                except KeyboardInterrupt:
                    stopped = True  # what's done is told, and its Undo stays
            self.save()
            servers = mc.Servers()
            for p in sorted(folders, key=str):
                servers.ping(p, self.kind)
            rows, unsure = self.untidy()
        waiting = arr.after()
        if why:
            ui.warn("%s: nothing more is renamed until it is" % why)
        if failed:
            ui.warn("%s couldn't be renamed" % mc.fmt_n(failed))
        ui.ok("%s to rename" % mc.fmt_n(len(rows)) if not apply else "%s renamed" % mc.fmt_n(done))
        ui.result(action="names", ok=True, media=self.kind, applied=apply, done=done, failed=failed, stuck=stuck[:SHOWN], stopped=stopped, held=why, waiting=waiting, count=len(rows), unsure=unsure,
                  rows=[{k: v for k, v in r.items() if k[0] != "_"} for r in rows[:SHOWN]])
        return True
