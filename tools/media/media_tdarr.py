"""
Tdarr's API: its workers and pace, the videos it has staged, and the work folders a stopped job leaves behind.

Part of media_common, which imports it back: the engines use it as mc.<name>. It reaches
what media_common has through mc too, so a test that patches mc.<name> reaches every caller.
"""
import os
import shutil
import time
from pathlib import Path, PurePosixPath

import media_common as mc


# ============================================================== Tdarr
def tdarr(url):
    """Tdarr at url, with the homelab's key or login for it (from the environment, never a command line)."""
    return mc.Tdarr(url, mc.secret("TDARR_API_KEY"), mc.secret("TDARR_USER"), mc.secret("TDARR_PASSWORD"))


# How many videos Tdarr shrinks at once, by Library's pace (TIDY_TDARR_PACE): gentle, one, which leaves the
# computer for everything else; fast, two (a 16GB Mac's memory).
PACES = {"gentle": 1, "fast": 2}


def tdarr_pace():
    """Library's pace for Tdarr (settings: tdarr.pace): fast, unless gentle (two)."""
    return "gentle" if str(mc.cfg("tdarr", "pace") or "").strip().lower() == "gentle" else "fast"


def pace_tdarr(td, apply=True):
    """Tdarr's nodes set to Library's pace; [(node name, how many it had)] for the nodes changed."""
    tconf = mc.cfg("tdarr") or {}
    return td.pace_workers(bool(tconf.get("gpu")), mc.PACES[mc.tdarr_pace()], apply)


def pace_words(n):
    return {1: "one video at a time", 2: "two videos at a time"}.get(n, "%s videos at a time" % mc.fmt_n(n))


