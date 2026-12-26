#!/usr/bin/env python3
"""Where filing a download stops. Only reads: nothing is changed, and no key is printed."""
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


decy = App("decypharr", 8282, "/api/")
token = ""
for m in (decy.box or {}).get("Mounts") or []:
    token = token or (load(Path(m.get("Source") or "") / "auth.json").get("api_token") or "")
token = token or env.get("DECYPHARR_API_TOKEN", "")
if token:
    SECRETS.append(token)


def cut(s):
    """No link, signature or address."""
    return re.sub(r"(?i)(token|sig|signature|key|auth)[=:]\S+", r"\1=<…>", re.sub(r"https?://\S+|/stream/\S+", "<link>", str(s)))


def inside(app, *cmd):
    p = subprocess.run([DOCKER, "exec", app.box["Name"].lstrip("/")] + list(cmd), capture_output=True, text=True, timeout=60)
    return p.returncode, p.stdout, p.stderr


DOCKER = next((d for d in ("docker", "/usr/local/bin/docker", "/opt/homebrew/bin/docker", str(Path.home() / ".orbstack/bin/docker")) if subprocess.run(["sh", "-c", "command -v " + d], capture_output=True).returncode == 0), "docker")

say("\n1. Homelab's records")
best, filed = load(root / "data" / "links-best.json") if root else {}, load(root / "data" / "links-filed.json") if root else {}
done, tries = filed.get("done") or {}, filed.get("tries") or {}
say("  filed %d, the last %s; not filed %d, given up on %d" % (len(done), ago(max(done.values())) if done else "never", len(tries), sum(t.get("count", 0) >= 4 for t in tries.values())))
for d in (best.get("done") or [])[:3]:
    say("  last arrived: %s, %s, %s" % (d.get("name"), d.get("quality"), ago(d.get("at"))))
log = root / "scripts" / "logs" / "links-file.log" if root else None
if log and log.is_file():
    lines = [x.strip() for x in log.read_text(errors="replace").splitlines() if x.strip() and not x.startswith("== ") and "Container " not in x]
    say("  its log, %d lines; the most common:" % len(lines))
    n = {}
    for x in lines[-3000:]:
        x = re.sub(r"\d+", "#", cut(x))
        n[x] = n.get(x, 0) + 1
    for x, c in sorted(n.items(), key=lambda kv: -kv[1])[:8]:
        say("    %4d  %s" % (c, x[:200]))
    say("  the last 5:")
    for x in lines[-5:]:
        say("    " + cut(x)[:220])

say("\n2. Decypharr")
grabs = []
if decy.up and decy.base:
    say("  %s, started %s" % (decy.box["Config"]["Image"], ago(decy.box["State"]["StartedAt"])))
    try:
        page, total = 1, 1
        while len(grabs) < total and page < 100:
            q = urllib.request.Request("%s/api/torrents?limit=100&page=%d" % (decy.base, page), headers={"Authorization": "Bearer " + token})
            with urllib.request.urlopen(q, timeout=30) as r:
                d = json.loads(r.read())
            if not d.get("torrents"):
                break
            grabs += d["torrents"]
            total, page = d.get("total", 0), page + 1
        n = {}
        for g in grabs:
            k = "%s, %s, %s" % (g.get("category"), g.get("state") or g.get("status"), "finished" if g.get("is_complete") else "not finished")
            n[k] = n.get(k, 0) + 1
        say("  %d downloads" % len(grabs))
        for k, c in sorted(n.items(), key=lambda kv: -kv[1])[:10]:
            say("    %4d  %s" % (c, k))
    except (OSError, ValueError) as e:
        say("  ! its list can't be read: %s" % cut(e))
    p = subprocess.run([DOCKER, "logs", "--tail", "4000", decy.box["Name"].lstrip("/")], capture_output=True, text=True, timeout=60)
    n = {}
    for x in (p.stdout + p.stderr).splitlines():
        x = re.sub(r"\x1b\[[0-9;]*m", "", x)
        if re.search(r"(?i)\b(err(or)?|wrn|warn(ing)?|fail(ed)?|limit|429|refused|denied)\b", x):
            x = re.sub(r"[0-9a-f]{16,}", "<id>", re.sub(r"^\S+ \S+ ", "", cut(x)))
            x = re.sub(r"\d+", "#", x)[:190]
            n[x] = n.get(x, 0) + 1
    say("  what it complains about most:")
    for x, c in sorted(n.items(), key=lambda kv: -kv[1])[:10]:
        say("    %4d  %s" % (c, x))
else:
    say("  ! it isn't running")

