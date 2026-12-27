"""Getting beets: its one-time setup (a venv, or a beets image already in Docker), and where it runs.
"""

import contextlib
import hashlib
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

import music_config as config
from music_ui import die, ui
from music_config import me, reports_dir, SCRIPT
from music_docker import docker_ok, list_containers


# ============================================================== bootstrap
def bootstrap():
    """Make sure beets is importable; inside a beets container use the existing install."""
    if os.environ.get("MUSIC_CLEANUP_CHILD") == "1":
        return
    try:
        import beets  # noqa: F401
        import mediafile  # noqa: F401
        return  # beets already here (e.g. a beets container)
    except ImportError:
        pass
    beet = shutil.which("beet")  # beets installed under another interpreter?
    if beet:
        try:
            first = open(beet, "rb").readline().decode("utf-8", "ignore")
            if first.startswith("#!"):
                py = first[2:].strip().split()[0]
                if py.endswith("env"):
                    py = shutil.which(first[2:].strip().split()[1]) or py
                if os.path.exists(py) and subprocess.run(
                        [py, "-c", "import beets, mediafile"], capture_output=True).returncode == 0:
                    relaunch(py)
        except OSError:
            pass
    if os.environ.get("HOMELAB_MEDIA_IN_CONTAINER"):
        die("This Docker image doesn't have beets in it.",
            'Set "beets_image" to a beets image (e.g. lscr.io/linuxserver/beets), or "engine": "local".')
    venv = Path.home() / ".music-cleanup" / "venv"
    py = venv / ("Scripts/python.exe" if os.name == "nt" else "bin/python")
    check = [str(py), "-c", "import beets, mediafile, requests, pylast"]
    # A venv on a Python with no pins any more (3.10: no Pillow without known holes) is made again on a newer one.
    fresh = not py.exists() or not beets_pins(venv_python_version(venv)).exists()
    maker, version = pinned_python() if fresh else (None, venv_python_version(venv))
    if not version:
        die("Music needs Python %s (found %d.%d)." % ((pinned_pythons(),) + sys.version_info[:2]), newer_python())
    # Only the versions pinned for the venv's Python, each checked against its hashes (N28).
    pins = beets_pins(version)
    pinned = hashlib.sha256(pins.read_bytes()).hexdigest()
    mark = venv / "homelab-pins"
    if fresh or subprocess.run(check, capture_output=True).returncode != 0 or \
            not mark.exists() or mark.read_text().strip() != pinned:
        with ui.spinner("One-time setup: installing beets (about a minute)") as sp, set_aside(venv, fresh):
            if fresh:
                r = subprocess.run(maker + ["-m", "venv", str(venv)], capture_output=True, text=True)
                if r.returncode != 0:
                    raise RuntimeError("couldn't create %s: %s" % (venv, r.stderr[-400:]))
            pip = [str(py), "-m", "pip", "install", "--quiet", "--disable-pip-version-check",
                   "--no-warn-script-location", "--require-hashes", "-r", str(pins)]
            r = subprocess.run(pip, capture_output=True, text=True)
            if r.returncode != 0:
                tail = (r.stderr or r.stdout).strip().splitlines()[-3:]
                raise RuntimeError("couldn't install beets (%s). Check the internet connection."
                                   % " / ".join(tail))
            if subprocess.run(check, capture_output=True).returncode != 0:
                raise RuntimeError("beets installed but won't load. Delete %s and run again." % venv)
            mark.write_text(pinned + "\n")
            sp.summary = "One-time setup done"
    relaunch(str(py))


PINS = Path(__file__).resolve().parent / "requirements"


def beets_pins(version):
    """The pinned packages, with their hashes, for one Python: requirements/music-3.12.txt."""
    return PINS / ("music-%d.%d.txt" % tuple(version[:2]))


