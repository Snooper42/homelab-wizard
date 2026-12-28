#!/usr/bin/env python3
"""Asks Seerr for the best-rated films of every year on IMDb, a few at a time, and says as each one arrives.
The list is made on this computer from IMDb's own ratings files (datasets.imdbws.com, for personal use). Homelab
Wizard does the rest, as with any request. Nothing is deleted, and no key is printed.

  python3 top-movies.py          the list first, then it asks before it starts; once started, how far it is
  python3 top-movies.py --stop   stops asking for more; what was asked for still arrives"""
import argparse, fcntl, gzip, heapq, json, os, re, shutil, signal, subprocess, sys, time, urllib.error, urllib.parse, urllib.request
from datetime import datetime
from pathlib import Path

HOME = Path.home() / ".homelab-top-movies"
STATE, LOG, LOCK, LIST = HOME / "state.json", HOME / "log.txt", HOME / "lock", Path.home() / "top-movies.txt"
IMDB = os.environ.get("IMDB_FILES", "https://datasets.imdbws.com/")
STEP = float(os.environ.get("TOP_STEP", 30))
AN_HOUR, AT_ONCE, ON_WAY = 40, 5, 8  # what the search sites and TorBox take without needing a rest
GB = 10 ** 9
SECRETS, boxes = [], {}
OK = (OSError, ValueError, KeyError, TypeError, AttributeError, subprocess.SubprocessError)


def say(s=""):
    s = re.sub(r"https?://\S+", "<link>", str(s))
    for k in SECRETS:
        s = s.replace(k, "<key>")
    print(s, flush=True)


def why(e):
    return "answered %d" % e.code if isinstance(e, urllib.error.HTTPError) else str(e) or type(e).__name__


def load(p):
    try:
        return json.loads(Path(p).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}


def save(st):
    tmp = STATE.with_suffix(".new")
    tmp.write_text(json.dumps(st), encoding="utf-8")
    os.replace(tmp, STATE)


# The list

def fetch(name):
    """One of IMDb's files, line by line, each split in its columns."""
    with urllib.request.urlopen(urllib.request.Request(IMDB + name, headers={"User-Agent": "Mozilla/5.0"}), timeout=120) as r:
        with gzip.open(r, "rt", encoding="utf-8", newline="\n") as f:
            head = next(f).rstrip("\n").split("\t")
            for line in f:
                yield dict(zip(head, line.rstrip("\n").split("\t")))


def best_of(rows, per):
    """A year's best: of its 100 most voted on, the highest rated, where a rating counts for more the more votes it
    has (as in IMDb's own Top 250)."""
    most = [r for r in heapq.nlargest(100, rows, key=lambda r: r[1]) if r[1] >= 500]
    if not most:
        return []
    m, mean = most[-1][1], sum(r[0] for r in most) / len(most)
    return sorted(most, key=lambda r: (-(r[1] * r[0] + m * mean) / (r[1] + m), -r[1]))[:per]


def make(first, last, per):
    say("  Reading IMDb's ratings\u2026")
    votes = {r["tconst"]: (float(r["averageRating"]), int(r["numVotes"])) for r in fetch("title.ratings.tsv.gz") if int(r["numVotes"]) >= 500}
    say("  Reading IMDb's films, a minute or two\u2026")
    years = {}
    for r in fetch("title.basics.tsv.gz"):
        v = votes.get(r["tconst"])
        if not v or r["titleType"] != "movie" or r["isAdult"] == "1" or not r["startYear"].isdigit() or not first <= int(r["startYear"]) <= last:
            continue
        if r["runtimeMinutes"].isdigit() and int(r["runtimeMinutes"]) < 45:
            continue
        years.setdefault(int(r["startYear"]), []).append((v[0], v[1], r["tconst"], r["primaryTitle"]))
    return [{"imdb": i, "title": t, "year": y, "rating": n, "votes": v} for y in sorted(years, reverse=True) for n, v, i, t in best_of(years[y], per)]


# The homelab

def docker(*a):
    for d in ("docker", "/usr/local/bin/docker", "/opt/homebrew/bin/docker", str(Path.home() / ".orbstack/bin/docker")):
        try:
            return subprocess.run([d] + list(a), capture_output=True, text=True, timeout=60).stdout
        except FileNotFoundError:
            continue
    sys.exit("docker wasn't found.")


def look_at_boxes():
    ids = docker("ps", "-aq").split()
    boxes.clear()
    for c in json.loads(docker("inspect", *ids) or "[]") if ids else []:
        svc = (c["Config"].get("Labels") or {}).get("com.docker.compose.service")
        if svc and (svc not in boxes or c["State"]["Running"]):
            boxes[svc] = c


