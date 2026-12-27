"""navidrome-cleanup: Navidrome's full scan, waited for, then its missing entries removed."""
import time
import urllib.parse
from pathlib import Path

import media_common as mc
from music_tags import AUDIO_EXT
from music_tidy_common import music_lib, ui


# ============================================================== Navidrome: the guided cleanup, done for you
class Navidrome:
    def __init__(self, url):
        self.url = url.rstrip("/")
        self.user, self.pw = mc.secret("NAVIDROME_ADMIN_USER"), mc.secret("NAVIDROME_ADMIN_PASSWORD")
        if not (self.user and self.pw):
            mc.die("Navidrome's admin login isn't set.", "Add NAVIDROME_ADMIN_USER and NAVIDROME_ADMIN_PASSWORD in Settings.")
        self.token = None

    def subsonic(self, method, **params):
        q = mc.navidrome_auth(self.user, self.pw) + ("&" + urllib.parse.urlencode(params) if params else "")
        r = mc.http_json("GET", "%s/rest/%s?%s" % (self.url, method, q), timeout=60) or {}
        body = r.get("subsonic-response") or {}
        if body.get("status") != "ok":
            raise RuntimeError((body.get("error") or {}).get("message") or "Navidrome said no")
        return body

    def native(self, method, path, body=None):
        if not self.token:
            r = mc.http_json("POST", self.url + "/auth/login", {"username": self.user, "password": self.pw})
            self.token = (r or {}).get("token")
            if not self.token:
                raise RuntimeError("Navidrome refused the admin login")
        return mc.http_json(method, self.url + path, body, {"x-nd-authorization": "Bearer " + self.token}, timeout=120)


def still_there(entry, lib):
    """Whether the file of an entry Navidrome calls missing is in the library: Navidrome can't see it, and it isn't gone.
    Its path is the library's own in newer versions, and a whole one, as Navidrome's container has it, in older ones."""
    path, root = entry.get("path") or "", entry.get("libraryPath") or ""
    if root and path.startswith(root.rstrip("/") + "/"):
        path = path[len(root.rstrip("/")) + 1:]
    try:
        return bool(path) and (Path(path).is_file() if path.startswith("/") else (lib / path).is_file())
    except OSError:
        return True  # it can't be told: kept


def navidrome_cleanup(args):
    lib = music_lib(args)
    if not mc.walk_files(lib, AUDIO_EXT):  # an unplugged drive's empty folder: every entry would read as gone
        mc.die("No songs in %s, so nothing was removed." % lib, "Is the drive plugged in?")
    url = ((mc.cfg("servers") or {}).get("navidrome") or {}).get("url")
    if not url:
        mc.die("Navidrome isn't running in the homelab.")
    nd = Navidrome(url)
    ui.title("Navidrome", "tidy up after the swap")
    ui.step(1, 3, "Full scan")
    nd.subsonic("startScan", fullScan="true")
    count, started = 0, time.time()
    with ui.spinner("Navidrome is reading the library") as s:
        while time.time() - started < 6 * 3600:
            time.sleep(3)
            st = nd.subsonic("getScanStatus").get("scanStatus") or {}
            count = int(st.get("count") or 0)
            if not st.get("scanning"):
                break
        s.summary = "Scan done · %s songs found" % mc.fmt_n(count)
    ui.step(2, 3, "Missing entries")
    try:
        missing = nd.native("GET", "/api/missing?_start=0&_end=100000") or []
    except RuntimeError as e:
        if "404" in str(e):
            ui.warn("This Navidrome has no Missing Files list (it came in 0.55); update it, then run this again.")
            missing = None
        else:
            raise
    removed = 0
    gone = [m for m in missing or [] if not still_there(m, lib)]
    seen = len(missing or []) - len(gone)
    if seen * 2 > len(missing or []):
        # An entry gone takes its plays, stars and places in playlists with it.
        mc.die("Navidrome can't see %s songs that are on the drive, so nothing was removed." % mc.fmt_n(seen), "Restart Navidrome, then try again.")
    if gone:
        ids = [m["id"] for m in gone if m.get("id")]
        for i in range(0, len(ids), 200):
            nd.native("DELETE", "/api/missing?" + urllib.parse.urlencode([("id", x) for x in ids[i:i + 200]]))
            removed += len(ids[i:i + 200])
        ui.ok("Removed %s missing entries: old paths, not lost songs" % mc.fmt_n(removed))
    elif missing is not None:
        ui.ok("No missing entries")
    ui.step(3, 3, "Artwork")
    ui.say("Covers refresh on their own; a browser that shows a blank record needs a hard refresh.")
    ui.result(action="navidrome-cleanup", ok=True, songs=count, removed=removed)
