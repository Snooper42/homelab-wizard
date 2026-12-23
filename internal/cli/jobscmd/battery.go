package jobscmd

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// BatterySaver pauses the heavy apps while a laptop runs on battery and
// starts them again on power (BATTERY_SAVER=false turns it off). The
// watchdog runs it every 15 minutes, and the awake job within a minute of
// the machine being plugged in (ResumeOnPower).
func (h *Cmd) BatterySaver(ctx context.Context, client *docker.Client, containers []docker.Container) {
	// A job changing the apps (an update) has them: next run.
	if h.JobRunning() {
		return
	}
	path := battery.Path(h.Root)
	st := battery.Load(path)
	onBattery, known := battery.Power()
	if strings.EqualFold(h.EnvMap()["BATTERY_SAVER"], "false") || !known {
		onBattery = false // resume anything paused before it was turned off
	}
	// A short while unplugged (a walk to another room) pauses nothing: only
	// once on battery for battery.Grace.
	if at := battery.Unplugged(path, onBattery, time.Now()); onBattery && len(st.Paused) == 0 && len(st.Finishing) == 0 && time.Since(at) < battery.Grace {
		return
	}
	// Tdarr left running to finish its video: paused too once it has.
	if onBattery && len(st.Finishing) > 0 {
		h.pauseFinished(ctx, client, containers, st.Finishing)
		st = battery.Load(path)
	}
	switch {
	case onBattery && len(st.Paused) == 0 && len(st.Finishing) == 0:
		report := detect.Analyze(h.Catalog, containers)
		var apps []*catalog.App
		for _, id := range battery.Heavy {
			a, ok := h.Catalog.Get(id)
			if st, _ := report.State(id); ok && st == detect.Running {
				apps = append(apps, a)
			}
		}
		// Tdarr in the middle of a video finishes it: stopped now, it would
		// leave its half-made copy in its cache, as large as the video. It
		// takes no new file meanwhile, and a later run pauses it once idle.
		var finishing []string
		var held map[string]int
		if i := slices.IndexFunc(apps, func(a *catalog.App) bool { return a.ID == "tdarr" }); i >= 0 {
			td := mediacmd.NewTdarrAPI(ctx, h.EnvMap())
			if busy, ok := td.Busy(ctx); ok && busy {
				held = td.Hold(ctx)
				finishing = []string{"tdarr"}
				apps = slices.Delete(apps, i, i+1)
			}
		}
		if len(apps) == 0 && len(finishing) == 0 {
			return
		}
		paused := h.pauseApps(ctx, client, path, apps)
		if len(paused) > 0 {
			h.UI.Info("on battery: paused %s until it is plugged in", cli.Names(paused))
		}
		if len(finishing) > 0 {
			h.UI.Info("on battery: Tdarr finishes the video it is on, then pauses too")
			if err := battery.Finish(path, finishing, held); err != nil {
				h.UI.Warn("battery saver: %v", err)
			}
		}
	case !onBattery && len(st.Paused) == 0 && (len(st.Finishing) > 0 || len(st.Held) > 0):
		// Plugged in before Tdarr finished: it never stopped, and gets its
		// workers back.
		h.giveBackTdarr(ctx, path, st)
	case !onBattery && len(st.Paused) > 0:
		// Only what is still stopped is started: an app started by hand
		// meanwhile, or removed, or gone from the catalog has nothing to start.
		// One stopped on purpose meanwhile is no longer the saver's to start.
		report := detect.Analyze(h.Catalog, containers)
		held := stopped.Load(stopped.Path(h.Root))
		var apps []*catalog.App
		for _, id := range st.Paused {
			a, ok := h.Catalog.Get(id)
			if s, _ := report.State(id); ok && s == detect.Stopped && !held.Has(id) {
				apps = append(apps, a)
			}
		}
		// One app that will not start never holds back the rest: a project
		// that fails is tried app by app, and only what still fails stays
		// paused, for the next run.
		failed := map[string]bool{}
		start := func(file *compose.File, profiles, ids []string) error {
			return h.StartApps(ctx, client, h.Project(file), profiles, "start", ids)
		}
		for _, pa := range h.ByProject(apps) {
			if start(pa.File, pa.Profiles, pa.IDs) == nil {
				continue
			}
			for _, id := range pa.IDs {
				if err := start(pa.File, pa.Profiles, []string{id}); err != nil {
					h.UI.Warn("battery saver: start %s: %v", id, err)
					failed[id] = true
				}
			}
		}
		// What failed stays paused, for the next run; the rest leaves the
		// record, along with any no longer the saver's to start.
		var started []*catalog.App
		var done []string
		for _, id := range st.Paused {
			if !failed[id] {
				done = append(done, id)
			}
		}
		for _, a := range apps {
			if !failed[a.ID] {
				started = append(started, a)
			}
		}
		if len(started) > 0 {
			h.UI.Info("on power again: started %s", cli.Names(started))
			h.NoteStarted(whyBattery, backupcmd.IDs(started)...)
		}
		if err := battery.Resume(path, done); err != nil {
			h.UI.Warn("battery saver: %v", err)
		}
		h.giveBackTdarr(ctx, path, battery.Load(path))
	}
}

