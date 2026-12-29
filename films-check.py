#!/usr/bin/env python3
"""Where requested films stop on their way to Infuse. Only looks: nothing is changed, and no key is printed."""
import json, re, shutil, subprocess, sys, urllib.error, urllib.parse, urllib.request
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


def cut(s):
    return re.sub(r"(?i)(token|sig|signature|key|auth|\bs)[=:]\S+", r"\1=<...>", re.sub(r"https?://\S+|/stream/\S+", "<link>", str(s)))


def count(rows):
    n = {}
    for x in rows:
        n[x] = n.get(x, 0) + 1
    return sorted(n.items(), key=lambda kv: -kv[1])


def common(lines, most, wide=170):
    for x, c in count(re.sub(r"\d+", "#", re.sub(r"[0-9a-f]{16,}", "<id>", cut(x)))[:wide] for x in lines)[:most]:
        say("    %4d  %s" % (c, x))


def part(name, f):
    say("\n" + name)
    try:
        f()
    except Exception as e:
        say("  ! couldn't look: %s %s" % (type(e).__name__, cut(e)[:160]))


def data(name):
    return load(root / "data" / name) if root else {}


best = data("links-best.json")
films = {}


def p1():
    app = Path("/Applications/Homelab Wizard.app/Contents/Helpers/homelab")
    app = app if app.is_file() else Path.home() / "Applications/Homelab Wizard.app/Contents/Helpers/homelab"
    v = subprocess.run([str(app), "version"], capture_output=True, text=True, timeout=30).stdout.strip().splitlines() if app.is_file() else []
    say("  app: %s; homelab folder found: %s" % (v[0] if v else "not found", "yes" if root else "NO"))
    for n in ("seerr", "radarr", "sonarr", "prowlarr", "decypharr", "torrentio", "flaresolverr"):
        if n in boxes:
            st = boxes[n]["State"]
            say("  %-10s %s, since %s%s" % (n, st["Status"], ago(st["StartedAt"] if st["Running"] else st.get("FinishedAt")), ", " + st["Health"]["Status"] if st.get("Health") else ""))


def p2():
    st = load(Path.home() / ".homelab-top-movies" / "state.json")
    f = st.get("films") or []
    asked = [x for x in f if x.get("asked")]
    p = subprocess.run(["pgrep", "-f", "top-movies.py --run"], capture_output=True, text=True).stdout.split()
    say("  %d films, %d asked for, %d of them in, %d left out; running: %s; waiting: %s" % (len(f), len(asked), sum(bool(x.get("in")) for x in asked), sum(bool(x.get("not")) for x in f), "yes" if p else "NO", st.get("held") or "no"))
    if asked:
        say("  the last asked for %s" % ago(datetime.fromtimestamp(max(x["asked"] for x in asked), timezone.utc).isoformat()))
    log = Path.home() / ".homelab-top-movies" / "log.txt"
    if log.is_file():
        for x in [x for x in log.read_text(errors="replace").splitlines() if not x.startswith("  +")][-6:]:
            say("    " + cut(x)[:160])


def p3():
    r = seerr.get("request/count")
    say("  requests: " + ", ".join("%s %s" % (k, v) for k, v in r.items()))
    for q in seerr.get("request", take=8, sort="added").get("results") or []:
        m = q.get("media") or {}
        say("    %s asked %s: request %s, media %s, sent to an app: %s" % (q.get("type"), ago(q.get("createdAt")), {1: "waiting for approval", 2: "approved", 3: "declined", 4: "failed", 5: "done"}.get(q.get("status"), q.get("status")), {2: "pending", 3: "processing", 4: "partly there", 5: "available"}.get(m.get("status"), m.get("status")), "yes" if m.get("externalServiceId") else "NO"))


def p4():
    if not radarr.up:
        return say("  Radarr is resting")
    for m in radarr.get("movie", timeout=120):
        films[m["id"]] = m
    new = [m for m in films.values() if not m.get("hasFile") and m.get("monitored")]
    out = [m for m in new if m.get("isAvailable")]
    say("  %d films, %d with a file; wanted %d: %d out at home, %d not out yet; not wanted and missing %d" % (len(films), sum(bool(m.get("hasFile")) for m in films.values()), len(new), len(out), len(new) - len(out), sum(not m.get("hasFile") and not m.get("monitored") for m in films.values())))
    t = best.get("titles") or {}
    why = []
    for m in out:
        x = t.get("film-%d" % m["id"])
        why.append("not looked for yet" if not x or not x.get("looks") else "sent, not filed" if x.get("sent") else "looked %s: %s" % ("once" if x.get("looks") == 1 else "more", x.get("why") or "no reason"))
    for x, c in count(why):
        say("    %4d  %s" % (c, x))
    for m in sorted(films.values(), key=lambda m: str(m.get("added")), reverse=True)[:12]:
        x = t.get("film-%d" % m["id"]) or {}
        say("    %-34.34s added %s; %s; %s; looks %s, sent %s, %s" % (m.get("title"), ago(m.get("added")), m.get("status"), "has a file" if m.get("hasFile") else "out" if m.get("isAvailable") else "not out", x.get("looks", 0), len(x.get("sent") or []), x.get("why") or "-"))
    for h in radarr.get("health"):
        say("  ! Radarr: " + cut(h.get("message"))[:200])
    n = count((h.get("eventType"), ago(h.get("date")).endswith("days ago") and "older" or "last 2 days") for h in radarr.get("history", pageSize=200, sortKey="date", sortDirection="descending").get("records") or [])
    say("  its history: " + ", ".join("%s %s %d" % (a, b, c) for (a, b), c in n[:8]))


