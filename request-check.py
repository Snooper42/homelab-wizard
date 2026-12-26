#!/usr/bin/env python3
"""Why requests haven't arrived. Only reads: nothing is changed, and no key is printed."""
import json, os, re, subprocess, sys, urllib.error, urllib.parse, urllib.request
from datetime import datetime, timezone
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


def docker(*a):
    for d in ("docker", "/usr/local/bin/docker", "/opt/homebrew/bin/docker", str(Path.home() / ".orbstack/bin/docker")):
        try:
            return subprocess.run([d] + list(a), capture_output=True, text=True, timeout=60).stdout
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

say("\nApps")
for a in (seerr, sonarr, radarr, prowlarr, App("decypharr", 8282, "")):
    say("  %-10s %s" % (a.name, "not installed" if not a.box else "running since %s" % ago(a.box["State"]["StartedAt"]) if a.up else "stopped %s" % ago(a.box["State"]["FinishedAt"])))

best, filed, media, req = {}, {}, {}, {}
if root:
    best, filed, media, req = (load(root / "data" / n) for n in ("links-best.json", "links-filed.json", "media.json", "requests.json"))
    say("\nHomelab's records")
    p = root / "data" / "links-best.json"
    say("  Best versions %s, saved %s, TorBox key %s, Seerr leaves the search to it: %s" % (
        "on" if best.get("on") else "OFF", ago(datetime.fromtimestamp(p.stat().st_mtime, timezone.utc).isoformat()) if p.is_file() else "never",
        "there" if torbox else "MISSING", bool(best.get("seerr"))))
    say("  Looking for %d, sent this hour %d, set aside %d" % (len(best.get("titles") or {}), sum((NOW - when(t)).total_seconds() < 3600 for t in best.get("sent") or [] if when(t)), len(best.get("bad") or {})))
    say("  Filing given up on: %d" % sum(1 for t in (filed.get("tries") or {}).values() if t.get("count", 0) >= 4))
    say("  Resting: %s" % json.dumps({k: v for k, v in media.items() if "rest" in k.lower() or "woke" in k.lower()})[:300])
    say("  Handed over again: %s" % json.dumps(req.get("tried") or {})[:300])
    logs = [d / n for d in (root / "scripts" / "logs",) for n in ("links-file.log", "requests.log") if (d / n).is_file()]
    for lp in logs:
        say("\nLast lines of %s" % lp.name)
        lines = [x for x in lp.read_text(errors="replace").splitlines()[-400:] if x.strip()]
        kept = []
        for i, x in enumerate(lines):
            if x.startswith("== ") and (i + 1 == len(lines) or lines[i + 1].startswith("== ")):
                continue  # a round with nothing to say
            kept.append(x)
        for x in kept[-14:]:
            say("  " + x[:220])
else:
    say("\n  ! the homelab folder wasn't found")

want = []  # (kind, the arr's id, title)
if seerr.up and seerr.key and seerr.base:
    say("\nSeerr's requests, newest first")
    seen = {}
    page = tried("Seerr", lambda: seerr.get("request", take=40, sort="added", filter="all"))
    for r in (page or {}).get("results") or []:
        md = r.get("media") or {}
        kind = r.get("type")
        # 5 is available, 4 partly
        if md.get("status") == 5:
            continue
        info = tried("title", lambda: seerr.get("%s/%s" % (kind, md.get("tmdbId")))) or {}
        title = info.get("name") or info.get("title") or "?"
        state = {1: "waits for approval", 2: "approved", 3: "declined", 4: "FAILED", 5: "completed"}.get(r.get("status"), r.get("status"))
        have = {1: "unknown", 2: "pending", 3: "processing", 4: "partly there", 5: "there"}.get(md.get("status"), md.get("status"))
        date = info.get("firstAirDate") or info.get("releaseDate") or "?"
        say("  %-38s %-5s asked %-13s %s, %s, first out %s%s" % (title[:38], kind, ago(r.get("createdAt")), state, have, date, "" if md.get("externalServiceId") else ", NOT in %s" % ("Sonarr" if kind == "tv" else "Radarr")))
        if md.get("externalServiceId") and (kind, md["externalServiceId"]) not in seen:
            seen[(kind, md["externalServiceId"])] = 1
            want.append((kind, md["externalServiceId"], title))
    if page and not want:
        say("  nothing is waiting")
    for arr in ("sonarr", "radarr"):
        for s in tried("Seerr's %s settings" % arr, lambda: seerr.get("settings/" + arr)) or []:
            say("  Seerr to %s: leaves the search %s, folder %s, default %s" % (arr, s.get("preventSearch"), s.get("activeDirectory"), s.get("isDefault")))
