"""The video engine's filing of new downloads (Shrink & Strip): leaner in, bloated through Tdarr, no-better duplicates to the Trash."""
import re
import time
from pathlib import Path

import media_common as mc
from video_common import SAMPLE_RE, OUTPUT_DIR, STAGING_DIR, REHAND_AFTER, HAND_TRIES, minutes, glob_escape, safe_lang, take_place

ui = mc.ui



class VideoFile:
    # ------------------------------------------------------------------ file: new downloads (Shrink & Strip)
    def file(self, paths, apply=True):
        self.load()
        ui.title("New %s" % self.kind, "filing into %s" % mc.pretty_path(self.lib))
        servers = mc.Servers()
        videos = []
        for p in paths:
            p = Path(p)
            videos += [p] if p.is_file() else mc.walk_files(p, mc.VIDEO_EXT)
        filed, replaced, discarded, staged, unknown, put_aside = [], 0, 0, 0, [], []
        td, lib_id = self.tdarr(), self.tdarr_library()
        stage_seen, unseen = self.tdarr_sees(self.lib / STAGING_DIR), []
        for v in videos:
            if v.suffix.lower() not in mc.VIDEO_EXT:
                continue
            if SAMPLE_RE.search(v.stem) or v.stat().st_size < 50 * 1024 * 1024 and "sample" in str(v).lower():
                mc.trash(v, dry_run=not apply)
                discarded += 1
                continue
            dest = self.destination(v, self.lib)
            if dest is None:
                unknown.append(str(v))
                ui.warn("Can't tell what %s is from its name; left where it is" % v.name)
                continue
            try:
                facts = self.probe(v)
            except RuntimeError as e:
                unknown.append(str(v))
                ui.warn(str(e))
                continue
            existing = self.same_item(dest)
            if existing:
                try:
                    best = max(existing, key=lambda e: e.stat().st_size)
                    old = self.probe(best)
                except (RuntimeError, OSError):
                    old = None
                # Nothing is replaced on a guess: a copy that can't be read, or a download of another
                # length (another cut), is left for a person to look at.
                if old is None:
                    unknown.append(str(v))
                    ui.warn("%s: the library's copy can't be read, so it isn't replaced; the download is left where it is" % dest.name)
                    continue
                if not mc.same_cut(facts, old):
                    unknown.append(str(v))
                    ui.warn("%s: the download is %s long and the library's copy %s (another cut?); the download is left where it is"
                            % (dest.name, minutes(facts["duration"]), minutes(old["duration"])))
                    continue
                if not mc.video_more_efficient(facts, old):
                    ui.ok(mc.trash_words("%s: the library's copy is leaner; the download went to %TRASH%") % dest.name)
                    mc.trash(v, dry_run=not apply)
                    discarded += 1
                    self.note("discarded", path=str(v), kept=str(best))
                    continue
            reasons = mc.bloat_reasons(facts, self.keep_langs, self.target)
            if not apply:
                ui.kv(v.name, "→ %s%s" % (mc.pretty_path(dest), "  (through Tdarr first)" if reasons else ""))
                continue
            if reasons and td and lib_id and not stage_seen:
                unseen.append(str(v))  # filed as it is: Tdarr couldn't open it in the staging folder
            if reasons and td and lib_id and stage_seen:
                # Bloated: it waits in the hidden staging folder until Tdarr's copy is ready.
                stage = mc.unique_path(self.lib / STAGING_DIR / dest.relative_to(self.lib).parent / (dest.stem + v.suffix))
                mc.move_file(v, stage)
                td.queue(lib_id, [self.tdarr_path(stage)])
                self.state["pending"][str(stage)] = {"dest": str(dest), "replaces": [str(e) for e in existing],
                                                     "since": time.time(), "reasons": reasons}
                staged += 1
                ui.ok("%s: shrinking through Tdarr before it's filed (%s)" % (dest.name, "; ".join(reasons)))
                continue
            final = dest.with_suffix(v.suffix.lower())
            if existing:
                # The new copy is in its folder first (a name of its own), and only then does the old one go to
                # the Trash: a move that fails (the drive full, or unplugged) leaves the library's copy where it was.
                incoming = mc.unique_path(final.with_name(final.stem + ".tidy-new" + final.suffix))
                mc.move_file(v, incoming)
                for e in existing:
                    put_aside.append({"from": str(e), "to": str(mc.trash(e) or "")})
                replaced += 1
                final = mc.unique_path(final)
                try:
                    take_place(incoming, final, [(a["from"], a["to"]) for a in put_aside[-len(existing):]])
                except OSError:
                    if all(Path(e).exists() for e in existing) and incoming.exists():
                        mc.move_file(incoming, v)  # the download as it came, to file later
                    raise
            else:
                final = mc.unique_path(final)
                mc.move_file(v, final)
            self.move_sidecars(v, final)
            servers.ping(final, self.kind)
            filed.append(str(final))
            self.note("filed", path=str(final))
            ui.ok("Filed %s" % mc.pretty_path(final))
        self.tdarr_unseen(unseen)
        self.save()
        ui.result(action="file", ok=not unknown, media=self.kind, filed=filed, replaced=replaced, discarded=discarded,
                  shrinking=staged, unknown=unknown, told=servers.sent, put_aside=put_aside)
        return not unknown

    def move_sidecars(self, src, final):
        """Subtitles that came with a download keep its name, with their language: Movie.en.srt."""
        for s in sorted(src.parent.glob(glob_escape(src.stem) + "*")):
            if s.suffix.lower() in mc.SUB_EXT and s.is_file():
                tail = s.name[len(src.stem):]
                mc.move_file(s, mc.unique_path(final.with_name(final.stem + tail)))
        subs = src.parent / "Subs"
        if subs.is_dir():
            for s in sorted(subs.rglob("*")):
                if s.suffix.lower() in mc.SUB_EXT:
                    lang = re.sub(r"^\d+_", "", s.stem)
                    mc.move_file(s, mc.unique_path(final.with_name("%s.%s%s" % (final.stem, safe_lang(lang), s.suffix))))

    def collect_staged(self, td, servers, lost_copies=None):
        """Files the new downloads Tdarr has finished. What was filed, and how many it shrinks again."""
        filed, again = [], 0
        for stage, rec in list(self.state.get("pending", {}).items()):
            sp = Path(stage)
            if not sp.exists():
                self.state["pending"].pop(stage)
                continue
            row = (lost_copies or {}).get(self.tdarr_path(sp))
            if row is not None and int(rec.get("tries") or 1) < HAND_TRIES and \
                    time.time() - float(rec.get("since") or 0) >= REHAND_AFTER:
                # Its shrunk copy was lost (Copy failed): back to Tdarr's queue, as a film it never took is.
                td.requeue_staged(row)
                rec.update(since=time.time(), tries=int(rec.get("tries") or 1) + 1)
                self.save()
                again += 1
                continue
            verdict = td.status(self.tdarr_path(sp)) if td else None
            rel = sp.relative_to(self.lib)
            out_dir = self.lib / OUTPUT_DIR / rel.parent
            outs = [p for p in out_dir.glob(glob_escape(sp.stem) + ".*")] if out_dir.is_dir() else []
            if verdict in mc.Tdarr.FAILED or verdict in mc.Tdarr.SKIPPED:
                outs = [sp]  # Tdarr couldn't (or needn't) shrink it: file it as it is
            if not outs and verdict is None and td and time.time() - float(rec.get("since") or 0) >= REHAND_AFTER:
                # Tdarr has no record of it: handed again; after a few tries, filed as it is, so a new
                # film doesn't stay hidden in the staging folder (Shrink can take it later).
                lib_id = self.tdarr_library()
                if lib_id and int(rec.get("tries") or 1) < HAND_TRIES:
                    td.queue(lib_id, [self.tdarr_path(sp)])
                    rec.update(since=time.time(), tries=int(rec.get("tries") or 1) + 1)
                    self.save()
                    continue
                ui.warn("Tdarr never took %s: filed as it is" % sp.name)
                outs = [sp]
            if not outs and row is not None and time.time() - float(rec.get("since") or 0) >= REHAND_AFTER:
                ui.warn("Tdarr lost its shrunk copy of %s again: filed as it is" % sp.name)
                outs = [sp]
            if not outs:
                continue
            out = outs[0]
            if out != sp:
                try:
                    new, old = self.probe(out), self.probe(sp)
                    if not mc.same_length(new["duration"], old["duration"]) or new["size"] >= old["size"]:
                        mc.trash(out)
                        out = sp
                except RuntimeError:
                    mc.trash(out)
                    out = sp
            dest = Path(rec["dest"])
            for e in rec.get("replaces") or []:
                mc.trash(e)
            final = mc.unique_path(dest.with_suffix(out.suffix.lower()))
            mc.move_file(out, final)
            if out != sp:
                mc.trash_original(sp)
            mc.sync_subtitles(final)
            servers.ping(final, self.kind)
            self.state["pending"].pop(stage)
            self.note("filed", path=str(final), shrunk=out != sp)
            filed.append(str(final))
            ui.ok("Filed %s" % mc.pretty_path(final))
        return filed, again
