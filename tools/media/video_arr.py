"""What Radarr or Sonarr has written down about a file, kept through a rename.

Either one reads a renamed file as a new one and guesses its quality from the name, so a film renamed
"Heat (1995).mkv" would count as poor and be fetched again. So its record is read before the rename and given back
after. What couldn't be given back (the app stopped part-way) is kept, and given back next time."""
import re
import time

import media_common as mc

ui = mc.ui
WAIT = 120  # seconds given to one title's re-read
KEPT = ("quality", "languages", "releaseGroup", "sceneName", "edition")
APPS = {"movies": ("radarr", "RADARR_API_KEY", "movie", "moviefile", "movieId", "movieFileIds", "RescanMovie"),
        "tv": ("sonarr", "SONARR_API_KEY", "series", "episodefile", "seriesId", "episodeFileIds", "RescanSeries")}


class Unanswered(Exception):
    """Installed, but not there to ask: nothing is renamed without it."""


def last_part(path):
    return re.split(r"[\\/]", (path or "").rstrip("\\/"))[-1]


class ArrFiles:
    def __init__(self, kind, lib):
        app, secret, self.what, self.file, self.id_, self.ids, self.rescan = APPS[kind]
        self.name, self.kind, self.lib = app.title(), kind, lib
        self.url, self.key = ((mc.cfg("arr", app) or {}).get("url") or "").rstrip("/"), mc.secret(secret)
        self.titles = None  # folder's key → its id there

    def ask(self, method, path, body=None):
        return mc.http_json(method, "%s/api/v3/%s" % (self.url, path), body, {"X-Api-Key": self.key}, timeout=30, max_bytes=64 * 1024 * 1024)

    def title(self, path):
        """The id of the film or show a file is in, None when the app doesn't have it."""
        if not self.url:
            return None  # not installed
        if not self.key:
            raise Unanswered("%s isn't running" % self.name)
        if self.titles is None:
            try:
                self.titles = {mc.name_key(last_part(x.get("path"))): x["id"] for x in self.ask("GET", self.what) or []}
            except (RuntimeError, AttributeError, KeyError, TypeError) as e:
                raise Unanswered("%s isn't answering (%s)" % (self.name, e))
        return self.titles.get(mc.name_key(path.relative_to(self.lib).parts[0]))

    def files(self, tid):
        return {mc.nfc(last_part(x.get("path") or x.get("relativePath"))): x for x in self.ask("GET", "%s?%s=%d" % (self.file, self.id_, tid)) or []}

    def before(self, moves):
        """Keeps the record of each file about to be renamed, [(from, to)], all of one title. Raises Unanswered."""
        tid = self.title(moves[0][0])
        if tid is None:
            return
        try:
            have = self.files(tid)
        except (RuntimeError, AttributeError, TypeError) as e:
            raise Unanswered("%s isn't answering (%s)" % (self.name, e))
        kept = self.kept()
        rows = kept.setdefault(str(tid), {})
        for a, b in moves:
            old = have.get(mc.nfc(a.name))
            # One still to be given back is what counts, not the guess it has now.
            rec = rows.pop(mc.nfc(a.name), None) or (old and {k: old[k] for k in KEPT if old.get(k)})
            if rec:
                rows[mc.nfc(b.name)] = rec
        self.keep(kept)

    def after(self):
        """Has each title with something kept read again, and gives its files their records back. How many files wait."""
        kept = self.kept()
        if not kept or not self.url or not self.key:
            return sum(map(len, kept.values()))
        for tid in list(kept):
            try:
                self.give_back(int(tid), kept[tid])
            except (RuntimeError, AttributeError, KeyError, TypeError, ValueError) as e:
                ui.to_log("NOTE   %s: %s" % (self.name, e))
            if not kept[tid]:
                del kept[tid]
            self.keep(kept)
        return sum(map(len, kept.values()))

    def give_back(self, tid, rows):
        job = self.ask("POST", "command", {"name": self.rescan, self.id_: tid}) or {}
        until = time.time() + WAIT
        while job.get("id") and job.get("status") not in ("completed", "failed", "aborted", "cancelled", "orphaned") and time.time() < until:
            time.sleep(0.5)
            job = self.ask("GET", "command/%d" % job["id"]) or {}
        have = self.files(tid)
        for name, rec in list(rows.items()):
            now = have.get(name)
            if not now:
                if job.get("status") == "completed" and not list(self.lib.glob("*/" + mc_glob(name))) and not list(self.lib.glob("*/*/" + mc_glob(name))):
                    rows.pop(name)  # the file has gone since: nothing to give it back to
                continue
            if any(now.get(k) != v for k, v in rec.items()):
                self.ask("PUT", "%s/editor" % self.file, dict(rec, **{self.ids: [now["id"]]}))
            rows.pop(name)

    def kept(self):
        return mc.load_state("arr-records").get(self.kind) or {}

    def keep(self, kept):
        st = mc.load_state("arr-records")
        st[self.kind] = kept
        mc.save_state("arr-records", st)


def mc_glob(name):
    return re.sub(r"([\[\]*?])", r"[\1]", name)