def pinned_pythons():
    """The Pythons that have pins, as "3.11 to 3.14"."""
    vs = sorted(tuple(int(n) for n in f.stem[6:].split(".")) for f in PINS.glob("music-*.txt"))
    return "%d.%d to %d.%d" % (vs[0] + vs[-1]) if vs else "none"


def old_venv(venv):
    """Whether the venv says it was made with a Python that has no pins any more. One that doesn't say is kept while it
    works: this Python may be a newer one than any with pins (3.15), and says nothing about the venv."""
    made = venv_made_with(venv)
    return made is not None and not beets_pins(made).exists()


@contextlib.contextmanager
def set_aside(venv, fresh):
    """The old venv, out of the new one's way until that works: put back when it doesn't (no internet)."""
    aside = venv.with_name("venv-old")
    if not fresh or not venv.is_dir():
        yield
        shutil.rmtree(str(aside), ignore_errors=True)  # one cut off before it was done left it
        return
    shutil.rmtree(str(aside), ignore_errors=True)
    os.rename(str(venv), str(aside))
    try:
        yield
    except BaseException:
        shutil.rmtree(str(venv), ignore_errors=True)
        os.rename(str(aside), str(venv))
        raise
    shutil.rmtree(str(aside), ignore_errors=True)


def pinned_python():
    """(command, version) of a Python with pins: this one, else the newest found here; (None, None) without one.
    internal/media/preflight.go looks in the same places."""
    if beets_pins(sys.version_info).exists():
        return [sys.executable], tuple(sys.version_info[:2])
    for v in sorted((tuple(int(n) for n in f.stem[6:].split(".")) for f in PINS.glob("music-*.txt")), reverse=True):
        name = "%d.%d" % v
        if os.name == "nt":
            own = Path(os.environ.get("LOCALAPPDATA") or "") / "Programs" / "Python" / ("Python%d%d" % v) / "python.exe"
            cands = [["py", "-" + name], [str(own)]]
        else:
            cands = [[shutil.which("python" + name) or ""]] + [["%s/python%s" % (d, name)] for d in PYTHON_DIRS]
        for c in cands:
            if not c[0] or not (shutil.which(c[0]) or os.path.exists(c[0])):
                continue
            try:
                r = subprocess.run(c + ["-c", "import sys, venv, ensurepip; print('%d.%d' % sys.version_info[:2])"],
                                   capture_output=True, text=True, timeout=30)
            except (OSError, subprocess.TimeoutExpired):
                continue
            if r.returncode == 0 and r.stdout.strip() == name:
                return c, v
    return None, None


# Where Homebrew puts them: the app's own PATH may not have it.
PYTHON_DIRS = ("/opt/homebrew/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin")


def venv_made_with(venv):
    """The Python the venv says it was made with (its pyvenv.cfg), or None."""
    try:
        for line in (venv / "pyvenv.cfg").read_text().splitlines():
            k, _, v = line.partition("=")
            if k.strip() in ("version", "version_info"):
                return tuple(int(n) for n in v.strip().split(".")[:2])
    except (OSError, ValueError):
        pass
    return None


def venv_python_version(venv):
    """The Python the venv was made with, else this one."""
    return venv_made_with(venv) or sys.version_info[:2]


def newer_python():
    if sys.platform == "darwin":
        how = "brew install python@3.13 in Terminal (or the installer from python.org)"
    elif os.name == "nt":
        how = "winget install Python.Python.3.13 in a terminal"
    else:
        how = "your package manager"
    return "Install Python 3.13 (any from %s works) with %s, then run again." % (pinned_pythons(), how) + (
        "" if os.name == "nt" else "\nOr add the beets app: music then runs in its container, with its own Python.")


def relaunch(py):
    env = dict(os.environ, MUSIC_CLEANUP_CHILD="1")
    sys.exit(subprocess.call([py, SCRIPT] + sys.argv[1:], env=env))


