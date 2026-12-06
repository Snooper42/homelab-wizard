"""The review: books that look misfiled, and the page that shows every change before it is applied.
"""

import re
import subprocess
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path

from books_ui import ui
from books_config import me
from books_words import nk, strip_junk
from books_covers import COVERS, is_strong


def html_text(s):
    import html
    return html.unescape(re.sub(r"<[^>]+>", " ", s or "")).replace("\xa0", " ")


def file_metadata(ebook_meta, path):
    """Title and authors stored inside the book file itself."""
    try:
        out = subprocess.run([ebook_meta, path], capture_output=True, text=True, timeout=60).stdout
    except Exception:
        return None
    title = re.search(r"^Title\s*:\s*(.+)$", out, re.M)
    auth = re.search(r"^Author\(s\)\s*:\s*(.+)$", out, re.M)
    if not title:
        return None
    a = re.sub(r"\s*\[[^\]]*\]", "", auth.group(1)).strip() if auth else ""
    return title.group(1).strip(), a


def misfile_checks(books, ebook_meta, workers):
    issues = {b["id"]: [] for b in books}
    groups = {}
    for b in books:
        groups.setdefault((nk(strip_junk(b["title"])), nk(b["authors"])), []).append(b)
    for g in groups.values():
        if len(g) > 1:
            for b in g:
                issues[b["id"]].append("%d books share this exact title and author: duplicates, or some are "
                                       "a different book" % len(g))
    numbered = {}
    for b in books:
        if b.get("series") and b.get("series_index"):
            numbered.setdefault((nk(b["series"]), float(b["series_index"])), []).append(b)
    for (s, i), g in numbered.items():
        if len({nk(x["title"]) for x in g}) > 1:
            for b in g:
                issues[b["id"]].append("%s #%g is also used by: %s" % (
                    b["series"], i, ", ".join('"%s"' % x["title"] for x in g if x is not b)))
    # title and author swapped, or an author field holding a series name
    series_names = {nk(b["series"]) for b in books if b.get("series")}
    author_names = {nk(a) for b in books for a in b["authors"].split(" & ") if a.strip()}
    for b in books:
        auths = [nk(a) for a in b["authors"].split(" & ") if a.strip()]
        if any(a in series_names for a in auths) or (nk(b["title"]) in author_names and nk(b["title"]) not in auths):
            issues[b["id"]].append("the title and author look swapped or wrong")
    # a description that is clearly about another author's book: their name AND one of their
    # titles, for authors with several books here (blurbs quoting other writers are normal)
    by_author = {}
    for b in books:
        for a in b["authors"].split(" & "):
            if a.strip():
                by_author.setdefault(a.strip(), []).append(strip_junk(b["title"]))
    for b in books:
        text = html_text(b.get("comments")).lower()
        own = [a.strip().lower() for a in b["authors"].split(" & ") if a.strip()]
        if not text or any(o and o in text for o in own):
            continue  # descriptions that name their own author are normal blurbs
        for name, titles in by_author.items():
            low = name.lower()
            if low in own or len(titles) < 2 or len(name.split()) < 2:
                continue
            if not re.search(r"\b%s\b" % re.escape(low), text):
                continue
            named = [t for t in titles if len(t) >= 6 and nk(t) != nk(b["title"]) and nk(t) in nk(text)]
            if named:
                issues[b["id"]].append('the description is about %s ("%s"), not %s' % (
                    name, named[0], b["authors"] or "?"))
                break
    # what the book file itself says
    todo = [b for b in books if b["formats"]]
    if ebook_meta and todo:
        ex = ThreadPoolExecutor(max_workers=workers)
        try:
            with ui.progress(len(todo), "Book files") as bar:
                futs = {ex.submit(file_metadata, ebook_meta, b["formats"][0]): b for b in todo}
                for f in as_completed(futs):
                    b = futs[f]
                    bar.update(note=b["title"])
                    res = f.result()
                    if not res:
                        continue
                    ftitle, fauth = res
                    # a completely different author inside the file is the strong signal
                    # (titles alone vary too much: "The Secret" vs "The Secret of Secrets")
                    adiff = fauth and nk(fauth) not in ("unknown", "") and \
                        not set(nk(fauth).split()) & set(nk(b["authors"]).split())
                    if adiff:
                        issues[b["id"]].append('the book file itself says "%s" by %s' % (ftitle, fauth))
                        b["file_says"] = (ftitle, fauth)
                bar.note = ""
                bar.summary = "Compared Calibre's details with each book file"
        except KeyboardInterrupt:
            try:
                ex.shutdown(wait=False, cancel_futures=True)
            except TypeError:
                ex.shutdown(wait=False)
            raise
        ex.shutdown()
    return {k: v for k, v in issues.items() if v}


