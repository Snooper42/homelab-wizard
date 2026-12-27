#!/usr/bin/env python3
"""Every check in docs/Known Issues.md that waits for a real Mac, in one go.

    python3 mac-walk.py            begin, or carry on where you stopped
    python3 mac-walk.py --paste    only print what to paste back

It looks at what it can by itself, behind the questions. Then it opens the app on a page, lists what to look at there,
and takes one answer for the whole page. The pages come from docs/Testing.md, the important ones first, and a check that
is closed in Known Issues is not asked again.

By itself it only reads. It keeps your answers in ~/.homelab-walk.json and prints fixed words, numbers and what you type.
"""
import argparse
import concurrent.futures
import json
import os
import platform
import re
import subprocess
import sys
import tempfile
import textwrap
import time

RAW = "https://raw.githubusercontent.com/Snooper42/homelab-wizard/%s/docs/%s"
APP = "/Applications/Homelab Wizard.app"

# Where each page's heading is in the app, and when it comes: on this Mac first, then the phone, the iPad, and last what
# takes a while or another computer.
PLACES = (
    ("The iPhone", "", 2), ("Finances on the iPhone", "", 2), ("The iPad", "", 3),
    ("Library, one job", "tidy", 4), ("On their own", "", 4), ("On another Mac", "", 5),
    ("Home", "status", 1), ("An app", "status", 1), ("Settings", "settings", 1), ("The window", "status", 1),
    ("Fix all", "tidy", 1), ("Library", "tidy", 1), ("Finances", "finances", 1),
)
WEIGHT = {"Critical": 9, "High": 9, "Medium": 3, "Low": 1}


# --- The list ---------------------------------------------------------------

def plain(text):
    """Markdown's marks taken out, for a terminal."""
    text = re.sub(r"\[([^\]]+)\]\((?:<[^>]*>|[^)]*)\)", r"\1", text)
    return re.sub(r"\*\*|(?<!\w)\*(?=\S)|(?<=\S)\*(?!\w)|`", "", text).strip()


def issues(known):
    """{number: (severity, open)} from Known Issues' tables."""
    out = {}
    for number, severity, status in re.findall(r"(?m)^\| ISSUE-(\d{4}) \|.*\| (\w+) \| ([^|]*) \|$", known):
        out[number] = (severity, "READY FOR MAC" in status and "not needed" not in status)
    return out


def how(known, number):
    """What an item asks for, in its own words."""
    m = re.search(r"(?ms)^## ISSUE-%s\b[^\n]*\n(.*?)(?=^## |\Z)" % number, known)
    lines = [l for l in (m.group(1) if m else "").splitlines() if l.strip() and l.strip() != "---" and not l.startswith("<!--")]
    at = [i for i, l in enumerate(lines) if re.search(r"(?i)\*\*.*(verify|on the mac|on the ip|to check)|^to check", l)]
    return [plain(l) for l in lines[at[0] if at else 0:] if "eceipt" not in l]


def pages(testing, known):
    """The sittings as pages, in the order to go through them: title, screen, notes, and steps (key, do, right, items)."""
    state = issues(known)
    if "## Short sittings" not in testing or not state:
        raise ValueError("the list couldn't be read")
    part = testing.split("## Short sittings", 1)[1]
    part = re.split(r"(?m)^## ", part, maxsplit=1)[0]
    out = []
    for section in re.split(r"(?m)^### ", part)[1:]:
        title, _, body = section.partition("\n")
        screen, turn = next(((s, t) for name, s, t in PLACES if title.startswith(name)), ("", 4))
        notes = [plain(l) for l in body.splitlines() if l.strip() and not l.startswith(("|", "Answer"))]
        steps, weight = [], 0
        for row in body.splitlines():
            cells = [c.strip() for c in row.strip().strip("|").split(" | ")]
            items = re.findall(r"\b\d{4}\b", cells[-1])
            left = [i for i in items if state.get(i, ("", False))[1]]
            if not row.startswith("|") or not left:
                continue
            numbered = cells[0].isdigit()
            rest = cells[1:-1] if numbered else cells[:-1]
            right = rest[1:] if numbered else ["%s." % c.rstrip(".") for c in rest[1:]] + how(known, left[0])
            steps.append((cells[0] if numbered else left[0], plain(rest[0]), [plain(r) for r in right], left))
            weight += sum(WEIGHT.get(state[i][0], 1) for i in left)
        if steps:
            out.append({"title": title.strip(), "screen": screen, "turn": turn, "notes": notes, "steps": steps,
                        "weight": weight / len(steps), "one": not steps[0][0].isdigit() or len(steps[0][0]) == 4})
    # A job of its own is a page of its own: each has its steps.
    alone = []
    for p in out:
        if not p["one"]:
            alone.append(p)
            continue
        for s in p["steps"]:
            alone.append(dict(p, title="%s: %s" % (p["title"], s[1]), steps=[s], weight=max(WEIGHT.get(state[i][0], 1) for i in s[3])))
    return sorted(alone, key=lambda p: (p["turn"], -p["weight"]))


