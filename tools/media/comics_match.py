"""Comics and manga matched against Comic Vine: where each would be filed, and what needs a look, with why.

    comics_organizer.py scan    each .cbz and .cbr in the comics folder matched; changes nothing on disk

Comic Vine's API (comicvine.gamespot.com/api, read Dec 11, 2026, and as ComicTagger 1.5.5 calls it):
  GET /search/?resources=volume&query=...    the series ("volumes") a name finds
  GET /issues/?filter=volume:<id>            a series' issues, 100 a page (limit, offset)
Every call takes the key as api_key and format=json. Comic Vine supports 200 requests per resource an
hour, blocks a burst, and wants its answers cached: each series' search and issue list is kept, calls are
spaced a second apart, and a run stops at MAX_CALLS, carrying on where it stopped the next time. Comic
Vine is for non-commercial use, and asks for a link back wherever its data shows.

A comic is matched only when the series' name agrees, one series fits its year, and the issue is in
that series; anything else waits under Needs a look with why. Manga is matched the same way, its
volume number as the issue (Comic Vine lists a manga's volumes as its issues). So is a collected edition,
"Masterworks Vol. 3", but only in a series that is itself a collection: Batman Vol. 2 is never issue 2 of
Batman. A comic with no number at all is matched only to a series of one issue from the same year. A .cbz whose
ComicInfo.xml already names its Comic Vine issue was matched before and is not looked up again.

Where each would go: Series (Year)/Series #001.cbz, or for manga Manga/Series/Series v01.cbz (a .cbr becomes
a .cbz then). This scan writes only its own record; building and filing the copies is another step.
The key is COMICVINE_API_KEY, from the environment, never on a command line or in what this prints."""
import re
import time
import unicodedata
import urllib.parse
import xml.etree.ElementTree as ET
import zipfile
from pathlib import Path

import media_common as mc

ui = mc.ui

STATE = "comics"
EXTS = {".cbz", ".cbr"}
DEFAULT_API = "https://comicvine.gamespot.com/api"
MAX_CALLS = 180       # a run's calls to Comic Vine: under its 200 an hour, with room for a second run
SPACING = 1.0         # seconds between calls: Comic Vine blocks bursts
AGENT = "homelab-wizard"  # Comic Vine refuses Python's own User-Agent


class OutOfCalls(Exception):
    """This run's share of Comic Vine is used up: the rest waits for the next run."""


class ComicVine:
    def __init__(self, url, key, budget=None):
        self.base, self.key, self.last = url.rstrip("/"), key, 0.0
        self.left = MAX_CALLS if budget is None else budget
        self.calls = 0

    def get(self, path, **params):
        if self.left <= 0:
            raise OutOfCalls()
        wait = SPACING - (time.monotonic() - self.last)
        if wait > 0:
            time.sleep(wait)
        self.left -= 1
        self.calls += 1
        q = urllib.parse.urlencode(dict(params, api_key=self.key, format="json"))
        try:
            # http_json leaves the query (and so the key) out of every error it raises.
            r = mc.http_json("GET", "%s%s?%s" % (self.base, path, q), headers={"User-Agent": AGENT}, timeout=30)
        finally:
            self.last = time.monotonic()
        if not isinstance(r, dict):
            raise RuntimeError("Comic Vine answered something that isn't JSON")
        if r.get("status_code") not in (1, None):
            # 100: invalid key; 107: rate limited; others: a bad filter. Its error text names no key.
            raise RuntimeError("Comic Vine said: %s" % (r.get("error") or r.get("status_code")))
        return r

    def series(self, name):
        r = self.get("/search/", resources="volume", query=name, limit=10,
                     field_list="id,name,start_year,publisher,count_of_issues")
        out = []
        for v in r.get("results") or []:
            if v.get("id") and v.get("name"):
                out.append({"id": v["id"], "name": v["name"], "start_year": year_of(v.get("start_year")),
                            "publisher": ((v.get("publisher") or {}).get("name") or ""),
                            "count": v.get("count_of_issues") or 0})
        return out

    def issues(self, volume_id):
        out, offset = [], 0
        while True:
            r = self.get("/issues/", filter="volume:%s" % volume_id, limit=100, offset=offset,
                         field_list="id,issue_number,name,cover_date")
            got = r.get("results") or []
            for i in got:
                if i.get("id") is not None and i.get("issue_number") not in (None, ""):
                    out.append({"id": i["id"], "number": number_key(i["issue_number"]), "title": i.get("name") or "",
                                "date": i.get("cover_date") or ""})
            offset += len(got)
            if len(got) < 100 or offset >= (r.get("number_of_total_results") or 0):
                return out


