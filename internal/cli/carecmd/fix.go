package carecmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/started"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// InstallJobs installs the scheduled jobs; tests replace it so they never
// touch this machine's scheduler.
var InstallJobs = func(ctx context.Context, h *Cmd) error {
	return h.Jobs().Schedule(ctx, []string{"install", "--apply"})
}

// FixWait is how long fix gives the runtime to start and a restarted app
// to come back; tests shorten it.
var FixWait = 90 * time.Second

// Fix repairs what usually goes wrong, in order: the container runtime not
// running, baseline apps down, apps unhealthy or crash-looping (restarted,
// then recreated), apps still on settings that changed since they started,
// unused images filling a low disk, and scheduled jobs missing. It shows
// the plan first; nothing is deleted but unused images.
func (h *Cmd) Fix(ctx context.Context, args []string) error {
	fs := cli.NewFlags("fix")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	f := &fixRun{h: h, u: h.UI, apply: *apply}
	if f.u.JSON && !f.apply {
		return f.emitPlan(ctx)
	}
	f.u.Title("Fix it")
	if err := f.startRuntime(ctx); err != nil {
		return err
	}
	if err := f.find(ctx); err != nil {
		return err
	}
	if !f.makePlan() {
		f.u.OK("nothing to fix: every one of the homelab's own apps is running and well with its current settings, there is room on the disks, and the jobs are installed")
		return nil
	}
	for _, p := range f.plan {
		f.u.Info("%s", p)
	}
	if err := h.GoAhead(f.apply, "\nFix these?"); err != nil {
		return err
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	f.client = client
	f.startDown(ctx)
	f.restartUnwell(ctx)
	f.recreateChanged(ctx)
	f.reconnect(ctx)
	f.freeSpace(ctx)
	f.installMissingJobs(ctx)
	if f.failed > 0 {
		return fmt.Errorf("%d of the fixes did not work (see above); homelab report makes a file to ask for help", f.failed)
	}
	f.u.OK("done; homelab doctor checks the rest")
	return nil
}

// fixRun is one fix: what was found wrong, the plan, and how its steps went.
type fixRun struct {
	h     *Cmd
	u     *ui.UI
	apply bool

	down, unwell, changed []*catalog.App
	low                   bool // a disk is low on space
	bouncer               bool // the proxy no longer pulls CrowdSec's bans
	jobsMissing           []string

	plan      []string
	client    *docker.Client
	n, failed int // steps taken, and fixes that did not work
}

func fixApps(apps []*catalog.App) []api.FixApp {
	out := make([]api.FixApp, 0, len(apps))
	for _, a := range apps {
		out = append(out, api.FixApp{ID: a.ID, Name: a.Name()})
	}
	return out
}

// emitPlan reads what Fix it would do and says it as JSON: the runtime not started, nothing found yet.
func (f *fixRun) emitPlan(ctx context.Context) error {
	plan := api.FixPlan{Runtime: true, Items: []api.FixItem{}}
	if _, err := f.h.Docker(ctx); err != nil {
		if docker.NoAccess(err) {
			return errors.New(f.h.Host.Unreachable(err))
		}
		plan.Runtime = false
		cli.Emit(f.u, "fix", plan)
		return nil
	}
	if err := f.find(ctx); err != nil {
		return err
	}
	add := func(kind string, apps []*catalog.App) {
		if len(apps) > 0 {
			plan.Items = append(plan.Items, api.FixItem{Kind: kind, Apps: fixApps(apps)})
		}
	}
	add("down", f.down)
	add("unwell", f.unwell)
	add("changed", f.changed)
	if f.bouncer {
		plan.Items = append(plan.Items, api.FixItem{Kind: "bouncer"})
	}
	if f.low {
		plan.Items = append(plan.Items, api.FixItem{Kind: "space"})
	}
	if len(f.jobsMissing) > 0 {
		plan.Items = append(plan.Items, api.FixItem{Kind: "jobs", Jobs: f.jobsMissing})
	}
	cli.Emit(f.u, "fix", plan)
	return nil
}

func (f *fixRun) warn(format string, args ...any) { f.failed++; f.u.Warn(format, args...) }
func (f *fixRun) step(text string)                { f.n++; f.u.Step(f.n, len(f.plan), "%s", text) }

// StartRuntime starts the runtime; tests replace it.
var StartRuntime = host.StartRuntime

// startRuntime starts the container runtime when it is not running.
func (f *fixRun) startRuntime(ctx context.Context) error {
	if _, err := f.h.Docker(ctx); err != nil {
		if docker.NoAccess(err) {
			return errors.New(f.h.Host.Unreachable(err)) // running already: starting it does not help
		}
		f.u.Warn("%s is not running", f.h.Host.Runtime)
		if err := f.h.GoAhead(f.apply, "Start "+f.h.Host.Runtime+"?"); err != nil {
			return err
		}
		if err := StartRuntime(f.h.Host); err != nil {
			return fmt.Errorf("start %s: %w (%s)", f.h.Host.Runtime, err, f.h.Host.StartRuntime)
		}
		if !f.h.waitRuntime(ctx) {
			return fmt.Errorf("%s did not start within %s: %s", f.h.Host.Runtime, FixWait, f.h.Host.StartRuntime)
		}
		f.u.OK("%s is running", f.h.Host.Runtime)
		f.apply = true // they said yes to fixing
	}
	return nil
}

// find looks for what is wrong: apps down, unwell or on changed settings,
// a low disk, missing jobs, and the proxy's link to CrowdSec.
func (f *fixRun) find(ctx context.Context) error {
	st, err := f.h.StatusOf(ctx, false)
	if err != nil {
		return err
	}
	held := stopped.Load(stopped.Path(f.h.Root))
	for _, s := range st.Apps {
		a, ok := f.h.Catalog.Get(s.ID)
		if !ok || a.Native() != nil {
			continue
		}
		switch {
		case s.State == "running" && s.SettingsChanged:
			f.changed = append(f.changed, a) // recreating it restarts it too
		case s.State == "running" && (s.Health == "unhealthy" || s.Health == "restarting" || s.NotAnswering != ""):
			f.unwell = append(f.unwell, a)
		case !a.Optional() && s.State != "running" && s.State != "elsewhere" && !(s.State == "stopped" && held.Has(a.ID)):
			f.down = append(f.down, a) // not one stopped on purpose: that stays stopped
		}
	}
	home, _ := os.UserHomeDir()
	f.low = jobscmd.AnyLow(cli.CheckDisks([]diskspace.Location{{Name: "images", Path: imagesPath(runtime.GOOS, home, "/var/lib/docker")}}))
	if l, err := f.h.Jobs().Scheduler(); err == nil {
		for _, j := range jobscmd.Jobs() {
			if !l.Status(j.Label).Loaded {
				f.jobsMissing = append(f.jobsMissing, j.Label)
			}
		}
	}

	// The proxy no longer pulling CrowdSec's bans (a rejected key, or a
	// bouncer that stopped after CrowdSec restarted).
	if client, err := f.h.Docker(ctx); err == nil {
		if containers, err := client.Containers(ctx); err == nil {
			checked, ok, _ := cli.CrowdsecBouncer(ctx, client, detect.Analyze(f.h.Catalog, containers), time.Now())
			f.bouncer = checked && !ok
		}
	}
	return nil
}

// imagesPath is a folder on the disk the engine keeps its images on: its own
// on Linux, else the home folder (OrbStack and Docker Desktop, and a
// rootless engine). Only that disk gains from removing images: a media drive
// getting full was offered it, and still full after (the owner, Dec 21).
func imagesPath(system, home, engine string) string {
	if system == "linux" {
		if fi, err := os.Stat(engine); err == nil && fi.IsDir() {
			return engine
		}
	}
	return home
}

// makePlan says what will be fixed; false when nothing needs it.
func (f *fixRun) makePlan() bool {
	if len(f.down) > 0 {
		f.plan = append(f.plan, "start the homelab's own apps that are down: "+cli.Names(f.down))
	}
	if len(f.unwell) > 0 {
		f.plan = append(f.plan, "restart the apps that are unwell, and recreate any that stay unwell: "+cli.Names(f.unwell))
	}
	if len(f.changed) > 0 {
		f.plan = append(f.plan, "recreate the apps whose settings changed since they started, so they use them: "+cli.Names(f.changed))
	}
	if f.bouncer {
		f.plan = append(f.plan, "reconnect the proxy to CrowdSec, so its bans are enforced again (CrowdSec and Nginx Proxy Manager restart)")
	}
	if f.low {
		f.plan = append(f.plan, "free space by removing unused images and build cache (no data, no running app)")
	}
	if len(f.jobsMissing) > 0 {
		f.plan = append(f.plan, "install the scheduled jobs that are missing: "+strings.Join(f.jobsMissing, ", "))
	}
	return len(f.plan) > 0
}

func (f *fixRun) startDown(ctx context.Context) {
	if len(f.down) > 0 {
		f.step("Starting the apps that are down")
		if err := f.h.Up(ctx, []string{"--apply"}); err != nil {
			f.warn("homelab up: %v", err)
		}
	}
}

// restartUnwell restarts the apps that are unwell, then recreates any that
// stay unwell.
func (f *fixRun) restartUnwell(ctx context.Context) {
	if len(f.unwell) > 0 {
		f.step("Restarting the apps that are unwell")
	}
	for _, pa := range f.h.ByProject(f.unwell) {
		p := f.h.Project(pa.File)
		if err := f.client.Compose(ctx, p, pa.Profiles, append([]string{"restart"}, pa.IDs...)...); err != nil {
			f.warn("restart %s: %v", strings.Join(pa.IDs, ", "), err)
		} else {
			f.h.Jobs().NoteStarted(started.Fix, pa.IDs...)
		}
	}
	if len(f.unwell) > 0 {
		still := f.h.stillUnwell(ctx, f.unwell)
		for _, pa := range f.h.ByProject(still) {
			p := f.h.Project(pa.File)
			f.u.Info("still unwell after a restart, recreating: %s", strings.Join(pa.IDs, ", "))
			if err := f.client.Compose(ctx, p, pa.Profiles, append([]string{"up", "--detach", "--force-recreate", "--no-deps"}, pa.IDs...)...); err != nil {
				f.warn("recreate %s: %v", strings.Join(pa.IDs, ", "), err)
			} else {
				f.h.Jobs().NoteStarted(started.Fix, pa.IDs...)
			}
		}
		if still = f.h.stillUnwell(ctx, still); len(still) > 0 {
			f.warn("still unwell: %s. Its log usually says why (homelab logs %s); make a report (homelab report) to ask for help", cli.Names(still), still[0].ID)
		}
	}
}

func (f *fixRun) recreateChanged(ctx context.Context) {
	if len(f.changed) > 0 {
		f.step("Recreating the apps whose settings changed")
		// A copy first: what they hold just before they start on the new settings.
		if err := f.h.Backup().DumpBefore(ctx, f.client, f.changed, "they start on their new settings"); err != nil {
			f.warn("%v", err)
			f.changed = nil
		}
		for _, pa := range f.h.ByProject(f.changed) {
			if err := f.client.Compose(ctx, f.h.Project(pa.File), pa.Profiles, append([]string{"up", "--detach", "--no-deps"}, pa.IDs...)...); err != nil {
				f.warn("recreate %s: %v", strings.Join(pa.IDs, ", "), err)
			}
		}
	}
}

func (f *fixRun) reconnect(ctx context.Context) {
	if f.bouncer {
		f.step("Reconnecting the proxy to CrowdSec")
		f.h.reconnectBouncer(ctx, f.client)
	}
}

func (f *fixRun) freeSpace(ctx context.Context) {
	if f.low {
		f.step("Freeing space")
		for _, args := range [][]string{{"image", "prune", "--force"}, {"builder", "prune", "--force"}} {
			if out, err := f.client.Runner.Output(ctx, f.client.Bin, args...); err != nil {
				f.warn("docker %s: %v", strings.Join(args, " "), err)
			} else if s := strings.TrimSpace(string(out)); s != "" {
				f.u.Info("%s", lastLine(s))
			}
		}
	}
}

func (f *fixRun) installMissingJobs(ctx context.Context) {
	if len(f.jobsMissing) > 0 {
		f.step("Installing the scheduled jobs")
		if err := InstallJobs(ctx, f.h); err != nil {
			f.warn("homelab schedule install: %v", err)
		}
	}
}

// reconnectBouncer removes the proxy's bouncer from CrowdSec, with the
// entries CrowdSec made for each address the proxy called from, which
// registers it again from CROWDSEC_BOUNCER_KEY when it restarts, then
// restarts the proxy so it pulls the bans afresh.
func (h *Cmd) reconnectBouncer(ctx context.Context, client *docker.Client) {
	u := h.UI
	if containers, err := client.Containers(ctx); err == nil {
		if ctr, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), crowdsec.App); ok {
			out, _ := client.Exec(ctx, ctr.Name, crowdsec.ListCommand...)
			_, _ = client.Exec(ctx, ctr.Name, append([]string{"cscli", "bouncers", "delete"}, crowdsec.Names(out)...)...)
		}
	}
	for _, id := range []string{crowdsec.App, crowdsec.Proxy} {
		a, ok := h.Catalog.Get(id)
		if !ok {
			continue
		}
		for _, pa := range h.ByProject([]*catalog.App{a}) {
			if err := client.Compose(ctx, h.Project(pa.File), pa.Profiles, append([]string{"restart"}, pa.IDs...)...); err != nil {
				u.Warn("restart %s: %v", id, err)
			}
		}
	}
	u.Info("the proxy reconnects to CrowdSec within a minute; Status › Protection shows it")
}

