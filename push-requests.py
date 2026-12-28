#!/usr/bin/env python3
"""Follows every Seerr request until it is in Jellyfin, which Infuse reads.
It has Homelab Wizard look now for what is missing, adds the links that already came (each opened first, to see that
it plays and is no trailer), and tells Jellyfin. Only what is missing is added. Nothing is downloaded to the drive or
deleted, and no key is printed."""
import json, os, re, subprocess, sys, time, urllib.error, urllib.parse, urllib.request
from datetime import datetime, timezone
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

NOW = datetime.now(timezone.utc)
SECRETS = []


def say(s=""):
    s = re.sub(r"https?://\S+", "<link>", str(s))
    for k in SECRETS:
        s = s.replace(k, "<key>")
    print(s, flush=True)


def when(s):
    try:
        return datetime.strptime(re.sub(r"(\.\d+)?(Z|[+-]\d\d:\d\d)$", "", s), "%Y-%m-%dT%H:%M:%S").replace(tzinfo=timezone.utc) \
            if str(s).endswith("Z") else datetime.fromisoformat(re.sub(r"\.\d+", "", s))
    except (TypeError, ValueError):
        return None


def ago(s):
    t = when(s)
    if not t or t.year < 2000:
        return "never"
    m = (NOW - t).total_seconds() / 60
    side = "ago" if m >= 0 else "from now"
    m = abs(m)
    return "%d min %s" % (m, side) if m < 120 else "%d h %s" % (m / 60, side) if m < 2880 else "%d days %s" % (m / 1440, side)


def docker(*a, errors=False):
    for d in ("docker", "/usr/local/bin/docker", "/opt/homebrew/bin/docker", str(Path.home() / ".orbstack/bin/docker")):
        try:
            r = subprocess.run([d] + list(a), capture_output=True, text=True, timeout=60)
            return r.stdout + (r.stderr if errors else "")
        except FileNotFoundError:
            continue
    sys.exit("docker wasn't found.")


def load(p):
    try:
        return json.loads(Path(p).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}


ids = docker("ps", "-aq").split()
boxes = {}
for c in json.loads(docker("inspect", *ids) or "[]") if ids else []:
    svc = (c["Config"].get("Labels") or {}).get("com.docker.compose.service")
    if svc and (svc not in boxes or c["State"]["Running"]):
        boxes[svc] = c


class App:
    def __init__(self, name, port, api):
        self.name, self.box, self.key, self.base, self.api = name, boxes.get(name), "", "", api
        if not self.box:
            return
        for m in self.box.get("Mounts") or []:
            d = Path(m.get("Source") or "")
            if (d / "config.xml").is_file():
                k = re.search(r"<ApiKey>(\w+)</ApiKey>", (d / "config.xml").read_text(errors="replace"))
                self.key = k.group(1) if k else self.key
            elif name == "seerr" and (d / "settings.json").is_file():
                self.key = (load(d / "settings.json").get("main") or {}).get("apiKey") or ""
        if self.key:
            SECRETS.append(self.key)
        for b in ((self.box.get("NetworkSettings") or {}).get("Ports") or {}).get("%d/tcp" % port) or []:
            self.base = "http://127.0.0.1:%s" % b["HostPort"]

    @property
    def up(self):
        return bool(self.box and self.box["State"]["Running"])

    def get(self, path, timeout=30, **q):
        url = self.base + self.api + path + ("?" + urllib.parse.urlencode(q) if q else "")
        with urllib.request.urlopen(urllib.request.Request(url, headers={"X-Api-Key": self.key}), timeout=timeout) as r:
            return json.loads(r.read())


def tried(what, f):
    try:
        return f()
    except (OSError, ValueError, KeyError, TypeError) as e:
        say("  ! %s: %s" % (what, "answered %d" % e.code if isinstance(e, urllib.error.HTTPError) else e))
        return None


seerr, sonarr, radarr, prowlarr = App("seerr", 5055, "/api/v1/"), App("sonarr", 8989, "/api/v3/"), App("radarr", 7878, "/api/v3/"), App("prowlarr", 9696, "/api/v1/")

root = None
for c in boxes.values():
    lab = c["Config"].get("Labels") or {}
    for s in [lab.get("com.docker.compose.project.working_dir") or ""] + (lab.get("com.docker.compose.project.config_files") or "").split(","):
        for d in ([Path(s)] + list(Path(s).parents)) if s else []:
            if (d / "data" / "links-best.json").is_file() or (d / "data" / "media.json").is_file():
                root = root or d