# ============================================================== reading a file's name
def year_of(v):
    m = re.search(r"\b(19|20)\d\d\b", str(v or ""))
    return int(m.group(0)) if m else None


def number_key(n):
    """An issue number as compared: 001 and 1 are the same, 1.50 and 1.5 too; 1/2 and 0 stay as they are."""
    s = str(n).strip().lstrip("#")
    if re.fullmatch(r"\d+(\.\d+)?", s):
        whole, _, frac = s.partition(".")
        whole = str(int(whole))
        frac = frac.rstrip("0")
        return whole + ("." + frac if frac else "")
    return s.lower()


def plain(s):
    s = unicodedata.normalize("NFKD", str(s or "")).encode("ascii", "ignore").decode().casefold()
    s = re.sub(r"[^a-z0-9]+", " ", s.replace("&", " and "))
    s = re.sub(r"\s+", " ", s).strip()
    return re.sub(r"^the ", "", s)


VOL = r"(?:v|vol\.?|volume)\s*0*(\d+)"


def reading(path, manga):
    """What a file's name (and its folder's) says: series, issue (a manga's volume), volume, year."""
    stem = Path(path).stem
    year = None
    for m in re.finditer(r"[\(\[]\s*((?:19|20)\d\d)\s*[\)\]]", stem):
        year = int(m.group(1))
    # Brackets carry the year, the scanner, the edition, Digital: not the series.
    text = re.sub(r"[\(\[\{][^\)\]\}]*[\)\]\}]", " ", stem)
    # Underscores and dots as spaces, but not the dot of an issue like 1.5.
    text = re.sub(r"_+|(?<!\d)\.|\.(?!\d)", " ", text).strip(" -")
    series, issue, volume = text, None, None
    if manga:
        m = re.search(r"^(.*?)[\s,-]*\b" + VOL + r"\b", text, re.I)
        if m:
            series, issue = m.group(1), m.group(2)
        else:
            m = re.search(r"^(.*?)[\s-]+#?0*(\d+)\s*$", text)
            if m:
                series, issue = m.group(1), m.group(2)
    else:
        m = re.search(r"^(.*?)[\s,-]*\b" + VOL + r"\b(.*)$", text, re.I)
        if m:
            series, volume, text_after = m.group(1), int(m.group(2)), m.group(3)
            n = re.search(r"#?(\d+(?:\.\d+)?)", text_after)
            issue = n.group(1) if n else None
        else:
            # The issue is the last number ("Spider-Man 2099 - 004"), before an "of 6" or a " - title".
            m = re.search(r"^(.*)(?:#\s*|\s-\s+|\s)(\d+(?:\.\d+)?)(?:\s+of\s+\d+)?(?:\s+-\s+\D.*)?\s*$", text)
            if m:
                series, issue = m.group(1), m.group(2)
    series = re.sub(r"\s+", " ", series.strip(" -#,"))
    if not series:
        series = Path(path).parent.name
    out = {"series": series, "issue": number_key(issue) if issue else None, "volume": volume, "year": year}
    if not out["issue"]:
        # A book, not an issue: a collected edition by its volume, or a story on its own.
        out["book"] = "volume" if volume is not None else "alone"
        out["issue"] = number_key(volume) if volume is not None else None
    return out


def comicinfo(path):
    """A .cbz's ComicInfo.xml as a dict of its fields; {} without one (a .cbr isn't opened)."""
    if Path(path).suffix.lower() != ".cbz":
        return {}
    try:
        with zipfile.ZipFile(path) as z:
            name = next((n for n in z.namelist() if n.lower().rsplit("/", 1)[-1] == "comicinfo.xml"), None)
            if not name:
                return {}
            root = ET.fromstring(z.read(name)[:1_000_000])
    except (zipfile.BadZipFile, OSError, ET.ParseError):
        return {}
    return {c.tag: (c.text or "").strip() for c in root}


def cv_issue_id(info):
    m = re.search(r"comicvine\.gamespot\.com/.*?4000-(\d+)", info.get("Web") or "")
    return int(m.group(1)) if m else None