// stillUnwell waits up to FixWait for the apps to come back well and
// returns those that have not.
func (h *Cmd) stillUnwell(ctx context.Context, apps []*catalog.App) []*catalog.App {
	deadline := time.Now().Add(FixWait)
	for {
		st, err := h.StatusOf(ctx, false)
		var bad []*catalog.App
		if err == nil {
			byID := map[string]api.AppStatus{}
			for _, s := range st.Apps {
				byID[s.ID] = s
			}
			for _, a := range apps {
				s := byID[a.ID]
				if s.State != "running" || s.Health == "unhealthy" || s.Health == "restarting" {
					bad = append(bad, a)
				}
			}
		}
		if len(bad) == 0 || time.Now().After(deadline) {
			return bad
		}
		select {
		case <-ctx.Done():
			return bad
		case <-time.After(5 * time.Second):
		}
	}
}

// waitRuntime waits up to FixWait for the runtime to answer.
func (h *Cmd) waitRuntime(ctx context.Context) bool {
	deadline := time.Now().Add(FixWait)
	for time.Now().Before(deadline) {
		h.Client = nil
		if _, err := h.Docker(ctx); err == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(3 * time.Second):
		}
	}
	return false
}

func lastLine(s string) string {
	lines := strings.Split(s, "\n")
	return lines[len(lines)-1]
}