if not root and (Path.home() / "homelab" / "data").is_dir():
    root = Path.home() / "homelab"
env = {}
if root and (root / ".env").is_file():
    for line in (root / ".env").read_text(errors="replace").splitlines():
        k, eq, v = line.partition("=")
        if eq and not k.startswith("#"):
            env[k.strip()] = v.strip().strip("'\"")
torbox = env.get("TORBOX_API_KEY", "")
if torbox:
    SECRETS.append(torbox)

OVERLOOK = re.compile(r"(?i)existing file|disk space|free space|not monitored|same torrent hash|recent grab|in queue|seeder|is not wanted in profile|larger than maximum|smaller than minimum")


def cached(hashes):
    have = set()
    hashes = sorted(hashes)
    for i in range(0, len(hashes), 80):
        q = urllib.parse.urlencode({"format": "object", "list_files": "false", "hash": ",".join(hashes[i:i + 80])})
        r = urllib.request.Request("https://api.torbox.app/v1/api/torrents/checkcached?" + q, headers={"Authorization": "Bearer " + torbox, "User-Agent": "homelab"})
        with urllib.request.urlopen(r, timeout=60) as a:
            d = json.loads(a.read()).get("data") or {}
        have |= {str(h.get("hash") if isinstance(h, dict) else h).lower() for h in d}
    return have


def search(app, **q):
    rels = tried("the search", lambda: app.get("release", timeout=240, **q))
    if rels is None:
        return
    by = {str(r.get("infoHash") or "").lower() or (re.findall(r"(?i)btih:([0-9a-f]{40})", (r.get("magnetUrl") or "") + (r.get("guid") or "")) or [""])[0].lower(): r for r in rels if r.get("protocol") == "torrent"}
    none = sum(1 for r in rels if r.get("protocol") == "torrent") - len([h for h in by if h])
    by.pop("", None)
    have = tried("TorBox", lambda: cached(by)) if by and torbox else set()
    if have is None:
        return
    why = {}
    for r in rels:
        for w in r.get("rejections") or []:
            if not OVERLOOK.search(w):
                w = re.sub(r"\[.*?\]", "", w)[:90]
                why[w] = why.get(w, 0) + 1
    ready = [by[h] for h in by if h in have]
    fit = [r for r in ready if not any(not OVERLOOK.search(w) for w in r.get("rejections") or [])]
    say("      %d found, %d without a hash; TorBox has %d ready, %d of them fit" % (len(rels), max(0, none), len(ready), len(fit)))
    for r in sorted(fit or ready, key=lambda r: -r.get("size", 0))[:3]:
        bad = str(r.get("infoHash") or "").lower() in (best.get("bad") or {})
        say("      ready: %s  %s%s" % (r["quality"]["quality"]["name"], r.get("title", "")[:80], "  (set aside)" if bad else ""))
    for w, n in sorted(why.items(), key=lambda kv: -kv[1])[:3]:
        say("      turned down %d: %s" % (n, w))



best = load(root / "data" / "links-best.json") if root else {}
media = load(root / "data" / "media.json") if root else {}

MAX = float(os.environ.get("FOLLOW_MAX", 45 * 60))
STEP = float(os.environ.get("FOLLOW_STEP", 20))
START = time.time()
decy = App("decypharr", 8282, "")
APP = {"tv": sonarr, "movie": radarr}
JKEY = env.get("JELLYFIN_API_KEY", "").strip()
JBASE = "http://127.0.0.1:%s" % (env.get("JELLYFIN_PORT") or "8096")
for k in (JKEY, env.get("DECYPHARR_API_TOKEN", "")):
    if len(k) > 5:
        SECRETS.append(k)


def homelab(*a):
    """Homelab Wizard's own command: whether it worked, and its last line."""
    for p in (os.environ.get("HOMELAB_CLI", ""), "/Applications/Homelab Wizard.app/Contents/Helpers/homelab", str(Path.home() / "Applications/Homelab Wizard.app/Contents/Helpers/homelab"), str(root / "homelab")):
        if p and os.access(p, os.X_OK):
            r = subprocess.run([p, "--root", str(root)] + list(a) if p != str(root / "homelab") else [p] + list(a), capture_output=True, text=True, timeout=600, stdin=subprocess.DEVNULL)
            return r.returncode == 0, ((r.stdout + r.stderr).strip().splitlines() or [""])[-1]
    return False, "Homelab Wizard's command wasn't found"


