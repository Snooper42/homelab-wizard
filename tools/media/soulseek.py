"""Soulseek through slskd: whole copies of an album people share, and one person's songs fetched. The address and
the downloads folder come from the settings (soulseek), the key from the environment (SLSKD_API_KEY)."""
import os
import re
import time
import unicodedata
import urllib.parse
from collections import defaultdict
from pathlib import Path

import media_common as mc

POLL = 3            # seconds between looks at slskd
SEARCH_WAIT = 60    # a search ends by itself in about 15
STALLED = 240       # seconds without a byte before the next person is asked; half of it before the first byte
LONGEST = 3600      # one person's whole album
GOOD_EXT = (".mp3", ".m4a")
LEAST_KBPS = 190
LENGTH_APART = 8    # a clean and an explicit cut of one song differ by a few seconds at most
# Copies that aren't the album: said in a folder's or a song's name, unless the album's own name says it too.
NOT_IT = re.compile(r"(?i)\b(clean|censored|edited|radio edits?|instrumentals?|karaoke|a ?cc?app?ell?as?|slowed|sped up|"
                    r"nightcore|chopped|screwed|8d|tribute|covers?)\b")
BRACKETS = re.compile(r"[(\[].*?[)\]]")


def words(s):
    return " ".join(re.findall(r"[^\W_]+", mc.nfc(s).lower().replace("\u2019", "").replace("'", "")))


def ask(method, path, body=None):
    url = "%s/api/v0/%s" % (mc.cfg("soulseek", "url").rstrip("/"), path)
    try:
        return mc.http_json(method, url, body, headers={"X-API-Key": mc.secret("SLSKD_API_KEY")}, timeout=60)
    except RuntimeError as e:
        said = str(e)
        if "answered 401" in said or "answered 403" in said:
            raise mc.Expected("slskd turned down its key. Restart slskd, then try again.")
        if "answered 409" in said:
            raise mc.Expected("slskd isn't signed in to Soulseek. Check its sign-in in Settings › slskd.")
        if said.startswith("can't reach"):
            raise mc.Expected("slskd isn't answering. Is it running?")
        raise


def ready():
    if not mc.cfg("soulseek", "url") or not mc.secret("SLSKD_API_KEY"):
        mc.die("Soulseek isn't set up.", "Install slskd first.")
    ask("GET", "application")


def _search(text, fewest):
    job = ask("POST", "searches", {"searchText": text, "searchTimeout": 15000, "responseLimit": 250, "fileLimit": 20000,
                                   "minimumResponseFileCount": fewest})
    here = "searches/%s" % urllib.parse.quote(str(job["id"]), safe="")
    try:
        end = time.time() + SEARCH_WAIT
        while time.time() < end and "Completed" not in str((ask("GET", here) or {}).get("state")):
            time.sleep(min(POLL, 2))
        time.sleep(min(POLL, 1))
        return ask("GET", here + "/responses") or []
    finally:
        try:
            ask("DELETE", here)
        except RuntimeError:
            pass


def _queries(artist, album):
    """What to look for: the names without what's in brackets or words with an apostrophe (Soulseek matches those badly)."""
    def lean(s):
        return " ".join(w for w in re.findall(r"[^\W_]+(?:['\u2019][^\W_]+)?", s) if "'" not in w and "\u2019" not in w)
    core = BRACKETS.sub(" ", album).strip() or album
    base = lean(artist) + " " + (lean(core) or words(core))
    flat = "".join(c for c in unicodedata.normalize("NFKD", base) if not unicodedata.combining(c))
    return list(dict.fromkeys([base, flat, flat + " explicit"]))


def _match(tracks, songs):
    """Each track with the shared song that is it, by name and length, or by number and a closer length; None unless all are there."""
    pick, used = {}, set()
    for t in tracks:
        want, best = words(BRACKETS.sub(" ", t["title"])) or words(t["title"]), None
        for s in songs:
            if s["name"] in used:
                continue
            off = abs(s["len"] - t["len"]) if s["len"] else None
            named, numbered = " %s " % want in s["words"], t["n"] in s["numbers"]
            if named and (off is None or off <= LENGTH_APART) or numbered and off is not None and off <= 3:
                rank = (named, numbered, -(off or 0))
                if best is None or rank > best[0]:
                    best = (rank, s)
        if not best:
            return None
        used.add(best[1]["name"])
        pick[t["p"]] = best[1]
    if len({os.path.splitext(s["name"])[1].lower() for s in pick.values()}) != 1:
        return None
    return pick


