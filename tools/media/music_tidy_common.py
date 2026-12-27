"""What every music job shares: the organizer's own modules, the beets venv this runs under when it
needs mutagen or beets, the music folder, and the organizer run as itself."""
import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

import media_common as mc
import music_setup  # the organizer's setup, where bootstrap reads relaunch

mo = mc.mo
ui = mc.ui
USER_AGENT = "Homelab Wizard Tidy Up (https://github.com/Snooper42/homelab-wizard)"
# The entry the app runs: need() restarts it, under the venv.
TIDY = os.path.join(os.path.dirname(os.path.abspath(__file__)), "music_tidy.py")



# ============================================================== engine: mutagen and beets
def venv_python():
    venv = Path.home() / ".music-cleanup" / "venv"
    return venv / ("Scripts/python.exe" if os.name == "nt" else "bin/python")


def starts(py):
    """Whether a Python runs at all (a venv's is a link to the one it was made with)."""
    try:
        return subprocess.run([str(py), "-c", "import sys"], capture_output=True, timeout=30).returncode == 0
    except subprocess.TimeoutExpired:
        return True  # slow says nothing about the venv: keep it
    except OSError:
        return False


def need(modules):
    """Run under an interpreter that has these modules: this one, or the organizer's beets venv
    (~/.music-cleanup/venv, which music_organizer.py installs on its first scan)."""
    try:
        for m in modules:
            __import__(m)
        return
    except ImportError:
        pass
    if os.environ.get("MUSIC_TIDY_CHILD") == "1":
        mc.die("%s isn't installed for this Python." % ", ".join(modules),
               "Run a music scan once (it installs beets and its helpers), then try again.")
    py = venv_python()
    # A venv whose Python was upgraded away (Homebrew) can't be made again over itself: it goes,
    # and the organizer's setup makes it anew. homelab media does the same before each run.
    venv = py.parent.parent
    if venv.is_dir() and not starts(py):
        shutil.rmtree(str(venv), ignore_errors=True)
    if not py.exists() or music_setup.old_venv(venv):
        # The organizer's own one-time setup: a venv with beets, mutagen and the rest, on a Python that has pins.
        # (relaunch is swapped where bootstrap reads it, in music_setup.)
        real = music_setup.relaunch
        music_setup.relaunch = lambda _py: None  # install, but don't restart as the organizer
        try:
            mo.bootstrap()
        finally:
            music_setup.relaunch = real
    env = dict(os.environ, MUSIC_TIDY_CHILD="1")
    sys.exit(restart([str(py), TIDY] + sys.argv[1:], env))


def restart(cmd, env):
    """Runs to its end in the beets environment, and its exit code. Stopped, it gets to put back what it set aside."""
    p = subprocess.Popen(cmd, env=env)
    try:
        return p.wait()
    except KeyboardInterrupt:
        mc.stop_child(p)
        raise


def music_lib(args=None):
    lib = mc.expand((args and args.library) or mc.cfg("music", "library"))
    if not lib or not lib.is_dir():
        mc.die("Music folder not found: %s" % (lib or "not set"), "Is the drive plugged in?")
    return lib


def organizer(*argv):
    """Run the organizer as itself (its own process, its own checks) and read its result."""
    cmd = [sys.executable, str(mc.HERE / "music_organizer.py")] + list(argv) + ["--events", "json"]
    if mo.config.CFG_PATH:
        cmd += ["--config", str(mo.config.CFG_PATH)]
    result, rc = None, 0
    p = subprocess.Popen(cmd, stdout=subprocess.PIPE, text=True, encoding="utf-8", errors="replace")
    for line in p.stdout:
        line = line.rstrip("\n")
        try:
            ev = json.loads(line)
        except ValueError:
            continue
        if ev.get("type") == "result":
            result = ev
        elif ui.events:  # pass its progress through to the app untouched
            sys.stdout.write(line + "\n")
            sys.stdout.flush()
        elif ev.get("text"):
            ui.say(ev["text"])
    rc = p.wait()
    return rc, result or {}


def human(n):
    from video_engine import human as h
    return h(n)
