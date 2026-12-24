#!/usr/bin/env python3
"""
TV organizer: shrinks the series library through Tdarr and files new episodes.

  python3 tv_organizer.py status           where things stand (--json for an app)
  python3 tv_organizer.py scan             find the episodes that waste space; changes nothing
  python3 tv_organizer.py run              hand them to Tdarr's queue, collect what's done
  python3 tv_organizer.py collect          put Tdarr's finished copies in place (the homelab runs it)
  python3 tv_organizer.py file <paths>     file new episodes and season packs
  python3 tv_organizer.py genre-counts     how many shows are in each genre (Jellyfin's, or tvshow.nfo's); changes nothing
  python3 tv_organizer.py dedupe           put the extra copies of an episode the scan found in the Trash (it asks)
  python3 tv_organizer.py leftovers        keep the originals: the copies a shrink cut short left beside them go to the Trash (it asks)
  python3 tv_organizer.py letgo <names>    the shows nobody wants to keep go to the Trash, by folder name (it asks)

Episodes are filed as Show/Season 01/Show - S01E01.mkv. A file with two episodes in it
(S01E01-E02, S01E01E02, 1x01-02) keeps both numbers: Show - S01E01-E02.mkv, which Plex,
Jellyfin and Sonarr all read as two episodes. Anime numbered from the first episode of the
series ("[Group] Show - 112 [1080p]") keeps its absolute number: Show/Show - 112.mkv.

For apps: --events json prints one JSON object per line; exit codes 0 ok, 1 error, 130 stopped.
"""
import re
from datetime import datetime, timezone
from pathlib import Path

import media_common as mc
import video_engine as ve

# S01E01, S01E01E02, S01E01-E02, S01E01-02, s01.e01
SXE_RE = re.compile(r"(?i)(?:^|[\s._\-\[(])S(?P<season>\d{1,2})[\s._-]?E(?P<ep>\d{1,4})(?P<more>(?:[\s._-]*-?[\s._-]*E?\d{1,4}(?![\dp]))*)")
# 1x01, 1x01-02, 1x01x02
NX_RE = re.compile(r"(?i)(?:^|[\s._\-\[(])(?P<season>\d{1,2})x(?P<ep>\d{2,3})(?P<more>(?:[-x]\d{2,3})*)(?![\dp])")
# [Group] Show - 112 [1080p], Show - 112v2, Show - 012-013, Show Ep 112
ABS_RE = re.compile(r"(?i)^(?:\[[^\]]+\]\s*)?(?P<show>.+?)\s+(?:-\s+|Ep\.?\s*|Episode\s+)(?P<ep>\d{2,4})(?:v\d)?"
                    r"(?:\s*-\s*(?P<ep2>\d{2,4})(?:v\d)?)?(?=\s|\[|\(|$|\.)")
SEASON_DIR_RE = re.compile(r"(?i)^(?:season|series|staffel|saison|temporada)[\s._-]*(\d{1,2})$|^s(\d{1,2})$")
PACK_RE = re.compile(r"(?i)[\s._-]S(\d{1,2})(?:[\s._-]|$)(?!E\d)")

# Sonarr's missing list, a page at a time, and at most this many pages (10,000 episodes).
SONARR_PAGE, SONARR_PAGES = 250, 40


def _aired(when, now):
    try:
        return datetime.fromisoformat(str(when).replace("Z", "+00:00")) <= now
    except ValueError:
        return False


