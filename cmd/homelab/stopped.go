package main

import (
	"context"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// startWhenDue starts the apps stopped for a while (homelab stop --until)
// whose time has come, and forgets any in the record that run again
// (started from Docker Desktop, say): stopped on purpose means stopped. An
// app that will not start stays in the record, to be tried again on the
// next call. The awake job calls it every minute (resumeStopped).
func (h *homelab) startWhenDue(ctx context.Context, client *docker.Client, containers []docker.Container, now time.Time) {
	path := stopped.Path(h.Root)
	r := stopped.Load(path)
	// A job changing the apps (an update) has them: next minute.
	if len(r) == 0 || h.JobRunning() {
		return
	}
	// What to forget is worked out from this copy, while the starts take
	// their seconds; the record is changed afterwards under its lock, and
	// only for entries no one has changed since, so a stop made meanwhile
	// (a phone's Stop for a while) is kept.
	forget := map[string]stopped.Stop{}
	report := detect.Analyze(h.Catalog, containers)
	for _, id := range r.IDs() {
		if st, _ := report.State(id); st == detect.Running {
			forget[id] = r[id]
		}
	}
	var apps []*catalog.App
	for _, id := range r.Due(now) {
		a, ok := h.Catalog.Get(id)
		if st, _ := report.State(id); !ok || st != detect.Stopped {
			// Gone from the catalog, or its container removed: nothing to start.
			forget[id] = r[id]
			continue
		}
		apps = append(apps, a)
	}
	var started []*catalog.App
	for _, pa := range h.ByProject(apps) {
		for _, id := range pa.IDs {
			if err := h.startApps(ctx, client, h.Project(pa.File), pa.Profiles, "start", []string{id}); err != nil {
				h.UI.Warn("start %s again: %v", id, err)
				continue
			}
			a, _ := h.Catalog.Get(id)
			started = append(started, a)
			h.noteStarted(whyTimer, id)
			forget[id] = r[id]
		}
	}
	if len(started) > 0 {
		h.UI.Info("started %s again, as asked when it was stopped", cli.Names(started))
	}
	if len(forget) == 0 {
		return
	}
	err := stopped.Update(path, func(now stopped.Record) bool {
		changed := false
		for id, was := range forget {
			if s, ok := now[id]; ok && s.Since.Equal(was.Since) && s.Until.Equal(was.Until) {
				delete(now, id)
				changed = true
			}
		}
		return changed
	})
	if err != nil {
		h.UI.Warn("could not keep which apps were stopped on purpose: %v", err)
	}
}

// resumeStopped runs startWhenDue every powerEvery, beside resumeOnPower in
// the awake job, so an app stopped until 9 PM starts within a minute of it.
// It asks Docker only while the record holds something.
func (h *homelab) resumeStopped(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(powerEvery):
		}
		if len(stopped.Load(stopped.Path(h.Root))) == 0 {
			continue
		}
		client, err := h.Docker(ctx)
		if err != nil {
			continue
		}
		containers, err := client.Containers(ctx)
		if err != nil {
			continue
		}
		h.startWhenDue(ctx, client, containers, time.Now())
	}
}
