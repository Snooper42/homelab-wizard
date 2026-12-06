"""Writing to Calibre: new covers, metadata into the book files, and undoing the last apply.
"""

import json
import shutil
from datetime import datetime
from pathlib import Path

from books_ui import die, fmt_n, pretty_path, ui
from books_config import confirm
from books_calibre import run
from books_covers import cover_file, COVERS


def set_covers(files, calibredb, lib, covers, label="Covers", undo=False):
    (covers / "applied").mkdir(parents=True, exist_ok=True)
    done = []
    with ui.progress(len(files), label) as bar:
        for p in files:
            bid = p.name.split(" - ")[0]
            bar.update(note=p.stem.split(" - ", 1)[-1])
            try:
                run([calibredb, "set_metadata", "--library-path", lib, "--field", "cover:%s" % p, bid])
                done.append(bid)
                if undo:
                    for a in (covers / "applied").glob("%s - *.jpg" % bid):
                        a.unlink()
                else:
                    shutil.move(str(p), str(covers / "applied" / p.name))
            except Exception as e:
                ui.to_log("NOTE   cover for book %s: %s" % (bid, e))
        bar.summary = "%s %s cover%s" % ("Restored" if undo else "Replaced", fmt_n(len(done)),
                                          "" if len(done) == 1 else "s")
    return done


def embed(ids, calibredb, lib):
    ids = sorted({str(i) for i in ids}, key=int)
    if not ids:
        return
    with ui.progress(len(ids), "Book files") as bar:
        for i in range(0, len(ids), 10):
            try:
                run([calibredb, "embed_metadata", "--library-path", lib] + ids[i:i + 10])
            except Exception as e:
                ui.to_log("NOTE   embed: %s" % e)
            bar.update(len(ids[i:i + 10]))
        bar.summary = "Wrote the changes into the book files (so they show on your Kindle)"


def undo_last(args, calibredb, lib, out):
    covers = out / COVERS
    state_path = covers / "last_apply.json"
    if not state_path.exists():
        die("There's nothing to undo (nothing has been applied yet).")
    st = json.loads(state_path.read_text())
    ui.step(1, 1, "Putting your library back")
    ui.warn("This returns your Calibre library to how it was on %s." % st["time"])
    ui.say("Any edits you made in Calibre since then will be undone too.")
    if not confirm("Undo?", word="UNDO"):
        ui.ok("Nothing changed")
        return
    run([calibredb, "list", "--library-path", lib, "--limit", "1"])  # stops here if Calibre is open
    backup = Path(st["backup"])
    if not backup.exists():
        die("The database backup %s is missing, so I can't undo." % pretty_path(backup))
    shutil.copy2(str(Path(lib) / "metadata.db"), str(Path(lib) / ("metadata.db.before-undo-%s"
                                                                   % datetime.now().strftime("%Y%m%d-%H%M%S"))))
    shutil.copy2(str(backup), str(Path(lib) / "metadata.db"))
    ui.ok("Book details restored from %s" % backup.name)
    files = [cover_file(covers / "current", i) for i in st.get("covers", [])]
    files = [f for f in files if f]
    if files:
        set_covers(files, calibredb, lib, covers, undo=True)
    embed(set(st.get("changed", [])) | set(st.get("covers", [])), calibredb, lib)
    state_path.unlink()
    ui.say()
    ui.ok("Your library is back to how it was. Open Calibre to check.")
    ui.result(action="undo", ok=True, restored_from=str(backup))