def sonarr_missing(now=None):
    """The episodes Sonarr counts as missing: monitored, with no file, and already aired (a special only when
    it's monitored). None where Sonarr isn't installed, has no key, or doesn't answer (resting, Tidy Up stops it
    while nothing is pending): the file names are read instead. It's never started for this. The key comes from
    the environment (SONARR_API_KEY) and goes only in a header to Sonarr."""
    url, key = (mc.cfg("arr", "sonarr") or {}).get("url", "").rstrip("/"), mc.secret("SONARR_API_KEY")
    if not url or not key:
        return None
    now = now or datetime.now(timezone.utc)
    have = {}
    try:
        for page in range(1, SONARR_PAGES + 1):
            ans = mc.http_json("GET", "%s/api/v3/wanted/missing?page=%d&pageSize=%d&includeSeries=true&monitored=true"
                               % (url, page, SONARR_PAGE), headers={"X-Api-Key": key}, timeout=10) or {}
            recs = ans.get("records") or []
            for r in recs:
                if not r.get("monitored") or r.get("hasFile") or not _aired(r.get("airDateUtc"), now):
                    continue
                series = r.get("series") or {}
                show = re.split(r"[\\/]", (series.get("path") or "").rstrip("\\/"))[-1] or series.get("title") or "?"
                have.setdefault((show, int(r.get("seasonNumber") or 0)), set()).add(int(r.get("episodeNumber") or 0))
            if not recs or page * SONARR_PAGE >= int(ans.get("totalRecords") or 0):
                break
    except (RuntimeError, AttributeError, TypeError, ValueError):
        return None
    return have


def episode_numbers(first, more):
    nums = [int(first)]
    for n in re.findall(r"\d{1,4}", more or ""):
        n = int(n)
        if nums and nums[-1] < n <= nums[-1] + 30:
            if n > nums[-1] + 1 and re.search(r"-\s*E?0*%d(?!\d)" % n, more or "", re.I):
                nums += list(range(nums[-1] + 1, n + 1))  # S01E01-E04 is four episodes
            elif n not in nums:
                nums.append(n)
    return nums


def parse_episode(name, folder=""):
    """What episode a file is: {'show', 'season', 'episodes', 'absolute'}; None if it isn't one."""
    stem = re.sub(r"\.(mkv|mp4|m4v|avi|ts|webm|mov|wmv)$", "", name, flags=re.I)
    for rx in (SXE_RE, NX_RE):
        m = rx.search(stem)
        if m:
            show = ve.tidy_title(stem[:m.start()])
            if not show:
                show = show_from_folder(folder)
            return {"show": show, "season": int(m.group("season")),
                    "episodes": episode_numbers(m.group("ep"), m.group("more")), "absolute": False}
    m = ABS_RE.match(re.sub(r"[._]", " ", stem))
    if m and not re.fullmatch(r"(?:19|20)\d{2}", m.group("ep")):
        first = int(m.group("ep"))
        last = int(m.group("ep2")) if m.group("ep2") else first
        if last < first or last - first > 30:
            last = first
        show = ve.tidy_title(m.group("show"))
        return {"show": show or show_from_folder(folder), "season": None,
                "episodes": list(range(first, last + 1)), "absolute": True}
    return None


def show_from_folder(folder):
    """The show's name from a season pack's folder: 'Show.Name.S02.1080p.WEB-GRP' → 'Show Name'."""
    folder = Path(folder) if folder else None
    while folder and folder.name:
        name = folder.name
        if SEASON_DIR_RE.match(name):
            folder = folder.parent
            continue
        m = PACK_RE.search(name)
        base = name[:m.start()] if m else ve.JUNK_RE.sub("", name)
        t = ve.tidy_title(base)
        return t or None
    return None


def show_title(show):
    """'Doctor Who 2005' → 'Doctor Who (2005)', the way Sonarr and Jellyfin name such shows."""
    m = re.match(r"^(.*?)[\s(]+((?:19|20)\d{2})\)?$", show or "")
    return "%s (%s)" % (m.group(1).strip(), m.group(2)) if m and m.group(1).strip() else show


def bare_show(name):
    """A show's name to compare by, without its year or country: The Office (US), the.office.us."""
    return mc.name_key(re.sub(r"(?i)[\s(]+(?:(?:19|20)\d{2}|US|UK|AU)\)?$", "", show_title(name)))


RESOLUTION_RE = re.compile(r"(?i)[\s._\-\[(]+(?:\d{3,4}[pi]|4k)\b.*$")
RELEASE_RE = re.compile(r"(?i)[\s._\-\[(]+(?:hdtv|dvdrip|bdrip|brrip|web-?dl|web-?rip|blu-?ray|x26[45]|h\.?26[45]|xvid|hevc)\b.*$")


