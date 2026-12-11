"""The inbox: what Radarr or Sonarr says a download is, before it's filed under what its name says.

A film is asked of Radarr, an episode of Sonarr (GET /api/v3/parse?title=<file name>, as Radarr 7.1 and Sonarr 5.0 answer
it). Where the app knows it (a film or show in its list), its reading is compared with the name's; where it doesn't,
its catalogue is searched for the name's reading (/api/v3/movie/lookup, /api/v3/series/lookup). Agreeing, the download
is filed as its name says; disagreeing, or matching nothing, it waits under Needs a look with both readings.

Where the app isn't there to ask (not installed, no key, resting, not answering), the download is filed from its name,
as before: an app is never started for this. Keys come from the environment (RADARR_API_KEY, SONARR_API_KEY) and go
only in a header to the app.
"""
import re
import urllib.parse
from pathlib import Path

import media_common as mc
from movies_organizer import movie_reading
from tv_organizer import episode_tag, parse_episode, show_title
from video_common import SAMPLE_RE

# kind: (the app's id in the settings' "arr", its key's name, its name as said)
APPS = {"movies": ("radarr", "RADARR_API_KEY", "Radarr"), "tv": ("sonarr", "SONARR_API_KEY", "Sonarr")}

# A season pack's episodes are asked one by one, up to this many.
MOST_EPISODES = 60

YEAR_TAIL_RE = re.compile(r"\s*\(?(?:19|20)\d{2}\)?$")


class App:
    def __init__(self, kind):
        app, key_name, self.name = APPS[kind]
        self.url = ((mc.cfg("arr", app) or {}).get("url") or "").rstrip("/")
        self.key = mc.secret(key_name)

    def get(self, endpoint, **query):
        ans = mc.http_json("GET", "%s%s?%s" % (self.url, endpoint, urllib.parse.urlencode(query)),
                           headers={"X-Api-Key": self.key}, timeout=10, max_bytes=8 * 1024 * 1024)
        return ans if isinstance(ans, (dict, list)) else None


def doubt(kind, paths, lib=None):
    """None when the download may be filed as its name says: the app agrees, or isn't there to ask. Else why it
    waits under Needs a look, with both readings ("Radarr says Heat (1986), not Heat (1995)")."""
    if kind not in APPS:
        return None
    app = App(kind)
    if not app.url or not app.key:
        return None
    videos = []
    for p in paths:
        p = Path(p)
        videos += [p] if p.is_file() else mc.walk_files(p, mc.VIDEO_EXT)
    videos = [v for v in videos if v.suffix.lower() in mc.VIDEO_EXT and not SAMPLE_RE.search(v.stem)]
    if not videos:
        return None
    try:
        if kind == "movies":
            # The film itself: a folder's extras aren't asked about.
            return film_doubt(app, max(videos, key=lambda v: v.stat().st_size), lib)
        for v in videos[:MOST_EPISODES]:
            why = episode_doubt(app, v)
            if why:
                return why
    except (RuntimeError, OSError, ValueError):
        return None  # it didn't answer, or answered something else: filed from its name, as before
    return None


# ============================================================== films
# A no-break space keeps a year or an episode with its title when Needs a look's line wraps.
NBSP = "\u00a0"


def film_words(title, year):
    return "%s%s(%d)" % (title, NBSP, year) if year else title


def film_titles(movie):
    t = [movie.get("title"), movie.get("originalTitle")] + [a.get("title") for a in movie.get("alternateTitles") or []
                                                             if isinstance(a, dict)]
    return {mc.name_key(x) for x in t if x}


def film_years(movie):
    return {int(y) for y in (movie.get("year"), movie.get("secondaryYear")) if y}


def same_film(title, year, movie):
    return mc.name_key(title) in film_titles(movie) and (not year or year in film_years(movie))


def film_doubt(app, video, lib):
    title, year, said = movie_reading(video, lib)
    if not title:
        return None  # the engine can't tell either, and says so itself
    named = film_words(title, year)
    ans = app.get("/api/v3/parse", title=said) or {}
    movie = ans.get("movie") if isinstance(ans, dict) else None
    if isinstance(movie, dict) and movie.get("title"):
        if same_film(title, year, movie):
            return None
        return "%s says %s, not %s" % (app.name, film_words(movie["title"], movie.get("year")), named)
    # Not one of Radarr's films: its catalogue (TMDb, through Radarr), searched for what the name says.
    found = [m for m in (app.get("/api/v3/movie/lookup", term=named.replace(NBSP, " ")) or [])
             if isinstance(m, dict) and m.get("title")]
    if any(same_film(title, year, m) for m in found):
        return None
    near = next((m for m in found if mc.name_key(title) in film_titles(m)), None)
    if near:
        return "%s says %s, not %s" % (app.name, film_words(near["title"], near.get("year")), named)
    return "%s finds no film %s" % (app.name, named)


# ============================================================== episodes
def bare_key(show):
    return mc.name_key(YEAR_TAIL_RE.sub("", show or ""))


def show_keys(series):
    names = [series.get("title"), re.split(r"[\\/]", (series.get("path") or "").rstrip("\\/"))[-1]]
    names += [a.get("title") for a in series.get("alternateTitles") or [] if isinstance(a, dict)]
    return {bare_key(n) for n in names if n} - {""}


def episode_words(show, ep):
    return "%s%s%s" % (show, NBSP, episode_tag(ep))


def episode_doubt(app, video):
    ep = parse_episode(video.name, video.parent)
    if not ep or not ep["show"] or not ep["episodes"]:
        return None  # the engine can't tell either, and says so itself
    show = show_title(ep["show"])
    named = episode_words(show, ep)
    ans = app.get("/api/v3/parse", title=video.name, path=str(video)) or {}
    series = ans.get("series") if isinstance(ans, dict) else None
    if not (isinstance(series, dict) and series.get("title")):
        # Not one of Sonarr's shows: its catalogue (TheTVDB, through Sonarr), searched for the show the name says.
        found = [s for s in (app.get("/api/v3/series/lookup", term=show) or []) if isinstance(s, dict)]
        if any(bare_key(show) in show_keys(s) for s in found):
            return None
        return "%s finds no show %s" % (app.name, show)
    if bare_key(show) not in show_keys(series):
        return "%s says %s, not %s" % (app.name, series["title"], show)
    eps = [e for e in ans.get("episodes") or [] if isinstance(e, dict)]
    if ep["absolute"]:
        theirs = {int(e["absoluteEpisodeNumber"]) for e in eps if e.get("absoluteEpisodeNumber")}
        ours = set(ep["episodes"])
    else:
        theirs = {(int(e.get("seasonNumber") or 0), int(e.get("episodeNumber") or 0)) for e in eps}
        ours = {(ep["season"], n) for n in ep["episodes"]}
    if theirs == ours:
        return None
    if not eps:
        return "%s finds no %s" % (app.name, named)
    said = {"show": series["title"], "absolute": ep["absolute"]}
    if ep["absolute"]:
        said["episodes"] = sorted(theirs)
    else:
        said.update(season=min(theirs)[0], episodes=sorted(n for s, n in theirs if s == min(theirs)[0]))
    return "%s says %s, not %s" % (app.name, episode_words(series["title"], said), named)
