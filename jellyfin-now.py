#!/usr/bin/env python3
"""Why Jellyfin doesn't show what Radarr and Sonarr have, and a library scan if none is running.
Run it again to see how far the scan is. It changes and deletes no file, and prints no key."""
import json, re, subprocess, sys, urllib.error, urllib.parse, urllib.request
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

JKEY = env.get("JELLYFIN_API_KEY", "").strip()
JBASE = "http://127.0.0.1:%s" % (env.get("JELLYFIN_PORT") or "8096")
for k in (JKEY, env.get("DECYPHARR_API_TOKEN", "")):
    if len(k) > 5:
        SECRETS.append(k)


def jelly(path, body=None, **q):
    r = urllib.request.Request(JBASE + path + ("?" + urllib.parse.urlencode(q) if q else ""), data=json.dumps(body).encode() if body else None,
                               headers={"Authorization": 'MediaBrowser Token="%s"' % JKEY, "Content-Type": "application/json"})
    with urllib.request.urlopen(r, timeout=60) as a:
        d = a.read()
        return json.loads(d) if d.strip() else {}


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


box = boxes.get("jellyfin")
inside = bool(box and box["State"]["Running"])


def at_home(app, p):
    """A path of the app's, as the Mac sees it."""
    for m in sorted(app.box.get("Mounts") or [], key=lambda m: -len(m.get("Destination") or "")):
        t = (m.get("Destination") or "").rstrip("/")
        if t and (p == t or p.startswith(t + "/")):
            return m["Source"] + p[len(t):]
    return p


def on_mac(p):
    """A path of Jellyfin's, as the Mac sees it."""
    return at_home(type("J", (), {"box": box}), p) if inside else p


def full(p):
    try:
        return any(not x.name.startswith(".") for x in Path(p).iterdir())
    except OSError:
        return False


def under(p, places):
    return any(p == q.rstrip("/") or p.startswith(q.rstrip("/") + "/") for q in places)


def scan():
    return next((t for t in jelly("/ScheduledTasks") if t.get("Key") == "RefreshLibrary"), None)


def log_errors():
    logs = [x for x in jelly("/System/Logs") if str(x.get("Name")).startswith("log_")]
    if not logs:
        return
    new = max(logs, key=lambda x: x.get("DateModified") or "")
    r = urllib.request.Request(JBASE + "/System/Logs/Log?" + urllib.parse.urlencode({"name": new["Name"]}), headers={"Authorization": 'MediaBrowser Token="%s"' % JKEY})
    tail = b""
    with urllib.request.urlopen(r, timeout=60) as a:
        while True:
            b = a.read(1 << 20)
            if not b:
                break
            tail = (tail + b)[-4000000:]
    count = {}
    for line in tail.decode("utf-8", "replace").splitlines():
        m = re.search(r"\[(ERR|WRN|FTL)\] (?:\[\d+\] )?(.*)", line)
        if m:
            w = re.sub(r"https?://\S+", "<link>", m.group(2))
            w = re.sub(r"[0-9a-fA-F]{16,}", "#", re.sub(r'"[^"]*"', '"…"', w))
            w = (m.group(1) + " " + re.sub(r"\d+", "#", w))[:150]
            count[w] = count.get(w, 0) + 1
    say("\nIts log's most common complaints")
    for w, n in sorted(count.items(), key=lambda kv: -kv[1])[:8]:
        say("  %5d  %s" % (n, w))
    if not count:
        say("  none")