def episode_title(rest):
    """What an episode is called, from what follows its number: ".Hands.1080p.WEB-GRP" says Hands. "" when nothing does.
    Only what is surely the release's goes, so no word of a title is lost (The.Web.1080p is The Web)."""
    cut = RESOLUTION_RE.sub("", rest)
    cut = RELEASE_RE.sub("", cut) if cut == rest else re.sub(r"(?i)[\s._-]+(?:repack|proper|internal)$", "", cut)
    if cut == rest and re.match(r"-\S+$", rest):
        return ""  # the group alone: S01E02-LOL
    t = cut if " " in cut.strip() else re.sub(r"[._]+", " ", cut)
    t = re.sub(r"\s+", " ", t).strip(" -_.")
    if t.casefold() in ("web", "repack", "proper", "internal"):
        return ""
    return ve.tidy_title(t) if t.islower() and "(" not in t else t


def episode_tag(ep):
    if ep["absolute"]:
        nums = ["%03d" % n for n in ep["episodes"]]
        return nums[0] if len(nums) == 1 else "%s-%s" % (nums[0], nums[-1])
    tag = "S%02dE%02d" % (ep["season"], ep["episodes"][0])
    if len(ep["episodes"]) > 1:
        tag += "-E%02d" % ep["episodes"][-1]
    return tag


class TV(ve.VideoEngine):
    kind = "tv"
    section = "tv"

    def destination(self, path, lib):
        path = Path(path)
        ep = parse_episode(path.name, path.parent)
        if not ep or not ep["show"]:
            return None
        show = mc.safe_name(show_title(ep["show"]))
        folder = self.existing_show(lib, show)
        name = mc.safe_name("%s - %s" % (folder, episode_tag(ep)))
        if ep["absolute"]:
            return lib / folder / (name + path.suffix.lower())
        return lib / folder / ("Season %02d" % ep["season"]) / (name + path.suffix.lower())

    @staticmethod
    def existing_show(lib, show):
        """A show already in the library keeps its folder's name ('The Office (US)'), matched
        without punctuation, case, or a year the download left out."""
        key = mc.name_key(show)
        bare = mc.name_key(re.sub(r"\s*\((?:19|20)\d{2}\)$", "", show))
        try:
            dirs = [d.name for d in lib.iterdir() if d.is_dir() and not d.name.startswith(".")]
        except OSError:
            return show
        for d in dirs:
            if mc.name_key(d) == key:
                return d
        for d in dirs:
            if mc.name_key(re.sub(r"\s*\((?:19|20)\d{2}\)$", "", d)) == bare:
                return d
        return show

    noun = ("show", "shows")

    def scan_more(self, files):
        """Episodes missing: Sonarr's list where it answers (a missing finale and monitored specials
        included), else a gap in a season's numbering (S02E01, E02, E05: E03 and E04) read from the files,
        which can't see one missing after a season's last. missing_from says which."""
        sonarr = sonarr_missing()
        if sonarr is not None:
            return self.missing_result([{"show": show, "season": season, "episodes": sorted(eps)}
                                        for (show, season), eps in sonarr.items()], "sonarr")
        have = {}
        for p in files:
            ep = parse_episode(p.name, p.parent)
            if not ep or not ep["episodes"] or ep["season"] == 0:
                continue
            show = p.relative_to(self.lib).parts[0]
            have.setdefault((show, ep["season"]), set()).update(ep["episodes"])
        gaps = []
        for (show, season), eps in sorted(have.items(), key=lambda kv: (mc.name_key(kv[0][0]), kv[0][1] or 0)):
            missing = sorted(set(range(1, max(eps) + 1)) - eps)
            if missing:
                gaps.append({"show": show, "season": season, "episodes": missing})
        return self.missing_result(gaps, "names")

    def missing_result(self, gaps, source):
        gaps = sorted(gaps, key=lambda g: (mc.name_key(g["show"]), g["season"] if g["season"] is not None else -1))
        n = sum(len(g["episodes"]) for g in gaps)
        shows = len({g["show"] for g in gaps})
        if n:
            mc.ui.kv("Episodes missing", "%s, in %s show%s (from %s)" % (mc.fmt_n(n), mc.fmt_n(shows), "" if shows == 1 else "s",
                                                                       "Sonarr" if source == "sonarr" else "the file names"))
        # missing and missing_shows are the whole count; the list stops at 50 seasons. missing_by_show is
        # each show's own count (Library's one row a show), every show up to 500.
        by = {}
        for g in gaps:
            s = by.setdefault(g["show"], {"show": g["show"], "episodes": 0, "seasons": 0})
            s["episodes"] += len(g["episodes"])
            s["seasons"] += 1
        return {"missing": n, "missing_shows": shows, "missing_list": gaps[:50], "missing_by_show": list(by.values())[:500],
                "missing_from": source, **self.scan_posters()}

    def dup_key(self, path):
        ep = parse_episode(path.name, path.parent)
        if not ep or not ep["episodes"]:
            return None
        show = path.relative_to(self.lib).parts[0]
        return (mc.name_key(show), ep.get("season"), tuple(sorted(ep["episodes"])), bool(ep["absolute"]))

    def items(self):
        return [p for p in sorted(self.lib.iterdir()) if p.is_dir() and not mc.is_hidden(p) and mc.walk_files(p, mc.VIDEO_EXT)]

    def nfo_genre(self, item):
        g = ve.nfo_genres(item / "tvshow.nfo")
        return g[0] if g else None

    def proper_name(self, video, others):
        """"The Bear - S01E02 - Hands", the show as its folder has it, where the file's show and season agree with where it is."""
        parts = video.relative_to(self.lib).parts
        ep = parse_episode(video.name, video.parent)
        if len(parts) not in (2, 3) or not ep or ep["absolute"] or not ep["episodes"]:
            return None
        if len(parts) == 3:
            m = SEASON_DIR_RE.match(parts[1])
            if ep["season"] != (int(m.group(1) or m.group(2)) if m else 0 if parts[1].casefold() == "specials" else -1):
                return None
        show = mc.nfc(parts[0])
        if ep["show"] and bare_show(ep["show"]) != bare_show(show):
            return None
        start = "%s - %s" % (show, episode_tag(ep))
        stem = mc.nfc(video.stem)
        if stem == start or stem.startswith(start + " "):
            return ""
        rx = SXE_RE if SXE_RE.search(stem) else NX_RE
        title = episode_title(stem[rx.search(stem).end():])
        return mc.safe_name("%s - %s" % (start, title) if title else start)

    def same_item(self, dest):
        want = parse_episode(dest.name, dest.parent)
        if not want or not dest.parent.is_dir():
            return []
        out = []
        for p in dest.parent.iterdir():
            if p.is_file() and p.suffix.lower() in mc.VIDEO_EXT:
                got = parse_episode(p.name, p.parent)
                if got and got["absolute"] == want["absolute"] and got.get("season") == want.get("season") \
                        and set(got["episodes"]) & set(want["episodes"]):
                    out.append(p)
        return out


