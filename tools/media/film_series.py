"""A collection in Jellyfin for each film series: Radarr knows which films belong together, Jellyfin which are here.
Infuse shows Jellyfin's collections too.

    movies_organizer.py series                    looks, changing nothing
    movies_organizer.py series --apply [id ...]   makes them, and adds the films that came since
    movies_organizer.py series-undo <run>         puts back what that run did

Jellyfin's API as read from its code at master (Dec 24, 2026):
  GET    /Items?IncludeItemTypes=Movie|BoxSet    the films, or the collections; ParentId for the films in one
  POST   /Collections?name=&ids=                 → {Id}
  POST   /Collections/{id}/Items?ids=            films; one in it already is passed over
  DELETE /Collections/{id}/Items?ids=
  DELETE /Items/{id}                             deletes an item with its files: only ever a collection Library made, and
                                                 only once Jellyfin has said again that it is one

Only a collection Library made is ever changed. One that's there already for the series (yours, or a plugin's) is left
alone and none is made beside it. One you delete isn't made again, a film you take out isn't put back, and what you add
stays. A film whose file was replaced is another item to Jellyfin: it goes back in."""
import copy
import os
import re
import urllib.parse
import zlib

import media_common as mc
import video_arr

ui = mc.ui

STATE = "film_series"
FRESH = {"made": {}, "dropped": [], "runs": {}}
ENOUGH = 2
KEEP_RUNS = 20
BATCH = 50   # ids in one address


def name_of(s):
    """A series' name as compared: "The Harry Potter Collection" is Harry Potter."""
    s = " ".join(re.findall(r"\w+", (s or "").casefold()))
    return re.sub(r"^the | (collection|saga|series|trilogy)$", "", s)


class Series:
    def __init__(self, eng):
        self.url, self.headers = eng.jellyfin()
        self.st = dict(copy.deepcopy(FRESH), **mc.load_state(STATE, {}))
        try:
            users = self.call("GET", "/Users") or []
            admin = next((u for u in users if (u.get("Policy") or {}).get("IsAdministrator")), None)
            self.user = "&userId=" + urllib.parse.quote(admin["Id"]) if admin else ""
        except RuntimeError as e:
            raise mc.Expected("Jellyfin isn't answering (%s): start it from Home, then try again. Nothing was changed." % e)

    def call(self, method, path):
        return mc.http_json(method, self.url + path, headers=self.headers, timeout=60)

    def items(self, query):
        got = self.call("GET", "/Items?%s&Fields=ProviderIds,Path%s" % (query, self.user))
        if not isinstance(got, dict) or "Items" not in got:
            raise RuntimeError("Jellyfin gave no list")
        return [i for i in got["Items"] if i.get("Id")]

    def save(self):
        self.st["runs"] = dict(list(self.st["runs"].items())[-KEEP_RUNS:])
        mc.save_state(STATE, self.st)

    def read(self, lib):
        """What each series has here and in Jellyfin's collections."""
        radarr = video_arr.ArrFiles("movies", lib)
        if not radarr.url:
            return []
        if not radarr.key:
            raise mc.Expected("Radarr isn't running: it knows which films belong together.")
        try:
            series = radarr.ask("GET", "collection") or []
        except RuntimeError as e:
            raise mc.Expected("Radarr isn't answering (%s). Nothing was changed." % e)
        try:
            self.films = {}
            for i in self.items("Recursive=true&IncludeItemTypes=Movie"):
                self.films.setdefault(tmdb(i), []).append(i["Id"])
            self.films.pop("", None)
            self.sets = {i["Id"]: i for i in self.items("Recursive=true&IncludeItemTypes=BoxSet")}
            self.inside = {cid: self.items("ParentId=%s" % cid) for cid in self.st["made"] if cid in self.sets}
        except RuntimeError as e:
            raise mc.Expected("Jellyfin isn't answering (%s). Nothing was changed." % e)
        for cid, m in list(self.st["made"].items()):
            if cid not in self.sets:
                del self.st["made"][cid]   # you deleted it: not made again
                self.st["dropped"].append(m["series"])
        self.save()
        return self.rows(series)

    def rows(self, series):
        ours = {m["series"]: cid for cid, m in self.st["made"].items()}
        theirs = [i for cid, i in self.sets.items() if cid not in self.st["made"]]
        names, ids = {name_of(i.get("Name")) for i in theirs}, {tmdb(i) for i in theirs} - {""}
        out = []
        for s in sorted(series, key=lambda s: mc.name_key(s.get("title") or "")):
            sid = str(s.get("tmdbId") or "")
            here = [t for t in (str(f.get("tmdbId") or "") for f in s.get("movies") or []) if t in self.films]
            if not sid or not s.get("title"):
                continue
            if sid not in ours:
                if len(here) >= ENOUGH and sid not in self.st["dropped"] and sid not in ids and name_of(s["title"]) not in names:
                    out.append({"id": sid, "name": s["title"], "series": sid, "add": {t: self.films[t] for t in here}})
                continue
            cid = ours[sid]
            given, has = self.st["made"][cid]["given"], {i["Id"] for i in self.inside[cid]}
            # Given before under the same id and not in it now: you took it out.
            add = {t: new for t in here for new in [[i for i in self.films[t] if i not in has and i not in given.get(t, [])]] if new}
            if add:
                mark = zlib.crc32(" ".join(sorted(i for v in add.values() for i in v)).encode())
                out.append({"id": "%s+%08x" % (sid, mark), "name": s["title"], "series": sid, "cid": cid, "add": add})
        return out

    def put_in(self, cid, ids):
        for i in range(0, len(ids), BATCH):
            self.call("POST", "/Collections/%s/Items?ids=%s" % (cid, ",".join(ids[i:i + BATCH])))

    def do(self, r):
        ids = [i for v in r["add"].values() for i in v]
        cid = r.get("cid")
        back = self.st["runs"].setdefault(os.environ.get("HOMELAB_MEDIA_RUN") or "terminal", [])
        if not cid:
            cid = (self.call("POST", "/Collections?name=%s&ids=%s" % (urllib.parse.quote(r["name"]), ",".join(ids[:BATCH]))) or {}).get("Id")
            if not cid:
                raise RuntimeError("Jellyfin didn't make it")
            self.st["made"][cid] = {"series": r["series"], "name": r["name"], "given": r["add"]}
            self.sets[cid], self.inside[cid] = {"Id": cid, "Name": r["name"]}, []
            back.append({"made": cid})
            ids = ids[BATCH:]
        else:
            back.append({"id": cid, "add": ids})
            given = self.st["made"][cid]["given"]
            for t, new in r["add"].items():
                given[t] = given.get(t, []) + new
        self.save()
        self.put_in(cid, ids)

    def undo(self, r):
        cid = r.get("made") or r["id"]
        m = self.st["made"].get(cid)
        there = [i for i in self.items("Recursive=true&IncludeItemTypes=BoxSet") if i["Id"] == cid]
        if not m or not there:
            self.st["made"].pop(cid, None)
            return 0
        if "add" in r:
            for i in range(0, len(r["add"]), BATCH):
                self.call("DELETE", "/Collections/%s/Items?ids=%s" % (cid, ",".join(r["add"][i:i + BATCH])))
            m["given"] = {t: v for t, v in ((t, [i for i in ids if i not in r["add"]]) for t, ids in m["given"].items()) if v}
            return 1
        given = {i for v in m["given"].values() for i in v}
        mine = [i for i in self.items("ParentId=%s" % cid) if i["Id"] not in given]
        if not mine and there[0].get("Type") == "BoxSet":
            self.call("DELETE", "/Items/%s" % cid)
        del self.st["made"][cid]
        return 0 if mine else 1   # with a film of your own in it, it's yours now


