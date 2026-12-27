"""The video engine's genres and posters: read from each .nfo, and from Jellyfin."""
import urllib.parse
from pathlib import Path

import media_common as mc
from video_common import _path_key

ui = mc.ui



class VideoGenres:
    # ------------------------------------------------------------------ genres
    noun = ("item", "items")

    @staticmethod
    def shown_files(folder):
        """The folder's videos, and its links to ones that play from the internet (.strm): both are films or
        shows to Library's table and to Jellyfin, so both are counted. Read by name alone, never opened."""
        return mc.walk_files(folder, mc.VIDEO_EXT | {".strm"})

    def items(self):
        """What the library holds, one entry per film or show (its folder, or a film's loose file)."""
        raise NotImplementedError

    def nfo_genre(self, item):
        """The first genre in the item's .nfo (what Radarr, Sonarr, Jellyfin, and Kodi write), or None."""
        raise NotImplementedError

    def genre_counts(self):
        """How many films or shows are in each genre: from Jellyfin when it's set up here (it has every
        genre TMDB gives), else from the .nfo files beside them. One genre each, its first. Changes nothing."""
        self.load()
        ui.title("Genres", "how many %s are in each" % self.noun[1])
        items = self.items()
        from_jf = self.jellyfin_genres()  # None: Jellyfin can't be asked (or didn't answer)
        jf = from_jf or {}
        # Jellyfin asleep or closed (this is read nightly): what it said before is kept, not blanked.
        before = mc.load_state("genres-" + self.kind) if from_jf is None and not self.jellyfin_why() else {}
        counts, unplaced, used, each = {}, 0, set(), {}
        conf = mc.Servers().conf.get("jellyfin") or {}
        with ui.progress(len(items), "Reading genres") as bar:
            for it in items:
                bar.update(note=it.name)
                g = jf.get(_path_key(mc.Servers.server_path(it, conf.get("path_map"))))
                if g:
                    used.add("Jellyfin")
                else:
                    g = self.nfo_genre(it)
                    if g:
                        used.add("the .nfo files")
                rel = it.relative_to(self.lib).as_posix()
                if not g and before.get(rel):
                    g = before[rel]
                    used.add("Jellyfin")
                each[rel] = g or ""
                if g:
                    counts[g] = counts.get(g, 0) + 1
                else:
                    unplaced += 1
        shown = dict(sorted(counts.items(), key=lambda kv: (-kv[1], kv[0])))
        where = " and ".join(w for w in ("Jellyfin", "the .nfo files") if w in used) or "nowhere yet"
        why = ""
        if not items:
            ui.warn("No %s in the library yet to count" % self.noun[1])
        elif not shown:
            # Nothing to read a genre from: said, with what would give them one.
            jf_why = (self.jellyfin_why() or "Jellyfin didn't answer") if from_jf is None else "Jellyfin has no genres for them"
            why = "%s; and none has an .nfo file beside it" % jf_why
            ui.warn("No genres for your %s: %s" % (self.noun[1], why))
        else:
            ui.ok("%s %s in %d genres, from %s" % (mc.fmt_n(len(items) - unplaced), self.noun[1], len(shown), where))
        if unplaced and shown:
            ui.say("%s %s have no genre yet" % (mc.fmt_n(unplaced), self.noun[1]))
        mc.save_state("genres-" + self.kind, each)  # each one's genre, for Library's table to filter by
        ui.result(action="genre-counts", ok=True, items=len(items), genres=shown, unplaced=unplaced, source=where, why=why, each=True)
        return True

    def jellyfin_why(self):
        """Why Tidy Up can't ask Jellyfin about this library, in words with the fix; "" when it can."""
        c = mc.Servers().conf.get("jellyfin") or {}
        if not c.get("url"):
            return "Jellyfin isn't installed here (it reads genres from the internet for every film and show)"
        if not mc.secret(c.get("key_env") or "JELLYFIN_API_KEY"):
            return ("Jellyfin's API key isn't set: make one in Jellyfin › Dashboard › API Keys, "
                    "and put it in Settings › Jellyfin (Jellyfin API key)")
        if self.kind not in (c.get("kinds") or []):
            return "Jellyfin has no library on this folder"
        return ""

    def jellyfin(self):
        """(url, headers) for Jellyfin when it serves this library and has its key, else None."""
        c = mc.Servers().conf.get("jellyfin") or {}
        key = mc.secret(c.get("key_env") or "JELLYFIN_API_KEY")
        if not c.get("url") or self.kind not in (c.get("kinds") or []) or not key:
            return None
        return c["url"].rstrip("/"), {"Authorization": 'MediaBrowser Token="%s"' % key, "X-Emby-Token": key}

    def without_posters(self):
        """The films or shows in this library Jellyfin shows with no poster: [{id, name}], or None
        without Jellyfin. Only those under this library's folder, as Jellyfin sees it."""
        jf = self.jellyfin()
        if not jf:
            return None
        c = mc.Servers().conf.get("jellyfin") or {}
        root = _path_key(mc.Servers.server_path(self.lib, c.get("path_map")))
        kind = "Movie" if self.kind == "movies" else "Series"
        try:
            got = mc.http_json("GET", jf[0] + "/Items?Recursive=true&IncludeItemTypes=%s&Fields=Path" % kind, headers=jf[1], timeout=60)
        except RuntimeError as e:
            ui.warn("Jellyfin didn't answer (%s); posters not checked" % e)
            return None
        out = []
        for i in (got or {}).get("Items") or []:
            p = _path_key(i.get("Path") or "")
            if i.get("Id") and not (i.get("ImageTags") or {}).get("Primary") and (p == root or p.startswith(root + "/")):
                out.append({"id": i["Id"], "name": i.get("Name") or Path(p).name})
        return sorted(out, key=lambda x: x["name"].casefold())

    def scan_posters(self):
        """For the scan: how many have no poster in Jellyfin (nothing when it isn't set up)."""
        bare = self.without_posters()
        if bare is None:
            return {}
        if bare:
            ui.kv("No poster in Jellyfin", mc.fmt_n(len(bare)))
        return {"posterless": len(bare), "posterless_list": [b["name"] for b in bare[:50]]}

    def posters(self):
        """Ask Jellyfin to look again for the posters it's missing: images only added, never replaced."""
        self.load()
        ui.title("%s library" % self.kind.title(), "posters Jellyfin is missing")
        bare = self.without_posters()
        if bare is None:
            mc.die("Jellyfin isn't set up for %s here (its address and JELLYFIN_API_KEY)." % self.kind)
        jf = self.jellyfin()
        asked, failed = 0, []
        with ui.progress(len(bare), "Asking Jellyfin") as bar:
            for b in bare:
                bar.update(note=b["name"])
                try:
                    mc.http_json("POST", jf[0] + "/Items/%s/Refresh?metadataRefreshMode=Default&imageRefreshMode=FullRefresh"
                                 "&replaceAllMetadata=false&replaceAllImages=false" % urllib.parse.quote(b["id"]), headers=jf[1])
                    asked += 1
                except RuntimeError as e:
                    failed.append(b["name"])
                    ui.to_log("NOTE   %s: %s" % (b["name"], e))
        ui.ok("Jellyfin is looking for %s posters; they show in a few minutes" % mc.fmt_n(asked))
        if failed:
            ui.warn("Jellyfin didn't take %s of them" % mc.fmt_n(len(failed)))
        ui.result(action="posters", ok=not failed, asked=asked, failed=failed[:20])
        return not failed

    def jellyfin_genres(self):
        """{the item's folder as Jellyfin sees it: its first genre}, or None without Jellyfin."""
        jf = self.jellyfin()
        if not jf:
            return None
        kind = "Movie" if self.kind == "movies" else "Series"
        try:
            got = mc.http_json("GET", jf[0] + "/Items?Recursive=true&IncludeItemTypes=%s&Fields=Genres,Path" % kind, headers=jf[1], timeout=60)
        except RuntimeError as e:
            ui.warn("Jellyfin didn't answer (%s): reading the .nfo files instead" % e)
            return None
        out = {}
        for i in (got or {}).get("Items") or []:
            p, g = i.get("Path") or "", [x for x in (i.get("Genres") or []) if x]
            if not p or not g:
                continue
            p = p.replace("\\", "/")
            # A film's path is its file; its folder is what's counted, unless it sits loose in the library.
            for k in {p, p.rsplit("/", 1)[0]} if kind == "Movie" else {p}:
                out.setdefault(_path_key(k), g[0])
        return out
