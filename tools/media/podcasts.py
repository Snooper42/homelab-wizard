#!/usr/bin/env python3
"""Podcasts: keeps Audiobookshelf's podcasts getting their new episodes, untouched, for weeks.

    podcasts.py status   what each podcast is missing, and what Library would put back (changes nothing)
    podcasts.py tend     asks Audiobookshelf for what's missing, puts back what it switched off

Audiobookshelf 2.38's own check (PodcastManager.runEpisodeCheck, read from its code and proven on a
running copy, Dec 3, 2026) looks only for episodes dated after the newest one it holds, and takes at
most 3 (maxNewEpisodesToDownload) a check. So these never come: the rest of a burst of more than 3, an
episode dated before the newest held (back-dated, or added to the feed late), one with no date, one
whose download failed once a newer one landed, and those out while the feed failed on a podcast with
nothing yet. After 24 failed checks in a row it turns the podcast's auto-download off for good.

Library reads the feed through Audiobookshelf (its own parser, from where it fetches), asks it to
download each episode the podcast should have and hasn't, and turns auto-download back on where
Audiobookshelf turned it off because the feed failed. "Should have": out since the podcast was added,
and since Library first looked, or in the two weeks before that look (an episode someone removed
before then isn't brought back), never one it once held (removed since, by a person or by the podcast's
keep-the-newest limit). A podcast that can't keep up is said in a few words."""
import os
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
if str(HERE) not in sys.path:
    sys.path.insert(0, str(HERE))

import media_common as mc  # noqa: E402

ui = mc.ui

STATE = "podcasts"
FIRST_LOOK_BACK = 14 * 86400   # at the first look, the gaps of the last two weeks are filled
RETRY_AFTER = 3600             # an episode asked for is asked again an hour later, if it still isn't there
TRIES = 3                      # then it "won't download", asked again once a day
DAILY = 86400
FEED_DOWN = 6 * 3600           # a feed failing this long is said
PUT_BACK_WITHIN = 2 * 86400    # auto-download off within two days of a failed feed: Audiobookshelf's doing
MAX_ASK = 10                   # episodes asked for, a podcast, a run


class Shelf:
    """Audiobookshelf's API, as read from 2.38: the key is AUDIOBOOKSHELF_API_KEY, never on a command line."""

    def __init__(self, url, key):
        self.base, self.h = url.rstrip("/"), {"Authorization": "Bearer " + key}

    def call(self, method, path, body=None):
        return mc.http_json(method, self.base + path, body, self.h)

    def podcasts(self):
        out = []
        for lib in (self.call("GET", "/api/libraries") or {}).get("libraries") or []:
            if lib.get("mediaType") != "podcast":
                continue
            page = 0
            while True:
                r = self.call("GET", "/api/libraries/%s/items?limit=100&page=%d" % (lib["id"], page)) or {}
                items = r.get("results") or []
                out += [i["id"] for i in items]
                if len(items) < 100:
                    break
                page += 1
        return out

    def item(self, iid):
        return self.call("GET", "/api/items/%s?expanded=1" % iid) or {}

    def feed(self, url):
        return ((self.call("POST", "/api/podcasts/feed", {"rssFeed": url}) or {}).get("podcast") or {}).get("episodes")

    def queued(self, iid):
        return (self.call("GET", "/api/podcasts/%s/downloads" % iid) or {}).get("downloads") or []

    def download(self, iid, episodes):
        self.call("POST", "/api/podcasts/%s/download-episodes" % iid, episodes)

    def auto_on(self, iid):
        self.call("PATCH", "/api/items/%s/media" % iid, {"autoDownloadEpisodes": True})


def keys(ep):
    """An episode's guid and its file's address: Audiobookshelf matches a feed episode to one it holds by either."""
    return {k for k in (ep.get("guid"), (ep.get("enclosure") or {}).get("url")) if k}


def ms(v):
    return (v or 0) / 1000.0