class App:
    def __init__(self, name, port, api):
        self.name, self.port, self.api, self.key, self.base, self.box = name, port, api, "", "", None

    def find(self):
        self.box, self.base = boxes.get(self.name), ""
        for m in (self.box or {}).get("Mounts") or []:
            d = Path(m.get("Source") or "")
            try:
                if self.name == "seerr" and (d / "settings.json").is_file():
                    self.key = (load(d / "settings.json").get("main") or {}).get("apiKey") or ""
                elif (d / "config.xml").is_file():
                    k = re.search(r"<ApiKey>(\w+)</ApiKey>", (d / "config.xml").read_text(errors="replace"))
                    self.key = k.group(1) if k else self.key
            except OSError:
                continue
        if self.key and self.key not in SECRETS:
            SECRETS.append(self.key)
        for b in (((self.box or {}).get("NetworkSettings") or {}).get("Ports") or {}).get("%d/tcp" % self.port) or []:
            self.base = "http://127.0.0.1:%s" % b["HostPort"]
        return bool(self.box and self.box["State"]["Running"] and self.base and self.key)

    def call(self, path, body=None, **q):
        url = self.base + self.api + path + ("?" + urllib.parse.urlencode(q, quote_via=urllib.parse.quote) if q else "")
        r = urllib.request.Request(url, data=json.dumps(body).encode() if body is not None else None, headers={"X-Api-Key": self.key, "Content-Type": "application/json"})
        with urllib.request.urlopen(r, timeout=60) as a:
            return json.loads(a.read() or b"{}")


seerr, radarr = App("seerr", 5055, "/api/v1/"), App("radarr", 7878, "/api/v3/")


def homelab_folder():
    for c in boxes.values():
        lab = c["Config"].get("Labels") or {}
        for s in [lab.get("com.docker.compose.project.working_dir") or ""] + (lab.get("com.docker.compose.project.config_files") or "").split(","):
            for d in ([Path(s)] + list(Path(s).parents)) if s else []:
                if (d / "data" / "links-best.json").is_file():
                    return d
    return None


def homelab(root, *a):
    for p in (os.environ.get("HOMELAB_CLI", ""), "/Applications/Homelab Wizard.app/Contents/Helpers/homelab", str(Path.home() / "Applications/Homelab Wizard.app/Contents/Helpers/homelab")):
        if p and os.access(p, os.X_OK):
            return subprocess.run([p, "--root", str(root)] + list(a), capture_output=True, text=True, timeout=600, stdin=subprocess.DEVNULL).returncode == 0
    return False


def ready():
    """The homelab's folder, once Seerr and Radarr both answer; Radarr is woken when it rests."""
    look_at_boxes()
    root = homelab_folder()
    if not root:
        raise ValueError("the homelab folder wasn't found")
    if not seerr.find():
        raise ValueError("Seerr isn't running")
    if not radarr.find():
        homelab(root, "start", "radarr", "prowlarr")
        look_at_boxes()
        if not radarr.find():
            raise ValueError("Radarr isn't running")
    radarr.call("system/status")
    return root


# Asking

def free():
    """Free space on each drive Radarr can write to."""
    out = {}
    for m in (radarr.box or {}).get("Mounts") or []:
        try:
            out[str(os.stat(m["Source"]).st_dev)] = shutil.disk_usage(m["Source"]).free
        except (OSError, KeyError):
            continue
    return out


def on_drive():
    """How much Radarr is downloading to the drive, not as links."""
    q = radarr.call("queue", pageSize=1000).get("records") or []
    return sum(r.get("size") or 0 for r in q if "decypharr" not in str(r.get("downloadClient")).lower())


def ask(f):
    """Asks Seerr for one film: its TMDB number, and whether it was asked for now, or why not."""
    got = [r for r in seerr.call("search", query="imdb:" + f["imdb"]).get("results") or [] if r.get("mediaType") == "movie"]
    if not got:
        return None, "Seerr doesn't know it"
    n, info = got[0]["id"], got[0].get("mediaInfo") or {}
    if info.get("status") == 6:
        return n, "blocked in Seerr"
    if info.get("status") == 7:
        return n, "you deleted it before"
    if (info.get("status") or 1) > 1 or info.get("requests"):
        return n, "there already"
    try:
        seerr.call("request", {"mediaType": "movie", "mediaId": n})
    except urllib.error.HTTPError as e:
        if e.code == 409:
            return n, "there already"
        raise
    return n, ""