def jelly(path, body=None, **q):
    r = urllib.request.Request(JBASE + path + ("?" + urllib.parse.urlencode(q) if q else ""), data=json.dumps(body).encode() if body else None,
                               headers={"Authorization": 'MediaBrowser Token="%s"' % JKEY, "Content-Type": "application/json"})
    with urllib.request.urlopen(r, timeout=60) as a:
        d = a.read()
        return json.loads(d) if d.strip() else {}


def asked():
    """Every request still open or partly there, one per title: (kind, tmdb) to what is known of it."""
    out, skip = {}, 0
    while True:
        page = seerr.get("request", take=100, skip=skip, sort="added", filter="all")
        got = page.get("results") or []
        for r in got:
            md, kind = r.get("media") or {}, r.get("type")
            if kind not in APP or r.get("status") == 3:
                continue
            t = out.setdefault((kind, md.get("tmdbId")), {"kind": kind, "tmdb": md.get("tmdbId"), "tvdb": md.get("tvdbId"), "seasons": set(), "status": r.get("status"), "arr": md.get("externalServiceId"), "asked": r.get("createdAt") or ""})
            t["seasons"] |= {s.get("seasonNumber") for s in r.get("seasons") or []}
            t["status"] = max(t["status"], r.get("status"), key=lambda s: {4: 3, 1: 2}.get(s, 1))
        skip += len(got)
        if not got or skip >= (page.get("pageInfo") or {}).get("results", 0):
            return out


def jellyfin_has():
    """Films by TMDB number, and shows by TVDB and TMDB number."""
    films, shows = set(), {}
    if not JKEY:
        return None
    for i in jelly("/Items", Recursive="true", IncludeItemTypes="Movie,Series", Fields="ProviderIds").get("Items") or []:
        ids = {k.lower(): str(v) for k, v in (i.get("ProviderIds") or {}).items()}
        if i.get("Type") == "Movie":
            films.add(ids.get("tmdb"))
        else:
            for k in ("tvdb", "tmdb"):
                if ids.get(k):
                    shows.setdefault((k, ids[k]), []).append(i["Id"])
    return films, shows


def jellyfin_episodes(ids):
    have = set()
    for i in ids:
        for e in jelly("/Items", ParentId=i, Recursive="true", IncludeItemTypes="Episode").get("Items") or []:
            if e.get("LocationType") != "Virtual" and e.get("IndexNumber") is not None:
                have |= {(e.get("ParentIndexNumber"), n) for n in range(e["IndexNumber"], (e.get("IndexNumberEnd") or e["IndexNumber"]) + 1)}
    return have


def tell(app, paths):
    """Jellyfin looks at these folders again."""
    ups = []
    for p in sorted(paths):
        for m in app.box.get("Mounts") or []:
            t = (m.get("Destination") or "").rstrip("/")
            if t and p.startswith(t + "/"):
                ups.append({"Path": m["Source"] + p[len(t):], "UpdateType": "Created"})
    if ups:
        jelly("/Library/Media/Updated", {"Updates": ups})


NAMES, TOLD = {}, {}
WHY = {"none": "no site has a copy of it", "not-ready": "found, but TorBox doesn't have it ready", "refused": "TorBox wouldn't take it", "resting": "a search site is resting", "no-answer": "an app didn't answer"}


def name(t):
    k = (t["kind"], t["tmdb"])
    if k not in NAMES:
        try:
            i = seerr.get("%s/%s" % k)
            NAMES[k] = i.get("name") or i.get("title") or "?"
        except (OSError, ValueError):
            return "?"
    return NAMES[k]


def looks(rec, key):
    """How homelab's look for it stands: words, and whether it can still move."""
    t = (rec.get("titles") or {}).get(key)
    if not t:
        return "homelab is about to look", True
    if t.get("sent"):
        return "found, on its way", True
    if not t.get("looks"):
        return "homelab is about to look", True
    return WHY.get(t.get("why"), "looked %d times" % t["looks"]) + ", next look %s" % ago(t.get("next")), False