class Tdarr:
    """Tdarr's server API. The engines hand it files and read back its verdicts; Tdarr's own queue
    and its nodes' worker limits decide how many transcode at once."""
    DONE = {"Transcode success"}
    FAILED = {"Transcode error", "Error"}
    SKIPPED = {"Not required"}

    # Tdarr asks for a sign-in (its accounts, on since 2.4x): said plainly, with where the login goes.
    SIGN_IN = ("Tdarr asks for a sign-in: put your Tdarr user name and password in Settings › Library "
               "(TDARR_USER and TDARR_PASSWORD), then try again")

    def __init__(self, url, api_key="", user="", password=""):
        self.url = (url or "").rstrip("/")
        self.headers = {"x-api-key": api_key} if api_key else {}
        self.user, self.password = user, password

    def _sign_in(self):
        """Signs in with the homelab's Tdarr login; its token goes with every call after."""
        try:
            got = mc.http_json("POST", self.url + "/api/v2/public/auth/login",
                            {"username": self.user, "password": self.password}, timeout=15)
        except RuntimeError as e:
            if "answered 4" in str(e):
                raise mc.Expected("Tdarr refused TDARR_USER and TDARR_PASSWORD: check them in Settings › Library")
            raise
        token = got.get("token") if isinstance(got, dict) else None
        if not token:
            raise mc.Expected("Tdarr's sign-in gave no token: check TDARR_USER and TDARR_PASSWORD in Settings › Library")
        self.headers["Authorization"] = "Bearer " + token

    def _call(self, method, path, body=None, timeout=60):
        """One call to Tdarr, signed in first when it asks and the homelab has a login for it."""
        for attempt in (0, 1):
            try:
                return mc.http_json(method, self.url + path, body, self.headers, timeout=timeout)
            except RuntimeError as e:
                if str(e).startswith("can't reach"):
                    # Tdarr isn't running (stopped, paused on battery, or out of memory): said plainly.
                    raise mc.Expected("Tdarr isn't answering at %s: start it from Home (Tdarr), then try again. "
                                   "What's with it stays in its queue" % self.url)
                if "answered 401" not in str(e):
                    raise
                if attempt == 0 and self.user and self.password and "Authorization" not in self.headers:
                    self._sign_in()
                    continue
                raise mc.Expected(self.SIGN_IN)

    def _post(self, path, data, timeout=60):
        return self._call("POST", path, {"data": data}, timeout=timeout)

    def ok(self):
        """Whether Tdarr answers at all: one asking for a sign-in is there."""
        try:
            mc.http_json("GET", self.url + "/api/v2/status", headers=self.headers, timeout=10)
            return True
        except RuntimeError as e:
            return "answered 401" in str(e) or "answered 403" in str(e)

    def libraries(self):
        return self._post("/api/v2/cruddb", {"collection": "LibrarySettingsJSONDB", "mode": "getAll"}) or []

    def nodes(self):
        try:
            return self._call("GET", "/api/v2/get-nodes", timeout=15) or {}
        except mc.Expected:
            raise
        except RuntimeError:
            return {}

    def busy(self):
        """Whether any of Tdarr's nodes is working on a file now; None when Tdarr doesn't answer (stopped,
        paused on battery) and so can't say."""
        try:
            nodes = self._call("GET", "/api/v2/get-nodes", timeout=15)
        except (mc.Expected, RuntimeError):
            return None
        for node in (nodes.values() if isinstance(nodes, dict) else ()):
            if isinstance(node, dict) and node.get("workers"):
                return True
        return False

    def pace_workers(self, gpu, want, apply=True):
        """Each node's transcode workers set to want, Library's pace (gentle or fast, pace_workers below)
        in place of Tdarr's own numbers: a new Tdarr's node starts with none, and does nothing then.
        Raised on the graphics card when there is one, else the processor; lowered from the other kind
        first. Tdarr moves a limit one at a time (alter-worker-limit), and a video it is on when its limit
        is lowered is finished, not stopped (two on, lowered to one, on a real Tdarr 3.11, Dec 3).
        [(node name, how many it had)] for the nodes changed."""
        kind = "transcodegpu" if gpu else "transcodecpu"
        other = "transcodecpu" if gpu else "transcodegpu"
        changed = []
        nodes = self.nodes()
        for nid, node in (nodes.items() if isinstance(nodes, dict) else ()):
            if not isinstance(node, dict):
                continue
            limits = node.get("workerLimits") or {}
            if not isinstance(limits, dict):
                continue
            have = {k: max(int(limits.get(k) or 0), 0) for k in (kind, other)}
            had = have[kind] + have[other]
            if had == want:
                continue
            changed.append((node.get("nodeName") or nid, had))
            if not apply:
                continue
            for _ in range(want - had):
                self._post("/api/v2/alter-worker-limit", {"nodeID": nid, "process": "increase", "workerType": kind})
            for _ in range(had - want):
                lower = other if have[other] else kind
                self._post("/api/v2/alter-worker-limit", {"nodeID": nid, "process": "decrease", "workerType": lower})
                have[lower] -= 1
        return changed

    def staged(self):
        """What Tdarr holds in its Staging section (StagedJSONDB, read from a real Tdarr 3.11): the list,
        or None when it can't be read (it doesn't answer, or an older Tdarr without it)."""
        try:
            got = self._post("/api/v2/cruddb", {"collection": "StagedJSONDB", "mode": "getAll"}, timeout=15)
        except (mc.Expected, RuntimeError):
            return None
        return got if isinstance(got, list) else None

    def requeue_staged(self, row):
        """Sends one staged video back to Tdarr's queue, as its page's Requeue does (Staged Files, the
        row's menu: verdict reset to /api/v2/transcode-user-verdict, read from Tdarr 3.11's page). Its row
        leaves Staging and Tdarr shrinks it again; with its original gone, Tdarr records an error and
        the row goes all the same (tried on a real Tdarr 3.11, Dec 3)."""
        return self._post("/api/v2/transcode-user-verdict", {"obj": row, "verdict": "reset"})

    def accept_staged(self, row):
        """Accepts one staged video, as its page's Accept (and, on a Copy failed, Retry copy) does: verdict
        accept to /api/v2/transcode-user-verdict. Its row says accepted while Tdarr puts its copy in the
        output folder, then leaves Staging, and the video's record says Transcode success; a copy it
        can't put in place turns the row Copy failed again (tried on a real Tdarr 3.11, Dec 3)."""
        return self._post("/api/v2/transcode-user-verdict", {"obj": row, "verdict": "accept"})

    def accept_transcodes(self, apply=True):
        """Tdarr keeps each finished video in its Staging section until someone accepts it on its page
        (Auto accept successful transcodes, off in a new Tdarr: autoAcceptTranscodes, checked against
        3.11). Tidy Up waits for Tdarr's verdict, which a staged video never gets: a real Mac had
        191 staged and 618 waiting for weeks. Turned on; whether it was off."""
        doc = self._post("/api/v2/cruddb", {"collection": "SettingsGlobalJSONDB", "mode": "getById",
                                            "docID": "globalsettings"})
        if not isinstance(doc, dict) or doc.get("autoAcceptTranscodes") is True:
            return False
        if apply:
            self._post("/api/v2/cruddb", {"collection": "SettingsGlobalJSONDB", "mode": "update",
                                          "docID": "globalsettings", "obj": {"autoAcceptTranscodes": True}})
        return True

    def queue(self, library_id, paths):
        """Add files to a library's queue (Tdarr runs its plugin stack on each, in its own order). A list
        of files is handed as Tdarr's own folder watcher hands them: Tdarr 3 reads none of a list sent
        as scanFindNew, and still answers OK (tried against 3.06, Nov 6)."""
        return self._post("/api/v2/scan-files", {"scanConfig": {"dbID": library_id, "arrayOrPath": list(paths),
                                                               "mode": "scanFolderWatcher"}})

    def requeue(self, path):
        return self._post("/api/v2/cruddb", {"collection": "FileJSONDB", "mode": "update", "docID": path,
                                            "obj": {"TranscodeDecisionMaker": "Queued"}})

    def status(self, path):
        """Tdarr's verdict for one file: Queued, Transcode success, Transcode error, Not required, or None."""
        doc = self._post("/api/v2/cruddb", {"collection": "FileJSONDB", "mode": "getById", "docID": path})
        if not isinstance(doc, dict):
            return None
        return doc.get("TranscodeDecisionMaker") or None