PAGE_CSS = """
:root{--bg:#fafaf9;--fg:#1c1917;--muted:#78716c;--card:#fff;--line:#e7e5e4;--warn:#b45309;--ok:#15803d;--old:#a8a29e}
@media (prefers-color-scheme:dark){:root{--bg:#1c1917;--fg:#f5f5f4;--muted:#a8a29e;--card:#292524;--line:#44403c;--warn:#f59e0b;--ok:#4ade80;--old:#78716c}}
body{background:var(--bg);color:var(--fg);font:15px/1.45 -apple-system,system-ui,sans-serif;margin:0 auto;padding:24px 16px 64px;max-width:1100px}
h1{font-size:26px;margin:0 0 4px}h2{font-size:19px;margin:36px 0 6px}p.lead{color:var(--muted);margin:0 0 10px}
nav{display:flex;flex-wrap:wrap;gap:8px;margin:14px 0 0}nav a{color:var(--fg);text-decoration:none;background:var(--card);border:1px solid var(--line);border-radius:999px;padding:4px 12px;font-size:14px}
code{background:var(--card);border:1px solid var(--line);border-radius:4px;padding:1px 5px;font-size:13px}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(320px,1fr));gap:12px}
.card,.swap,.edit{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:12px;display:flex;gap:12px}
.card img,.card .none{width:84px;height:126px;object-fit:cover;border-radius:4px;flex:none}
.t{font-weight:600;min-width:0}.t span{font-weight:400;color:var(--muted)}
ul{margin:6px 0 0;padding-left:18px;font-weight:400;color:var(--warn)}
.swap{align-items:flex-start;margin-bottom:10px}.swap .t{flex:1}
figure{margin:0;text-align:center}figure img,figure .none{width:130px;height:195px;object-fit:cover;border-radius:4px;border:1px solid var(--line)}
figcaption{font-size:12px;color:var(--muted)}.why{color:var(--warn);font-weight:400;margin:6px 0}
.id{font-size:12px}li.strong{font-weight:600}
.file{font:12px ui-monospace,monospace;color:var(--muted);word-break:break-all;font-weight:400}
.none{display:flex;align-items:center;justify-content:center;background:var(--line);color:var(--muted);font-size:12px}
.edits{display:grid;grid-template-columns:repeat(auto-fill,minmax(340px,1fr));gap:10px}
.edit{flex-direction:column;gap:4px}.edit table{border-collapse:collapse;font-size:14px;width:100%}
.edit td{padding:3px 6px 3px 0;vertical-align:top}.edit td.f{color:var(--muted);white-space:nowrap;width:1%}
.edit del{color:var(--old)}.edit ins{text-decoration:none;color:var(--ok);font-weight:600}
@media (max-width:600px){.swap{flex-wrap:wrap}figure img,figure .none{width:110px;height:165px}}
"""

FIELD_NAMES = {"title": "Title", "series": "Series", "series_index": "Number", "publisher": "Publisher",
               "tags": "Genre"}