def state(t, films, shows, rec, jf):
    """(where, words, moving): where is in, part, wait, stuck or later."""
    app, tv = APP[t["kind"]], t["kind"] == "tv"
    if t["status"] == 1:
        return "stuck", "waits for your approval in Seerr", False
    x = (shows if tv else films).get(t["tvdb"] if tv else t["tmdb"]) or ({} if not tv else next((s for s in shows.values() if s.get("tmdbId") and s.get("tmdbId") == t["tmdb"]), {}))
    if not x:
        if t["status"] == 4:
            return "stuck", "Seerr couldn't hand it to %s, homelab tries again" % app.name.title(), True
        if t["status"] == 5:
            return "gone", "", False
        return "stuck", "not in %s" % app.name.title(), time.time() - START < 300
    t["x"] = x
    if not tv:
        t["miss"] = []
        if x.get("hasFile"):
            p = (x.get("movieFile") or {}).get("path")
            if jf is None or str(t["tmdb"]) in jf[0]:
                return "in", ((x.get("movieFile") or {}).get("quality") or {}).get("quality", {}).get("name", ""), False
            first = TOLD.setdefault(x["id"], time.time())
            if first == TOLD[x["id"]] and x["id"] not in TOLD.get("sent", set()):
                TOLD.setdefault("sent", set()).add(x["id"])
                tell(app, {p} if p else set())
            return "wait", "added, Jellyfin doesn't show it yet", time.time() - first < 600
        if not x.get("monitored"):
            return "stuck", "turned off (not monitored) in Radarr", False
        if not x.get("isAvailable"):
            d = [when(x[k]) for k in ("digitalRelease", "physicalRelease") if x.get(k)]
            d = [k for k in d if k and k > NOW]
            return "later", "not out at home yet" + (", %s" % min(d).strftime("%b %d, %Y") if d else ""), False
        t["miss"] = [dict(movieId=x["id"])]
        w, m = looks(rec, "film-%d" % x["id"])
        return "wait" if m else "stuck", w, m
    eps = [e for e in app.get("episode", seriesId=x["id"], includeEpisodeFile="true") if e.get("seasonNumber") in t["seasons"]]
    out = [e for e in eps if e.get("airDateUtc") and when(e["airDateUtc"]) <= datetime.now(timezone.utc)]
    if not out:
        nxt = sorted(e["airDateUtc"] for e in eps if e.get("airDateUtc"))
        return "later", "nothing has aired yet" + (", first %s" % when(nxt[0]).strftime("%b %d, %Y") if nxt else ""), False
    miss, have = [e for e in out if not e.get("hasFile")], [e for e in out if e.get("hasFile")]
    if jf is not None and have:
        ids = {i for k in (("tvdb", str(t["tvdb"])), ("tmdb", str(t["tmdb"]))) for i in jf[1].get(k) or []}
        there = jellyfin_episodes(ids)
        unseen = [e for e in have if (e["seasonNumber"], e["episodeNumber"]) not in there]
    else:
        unseen = []
    off = [e for e in miss if not e.get("monitored") or not x.get("monitored")]
    t["miss"] = [dict(seriesId=x["id"], seasonNumber=n) for n in sorted({e["seasonNumber"] for e in miss if e not in off})]
    count = "%d of %d episodes" % (len(have) - len(unseen), len(out))
    said, moving = [], False
    for q in t["miss"]:
        w, m = looks(rec, "season-%d-%d" % (x["id"], q["seasonNumber"]))
        said.append("season %d: %s" % (q["seasonNumber"], w))
        moving = moving or m
    if off:
        said.append("%d turned off (not monitored) in Sonarr" % len(off))
    if unseen:
        new = {(e.get("episodeFile") or {}).get("path") for e in unseen} - TOLD.setdefault(("told", x["id"]), set()) - {None}
        if new:
            TOLD[("told", x["id"])] |= new
            TOLD[("at", x["id"])] = time.time()
            tell(app, new)
        moving = moving or time.time() - TOLD.get(("at", x["id"]), 0) < 600
        said.append("%d added, Jellyfin doesn't show them yet" % len(unseen))
    if not said:
        return "in", count, False
    return "wait" if moving else "stuck", count + "; " + "; ".join(said), moving


def look():
    """Where every request is now."""
    films = {m.get("tmdbId"): m for m in radarr.get("movie", timeout=60)}
    shows = {s.get("tvdbId"): s for s in sonarr.get("series", timeout=60)}
    rec, jf = load(root / "data" / "links-best.json"), jellyfin_has()
    out = {}
    for k, t in asked().items():
        if k in DONE:
            out[k] = (t, DONE[k])
            continue
        s = state(t, films, shows, rec, jf)
        if s[0] == "gone":  # asked for once, and taken out of the library since
            continue
        if s[0] == "in":
            DONE[k] = s
        out[k] = (t, s)
    return out