# Tdarr's own work folders in its cache: one a job, holding the copy being made. Tdarr removes one when
# its job ends, but not when Tdarr is stopped mid-video (by the battery saver, an update, a restart): each
# such job leaves a copy as large as the video behind (33 of them, 81 GB, on one Mac).
TDARR_WORKDIR = "tdarr-workDir"
# A work folder nothing has written to for this long belongs to no running job: a transcode writes its
# copy all the time.
LEFTOVER_AFTER = 2 * 3600


def _newest(folder):
    """When anything in folder was last written, the folder itself included; links aren't followed."""
    newest = folder.lstat().st_mtime
    for dirpath, dirs, files in os.walk(str(folder)):
        for name in dirs + files:
            try:
                newest = max(newest, os.lstat(os.path.join(dirpath, name)).st_mtime)
            except OSError:
                pass
    return newest


def _size(folder):
    total = 0
    for dirpath, _, files in os.walk(str(folder)):
        for name in files:
            try:
                total += os.lstat(os.path.join(dirpath, name)).st_size
            except OSError:
                pass
    return total


# Tdarr's word for a staged video whose finished copy couldn't be put in place ("Copy failed" on its
# page), and for one a worker is still making (read from a real Tdarr 3.11's StagedJSONDB, Dec 3).
COPY_FAILED = "copyFailed"
STILL_MAKING = "processing"
# A finished video waiting to be accepted, and one accepted whose copy is being put in place (Dec 3).
STAGED_DONE = "transcodeSuccess"
COPYING = "accepted"


def staged_copy_there(row, cache):
    """Whether a staged video's finished copy is still in Tdarr's cache (cache, this machine's folder for
    it): Tdarr names it inside its work folder (/temp/tdarr-workDir2-<job>/<name>.mkv), found here under
    the cache folder. None when it can't say: no copy named, no cache folder, or a path not Tdarr's."""
    copy = (row.get("lastCompletedCacheFile") or {}).get("file") if isinstance(row, dict) else None
    root = Path(cache) if cache else None
    if not copy or not isinstance(copy, str) or not root or not root.is_dir():
        return None
    parts = PurePosixPath(copy.replace("\\", "/")).parts
    for i, part in enumerate(parts):
        if part.startswith(mc.TDARR_WORKDIR):
            if ".." in parts[i:]:
                return None
            return root.joinpath(*parts[i:]).exists()
    return None


def staged_lost(row, cache):
    """A staged video Tdarr says it couldn't copy into place (Copy failed), with no copy left to try again:
    accepting it brings nothing back, and Tdarr's record of it says Queued for as long as it stays."""
    return isinstance(row, dict) and row.get("status") == mc.COPY_FAILED and mc.staged_copy_there(row, cache) is not True


def staged_dead(row, cache):
    """A staged row that holds no copy: lost (above), or finished with its copy gone from the cache. One a
    worker is still making is never dead."""
    if not isinstance(row, dict) or row.get("status") == mc.STILL_MAKING:
        return False
    return mc.staged_lost(row, cache) or mc.staged_copy_there(row, cache) is False


