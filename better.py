#!/usr/bin/env python3
"""Swaps the Harry Potter episodes for better copies TorBox has ready. Touches nothing else, prints no key."""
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


_, sonarr, _, _ = App("seerr", 5055, "/api/v1/"), App("sonarr", 8989, "/api/v3/"), App("radarr", 7878, "/api/v3/"), App("prowlarr", 9696, "/api/v1/")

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



WAIT = float(os.environ.get("HARRY_WAIT", 4 * 60))
STEP = float(os.environ.get("HARRY_STEP", 8))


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



FOREIGN = re.compile(r"(?i)\b(ita|italian|ger|german|deutsch|fre|french|truefrench|vff|vfq|vf2|vostfr|spa|spanish|castellano|latino|lat|por|portuguese|dublado|rus|russian|lostfilm|hindi|tamil|telugu|pol|polish|pldub|lektor|ukr|ukrainian|cze|czech|hun|hungarian|tur|turkish|chinese|korean|japanese|dubbed|dub|multi|dual)\b|upscal|\bAI\b|\b3D\b")
TITLE = re.compile(r"(?i)^harry[ ._-]*potter[ ._-]*(\(?20\d\d\)?[ ._-]*)?S(\d\d)[ ._-]?E(\d\d)(?![\d])(?![ ._-]?-?E\d)")
FINE = re.compile(r"(?i)existing file|upgrade|cutoff|custom format|not monitored|same torrent hash|recent grab|in queue|seeder|not wanted in profile|larger than maximum|smaller than minimum|disk space|free space|unknown series")
SOURCE = {"bluray": 3, "web": 2, "webdl": 2, "webrip": 1}


def worth(quality, gb):
    q = quality["quality"]
    return q.get("resolution") or 0, SOURCE.get(re.sub(r"[^a-z]", "", str(q.get("source") or "").lower()), 0), gb


def better(new, old):
    """A sharper picture or a better source, or the same with clearly more to it."""
    return new[:2] > old[:2] or new[:2] == old[:2] and new[2] > old[2] * 1.25


def show_as(q, gb):
    return "%s, %.1f GB" % (q["quality"]["name"], gb)


def cached(hashes):
    have, hashes = set(), sorted(hashes)
    for i in range(0, len(hashes), 80):
        q = urllib.parse.urlencode({"format": "object", "list_files": "false", "hash": ",".join(hashes[i:i + 80])})
        r = urllib.request.Request(os.environ.get("HARRY_TORBOX", "https://api.torbox.app") + "/v1/api/torrents/checkcached?" + q, headers={"Authorization": "Bearer " + torbox, "User-Agent": "homelab"})
        with urllib.request.urlopen(r, timeout=60) as x:
            have |= {str(h.get("hash") if isinstance(h, dict) else h).lower() for h in json.loads(x.read()).get("data") or {}}
    return have


def hash_of(r):
    m = re.search(r"(?i)btih:([0-9a-f]{40})", (r.get("magnetUrl") or "") + (r.get("guid") or ""))
    return str(r.get("infoHash") or (m.group(1) if m else "")).lower()


def now_there(show):
    """Each episode that has a file: its id, quality and the video's size."""
    files = {f["id"]: f for f in sonarr.get("episodefile", seriesId=show["id"])}
    out = {}
    for e in sonarr.get("episode", seriesId=show["id"]):
        f = files.get(e.get("episodeFileId"))
        if f and e.get("seasonNumber") and f["path"].endswith(".strm"):
            body = docker("exec", sonarr.box["Name"].lstrip("/"), "head", "-n1", f["path"])
            out[(e["seasonNumber"], e["episodeNumber"])] = (e["id"], f["quality"], size(body) / 1e9, f["id"])
    return out


def order(show, client, r, episode):
    """Decypharr alone is asked, so nothing is downloaded to the drive."""
    body = {"guid": r["guid"], "indexerId": r["indexerId"], "downloadClientId": client}
    if r.get("mappedSeriesId") != show["id"]:
        # Sonarr doesn't know the title: it's told which show it is
        body.update(shouldOverride=True, seriesId=show["id"], episodeIds=[episode], quality=r["quality"], languages=r.get("languages") or [{"id": 1, "name": "English"}])
    for again in (True, False):
        try:
            send(sonarr.base + "/api/v3/release", body, {"X-Api-Key": sonarr.key})
            return True
        except urllib.error.HTTPError as e:
            if e.code < 500 or not again:
                say("      it couldn't be sent (%d)" % e.code)
                return False
            time.sleep(STEP)


