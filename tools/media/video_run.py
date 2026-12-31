"""The video engine's run: hand the bloated videos to Tdarr, then collect its copies and put each in place."""
import os
import time
from pathlib import Path

import media_common as mc
from video_common import OUTPUT_DIR, STAGING_DIR, REHAND_AFTER, HAND_TRIES, TAKE_WAIT, RETRY_COPY_AFTER, TOOK_FROM, TOOK_KEPT, eta_seconds, human, take_place

ui = mc.ui



class VideoRun:
    # ------------------------------------------------------------------ run: hand the bloated ones to Tdarr
    def run(self):
        self.load()
        mc.stop_if_on_battery()
        ui.title("%s library" % self.kind.title(), "shrinking through Tdarr")
        mc.make_room(self.lib)  # before shrinking: Library's trash never fills the drive
        td = self.tdarr()
        lib_id = self.tdarr_library()
        if not td or not lib_id:
            mc.die("Tdarr isn't set up for %s yet." % self.kind, "Run: homelab media tdarr setup --apply")
        self.clear_leftovers(td)
        if not td.ok():
            mc.die("Tdarr isn't answering at %s." % td.url, "Start it from Home, then run this again.")
        libs = td.libraries()
        if isinstance(libs, list) and lib_id not in {l.get("_id") for l in libs if isinstance(l, dict)}:
            # Tdarr's data was cleared, or it was installed again: the library Tidy Up made is gone, and
            # files handed to it would go nowhere.
            mc.die("Tdarr has no Tidy Up library for %s any more." % self.kind,
                   "Run Set up Tdarr again (homelab media tdarr setup --apply), then Shrink.")
        # A node with no worker would leave everything in Tdarr's queue: each is set to Library's pace first.
        self.pace(td)
        if td.accept_transcodes():
            ui.ok("Tdarr now accepts each finished video by itself, so Library collects it")
        # Films and episodes that came in since the last scan (Radarr and Sonarr file straight into the
        # library) are read first, so they are handed too; the ones read before aren't read again.
        files = self.videos()
        fresh = [p for p in files if (self.state["files"].get(str(p)) or {}).get("size") != p.stat().st_size]
        ui.step(1, 3, "Reading %s new videos" % mc.fmt_n(len(fresh)))
        self.read(files, ("queued", "failed", "bloated", "lean"))
        todo = [k for k, r in self.state["files"].items() if r.get("status") == "bloated" and Path(k).exists()]
        unseen = [k for k in todo if not self.tdarr_sees(k)]
        todo = [k for k in todo if k not in unseen]
        if not todo and not unseen:
            ui.ok("Nothing waiting: every video is already lean, or with Tdarr.")
        ui.step(2, 3, "Handing %s videos to Tdarr" % mc.fmt_n(len(todo)))
        for i in range(0, len(todo), 50):
            batch = todo[i:i + 50]
            td.queue(lib_id, [self.tdarr_path(p) for p in batch])
            for k in batch:
                self.state["files"][k].update(status="queued", queued_at=time.time(), tries=1)
            self.save()
        if todo:
            # Tdarr reads what it's handed in the background: only what it has recorded is said to be with
            # it. One it hasn't is handed again by the homelab's next run (collect), then said.
            waiting_for = {k: self.tdarr_path(k) for k in todo}
            deadline = time.time() + TAKE_WAIT
            while True:
                waiting_for = {k: tp for k, tp in waiting_for.items() if td.status(tp) is None}
                if not waiting_for or time.time() >= deadline:
                    break
                time.sleep(2)
            taken = len(todo) - len(waiting_for)
            if taken:
                ui.ok("Tdarr has %s videos in its queue; its nodes take them one by one" % mc.fmt_n(taken))
            if waiting_for:
                names = [Path(k).name for k in waiting_for]
                ui.warn("Tdarr hasn't taken %s of the videos handed to it yet (%s): the homelab hands them again in a "
                        "few minutes. If it never does, open Tdarr's page and check its Tidy Up library and its node"
                        % (mc.fmt_n(len(waiting_for)), ", ".join(names[:3]) + (", …" if len(names) > 3 else "")))
        self.tdarr_unseen(unseen)
        ui.step(3, 3, "Collecting what Tdarr finished")
        self.collect(inner=True)

    def pace(self, td):
        """Tdarr's nodes set to Library's pace (gentle or fast, Movies' and TV's Shrinking card), and its library to the
        languages and codec in Settings; said."""
        if mc.tdarr_in_step(td, self.tdarr_library()):
            ui.ok("Tdarr has the languages and video codec from Settings now")
        want = mc.PACES[mc.tdarr_pace()]
        for name, had in mc.pace_tdarr(td):
            if not had:
                ui.ok("Tdarr's node %s had no worker, so nothing was being shrunk: it shrinks %s now"
                      % (name, mc.pace_words(want)))
            else:
                ui.ok("Tdarr's node %s shrinks %s now (%s)" % (name, mc.pace_words(want), mc.tdarr_pace()))

    def clear_leftovers(self, td):
        """Tdarr's work folders left by jobs it never finished (it was stopped mid-video), each a copy
        as large as the video: cleared whenever Tdarr isn't working on anything, and said."""
        if not td:
            return
        n, freed = mc.clear_tdarr_leftovers(td)
        if n:
            ui.ok("Cleared %s of Tdarr's unfinished work folders: %s back on the drive" % (mc.fmt_n(n), human(freed)))

    # ------------------------------------------------------------------ collect: put Tdarr's results in place
    def output_for(self, original):
        # The record may hold the path as written then (through a link, or a Windows short name).
        rel = Path(mc._real(original)).relative_to(Path(mc._real(self.lib)))
        folder = self.lib / OUTPUT_DIR / rel.parent
        if not folder.is_dir():
            return None
        cands = [p for p in folder.iterdir() if p.is_file() and p.stem == rel.stem and p.suffix.lower() in mc.VIDEO_EXT]
        return max(cands, key=lambda p: p.stat().st_mtime) if cands else None

    def collect(self, inner=False):
        if not inner:
            self.load()
            ui.title("%s library" % self.kind.title(), "collecting Tdarr's work")
        mc.make_room(self.lib)  # and while it goes on: each original replaced lands in the trash too
        td = self.tdarr()
        if not inner:
            self.clear_leftovers(td)
        files = self.state["files"]
        queued = [k for k, r in files.items() if r.get("status") == "queued"]
        # On battery the homelab holds Tdarr's workers at nought, so it finishes its video and starts no
        # other: none is given back until it is plugged in.
        on_battery = os.environ.get("HOMELAB_MEDIA_ALLOW_BATTERY") != "1" and mc.on_battery()
        if td and queued and not inner and not on_battery:
            self.pace(td)
        if td and queued and not inner and td.accept_transcodes():
            ui.ok("Tdarr was holding each finished video for someone to accept: it accepts them by itself now, "
                  "and Library takes the ones it holds, one at a time")
        replaced, failed, waiting, freed, handed, lost, again, gave_up = 0, 0, 0, 0, 0, [], 0, []
        servers = mc.Servers()
        lib_id = self.tdarr_library()
        lost_copies = self.lost_copies(td) if queued or self.state.get("pending") else {}
        for k in queued:
            verdict = td.status(self.tdarr_path(k)) if td else None
            rec = files[k]
            row = lost_copies.get(self.tdarr_path(k))
            if row is not None and time.time() - float(rec.get("queued_at") or 0) >= REHAND_AFTER:
                # Tdarr shrank it, then couldn't put its copy in place (the copy was gone: Copy failed), and
                # says Queued for as long as it holds it. Sent back to its queue, as its page's Requeue does,
                # which takes the dead row out of its Staging; after a few tries, left for Shrink and said.
                if int(rec.get("tries") or 1) >= HAND_TRIES:
                    rec["status"] = "bloated"
                    gave_up.append(k)
                else:
                    td.requeue_staged(row)
                    if not Path(k).exists():
                        del files[k]
                    else:
                        rec.update(queued_at=time.time(), tries=int(rec.get("tries") or 1) + 1)
                        again += 1
                        waiting += 1
                self.save()
                continue
            if verdict is None and td and lib_id and Path(k).exists() and not self.output_for(k) and \
                    time.time() - float(rec.get("queued_at") or 0) >= REHAND_AFTER:
                # Tdarr has no record of it: it never took it. Handed again, or, after a few tries, left
                # for the next Shrink and said.
                if int(rec.get("tries") or 1) >= HAND_TRIES:
                    rec["status"] = "bloated"
                    lost.append(k)
                else:
                    td.queue(lib_id, [self.tdarr_path(k)])
                    rec.update(queued_at=time.time(), tries=int(rec.get("tries") or 1) + 1)
                    handed += 1
                    waiting += 1
                self.save()
                continue
            if verdict in mc.Tdarr.SKIPPED:
                rec["status"] = "lean"
                continue
            if verdict in mc.Tdarr.FAILED:
                rec["status"] = "failed"
                failed += 1
                ui.warn("Tdarr couldn't shrink %s; the original stays" % Path(k).name)
                self.note("failed", path=k)
                continue
            out = self.output_for(k) if verdict in mc.Tdarr.DONE or verdict is None else None
            if not out:
                waiting += 1
                continue
            if not Path(k).exists():
                mc.trash(out)
                del files[k]
                continue
            gained = self.replace(Path(k), out, servers)
            if gained is None:
                rec["status"] = "failed"
                failed += 1
            else:
                freed += gained
                replaced += 1
                files.pop(k, None)
            self.save()
        staged_done, staged_again = self.collect_staged(td, servers, lost_copies)
        again += staged_again
        accepted = self.accept_staged(td)
        shrinking = self.shrinking(td) if not inner else None
        if shrinking:
            self.state["shrinking"] = shrinking
        else:
            self.state.pop("shrinking", None)
        self.state["freed"] = self.state.get("freed", 0) + freed
        self.save()
        for d in (self.lib / OUTPUT_DIR, self.lib / STAGING_DIR):
            mc.remove_empty_dirs(d, keep_root=True)
        if replaced:
            ui.ok("Replaced %s videos with their smaller copies, %s freed" % (mc.fmt_n(replaced), human(freed)))
        if handed:
            ui.say("Tdarr had no record of %s it was given: handed to it again" % mc.fmt_n(handed))
        if again:
            ui.say("Shrinking %s again: Tdarr lost its copy" % mc.fmt_n(again))
        if lost:
            ui.warn("Tdarr never took %s after %d tries (%s): they stay as they are, and Shrink hands them "
                    "again. Check Tdarr's page for its Tidy Up library and that its node is running"
                    % (mc.fmt_n(len(lost)), HAND_TRIES, ", ".join(Path(k).name for k in lost[:3]) + (", …" if len(lost) > 3 else "")))
        if gave_up:
            ui.warn("Tdarr lost its shrunk copy of %s each time (%s): they stay as they are, and Shrink hands them again"
                    % (mc.fmt_n(len(gave_up)), ", ".join(Path(k).name for k in gave_up[:3]) + (", …" if len(gave_up) > 3 else "")))
        if waiting:
            ui.say("%s still with Tdarr; they're collected on the next run (the homelab checks every few minutes)" % mc.fmt_n(waiting))
        ui.result(action="collect", ok=True, media=self.kind, replaced=replaced, failed=failed, waiting=waiting,
                  freed=freed, filed=staged_done, told=servers.sent, handed_again=handed, not_taken=len(lost),
                  shrunk_again=again, copy_lost=len(gave_up), accepted=accepted)

    def accept_staged(self, td):
        """Accepts one of the videos Tdarr holds in its Staging for this library, as its page's Accept
        does, and none while one is being put in place: 191 accepted at once on Tdarr's
        page failed to copy; one at a time, retried, they went. A Copy failed whose copy is
        still there is tried again RETRY_COPY_AFTER after the last try, for as long as it is staged;
        one whose copy is gone is Collect's to shrink again (lost_copies). Turning on Tdarr's own
        accepting leaves the ones staged before as they were (tried on 3.11, Dec 3), so they are
        taken here. How many it accepted: 0 or 1."""
        lib_id = self.tdarr_library()
        rows = td.staged() if td and lib_id else None
        if rows is None:
            return 0
        mine = {r["_id"]: r for r in rows if isinstance(r, dict) and r.get("_id")
                and (r.get("originalLibraryFile") or {}).get("DB") == lib_id}
        tried = self.state.setdefault("accepting", {})
        for k in [k for k in tried if k not in mine]:
            del tried[k]
        now, cache = time.time(), mc.cfg("tdarr", "cache")
        # One being put in place (either library's, or one Tdarr accepted itself): the next waits, unless
        # that one has said so for hours (Tdarr was stopped mid-copy), which holds the rest no longer.
        was = self.state.get("copying") or {}
        copying = {r["_id"]: float(was.get(r["_id"]) or now) for r in rows
                   if isinstance(r, dict) and r.get("_id") and r.get("status") == mc.COPYING}
        self.state["copying"] = copying
        if any(now - since < mc.LEFTOVER_AFTER for since in copying.values()):
            self.save()
            return 0
        choices = []
        for rid, r in mine.items():
            rec = tried.get(rid) or {}
            if r.get("status") == mc.COPY_FAILED and mc.staged_copy_there(r, cache) is True:
                if now - float(rec.get("at") or 0) < RETRY_COPY_AFTER:
                    continue
            elif r.get("status") != mc.STAGED_DONE:
                continue
            choices.append((int(rec.get("tries") or 0), float(rec.get("at") or 0), rid))
        if not choices:
            self.save()
            return 0
        _, _, rid = min(choices)
        td.accept_staged(mine[rid])
        rec = tried.setdefault(rid, {})
        rec.update(tries=int(rec.get("tries") or 0) + 1, at=now)
        if rec["tries"] > HAND_TRIES and not rec.get("said"):
            ui.warn("Tdarr can't put its copy of %s in place: Library keeps trying" % Path(rid).name)
            rec["said"] = True
        self.save()
        return 1

    def shrinking(self, td):
        """What Tdarr is shrinking of this library now, for Library's card (Movies and TV): how many are
        left, the video it is on (from its node's workers, read from a real Tdarr 3.11: file,
        percentage, ETA), and roughly when all are done, at the pace each takes (the last few measured,
        TOOK_KEPT, by how long the one on took so far and its ETA). None when none is with Tdarr."""
        files = self.state["files"]
        left = sum(1 for r in files.values() if r.get("status") == "queued") + len(self.state.get("pending") or {})
        if not td or not left:
            self.state.pop("took", None)
            return None
        now = time.time()
        root = self.tdarr_path(self.lib).rstrip("/") + "/"
        took = self.state.setdefault("took", {})
        on = []
        for node in (td.nodes() or {}).values():
            workers = node.get("workers") if isinstance(node, dict) else None
            for w in (workers.values() if isinstance(workers, dict) else ()):
                path = w.get("file") if isinstance(w, dict) else None
                if not isinstance(path, str) or not path.startswith(root) or "transcode" not in str(w.get("workerType")):
                    continue
                pct, eta = float(w.get("percentage") or 0), eta_seconds(w.get("ETA"))
                started = float(w.get("startTime") or 0) / 1000
                if eta is not None and pct >= TOOK_FROM and 0 < started <= now:
                    took.pop(path, None)
                    took[path] = round(now - started + eta)
                on.append({"name": Path(path).stem, "percent": int(round(pct)), "done_at": now + eta if eta is not None else None})
        while len(took) > TOOK_KEPT:
            del took[next(iter(took))]
        each = round(sum(took.values()) / len(took)) if took else None
        busy = max(len(on), 1)
        rest = max(left - len(on), 0)
        ends = [v["done_at"] for v in on]
        if None in ends or (rest and each is None):
            done_at = None
        else:
            done_at = max(ends + [now]) + rest * (each or 0) / busy
        return {"at": now, "left": left, "on": on, "each": each, "done_at": done_at}

    def lost_copies(self, td):
        """Tdarr's staged videos whose copy is lost (mc.staged_lost), by their path in Tdarr: none when it
        doesn't answer or can't say."""
        if not td:
            return {}
        cache = mc.cfg("tdarr", "cache")
        return {r.get("_id"): r for r in td.staged() or [] if mc.staged_lost(r, cache) and r.get("_id")}

    def replace(self, original, out, servers):
        """Check Tdarr's copy, then swap it in and trash the original. Returns the bytes freed, or None."""
        try:
            new, old = self.probe(out), self.probe(original)
        except RuntimeError as e:
            ui.warn("Can't read Tdarr's copy of %s (%s); the original stays" % (original.name, e))
            mc.trash(out)
            return None
        if not mc.same_length(new["duration"], old["duration"]):
            ui.warn("Tdarr's copy of %s is %s long instead of %s; the original stays"
                    % (original.name, mc.fmt_time(new["duration"]), mc.fmt_time(old["duration"])))
            mc.trash(out)
            return None
        if not new["video_codec"] or (old["size"] and new["size"] >= old["size"]):
            ui.warn("Tdarr's copy of %s came out no smaller; the original stays" % original.name)
            mc.trash(out)
            self.note("kept", path=str(original))
            return 0
        final = original.with_suffix(out.suffix)
        if final != original and final.exists():
            final = mc.unique_path(final)
        incoming = final.with_name(final.stem + ".tidy-new" + final.suffix)
        mc.move_file(out, incoming)
        try:
            take_place(incoming, final, [(original, mc.trash_original(original))])
        except OSError:
            if original.exists() and incoming.exists() and not out.exists():
                mc.move_file(incoming, out)  # where the next Collect finds it
            raise
        synced = mc.sync_subtitles(final)
        servers.ping(final, self.kind)
        gained = old["size"] - new["size"]
        self.note("replaced", path=str(final), freed=gained, subtitles=synced)
        ui.ok("%s: %s → %s%s" % (final.name, human(old["size"]), human(new["size"]),
                                 ", %d subtitle%s aligned" % (synced, "" if synced == 1 else "s") if synced else ""))
        return gained