say("\n3. The library")
for a, d in ((radarr, "/movies"), (sonarr, "/tv")):
    if not a.up:
        say("  %s is stopped" % a.name)
        continue
    for f in (d, "/downloads", "/downloads/strm"):
        c, o, e = inside(a, "sh", "-c", 'ls "$1" >/dev/null && echo "$(ls "$1" | wc -l) things, writable by it: $(su -s /bin/sh abc -c "test -w \"$1\"" 2>/dev/null && echo yes || echo NO)"; df -h "$1" | tail -1 | awk \'{print "    " $4 " free"}\'', "sh", f)
        say("  %s %s: %s" % (a.name, f, (o + e).strip().replace("\n", " ")[:200]))

say("\n4. Three downloads, step by step")
byhash = {str(g.get("info_hash") or "").upper(): g for g in grabs}
tested = 0
if radarr.up and radarr.key:
    hist = (tried("Radarr's history", lambda: radarr.get("history", pageSize=60, sortKey="date", sortDirection="descending", eventType=1, includeMovie="true")) or {}).get("records") or []
    seen = set()
    for h in hist:
        g = byhash.get(str(h.get("downloadId") or "").upper())
        if tested == 3 or h.get("movieId") in seen or not g:
            continue
        seen.add(h.get("movieId"))
        tested += 1
        t = tries.get(str(h.get("downloadId")).upper()) or {}
        name = str(g.get("content_path") or "").rstrip("/").split("/")[-1]
        say("\n  %s" % (h.get("sourceTitle") or "")[:90])
        say("    grabbed %s; Decypharr: finished %s, state %s, folder named %s; tried to file %s times" % (ago(h.get("date")), g.get("is_complete"), g.get("state") or g.get("status"), "the same" if name == h.get("sourceTitle") else name[:80], t.get("count", 0)))
        c, o, e = inside(radarr, "sh", "-c", 'ls -ld "$1" && find "$1" -type f ! -name "._*" | head -8 | while read -r f; do echo "$(wc -c < "$f") bytes  ${f##*/}"; done', "sh", "/downloads/strm/" + name)
        say("    folder: %s" % ("\n            ".join((o or e).strip().splitlines()))[:700])
        c, o, e = inside(radarr, "sh", "-c", 'find "$1" -name "*.strm" ! -name "._*" -exec head -n1 {} \\; | head -3', "sh", "/downloads/strm/" + name)
        for link in o.split():
            u = urllib.parse.urlsplit(link)
            try:
                q = urllib.request.Request(decy.base + u.path + ("?" + u.query if u.query else ""), headers={"Range": "bytes=0-65535"})
                with urllib.request.urlopen(q, timeout=60) as r:
                    b = r.read(65536)
                    say("    link: answers %d, %s, %s, starts like %s" % (r.status, r.headers.get("Content-Type"), r.headers.get("Content-Range"), "a video" if b[:4] == b"\x1a\x45\xdf\xa3" or b[4:8] == b"ftyp" else "something else"))
            except urllib.error.HTTPError as x:
                say("    link: answers %d: %s" % (x.code, cut(x.read(300).decode(errors="replace"))))
            except OSError as x:
                say("    link: %s" % cut(x))
        items = tried("Radarr's look at it", lambda: radarr.get("manualimport", timeout=90, folder="/downloads/strm/" + name, filterExistingFiles="false"))
        for i in (items or [])[:3]:
            say("    Radarr sees: %s, %s, turned down: %s" % ((i.get("relativePath") or "")[:70], ((i.get("quality") or {}).get("quality") or {}).get("name"), "; ".join(str(x.get("reason")) for x in i.get("rejections") or []) or "no"))
        if items == []:
            say("    Radarr sees: nothing")
    if not tested:
        say("  none of Radarr's last %d grabs is in Decypharr's list" % len(hist))

for a in (radarr, sonarr):
    if not (a.up and a.key):
        continue
    cmds = [c for c in tried("commands", lambda: a.get("command")) or [] if "Import" in c.get("name", "") or "Scan" in c.get("name", "")]
    say("\n5. %s's own imports: %d lately" % (a.name, len(cmds)))
    for c in cmds[-4:]:
        say("  %s %s %s  %s %s" % (ago(c.get("queued")), c.get("name"), c.get("status"), cut(c.get("message") or "")[:120], cut(c.get("exception") or "")[:200]))
    n = {}
    for r in (tried("log", lambda: a.get("log", pageSize=200, sortKey="time", sortDirection="descending", level="warn")) or {}).get("records") or []:
        x = "%s: %s" % (r.get("logger"), re.sub(r"\d+", "#", cut(r.get("message") or r.get("exception") or ""))[:170])
        n[x] = n.get(x, 0) + 1
    for x, c in sorted(n.items(), key=lambda kv: -kv[1])[:5]:
        say("  %4d  %s" % (c, x))
say("\nDone. Nothing was changed.")
