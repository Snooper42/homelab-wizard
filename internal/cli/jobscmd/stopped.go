package jobscmd

import (
	"context"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/turn"
)

// StoppedWith are the helpers stopped with apps (stopped.WithApp), which start
// with them.
func (h *Cmd) StoppedWith(apps []*catalog.App) []*catalog.App {
	r := stopped.Load(stopped.Path(h.Root))
	var out []*catalog.App
	for _, id := range r.IDs() {
		a, ok := h.Catalog.Get(id)
		if ok && r[id].Why == stopped.WithApp && !slices.Contains(apps, a) &&
			slices.ContainsFunc(apps, func(x *catalog.App) bool { return h.Catalog.Helps(id, x.ID) }) {
			out = append(out, a)
		}
	}
	return out
}

// StartWhenDue starts the apps stopped for a while (homelab stop --until)
// whose time has come, and those a job stopped for a moment and never came
// back to (stopped.ForAJob), and forgets any in the record that run again
// (started from Docker Desktop, say): stopped on purpose means stopped. An
// app that will not start stays in the record, to be tried again on the
// next call. The awake job calls it every minute (ResumeStopped).
func (h *Cmd) StartWhenDue(ctx context.Context, client *docker.Client, containers []docker.Container, now time.Time) {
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
	due := r.Due(now)
	for _, id := range r.IDs() {
		if r[id].Why == stopped.HalfPutBack {
			st, _ := report.State(id)
			h.Backup().HalfPutBack(id, st == detect.Running)
			continue
		}
		// Its app was started without it (in Docker, say): it comes back too.
		if r[id].Why == stopped.WithApp && !slices.Contains(due, id) && slices.ContainsFunc(h.Catalog.Apps, func(a *catalog.App) bool {
			st, _ := report.State(a.ID)
			return !a.Internal() && st == detect.Running && h.Catalog.Helps(id, a.ID)
		}) {
			due = append(due, id)
		}
		if st, _ := report.State(id); st == detect.Running {
			forget[id] = r[id]
		}
	}
	var apps []*catalog.App
	for _, id := range due {
		a, ok := h.Catalog.Get(id)
		if st, _ := report.State(id); !ok || st != detect.Stopped {
			// Gone from the catalog, or its container removed: nothing to start.
			forget[id] = r[id]
			continue
		}
		apps = append(apps, a)
	}
	var started, left []*catalog.App // as asked; and left down by a job that ended first
	for _, pa := range h.ByProject(apps) {
		for _, id := range pa.IDs {
			if err := h.StartApps(ctx, client, h.Project(pa.File), pa.Profiles, "start", []string{id}); err != nil {
				h.UI.Warn("start %s again: %v", id, err)
				continue
			}
			a, _ := h.Catalog.Get(id)
			switch r[id].Why {
			case stopped.ForAJob:
				left = append(left, a)
			case stopped.WithApp:
			default:
				started = append(started, a)
			}
			h.NoteStarted(whyTimer, id)
			forget[id] = r[id]
		}
	}
	if len(started) > 0 {
		h.UI.Info("started %s again, as asked when it was stopped", cli.Names(started))
	}
	if len(left) > 0 {
		h.UI.Info("started %s again: the job that had stopped it for a moment ended first", cli.Names(left))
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

// CloseSignupsWhenDue closes Vaultwarden's sign-ups when they are open past
// their time: the command that opened them ended first (this machine
// restarted, say), or could not close them. An error says they are open still.
func (h *Cmd) CloseSignupsWhenDue(ctx context.Context, now time.Time) error {
	// A job changing the apps (an update) has them: next time.
	if !cli.SignupsOverdue(h.Root, now) || h.JobRunning() {
		return nil
	}
	if err := h.CloseOverdueSignups(ctx); err != nil {
		return err
	}
	h.UI.Info("closed Vaultwarden's sign-ups, which were open past their time")
	return nil
}

// UndoDBUpgradeWhenDue puts back a database whose upgrade ended halfway (this
// machine restarted, say). An error says it is halfway still.
func (h *Cmd) UndoDBUpgradeWhenDue(ctx context.Context) error {
	// The upgrade itself may still be running: it holds the turn.
	if backupcmd.HalfDBUpgrade(h.Root) == "" || h.JobRunning() {
		return nil
	}
	// Given back at the end, and this part's alone: the agent's process goes on for days, starting other jobs.
	release, err := turn.Hold(ctx, h.Root, "Putting a database back")
	if err != nil {
		return err
	}
	defer release()
	return h.Backup().UndoHalfDBUpgrade(ctx, false)
}

// ClearNightWhenDue removes what the check of a night left when it ended
// halfway (this machine restarted, say): it may be a password vault's files.
func (h *Cmd) ClearNightWhenDue(ctx context.Context) error {
	// The check itself may still be running: it holds the turn.
	if !backupcmd.NightLeft(h.Root) || h.JobRunning() {
		return nil
	}
	release, err := turn.Hold(ctx, h.Root, "Clearing up after the check of a backup")
	if err != nil {
		return err
	}
	defer release()
	return h.Backup().ClearNight(ctx)
}

// ResumeStopped runs StartWhenDue every PowerEvery, beside ResumeOnPower in
// the awake job, so an app stopped until 9 PM starts within a minute of it.
// It asks Docker only while the record holds something.
func (h *Cmd) ResumeStopped(ctx context.Context) {
	undone, cleared := false, false
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(PowerEvery):
		}
		if !undone && backupcmd.HalfDBUpgrade(h.Root) != "" && !h.JobRunning() {
			undone = true // tried once here, soon; after that by each watchdog
			_ = h.UndoDBUpgradeWhenDue(ctx)
		}
		if !cleared && backupcmd.NightLeft(h.Root) && !h.JobRunning() {
			cleared = h.ClearNightWhenDue(ctx) != nil // tried once here, soon; after that by each watchdog
		}
		// A failure is said by the watchdog, not every minute.
		_ = h.CloseSignupsWhenDue(ctx, time.Now())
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
		h.StartWhenDue(ctx, client, containers, time.Now())
	}
}
