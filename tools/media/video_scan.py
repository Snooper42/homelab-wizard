"""The video engine's scan: what each video is, and the same film or episode found twice."""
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
        ui.result(action="scan", ok=True, media=self.kind, files=len(files), bytes=total, bloated=len(bloated),
                  saving=saving, unreadable=unreadable, reasons=why, duplicates=len(dupes),
                  duplicate_bytes=sum(d["bytes"] for d in dupes), duplicate_list=dupes[:50], **self.scan_more(files))

    def videos(self):
        return [p for p in mc.walk_files(self.lib, mc.VIDEO_EXT) if not SAMPLE_RE.search(p.stem)]

    def read(self, files, trusted):
        """Each video's record: read again with ffprobe, unless its record has a status in trusted and
        the file is the size it was then. (bloated paths, bytes, bytes it could free, unreadable)."""
        known = self.state["files"]
        bloated, total, saving, unreadable = [], 0, 0, 0
        with ui.progress(len(files), "Reading") as bar:
            for p in files:
                key = str(p)
                rec = known.get(key) or {}
                size = p.stat().st_size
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
        self.save()
        return bloated, total, saving, unreadable

    def scan_more(self, files):
        """More a scan says: the posters Jellyfin is missing, and what a kind adds (TV: the episodes missing)."""
        return self.scan_posters()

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

    def dedupe(self):
        """Put the extra copies the last scan found in the Trash, each checked again first."""
        self.load()
        ui.title("%s library" % self.kind.title(), "the extra copies, to %s" % mc.trash_words("%TRASH%"))
        known = self.state["files"]
        files = [Path(k) for k in known if Path(k).exists()]
        dupes = self.duplicates(files, known)
        if not dupes:
            ui.ok("Nothing is in the library twice")
            ui.result(action="dedupe", ok=True, removed=0, freed=0)
            return True
        if not mc.mo.confirm("Put %s extra copies in %s?" % (mc.fmt_n(sum(len(d["extra"]) for d in dupes)), mc.trash_words("%TRASH%"))):
            raise SystemExit(1)
        servers = mc.Servers()
        removed, freed, kept = 0, 0, []
        for d in dupes:
            keep = Path(d["keep"])
            try:
                kf = self.probe(keep)  # the copy kept still plays, as long as before
            except RuntimeError as e:
                ui.warn("%s: %s; its copies are kept" % (keep.name, e))
                kept.append(d["keep"])
                continue
            for x in d["extra"]:
                xp = Path(x)
                rec = known.get(x) or {}
                if not xp.exists() or xp.stat().st_size != rec.get("size") or not mc.same_cut(kf, _facts(rec)):
                    ui.warn("%s changed since the scan; kept" % xp.name)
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
        ui.result(action="dedupe", ok=not kept, removed=removed, freed=freed, kept=kept, told=servers.sent)
        return not kept