def is_manga(path, root, info):
    if str(info.get("Manga") or "").lower().startswith("yes"):
        return True
    try:
        parts = Path(path).relative_to(root).parts[:-1]
    except ValueError:
        parts = Path(path).parts[:-1]
    return any(plain(p) == "manga" for p in parts)


# ============================================================== where it goes
def pad(n):
    return n.zfill(3) if n.isdigit() else n


def target(series, start_year, number, manga):
    name = mc.safe_name(series)
    if manga:
        vol = number.zfill(2) if number.isdigit() else number
        return "Manga/%s/%s v%s.cbz" % (name, name, vol)
    folder = "%s (%s)" % (name, start_year) if start_year else name
    return "%s/%s #%s.cbz" % (folder, name, pad(number))


COLLECTS = re.compile(r"\b(masterworks?|omnibus|epic collection|collections?|collected|compendium|library|archives?|"
                      r"complete|absolute|deluxe|treasury|anthology|digest|tpb|trade paperback|hardcover)\b")


def collects(series):
    """Whether a series is one of books, by its name."""
    return bool(COLLECTS.search(plain(series)))


def words(name, publisher=""):
    """A name's words in no order, less its publisher's: Marvel Masterworks: The Amazing Spider-Man is Amazing Spider-Man Masterworks."""
    leave = {"the", "comics"} | set(plain(publisher).split())
    return sorted(w for w in plain(name).split() if w not in leave)


def pick(read, found):
    """(the series, None) when one series is sure, else (None, why)."""
    if not found:
        return None, "No match"
    same = [v for v in found if plain(v["name"]) == plain(read["series"])]
    if read.get("book") == "alone":
        # Nothing but a name to go by: only a series of one issue, of the year the file says.
        alone = [v for v in same if v.get("count") == 1 and (not read["year"] or v["start_year"] == read["year"])]
        return (alone[0], None) if len(alone) == 1 else (None, "No issue number")
    if read.get("book") == "volume" and not same:
        mine = words(read["series"])
        same = [v for v in found if len(mine) > 1 and collects(v["name"]) and
                words(v["name"], v["publisher"]) == words(read["series"], v["publisher"])]
    if not same:
        return None, "Series differs"
    if read["year"]:
        # The series that had started by the issue's year, the latest such: a 2016 issue of Batman is the
        # 2016 series, not the 1940 one.
        fits = [v for v in same if v["start_year"] and v["start_year"] <= read["year"]]
        if not fits:
            return None, "Year differs"
        best = max(v["start_year"] for v in fits)
        fits = [v for v in fits if v["start_year"] == best]
    else:
        fits = same
    if len(fits) > 1:
        return None, "Several series"
    return fits[0], None


# ============================================================== the scan
def refused(e):
    """Whether Comic Vine turned the key away (401, or its own status 100) and not the lookup."""
    return "answered 401" in str(e) or "invalid api key" in str(e).lower()


def setup():
    key = mc.secret("COMICVINE_API_KEY")
    url = mc.cfg("comics", "comicvine") or DEFAULT_API
    return (ComicVine(url, key) if key else None), url


