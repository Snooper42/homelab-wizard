#!/usr/bin/env python3
"""Puts the Harry Potter episodes that already arrived into the library. Touches nothing else, deletes nothing, prints no key."""
import json, os, re, subprocess, sys, time, urllib.error, urllib.parse, urllib.request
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



WAIT = float(os.environ.get("HARRY_WAIT", 15 * 60))
STEP = float(os.environ.get("HARRY_STEP", 20))


def send(url, body, headers):
    q = urllib.request.Request(url, data=json.dumps(body).encode(), headers=dict(headers, **{"Content-Type": "application/json"}))
    with urllib.request.urlopen(q, timeout=60) as r:
        return json.loads(r.read() or b"{}")


def folders():
    """Every folder Decypharr holds, by name."""
    out, page, pages = {}, 1, 1
    while page <= pages and page <= 1000:
        q = urllib.request.Request("%s/api/browse/__all__?limit=100&page=%d" % (decy.base, page), headers={"Authorization": "Bearer " + token})
        with urllib.request.urlopen(q, timeout=30) as r:
            d = json.loads(r.read())
        for e in d.get("entries") or []:
            out[e.get("name") or ""] = str(e.get("info_hash") or "").upper()
        pages, page = d.get("total_pages", 1), page + 1
    return out


def links(folder):
    """The folder's link files: path and address."""
    sh = 'find "$1" -type f -name "*.strm" ! -name "._*" -exec sh -c \'for f; do printf "%s\\t" "$f"; head -n1 "$f"; echo; done\' sh {} +'
    out = docker("exec", sonarr.box["Name"].lstrip("/"), "sh", "-c", sh, "sh", "/downloads/strm/" + folder)
    return [tuple(x.split("\t", 1)) for x in out.splitlines() if "\t" in x and "/stream/" in x]


def size(address):
    """The video's size, or 0 when it doesn't play."""
    u = urllib.parse.urlsplit(address.strip())
    try:
        q = urllib.request.Request(decy.base + u.path + ("?" + u.query if u.query else ""), headers={"Range": "bytes=0-65535"})
        with urllib.request.urlopen(q, timeout=90) as r:
            b = r.read(65536)
            m = re.search(r"/(\d+)$", r.headers.get("Content-Range") or "")
            return int(m.group(1)) if m and (b[:4] == b"\x1a\x45\xdf\xa3" or b[4:8] == b"ftyp") else 0
    except (OSError, ValueError):
        return 0


def worth(name):
    n = name.lower()
    res = next((r for r in (2160, 1080, 720, 480) if "%dp" % r in n), 2160 if "4k" in n else 0)
    return res, "remux" in n


def number(name):
    m = re.search(r"(?i)\bS(\d{1,2})[ ._-]?E(\d{1,3})(?![\d])(?![ ._-]?E\d)", name)
    return (int(m.group(1)), int(m.group(2))) if m else None


def missing(show):
    return {(e["seasonNumber"], e["episodeNumber"]): e["id"] for e in sonarr.get("episode", seriesId=show["id"])
            if e.get("seasonNumber") and not e.get("hasFile") and e.get("airDateUtc") and when(e["airDateUtc"]) <= NOW}


def bring(show, need):
    """Files the best copy that plays of each missing episode; which were."""
    grabbed = {str(h.get("downloadId") or "").upper() for h in sonarr.get("history/series", seriesId=show["id"]) if h.get("eventType") == "grabbed"} - {""}
    found = {}
    for name, h in folders().items():
        if h in grabbed or re.match(r"(?i)harry[ ._-]*potter[ ._-]*(\(?20\d\d\)?[ ._-]*)?S\d\d", name):
            for path, address in links(name):
                n = number(path.rsplit("/", 1)[-1])
                if n in need:
                    found.setdefault(n, []).append((worth(name + " " + path.rsplit("/", 1)[-1]), path, address, name, h))
    files = []
    for n, copies in sorted(found.items()):
        for w, path, address, name, h in sorted(copies, reverse=True):
            gb = size(address) / 1e9
            if gb < 0.15:  # a clip, or it doesn't play
                continue
            items = sonarr.get("manualimport", timeout=120, folder="/downloads/strm/" + name, filterExistingFiles="false")
            it = next((i for i in items if i.get("path") == path), None)
            if not it or not it.get("quality"):
                continue
            f = {"path": path, "folderName": name, "seriesId": show["id"], "episodeIds": [need[n]], "downloadId": h,
                 "quality": it["quality"], "languages": it.get("languages"), "releaseGroup": it.get("releaseGroup"), "indexerFlags": it.get("indexerFlags"), "releaseType": it.get("releaseType")}
            files.append({k: v for k, v in f.items() if v is not None})
            say("  S%02dE%02d  %s, %.1f GB, plays" % (n + (it["quality"]["quality"]["name"], gb)))
            break
    if files:
        send(sonarr.base + "/api/v3/command", {"name": "ManualImport", "importMode": "copy", "files": files}, {"X-Api-Key": sonarr.key})
        end = time.time() + float(os.environ.get("HARRY_ADD", 90))
        while time.time() < end and set(missing(show)) & {n for n in need if need[n] in [f["episodeIds"][0] for f in files]}:
            time.sleep(min(STEP, 3))
    return bool(files)


def jellyfin(show):
    key = env.get("JELLYFIN_API_KEY", "")
    if not key:
        return
    SECRETS.append(key)
    for m in sonarr.box.get("Mounts") or []:
        t = m.get("Destination") or ""
        if t and show["path"].startswith(t + "/"):
            try:
                send("http://127.0.0.1:%s/Library/Media/Updated" % (env.get("JELLYFIN_PORT") or "8096"),
                     {"Updates": [{"Path": m["Source"] + show["path"][len(t):], "UpdateType": "Created"}]}, {"Authorization": 'MediaBrowser Token="%s"' % key})
                say("  Jellyfin was told")
            except (OSError, ValueError):
                say("  Jellyfin didn't answer: it shows after its next scan")


def main():
    for a in (sonarr, decy):
        if not (a.up and a.base):
            sys.exit("%s isn't running." % a.name)
    shows = [s for s in sonarr.get("series") if re.match(r"(?i)harry potter( \(\d{4}\))?$", s.get("title") or "")]
    show = max(shows, key=lambda s: s.get("year") or 0, default=None)
    if not show:
        sys.exit("Sonarr doesn't have the show.")
    say("\n%s" % show["title"])
    need, end, told = missing(show), time.time() + WAIT, False
    if not need:
        say("  Nothing that's out is missing.")
        jellyfin(show)
        return
    say("  %d out and missing" % len(need))
    added = False
    while need:
        if bring(show, need):
            left = missing(show)
            new = [n for n in need if n not in left]
            added = added or bool(new)
            for n in new:
                say("  \u2713 S%02dE%02d added" % n)
            if not new:
                say("  ! Sonarr didn't add them")
                break
            need = left
        if not need or time.time() > end:
            break
        if not told:
            told = True
            say("  Waiting for %s, up to %d minutes" % (", ".join("S%02dE%02d" % n for n in sorted(need)), WAIT / 60))
        time.sleep(STEP)
    if added:
        jellyfin(show)
    say("\nDone. Pull down to refresh in Infuse." if not need else "\nStill missing: %s" % ", ".join("S%02dE%02d" % n for n in sorted(need)))


try:
    main()
except (OSError, ValueError, KeyError, TypeError) as e:
    sys.exit("It stopped: %s" % ("an app answered %d" % e.code if isinstance(e, urllib.error.HTTPError) else re.sub(r"https?://\S+", "<link>", str(e))))
