package backupcmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli"
)

// asides is what rollbacks set aside, each with its app's name.
func (h *Cmd) asides() []backup.Aside {
	return backup.Asides(h.Root, func(id string) string {
		if a, ok := h.Catalog.Get(id); ok {
			return a.Name()
		}
		return id
	})
}

// deleteAside is homelab rollback <app> --delete <copy>: it deletes one copy
// of what the app held before a rollback. Nothing else ever does. While the
// app's rollback is cut short it refuses: that copy is what Undo puts back.
func (h *Cmd) deleteAside(app, id string, apply bool) error {
	var found *backup.Aside
	var has []string
	for _, a := range h.asides() {
		if a.App != app {
			continue
		}
		has = append(has, a.ID)
		if a.ID == id {
			found = &a
		}
	}
	switch {
	case len(has) == 0:
		return fmt.Errorf("nothing of %q is set aside", app)
	case found == nil:
		return fmt.Errorf("%q is not set aside; of %s there is: %s", id, app, strings.Join(has, ", "))
	case found.Needed:
		return fmt.Errorf("the last rollback of %s was cut short, and this may be all there is of its data: homelab rollback %s --undo first", found.Name, app)
	}
	dir := h.StagingDir(backup.RolledBackFolder, app, id)
	day := found.When.Local().Format("Mon 2 Jan 2006 15:04")
	h.UI.Title("Delete what " + found.Name + " held")
	h.UI.Info("delete its data from %s (%s), set aside by a rollback, in %s", day, cli.Size(found.Size), h.Rel(dir))
	h.UI.Info("the app and its data now are not touched")
	if err := h.GoAheadToDelete(apply, "\nDelete it? It can't be brought back."); err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	_ = os.Remove(h.StagingDir(backup.RolledBackFolder, app)) // only when empty
	h.Record("cleanup", app, h.Who(), "Deleted "+found.Name+"'s data from "+day+", set aside by a roll back")
	h.UI.OK("deleted (%s)", cli.Size(found.Size))
	return nil
}
