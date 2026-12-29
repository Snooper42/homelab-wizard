package jobscmd

import (
	"context"
	"errors"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/asleep"
	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/downloads"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	appusage "github.com/Snooper42/homelab-wizard/internal/usage"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// SleepIdle stops the apps that may sleep and nobody has used for a while (internal/asleep), from the agent's
// sample of what each uses. One a person stopped, the battery saver has, or that just started is left as it is; none
// sleeps while a job runs, or while Library moves files.
func (h *Cmd) SleepIdle(ctx context.Context, stats []docker.Stat, now time.Time) {
	home, _ := os.UserHomeDir()
	on, err := asleep.Sleeping(h.Root, h.EnvMap())
	if err != nil {
		h.UI.Warn("which apps may sleep can't be read, so none does: %v", err)
		return
	}
	if len(on) == 0 || h.Catalog == nil {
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
	path := stopped.Path(h.Root)
	held, saver := stopped.Load(path), battery.Load(battery.Path(h.Root))
	busy := h.JobRunning() || media.Held(h.Root)
	was, state := asleep.Load(h.Root), asleep.State{}
	for _, app := range asleep.Apps {
		c, ok := h.Catalog.Get(app.ID)
		if !ok || !slices.Contains(on, app.ID) {
			continue
		}
		st, m := report.State(app.ID)
		if st != detect.Running || m == nil {
			continue // asleep, or stopped by someone: read afresh once it's up
		}
		// Someone started it alone (Docker, a shutdown): the parts asleep with it come back.
		if back := asleep.Whole([]string{app.ID}, held)[1:]; len(back) > 0 && !busy {
			if err := client.Compose(ctx, h.Project(c.File), c.Profiles, append([]string{"start"}, back...)...); err != nil {
				h.UI.Warn("%s: couldn't wake all of it: %v", c.Name(), err)
				continue
			}
			forgetAsleep(path, back)
		}
		net, cpu := int64(-1), 0.0
		for _, s := range stats {
			if s.Name == app.ID {
				net = s.Net
			}
			if slices.Contains(app.All(), s.Name) {
				cpu = max(cpu, s.CPU)
			}
		}
		u := was[app.ID].Look(net, cpu, now)
		state[app.ID] = u
		if busy || held.Has(app.ID) || now.Sub(u.Used) < app.After || now.Sub(m.Container.StartedAt) < app.After ||
			slices.Contains(saver.Paused, app.ID) || slices.Contains(saver.Finishing, app.ID) {
			continue
		}
		if app.ID == "seerrng" && downloads.BookWaits(ctx, wiring.AppsFrom(h.Catalog, func(id string) bool { return id == app.ID }, h.EnvMap(), home)[app.ID], now) {
			continue
		}
		if err := h.opensAsleep(ctx, app.ID, c); err != nil && !asleep.Picked(h.Root, app.ID) {
			h.UI.Info("%s is left running: its address might not open it: %v", c.Name(), err)
			continue
		}
		// Noted first, so nothing that starts apps starts it meanwhile; what a person stopped of it stays theirs.
		mine := stopped.Stop{Since: now.UTC().Truncate(time.Second), Why: asleep.Why}
		var parts []string
		if err := stopped.Update(path, func(r stopped.Record) bool {
			parts = nil
			for _, id := range app.All() {
				if st, _ := report.State(id); st == detect.Running && !r.Has(id) {
					mine.Freed = heldNow(stats, id)
					r[id] = mine
					parts = append(parts, id)
				}
			}
			return len(parts) > 0
		}); err != nil || !slices.Contains(parts, app.ID) {
			forgetAsleep(path, parts)
			continue
		}
		if err := client.Compose(ctx, h.Project(c.File), c.Profiles, append([]string{"stop"}, parts...)...); err != nil {
			h.UI.Warn("%s: couldn't put it to sleep: %v", c.Name(), err)
			forgetAsleep(path, parts)
			continue
		}
		delete(state, app.ID)
		h.UI.Info("%s is asleep: nobody used it for %s. Opening it wakes it (%s)", c.Name(), strings.TrimSuffix(app.After.String(), "0m0s"), "homelab start "+app.ID)
	}
	if err := state.Save(h.Root); err != nil {
		h.UI.Warn("could not keep when each app was last used: %v", err)
	}
}

// opensAsleep readies app's addresses in Nginx Proxy Manager to wake it, before it sleeps: a bookmark that stops working
// is worse than the memory it holds.
func (h *Cmd) opensAsleep(ctx context.Context, id string, app *catalog.App) error {
	env := h.EnvMap()
	_, port, _ := net.SplitHostPort(pageAddr(app, func(k string) (string, bool) { v, ok := env[k]; return v, ok }))
	n, _ := strconv.Atoi(port)
	if n == 0 {
		return errors.New("it has no address on this computer")
	}
	return h.Domain().WakeRoutes(ctx, map[string]int{id: n})
}

// heldNow is the memory id holds in stats, in bytes.
func heldNow(stats []docker.Stat, id string) int64 { return int64(appusage.FromStats(stats)[id].Mem) }

// forgetAsleep takes ids out of data/stopped.json, where they are asleep and nothing else.
func forgetAsleep(path string, ids []string) {
	_ = stopped.Update(path, func(r stopped.Record) bool {
		before := len(r)
		for _, id := range ids {
			if r[id].Why == asleep.Why {
				delete(r, id)
			}
		}
		return len(r) != before
	})
}