def main():
    ap = mc.base_parser("tv_organizer.py", __doc__, ["status", "scan", "run", "collect", "file", "genre-counts", "dedupe", "leftovers", "letgo", "posters", "names"])
    args = ap.parse_args()
    eng = TV()
    if args.action == "status":
        mc.load_settings(args.config, events=args.events)
        if args.library:
            mc.mo.config.CFG.setdefault("tv", {})["library"] = args.library
        return eng.status(args.json)
    mc.begin(args, "tv", "tv %s" % args.action)
    if args.action == "scan":
        return eng.scan()
    if args.action == "run":
        return eng.run()
    if args.action == "collect":
        return eng.collect()
    if args.action == "genre-counts":
        return eng.genre_counts()
    if args.action == "dedupe":
        return eng.dedupe()
    if args.action == "leftovers":
        return eng.keep_originals()
    if args.action == "letgo":
        return eng.let_go(args.paths)
    if args.action == "posters":
        return eng.posters()
    if args.action == "names":
        return eng.names(args.paths, apply=args.apply)
    if not args.paths:
        mc.die("Which files?", "tv_organizer.py file <file or folder>...")
    if not eng.file(args.paths, apply=args.apply or args.yes):
        raise SystemExit(1)


if __name__ == "__main__":
    mc.run_main(main)