def scan():
    lib = mc.library_dir("comics")
    cv, _url = setup()
    files = sorted(p for p in mc.walk_files(lib, EXTS))
    st = mc.load_state(STATE, {"plan": {}, "needs": {}, "series": {}, "issues": {}})
    if not cv:
        ui.say("No Comic Vine key (COMICVINE_API_KEY): add a free one in Settings › Library. Nothing was looked up.")
        ui.result(action="scan", ok=True, media="comics", skipped=True, files=len(files), matched=0, needs=[])
        return
    seen, plan, needs, known, left = set(), {}, {}, 0, 0
    out_of_calls = False
    for f in files:
        rel = f.relative_to(lib).as_posix()
        seen.add(rel)
        info = comicinfo(f)
        manga = is_manga(f, lib, info)
        if cv_issue_id(info) and info.get("Series") and info.get("Number"):
            known += 1
            plan[rel] = {"to": target(info["Series"], year_of(info.get("Volume")) if not manga else None,
                                      number_key(info["Number"]), manga),
                         "series": info["Series"], "issue": number_key(info["Number"]), "manga": manga,
                         "cv_issue": cv_issue_id(info), "known": True}
            continue
        read = reading(f, manga)
        if out_of_calls:
            # Kept from an earlier run, or left for the next one.
            if rel in st["plan"]:
                plan[rel] = st["plan"][rel]
            elif rel in st["needs"]:
                needs[rel] = st["needs"][rel]
            else:
                left += 1
            continue
        try:
            skey = plain(read["series"])
            if skey not in st["series"]:
                st["series"][skey] = cv.series(read["series"])
            vol, why = pick(read, st["series"][skey])
            found = ""
            if vol:
                vid = str(vol["id"])
                if vid not in st["issues"]:
                    st["issues"][vid] = cv.issues(vol["id"])
                if read.get("book") == "alone":
                    issue = st["issues"][vid][0] if len(st["issues"][vid]) == 1 else None
                else:
                    issue = next((i for i in st["issues"][vid] if i["number"] == read["issue"]), None)
                found = "%s (%s)" % (vol["name"], vol["start_year"] or "?")
                if read.get("book") == "volume" and not manga and not collects(vol["name"]) and not (
                        issue and re.match(r"(vol(ume)?|book|tpb)\b", plain(issue["title"]))):
                    why = "Collected edition"  # its volume is no issue of that series
                elif not issue:
                    why = "No such issue" if not manga else "No such volume"
            else:
                cands = st["series"][skey]
                if cands:
                    found = ", ".join("%s (%s)" % (v["name"], v["start_year"] or "?") for v in cands[:3])
        except OutOfCalls:
            out_of_calls = True
            if rel in st["plan"]:
                plan[rel] = st["plan"][rel]
            elif rel in st["needs"]:
                needs[rel] = st["needs"][rel]
            else:
                left += 1
            continue
        except RuntimeError as e:
            mc.save_state(STATE, st)  # what was found so far is kept: the next run asks less
            if refused(e):
                raise mc.Expected("Comic Vine didn't accept your key. Copy it again into Settings › Comic Vine. Nothing was changed.")
            raise mc.Expected("Comic Vine isn't answering (%s). Nothing was changed." % e)
        if why:
            needs[rel] = {"file": rel, "series": read["series"], "issue": read["issue"] or "", "why": why, "found": found}
            continue
        plan[rel] = {"to": target(vol["name"], vol["start_year"], issue["number"], manga), "series": vol["name"],
                     "issue": issue["number"], "manga": manga, "cv_volume": vol["id"], "cv_issue": issue["id"],
                     "publisher": vol["publisher"], "title": issue["title"], "date": issue["date"],
                     "start_year": vol["start_year"]}
    # Two files that would land in the same place: neither is filed until one is looked at.
    by_target = {}
    for rel, p in plan.items():
        by_target.setdefault(p["to"].casefold(), []).append(rel)
    for rels in by_target.values():
        if len(rels) > 1:
            for rel in rels:
                p = plan.pop(rel)
                needs[rel] = {"file": rel, "series": p["series"], "issue": p["issue"], "why": "Same issue twice",
                              "found": p["to"]}
    st["plan"] = {k: v for k, v in plan.items() if k in seen}
    st["needs"] = {k: v for k, v in needs.items() if k in seen}
    st["scanned"] = time.time()
    mc.save_state(STATE, st)
    moves = sum(1 for rel, p in plan.items() if Path(rel).with_suffix(".cbz").as_posix() != p["to"])
    # What filing would do: every match but those already tagged where they belong (comics_file.to_file).
    to_file = sum(1 for rel, p in plan.items() if not (p.get("known") and Path(rel).as_posix() == p["to"]))
    out = sorted(needs.values(), key=lambda n: (plain(n["series"]), n["file"]))
    groups = {}
    for x in out:
        g = groups.setdefault((plain(x["series"]), x["why"]), {"series": x["series"], "issue": x["issue"], "why": x["why"], "n": 0})
        g["n"] += 1
    groups = sorted(groups.values(), key=lambda g: -g["n"])
    if left:
        ui.say("%s left for the next run (Comic Vine allows %d lookups an hour)." % (mc.fmt_n(left), MAX_CALLS))
    elif not out and not moves:
        ui.say("Every comic is where it belongs.")
    ui.result(action="scan", ok=True, media="comics", files=len(files), matched=len(plan), to_move=moves, to_file=to_file,
              known=known, needs=out[:50], groups=groups, waiting=len(out), left=left, calls=cv.calls)