def arrive(show, r, episode, n, old):
    """Waits for it, checks that it plays, and has Sonarr swap it in."""
    h, end = hash_of(r).upper(), time.time() + WAIT
    while time.time() < end:
        name = next((k for k, v in folders().items() if v == h), None)
        got = [(p, a) for p, a in links(name)] if name else []
        good = max(((size(a) / 1e9, p) for p, a in got), default=(0, ""))
        if good[0] > 0.15:
            if not better(worth(r["quality"], good[0]), worth(old[1], old[2])):
                say("      it's %.1f GB, no better" % good[0])
                return False
            it = next((i for i in sonarr.get("manualimport", timeout=120, folder="/downloads/strm/" + name, filterExistingFiles="false") if i.get("path") == good[1]), {})
            f = {"path": good[1], "folderName": name, "seriesId": show["id"], "episodeIds": [episode], "downloadId": h, "quality": r["quality"], "languages": it.get("languages") or r.get("languages"),
                 "releaseGroup": it.get("releaseGroup"), "indexerFlags": it.get("indexerFlags"), "releaseType": it.get("releaseType")}
            send(sonarr.base + "/api/v3/command", {"name": "ManualImport", "importMode": "copy", "files": [{k: v for k, v in f.items() if v is not None}]}, {"X-Api-Key": sonarr.key})
            stop = time.time() + float(os.environ.get("HARRY_ADD", 90))
            while time.time() < stop:
                e = next(e for e in sonarr.get("episode", seriesId=show["id"]) if e["id"] == episode)
                if e.get("hasFile") and e.get("episodeFileId") != old[3]:
                    say("  \u2713 S%02dE%02d is now %s" % (n + (show_as(r["quality"], good[0]),)))
                    return True
                time.sleep(min(STEP, 3))
            say("      Sonarr didn't swap it in; the one you have stays")
            return False
        if got and time.time() > end - WAIT / 2:
            break
        time.sleep(STEP)
    say("      it didn't come, or doesn't play")
    return False


def main():
    for a in (sonarr, decy):
        if not (a.up and a.base):
            sys.exit("%s isn't running." % a.name)
    if not torbox:
        sys.exit("There's no TorBox key in Sign-in details.")
    shows = [s for s in sonarr.get("series") if re.match(r"(?i)harry potter( \(\d{4}\))?$", s.get("title") or "")]
    show = max(shows, key=lambda s: s.get("year") or 0, default=None)
    if not show:
        sys.exit("Sonarr doesn't have the show.")
    client = next((c["id"] for c in sonarr.get("downloadclient") if c.get("enable") and c.get("implementation") == "QBittorrent" and (
        "decypharr" in c.get("name", "").lower() or any(f.get("name") == "host" and str(f.get("value")).lower() == "decypharr" for f in c.get("fields") or []))), None)
    if not client:
        sys.exit("Sonarr isn't connected to Decypharr.")
    say("\n%s" % show["title"])
    have = now_there(show)
    for n, x in sorted(have.items()):
        say("  S%02dE%02d now: %s" % (n + (show_as(x[1], x[2]),)))
    say("  Looking for better, up to a few minutes\u2026")
    found = {}
    for season in sorted({n[0] for n in have}):
        for r in sonarr.get("release", timeout=280, seriesId=show["id"], seasonNumber=season):
            m = TITLE.match(r.get("title") or "")
            if r.get("protocol") == "torrent" and m and hash_of(r) and not FOREIGN.search(r["title"]) and all(FINE.search(w) for w in r.get("rejections") or []):
                n = (int(m.group(2)), int(m.group(3)))
                if n in have:
                    found.setdefault(n, {})[hash_of(r)] = r
    ready = cached({h for v in found.values() for h in v}) if found else set()
    swapped = False
    for n, x in sorted(have.items()):
        fit = [r for h, r in found.get(n, {}).items() if h in ready and better(worth(r["quality"], r.get("size", 0) / 1e9), worth(x[1], x[2]))]
        fit.sort(key=lambda r: worth(r["quality"], r.get("size", 0) / 1e9), reverse=True)
        say("\n  S%02dE%02d: %d found, %d better and ready" % (n + (len(found.get(n, {})), len(fit))))
        for r in fit[:4]:
            say("    trying %s" % show_as(r["quality"], r.get("size", 0) / 1e9))
            if order(show, client, r, x[0]) and arrive(show, r, x[0], n, x):
                swapped = True
                break
        if not fit:
            say("    TorBox has nothing better today")
    if swapped:
        jellyfin(show)
    say("\nDone.%s" % (" Pull down to refresh in Infuse." if swapped else " What you have stays."))


try:
    main()
except (OSError, ValueError, KeyError, TypeError) as e:
    sys.exit("It stopped: %s" % ("an app answered %d" % e.code if isinstance(e, urllib.error.HTTPError) else re.sub(r"https?://\S+", "<link>", str(e))))
