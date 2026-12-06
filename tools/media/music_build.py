"""Building the cleaned copy: the saved plan, the report, copying, beets' import, genres and artwork, and
finishing up.
"""

import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import time
from collections import Counter, defaultdict
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from music_ui import die, fmt_n, fmt_time, pretty_path, ui
from music_config import reports_dir
from music_tags import _GENRE_NAMES, GENRES, is_audio_name, map_genre, read_all, scan_files, stage_name, VA, WORK
from music_setup import script_cmd
from music_plan import apply_edits, build_plan, copy_file
from music_beets import Beets, chunks, genre_field, id_query
from music_swap import count_audio
from music_genres import genre_safety_pass


# ============================================================== main steps
def state_paths(source):
    h = hashlib.sha1(str(source).encode()).hexdigest()[:10]
    base = None
    for cand in (Path.home(), Path("/config"), source / WORK):
        try:
            (cand / ".music-cleanup").mkdir(parents=True, exist_ok=True)
            if os.access(str(cand / ".music-cleanup"), os.W_OK):
                base = cand
                break
        except OSError:
            continue
    if base is None:
        die("Can't find a writable place for the cleanup's working files.")
    local = base / ".music-cleanup" / ("%s-%s" % (re.sub(r"\W+", "_", source.name)[:30], h))
    out = reports_dir()  # reports, logs and set-aside files go here
    work = source / WORK
    return {"local": local, "plan": local / "plan.json", "copied": local / "copied.txt",
            "beets": local / "beets", "work": work, "staging": work / "staging",
            "cleaned": work / "cleaned", "backup": work / "original", "done": local / "DONE",
            "final": local / "FINALIZED", "out": out,
            "needs": out / "Music - Needs Attention",
            "changes_csv": out / "music_cleanup_planned_changes.csv",
            "report_csv": out / "music_cleanup_album_report.csv",
            "log": out / "music_cleanup_log.txt",
            "details": out / "music_cleanup_details.log"}


def make_plan(source, sp, fresh=False):
    if sp["plan"].exists() and not fresh:
        return json.loads(sp["plan"].read_text())
    with ui.spinner("Finding music files") as s:
        files = scan_files(source)
        s.summary = "Found %s music files" % fmt_n(len(files))
        hidden = {p.parent for p in files if any(part.startswith(".") for part in p.relative_to(source).parts[:-1])}
    if not files:
        die("No music files found in %s" % source, "Is that the right folder? Is the drive plugged in?")
    tracks, unreadable = read_all(files)
    groups, loose, dupes, stats, genre_counts = build_plan(source, tracks)
    entries = []
    for gi, g in enumerate(groups, 1):
        bucket = "full" if len(g["tracks"]) >= 3 else "small"
        used = set()
        for t in g["tracks"]:
            name = stage_name(t["src"])
            base, ext = os.path.splitext(name)
            n = 1
            while name.casefold() in used:
                n += 1
                name = "%s (%d)%s" % (base, n, ext)
            used.add(name.casefold())
            entries.append({"src": t["src"], "dst": "%s/%05d/%s" % (bucket, gi, name),
                            "edits": t["edits"], "size": t["size"]})
    used = set()
    for t in loose:
        name = stage_name(t["src"])
        base, ext = os.path.splitext(name)
        n = 1
        while name.casefold() in used:
            n += 1
            name = "%s (%d)%s" % (base, n, ext)
        used.add(name.casefold())
        entries.append({"src": t["src"], "dst": "loose/" + name, "edits": t["edits"], "size": t["size"]})
    for t in dupes:
        name = stage_name(t["src"])
        base, ext = os.path.splitext(name)
        n = 1
        while ("dupes/" + name).casefold() in used:
            n += 1
            name = "%s (%d)%s" % (base, n, ext)
        used.add(("dupes/" + name).casefold())
        entries.append({"src": t["src"], "dst": "dupes/" + name, "edits": {}, "size": t["size"]})
    plan = {
        "source": str(source), "entries": entries, "unreadable": unreadable,
        "stats": dict(stats), "genres": {k: dict(v) for k, v in genre_counts.items()},
        "albums": len(groups), "full": sum(len(g["tracks"]) >= 3 for g in groups),
        "loose": len(loose), "hidden_dirs": len(hidden), "total_bytes": sum(e["size"] for e in entries),
                "changes": [[t["src"], k if k != "_rawdel" else "removed tag",
                     "; ".join(t["genres"]) if k == "genre" else
                     (str(t.get(k, "")) if not k.startswith("_") else ""), str(v)]
                    for t in tracks for k, v in t["edits"].items()],
    }
    sp["local"].mkdir(parents=True, exist_ok=True)
    sp["plan"].write_text(json.dumps(plan))
    return plan


