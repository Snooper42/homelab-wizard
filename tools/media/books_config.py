"""The books organizer's settings (homelab_media.json), where it keeps its state and reports, and asking
first. CFG, CFG_PATH, CFG_EXPLICIT and YES live here alone: the other files read them as config.CFG, so a
change (load_config, --yes) is seen everywhere.
"""

import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

from books_ui import die, pretty_path, shell_arg, ui


# ============================================================== settings (shared by both scripts)
# One settings file, homelab_media.json, with a "music" and a "books" section. Found next to this
# script, in ~/Homelab, in ~/.config, via HOMELAB_MEDIA_CONFIG, or with --config.
# The organizer itself, which every command it suggests runs (this file is beside it).
SCRIPT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "books_organizer.py")
CONFIG_NAME = "homelab_media.json"
DEFAULT_CONFIG = {
    "reports_dir": "~/Downloads",
    "music": {
        "library": "",
        # where the tagging engine runs: "auto" (the beets image if Docker has one, else this
        # machine), "container", or "local" (a Python venv with beets in ~/.music-cleanup)
        "engine": "auto",
        "beets_image": "",           # empty = the image of your running beets container
        # containers stopped while the library is swapped: "auto" = every container whose
        # folders include the music library (Navidrome, beets, Plex...), or a list of names, or []
        "pause_containers": "auto",
    },
    "books": {
        "library": "",
        "calibre_bin_dir": "",       # where calibredb lives, if not in the usual places
        "pause_containers": "auto",  # e.g. Calibre-Web, while Calibre's database is written
        "workers": 4,
    },
}
CFG = json.loads(json.dumps(DEFAULT_CONFIG))
CFG_PATH = None
CFG_EXPLICIT = False
YES = False


def merge(base, over):
    out = dict(base)
    for k, v in (over or {}).items():
        out[k] = merge(base[k], v) if isinstance(v, dict) and isinstance(base.get(k), dict) else v
    return out


def config_candidates(explicit=None):
    here = Path(os.path.abspath(__file__)).parent
    c = []
    if explicit:
        c.append(Path(explicit).expanduser())
    if os.environ.get("HOMELAB_MEDIA_CONFIG"):
        c.append(Path(os.environ["HOMELAB_MEDIA_CONFIG"]).expanduser())
    return c + [here / CONFIG_NAME, Path.home() / "Homelab" / CONFIG_NAME, Path.home() / ".config" / CONFIG_NAME]


def load_config(explicit=None):
    global CFG, CFG_PATH, CFG_EXPLICIT
    CFG_EXPLICIT = bool(explicit)
    if explicit and not Path(explicit).expanduser().is_file():
        die("Settings file not found: %s" % explicit, "Create one with:\n  " + me("init"))
    for p in config_candidates(explicit):
        if p.is_file():
            try:
                raw = json.loads(p.read_text(encoding="utf-8"))
            except ValueError as e:
                die("Your settings file %s isn't valid JSON: %s" % (pretty_path(p), e))
            for sec, old in (("music", "media_servers"), ("books", "stop_containers")):  # older names
                s = raw.get(sec) or {}
                if old in s and "pause_containers" not in s:
                    s["pause_containers"] = s.pop(old)
            CFG = merge(DEFAULT_CONFIG, raw)
            CFG_PATH = p
            return


def save_config_section(section, values, explicit=None):
    """Update one section of the settings file, keeping everything else in it."""
    target = Path(explicit).expanduser() if explicit else (
        CFG_PATH or Path(os.path.abspath(__file__)).parent / CONFIG_NAME)
    data = {}
    if target.is_file():
        try:
            data = json.loads(target.read_text(encoding="utf-8"))
        except ValueError:
            die("%s isn't valid JSON, so I won't overwrite it." % pretty_path(target))
    data = merge(DEFAULT_CONFIG, data)
    data[section] = merge(data.get(section) or {}, values)
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")
    return target


def state_dir():
    d = Path.home() / ".homelab-media"
    d.mkdir(parents=True, exist_ok=True)
    return d


def reports_dir():
    """Where reports, logs, backups and set-aside files go (Downloads unless you change it)."""
    out = Path(os.path.expanduser(os.environ.get("HOMELAB_MEDIA_REPORTS") or CFG.get("reports_dir") or "~/Downloads"))
    try:
        out.mkdir(parents=True, exist_ok=True)
        if os.access(str(out), os.W_OK):
            return out
    except OSError:
        pass
    return state_dir()


def q(a):
    a = str(a)
    return a if re.fullmatch(r"[\w\-.,=/~]+", a) else '"%s"' % a.replace('"', '\\"')


def me(*args):
    """This script's command line, the way you'd type it in Terminal."""
    parts = ["python3", shell_arg(SCRIPT)] + [q(a) for a in args]
    if CFG_EXPLICIT and CFG_PATH:
        parts += ["--config", q(pretty_path(CFG_PATH))]
    return " ".join(parts)


def confirm(question, word=None):
    """Ask before doing something big. --yes answers for you (scripts, apps, events mode)."""
    if YES:
        ui.to_log("       %s -> yes (--yes)" % question)
        return True
    if ui.events or not sys.stdin.isatty():
        die("This step needs your OK, and there's no one to ask.", "Run it in Terminal, or add --yes.")
    prompt = "  %s %s " % (question, ("Type %s to continue:" % word) if word else "[y/N]")
    ans = input(prompt).strip()
    ui.to_log("       %s answer: %r" % (question, ans))
    return ans == word if word else ans.lower() in ("y", "yes")


def keep_awake():
    """Stop a Mac from sleeping while this runs (the same as running it under caffeinate -i)."""
    if sys.platform == "darwin" and shutil.which("caffeinate") and not os.environ.get("HOMELAB_MEDIA_IN_CONTAINER"):
        try:
            subprocess.Popen(["caffeinate", "-i", "-w", str(os.getpid())],
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        except OSError:
            pass
