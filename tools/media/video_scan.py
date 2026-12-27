"""The video engine's scan: what each video is, and the same film or episode found twice."""
import os
import re
from pathlib import Path

import media_common as mc
from video_common import EXTRA_DIRS, EXTRA_RE, SAMPLE_RE, WORK_RE, estimate_saving, _facts, human

ui = mc.ui



class VideoScan:
    # ------------------------------------------------------------------ scan
    def probe(self, p):
        return mc.media_facts(mc.ffprobe(p))

    def scan(self):
        self.load()
        ui.title("%s library" % self.kind.title(), "scan only, nothing will be changed")
        ui.kv("Library", self.lib)
        files = self.videos()
        ui.step(1, 2, "Reading %s videos" % mc.fmt_n(len(files)))
        known = self.state["files"]
        bloated, total, saving, unreadable = self.read(files, ("queued", "failed"))
        ui.step(2, 2, "What I found")
        ui.kv("Videos", "%s  (%s)" % (mc.fmt_n(len(files)), human(total)))
        ui.kv("Wasting space", mc.fmt_n(len(bloated)))
        ui.kv("Could free", "about %s" % human(saving))
        if unreadable:
            ui.kv("Unreadable", mc.fmt_n(unreadable))
        why = {}
        for k in bloated:
            for r in known[k].get("reasons") or []:
                key = r.split(" (")[0]
                why[key] = why.get(key, 0) + 1
        for r, n in sorted(why.items(), key=lambda kv: -kv[1]):
            ui.kv("  " + r, mc.fmt_n(n))
        dupes = self.duplicates(files, known)
        if dupes:
            ui.kv("Twice in the library", "%s (%s in the extra copies)" % (mc.fmt_n(len(dupes)), human(sum(d["bytes"] for d in dupes))))
        left, alone = self.leftovers(files)
        if left or alone:
            ui.kv("Cut short", "%s with the original beside it%s" % (mc.fmt_n(len(left)), ", %s alone" % mc.fmt_n(len(alone)) if alone else ""))
        ui.result(action="scan", ok=True, media=self.kind, files=len(files), bytes=total, bloated=len(bloated),
                  saving=saving, unreadable=unreadable, reasons=why, duplicates=len(dupes),
                  duplicate_bytes=sum(d["bytes"] for d in dupes), duplicate_list=dupes[:50],
                  leftovers=len(left), leftover_bytes=sum(x["bytes"] for x in left), leftover_list=left[:50],
                  leftovers_alone=len(alone), **self.scan_more(files))

    def videos(self):
        return [p for p in mc.walk_files(self.lib, mc.VIDEO_EXT) if not SAMPLE_RE.search(p.stem)]

    def read(self, files, trusted):
        """Each video's record: read again with ffprobe, unless its record has a status in trusted and
        the file is the size it was then. (bloated paths, bytes, bytes it could free, unreadable)."""
        known = self.state["files"]
        bloated, total, saving, unreadable = [], 0, 0, 0
        # Those it couldn't open, kept by path so Library can list them; each is tried again every time it is read.
        shut = set(self.state.get("unreadable") or [])
        with ui.progress(len(files), "Reading") as bar:
            for p in files:
                key = str(p)
                rec = known.get(key) or {}
                size = p.stat().st_size
                shut.discard(key)
                if rec.get("status") in trusted and rec.get("size") == size:
                    bar.update(note=p.name)
                    total += size
                    if rec.get("status") in ("queued", "bloated"):
                        bloated.append(key)
                        # Counted as it was when read (a record from before the estimate was kept: from its
                        # codec alone), so a scan after Shrink doesn't say "about 0 bytes" beside the same videos.
                        saving += rec["saving"] if "saving" in rec else estimate_saving(dict(_facts(rec), audio_codecs=[]), size, self.target)
                    continue
                try:
                    facts = self.probe(p)
                except RuntimeError as e:
                    unreadable += 1
                    shut.add(key)
                    ui.to_log("NOTE   %s" % e)
                    bar.update(note=p.name)
                    continue
                reasons = mc.bloat_reasons(facts, self.keep_langs, self.target)
                rec = {"status": "bloated" if reasons else "lean", "reasons": reasons, "size": size,
                       "codec": facts["video_codec"], "height": facts["height"], "duration": facts["duration"]}
                known[key] = rec
                total += size
                if reasons:
                    bloated.append(key)
                    rec["saving"] = estimate_saving(facts, size, self.target)
                    saving += rec["saving"]
                bar.update(note=p.name)
        for gone in [k for k in known if not Path(k).exists()]:
            del known[gone]
        self.state["unreadable"] = sorted(k for k in shut if Path(k).exists())
        self.save()
        return bloated, total, saving, unreadable

    def scan_more(self, files):
        """More a scan says: the posters Jellyfin is missing, and what a kind adds (TV: the episodes missing)."""
        return self.scan_posters()

    # ------------------------------------------------------------------ copies a shrink or a filing left behind
    def leftovers(self, files):
        """The work files (X.tidy-new.mkv) a shrink or a filing cut short left beside their original, and those
        with no original beside them. ([{copy, original, bytes}], [copy]). A copy alone is the only one left: it
        is never offered to go."""
        names = {}
        for p in files:
            if not WORK_RE.search(p.name):
                names.setdefault((p.parent, mc.nfc(p.stem).casefold()), []).append(p)
        left, alone = [], []
        for p in sorted(files, key=str):
            if not WORK_RE.search(p.name):
                continue
            base = Path(WORK_RE.sub(lambda m: m.group(1), p.name))
            originals = names.get((p.parent, mc.nfc(base.stem).casefold())) or []
            try:
                size = p.stat().st_size
            except OSError:
                continue
            if originals:
                left.append({"copy": str(p), "original": str(sorted(originals, key=str)[0]), "bytes": size})
            else:
                alone.append(str(p))
        return left, alone

    def keep_originals(self):
        """Keep the originals: each copy a step cut short left beside its original goes to the Trash, once the
        original still plays and the copy is the same length (so nothing but space is lost). A copy alone, or
        of another length, stays."""
        self.load()
        ui.title("%s library" % self.kind.title(), "the copies left by a step cut short, to %s" % mc.trash_words("%TRASH%"))
        left, alone = self.leftovers(self.videos())
        if not left:
            ui.ok("No copies were left behind")
            ui.result(action="leftovers", ok=True, removed=0, freed=0, kept=[], alone=len(alone))
            return True
        if not mc.mo.confirm("Put %s copies in %s, keeping the originals?" % (mc.fmt_n(len(left)), mc.trash_words("%TRASH%"))):
            raise SystemExit(1)
        servers = mc.Servers()
        known = self.state["files"]
        removed, freed, kept = 0, 0, []
        for x in left:
            copy, original = Path(x["copy"]), Path(x["original"])
            try:
                old = self.probe(original)  # the original stays: it must still play
                new = self.probe(copy)
            except RuntimeError as e:
                ui.warn("%s: %s; both stay" % (original.name, e))
                kept.append(x["copy"])
                continue
            if not mc.same_length(new["duration"], old["duration"]):
                ui.warn("%s is %s long, its original %s; both stay"
                        % (copy.name, mc.fmt_time(new["duration"]), mc.fmt_time(old["duration"])))
                kept.append(x["copy"])
                continue
            size = copy.stat().st_size
            mc.trash(copy)
            known.pop(str(copy), None)
            removed += 1
            freed += size
            self.note("leftover", path=x["copy"], kept=x["original"])
            servers.ping(original, self.kind)
        self.save()
        ui.ok(mc.trash_words("%s copies went to %TRASH% · %s freed") % (mc.fmt_n(removed), human(freed)))
        ui.result(action="leftovers", ok=not kept, removed=removed, freed=freed, kept=kept, alone=len(alone), told=servers.sent)
        return not kept

    # ------------------------------------------------------------------ the same film or episode twice
    def dup_key(self, path):
        """What makes two videos the same film or episode; None when that can't be told."""
        raise NotImplementedError

    def duplicates(self, files, known):
        """Each film or episode the library has more than once, as read by the last scan: the copy kept
        (the best picture: tallest, then the newer codec, then the smaller) and the copies of the same
        length that could go. A copy of another length (another cut) or a taller one is never one."""
        groups, cut_short = {}, set()
        for p in files:
            # A work file left by a step cut short: its pair is left for that step, never offered here.
            if WORK_RE.search(p.name):
                cut_short.add(self.dup_key(p.with_name(WORK_RE.sub(lambda m: m.group(1), p.name))))
                continue
            # An extra (a deleted scene, an interview…) is never the film or episode itself.
            if EXTRA_RE.search(p.stem) or any(d.lower() in EXTRA_DIRS for d in p.relative_to(self.lib).parts[:-1]):
                continue
            k = self.dup_key(p)
            rec = known.get(str(p))
            if k and rec and rec.get("duration") and rec.get("size"):
                groups.setdefault(k, []).append((p, rec))
        out = []
        for k in sorted(groups, key=str):
            recs = groups[k]
            if len(recs) < 2 or k in cut_short:
                continue
            recs.sort(key=lambda pr: (-(pr[1].get("height") or 0), -mc.VIDEO_RANK.get(pr[1].get("codec") or "", 0), pr[1]["size"], str(pr[0])))
            keep, kr = recs[0]
            extra = [(p, r) for p, r in recs[1:] if mc.same_cut(_facts(r), _facts(kr))]
            if extra:
                out.append({"keep": str(keep), "extra": [str(p) for p, _ in extra], "bytes": sum(r["size"] for _, r in extra)})
        return out

    # ------------------------------------------------------------------ let go
    ARR = {"movies": ("radarr", "RADARR_API_KEY", "movie", "movieIds"), "tv": ("sonarr", "SONARR_API_KEY", "series", "seriesIds")}

    def stop_fetching(self, folders):
        """Radarr or Sonarr stops looking for these (unmonitored), or it would fetch each again. The names it
        couldn't be told about: it isn't answering. Not installed, or none of its own: nothing to tell."""
        app, secret, what, ids = self.ARR[self.kind]
        url, key = ((mc.cfg("arr", app) or {}).get("url") or "").rstrip("/"), mc.secret(secret)
        if not url or not key:
            return []
        try:
            have = mc.http_json("GET", "%s/api/v3/%s" % (url, what), headers={"X-Api-Key": key}, timeout=30, max_bytes=64 * 1024 * 1024) or []
            want = {mc.name_key(f.name) for f in folders}
            mine = [x["id"] for x in have if x.get("monitored") and mc.name_key(re.split(r"[\\/]", (x.get("path") or "").rstrip("\\/"))[-1]) in want]
            if mine:
                mc.http_json("PUT", "%s/api/v3/%s/editor" % (url, what), {ids: mine, "monitored": False}, {"X-Api-Key": key}, timeout=30)
        except (RuntimeError, AttributeError, KeyError, TypeError, ValueError):
            return [f.name for f in folders]
        return []

    def let_go(self, names):
        """Put these films or shows, by their folder's name, in the Trash: each a folder of its own in this library,
        with only files in it (a link or a stream is another app's). Undo puts them back."""
        self.load()
        ui.title("%s library" % self.kind.title(), "let go, to %s" % mc.trash_words("%TRASH%"))
        folders, kept = [], []
        for name in dict.fromkeys(names):
            f = self.lib / name
            if name in ("", ".", "..") or "/" in name or "\\" in name or f.is_symlink() or not f.is_dir():
                ui.warn("%s: not a folder in the library; left" % name)
                kept.append(name)
            elif any(p.is_symlink() or p.suffix.lower() == ".strm" for p in f.rglob("*")):
                ui.warn("%s: streamed, not files of its own; left" % name)
                kept.append(name)
            else:
                folders.append(f)
        if not folders:
            ui.ok("Nothing to let go")
            ui.result(action="letgo", ok=not kept, removed=0, freed=0, kept=kept)
            return not kept
        if not mc.mo.confirm("Put %s in %s?" % (mc.fmt_n(len(folders)), mc.trash_words("%TRASH%"))):
            raise SystemExit(1)
        untold = self.stop_fetching(folders)
        if untold:
            ui.warn("%s isn't answering, so it may fetch them again" % self.ARR[self.kind][0].title())
        servers = mc.Servers()
        removed, freed = 0, 0
        for f in folders:
            size = sum(p.stat().st_size for p in f.rglob("*") if p.is_file())
            mc.trash(f)
            removed += 1
            freed += size
            for k in [k for k in self.state["files"] if k.startswith(str(f) + os.sep)]:
                del self.state["files"][k]
            self.note("letgo", path=str(f))
            servers.ping(f, self.kind)
        self.state["freed"] = self.state.get("freed", 0) + freed
        self.save()
        ui.ok(mc.trash_words("%s went to %TRASH% · %s freed") % (mc.fmt_n(removed), human(freed)))
        ui.result(action="letgo", ok=not kept, removed=removed, freed=freed, kept=kept, untold=untold, told=servers.sent)
        return not kept

    def dedupe(self, only=()):
        """Put the extra copies the last scan found in the Trash, each checked again first; with only, those of the copies
        kept that it names."""
        self.load()
        ui.title("%s library" % self.kind.title(), "the extra copies, to %s" % mc.trash_words("%TRASH%"))
        known = self.state["files"]
        files = [Path(k) for k in known if Path(k).exists()]
        dupes = [d for d in self.duplicates(files, known) if not only or d["keep"] in only]
        if not dupes:
            ui.ok("Nothing is in the library twice")
            ui.result(action="dedupe", ok=True, removed=0, freed=0)
            return True
        if not mc.mo.confirm("Put %s extra copies in %s?" % (mc.fmt_n(sum(len(d["extra"]) for d in dupes)), mc.trash_words("%TRASH%"))):
            raise SystemExit(1)
        servers = mc.Servers()
        removed, freed, kept, stuck = 0, 0, [], []
        for d in dupes:
            keep = Path(d["keep"])
            try:
                kf = self.probe(keep)  # the copy kept still plays, as long as before
            except RuntimeError as e:
                ui.warn("%s: %s; its copies are kept" % (keep.name, e))
                kept.append(d["keep"])
                stuck.append({"id": d["keep"], "name": keep.name, "why": str(e)})
                continue
            for x in d["extra"]:
                xp = Path(x)
                rec = known.get(x) or {}
                if not xp.exists() or xp.stat().st_size != rec.get("size") or not mc.same_cut(kf, _facts(rec)):
                    ui.warn("%s changed since the scan; kept" % xp.name)
                    if xp.exists():
                        stuck.append({"id": x, "name": xp.name, "why": "it isn't the same cut, or changed since it was checked"})
                    continue
                mc.trash(xp)
                known.pop(x, None)
                removed += 1
                freed += rec["size"]
                self.note("duplicate", path=x, kept=d["keep"])
            servers.ping(keep, self.kind)
        self.state["freed"] = self.state.get("freed", 0) + freed
        self.save()
        ui.ok(mc.trash_words("%s extra copies went to %TRASH% · %s freed") % (mc.fmt_n(removed), human(freed)))
        ui.result(action="dedupe", ok=not kept, removed=removed, freed=freed, kept=kept, stuck=stuck[:400], told=servers.sent)
        return not kept