def print_report(plan, sp):
    n = len(plan["entries"]) + len(plan["unreadable"])
    size = plan["total_bytes"]
    ui.kv("Music files", "%s  (%s)" % (fmt_n(n), "%.1f GB" % (size / 1e9) if size >= 1e9 else "%d MB" % (size / 1e6)))
    ui.kv("Albums", "%s  (%s with 3+ tracks)" % (fmt_n(plan["albums"]), fmt_n(plan["full"])))
    if plan.get("hidden_dirs"):
        ui.kv("Dot-named folders", "%s  (included; their names get a … instead)" % fmt_n(plan["hidden_dirs"]))
    if plan["loose"]:
        ui.kv("Loose tracks", fmt_n(plan["loose"]) + "  (no album name)")
    if plan["unreadable"]:
        ui.kv("Unreadable", "%s  (copies go to %s)" % (fmt_n(len(plan["unreadable"])), pretty_path(sp["needs"])))
    stats = [(k, v) for k, v in plan["stats"].items() if v]
    ui.say()
    if stats:
        ui.say(ui.bold("Fixes planned"), log=False)
        ui.to_log("Fixes planned")
        for k, v in sorted(stats, key=lambda kv: -kv[1]):
            if v == 1:  # "1 album", not "1 albums"
                k = re.sub(r"^(albums|tracks|junk genres|duplicate copies)\b",
                           lambda m: {"albums": "album", "tracks": "track", "junk genres": "junk genre",
                                      "duplicate copies": "duplicate copy"}[m.group(1)], k)
            ui.say("%9s  %s" % (fmt_n(v), k))
    else:
        ui.say("No tag fixes needed.")

    totals, sources = Counter(), defaultdict(Counter)
    for raw, d in plan["genres"].items():
        for tgt, c in d.items():
            totals[tgt] += c
            sources[tgt][raw] += c
    before = len([g for g in plan["genres"] if g != "(none)"])
    after = len([g for g in totals if g != "(no match)"])
    ui.say()
    ui.say(ui.bold("Genres") + "  %d now → %d after" % (before, after), log=False)
    ui.to_log("Genres  %d now -> %d after" % (before, after))
    for tgt in sorted([g for g, _ in GENRES if totals.get(g)], key=lambda g: -totals[g]) + ["(no match)"]:
        if not totals.get(tgt):
            continue
        src = [r for r, _ in sources[tgt].most_common()]
        shown = ", ".join(src[:4]) + (ui.dim(" +%d more" % (len(src) - 4)) if len(src) > 4 else "")
        label = tgt if tgt != "(no match)" else "(no genre yet)"
        if tgt == "(no match)":
            shown = ui.dim("looked up online during run")
        ui.say("  %-20s %7s   %s" % (label, fmt_n(totals[tgt]), shown))

    csv_path = sp["changes_csv"]
    csv_path.parent.mkdir(parents=True, exist_ok=True)
    import csv
    with open(str(csv_path), "w", newline="", encoding="utf-8") as fh:
        w = csv.writer(fh)
        w.writerow(["file", "field", "old", "new"])
        w.writerows(plan["changes"])
    est = plan["full"] * 3 + (plan["albums"] + plan["loose"]) * 1.2 + n * 0.05
    ui.say()
    ui.kv("Every change", pretty_path(csv_path))
    ui.kv("Time for run", "about a minute" if est < 90 else "about %d minutes" % round(est / 60)
          if est < 5400 else "about %.1f hours" % (est / 3600))
    ui.result(action="scan", ok=True, files=n, bytes=size, albums=plan["albums"], full_albums=plan["full"],
              loose=plan["loose"], unreadable=len(plan["unreadable"]), dot_folders=plan.get("hidden_dirs", 0),
              fixes=plan["stats"], genres={"before": before, "after": after, "totals": dict(totals)},
              estimate_seconds=int(est), changes_csv=str(csv_path))