# ============================================================== where beets runs
def local_engine_ready():
    try:
        import beets  # noqa: F401
        import mediafile  # noqa: F401
        return True
    except ImportError:
        pass
    py = Path.home() / ".music-cleanup" / "venv" / ("Scripts/python.exe" if os.name == "nt" else "bin/python")
    return py.exists() and subprocess.run([str(py), "-c", "import beets, mediafile"],
                                          capture_output=True).returncode == 0


def beets_image():
    img = config.CFG["music"].get("beets_image") or ""
    if img or not docker_ok():
        return img
    for c in list_containers():
        if re.search(r"(^|/)beets(:|@|$)", c["image"]):
            return c["image"]
    return ""


def choose_engine(override=None):
    if os.environ.get("HOMELAB_MEDIA_IN_CONTAINER"):
        return "local", ""
    mode = override or config.CFG["music"].get("engine") or "auto"
    if mode == "local":
        return "local", ""
    if os.name == "nt":
        # The engine's container sees each folder at the same path as here, and M:\music can't be a
        # path in a Linux container: on Windows, beets runs on this machine.
        if mode == "container":
            ui.warn("beets' container can't open Windows folders; running beets on this machine instead.")
        return "local", ""
    img = beets_image()
    if img:
        return "container", img
    if mode == "container":
        die("There's no beets image to run the engine in.",
            'Pull one (docker pull lscr.io/linuxserver/beets), or set "engine": "local" in the settings.')
    return "local", ""


def engine_in_container(img, source, argv):
    """Run this same script inside a throwaway container from the beets image. Every folder is
    mounted at the same path as here, so paths, saved progress and reports are all shared."""
    state = Path.home() / ".music-cleanup"
    state.mkdir(parents=True, exist_ok=True)
    out = reports_dir()
    script = Path(SCRIPT)
    want = [(source, False), (state, False), (out, False), (script.parent, True)]
    if config.CFG_PATH:
        want.append((config.CFG_PATH.parent, True))
    mounts = []
    for p, ro in want:
        p = str(p)
        if any(p == m or (p.startswith(m.rstrip("/") + "/") and not mro) for m, mro in mounts):
            continue  # already reachable through a writable folder above it
        mounts.append((p, ro))
    cmd = ["docker", "run", "--rm", "--init", "--name", "music-organizer-engine-%d" % os.getpid(),
           "--label", "homelab.media.engine=music", "--entrypoint", "sh", "--network", "bridge"]
    if sys.stdin.isatty() and sys.stdout.isatty() and not ui.events:
        cmd += ["-it"]
    if hasattr(os, "getuid"):
        cmd += ["-u", "%d:%d" % (os.getuid(), os.getgid())]  # new files belong to you, not root
    for p, ro in mounts:
        cmd += ["-v", "%s:%s%s" % (p, p, ":ro" if ro else "")]
    env = {"HOME": str(Path.home()), "HOMELAB_MEDIA_IN_CONTAINER": "1", "HOMELAB_MEDIA_REPORTS": str(out),
           "TERM": os.environ.get("TERM", "xterm-256color")}
    for k in ("HOMELAB_MEDIA_EVENTS", "NO_COLOR", "MUSIC_CLEANUP_SKIP_SPACE"):
        if os.environ.get(k):
            env[k] = os.environ[k]
    if config.CFG_PATH:
        env["HOMELAB_MEDIA_CONFIG"] = str(config.CFG_PATH)
    for k, v in env.items():
        cmd += ["-e", "%s=%s" % (k, v)]
    cmd += [img, "-c", 'P=$(command -v /lsiopy/bin/python3 || command -v python3); exec "$P" "$@"', "sh",
            str(script)] + argv
    ui.to_log("       engine: " + " ".join(cmd))
    try:
        return subprocess.call(cmd)
    except KeyboardInterrupt:
        return 130


# ============================================================== music: commands
def script_cmd(source, action):
    args = [action.lstrip("-")]
    lib = config.CFG["music"].get("library")
    if not lib or Path(os.path.expanduser(lib)).resolve() != Path(source).resolve():
        args += ["--library", str(source)]
    return me(*args)