def clear_tdarr_leftovers(td, cache=None, now=None):
    """Removes Tdarr's work folders (tdarr-workDir*) in its cache that nothing has written to for
    LEFTOVER_AFTER, unless one of Tdarr's nodes is working on a file now. Only those folders: nothing
    else in the cache, nothing through a link. How many were removed, and the bytes they held.

    A finished video waiting in Tdarr's Staging section to be accepted lies in a work folder nothing
    writes to either: removed, it left "Copy failed" when accepted (films and
    episodes, each shrunk for nothing). So none is removed while Tdarr has anything
    staged, nor when it can't say (it doesn't answer): they go once its Staging holds none whose copy is
    still there. A row whose copy is gone (Copy failed, about 180 on one Mac) holds
    nothing to keep, so it doesn't hold the clearing for good."""
    cache = mc.cfg("tdarr", "cache") if cache is None else cache
    root = Path(cache) if cache else None
    if not root or not root.is_dir():
        return 0, 0
    if td is None or td.busy() is not False:
        return 0, 0
    staged = td.staged()
    if staged is None or any(not mc.staged_dead(r, root) for r in staged):
        return 0, 0
    now = time.time() if now is None else now
    count, freed = 0, 0
    for d in sorted(root.iterdir()):
        if not d.name.startswith(mc.TDARR_WORKDIR) or d.is_symlink() or not d.is_dir():
            continue
        try:
            if now - mc._newest(d) < mc.LEFTOVER_AFTER:
                continue
            size = mc._size(d)
            shutil.rmtree(str(d))
        except OSError:
            continue
        count, freed = count + 1, freed + size
    return count, freed


def plugin_stack(gpu, keep_langs, target="hevc"):
    """The space-saving plugin stack the homelab gives its Tdarr libraries: HEVC (or AV1) video on the
    GPU when there is one, foreign audio and subtitles stripped, streams in a tidy order."""
    langs = ",".join(keep_langs or ["eng"])
    transcode = {
        ("hevc", True): ("Tdarr_Plugin_MC93_Migz1FFMPEG", {"container": "mkv", "bitrate_cutoff": "",
                                                          "enable_10bit": "true", "force_conform": "true"}),
        ("hevc", False): ("Tdarr_Plugin_MC93_Migz1FFMPEG_CPU", {"container": "mkv", "bitrate_cutoff": "",
                                                               "enable_10bit": "true", "force_conform": "true"}),
        ("av1", True): ("Tdarr_Plugin_00td_action_transcode", {"target_codec": "av1", "container": "mkv"}),
        ("av1", False): ("Tdarr_Plugin_00td_action_transcode", {"target_codec": "av1", "container": "mkv"}),
    }[(target, bool(gpu))]
    return [
        {"id": "Tdarr_Plugin_MC93_Migz6OrderStreams", "InputsDB": {}},
        {"id": "Tdarr_Plugin_MC93_Migz3CleanAudio", "InputsDB": {"language": langs, "commentary": "true",
                                                                 "tag_language": "eng"}},
        {"id": "Tdarr_Plugin_MC93_Migz4CleanSubs", "InputsDB": {"language": langs, "commentary": "true"}},
        {"id": "Tdarr_Plugin_MC93_Migz5ConvertAudio", "InputsDB": {"aac_stereo": "true", "downmix": "false"}},
        {"id": transcode[0], "InputsDB": transcode[1]},
    ]


def plugins_in_step(have, want):
    """have, a Tdarr library's plugins, with want's languages and video codec; None when it has them already.
    The rest is left as it is: a plugin someone added, took out, turned off or moved stays so."""
    langs = {p["id"]: p["InputsDB"]["language"] for p in want if "language" in p["InputsDB"]}
    video = want[-1]
    ours = {"Tdarr_Plugin_MC93_Migz1FFMPEG": "hevc", "Tdarr_Plugin_MC93_Migz1FFMPEG_CPU": "hevc",
            "Tdarr_Plugin_00td_action_transcode": ""}
    target = video["InputsDB"].get("target_codec") or "hevc"
    out, changed = [], False
    for p in have:
        inputs = p.get("InputsDB") or {}
        if p.get("id") in langs and inputs.get("language") != langs[p["id"]]:
            p, changed = dict(p, InputsDB=dict(inputs, language=langs[p["id"]])), True
        elif p.get("id") in ours and (ours[p["id"]] or inputs.get("target_codec")) != target:
            p, changed = dict(p, id=video["id"], InputsDB=dict(video["InputsDB"])), True
        out.append(p)
    return out if changed else None


def tdarr_in_step(td, lib_id):
    """The languages kept and the video codec (Settings › Library) in Tdarr's library too, when they were changed after
    it was made. Whether they were."""
    conf = mc.cfg("tdarr") or {}
    if not lib_id:
        return False
    have = next((l for l in td.libraries() if isinstance(l, dict) and l.get("_id") == lib_id), None)
    if not have or not have.get("pluginIDs"):
        return False
    plugins = plugins_in_step(have["pluginIDs"], plugin_stack(bool(conf.get("gpu")), mc.cfg("video", "keep_languages"),
                                                             (conf.get("codec") or "hevc").lower()))
    if plugins is None:
        return False
    td._post("/api/v2/cruddb", {"collection": "LibrarySettingsJSONDB", "mode": "update", "docID": lib_id,
                                "obj": {"pluginIDs": plugins}})
    return True