def do_copy(plan, sp):
    staging = sp["staging"]
    done = set()
    if sp["copied"].exists():
        done = set(sp["copied"].read_text(encoding="utf-8").splitlines())
    todo = [e for e in plan["entries"] if e["dst"] not in done]
    if not todo:
        ui.ok("All files already copied")
        return
    # fast copies: APFS clones on a Mac, reflinks on btrfs/XFS; test once, else plain copy
    mode = "copy"
    sp["work"].mkdir(parents=True, exist_ok=True)
    probe = sp["work"] / ".probe"
    for cand, cmd in (("clone", ["cp", "-c"]), ("reflink", ["cp", "--reflink=always"])):
        if (cand == "clone") != (sys.platform == "darwin") or not shutil.which("cp"):
            continue
        ok = subprocess.run(cmd + [todo[0]["src"], str(probe)], capture_output=True).returncode == 0
        if probe.exists():
            probe.unlink()
        if ok:
            mode = cand
            break
    need = sum(e["size"] for e in todo)
    free = shutil.disk_usage(str(sp["work"])).free
    if mode == "copy" and need * 1.05 + 1e9 > free and not os.environ.get("MUSIC_CLEANUP_SKIP_SPACE"):
        die("Not enough free space on that drive: need about %.1f GB, have %.1f GB." % (need / 1e9, free / 1e9),
            "Free up some space and run the same command again. Nothing has been changed.")
    ui.to_log("       copy method: %s, %.1f GB, %.1f GB free" % (mode, need / 1e9, free / 1e9))
    problems = []
    with open(str(sp["copied"]), "a", encoding="utf-8") as log, ui.progress(len(todo), "Copying") as bar:
        for n, e in enumerate(todo, 1):
            dst = staging / e["dst"]
            dst.parent.mkdir(parents=True, exist_ok=True)
            bar.update(note=Path(e["src"]).name)
            try:
                copy_file(e["src"], str(dst), mode)
            except FileNotFoundError:
                problems.append("gone since the scan: %s" % e["src"])
                log.write(e["dst"] + "\n")
                continue
            except OSError as ex:
                problems.append("couldn't copy %s (%s); it stays only in your originals" % (e["src"], ex))
                continue
            try:
                apply_edits(str(dst), e["edits"])
            except Exception as ex:
                problems.append("couldn't write tags to %s (%s); kept as it was" % (e["src"], ex))
            log.write(e["dst"] + "\n")
            if n % 200 == 0:
                log.flush()
        bar.note = ""
        bar.summary = "Copied %s files and fixed their tags (your originals are untouched)" % fmt_n(len(todo))
    for p in problems[:5]:
        ui.warn(p)
    for p in problems[5:]:
        ui.to_log("NOTE   " + p)
    if len(problems) > 5:
        ui.warn("...and %d more like that (all listed in the log)" % (len(problems) - 5))


def do_import(sp, offline):
    b = Beets(sp)
    st = sp["staging"]
    passes = [("full", [], "Albums"), ("small", ["-A"], "Singles"), ("loose", ["-A", "-s"], "Loose")]
    for name, flags, label in passes:
        d = st / name
        total = count_audio(d)
        if not total:
            continue
        if offline and "-A" not in flags:
            flags = flags + ["-A"]
        for attempt in (1, 2):
            with ui.progress(total, label) as bar:
                rc = b.run_watching(["import", "-q"] + flags + [str(d)], lambda: total - count_audio(d), bar)
                bar.summary = {"full": "Organized %s tracks on full albums%s",
                               "small": "Organized %s tracks from partial albums and singles%s",
                               "loose": "Organized %s loose tracks%s"}[name] % (
                    fmt_n(total), " (checked against MusicBrainz)" if name == "full" and not offline else "")
                if rc != 0:
                    bar.summary = "%s: beets stopped early" % label
            if rc == 0:
                break
            if attempt == 1:
                ui.warn("beets hit a problem on this step; trying it once more...")
                total = count_audio(d) or total
            else:
                die("beets keeps failing on this step, so I stopped. Nothing in your music folder was changed.",
                    "The details are in %s." % pretty_path(sp["details"]))
    with ui.spinner("Saving the tidied tags into the files") as s:
        # beets drops the compilation flag on as-is albums; put it back for real compilations
        b.run("modify", "-y", "-a", "albumartist::^%s$" % VA, "comp=1")
        b.run("write")  # make file tags match beets (e.g. "feat." moved into titles)
        s.summary = "Saved the tidied tags into the files"