def look(shelf, iid, st, now, apply):
    """One podcast: what it's missing and asks for, what's put back, and how it's keeping up."""
    it = shelf.item(iid)
    m = it.get("media") or {}
    title = (m.get("metadata") or {}).get("title") or it.get("relPath") or iid
    feed_url = (m.get("metadata") or {}).get("feedUrl")
    st["title"] = title
    held = set()
    for ep in m.get("episodes") or []:
        held |= keys(ep)
    first = "first" not in st
    if first:
        st["first"] = now
    had = set(st.get("had") or []) | held
    st["had"] = sorted(had)
    out = {"title": title, "asked": [], "put_back": False, "why": ""}
    if not feed_url:
        return out
    try:
        feed = shelf.feed(feed_url)
    except RuntimeError:
        feed = None
    if feed is None:
        st.setdefault("feed_down_since", now)
        st["feed_failed_at"] = now
    else:
        st.pop("feed_down_since", None)

    # Auto-download: on while it was on; off where Audiobookshelf turned it off after its feed failed. Off with the
    # feed answering all along is the person's choice, kept.
    if m.get("autoDownloadEpisodes"):
        st["auto"] = True
    elif st.get("auto") and now - st.get("feed_failed_at", 0) <= PUT_BACK_WITHIN:
        out["put_back"] = True
        if apply:
            shelf.auto_on(iid)
    else:
        st["auto"] = False

    if feed is None:
        if now - st["feed_down_since"] >= FEED_DOWN:
            out["why"] = "Feed not answering"
        return out

    undated = st.setdefault("undated", sorted(k for ep in feed if not ep.get("publishedAt") for k in keys(ep)) if first else [])
    since = max(ms(it.get("addedAt")), st["first"] - FIRST_LOOK_BACK)
    keep = int(m.get("maxEpisodesToKeep") or 0)
    window = feed[:keep] if keep > 0 else feed
    try:
        busy = {k for d in shelf.queued(iid) for k in (d.get("url"), d.get("guid")) if k}
    except RuntimeError:
        busy = set()
    tries = st.setdefault("tries", {})
    want, stuck = [], 0
    for ep in window:
        k = keys(ep)
        if not k or k & had or k & busy:
            continue
        at = ms(ep.get("publishedAt"))
        if (at and at < since) or (not at and k & set(undated)):
            continue
        tk = sorted(k)[0]
        t = tries.get(tk) or {"n": 0, "at": 0}
        if t["n"] >= TRIES:
            stuck += 1
            if now - t["at"] < DAILY:
                continue
        elif t["n"] and now - t["at"] < RETRY_AFTER:
            continue
        want.append((ep, tk, t))
    want = want[:MAX_ASK]
    if want and apply:
        shelf.download(iid, [ep for ep, _, _ in want])
    for ep, tk, t in want:
        if apply:
            tries[tk] = {"n": t["n"] + 1, "at": now}
        out["asked"].append(ep.get("title") or tk)
    # Arrived since: no longer tried.
    for tk in list(tries):
        if tk in had:
            del tries[tk]
    if stuck:
        out["why"] = "%s won't download" % words(stuck, "episode")
    return out


def words(n, one, many=None):
    return "%d %s" % (n, one if n == 1 else (many or one + "s"))


def tend(apply):
    conf = (mc.cfg("servers") or {}).get("audiobookshelf") or {}
    key = mc.secret("AUDIOBOOKSHELF_API_KEY")
    action = "tend" if apply else "status"
    if not conf.get("url") or not key:
        ui.say("Audiobookshelf isn't set up here, or has no API key (AUDIOBOOKSHELF_API_KEY): nothing to look at.")
        ui.result(action=action, ok=True, media="podcasts", podcasts=0, skipped=True)
        return
    shelf = Shelf(conf["url"], key)
    state = mc.load_state(STATE, {"podcasts": {}})
    now = time.time()
    try:
        ids = shelf.podcasts()
    except RuntimeError as e:
        raise mc.Expected("Audiobookshelf isn't answering at %s (%s): start it from Home, then try again." % (conf["url"], e))
    seen, fetched, put_back, behind = {}, [], [], []
    for iid in ids:
        st = state["podcasts"].get(iid) or {}
        try:
            r = look(shelf, iid, st, now, apply)
        except RuntimeError as e:
            ui.warn("Couldn't look at a podcast: %s" % e)
            continue
        seen[iid] = st
        if r["asked"]:
            fetched.append({"title": r["title"], "episodes": r["asked"]})
            ui.say("%s: %s %s" % (r["title"], "asked for" if apply else "would ask for", words(len(r["asked"]), "episode")))
        if r["put_back"]:
            put_back.append(r["title"])
            ui.say("%s: %s" % (r["title"], "auto-download back on" if apply else "would turn auto-download back on"))
        if r["why"]:
            behind.append({"title": r["title"], "why": r["why"]})
            ui.warn("%s: %s" % (r["title"], r["why"].lower() if r["why"][0].isupper() else r["why"]))
    if apply:
        state["podcasts"] = seen  # a podcast removed from Audiobookshelf leaves the record
        state["at"] = now
        mc.save_state(STATE, state)
    if not fetched and not put_back and not behind:
        ui.say("%s, all keeping up." % words(len(ids), "podcast"))
    ui.result(action=action, ok=True, media="podcasts", podcasts=len(ids), fetched=fetched, put_back=put_back, behind=behind)


def main():
    ap = mc.base_parser("podcasts.py", __doc__, ["status", "tend"])
    args = ap.parse_args()
    mc.load_settings(args.config, events=args.events)
    tend(apply=args.action == "tend")


if __name__ == "__main__":
    os.environ.setdefault("PYTHONIOENCODING", "utf-8")
    mc.run_main(main)