DONE, TRIED = {}, {}
TOKEN = env.get("DECYPHARR_API_TOKEN", "")
for m in (decy.box or {}).get("Mounts") or []:
    TOKEN = load(Path(m.get("Source") or "") / "auth.json").get("api_token") or TOKEN
if len(TOKEN) > 5:
    SECRETS.append(TOKEN)


def came():
    """Every folder Decypharr has ready, by its download's number."""
    out, page, pages = {}, 1, 1
    while page <= pages and page <= 500:
        q = urllib.request.Request("%s/api/browse/__all__?limit=100&page=%d" % (decy.base, page), headers={"Authorization": "Bearer " + TOKEN})
        with urllib.request.urlopen(q, timeout=60) as a:
            d = json.loads(a.read())
        for e in d.get("entries") or []:
            out[str(e.get("info_hash") or "").upper()] = e.get("name") or ""
        pages, page = d.get("total_pages") or 1, page + 1
    return out


def links(app, folder):
    """The folder's links: address by path."""
    sh = 'find "$1" -type f -name "*.strm" ! -name "._*" -exec sh -c \'for f; do printf "%s\\t" "$f"; head -n1 "$f"; echo; done\' sh {} +'
    return dict(x.split("\t", 1) for x in docker("exec", app.box["Id"], "sh", "-c", sh, "sh", folder).splitlines() if "\t" in x and "/stream/" in x)


def size(address):
    """The video's size, or 0 when it doesn't play."""
    u = urllib.parse.urlsplit(address.strip())
    try:
        q = urllib.request.Request(decy.base + u.path + ("?" + u.query if u.query else ""), headers={"Range": "bytes=0-65535"})
        with urllib.request.urlopen(q, timeout=90) as a:
            b = a.read(65536)
            m = re.search(r"/(\d+)$", a.headers.get("Content-Range") or "")
            return int(m.group(1)) if m and (b[:4] == b"\x1a\x45\xdf\xa3" or b[4:8] == b"ftyp") else 0
    except (OSError, ValueError):
        return 0


def send(app, path, body):
    q = urllib.request.Request(app.base + app.api + path, data=json.dumps(body).encode(), headers={"X-Api-Key": app.key, "Content-Type": "application/json"})
    with urllib.request.urlopen(q, timeout=60) as a:
        return json.loads(a.read() or b"{}")


def grade(q):
    q = q.get("quality") or {}
    return q.get("resolution") or 0, "remux" in str(q.get("name")).lower(), "web" in str(q.get("name")).lower() or "blu" in str(q.get("name")).lower()


def add(t, here, rec):
    """Adds what came for this title and is still missing; how many files."""
    app, tv, x = APP[t["kind"]], t["kind"] == "tv", t["x"]
    hist = app.get("history/series", seriesId=x["id"]) if tv else app.get("history/movie", movieId=x["id"])
    got = []
    for h in sorted(hist, key=lambda h: h.get("date") or "", reverse=True):
        d = str(h.get("downloadId") or "").upper()
        w = when(h.get("date"))
        if h.get("eventType") == "grabbed" and d in here and d not in got and w and (NOW - w).total_seconds() < 7 * 86400 and time.time() - TRIED.get(d, 0) > 180:
            got.append(d)
    need = {}
    if tv:
        need = {e["id"]: e for e in app.get("episode", seriesId=x["id"]) if not e.get("hasFile") and e.get("seasonNumber") in t["seasons"]}
    added = 0
    for d in got:
        if tv and not need:
            break
        TRIED[d] = time.time()
        folder = "/downloads/strm/" + here[d]
        at = links(app, folder)
        if not here[d] or not at:
            continue
        pick = []
        for i in app.get("manualimport", timeout=180, folder=folder, filterExistingFiles="false"):
            if i.get("path") not in at or not i.get("quality"):
                continue
            eps = [e["id"] for e in i.get("episodes") or []] if tv else []
            if tv and (not eps or any(e not in need for e in eps) or (i.get("series") or {}).get("id") != x["id"]):
                continue
            least = 3e6 * (sum(need[e].get("runtime") or x.get("runtime") or 20 for e in eps) if tv else x.get("runtime") or 80) * (0.5 if tv else 1)
            pick.append((i, eps, least))
        with ThreadPoolExecutor(6) as pool:
            sizes = list(pool.map(lambda p: size(at[p[0]["path"]]), pick))
        good = sorted(((n, k) for k, n in enumerate(sizes) if n >= pick[k][2]), reverse=True)
        files = []
        for n, k in good if tv else good[:1]:
            i, eps, _ = pick[k]
            if any(e not in need for e in eps):
                continue
            for e in eps:
                need.pop(e)
            f = {"path": i["path"], "folderName": here[d], "downloadId": d, "quality": i["quality"], "languages": i.get("languages"),
                 "releaseGroup": i.get("releaseGroup"), "indexerFlags": i.get("indexerFlags")}
            q = ((rec.get("swaps") or {}).get(d.lower()) or {}).get("quality")
            if q and grade(q) > grade(i["quality"]):  # as the search said it, when the link's own name says less
                f["quality"] = q
            f.update({"seriesId": x["id"], "episodeIds": eps, "releaseType": i.get("releaseType")} if tv else {"movieId": x["id"]})
            files.append({a: b for a, b in f.items() if b is not None})
        if not files:
            continue
        c = send(app, "command", {"name": "ManualImport", "importMode": "copy", "files": files})
        end = time.time() + 90
        while c.get("id") and c.get("status") not in ("completed", "failed", "aborted") and time.time() < end:
            time.sleep(min(STEP, 2))
            c = app.get("command/%d" % c["id"])
        added += len(files)
        say("  + %s: %d %s handed to %s" % (name(t), len(files), "episodes" if tv else "film", app.name.title()))
        if not tv:
            break
    if added and x.get("path"):
        tell(app, {x["path"]})
    return added