def do_genres_and_art(sp, offline):
    b = Beets(sp)
    if offline:
        return
    gf = genre_field()
    empty = [l.split("\t")[0] for l in b.lines("ls", "-a", "-f", "$id\t$" + gf) if not l.split("\t")[1].strip()]
    if empty:
        with ui.progress(len(empty), "Genres") as bar:
            for ch in chunks(empty, 10):
                b.run("lastgenre", "-f", *id_query(ch))
                bar.update(len(ch))
            bar.summary = "Looked up genres for %s albums that had none" % fmt_n(len(empty))
    fix = defaultdict(list)
    for l in b.lines("ls", "-a", "-f", "$id\t$" + gf):
        aid, genre = l.split("\t", 1)
        genre = re.split(r";\s*|,\s*", genre)[0].strip()
        if genre and genre not in _GENRE_NAMES:
            fix[map_genre([genre]) or ""].append(aid)
    with ui.spinner("Folding new genres into your list") as s:
        for target, ids in fix.items():
            for ch in chunks(ids):
                b.run("modify", "-y", "-a", *id_query(ch), "%s=%s" % (gf, target))
        b.run("write")
        s.summary = "Every album now uses one of your %d genres" % len(GENRES)
    # artwork: fetch only for albums where some track still has none
    from mediafile import MediaFile
    rows = b.lines("ls", "-f", "$album_id\t$path")

    def lacks(row):
        aid, path = row.split("\t", 1)
        try:
            return aid if aid and not MediaFile(path).images else None
        except Exception:
            return None

    need = set()
    with ui.progress(len(rows), "Artwork") as bar, ThreadPoolExecutor(max_workers=8) as ex:
        for a in ex.map(lacks, rows):
            if a:
                need.add(a)
            bar.update()
        bar.summary = "Checked artwork: %s albums have none" % fmt_n(len(need)) if need \
            else "Checked artwork: every album has cover art"
    if need:
        ids = sorted(need, key=int)
        with ui.progress(len(ids), "Covers") as bar:
            for ch in chunks(ids, 10):
                b.run("fetchart", *id_query(ch))
                b.run("embedart", "-y", *id_query(ch))
                bar.update(len(ch))
            bar.summary = "Looked for cover art for %s albums" % fmt_n(len(ids))


def musicbrainz_reachable():
    url = "https://musicbrainz.org/ws/2/release/?query=test&limit=1&fmt=json"
    headers = {"User-Agent": "music-cleanup/1.0 ( beets )"}
    try:
        import requests
        requests.get(url, timeout=20, headers=headers)
        return True
    except ImportError:
        pass
    except Exception:
        return False
    import urllib.request
    import urllib.error
    try:
        urllib.request.urlopen(urllib.request.Request(url, headers=headers), timeout=20).read(64)
        return True
    except urllib.error.HTTPError:
        return True  # server answered (e.g. busy) - it's reachable
    except Exception:
        return False


def write_ignore_markers(folder):
    """Tell Navidrome / Plex / Jellyfin to skip a folder."""
    for marker, text in ((".ndignore", ""), (".plexignore", "*\n"), (".ignore", "")):
        try:
            (folder / marker).write_text(text)
        except OSError:
            pass


