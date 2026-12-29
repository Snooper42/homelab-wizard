package jobscmd

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// StopLeft stops the databases and caches still up for an app a person had stopped before Stop took them with it: they
// held memory for nobody. One started since its app was stopped is somebody's, and left.
func (h *Cmd) StopLeft(ctx context.Context) {
	path := stopped.Path(h.Root)
	held := stopped.Load(path)
	if len(held) == 0 || h.JobRunning() {
		return
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return
	}
	report := detect.Analyze(h.Catalog, containers)
	var up, off []string
	for _, a := range h.Catalog.Apps {
		switch st, _ := report.State(a.ID); {
		case st == detect.Running:
			up = append(up, a.ID)
		case st == detect.Stopped && held.Has(a.ID) && held[a.ID].Why == "" && !a.Internal():
			off = append(off, a.ID)
		}
	}
	left := h.Catalog.HelpersLeft(off, up)
	for i := 0; i < len(left); {
		id, since, until := left[i].ID, time.Time{}, time.Time{}
		for _, app := range off {
			if h.Catalog.Helps(id, app) && held[app].Since.After(since) {
				since, until = held[app].Since, held[app].Until
			}
		}
		if _, m := report.State(id); since.IsZero() || m == nil || !m.Container.StartedAt.Before(since) {
			left = slices.Delete(left, i, i+1)
			continue
		}
		if err := stopped.Update(path, func(r stopped.Record) bool {
			r[id] = stopped.Stop{Since: since, Until: until, Why: stopped.WithApp}
			return true
		}); err != nil {
			return
		}
		i++
	}
	for _, pa := range h.ByProject(left) {
		if err := client.Compose(ctx, h.Project(pa.File), pa.Profiles, append([]string{"stop"}, pa.IDs...)...); err != nil {
			h.UI.Warn("%s: couldn't stop it: %v", strings.Join(pa.IDs, ", "), err)
			_ = stopped.Update(path, func(r stopped.Record) bool {
				for _, id := range pa.IDs {
					delete(r, id)
				}
				return true
			})
		}
	}
	if len(left) > 0 {
		h.UI.Info("stopped %s: only an app you stopped needs it", strings.Join(backupcmd.IDs(left), ", "))
	}
}