// pauseFinished stops the apps left running on battery to finish their
// work, once Tdarr is converting nothing (or doesn't answer, and so can't
// be); one no longer running drops off the list.
func (h *Cmd) pauseFinished(ctx context.Context, client *docker.Client, containers []docker.Container, finishing []string) {
	if busy, ok := mediacmd.NewTdarrAPI(ctx, h.EnvMap()).Busy(ctx); ok && busy {
		return
	}
	path := battery.Path(h.Root)
	report := detect.Analyze(h.Catalog, containers)
	var apps []*catalog.App
	var done []string
	for _, id := range finishing {
		a, ok := h.Catalog.Get(id)
		if s, _ := report.State(id); ok && s == detect.Running {
			apps = append(apps, a)
		} else {
			done = append(done, id)
		}
	}
	if paused := h.pauseApps(ctx, client, path, apps); len(paused) > 0 {
		h.UI.Info("on battery: Tdarr finished its video; paused until it is plugged in")
		for _, a := range paused {
			done = append(done, a.ID)
		}
	}
	if err := battery.Finished(path, done); err != nil {
		h.UI.Warn("battery saver: %v", err)
	}
}

// pauseApps stops apps for the battery saver and returns those it stopped.
// They go in its record first, added to what another run paused meanwhile:
// cut off between the two, or with the record unwritable, an app would stay
// stopped with nothing to start it once plugged in. A project that will not
// stop is tried app by app, as some of its apps may have stopped already,
// and only what still fails leaves the record.
func (h *Cmd) pauseApps(ctx context.Context, client *docker.Client, path string, apps []*catalog.App) []*catalog.App {
	if len(apps) == 0 {
		return nil
	}
	ids := make([]string, len(apps))
	for i, a := range apps {
		ids[i] = a.ID
	}
	if err := battery.Pause(path, ids, time.Now()); err != nil {
		h.UI.Warn("battery saver: %v", err)
		return nil
	}
	var failed []string
	for _, pa := range h.ByProject(apps) {
		stop := func(ids ...string) error {
			return client.Compose(ctx, h.Project(pa.File), pa.Profiles, append([]string{"stop"}, ids...)...)
		}
		if stop(pa.IDs...) == nil {
			continue
		}
		// The job itself is ending: Docker may stop them yet, so they stay
		// the saver's to start. Those still running then need no start.
		if ctx.Err() != nil {
			break
		}
		for _, id := range pa.IDs {
			if err := stop(id); err != nil {
				h.UI.Warn("battery saver: stop %s: %v", id, err)
				failed = append(failed, id)
			}
		}
	}
	if len(failed) > 0 {
		if err := battery.Resume(path, failed); err != nil {
			h.UI.Warn("battery saver: %v", err)
		}
	}
	return slices.DeleteFunc(slices.Clone(apps), func(a *catalog.App) bool { return slices.Contains(failed, a.ID) })
}

// giveBackTdarr, on power, gives Tdarr back the workers the saver held
// from it, and forgets the apps it left finishing (they never stopped). A
// Tdarr just started may not answer yet: what is still held stays for the
// next run (the awake job looks each minute).
func (h *Cmd) giveBackTdarr(ctx context.Context, path string, st battery.State) {
	if len(st.Finishing) > 0 {
		if err := battery.Finished(path, st.Finishing); err != nil {
			h.UI.Warn("battery saver: %v", err)
		}
	}
	if len(st.Held) == 0 {
		return
	}
	left := maps.Clone(st.Held)
	gave := mediacmd.NewTdarrAPI(ctx, h.EnvMap()).GiveBack(ctx, left)
	if err := battery.Update(path, func(s *battery.State) bool {
		s.Held = left
		if len(left) == 0 {
			s.Held = nil
		}
		return true
	}); err != nil {
		h.UI.Warn("battery saver: %v", err)
	}
	if gave {
		h.UI.Info("on power again: Tdarr converts again")
	}
}

// ResumeOnPower starts what the battery saver paused within a minute of
// the machine being plugged in, rather than at the watchdog's next run (up
// to 15 minutes later): the awake job runs it beside the hold on sleep. It
// also notes when the machine goes on battery, and pauses the heavy apps
// within a minute of battery.Grace running out. It asks Docker only then,
// while Tdarr finishes its video on battery, or while something is paused
// and the machine is on power.
func (h *Cmd) ResumeOnPower(ctx context.Context) {
	path := battery.Path(h.Root)
	var paused time.Time // the time unplugged the saver last ran for, once past the grace
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(PowerEvery):
		}
		st := battery.Load(path)
		onBattery, known := battery.Power()
		onBattery = onBattery && known && !strings.EqualFold(h.EnvMap()["BATTERY_SAVER"], "false")
		at := battery.Unplugged(path, onBattery, time.Now())
		due := onBattery && !at.Equal(paused) && time.Since(at) >= battery.Grace
		if !due {
			if len(st.Paused) == 0 && len(st.Finishing) == 0 && len(st.Held) == 0 {
				continue
			}
			// On battery, it looks only while Tdarr finishes its video, to
			// pause it within a minute of it being done.
			if onBattery && len(st.Finishing) == 0 {
				continue
			}
		}
		if due {
			paused = at
		}
		client, err := h.Docker(ctx)
		if err != nil {
			continue
		}
		containers, err := client.Containers(ctx)
		if err != nil {
			continue
		}
		h.BatterySaver(ctx, client, containers)
	}
}
