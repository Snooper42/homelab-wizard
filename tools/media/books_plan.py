"""Planning each book's changes: titles, series, publishers and genres, from what Calibre and the online
lookups say.
"""

import json
import re
from collections import Counter
from concurrent.futures import ThreadPoolExecutor, as_completed

from books_ui import fmt_n, ui
from books_words import ALL_GENRES, classify, clean_title, JUNK_PUBLISHERS, nk, norm, norm_key, numbered, OVERRIDES, part, same_book, without_author
from books_calibre import fetch_online, find_bin


# ---------------------------------------------------------------- planning
def junk_series(series, title):
    """'Liar's Poker Series' for the book 'Liar's Poker' isn't a real series."""
    return bool(re.search(r"\bseries$", series.strip(), re.I)) and \
        norm_key(re.sub(r"\s+series$", "", series.strip(), flags=re.I)) == norm_key(title)

def plan_book(b, online, keep_subtitles, shared=()):
    changes = {}
    notes = []
    authors = norm(b.get("authors", ""))
    named = without_author(b["title"], authors)
    in_title = numbered(named)
    own = in_title[2] if in_title else named
    if online and online.get("title") and not same_book(online["title"], own):
        notes.append(f"online match '{online['title']}' rejected (different book)")
        online = None

    new_title = clean_title(named, online and online.get("title"), keep_subtitles, shared)
    if new_title and new_title != b["title"]:
        changes["title"] = (b["title"], new_title, "cleaned title")

    key_title = norm_key(new_title)
    ov = {}
    for (t, a), v in OVERRIDES.items():
        t = nk(t)
        if (nk(key_title) == t or nk(key_title).startswith(t + " ")) and a in authors.lower():
            ov = v
            break

    # series
    cur_series = b.get("series") or ""
    if ov.get("series") and not cur_series:
        changes["series"] = ("", ov["series"], "known series")
        changes["series_index"] = (b.get("series_index"), ov["series_index"], "known series")
    elif not cur_series and in_title:
        changes["series"] = ("", in_title[0], "in the title")
        changes["series_index"] = (b.get("series_index"), in_title[1], "in the title")
    elif not cur_series and online and online.get("series") and not junk_series(online["series"], new_title):
        changes["series"] = ("", online["series"], "found online")
        idx = online.get("series_index")
        if idx:
            try:
                idx = float(idx)
                idx = int(idx) if idx.is_integer() else idx
                changes["series_index"] = (b.get("series_index"), idx, "found online")
            except ValueError:
                pass

    # publisher
    cur_pub = norm(b.get("publisher") or "")
    junk = cur_pub.lower().startswith(JUNK_PUBLISHERS)
    if ov.get("publisher") and ov["publisher"] != cur_pub:
        changes["publisher"] = (cur_pub, ov["publisher"], "known publisher")
    elif (not cur_pub or junk) and online and norm(online.get("publisher")) and \
            not norm(online["publisher"]).lower().startswith(JUNK_PUBLISHERS):  # one for another would never end
        changes["publisher"] = (cur_pub, norm(online["publisher"]),
                                "replaced junk publisher" if junk else "found online")

    # genre tag: your existing tags are respected; only known mislabels are fixed, and a
    # genre is added only to books with no tags at all
    tags = list(b["tags"])
    genre_tags = [t for t in tags if t in ALL_GENRES or " & " in t]
    new, reason = None, ""
    if ov.get("genre") and genre_tags != [ov["genre"]]:
        new, reason = ov["genre"], "known mislabel"
    elif not tags and online and online.get("subjects"):
        sug = classify(online["subjects"])
        if sug:
            new, reason = sug, "had no tags; from online categories"
    if new:
        new_tags = [t for t in tags if t not in genre_tags] + [new]
        changes["tags"] = (", ".join(tags), ", ".join(new_tags), reason)
    return changes, notes


