"""Docker, for the music organizer: which containers use the library, pausing them while files move, and
keeping the computer awake meanwhile.
"""

import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

from music_ui import ui


def keep_awake():
    """Stop a Mac from sleeping while this runs (the same as running it under caffeinate -i)."""
    if sys.platform == "darwin" and shutil.which("caffeinate") and not os.environ.get("HOMELAB_MEDIA_IN_CONTAINER"):
        try:
            subprocess.Popen(["caffeinate", "-i", "-w", str(os.getpid())],
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        except OSError:
            pass


# ============================================================== docker
def docker_ok():
    if os.environ.get("HOMELAB_MEDIA_IN_CONTAINER") or not shutil.which("docker"):
        return False
    try:
        return subprocess.run(["docker", "info"], capture_output=True, timeout=20).returncode == 0
    except Exception:
        return False


def docker(*args, timeout=180):
    r = subprocess.run(["docker"] + list(args), capture_output=True, text=True, timeout=timeout)
    if r.returncode != 0:
        raise RuntimeError("docker %s: %s" % (args[0], (r.stderr or r.stdout).strip()[-300:]))
    return r.stdout


def list_containers():
    rows = []
    for line in docker("ps", "-a", "--format", "{{.Names}}\t{{.Image}}\t{{.State}}").splitlines():
        p = line.split("\t")
        if len(p) >= 3:
            rows.append({"name": p[0], "image": p[1], "running": p[2].strip() == "running"})
    return rows


def unhost(p, windows=os.name == "nt"):
    """A mount's folder as this machine names it. Docker Desktop on a Mac sometimes reports
    /host_mnt/Users/...; on Windows it reports M:\\music as /run/desktop/mnt/host/m/music (or
    /host_mnt/m/music), which never matched the library, so nothing was paused."""
    p = p or ""
    if windows:
        m = re.match(r"^(?:/run/desktop/mnt/host|/host_mnt|/mnt)/([a-zA-Z])(/.*)?$", p)
        return "%s:%s" % (m.group(1).upper(), m.group(2) or "/") if m else p
    return re.sub(r"^/host_mnt(?=/)", "", p)


def inspect_container(name):
    data = json.loads(docker("inspect", name))[0]
    env = dict(e.split("=", 1) for e in ((data.get("Config") or {}).get("Env") or []) if "=" in e)
    mounts = [(unhost(m.get("Source")), (m.get("Destination") or "").rstrip("/") or "/", m.get("Type") or "")
              for m in data.get("Mounts") or []]
    return {"env": env, "mounts": mounts, "image_ref": (data.get("Config") or {}).get("Image") or ""}


def host_path(info, inside):
    """Where a folder inside a container lives on this machine (None for Docker-managed volumes)."""
    best = None
    for src, dst, typ in info["mounts"]:
        if inside == dst or inside.startswith(dst + "/"):
            if best is None or len(dst) > len(best[1]):
                best = (src, dst, typ)
    if not best or best[2] == "volume":
        return None
    return Path(best[0] + inside[len(best[1]):])


def overlaps(a, b, windows=os.name == "nt"):
    a, b = str(a).rstrip("/"), str(b).rstrip("/")
    if windows:  # M:\Music and m:/music are one folder there
        a, b = a.replace("\\", "/").rstrip("/").lower(), b.replace("\\", "/").rstrip("/").lower()
    return a == b or a.startswith(b + "/") or b.startswith(a + "/")


def containers_using(library, setting):
    """Containers to pause while a library changes: every one whose folders include it ("auto"),
    or the names listed in the settings."""
    if not setting or not docker_ok():
        return []
    out = []
    for c in list_containers():
        if isinstance(setting, list) and c["name"] not in setting:
            continue
        try:
            info = inspect_container(c["name"])
        except Exception:
            continue
        if setting == "auto" and not any(t == "bind" and src and overlaps(src, library)
                                         for src, _, t in info["mounts"]):
            continue
        c.update(info)
        out.append(c)
    if isinstance(setting, list):
        missing = set(setting) - {c["name"] for c in out}
        for n in sorted(missing):
            ui.warn("No container called %s; skipping it." % n)
    return out


class Paused:
    """with Paused(containers): ...  stops the running ones, always starts them again afterwards."""
    def __init__(self, conts):
        self.conts, self.stopped = conts, []

    def __enter__(self):
        for c in self.conts:
            if c.get("running"):
                with ui.spinner("Stopping %s" % c["name"]) as s:
                    docker("stop", c["name"])
                    s.summary = "Stopped %s" % c["name"]
                self.stopped.append(c)
        return self

    def __exit__(self, exc_type, exc, tb):
        for c in self.stopped:
            try:
                docker("start", c["name"])
                ui.ok("Started %s again" % c["name"])
            except Exception as e:
                ui.warn("Couldn't start %s again (%s). Start it with: docker start %s" % (c["name"], e, c["name"]))
        return False


def announce_pause(conts, when):
    running = [c for c in conts if c.get("running")]
    if running:
        ui.say()
        ui.say("These will be stopped %s and started again after:" % when)
        for c in running:
            ui.say("  • %s" % c["name"])
