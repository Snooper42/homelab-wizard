"""Covers: reading a picture's size and look, finding a sharper one, and where each is kept.
"""

import json
import os
import re
import shutil
import subprocess
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path

from books_ui import fmt_n, ui
from books_words import nk, strip_junk
import books_hardcover
from books_calibre import find_bin, NO_BROWSER


# ---------------------------------------------------------------- covers & misfiled books
COVERS = "calibre_covers"          # folder in Downloads: current/ (backups), new/ (proposed), applied/
REVIEW_PAGE = "calibre_review.html"
NONE_BETTER = "none-better.json"   # covers nothing better was found for, so each review doesn't look for them all again
LOOK_AGAIN = 30 * 86400


def image_size(path):
    """Width and height of a JPEG or PNG, read from the file header (no extra tools needed)."""
    import struct
    try:
        with open(path, "rb") as f:
            head = f.read(26)
            if head[:8] == b"\x89PNG\r\n\x1a\n":
                return struct.unpack(">II", head[16:24])
            if head[:2] != b"\xff\xd8":
                return None
            f.seek(2)
            while True:
                b = f.read(1)
                while b and b != b"\xff":
                    b = f.read(1)
                while b == b"\xff":
                    b = f.read(1)
                if not b:
                    return None
                m = b[0]
                if m in (0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF):
                    f.read(3)
                    h, w = struct.unpack(">HH", f.read(4))
                    return w, h
                if m in (0xD8, 0xD9) or 0xD0 <= m <= 0xD7:
                    continue
                (length,) = struct.unpack(">H", f.read(2))
                f.seek(length - 2, 1)
    except (OSError, struct.error):
        return None


def read_bmp(path):
    """Pixels of a 24/32-bit BMP (what macOS 'sips' produces) as (r, g, b) tuples."""
    import struct
    d = open(path, "rb").read()
    (off,) = struct.unpack("<I", d[10:14])
    w, h = struct.unpack("<ii", d[18:26])
    (bpp,) = struct.unpack("<H", d[28:30])
    (comp,) = struct.unpack("<I", d[30:34])
    if bpp not in (24, 32):
        return None
    step, row = bpp // 8, ((bpp * w + 31) // 32) * 4
    masks = None
    if bpp == 32 and comp in (3, 6):  # BI_BITFIELDS: channel order given by masks
        masks = struct.unpack("<III", d[54:66])

    def chan(v, m):
        if not m:
            return 0
        shift = (m & -m).bit_length() - 1
        return ((v & m) >> shift) * 255 // (m >> shift)

    px = []
    for y in range(abs(h)):
        line = d[off + y * row: off + (y + 1) * row]
        for x in range(w):
            if masks:
                v = int.from_bytes(line[x * 4:x * 4 + 4], "little")
                px.append((chan(v, masks[0]), chan(v, masks[1]), chan(v, masks[2])))
            else:
                b, g, r = line[x * step:x * step + 3]
                px.append((r, g, b))
    return px


def thumb_pixels(path, w=24, h=32):
    """A tiny w x h thumbnail as (r, g, b) tuples, via Pillow or the Mac's built-in sips."""
    try:
        from PIL import Image
        with Image.open(path) as im:
            raw = im.convert("RGB").resize((w, h)).tobytes()
            return [tuple(raw[i:i + 3]) for i in range(0, len(raw), 3)]
    except ImportError:
        pass
    except Exception:
        return None
    if shutil.which("sips"):
        import tempfile
        fd, tmp = tempfile.mkstemp(suffix=".bmp")
        os.close(fd)
        try:
            r = subprocess.run(["sips", "-s", "format", "bmp", "-z", str(h), str(w), path, "--out", tmp],
                               capture_output=True)
            if r.returncode == 0:
                px = read_bmp(tmp)
                return px if px and len(px) == w * h else None
        except Exception:
            return None
        finally:
            if os.path.exists(tmp):
                os.remove(tmp)
    return None


def looks_alike(a, b):
    """True if two images look like the same artwork (e.g. a small and a sharp copy)."""
    pa, pb = thumb_pixels(a, 12, 18), thumb_pixels(b, 12, 18)
    if not pa or not pb:
        return False
    diff = sum(abs(x - y) for p, q in zip(pa, pb) for x, y in zip(p, q)) / (3.0 * 255 * len(pa))
    return diff < 0.15


def image_stats(path):
    """(share of near-white pixels, average colourfulness) from a tiny thumbnail, or None."""
    px = thumb_pixels(path)
    if not px:
        return None
    white = sum(1 for r, g, b in px if r > 225 and g > 225 and b > 225) / float(len(px))
    colour = sum((max(p) - min(p)) / 255.0 for p in px) / len(px)
    return white, colour


def cover_problems(path):
    if not path or not os.path.exists(path):
        return ["no cover"]
    probs = []
    size = image_size(path)
    if size:
        w, h = size
        if w < 250 or h < 375:  # only really tiny ones; ~330x500 is normal for ebooks
            probs.append("very low resolution (%dx%d)" % (w, h))
        ratio = h / float(w) if w else 0
        if ratio < 1.1:
            probs.append("not book-shaped (square or wide)")
        elif ratio > 1.9:
            probs.append("unusually tall and thin")
    st = image_stats(path)
    if st and st[0] > 0.78 and st[1] < 0.06:
        probs.append("looks like a plain title page, not a cover")
    return probs


def safe_name(b):
    return "%s - %s.jpg" % (b["id"], re.sub(r"[^\w\- ]+", "", b["title"])[:60].strip())


def is_strong(reason):
    """Misfile signals (vs. plain 'duplicate' or 'same series number' notes)."""
    return not reason[0].isdigit() and "is also used by" not in reason