def tmdb(item):
    return str({k.lower(): v for k, v in (item.get("ProviderIds") or {}).items()}.get("tmdb") or "")


def series(eng, only, apply=False):
    eng.load()
    if not eng.jellyfin():
        ui.say("Jellyfin isn't set up for these films here.")
        ui.result(action="series", ok=True, media="movies", skipped=True, count=0, rows=[])
        return
    s = Series(eng)
    rows = s.read(eng.lib)
    done, stuck, stopped = 0, [], False
    if apply:
        todo = [r for r in rows if not only or r["id"] in only]
        with ui.progress(len(todo), "Film series") as bar:
            for r in todo:
                try:
                    s.do(r)
                    done += 1
                except RuntimeError as e:
                    stuck.append({"id": r["id"], "name": r["name"], "why": str(e)})
                    ui.warn("%s: %s" % (r["name"], e))
                except KeyboardInterrupt:
                    stopped = True   # what's done is told, and its Undo stays
                    break
                bar.update(note=r["name"])
        # Jellyfin files new ones a moment later: what's left is told from here, not asked for again.
        fixed = {r["id"] for r in todo[:done + len(stuck)]} - {x["id"] for x in stuck}
        rows = [r for r in rows if r["id"] not in fixed]
    ui.ok("%s film series to collect" % mc.fmt_n(len(rows)))
    ui.result(action="series", ok=True, media="movies", applied=apply, done=done, failed=len(stuck), stuck=stuck, stopped=stopped,
              count=len(rows), rows=[{"id": r["id"], "name": r["name"]} for r in rows])


def undo(eng, args):
    if len(args) != 1:
        mc.die("Which run?", "movies_organizer.py series-undo <run>")
    eng.load()
    back = mc.load_state(STATE, {}).get("runs", {}).get(args[0])
    if not back or not eng.jellyfin():
        raise mc.Expected("There is nothing to put back.")
    s = Series(eng)
    restored, left = 0, []
    for r in reversed(back):
        try:
            restored += s.undo(r)
        except RuntimeError as e:
            left.insert(0, r)
            ui.warn(str(e))
    if left:
        s.st["runs"][args[0]] = left
    else:
        del s.st["runs"][args[0]]
    s.save()
    if left and not restored:
        raise mc.Expected("Jellyfin didn't take it back. Nothing was changed.")
    ui.result(action="series-undo", ok=not left, media="movies", restored=restored, failed=len(left))