def write_review_page(path, edits, checks, swaps, no_better, script):
    import html
    e = html.escape

    def img(rel):
        return '<img src="%s" alt="">' % e(rel) if rel else '<div class="none">no cover</div>'

    def who(b, ident=False):
        s = "%s<br><span>%s</span>" % (e(b["title"]), e(b["authors"]))
        if b.get("series"):
            s += "<br><span>%s #%g</span>" % (e(b["series"]), float(b.get("series_index") or 0))
        if ident:
            size = " · %.1f MB" % (b["size"] / 1e6) if b.get("size") else ""
            s += '<br><span class="id">search <b>id:%s</b> in Calibre%s</span>' % (b["id"], size)
        return s

    cards_check = "".join(
        '<div class="card warn">%s<div class="t">%s<ul>%s</ul></div></div>' % (
            img(rel), who(b, True), "".join(
                '<li%s>%s</li>' % (' class="strong"' if is_strong(r) else "", e(r))
                for r in sorted(reasons, key=lambda r: not is_strong(r))))
        for b, rel, reasons in checks)

    def edit_card(b, changes):
        rows = "".join(
            '<tr><td class="f">%s</td><td>%s<ins>%s</ins><br><span class="file">%s</span></td></tr>' % (
                FIELD_NAMES.get(f, f), ("<del>%s</del> → " % e(str(old))) if str(old).strip() not in ("", "1.0") else "",
                e(str(new)), e(why))
            for f, old, new, why in changes)
        return '<div class="edit"><div class="t">%s<br><span class="id">id:%s</span></div><table>%s</table></div>' % (
            e(b["title"]) + "<br><span>%s</span>" % e(b["authors"]), b["id"], rows)

    cards_edit = "".join(edit_card(b, ch) for b, ch in edits)
    cards_swap = "".join(
        '<div class="swap"><div class="t">%s<p class="why">%s</p><p class="file">%s</p></div>'
        '<figure>%s<figcaption>now</figcaption></figure><figure>%s<figcaption>new</figcaption></figure></div>' % (
            who(b), e("; ".join(reasons)), e(COVERS + "/new/" + Path(new).name), img(old), img(new))
        for b, old, new, reasons in swaps)
    cards_none = "".join("<li>%s: %s</li>" % (e(b["title"]), e("; ".join(r))) for b, r in no_better)
    n_edits = sum(len(c) for _, c in edits)
    page = """<!doctype html><html><head><meta charset="utf-8"><title>Calibre review</title>
<meta name="viewport" content="width=device-width, initial-scale=1"><style>%(css)s</style></head><body>
<h1>Calibre review</h1>
<p class="lead">Made %(when)s. Nothing has been changed yet. When it all looks right, run <code>%(script)s</code>.
Want to leave some books alone? Add <code>--skip 123,456</code> with their ids. Everything can be put back with <code>%(undo)s</code>.</p>
<nav><a href="#check">Books to check · %(nc)d</a><a href="#edits">Detail changes · %(ne)d books</a><a href="#covers">New covers · %(ns)d</a></nav>
<h2 id="check">Books to check (%(nc)d)</h2>
<p class="lead">These might be misfiled or duplicated, so the script leaves their details and covers alone. Fix them in Calibre:
search the id, press <b>E</b>, correct the title, author and series. For true duplicates, keep the biggest copy and remove the rest.</p>
<div class="grid">%(checks)s</div>
<h2 id="edits">Changes to book details (%(ne)d books, %(nf)d changes)</h2>
<p class="lead">Titles tidied, series and publishers filled in, and genre tags corrected.</p>
<div class="edits">%(edits)s</div>
<h2 id="covers">New covers (%(ns)d)</h2>
<p class="lead">Don't like one? Delete its file from the <code>%(covers)s/new</code> folder next to this page before applying.
Your current covers are saved in <code>%(covers)s/current</code>.</p>
%(swaps)s
%(none_block)s
</body></html>""" % {
        "css": PAGE_CSS, "when": time.strftime("%d %b %Y, %H:%M"), "script": e(script), "undo": e(me("undo")),
        "nc": len(checks), "ne": len(edits), "nf": n_edits, "ns": len(swaps), "covers": COVERS,
        "checks": cards_check or "<p>Nothing looks misfiled or duplicated.</p>",
        "edits": cards_edit or "<p>No details need changing.</p>",
        "swaps": cards_swap or "<p>No covers need replacing.</p>",
        "none_block": ("<h2>Covers that look off, but no better one was found (%d)</h2><ul>%s</ul>"
                       % (len(no_better), cards_none)) if no_better else ""}
    Path(path).write_text(page, encoding="utf-8")