def push(now):
    """What came and isn't added yet, for every title still missing something."""
    left = [t for t, s in now.values() if s[0] in ("wait", "stuck") and t.get("miss")]
    if not left or not TOKEN:
        return 0
    here, rec, n = came(), load(root / "data" / "links-best.json"), 0
    for t in left:
        try:
            n += add(t, here, rec)
        except (OSError, ValueError, KeyError, TypeError) as e:
            say("  ! %s: %s" % (name(t), ("answered %d" % e.code) if isinstance(e, urllib.error.HTTPError) else e))
    return n


def follow():
    first, now, shown, fails = True, {}, {}, 0
    while True:
        try:
            now, fails = look(), 0
        except (OSError, ValueError, KeyError, TypeError) as e:
            fails += 1
            if fails > 15:
                raise
            if fails == 3:
                say("  ! an app isn't answering, still trying: %s" % (("answered %d" % e.code) if isinstance(e, urllib.error.HTTPError) else e))
            time.sleep(min(STEP, 20))
            continue
        ins = [k for k, (t, s) in now.items() if s[0] == "in"]
        if first:
            say("\n%d requests, %d in Infuse already" % (len(now), len(ins)))
        for k, (t, s) in sorted(now.items(), key=lambda kv: (kv[1][1][0], kv[1][0]["asked"])):
            words = re.sub(r", next look.*?(?=;|$)", "", s[1])
            if s[0] == "in" and not first and shown.get(k, ("",))[0] != "in":
                say("  \u2713 %s: in Infuse%s" % (name(t), ", " + s[1] if s[1] else ""))
            elif s[0] in ("wait", "stuck") and shown.get(k) != (s[0], words):
                say("  %s %s: %s" % ("\u2026" if s[2] else "\u2022", name(t), words))
            shown[k] = (s[0], words)
        first = False
        try:
            if push(now):
                continue
        except (OSError, ValueError, KeyError, TypeError) as e:
            say("  ! Decypharr: %s" % (("answered %d" % e.code) if isinstance(e, urllib.error.HTTPError) else e))
        asking = (root / "data" / "links-again").exists()
        if asking and time.time() - START > 420 and not TOLD.get("asleep"):
            TOLD["asleep"] = True
            say("  ! Homelab Wizard hasn't begun to look after 7 minutes: open the app on the Mac")
        if not asking and not any(s[2] for t, s in now.values()):
            return now
        if time.time() - START > MAX:
            return now
        time.sleep(STEP)


