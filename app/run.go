package main

import (
	"errors"
	"os"
	"os/exec"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/progress"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// errBusy: one install, setup step, or update at a time.
var errBusy = errors.New("another install or setup step is running")

// turnBusy takes the install lock, or says one is running. Behind the
// app's own update it waits: that starts by itself, so nobody pressed it
// and nobody should be refused for it.
func (a *App) turnBusy(event string) error {
	if a.install.TryLock() {
		return nil
	}
	if !a.updating.Load() {
		return errBusy
	}
	emitEvent(a.ctx, event, "Finishing the update first…")
	a.install.Lock()
	return nil
}

// stream runs c, sending its output line by line as events named event.
func (a *App) stream(c *exec.Cmd, event string) error {
	w := &progress.Lines{Emit: func(line string) { emitEvent(a.ctx, event, line) },
		Step: func(s ui.StepEvent) { emitEvent(a.ctx, "cli:step", s) }}
	a.trackApps(w)
	// Steps of a longer job come as JSON lines, for the progress bar.
	if c.Env == nil {
		c.Env = os.Environ()
	}
	c.Env = append(c.Env, "HOMELAB_PROGRESS=json")
	c.Stdout, c.Stderr = w, w
	err := c.Run()
	w.Flush()
	// A command that failed says why on the page in its own words, not
	// "exit status 1"; the whole log is in the sheet.
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if why := w.Why(); why != "" {
			return errors.New(why)
		}
	}
	return err
}

// trackApps has w read Compose's lines into a row per app, sent as
// "job:app" events (progress.Update) for the window that shows the job.
func (a *App) trackApps(w *progress.Lines) {
	c, err := core.Catalog(a.root)
	if err != nil {
		return
	}
	w.Apps = progress.New(c, core.Env(a.root))
	w.AppRow = func(u progress.Update) { emitEvent(a.ctx, "job:app", u); a.share.app(u) }
}
