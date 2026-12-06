"""
The media servers (Jellyfin, Plex, Audiobookshelf, Navidrome): a targeted refresh after a file moves.

Part of media_common, which imports it back: the engines use it as mc.<name>. It reaches
what media_common has through mc too, so a test that patches mc.<name> reaches every caller.
"""
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

import media_common as mc

ui = mc.ui


# ============================================================== media servers
class Servers:
    """Tells Plex, Jellyfin, Navidrome and Audiobookshelf about one changed path, so each refreshes
    that folder alone instead of scanning the whole library."""

    def __init__(self, conf=None):
        self.conf = conf if conf is not None else (mc.mo.config.CFG.get("servers") or {})
        self.sent = []

    @staticmethod
    def server_path(path, path_map):
        """This machine's path as the server sees it (its container's mounts), longest prefix first.
        A folder in the settings may be written through a link (~/Media for /Volumes/Hobbies, a
        Windows short name like RUNNER~1) while the engines work with real paths: each is tried
        both as written and as it resolves, on both sides."""
        s = str(path)
        forms = [s.replace("\\", "/")]
        real = mc._real(path).replace("\\", "/")
        if real != forms[0]:
            forms.append(real)
        pairs = []
        for host, inside in path_map or []:
            for h in {str(host).replace("\\", "/").rstrip("/"), mc._real(host).replace("\\", "/").rstrip("/")}:
                pairs.append((h, inside))
        for h, inside in sorted(pairs, key=lambda m: -len(m[0])):
            for norm in forms:
                a, b = (norm.lower(), h.lower()) if mc.IS_WINDOWS else (norm, h)  # E:\ and e:\ are one drive
                if a == b or a.startswith(b + "/"):
                    return inside.rstrip("/") + norm[len(h):]
        return forms[0] if not mc.IS_WINDOWS else s

    def ping(self, path, kind):
        """kind: music, movies, tv, audiobooks, books. Returns the servers told."""
        told = []
        for name in ("jellyfin", "plex", "navidrome", "audiobookshelf"):
            c = self.conf.get(name) or {}
            if not c.get("url") or kind not in (c.get("kinds") or []):
                continue
            try:
                getattr(self, "_" + name)(c, path, kind)
                told.append(name)
            except RuntimeError as e:
                ui.warn("Couldn't tell %s about %s: %s" % (name.title(), Path(path).name, e))
        self.sent.append({"path": str(path), "kind": kind, "told": told})
        return told

    def _jellyfin(self, c, path, kind):
        key = mc.secret(c.get("key_env") or "JELLYFIN_API_KEY")
        if not key:
            raise RuntimeError("no API key: make one in Jellyfin › Dashboard › API Keys, and put it in Settings › Jellyfin")
        p = self.server_path(path, c.get("path_map"))
        mc.http_json("POST", c["url"].rstrip("/") + "/Library/Media/Updated",
                  {"Updates": [{"Path": p, "UpdateType": "Modified"}]},
                  {"Authorization": 'MediaBrowser Token="%s"' % key, "X-Emby-Token": key})

    def _plex(self, c, path, kind):
        token = mc.secret(c.get("token_env") or "PLEX_TOKEN")
        if not token:
            raise RuntimeError("no token (PLEX_TOKEN)")
        base = c["url"].rstrip("/")
        p = self.server_path(path, c.get("path_map"))
        folder = p if Path(str(path)).is_dir() else p.rsplit("/", 1)[0]
        secs = mc.http_json("GET", base + "/library/sections", headers={"X-Plex-Token": token})
        dirs = ((secs or {}).get("MediaContainer") or {}).get("Directory") or []
        for d in dirs:
            for loc in d.get("Location") or []:
                root = (loc.get("path") or "").rstrip("/")
                if root and (folder == root or folder.startswith(root + "/")):
                    mc.http_json("GET", "%s/library/sections/%s/refresh?path=%s" % (base, d["key"], urllib.parse.quote(folder)),
                              headers={"X-Plex-Token": token})
                    return
        raise RuntimeError("no Plex library holds %s" % folder)

    def _navidrome(self, c, path, kind):
        # Subsonic's startScan without fullScan is Navidrome's quick scan: it reads only folders
        # whose contents changed, which is the path we just touched.
        user, pw = mc.secret("NAVIDROME_ADMIN_USER"), mc.secret("NAVIDROME_ADMIN_PASSWORD")
        if not (user and pw):
            raise RuntimeError("no admin login: put a Navidrome administrator's user name and password in Settings › Navidrome")
        q = mc.navidrome_auth(user, pw)
        r = mc.http_json("GET", c["url"].rstrip("/") + "/rest/startScan?" + q)
        st = ((r or {}).get("subsonic-response") or {}).get("status") if isinstance(r, dict) else None
        if st != "ok":
            raise RuntimeError("Navidrome didn't start the scan")

    def _audiobookshelf(self, c, path, kind):
        token = mc.secret(c.get("token_env") or "AUDIOBOOKSHELF_API_KEY")
        if not token:
            raise RuntimeError("no API key (AUDIOBOOKSHELF_API_KEY)")
        base, h = c["url"].rstrip("/"), {"Authorization": "Bearer " + token}
        p = self.server_path(path, c.get("path_map"))
        libs = (mc.http_json("GET", base + "/api/libraries", headers=h) or {}).get("libraries") or []
        for lib in libs:
            for f in lib.get("folders") or []:
                root = (f.get("fullPath") or "").rstrip("/")
                if root and (p == root or p.startswith(root + "/")):
                    mc.http_json("POST", base + "/api/libraries/%s/scan" % lib["id"], {}, h)
                    return
        raise RuntimeError("no Audiobookshelf library holds %s" % p)


def navidrome_auth(user, password, client="homelab-tidy"):
    import hashlib
    salt = "%x" % int(time.time() * 1000)
    tok = hashlib.md5((password + salt).encode()).hexdigest()
    return urllib.parse.urlencode({"u": user, "t": tok, "s": salt, "v": "1.16.1", "c": client, "f": "json"})
