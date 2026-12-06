"""The music organizer's screen, log and app events: progress bars and status lines on screen, a
timestamped log on disk, and for an app (HOMELAB_MEDIA_EVENTS=json, or --events json) one JSON object per line:
  {"type": "title"|"step"|"progress"|"working"|"ok"|"warn"|"fail"|"info"|"kv"|"cmd"|"result", ...}
"""

import json
import os
import re
import shutil
import sys
import threading
import time
import traceback
from pathlib import Path


_ANSI = re.compile(r"\033\[[0-9;]*m")


def fmt_n(n):
    return "{:,}".format(n)


def fmt_time(sec):
    sec = int(max(0, sec))
    if sec < 60:
        return "%ds" % sec
    if sec < 3600:
        return "%dm %02ds" % (sec // 60, sec % 60)
    return "%dh %02dm" % (sec // 3600, sec % 3600 // 60)


def pretty_path(p):
    p, home = str(p), str(Path.home())
    return "~" + p[len(home):] if p == home or p.startswith(home + os.sep) else p


def shell_arg(p):
    """A path the way you'd type it in Terminal."""
    s = pretty_path(p)
    if re.fullmatch(r"[\w~/.\-]+", s):
        return s
    return '"%s"' % str(p).replace('"', '\\"')


def plain(t):
    return _ANSI.sub("", str(t))


def disp_width(s):
    """Columns a string takes in Terminal: Japanese, Chinese, Korean and emoji take two."""
    import unicodedata
    return sum(0 if unicodedata.combining(c) else 2 if unicodedata.east_asian_width(c) in "WF" else 1
               for c in plain(s))


def clip(s, cols):
    """Cut a string to fit in a number of Terminal columns."""
    if disp_width(s) <= cols:
        return s
    import unicodedata
    out, used = "", 0
    for c in s:
        w = 0 if unicodedata.combining(c) else 2 if unicodedata.east_asian_width(c) in "WF" else 1
        if used + w > cols - 1:
            break
        out, used = out + c, used + w
    return out + "…"


class UI:
    def __init__(self):
        self.events = False
        self.tty = sys.stdout.isatty()
        self.color = self.tty and not os.environ.get("NO_COLOR") and os.environ.get("TERM") != "dumb"
        self.log = None
        self.lock = threading.RLock()
        self.live = False
        self.started = time.time()
        if os.environ.get("HOMELAB_MEDIA_EVENTS") == "json":
            self.use_events()

    def use_events(self):
        self.events, self.tty, self.color = True, False, False
        os.environ["HOMELAB_MEDIA_EVENTS"] = "json"  # passed on to the engine container too

    def emit(self, kind, **data):
        data = dict(type=kind, **{k: plain(v) if isinstance(v, str) else v for k, v in data.items()})
        with self.lock:
            sys.stdout.write(json.dumps(data, ensure_ascii=False, default=str) + "\n")
            sys.stdout.flush()

    def open_log(self, path, banner):
        try:
            Path(path).parent.mkdir(parents=True, exist_ok=True)
            self.log = open(str(path), "a", encoding="utf-8")
            self.log.write("\n")
            self.to_log("=" * 64)
            self.to_log(banner)
            self.to_log("=" * 64)
        except OSError:
            self.log = None

    def paint(self, text, code):
        return "\033[%sm%s\033[0m" % (code, text) if self.color else text

    def bold(self, t):
        return self.paint(t, "1")

    def dim(self, t):
        return self.paint(t, "2")

    def green(self, t):
        return self.paint(t, "32")

    def yellow(self, t):
        return self.paint(t, "33")

    def red(self, t):
        return self.paint(t, "31")

    def cyan(self, t):
        return self.paint(t, "36")

    def to_log(self, text):
        if self.log:
            stamp = time.strftime("%Y-%m-%d %H:%M:%S")
            for line in (plain(text).splitlines() or [""]):
                self.log.write("%s  %s\n" % (stamp, line))
            self.log.flush()

    def clear_live(self):
        with self.lock:
            if self.live:
                sys.stdout.write("\r\033[2K")
                sys.stdout.flush()
                self.live = False

    def live_line(self, text):
        if self.events:
            return
        with self.lock:
            sys.stdout.write("\r\033[2K" + text)
            sys.stdout.flush()
            self.live = True

    def line(self, screen, log=None, kind="info", **data):
        if self.events:
            if data or plain(screen).strip():
                self.emit(kind, **(data or {"text": plain(screen).strip()}))
        else:
            with self.lock:
                self.clear_live()
                sys.stdout.write(screen + "\n")
                sys.stdout.flush()
        if log is not None:
            self.to_log(log)

    def title(self, text, sub=""):
        head = text + ("  ·  " + sub if sub else "")
        self.line("\n  " + self.bold(text) + (self.dim("  ·  " + sub) if sub else ""), head,
                  kind="title", text=text, sub=sub)
        if not self.events:
            self.line("  " + self.dim("─" * len(head)))

    def step(self, n, total, text):
        self.line("\n" + self.cyan("[%d/%d]" % (n, total)) + " " + self.bold(text),
                  "[%d/%d] %s" % (n, total, text), kind="step", n=n, total=total, text=text)

    def say(self, text="", log=True):
        self.line(("  " + text) if text else "", text if log else None)

    def ok(self, text):
        self.line("  " + self.green("✓") + " " + text, "OK     " + text, kind="ok", text=text)

    def warn(self, text):
        self.line("  " + self.yellow("!") + " " + text, "NOTE   " + text, kind="warn", text=text)

    def fail(self, text):
        self.line("  " + self.red("✗") + " " + text, "ERROR  " + text, kind="fail", text=text)

    def kv(self, label, value, width=16):
        self.line("  " + self.dim(label.ljust(width)) + " " + str(value),
                  "%s %s" % (label.ljust(width), plain(value)), kind="kv", label=label.strip(), value=str(value))

    def cmd(self, text):
        self.line("    " + self.cyan(text), "       " + text, kind="cmd", text=text)

    def result(self, **data):
        """The machine-readable outcome of a command (only shown in events mode)."""
        self.to_log("RESULT " + json.dumps(data, default=str))
        if self.events:
            self.emit("result", **data)

    def rule(self, width=0):
        if self.events:
            return
        width = width or min(72, shutil.get_terminal_size((80, 20)).columns - 4)
        self.line("  " + self.dim("─" * width))

    def progress(self, total, label):
        return Progress(self, total, label)

    def spinner(self, label):
        return Spinner(self, label)


class Progress:
    """with ui.progress(total, "Copying") as bar: ... bar.update(note="file.m4a")"""
    def __init__(self, ui, total, label):
        self.ui, self.total, self.label = ui, max(int(total), 0), label
        self.done, self.note, self.summary = 0, "", None
        self.start = self.last_draw = 0.0
        self.milestone = 25

    def __enter__(self):
        self.start = time.time()
        self.ui.to_log("       %s: %s to do" % (self.label, fmt_n(self.total)))
        self.draw(force=True)
        self._stop = threading.Event()
        self._tick = None
        if self.ui.tty:  # keep the clock moving even while waiting on a slow item
            self._tick = threading.Thread(target=self._ticker)
            self._tick.daemon = True
            self._tick.start()
        return self

    def _ticker(self):
        while not self._stop.wait(1.0):
            self.draw(force=True)

    def update(self, n=1, note=None, done=None):
        self.done = done if done is not None else self.done + n
        if self.total:
            self.done = max(0, min(self.done, self.total))
        if note is not None:
            self.note = note
        self.draw()

    def draw(self, force=False):
        with self.ui.lock:
            self._draw(force)

    def _draw(self, force=False):
        now = time.time()
        if self.ui.events:  # at most twice a second, so the app isn't flooded
            if force or now - self.last_draw >= 0.5 or self.done == self.total:
                self.last_draw = now
                self.ui.emit("progress", label=self.label, done=self.done, total=self.total, note=self.note,
                             elapsed=round(now - self.start, 1))
            return
        if not force and now - self.last_draw < 0.1:
            return
        self.last_draw = now
        pct = (self.done / float(self.total)) if self.total else 1.0
        if not self.ui.tty:  # piped to a file: a line every 25% instead of a bar
            while pct * 100 >= self.milestone and self.milestone < 100:
                self.ui.line("  %s %d%%  (%s of %s)" % (self.label, self.milestone,
                                                       fmt_n(self.done), fmt_n(self.total)))
                self.milestone += 25
            return
        cols = shutil.get_terminal_size((80, 20)).columns
        width = max(10, min(30, cols - 58))
        filled = int(round(width * pct))
        bar = self.ui.green("█" * filled) + self.ui.dim("░" * (width - filled))
        elapsed = now - self.start
        if self.done and elapsed > 3 and self.done < self.total:
            eta = "~%s left" % fmt_time(elapsed / self.done * (self.total - self.done))
        elif not self.done and self.total:
            eta = "working… %s" % fmt_time(elapsed)
        else:
            eta = fmt_time(elapsed)
        text = "  %-12s %s %s/%s %3d%%  %s" % (self.label, bar, fmt_n(self.done), fmt_n(self.total),
                                               pct * 100, self.ui.dim(eta))
        room = cols - disp_width(text) - 3
        if self.note and room > 8:
            text += "  " + self.ui.dim(clip(self.note, room))
        self.ui.live_line(text)

    def __exit__(self, exc_type, exc, tb):
        self._stop.set()
        if self._tick:
            self._tick.join()
        if exc_type is not None:
            self.ui.clear_live()
            self.ui.to_log("       %s: stopped at %s of %s" % (self.label, fmt_n(self.done), fmt_n(self.total)))
            return False
        msg = self.summary or "%s: %s done" % (self.label, fmt_n(self.done))
        took = time.time() - self.start
        self.ui.line("  " + self.ui.green("✓") + " " + msg + self.ui.dim(" · took %s" % fmt_time(took)),
                     "OK     " + msg + " · took %s" % fmt_time(took), kind="ok", text=msg, took=round(took, 1))
        return False


class Spinner:
    """with ui.spinner("Saving tags") as s: ...   (for steps with no countable progress)"""
    FRAMES = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"

    def __init__(self, ui, label):
        self.ui, self.label, self.summary = ui, label, None
        self.stop = threading.Event()
        self.thread = None
        self.start = 0.0

    def __enter__(self):
        self.start = time.time()
        self.ui.to_log("       %s..." % self.label)
        if self.ui.events:
            self.ui.emit("working", label=self.label)
        elif self.ui.tty:
            self.thread = threading.Thread(target=self._spin)
            self.thread.daemon = True
            self.thread.start()
        return self

    def _spin(self):
        i = 0
        cols = shutil.get_terminal_size((80, 20)).columns
        while not self.stop.wait(0.1):
            self.ui.live_line("  %s %s  %s" % (self.ui.cyan(self.FRAMES[i % len(self.FRAMES)]),
                                               clip(self.label, cols - 16),
                                               self.ui.dim(fmt_time(time.time() - self.start))))
            i += 1

    def __exit__(self, exc_type, exc, tb):
        self.stop.set()
        if self.thread:
            self.thread.join()
        if exc_type is not None:
            self.ui.clear_live()
            return False
        msg = self.summary or self.label
        took = time.time() - self.start
        self.ui.line("  " + self.ui.green("✓") + " " + msg + self.ui.dim(" · took %s" % fmt_time(took)),
                     "OK     " + msg + " · took %s" % fmt_time(took), kind="ok", text=msg, took=round(took, 1))
        return False


ui = UI()


def die(msg, hint=None, code=1):
    ui.fail(msg)
    if hint:
        for h in hint.splitlines():
            ui.say(h)
    sys.exit(code)


def run_main(main):
    try:
        main()
    except KeyboardInterrupt:
        ui.clear_live()
        ui.line("")
        ui.warn("Stopped. Run the same command again to carry on where it left off.")
        sys.stdout.flush()
        os._exit(130)  # don't wait for lookups still in flight
    except SystemExit:
        raise
    except Exception as e:  # anything unexpected: short message on screen, full details in the log
        ui.clear_live()
        ui.fail("Something unexpected went wrong: %s" % e)
        ui.to_log(traceback.format_exc())
        if ui.log:
            ui.say("The details are in %s." % pretty_path(ui.log.name))
        else:
            traceback.print_exc()
        sys.exit(1)