def p5():
    say("  on %s; sent in its last hour %d; resting until %s; not out: %d; bad copies %d; refused %d; on the way %d" % (best.get("on"), len(best.get("sent") or []), ago(best.get("rest")) if best.get("rest") else "no", len(best.get("unreleased") or []), len(best.get("bad") or {}), len(best.get("refused") or {}), len(best.get("swaps") or {})))
    for d in (best.get("done") or [])[:3]:
        say("  arrived %s, %s" % (ago(d.get("at")), d.get("quality")))
    for f in ("links-best.json", "links-filed.json"):
        p = root / "data" / f
        if p.is_file():
            say("  %s written %s" % (f, ago(datetime.fromtimestamp(p.stat().st_mtime, timezone.utc).isoformat())))
    filed = data("links-filed.json")
    done = filed.get("done") or {}
    say("  filed %d, the last %s; not filed %d" % (len(done), ago(max(done.values())) if done else "never", len(filed.get("tries") or {})))
    sig = data("links-signed.json")
    say("  link check: " + (", ".join("%s %s" % (k, ago(v) if k in ("tried", "checked", "signed", "since", "held") else v) for k, v in sig.items() if k not in ("mark", "secret")) or "not started"))
    for n in ("links-stuck.json", "links-sites.json"):
        d = data(n)
        if d:
            say("  %s: %s" % (n, cut(json.dumps(d))[:300]))
    log = root / "scripts" / "logs" / "links-file.log"
    if log.is_file():
        lines = [x.strip() for x in log.read_text(errors="replace").splitlines() if x.strip() and "Container " not in x]
        say("  its log, written %s; the most common of the last 400:" % ago(datetime.fromtimestamp(log.stat().st_mtime, timezone.utc).isoformat()))
        common([x for x in lines[-400:] if not x.startswith("== ")], 8)
        say("  the last 8:")
        for x in lines[-8:]:
            say("    " + cut(x)[:200])


def p6():
    c = boxes.get("decypharr")
    if not c or not c["State"]["Running"]:
        return say("  ! it isn't running")
    token = env.get("DECYPHARR_API_TOKEN", "")
    for m in c.get("Mounts") or []:
        d = Path(m.get("Source") or "")
        token = load(d / "auth.json").get("api_token") or token
        s = load(d / "config.json")
        if s:
            say("  links checked before they play: %s" % ("yes" if s.get("enable_webdav_auth") else "no"))
    if len(token) > 5:
        SECRETS.append(token)
    base = App("decypharr", 8282, "/api/").base
    got = []
    for page in range(1, 60):
        q = urllib.request.Request("%s/api/torrents?limit=100&page=%d" % (base, page), headers={"Authorization": "Bearer " + token})
        with urllib.request.urlopen(q, timeout=30) as r:
            d = json.loads(r.read())
        got += d.get("torrents") or []
        if not d.get("torrents") or len(got) >= d.get("total", 0):
            break
    for x, n in count("%s, %s, %s" % (g.get("category"), g.get("state") or g.get("status"), "finished" if g.get("is_complete") else "not finished") for g in got)[:8]:
        say("    %4d  %s" % (n, x))
    lines = [re.sub(r"^\S+ \S+ ", "", re.sub(r"\x1b\[[0-9;]*m", "", x)) for x in docker("logs", "--tail", "2500", c["Name"].lstrip("/"), errors=True).splitlines()]
    say("  what it complains about most:")
    common([x for x in lines if re.search(r"(?i)\b(err(or)?|wrn|warn(ing)?|fail(ed)?|limit|429|refused|denied)\b", x)], 7)


def p7():
    if not prowlarr.up:
        return say("  Prowlarr is resting")
    names = {i["id"]: i for i in prowlarr.get("indexer")}
    off = {s.get("indexerId"): s for s in prowlarr.get("indexerstatus")}
    for i, x in names.items():
        say("  %-24.24s %s%s" % (x.get("name"), "on" if x.get("enable") else "off", ", resting until " + ago(off[i].get("disabledTill")) if i in off else ""))


def p8():
    if not JKEY:
        return say("  no Jellyfin key saved")
    has = {str(v) for i in jelly("/Items", Recursive="true", IncludeItemTypes="Movie", Fields="ProviderIds").get("Items") or [] for k, v in (i.get("ProviderIds") or {}).items() if k.lower() == "tmdb"}
    miss = [m for m in films.values() if m.get("hasFile") and str(m.get("tmdbId")) not in has]
    say("  %d films; %d that Radarr has aren't shown%s" % (len(has), len(miss), ": " + ", ".join(m["title"] for m in miss[:5]) if miss else ""))


def p9():
    for p in {m.get("Source") for m in (radarr.box or {}).get("Mounts") or []}:
        try:
            say("  %d GB free where Radarr has %s" % (shutil.disk_usage(p).free / 1e9, next(m["Destination"] for m in radarr.box["Mounts"] if m["Source"] == p)))
        except OSError:
            say("  ! the folder for %s can't be reached" % next(m["Destination"] for m in radarr.box["Mounts"] if m["Source"] == p))


for title, f in (("1. The apps", p1), ("2. The film list script", p2), ("3. Seerr", p3), ("4. Radarr", p4), ("5. Homelab", p5), ("6. Decypharr", p6), ("7. Search sites", p7), ("8. Jellyfin", p8), ("9. The drive", p9)):
    part(title, f)
say("\nDone. Nothing was changed.")
