"""free-space: once verify says every song is there, the originals' backup and the duplicates set
aside go to the Trash, and the organizer closes the cleanup."""
import sys

import media_common as mc
from music_tidy_common import human, mo, music_lib, organizer, ui



# ============================================================== free-space (verify → Trash)
def free_space(args):
    lib = music_lib(args)
    ui.title("Music library", "free the space")
    rc, res = organizer("verify", "--library", str(lib))
    if rc == 2 or not res.get("ok"):
        ui.warn(mc.trash_words("Not every song is accounted for, so nothing went to %TRASH%."))
        ui.result(action="free-space", ok=False, missing=res.get("missing"), verify=res)
        sys.exit(2 if rc == 2 else 1)
    sp = mo.state_paths(lib)
    backup, dupes = sp["backup"], sp["needs"] / "duplicates"
    size = mc.folder_size(backup) if backup.is_dir() else 0
    dsize = mc.folder_size(dupes) if dupes.is_dir() else 0
    ui.step(1, 2, mc.trash_words("Putting the old library and the duplicates in %TRASH%"))
    if backup.is_dir() and any(backup.iterdir()):
        with ui.spinner(mc.trash_words("Moving the old library to %TRASH%")) as s:
            mc.trash(backup)
            backup.mkdir()  # the organizer's delete-backup closes the cleanup's records with it
            s.summary = mc.trash_words("Old library in %TRASH% (%s)") % human(size)
    if dupes.is_dir():
        mc.trash(dupes)
        ui.ok(mc.trash_words("Duplicates set aside in %TRASH% (%s)") % human(dsize))
    ui.step(2, 2, "Closing the cleanup")
    rc, res = organizer("delete-backup", "--library", str(lib), "--yes")
    if rc:
        ui.result(action="free-space", ok=False)
        sys.exit(rc)
    mc.remove_empty_dirs(sp["needs"], keep_root=False)
    told = mc.Servers().ping(lib, "music")
    ui.result(action="free-space", ok=True, freed=size + dsize, backup=size, duplicates=dsize, told=told)