def main():
    if not JKEY:
        sys.exit("No Jellyfin key in Homelab Wizard's settings.")
    info = tried("Jellyfin", lambda: jelly("/System/Info"))
    if info is None:
        sys.exit("Jellyfin doesn't answer. Nothing was changed.")
    delay = (tried("settings", lambda: jelly("/System/Configuration")) or {}).get("LibraryMonitorDelay")
    say("\nJellyfin %s, %s%s; waits %s s after the last new file" % (info.get("Version"), "in a container" if inside else "on the Mac itself", ", wants a restart" if info.get("HasPendingRestart") else "", delay))

    places, ok = [], True
    for v in jelly("/Library/VirtualFolders"):
        for p in v.get("Locations") or []:
            there = full(on_mac(p))
            ok = ok and there
            places.append(on_mac(p))
            say("  %s %s: %s%s" % ("✓" if there else "✗", v.get("Name"), p, "" if there else "  (empty or not reachable)"))

    films, shows = jellyfin_has()
    say("\nFilms")
    have = [m for m in tried("Radarr", lambda: radarr.get("movie", timeout=60)) or [] if m.get("hasFile")]
    gone = sorted((m for m in have if str(m.get("tmdbId")) not in films), key=lambda m: (m.get("movieFile") or {}).get("dateAdded") or "", reverse=True)
    say("  Radarr has %d, Jellyfin doesn't show %d of them" % (len(have), len(gone)))
    known = {}
    for i in jelly("/Items", Recursive="true", IncludeItemTypes="Movie,Series,Video", Fields="Path").get("Items") or []:
        known[on_mac(i.get("Path") or "")] = i
    seen = 0
    for n, m in enumerate(gone):
        p = at_home(radarr, (m.get("movieFile") or {}).get("path") or "")
        k = known.get(p) or known.get(str(Path(p).parent))
        seen += bool(k)
        if n < 6:
            say("  %s: added %s; %s; %s; %s" % (m.get("title"), ago((m.get("movieFile") or {}).get("dateAdded")), "file there" if Path(p).is_file() else "FILE NOT THERE",
                                                 "in a library folder" if under(p, places) else "NOT in a library folder", "Jellyfin has it, not matched yet" if k else "Jellyfin hasn't seen it"))
    if seen:
        say("  %d of them are in Jellyfin already, only not matched to the right film" % seen)

    say("\nShows")
    short = []
    for s in tried("Sonarr", lambda: sonarr.get("series", timeout=60)) or []:
        n = (s.get("statistics") or {}).get("episodeFileCount") or 0
        ids = {i for k in (("tvdb", str(s.get("tvdbId"))), ("tmdb", str(s.get("tmdbId")))) for i in shows.get(k) or []}
        if n and not ids:
            short.append((n, s, 0))
        elif n:
            e = len(jellyfin_episodes(ids))
            if e < n:
                short.append((n, s, e))
    for n, s, e in sorted(short, key=lambda x: x[2] - x[0])[:12]:
        p = at_home(sonarr, s.get("path") or "")
        say("  %s: Sonarr has %d, Jellyfin shows %d; %s; %s; %s" % (s.get("title"), n, e, "folder there" if Path(p).is_dir() else "FOLDER NOT THERE", "in a library folder" if under(p, places) else "NOT in a library folder",
                                                                   "Jellyfin has the show" if known.get(p) else "Jellyfin hasn't seen the show"))
    say("  %d shows are short" % len(short))
    tried("its log", log_errors)

    say("\nLibrary scan")
    for t in jelly("/ScheduledTasks"):
        if t.get("State") != "Idle" and t.get("Key") != "RefreshLibrary":
            say("  also busy: %s, %d%%" % (t.get("Name"), t.get("CurrentProgressPercentage") or 0))
    t = scan()
    if not t:
        sys.exit("  Jellyfin has no scan to start.")
    last = t.get("LastExecutionResult") or {}
    if last:
        say("  the last one: %s, ended %s%s" % (str(last.get("Status")).lower(), ago(last.get("EndTimeUtc")), "; " + str(last["ErrorMessage"])[:200] if last.get("ErrorMessage") else ""))
    if t.get("State") != "Idle":
        say("  … running now, %d%%. Run this again in a few minutes to see how far it is." % (t.get("CurrentProgressPercentage") or 0))
    elif not ok or not places:
        say("  ✗ not started: a library folder is empty or can't be reached, and a scan would take its titles out of Jellyfin.")
    elif not gone and not short:
        say("  ✓ nothing to do: Jellyfin shows everything.")
    else:
        r = urllib.request.Request(JBASE + "/ScheduledTasks/Running/" + t["Id"], data=b"", method="POST", headers={"Authorization": 'MediaBrowser Token="%s"' % JKEY})
        urllib.request.urlopen(r, timeout=60).close()
        say("  ✓ started. It goes on by itself. Run this again in a few minutes to see how far it is.")


main()