def label(f):
    return "%s (%d)" % (f["title"], f["year"])


def hold(st, films, looked, was, now):
    """Why no more are asked for yet; "" when some can be."""
    asked = [f for f in st["films"] if f.get("asked") and not f.get("in")]
    way, rest = 0, 0
    for f in asked:
        x = films.get(f["tmdb"])
        if not x:
            way += now - f["asked"] < 900
            continue
        t = looked.get("film-%d" % x["id"]) or {}
        if x.get("isAvailable") and (not t.get("looks") and now - f["asked"] < 3600 or t.get("sent")):
            way += 1
        rest += t.get("why") == "resting" and now - f["asked"] < 7200
    for d, n in free().items():
        if n < 10 * GB or was.get(d, n) - n > 20 * GB:
            return "the drive is filling up (%d GB free): run this again to carry on" % (n / GB)
    if on_drive() > 20 * GB:
        return "Radarr is downloading films to the drive"
    if any(re.search(r"(?i)all .*indexers.*unavailable", h.get("message") or "") for h in radarr.call("health")):
        return "every search site is resting"
    last = max((f["asked"] for f in st["films"] if f.get("asked")), default=0)
    if rest >= 6 and now - last < 1800:
        return "a search site is resting"
    if way >= ON_WAY or sum(now - f["asked"] < 3600 for f in st["films"] if f.get("asked")) >= AN_HOUR:
        return "-"  # its normal pace: not worth a word
    return ""


def step(st, was):
    """One look: what arrived, then the next few. Whether there is more to do."""
    root, now = ready(), time.time()
    best = load(root / "data" / "links-best.json")
    if not best.get("on"):
        raise ValueError("Best versions is off: turn it on in Library")
    films = {m.get("tmdbId"): m for m in radarr.call("movie")}
    if not was:
        was.update(free())
    for f in st["films"]:
        x = films.get(f.get("tmdb"))
        if f.get("asked") and not f.get("in") and x and x.get("hasFile"):
            f["in"] = now
            say("  \u2713 %s, %s" % (label(f), (((x.get("movieFile") or {}).get("quality") or {}).get("quality") or {}).get("name") or "added"))
    left = [f for f in st["films"] if not f.get("asked") and not f.get("not")]
    held = hold(st, films, best.get("titles") or {}, was, now)
    st["held"] = held if held != "-" else ""
    if st["held"] and st["held"] != st.get("told"):
        say("  \u2026 Waiting: %s" % st["held"])
    st["told"] = st["held"]
    n = tried = 0
    for f in left if not held else []:
        if n >= AT_ONCE or tried >= 25:
            break
        tried += 1
        try:
            f["tmdb"], no = ask(f)
        except OK as e:
            f["tries"] = f.get("tries", 0) + 1
            if f["tries"] >= 5:
                f["not"] = "Seerr %s" % why(e)
            save(st)
            raise
        if no:
            f["not"] = no
        else:
            f["asked"], n = time.time(), n + 1
            say("  + %s" % label(f))
        save(st)
    save(st)
    if any(not f.get("asked") and not f.get("not") for f in st["films"]):
        return True
    return any(f.get("asked") and not f.get("in") and now - f["asked"] < 3600 for f in st["films"])


def run():
    """The part that goes on in the background."""
    lock = open(LOCK, "a+")
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError:
        return
    lock.seek(0), lock.truncate(), lock.write(str(os.getpid())), lock.flush()
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))
    st, was, told = load(STATE), {}, ""
    say("Started %s" % datetime.now().strftime("%b %d, %H:%M"))
    while True:
        try:
            more, told = step(st, was), ""
        except OK as e:
            more = True
            if why(e) != told:
                told = why(e)
                say("  ! %s. Trying again\u2026" % told)
            st["held"] = told
            save(st)
        if not more:
            break
        time.sleep(STEP)
    say("All asked for. Homelab goes on looking for what isn't in yet.")


def running():
    if not LOCK.exists():
        return 0
    with open(LOCK) as f:
        try:
            fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
            return 0
        except OSError:
            return int(f.read().strip() or 0)


def start():
    a = [sys.executable, "-u", str(Path(__file__).resolve()), "--run"]
    if shutil.which("caffeinate"):
        a = ["caffeinate", "-i"] + a
    with open(LOG, "a") as out:
        subprocess.Popen(a, stdin=subprocess.DEVNULL, stdout=out, stderr=out, start_new_session=True, cwd=str(Path.home()))