def cover_file(folder, bid):
    hits = sorted(Path(folder).glob("%s - *.jpg" % bid)) if Path(folder).exists() else []
    return hits[0] if hits else None


def cover_mark(b, new_titles):
    """What the look for a better cover was about: the picture as it is, and the title it was looked for by."""
    try:
        st = os.stat(b.get("cover") or "")
        size = [st.st_size, int(st.st_mtime)]
    except OSError:
        size = []
    return [size, new_titles.get(b["id"], b["title"]), b["authors"], bool(books_hardcover.key()), (b.get("identifiers") or {}).get("isbn") if isinstance(b.get("identifiers"), dict) else None]


def none_better(covers):
    try:
        known = json.loads((covers / NONE_BETTER).read_text(encoding="utf-8"))
        return {k: v for k, v in known.items() if 0 <= time.time() - v["at"] < LOOK_AGAIN}
    except (OSError, ValueError, TypeError, KeyError, AttributeError):
        return {}


def keep_none_better(covers, known):
    try:
        tmp = covers / (NONE_BETTER + ".new")
        tmp.write_text(json.dumps(known), encoding="utf-8")
        os.replace(str(tmp), str(covers / NONE_BETTER))
    except OSError:
        pass  # looked for again next time


def propose_covers(args, books, covers, hold, new_titles):
    """Check every cover; download better ones for those that look off."""
    forced = [nk(x) for x in re.split(r"[;\n]", args.covers_for or "") if x.strip()]
    for sub in ("current", "new"):
        d = covers / sub
        if sub == "new" and d.exists():
            shutil.rmtree(str(d))  # proposals from an earlier review
        d.mkdir(parents=True, exist_ok=True)
    flagged = []
    with ui.progress(len(books), "Covers") as bar:
        for b in books:
            bar.update(note=b["title"])
            cover = b.get("cover") or ""
            if cover and os.path.exists(cover) and not cover_file(covers / "applied", b["id"]):
                try:  # backup copy (never overwritten while an --undo may still need it)
                    old = cover_file(covers / "current", b["id"])
                    if old:
                        old.unlink()
                    shutil.copy2(cover, str(covers / "current" / safe_name(b)))
                except OSError:
                    pass
            probs = cover_problems(cover)
            if forced and any(f in nk(b["title"]) for f in forced):
                probs = probs or ["you asked for a new cover"]
            if probs and b["id"] not in hold:
                flagged.append((b, probs))
        bar.note = ""
        bar.summary = "Checked %s covers: %s look off" % (fmt_n(len(books)), fmt_n(len(flagged)))
    swaps, no_better = [], []
    if not flagged:
        return swaps, no_better
    known, came = none_better(covers), []
    todo = []
    for b, probs in flagged:
        if known.get(str(b["id"]), {}).get("of") == cover_mark(b, new_titles) and "you asked for a new cover" not in probs:
            no_better.append((b, probs))
        else:
            todo.append((b, probs))
    if not todo:
        return swaps, no_better
    flagged = todo
    fetch_bin = find_bin("fetch-ebook-metadata", args.calibre_dir)

    def get(b, probs):
        """Same edition (ISBN) first, then a title search. Keep the first good result."""
        dest = str(covers / "new" / safe_name(b))
        old = b.get("cover") or ""
        sharpen_only = all(p.startswith("very low resolution") for p in probs)
        ids = b.get("identifiers") or {}
        isbn = ids.get("isbn") if isinstance(ids, dict) else None
        title = new_titles.get(b["id"], b["title"])
        tries = ([["--isbn", isbn]] if isbn else []) + \
            [["--title", strip_junk(title)] + (["--authors", b["authors"].split(" & ")[0]] if b["authors"] else [])]
        for extra in tries + [None]:
            if os.path.exists(dest):
                os.remove(dest)
            try:
                if extra is None:
                    books_hardcover.cover(books_hardcover.find(title, b["authors"]), dest)
                else:
                    subprocess.run([fetch_bin] + extra + NO_BROWSER + ["--cover", dest, "--timeout", "30"],
                                   capture_output=True, timeout=180)
            except Exception:
                continue
            if not (os.path.exists(dest) and os.path.getsize(dest) > 0):
                continue
            came.append(b["id"])
            if cover_problems(dest):
                continue
            if sharpen_only:
                ow, oh = image_size(old) or (0, 0)
                nw, nh = image_size(dest) or (0, 0)
                if nw * nh <= ow * oh or not looks_alike(old, dest):
                    continue  # not the same artwork, or not actually sharper
            return dest
        if os.path.exists(dest):
            os.remove(dest)
        return None

    ex = ThreadPoolExecutor(max_workers=args.workers)
    try:
        with ui.progress(len(flagged), "New covers") as bar:
            futs = {ex.submit(get, b, probs): (b, probs) for b, probs in flagged}
            for f in as_completed(futs):
                b, probs = futs[f]
                bar.update(note=b["title"])
                new = f.result()
                (swaps.append((b, probs, new)) if new else no_better.append((b, probs)))
            bar.note = ""
            bar.summary = "Found better covers for %s of %s books" % (fmt_n(len(swaps)), fmt_n(len(flagged)))
    except KeyboardInterrupt:
        try:
            ex.shutdown(wait=False, cancel_futures=True)
        except TypeError:
            ex.shutdown(wait=False)
        raise
    ex.shutdown()
    for b, _, _ in swaps:
        known.pop(str(b["id"]), None)
    got = {b["id"] for b, _, _ in swaps}
    for b, _ in flagged:
        # Offline nothing comes for any book, which says nothing of this one.
        if came and b["id"] not in got:
            known[str(b["id"])] = {"of": cover_mark(b, new_titles), "at": time.time()}
    keep_none_better(covers, known)
    return swaps, no_better