def answer(text, keys):
    """What was typed for a page, as {key: "right" | "wrong" | "skip"}; None when it isn't an answer.

    a: all right. s: skip the page. 3 5: those weren't right, the others were. s4: that one wasn't done.
    """
    words = text.lower().replace(",", " ").split()
    if not words:
        return None
    if words == ["s"]:
        return {k: "skip" for k in keys}
    out = {k: "right" for k in keys}
    for w in words:
        key, said = (w[1:], "skip") if w[0] == "s" else (w, "wrong")
        if w == "a":
            continue
        if key not in out:
            return None
        out[key] = said
    return out


# --- What it looks at by itself ---------------------------------------------

def run(args, wait=60, cwd=None):
    """What a command that only reads printed, and whether it ended well."""
    try:
        p = subprocess.run(args, cwd=cwd, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=wait)
        return p.stdout.decode("utf-8", "replace"), p.returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return "", False


def record(root, name):
    try:
        with open(os.path.join(root, "data", name), encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def setting(root, key):
    """One setting that is a folder, from .env. Nothing else in it is read into anything."""
    try:
        with open(os.path.join(root, ".env"), encoding="utf-8") as f:
            for line in f:
                if line.startswith(key + "="):
                    return os.path.expanduser(line.split("=", 1)[1].strip().strip("'\""))
    except OSError:
        pass
    return ""


def programs():
    out, fine = run(["ps", "-axo", "comm="])
    window = agent = other = 0
    for path in out.splitlines():
        base = path.rsplit("/", 1)[-1]
        if "/Homelab Wizard.app/Contents/MacOS/" in path and "/LoginItems/" not in path:
            window += 1
        elif "/Homelab Wizard.app/" in path:
            agent += 1
        elif base == "homelab":
            other += 1
    return "%d the app, %d inside it, %d homelab outside it (this script's own counted)" % (window, agent, other) if fine else "couldn't look"


def restart_settings():
    vault, _ = run(["fdesetup", "status"])
    login, there = run(["defaults", "read", "/Library/Preferences/com.apple.loginwindow", "autoLoginUser"])
    said = "on" if there and login.strip() else "off" if "does not exist" in login else "not said"
    return "FileVault %s; automatic login %s" % ("on" if "is On" in vault else "off" if "is Off" in vault else "not said", said)


def soulseek(root):
    out, fine = run(["./homelab", "logs", "slskd"], 60, root)
    return ("logged in" if re.search(r"(?i)logged in", out) else "no line says it logged in") if fine else "slskd's log couldn't be read"


def games(root):
    """The preview of filing games, and which Python ran it."""
    try:
        p = subprocess.Popen(["./homelab", "media", "games", "scan"], cwd=root, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    except OSError:
        return "couldn't look", "couldn't look"
    ours, end = False, time.time() + 240
    # Its words go to a file's worth of memory only after it ends, so it must not fill the pipe: read behind.
    with concurrent.futures.ThreadPoolExecutor(1) as pool:
        words = pool.submit(p.stdout.read)
        while p.poll() is None and time.time() < end:
            lines = run(["ps", "-axo", "pid=,command="])[0].splitlines()
            ours = ours or any("/Homelab Wizard.app/Contents/Resources/python/" in l and l.split()[0] != str(os.getpid()) for l in lines)
            time.sleep(0.3)
        if p.poll() is None:
            p.terminate()  # its own preview, which moves nothing
        out = words.result().decode("utf-8", "replace")
    filed = "every game is in place" if "Every game is in place" in out else "some to file" if re.search(r"\d+ to file", out) else "no answer"
    return filed, "Python runs from inside the app" if ours else "not seen running from the app"


def inbox(root):
    out, fine = run(["./homelab", "media", "inbox"], 180, root)
    bin_ = os.path.join(setting(root, "DOWNLOADS_ROOT") or "/nowhere", "recycle")
    return "%s; its folder is %s" % ("recycle is named" if "/recycle" in out else "recycle isn't named", "there" if os.path.isdir(bin_) else "not there") if fine else "the preview didn't end well"


def filed(root):
    n = {}
    try:
        with open(os.path.join(root, "data", "media-filed.jsonl"), encoding="utf-8") as f:
            for line in f:
                try:
                    r = json.loads(line)
                except ValueError:
                    continue
                kind = str(r.get("kind", ""))
                if re.fullmatch(r"[A-Za-z]{2,12}", kind):
                    n.setdefault(kind.lower(), [0, 0])
                    n[kind.lower()][0] += 1
                    n[kind.lower()][1] += bool(r.get("undone"))
    except OSError:
        return "nothing filed yet"
    return ", ".join("%s %d (%d undone)" % (k, a, u) for k, (a, u) in sorted(n.items())) or "nothing filed yet"


def best(root):
    b = record(root, "links-best.json")
    if not b:
        return "never turned on"
    done, space = b.get("done") or [], b.get("space") or {}
    return "%s; %d arrived lately, %d better; space freed: %s" % (
        "on" if b.get("on") else "off", len(done), sum(bool(d.get("better")) for d in done), "begun" if space else "not begun")


def fixed(root):
    f = record(root, "media-fix.json")
    if not f:
        return "never looked"
    return "%s; %d things known; %d couldn't be fixed" % ("Fix all has run" if f.get("last") else "Fix all hasn't run", sum(len(v or []) for v in (f.get("known") or {}).values()), len(f.get("stuck") or []))


def pillow():
    py = os.path.expanduser("~/.music-cleanup/venv/bin/python")
    if not os.path.exists(py):
        return "no music setup of its own"
    out, fine = run([py, "-c", "import sys, PIL; print(sys.version.split()[0], PIL.__version__)"])
    m = re.search(r"(\d+\.\d+\.\d+) (\d+\.\d+\.\d+)", out)
    return "Python %s, Pillow %s" % m.groups() if fine and m else "it doesn't run"


def podcasts(root):
    out, fine = run(["./homelab", "media", "podcasts", "status"], 90, root)
    m = re.search(r"(\d+) podcasts?", out)
    return "%s podcasts%s" % (m.group(1), ", all keeping up" if "all keeping up" in out else ", some with episodes missing") if fine and m else "no answer"


def navidrome(root):
    """Whether Navidrome sees as many folders in Music as the Mac does."""
    music = os.path.join(setting(root, "MEDIA_ROOT") or "/nowhere", "music")
    docker = next((d for d in ("/usr/local/bin/docker", "/opt/homebrew/bin/docker", os.path.expanduser("~/.orbstack/bin/docker")) if os.path.exists(d)), "docker")
    ids, fine = run([docker, "ps", "-q", "--filter", "label=com.docker.compose.service=navidrome"])
    if not fine or not ids.split() or not os.path.isdir(music):
        return "Navidrome or the drive isn't here now"
    out, fine = run([docker, "exec", ids.split()[0], "ls", music])
    here = len([n for n in os.listdir(music) if not n.startswith(".")])
    if not fine:
        return "Navidrome can't see the folder"
    return "Navidrome sees %d folders, the Mac %d" % (len(out.splitlines()), here)


def report(root):
    began = time.time()
    out, fine = run(["./homelab", "report", "--stdout"], 600, root)
    return "%d seconds, %d checks cut short" % (time.time() - began, out.count("cut short")) if fine and out else "it didn't end well"


def adguard(root):
    out, _ = run(["./homelab", "adguard", "check"], 90, root)
    return "%d fine, %d to look at" % (out.count("✓"), out.count("!") + out.count("✗")) if out else "no answer"


def look(root, tell):
    """Everything it can see by itself, told as it comes: {item: words}."""
    out, fine = run(["./homelab", "mac-check"], 900, root)
    lines = [l for l in out.splitlines() if re.match(r"ISSUE-\d{4}  |Homelab Wizard |\d+ checks: ", l)]
    tell("mac-check", "\n".join(lines) if fine and lines else "mac-check didn't end well")
    # A few at a time: they share the apps and the drive with whoever is looking at the screen.
    with concurrent.futures.ThreadPoolExecutor(3) as pool:
        jobs = {pool.submit(f, *a): i for i, f, *a in (
            ("0177 0352", programs), ("0007", restart_settings), ("0045", soulseek, root), ("0208 0351", games, root),
            ("0238", inbox, root), ("0194 0202 0216", filed, root), ("0300 0316", best, root), ("0305", fixed, root),
            ("0314", pillow), ("0357", podcasts, root), ("0354", navidrome, root), ("0029", adguard, root), ("0131", report, root))}
        for job in concurrent.futures.as_completed(jobs):
            try:
                said = job.result()
            except Exception as e:  # one that breaks says so, and the others go on
                said = "the check itself broke (%s)" % type(e).__name__
            tell(jobs[job], "; ".join(said) if isinstance(said, tuple) else said)


# --- The walk ---------------------------------------------------------------

def bar(done, total, width=24):
    full = width * done // max(total, 1)
    return "█" * full + "░" * (width - full)


def say(text, first="  ", rest="     "):
    print(textwrap.fill(text, 96, initial_indent=first, subsequent_indent=rest))


def open_page(screen):
    if screen and sys.platform == "darwin" and os.path.isdir(APP):
        run(["open", "-n", "-a", APP, "--args", "--screen", screen], 20)


def paste(kept):
    out = ["Homelab walk %s, %s" % (kept.get("list", ""), time.strftime("%b %d, %H:%M"))]
    for item, said in sorted(kept["seen"].items(), key=lambda s: s[0] != "mac-check"):
        out.append(said if item == "mac-check" else "SEEN %s: %s" % (item, said))
    for title, a in kept["pages"].items():
        by = {k: [s for s in a["steps"] if a["steps"][s] == k] for k in ("right", "wrong", "skip")}
        words = ["%s %s" % (k, " ".join(by[k])) for k in by if by[k]]
        out.append("PAGE %s: %s" % (title, "; ".join(words)))
        out += ["  %s: %s" % n for n in a.get("notes", {}).items()]
    return "\n".join(out)


def load(path):
    try:
        with open(path, encoding="utf-8") as f:
            kept = json.load(f)
        return kept if isinstance(kept.get("pages"), dict) and isinstance(kept.get("seen"), dict) else {"pages": {}, "seen": {}}
    except (OSError, ValueError):
        return {"pages": {}, "seen": {}}


def save(path, kept):
    fd, tmp = tempfile.mkstemp(dir=os.path.dirname(path) or ".")
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        json.dump(kept, f, indent=1)
    os.replace(tmp, path)


def ask(prompt):
    try:
        return input(prompt).strip()
    except (EOFError, KeyboardInterrupt):
        print()
        return "q"


def show(page, n, total):
    print("\n%s  %d of %d" % (bar(n - 1, total), n, total))
    print("\n  %s\n" % page["title"].upper())
    for note in page["notes"]:
        say(note, "  ", "  ")
    for key, do, right, _ in page["steps"]:
        print()
        say("%s  %s" % (key, do))
        for r in right:
            say(r, "     → ", "       ")
    print()


def walk(todo, kept, path):
    for n, page in enumerate(todo, 1):
        keys = [s[0] for s in page["steps"]]
        show(page, n, len(todo))
        open_page(page["screen"])
        while True:
            said = ask("  a = all right   %s = that one wasn't   s%s = didn't do that one   s = skip the page   q = stop\n  > " % (keys[-1], keys[-1]))
            if said.lower() == "q":
                return
            got = answer(said, keys)
            if got:
                break
            print("  Type a, s, q, or numbers from this page.")
        notes = {}
        for key in keys:
            if got[key] == "wrong":
                notes[key] = ask("  %s: what did it show? A few words, no names or amounts: " % key)[:200]
        kept["pages"][page["title"]] = {"steps": got, "notes": notes}
        save(path, kept)
    print("\n%s  That was the last page." % bar(1, 1))


def fetch(ref, name):
    """A document of the list: beside this script in a checkout, else from the public repository."""
    here = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "docs", name)
    if not ref and os.path.exists(here):
        with open(here, encoding="utf-8") as f:
            return f.read()
    out, fine = run(["curl", "-fsSL", "--max-time", "30", RAW % (ref or "main", name.replace(" ", "%20"))], 40)
    if not fine:
        sys.exit("The list couldn't be read from GitHub. Is this computer online?")
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--root", default=os.path.expanduser("~/Homelab"), help="the homelab folder")
    ap.add_argument("--kept", default=os.path.expanduser("~/.homelab-walk.json"), help="where the answers are kept")
    ap.add_argument("--list", default="", help="the list as it is on this branch or commit")
    ap.add_argument("--paste", action="store_true", help="only print what to paste back")
    ap.add_argument("--no-look", action="store_true", help="only the questions")
    a = ap.parse_args()
    kept = load(a.kept)
    if a.paste:
        print(paste(kept))
        return
    if not a.no_look and not os.path.exists(os.path.join(a.root, "homelab")):
        sys.exit("No homelab in %s. Say where it is: --root <folder>" % a.root)
    todo = pages(fetch(a.list, "Testing.md"), fetch(a.list, "Known Issues.md"))
    kept["list"] = a.list[:8] or "main"
    # Asked again: a page never answered, one with a step that wasn't done, and one whose steps have changed.
    todo = [p for p in todo if set(kept["pages"].get(p["title"], {}).get("steps", {"": "skip"}).values()) & {"skip"}
            or {s[0] for s in p["steps"]} - set(kept["pages"][p["title"]]["steps"])]
    print("\nHomelab walk: %d pages, %d things to look at. Stop any time with q; it carries on from there." % (len(todo), sum(len(p["steps"]) for p in todo)))
    print("✎ marks what changes something of yours. Leave it out with s and its number if you'd rather not.")
    pool, looking = concurrent.futures.ThreadPoolExecutor(1), None
    if not a.no_look:
        print("It looks at the rest by itself meanwhile, and only reads.")

        def tell(item, said):
            kept["seen"][item] = said
        looking = pool.submit(look, a.root, tell)
    walk(todo, kept, a.kept)
    if looking and not looking.done():
        print("\n  It is still looking at a few things by itself. Up to ten minutes; Control-C leaves them out.")
        try:
            while not looking.done():
                time.sleep(0.5)
        except KeyboardInterrupt:
            print("\n  Left out.")
    save(a.kept, kept)
    text = paste(kept)
    print("\n%s\n%s\n%s" % ("─" * 60, text, "─" * 60))
    if sys.platform == "darwin":
        try:
            subprocess.run(["pbcopy"], input=text.encode(), timeout=10, check=True)
            print("Copied. Paste it in the chat.")
        except (OSError, subprocess.SubprocessError):
            print("Copy what is between the lines, and paste it in the chat.")
    sys.stdout.flush()
    os._exit(0)  # a look left out is not waited for


if __name__ == "__main__":
    if sys.version_info < (3, 8) or platform.system() == "Windows":
        sys.exit("This needs Python 3.8 or newer, on a Mac or Linux.")
    main()
