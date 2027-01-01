package mediacmd

import (
	"errors"
	"os"

	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// emptyTrash is homelab media empty-trash <drive>: Library's trash on a drive, deleted for good. The drive goes by
// its name, as Settings › Storage shows it, so no path is ever taken from outside.
func (h *Cmd) emptyTrash(args []string) error {
	apply, name := false, ""
	for _, a := range args {
		switch {
		case a == "--apply":
			apply = true
		case a == "--":
		case name == "":
			name = a
		default:
			return errors.New("homelab media empty-trash <drive> [--apply]: one drive, by its name")
		}
	}
	if name == "" {
		return errors.New("homelab media empty-trash <drive> [--apply]")
	}
	home, _ := os.UserHomeDir()
	drive, err := diskspace.DriveNamed(name, h.Root, home, h.EnvMap())
	if err != nil {
		return err
	}
	return h.emptyTrashOn(name, drive, apply)
}

// emptyTrashOn empties it on the drive whose top is drive, once agreed to.
func (h *Cmd) emptyTrashOn(name, drive string, apply bool) error {
	days, err := media.TrashDays(drive)
	if err != nil {
		return err
	}
	if len(days) == 0 {
		h.UI.OK("Library's trash on %s is empty", name)
		return nil
	}
	h.UI.Title("Empty Library's trash on " + name)
	h.UI.Info("delete %s for good: what Library replaced or threw away there this past week", diskspace.Size(media.TidyTrashBytes(drive)))
	h.UI.Info("the libraries are not touched; Undo can't put these back")
	if err := h.GoAheadToDelete(apply, "\nEmpty it? It can't be brought back."); err != nil {
		return err
	}
	freed, err := media.EmptyTrash(h.Root, drive)
	if freed > 0 {
		h.Record("cleanup", "", h.Who(), "Emptied Library's trash on "+name+" ("+diskspace.Size(freed)+")")
	}
	if merr := diskspace.MeasureAgain(diskspace.GrowthPath(h.Root), media.TidyTrash(drive)); merr != nil {
		h.UI.Warn("measuring it again: %v", merr)
	}
	if err != nil {
		return err
	}
	h.UI.OK("emptied (%s)", diskspace.Size(freed))
	return nil
}