def progress(st):
    f = st["films"]
    asked, ins = [x for x in f if x.get("asked")], [x for x in f if x.get("in")]
    had = [x for x in f if x.get("not") == "there already"]
    left = [x for x in f if not x.get("asked") and not x.get("not")]
    done = len(f) - len(left)
    n = round(24 * done / max(1, len(f)))
    say("\n  %s%s  %d of %d" % ("\u2588" * n, "\u2591" * (24 - n), done, len(f)))
    say("  %d asked for, %d of them in; %d you had already; %d to go" % (len(asked), len(ins), len(had), len(left)))
    other = [x for x in f if x.get("not") and x["not"] != "there already"]
    if other:
        say("  %d left out: %s%s" % (len(other), "; ".join("%s, %s" % (label(x), x["not"]) for x in other[:3]), "; \u2026" if len(other) > 3 else ""))
    if left:
        say("  About %s to go, or more when the search sites need rests" % hours(len(left)))
    if st.get("held"):
        say("  Waiting: %s" % st["held"])


def hours(films):
    n = max(1, round(films / AN_HOUR))
    return "%d hour%s" % (n, "" if n == 1 else "s")


def number(words, default, low, high):
    while True:
        a = input("%s [%s]: " % (words, default)).strip()
        if not a:
            return default
        if a.isdigit() and low <= int(a) <= high:
            return int(a)
        say("  A number from %d to %d, please." % (low, high))


def main():
    p = argparse.ArgumentParser()
    for a in ("--stop", "--new", "--run"):
        p.add_argument(a, action="store_true", help=argparse.SUPPRESS if a == "--run" else {"--stop": "stop asking for more", "--new": "make the list again, other years say"}[a])
    o = p.parse_args()
    HOME.mkdir(mode=0o700, exist_ok=True)
    if o.run:
        return run()
    pid, st = running(), load(STATE)
    if o.stop:
        if pid:
            os.kill(pid, signal.SIGTERM)
        say("Stopped. What was asked for still arrives." if pid else "It isn't running.")
        return
    if pid:
        progress(st)
        say("\nLast:")
        for line in LOG.read_text(encoding="utf-8", errors="replace").splitlines()[-12:]:
            say(line)
        say("\nIt goes on by itself. To stop it: python3 %s --stop" % sys.argv[0])
        return
    left = [f for f in st.get("films") or [] if not f.get("asked") and not f.get("not")]
    if left and not o.new:
        progress(st)
        if input("\nIt isn't running. Carry on? [yes]: ").strip().lower() in ("", "y", "yes"):
            start()
            say("Going again. Run this again any time to see how far it is.")
        return
    if st.get("films") and not o.new:
        progress(st)
        say("\nAll asked for. For another list: python3 %s --new" % sys.argv[0])
        return
    this = datetime.now().year
    say("\nThe best-rated films of every year on IMDb")
    root = ready()
    if not load(root / "data" / "links-best.json").get("on"):
        sys.exit("Best versions is off: turn it on in Library, then run this again.")
    first = number("How far back? The first year", 1920, 1900, this)
    per = number("How many a year", 20, 1, 50)
    films = make(first, this, per)
    if not films:
        sys.exit("IMDb's files had no films for those years.")
    old = {f["imdb"]: f for f in st.get("films") or []}
    films = [dict(f, **{k: v for k, v in old.get(f["imdb"], {}).items() if k in ("tmdb", "asked", "in")}) for f in films]
    by = {}
    for f in films:
        by.setdefault(f["year"], []).append(f)
    LIST.write_text("\n".join("%d\n%s\n" % (y, "\n".join("  %2d. %s  %.1f" % (i + 1, f["title"], f["rating"]) for i, f in enumerate(v))) for y, v in by.items()), encoding="utf-8")
    for y in list(by)[:3]:
        say("\n  %d" % y)
        for i, f in enumerate(by[y]):
            say("  %2d. %s  %.1f" % (i + 1, f["title"][:60], f["rating"]))
    say("\n%d films, %d to %d. The whole list: %s" % (len(films), min(by), max(by), LIST))
    say("Newest first, at most %d an hour: about %s or more. You can close this window; keep the Mac on and awake." % (AN_HOUR, hours(len(films))))
    if input("Ask for them in Seerr? Type yes: ").strip().lower() not in ("y", "yes"):
        say("Nothing was asked for.")
        return
    save({"films": films})
    LOG.write_text("")
    start()
    say("\nStarted. Run this again any time, from any device, to see how far it is:\n  python3 %s" % sys.argv[0])


if __name__ == "__main__":
    try:
        main()
    except (KeyboardInterrupt, EOFError):
        say("\nNothing more was done.")
    except OK as e:
        sys.exit("It stopped: %s" % why(e))