else:
    say("\n  ! Seerr isn't running or couldn't be read")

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


say("\nWhat's waiting, one by one")
left = 3
for kind, i, title in want[:15]:
    app = sonarr if kind == "tv" else radarr
    say("\n  %s" % title)
    if not (app.up and app.key and app.base):
        say("      %s is stopped or can't be read" % app.name)
        continue
    if kind == "tv":
        s = tried(title, lambda: app.get("series/%d" % i))
        if not s:
            continue
        eps = tried("episodes", lambda: app.get("episode", seriesId=i)) or []
        out = [e for e in eps if e.get("airDateUtc") and when(e["airDateUtc"]) <= NOW and e.get("seasonNumber")]
        miss = [e for e in out if not e.get("hasFile")]
        say("      Sonarr: monitored %s, %d episodes known, %d out, %d of those missing (%d monitored)" % (s.get("monitored"), len(eps), len(out), len(miss), sum(bool(e.get("monitored")) for e in miss)))
        nxt = sorted((e for e in eps if e.get("airDateUtc") and when(e["airDateUtc"]) > NOW), key=lambda e: e["airDateUtc"])[:1]
        for e in miss[:3] + nxt:
            say("        S%02dE%02d %s, out %s" % (e["seasonNumber"], e["episodeNumber"], (e.get("title") or "")[:40], ago(e["airDateUtc"])))
        seasons = sorted({e["seasonNumber"] for e in miss if e.get("monitored")})
        keys, ask = ["season-%d-%d" % (i, n) for n in seasons], [dict(seriesId=i, seasonNumber=n) for n in seasons[:1]]
        hist = tried("history", lambda: app.get("history/series", seriesId=i)) or []
    else:
        x = tried(title, lambda: app.get("movie/%d" % i))
        if not x:
            continue
        say("      Radarr: monitored %s, out for home %s, has a file %s, digital %s" % (x.get("monitored"), x.get("isAvailable"), x.get("hasFile"), (x.get("digitalRelease") or "?")[:10]))
        need = x.get("monitored") and x.get("isAvailable") and not x.get("hasFile")
        keys, ask = ["film-%d" % i], [dict(movieId=i)] if need else []
        hist = tried("history", lambda: app.get("history/movie", movieId=i)) or []
    for k in keys:
        t = (best.get("titles") or {}).get(k)
        say("      Homelab: %s" % ("not on its list" if not t else "%d looks, next %s, last sent %d" % (t.get("looks", 0), ago(t.get("next")), len(t.get("sent") or []))))
    for h in sorted(hist, key=lambda h: h.get("date", ""), reverse=True)[:4]:
        n = (filed.get("tries") or {}).get(str(h.get("downloadId") or "").upper()) or {}
        say("      %s %s %s%s" % (ago(h.get("date")), h.get("eventType"), (h.get("sourceTitle") or "")[:70], ", tried to file %d times" % n["count"] if n else ""))
    if ask and left:
        left -= 1
        say("      searching, up to a few minutes…")
        for q in ask:
            search(app, **q)

for app in (sonarr, radarr, prowlarr):
    if app.up and app.key and app.base:
        for h in tried(app.name, lambda: app.get("health")) or []:
            say("\n  %s says: %s" % (app.name, (h.get("message") or "")[:200]))
for app in (sonarr, radarr):
    if app.up and app.key and app.base:
        q = (tried("%s's queue" % app.name, lambda: app.get("queue", pageSize=100)) or {}).get("records") or []
        say("\n%s's queue: %d" % (app.name, len(q)))
        for r in q[:8]:
            msg = "; ".join(m for s in r.get("statusMessages") or [] for m in s.get("messages") or [])
            say("  %s / %s  %s  %s" % (r.get("status"), r.get("trackedDownloadState"), (r.get("title") or "")[:60], (msg or r.get("errorMessage") or "")[:120]))
say("\nDone. Nothing was changed.")