def offers(artist, album, tracks):
    """(whole copies people share, best first; how many people answered at all). tracks: [{p, title, n, len}]. A copy
    is {user, folder, files: {p: file}, says: whether its names say explicit}."""
    folders, answers = defaultdict(dict), 0
    for text in _queries(artist, album):
        said = _search(text, min(3, len(tracks)))
        answers += len(said)
        for who in said:
            for f in who.get("files") or []:
                d, _, name = f["filename"].rpartition("\\")
                if re.search(r"(?i)\\(cd|disc|disk)[ _.-]*\d+[^\\]*$", d):
                    d = d.rpartition("\\")[0]
                folders[who["username"], d][f["filename"]] = (name, f, who)
    fine = words(BRACKETS.sub(" ", album + " " + " ".join(t["title"] for t in tracks)))

    def wrong(s):
        return any(m.group(0).lower() not in fine for m in NOT_IT.finditer(s))
    out = []
    for (user, d), files in folders.items():
        tail = "\\".join(d.split("\\")[-2:])
        if wrong(tail):
            continue
        songs = []
        for full, (name, f, _) in files.items():
            stem, ext = os.path.splitext(name)
            long = f.get("length") or 0
            rate = f.get("bitRate") or (f["size"] * 8 / long / 1000 if long else 0)
            if ext.lower() in GOOD_EXT and rate >= LEAST_KBPS and not f.get("isLocked") and not wrong(stem):
                songs.append({"name": full, "words": " %s " % words(stem), "len": long, "rate": rate, "file": f,
                              "numbers": {int(n) for n in re.findall(r"(?<!\d)\d{1,2}(?!\d)", stem)}})
        pick = _match(tracks, songs)
        if not pick:
            continue
        who = next(iter(files.values()))[2]
        says = "explicit" in words(tail + " " + " ".join(s["words"] for s in pick.values())).split()
        rate = min(sum(s["rate"] for s in pick.values()) / len(pick), 320)
        rank = (says, bool(who.get("hasFreeUploadSlot")), -(min(who.get("queueLength") or 0, 50) // 10), rate // 32,
                who.get("uploadSpeed") or 0)
        out.append((rank, {"user": user, "folder": d, "says": says, "files": {p: s["file"] for p, s in pick.items()}}))
    return [o for _, o in sorted(out, key=lambda x: x[0], reverse=True)], answers


class Fetch:
    """with Fetch(copy) as got: got.songs is {p: the whole song in downloads}, or None when this person didn't send
    them all. Leaving takes away what it downloaded that is still there, and nothing that was there before."""
    def __init__(self, copy, note=lambda done, total: None):
        self.copy, self.note, self.songs = copy, note, None
        self.home = Path(mc.cfg("soulseek", "downloads"))
        self.who = "transfers/downloads/" + urllib.parse.quote(copy["user"], safe="")
        self.names = {f["filename"] for f in copy["files"].values()}

    def _here(self):
        out = defaultdict(list)
        for p in mc.walk_files(self.home):
            try:
                out[p.stat().st_size, mc.name_key(p.name)].append(p)
            except OSError:
                pass
        return out

    def _mine(self):
        got = ask("GET", self.who) or {}
        return {f["filename"]: f for d in got.get("directories") or [] for f in d.get("files") or []
                if f["filename"] in self.names}

    @staticmethod
    def _key(f):
        return f["size"], mc.name_key(f["filename"].rpartition("\\")[2])

    def __enter__(self):
        if not self.home.is_dir():
            mc.die("slskd's downloads folder isn't there: %s" % self.home, "Is the drive plugged in?")
        self.before = {p for ps in self._here().values() for p in ps}
        try:
            if self._download():
                here, songs = self._here(), {}
                for p, f in self.copy["files"].items():
                    hit = sorted(here.get(self._key(f), []), key=lambda x: x in self.before)
                    if not hit:
                        songs = None
                        break
                    songs[p] = hit[0]
                self.songs = songs
        except BaseException:
            self.__exit__(None, None, None)
            raise
        return self

    def _download(self):
        try:
            ask("POST", self.who, [{"filename": f["filename"], "size": f["size"]} for f in self.copy["files"].values()])
            start = moved = time.time()
            last = -1
            while time.time() - moved < (STALLED if last > 0 else STALLED / 2) and time.time() - start < LONGEST:
                now = self._mine()
                states = [str(x.get("state")) for x in now.values()]
                if len(now) == len(self.names) and all("Succeeded" in s for s in states):
                    return True
                if any("Completed" in s and "Succeeded" not in s for s in states):
                    return False
                sent = sum(x.get("bytesTransferred") or 0 for x in now.values())
                if sent != last:
                    last, moved = sent, time.time()
                self.note(sum("Succeeded" in s for s in states), len(self.names))
                time.sleep(POLL)
            return False
        except mc.Expected:
            raise
        except RuntimeError:
            return False  # this person can't be asked: gone offline, or their share changed
        finally:
            self._forget()

    def _forget(self):
        """Off slskd's list; what isn't whole is called off."""
        try:
            for f in self._mine().values():
                there = "%s/%s?remove=" % (self.who, f["id"])
                for turn in ("true",) if "Completed" in str(f.get("state")) else ("false", "true"):
                    try:
                        ask("DELETE", there + turn)
                    except mc.Expected:
                        raise
                    except RuntimeError:
                        pass
        except RuntimeError:
            pass

    def __exit__(self, *_):
        here = self._here()
        for f in self.copy["files"].values():
            for p in here.get(self._key(f), []):
                if p in self.before:
                    continue
                try:
                    p.unlink()
                    if p.parent != self.home:
                        p.parent.rmdir()  # only once it's empty
                except OSError:
                    pass
        return False
