package appscmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/adopt"
	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/sysmem"
)

// copyImage runs the copies; small, and pulled once.
const copyImage = "alpine:3.20"

// Adopt moves apps that run outside the homelab into it (internal/adopt):
// the ones named, or with --all every one found, each on its own.
func (h *Cmd) Adopt(ctx context.Context, args []string) error {
	fs := cli.NewFlags("adopt")
	apply := cli.ApplyFlag(fs)
	all := fs.Bool("all", false, "")
	tokens, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(tokens) == 0 && !*all {
		return fmt.Errorf("name the apps to adopt, or --all (homelab status lists them as elsewhere)")
	}
	env := h.EnvMap()
	if len(env) == 0 {
		return fmt.Errorf(".env does not exist yet; run homelab up first")
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	if *all {
		return h.adoptAll(ctx, client, tokens, *apply)
	}
	m, err := h.planMove(ctx, client, tokens)
	if err != nil {
		return err
	}

	u := h.UI
	u.Title("Adopt")
	h.showMove(m)
	for _, p := range m.problems {
		u.Fail("%s", p)
	}
	if len(m.problems) > 0 {
		return fmt.Errorf("nothing was changed")
	}
	if len(m.steps) == 0 {
		u.Println("Nothing to adopt: none of these run outside the homelab.")
		return nil
	}
	for _, w := range m.left {
		u.Warn("%s", w)
	}
	u.Printf("\n  %s\n", u.Dim("The old containers are stopped, not removed, and their data stays where it is."))
	if err := h.GoAhead(*apply, "\nStop the old containers, copy their data, and start the apps in the homelab?"); err != nil {
		return err
	}
	u.Println()
	return h.move(ctx, client, m)
}

// moving is what moving one app, or a few named together, does.
type moving struct {
	ids      []string
	steps    []adopt.Step
	from     []string        // every old container found, movable or not
	running  map[string]bool // the old containers up now, by name
	problems []string        // why it can't be moved
	left     []string        // what of its data or settings wouldn't come along
}

func (m *moving) names() (out []string) {
	for _, s := range m.steps {
		out = append(out, s.Old.Name)
	}
	return out
}

// planMove works out what moving the apps would do. It only reads.
func (h *Cmd) planMove(ctx context.Context, client *docker.Client, tokens []string) (*moving, error) {
	m := &moving{running: map[string]bool{}}
	env := h.EnvMap()
	example, err := envfile.Load(filepath.Join(h.Root, ".env.example"))
	if err != nil {
		return nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	sel, err := selector.Resolve(h.Catalog, tokens, nil)
	if err != nil {
		return nil, err
	}
	report := detect.Analyze(h.Catalog, containers)
	projects := map[string]bool{}
	for _, f := range h.Catalog.Files {
		projects[f.Name] = true
	}
	ours := func(p string) bool { return projects[p] }
	home, _ := os.UserHomeDir()
	var mains []docker.Container
	for _, a := range sel.Apps {
		if state, x := report.State(a.ID); state == detect.External {
			mains = append(mains, x.Container)
		}
	}
	for _, a := range sel.Apps {
		m.ids = append(m.ids, a.ID)
		state, x := report.State(a.ID)
		if state == detect.Running {
			if !a.Internal() && len(sel.Apps) == 1 || slices.Contains(tokens, a.ID) {
				m.problems = append(m.problems, a.ID+" already runs in the homelab")
			}
			continue
		}
		name := ""
		if state == detect.External {
			name = x.Container.Name
		} else {
			// Helpers (databases, caches): by name, or by what they are.
			for _, main := range mains {
				if c, ok := adopt.Helper(a, main, containers, ours); ok {
					name = c.Name
					break
				}
			}
			if name == "" && len(mains) > 0 && a.Internal() && adopt.Database(a) {
				m.problems = append(m.problems, "its database ("+a.ID+") wasn't found beside it, so it would start empty")
			}
		}
		if name == "" {
			continue // nothing old to adopt; it starts fresh
		}
		old, isRunning, err := cli.InspectOld(ctx, client, name)
		if err != nil {
			return nil, err
		}
		m.running[name] = isRunning
		m.from = append(m.from, name)
		step, err := adopt.Plan(h.Catalog, a, old, env, example.Map(), home)
		if err != nil {
			m.problems = append(m.problems, a.ID+": "+err.Error())
			continue
		}
		for _, cp := range step.Copies {
			if why := occupied(ctx, client, cp); why != "" {
				m.problems = append(m.problems, a.ID+": "+why+"; move it aside first")
			}
		}
		for _, w := range step.Left(env, home) {
			m.left = append(m.left, a.ID+": "+w)
		}
		m.steps = append(m.steps, step)
	}

	// The start is checked before anything is stopped: an adopt once stopped
	// a running Decypharr, copied it, then held its start for a key missing
	// from .env, leaving it down (Dec 17).
	if len(m.steps) > 0 && len(m.problems) == 0 {
		held, err := h.startHeld(ctx, containers, sel, m.steps, home)
		if err != nil {
			return nil, err
		}
		m.problems = append(m.problems, held...)
	}
	return m, nil
}

// showMove prints what a move copies and carries over.
func (h *Cmd) showMove(m *moving) {
	u := h.UI
	for _, s := range m.steps {
		u.Printf("  %s %s\n", u.Bold(s.App.ID), u.Dim("from container "+s.Old.Name))
		for _, cp := range s.Copies {
			u.Info("copy %s → %s", describe(h, cp.From, cp.FromVolume), describe(h, cp.To, cp.ToVolume))
		}
		keys := make([]string, 0, len(s.Settings))
		for k := range s.Settings {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			u.Info("carry %s over from the old container (into .env)", k)
		}
	}
}

// MoveWait is how long a moved app has to come up; MoveLook, how often it's
// looked at. Tests shorten both.
var MoveWait, MoveLook = 3 * time.Minute, 3 * time.Second

// move carries out a plan: the old containers stop, their data is copied,
// and the apps start here. One that doesn't come up is put back as it was.
func (h *Cmd) move(ctx context.Context, client *docker.Client, m *moving) error {
	u := h.UI
	was := h.EnvMap()
	// Apps before the databases they use, so nothing loses its database
	// while it is still running.
	var stopped []string
	for i := len(m.steps) - 1; i >= 0; i-- {
		s := m.steps[i]
		if m.running[s.Old.Name] {
			u.Info("stopping %s (can take up to 10 seconds)…", s.Old.Name)
			stopped = append(stopped, s.Old.Name) // one that failed to may have stopped too
			if _, err := client.Runner.Output(ctx, client.Bin, "stop", s.Old.Name); err != nil {
				return h.unadopt(ctx, client, stopped, fmt.Errorf("stopping %s: %w", s.Old.Name, err))
			}
			u.OK("stopped %s", s.Old.Name)
		}
	}
	settings := map[string]string{}
	for _, s := range m.steps {
		for _, cp := range s.Copies {
			if err := copyData(ctx, client, s.App.Project(), cp); err != nil {
				return h.unadopt(ctx, client, stopped, fmt.Errorf("copying %s for %s: %w (what was copied is in %s: move it aside before trying again)", cp.Target, s.App.ID, err, describe(h, cp.To, cp.ToVolume)))
			}
			u.OK("copied %s → %s", describe(h, cp.From, cp.FromVolume), describe(h, cp.To, cp.ToVolume))
		}
		for k, v := range s.Settings {
			settings[k] = v
		}
	}
	if err := h.setEnv(settings); err != nil {
		return h.unadopt(ctx, client, stopped, err)
	}
	if len(settings) > 0 {
		u.OK("carried %d setting(s) into .env", len(settings))
	}
	before := map[string]bool{}
	if cs, err := client.Containers(ctx); err == nil {
		for _, c := range cs {
			before[c.ID] = true
		}
	}
	err := h.RunInstall(ctx, m.ids, InstallOptions{Apply: true}, "Start in the homelab")
	if err == nil {
		err = h.cameUp(ctx, client, m)
	}
	if err != nil {
		for k := range settings {
			settings[k] = was[k]
		}
		return h.putBack(ctx, client, m, before, settings, stopped, err)
	}
	// Started by itself after a restart (restart: always), an old container
	// would take its app's port back.
	for _, n := range m.names() {
		_, _ = client.Runner.Output(ctx, client.Bin, "update", "--restart", "no", n)
	}
	u.Printf("\n  %s\n", u.Dim(fmt.Sprintf("To go back: homelab remove %s --apply, then docker update --restart unless-stopped %[2]s && docker start %[2]s", strings.Join(m.ids, " "), strings.Join(m.names(), " "))))
	return nil
}

func (h *Cmd) setEnv(settings map[string]string) error {
	if len(settings) == 0 {
		return nil
	}
	f, err := envfile.Load(h.EnvFile)
	if err != nil {
		return err
	}
	for k, v := range settings {
		f.Set(k, v)
	}
	return f.Save()
}

// tooOften is how many times an app may start over while its database comes
// up: more, and it isn't going to.
const tooOften = 8

// cameUp waits for the moved apps to run, and says which one doesn't. One
// still busy at the end (upgrading its data, say) counts as up.
func (h *Cmd) cameUp(ctx context.Context, client *docker.Client, m *moving) error {
	deadline := time.Now().Add(MoveWait)
	for {
		bad, busy := "", false
		cs, err := client.Containers(ctx)
		if err != nil {
			return err
		}
		report := detect.Analyze(h.Catalog, cs)
		for _, s := range m.steps {
			state, x := report.State(s.App.ID)
			again := 0
			if x != nil {
				again = x.Container.Restarts
			}
			switch {
			case again >= tooOften:
				return errors.New(s.App.ID + " keeps restarting")
			case state != detect.Running:
				bad = s.App.ID + " didn't start"
			case again > 0 && time.Since(x.Container.StartedAt) < 10*MoveLook: // later, it has settled
				bad = s.App.ID + " keeps restarting"
			case x.Container.Health == "unhealthy":
				bad = s.App.ID + " started, but isn't well"
			case x.Container.Health == "starting", x.Container.Health == "" && time.Since(x.Container.StartedAt) < 10*MoveLook:
				busy = true
			}
		}
		if bad == "" && !busy {
			return nil
		}
		if time.Now().After(deadline) {
			if bad != "" {
				return errors.New(bad)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(MoveLook):
		}
	}
}

// putBack undoes a move whose app didn't come up: what this move started
// goes, the copies it made are set aside, the settings are as before, and
// the old containers run again on their own data, which was only read.
func (h *Cmd) putBack(ctx context.Context, client *docker.Client, m *moving, before map[string]bool, was map[string]string, stopped []string, why error) error {
	ctx = context.WithoutCancel(ctx)
	mine := map[string]string{}
	for _, s := range m.steps {
		mine[s.App.ID] = s.App.Project()
	}
	if cs, err := client.Containers(ctx); err == nil {
		for _, c := range cs {
			if p, ok := mine[c.Service()]; ok && p == c.Project() && !before[c.ID] {
				_, _ = client.Runner.Output(ctx, client.Bin, "rm", "-f", c.ID)
			}
		}
	}
	stamp := time.Now().Format("20060102-150405")
	for _, s := range m.steps {
		for _, cp := range s.Copies {
			if cp.ToVolume {
				// Made by this move, a copy of what the old container still has.
				_, _ = client.Runner.Output(ctx, client.Bin, "volume", "rm", cp.To)
			} else if err := os.Rename(cp.To, cp.To+".not-moved-"+stamp); err != nil && !os.IsNotExist(err) {
				h.UI.Warn("%s couldn't be set aside: %v", h.Rel(cp.To), err)
			}
		}
	}
	if err := h.setEnv(was); err != nil {
		h.UI.Warn("the settings carried over are still in .env: %v", err)
	}
	return h.unadopt(ctx, client, stopped, why)
}

// adoptAll finds every app running outside the homelab, and moves the ones
// that can come along whole, one after another: one that fails is put back
// and doesn't stop the rest. only narrows it to some.
func (h *Cmd) adoptAll(ctx context.Context, client *docker.Client, only []string, apply bool) error {
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	plan := api.MoveInPlan{Apps: []api.MoveInApp{}, Others: []string{}}
	moves := map[string]*moving{}
	taken := map[string]bool{}
	for _, a := range h.Catalog.Apps {
		state, _ := report.State(a.ID)
		if state != detect.External || (len(only) > 0 && !slices.Contains(only, a.ID)) {
			continue
		}
		m, err := h.planMove(ctx, client, []string{a.ID})
		if err != nil {
			return err
		}
		moves[a.ID] = m
		row := api.MoveInApp{ID: a.ID, Name: h.AppName(a.ID), From: m.from}
		row.Why = append(append(row.Why, m.problems...), m.left...)
		row.Ready = len(row.Why) == 0
		for i, w := range row.Why { // its own row names it already
			row.Why[i] = strings.TrimPrefix(w, a.ID+": ")
		}
		for _, n := range row.From {
			taken[n] = true
		}
		plan.Apps = append(plan.Apps, row)
	}
	for _, c := range report.Unmatched {
		if !taken[c.Name] && len(only) == 0 {
			plan.Others = append(plan.Others, c.Name)
		}
	}
	u := h.UI
	if u.JSON && !apply {
		cli.Emit(u, "movein-plan", plan)
		return nil
	}
	u.Title("Move in")
	ready := 0
	for _, r := range plan.Apps {
		if r.Ready {
			ready++
			h.showMove(moves[r.ID])
			continue
		}
		u.Printf("  %s %s\n", u.Bold(r.ID), u.Dim("stays as it is"))
		for _, w := range r.Why {
			u.Warn("%s", w)
		}
	}
	if len(plan.Others) > 0 {
		u.Printf("\n  %s\n", u.Dim("Not in the Store, so left running as they are: "+strings.Join(plan.Others, ", ")))
	}
	if ready == 0 {
		u.Println("Nothing to move in.")
		return nil
	}
	u.Printf("\n  %s\n", u.Dim("One at a time. The old containers are stopped, not removed, and their data stays where it is; an app that doesn't start is put back."))
	if err := h.GoAhead(apply, fmt.Sprintf("\nMove %d app(s) in?", ready)); err != nil {
		return err
	}
	var failed []string
	for _, r := range plan.Apps {
		if !r.Ready {
			continue
		}
		u.Title(r.Name)
		// Looked at again: one moved a moment ago may have brought this along.
		m, err := h.planMove(ctx, client, []string{r.ID})
		switch {
		case err != nil:
		case len(m.steps) == 0:
			continue
		case len(m.problems)+len(m.left) > 0:
			err = errors.New(strings.Join(append(m.problems, m.left...), "; "))
		default:
			err = h.move(ctx, client, m)
		}
		if err != nil {
			u.Fail("%s: %v", r.Name, err)
			failed = append(failed, r.Name)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		u.OK("%s moved in", r.Name)
	}
	if len(failed) > 0 {
		return fmt.Errorf("not moved: %s", strings.Join(failed, ", "))
	}
	u.OK("all moved in")
	return nil
}

// unadopt starts the old containers again when an adoption stops short of its
// install (a full disk during the copy, say): their own data was only read.
// The databases stopped last start first. It returns why, with what runs.
func (h *Cmd) unadopt(ctx context.Context, client *docker.Client, stopped []string, why error) error {
	ctx = context.WithoutCancel(ctx) // an interrupted adoption too
	var down []string
	for i := len(stopped) - 1; i >= 0; i-- {
		if _, err := client.Runner.Output(ctx, client.Bin, "start", stopped[i]); err != nil {
			down = append(down, stopped[i])
		}
	}
	switch {
	case len(down) > 0:
		return fmt.Errorf("%w; not adopted, and these did not start again: docker start %s", why, strings.Join(down, " "))
	case len(stopped) > 0:
		return fmt.Errorf("%w; not adopted, and running as before: %s", why, strings.Join(stopped, ", "))
	}
	return why
}

// startHeld is why the install that follows the copies would not start an
// adopted app (a key missing from .env, the media drive not mounted), as
// install's own plan says, with the settings the adoption carries over
// taken as set. The old containers' own ports aren't counted: they are
// freed when those containers stop.
func (h *Cmd) startHeld(ctx context.Context, containers []docker.Container, sel *selector.Selection, steps []adopt.Step, home string) ([]string, error) {
	carried := map[string]string{}
	adopting := map[string]bool{}
	for _, s := range steps {
		adopting[s.App.ID] = true
		for k, v := range s.Settings {
			carried[k] = v
		}
	}
	plan, err := install.Build(install.Inputs{
		Catalog:    h.Catalog,
		EnvFile:    h.EnvFile,
		EnvExample: filepath.Join(h.Root, ".env.example"),
		Containers: containers,
		Prober:     cli.NewProber(),
		Identity:   domain.HostIdentity(),
		Home:       home,
		Options:    install.Options{IncludeExisting: true},
		Set:        carried,
		MemoryMB:   sysmem.TotalMB(),
	}, sel)
	if err != nil {
		return nil, err
	}
	var held []string
	for _, sk := range plan.Skips {
		if adopting[sk.App.ID] {
			held = append(held, sk.App.ID+" wouldn't start: "+sk.Reason+", so the old container keeps running")
		}
	}
	return held, nil
}

// occupied explains why a copy's destination cannot take the data, or "".
func occupied(ctx context.Context, client *docker.Client, cp adopt.Copy) string {
	if cp.ToVolume {
		if _, err := client.Runner.Output(ctx, client.Bin, "volume", "inspect", cp.To); err == nil {
			return "the volume " + cp.To + " already exists"
		}
		return ""
	}
	if entries, err := os.ReadDir(cp.To); err == nil && len(entries) > 0 {
		return cp.To + " already has files"
	}
	return ""
}

// copyData copies a folder or volume into the homelab's, with cp -a in a
// throwaway container so ownership and permissions survive.
func copyData(ctx context.Context, client *docker.Client, project string, cp adopt.Copy) error {
	if cp.ToVolume {
		key := strings.TrimPrefix(cp.To, project+"_")
		if _, err := client.Runner.Output(ctx, client.Bin, "volume", "create",
			"--label", "com.docker.compose.project="+project, "--label", "com.docker.compose.volume="+key, cp.To); err != nil {
			return err
		}
	} else if err := os.MkdirAll(cp.To, 0o755); err != nil {
		return err
	}
	mount := func(src string, volume bool, dst string, readonly bool) string {
		kind := "bind"
		if volume {
			kind = "volume"
		}
		s := "type=" + kind + ",src=" + src + ",dst=" + dst
		if readonly {
			s += ",readonly"
		}
		return s
	}
	_, err := client.Runner.Output(ctx, client.Bin, "run", "--rm",
		"--mount", mount(cp.From, cp.FromVolume, "/from", true),
		"--mount", mount(cp.To, cp.ToVolume, "/to", false),
		copyImage, "cp", "-a", "/from/.", "/to/")
	return err
}

// describe names a copy end for people: a volume, or a folder (relative
// to the homelab when inside it).
func describe(h *Cmd, path string, volume bool) string {
	if volume {
		return "volume " + path
	}
	return h.Rel(path)
}