def finish(plan, sp):
    b = Beets(sp)
    needs = sp["needs"]
    genre_safety_pass(sp)
    with ui.spinner("Final checks and reports") as s:
        for p in [p for p in sp["staging"].rglob("*") if p.is_file() and is_audio_name(p.name)]:
            rel = p.relative_to(sp["staging"])
            if rel.parts[0] == "dupes":
                dst = needs / "duplicates" / Path(*rel.parts[1:])
            else:
                dst = needs / "not imported" / rel
            dst.parent.mkdir(parents=True, exist_ok=True)
            shutil.move(str(p), str(dst))
        for src in plan["unreadable"]:
            dst = needs / "unreadable" / os.path.relpath(src, plan["source"])
            dst.parent.mkdir(parents=True, exist_ok=True)
            if not dst.exists():
                shutil.copy2(src, str(dst))
        shutil.rmtree(str(sp["staging"]), ignore_errors=True)

        in_lib = len(b.lines("ls", "-f", "$id\t$path"))
        in_needs = count_audio(needs)
        expected = len(plan["entries"]) + len(plan["unreadable"])
        import csv
        albums = b.lines("ls", "-a", "-f", "$id\t$albumartist\t$album\t$year\t$" + genre_field()
                         + "\t$data_source\t$path")
        counts = Counter(l.split("\t")[0] for l in b.lines("ls", "-f", "$album_id\t$id"))
        same = Counter((l.split("\t")[1].casefold(), l.split("\t")[2].casefold()) for l in albums)
        with open(str(sp["report_csv"]), "w", newline="", encoding="utf-8") as fh:
            w = csv.writer(fh)
            w.writerow(["Album Artist", "Album", "Year", "Genre", "Tracks", "Matched online", "Folder", "Note"])
            for l in albums:
                aid, aa, al, yr, ge, ds, path = (l.split("\t") + [""] * 7)[:7]
                note = "same name as another album: duplicate or different edition?" \
                    if same[(aa.casefold(), al.casefold())] > 1 else ""
                w.writerow([aa, al, yr if yr.strip("0") else "", ge, counts.get(aid, 0),
                            "yes" if ds.strip() and ds != "$data_source" else "",
                            os.path.relpath(path, str(sp["cleaned"])), note])
        twins = sum(1 for v in same.values() if v > 1)
        sp["done"].write_text(time.strftime("%Y-%m-%d %H:%M"))
        s.summary = "Final checks done"

    all_ok = in_lib + in_needs >= expected
    ui.say()
    ui.rule()
    if all_ok:
        ui.line("  " + ui.green("✓ Done. Your cleaned library is ready.") + " " + ui.dim("Your player still shows the old one."),
                "DONE   cleaned library ready")
    else:
        ui.line("  " + ui.yellow("! Done, but some files are unaccounted for (see below)."), "DONE   with missing files")
    ui.rule()
    ui.kv("In the library", "%s tracks" % fmt_n(in_lib), 18)
    if in_needs:
        ui.kv("Set aside for you", "%s  (duplicates / unreadable → %s)" % (fmt_n(in_needs), pretty_path(needs)), 18)
    ui.kv("Accounted for", "%s of %s %s" % (fmt_n(in_lib + in_needs), fmt_n(expected),
                                             ui.green("✓") if all_ok else ui.red("← some are missing (see the log)")), 18)
    if twins:
        ui.kv("Same-name albums", "%d  (marked in the album report: duplicate or edition?)" % twins, 18)
    ui.kv("Took", fmt_time(time.time() - ui.started), 18)
    ui.say()
    ui.say("In %s:" % pretty_path(sp["out"]), log=False)
    for f, what in ((sp["report_csv"], "the finished album list"), (sp["changes_csv"], "every tag change"),
                    (sp["log"], "what happened, step by step"), (sp["details"], "technical details, if anything goes wrong")):
        ui.say("  %-36s %s" % (f.name, ui.dim(what)), log=False)
    ui.say()
    ui.say("Next, swap it in (Navidrome is paused and backed up for you):")
    ui.cmd(script_cmd(plan["source"], "finalize"))
    ui.result(action="run", ok=all_ok, in_library=in_lib, set_aside=in_needs, expected=expected,
              same_name_albums=twins, album_report=str(sp["report_csv"]), changes_csv=str(sp["changes_csv"]),
              needs_attention=str(needs), log=str(sp["log"]), details=str(sp["details"]))