def closer(now):
    """For what can't come by itself: what the sites have, and why it was turned down."""
    left = [(t, s) for t, s in now.values() if s[0] in ("wait", "stuck") and t.get("miss")]
    if left:
        say("\nA closer look at %d of the %d still missing" % (min(len(left), 6), len(left)))
    for t, s in sorted(left, key=lambda v: v[0]["asked"], reverse=True)[:6]:
        app = APP[t["kind"]]
        say("\n  %s: %s" % (name(t), s[1]))
        hist = tried("history", lambda: app.get("history/series", seriesId=t["x"]["id"]) if t["kind"] == "tv" else app.get("history/movie", movieId=t["x"]["id"])) or []
        tries = load(root / "data" / "links-filed.json").get("tries") or {}
        for h in sorted(hist, key=lambda h: h.get("date", ""), reverse=True)[:2]:
            n = tries.get(str(h.get("downloadId") or "").upper()) or {}
            say("      %s %s %s%s" % (ago(h.get("date")), h.get("eventType"), (h.get("sourceTitle") or "")[:70], ", tried to file %d times" % n["count"] if n else ""))
        search(app, **t["miss"][0])
    logs = []
    if decy.up:
        logs = docker("logs", "--tail", "600", decy.box["Id"], errors=True).splitlines()
    n = {}
    for x in logs:
        if re.search(r"(?i)\b(err|error|wrn|warn|fail)", x):
            x = re.sub(r"\x1b\[[0-9;]*m", "", x)
            x = re.sub(r"[0-9a-f]{32,}|\d+", "#", x)[:170]
            n[x] = n.get(x, 0) + 1
    if n and left:
        say("\n  Decypharr's most common errors")
        for x, c in sorted(n.items(), key=lambda kv: -kv[1])[:4]:
            say("  %4d  %s" % (c, x))
    for app in (sonarr, radarr, prowlarr):
        for h in (tried(app.name, lambda: app.get("health")) or []) if left and app.up and app.base else []:
            say("  %s says: %s" % (app.name.title(), (h.get("message") or "")[:200]))


def main():
    if not root:
        sys.exit("The homelab folder wasn't found.")
    for a in (seerr, decy):
        if not a.up or not a.base:
            sys.exit("%s isn't running. Start it in Homelab Wizard, then run this again." % a.name.title())
    ok, v = homelab("version")
    say("\nHomelab Wizard %s" % (v if ok else "?"))
    rest = [x for x in media.get("arrStopped") or [] if media.get("arrResting")]
    if rest:
        say("  Waking the resting apps\u2026")
        ok, said = homelab("start", *rest)
        if not ok:
            say("  ! %s" % said)
    for _ in range(40):
        ids = docker("ps", "-aq").split()
        for c in json.loads(docker("inspect", *ids) or "[]") if ids else []:
            svc = (c["Config"].get("Labels") or {}).get("com.docker.compose.service")
            if svc in ("sonarr", "radarr", "prowlarr") and c["State"]["Running"]:
                boxes[svc] = c
        for a, p in ((sonarr, 8989), (radarr, 7878), (prowlarr, 9696)):
            a.__init__(a.name, p, a.api)
        try:
            sonarr.get("system/status"), radarr.get("system/status")
            break
        except (OSError, ValueError):
            time.sleep(3)
    else:
        sys.exit("Sonarr or Radarr isn't answering.")
    if not load(root / "data" / "links-best.json").get("on"):
        sys.exit("Best versions is off: turn it on in Library, then run this again.")
    if not torbox:
        sys.exit("The TorBox key isn't in Sign-in details.")
    if not JKEY:
        say("  ! No Jellyfin key in Sign-in details: this can only say what Sonarr and Radarr have")
    ok, said = homelab("links", "best", "--again")
    say("  Homelab is looking for everything that's missing" if ok else "  ! %s" % said)
    say("  Up to %d minutes. You can close this: homelab carries on by itself." % (MAX / 60))
    now = follow()
    by = {}
    for t, s in now.values():
        by.setdefault(s[0], []).append((name(t), s[1]))
    closer(now)
    say("\n%d of %d requests are in Infuse" % (len(by.get("in", [])), len(now)))
    for k, w in (("wait", "Still coming"), ("stuck", "Not there"), ("later", "Not out yet")):
        if by.get(k):
            say("\n%s: %d" % (w, len(by[k])))
            for n, s in sorted(by[k]):
                say("  %s: %s" % (n, s))


try:
    main()
except KeyboardInterrupt:
    say("\nStopped. Homelab carries on by itself.")
except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as e:
    say("\nIt stopped: %s, %s" % (type(e).__name__, ("answered %d" % e.code) if isinstance(e, urllib.error.HTTPError) else e))