def online_lookups(args, books, cache_path):
    cache = {}
    if cache_path.exists() and not args.refetch:
        try:
            cache = json.loads(cache_path.read_text())
        except ValueError:
            cache = {}
    fetch_bin = find_bin("fetch-ebook-metadata", args.calibre_dir)
    todo = [b for b in books if str(b["id"]) not in cache]
    saved = len(books) - len(todo)
    if saved:
        ui.ok("%s books already looked up last time (saved)" % fmt_n(saved))
    if todo:
        ex = ThreadPoolExecutor(max_workers=args.workers)
        try:
            with ui.progress(len(todo), "Looking up") as bar:
                futs = {ex.submit(fetch_online, fetch_bin, b["title"], b.get("authors"), b.get("series") or ""): b for b in todo}
                for n, f in enumerate(as_completed(futs), 1):
                    b = futs[f]
                    cache[str(b["id"])] = f.result()
                    bar.update(note=b["title"])
                    if n % 10 == 0:
                        cache_path.write_text(json.dumps(cache, indent=1))
                found = sum(1 for b in todo if cache.get(str(b["id"])))
                bar.note = ""
                bar.summary = "Looked up %s books (%s found online)" % (fmt_n(len(todo)), fmt_n(found))
        except KeyboardInterrupt:
            cache_path.write_text(json.dumps(cache, indent=1))  # keep what's done so far
            try:
                ex.shutdown(wait=False, cancel_futures=True)
            except TypeError:
                ex.shutdown(wait=False)
            raise
        ex.shutdown()
        cache_path.write_text(json.dumps(cache, indent=1))
    return cache


def with_changes(b, changes):
    """The book as Calibre has it once changes are made."""
    b = dict(b)
    for field, (_, new, _) in changes.items():
        b[field] = [t.strip() for t in new.split(",") if t.strip()] if field == "tags" else new
    return b


def plan_whole(books, look, keep_subtitles, hold):
    """{book id: (changes, notes)}, with what each change leads to: a cleaned title may match online, or need cleaning
    again ("Harbor (A Novel) [epub]"), and one book's title changes what its neighbours share. Planned one step at a
    time, each apply left the next look something new to find."""
    now = {b["id"]: b for b in books}
    out = {b["id"]: ({}, []) for b in books if b["id"] not in hold}
    for _ in range(8):
        heads = Counter(part(b["title"]) for b in now.values())
        shared = {h for h, n in heads.items() if h and n > 1}
        steps = {i: plan_book(now[i], look(i), keep_subtitles, shared) for i in out}
        for i, (step, notes) in steps.items():
            whole = out[i][0]
            for field, (old, new, why) in step.items():
                first = whole.get(field)
                whole[field] = (first[0] if first else old, new, first[2] if first else why)
            now[i] = with_changes(now[i], step)
            out[i] = (whole, notes)
        if not any(step for step, _ in steps.values()):
            break
    return {i: ({f: c for f, c in changes.items() if c[0] != c[1]}, notes) for i, (changes, notes) in out.items()}


def plan_details(books, cache, args, hold):
    """Detail changes for every book except the ones on hold (suspected misfiles, --skip)."""
    plan, edits, rows = {}, [], []
    fields, rejected = Counter(), 0
    planned = plan_whole(books, lambda i: None if args.no_online else cache.get(str(i)), args.keep_subtitles, hold)
    for b in books:
        if b["id"] in hold:
            continue
        changes, notes = planned[b["id"]]
        if changes:
            plan[b["id"]] = changes
            edits.append((b, [(f, old, new, why) for f, (old, new, why) in changes.items()]))
        for field, (old, new, why) in changes.items():
            rows.append([b["id"], b["title"], field, old, new, why])
            if field in FIELD_LABELS:
                fields[field] += 1
        for note in notes:
            rows.append([b["id"], b["title"], "(note)", "", "", note])
            rejected += 1
    return plan, edits, rows, fields, rejected


# ---------------------------------------------------------------- main
FIELD_LABELS = {"title": "titles cleaned up", "series": "series filled in", "publisher": "publishers filled in",
                "tags": "genre tags fixed"}
