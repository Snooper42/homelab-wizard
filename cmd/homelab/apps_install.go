package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/sysmem"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// installOptions are the flags shared by up, install, and plan.
type installOptions struct {
	apply, dryRun, includeExisting bool
	exclude                        string
	waitMedia                      time.Duration
	set                            map[string]string // --set and --set-stdin
}

var envKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// addSetting records one KEY=value. Errors never repeat the value.
func (o *installOptions) addSetting(kv string) error {
	k, v, ok := strings.Cut(strings.TrimSpace(kv), "=")
	if !ok || !envKey.MatchString(k) {
		return fmt.Errorf("settings are KEY=value")
	}
	if o.set == nil {
		o.set = map[string]string{}
	}
	o.set[k] = v
	return nil
}

func (h *homelab) installFlags(name string, args []string) (installOptions, []string, error) {
	fs := cli.NewFlags(name)
	var o installOptions
	apply := cli.ApplyFlag(fs)
	fs.BoolVar(&o.dryRun, "dry-run", false, "")
	fs.BoolVar(&o.includeExisting, "include-existing", false, "")
	fs.StringVar(&o.exclude, "exclude", "", "")
	fs.DurationVar(&o.waitMedia, "wait-media", 0, "")
	fs.Func("set", "", o.addSetting)
	setStdin := fs.Bool("set-stdin", false, "")
	tokens, err := cli.ParseFlags(fs, args)
	o.apply = *apply
	if err == nil && *setStdin {
		err = h.readSettings(&o)
	}
	return o, tokens, err
}

// readSettings reads KEY=value lines from stdin; blank lines and # comments
// are skipped.
func (h *homelab) readSettings(o *installOptions) error {
	sc := bufio.NewScanner(h.UI.In)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := o.addSetting(line); err != nil {
			return err
		}
	}
	return sc.Err()
}

// up starts the baseline: every container app without a profile.
// newProber checks whether host ports are free when planning an install.
// Tests replace it so plans do not depend on the machine running them.
var newProber = func() ports.Prober { return ports.NewHostProber() }

func (h *homelab) up(ctx context.Context, args []string) error {
	o, tokens, err := h.installFlags("up", args)
	if err != nil {
		return err
	}
	if len(tokens) > 0 {
		return fmt.Errorf("up starts the baseline; to add apps use: homelab install %s", strings.Join(tokens, " "))
	}
	err = h.runInstall(ctx, h.baselineToStart(), o, "Start the homelab")
	if o.apply && !o.dryRun {
		h.retire(ctx)
	}
	if o.waitMedia > 0 {
		// After a restart: the apps Docker could not start before their
		// drive was mounted.
		if started := h.startFailed(ctx, false); len(started) > 0 {
			h.UI.OK("started what could not start before its drive was there: %s", strings.Join(started, ", "))
		}
		if opened := h.openMacApps(ctx); len(opened) > 0 {
			h.UI.OK("opened %s", strings.Join(opened, ", "))
		}
	}
	return err
}

// retired are containers the homelab once ran and no longer does, by
// Compose project and service: Watchtower, whose nightly updates the agent
// runs now (ADR-0020). It held the raw Docker socket, so it goes, with its
// image.
var retired = []struct{ project, service, why string }{
	{"homelab_system", "watchtower", "the background agent runs the nightly updates now"},
}

// retire removes the retired containers still on this machine. up runs it,
// so a homelab drops them at the next login or update.
func (h *homelab) retire(ctx context.Context) {
	client, err := h.Docker(ctx)
	if err != nil {
		return
	}
	cs, err := client.Containers(ctx)
	if err != nil {
		return
	}
	for _, c := range cs {
		for _, r := range retired {
			if c.Labels["com.docker.compose.project"] != r.project || c.Labels["com.docker.compose.service"] != r.service {
				continue
			}
			if err := client.RemoveContainer(ctx, c.ID); err != nil {
				h.UI.Warn("could not remove %s (%s): %v", c.Name, r.why, err)
				continue
			}
			_ = client.RemoveImage(ctx, c.Image)
			h.UI.OK("removed %s: %s", c.Name, r.why)
		}
	}
}

// baselineToStart is the baseline less the apps stopped on purpose
// (data/stopped.json), which up leaves stopped, at login too, and less the
// apps that need one of them, since starting those would start it with
// them (Feishin starts Navidrome). One of those that was running before
// still comes back by itself: Docker restarts it without its dependency.
func (h *homelab) baselineToStart() []string {
	held := stopped.Load(stopped.Path(h.Root))
	if len(held) == 0 {
		return h.baselineIDs()
	}
	var needsHeld func(id string, seen map[string]bool) bool
	needsHeld = func(id string, seen map[string]bool) bool {
		if held.Has(id) {
			return true
		}
		a, ok := h.Catalog.Get(id)
		if !ok || seen[id] {
			return false
		}
		seen[id] = true
		for _, d := range a.DependsOn {
			if needsHeld(d, seen) {
				return true
			}
		}
		return false
	}
	var ids, left, with []string
	for _, id := range h.baselineIDs() {
		switch {
		case held.Has(id):
			left = append(left, id)
		case needsHeld(id, map[string]bool{}):
			with = append(with, id)
		default:
			ids = append(ids, id)
		}
	}
	if len(left) > 0 {
		h.UI.Info("left stopped, as they were stopped on purpose: %s (homelab start starts one)", strings.Join(left, ", "))
	}
	if len(with) > 0 {
		h.UI.Info("not started, as they need an app stopped on purpose: %s", strings.Join(with, ", "))
	}
	return ids
}

func (h *homelab) baselineIDs() []string {
	var ids []string
	for _, a := range h.Catalog.Baseline() {
		ids = append(ids, a.ID)
	}
	return ids
}

func (h *homelab) install(ctx context.Context, args []string) error {
	o, tokens, err := h.installFlags("install", args)
	if err != nil {
		return err
	}
	if len(tokens) == 0 {
		if !h.UI.Interactive {
			if runtime.GOOS == "windows" {
				// PowerShell takes a bare @adblock for its own splatting
				// and passes nothing.
				return fmt.Errorf("name the apps to install (see: homelab apps); for a bundle, leave out the @ (homelab install adblock), which PowerShell drops")
			}
			return fmt.Errorf("name the apps to install (see: homelab apps)")
		}
		client, err := h.Docker(ctx)
		if err != nil {
			return err
		}
		containers, err := client.Containers(ctx)
		if err != nil {
			return err
		}
		if tokens, err = h.pick(detect.Analyze(h.Catalog, containers)); err != nil {
			return err
		}
	}
	return h.runInstall(ctx, tokens, o, "Install plan")
}

// plan previews install (with apps) or up (without).
func (h *homelab) plan(ctx context.Context, args []string) error {
	o, tokens, err := h.installFlags("plan", args)
	if err != nil {
		return err
	}
	o.dryRun = true
	if len(tokens) == 0 {
		return h.runInstall(ctx, h.baselineIDs(), o, "Start the homelab")
	}
	return h.runInstall(ctx, tokens, o, "Install plan")
}

func (h *homelab) runInstall(ctx context.Context, tokens []string, o installOptions, title string) error {
	if o.waitMedia > 0 {
		h.waitForRuntime(ctx, 3*time.Minute)
		h.waitForDrives(ctx, o.waitMedia)
		// Its turn now, not while it waited (turn.go's changes).
		if o.apply && !o.dryRun {
			if err := h.TakeTurn(ctx); err != nil {
				return err
			}
		}
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	sel, err := selector.Resolve(h.Catalog, tokens, cli.SplitList(o.exclude))
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	plan, err := install.Build(install.Inputs{
		Catalog:    h.Catalog,
		EnvFile:    h.EnvFile,
		EnvExample: filepath.Join(h.Root, ".env.example"),
		Containers: containers,
		Prober:     newProber(),
		Identity:   domain.HostIdentity(),
		Home:       home,
		Options:    install.Options{IncludeExisting: o.includeExisting},
		Set:        o.set,
		MemoryMB:   sysmem.TotalMB(),
	}, sel)
	if err != nil {
		return err
	}
	j := h.UI.JSON
	if j {
		cli.Emit(h.UI, "plan", api.PlanOf(plan))
	} else {
		h.showPlan(title, plan)
	}
	if !plan.Ready() {
		if j {
			return fmt.Errorf("the plan has problems")
		}
		return fmt.Errorf("fix the problems above and try again")
	}
	if o.dryRun {
		if !j {
			h.UI.Printf("\n%s\n", h.UI.Dim("Dry run: nothing was changed."))
		}
		return nil
	}
	if len(plan.Start) == 0 {
		if len(plan.EnvChanges) > 0 || len(plan.Ports.Changes) > 0 {
			if err := plan.Env.Save(); err != nil {
				return err
			}
		}
		if j {
			cli.Emit(h.UI, "done", map[string]any{"started": []api.Started{}})
		} else {
			h.UI.Printf("\nNothing to start.\n")
		}
		return nil
	}
	if err := h.GoAhead(o.apply, fmt.Sprintf("\nStart %d app(s)?", len(plan.Start))); err != nil {
		return err
	}
	var progress func(install.Event)
	if j {
		progress = func(ev install.Event) { cli.Emit(h.UI, "progress", ev) }
	} else {
		h.UI.Println()
	}
	// Each app on the version .env keeps for it, the one that wrote its
	// data, rather than whatever is newest.
	if put := h.useKeptVersions(ctx, client, plan.Start); len(put) > 0 && !j {
		h.UI.OK("on the versions .env keeps: %s", strings.Join(put, ", "))
	}
	if err := install.ApplyWithProgress(ctx, plan, client, h.Catalog, h.EnvFile, progress); err != nil {
		return err
	}
	h.keepVersions(ctx, client) // the apps started for the first time
	h.mediaCmd().AfterChange(ctx)
	started := api.StartedOf(plan)
	if j {
		cli.Emit(h.UI, "done", map[string]any{"started": started})
		return nil
	}
	h.UI.Title("Started")
	var rows [][]string
	for _, s := range started {
		if s.URL != "" {
			rows = append(rows, []string{s.Name, h.UI.Cyan(s.URL)})
		}
	}
	h.UI.Table(nil, rows)
	h.autoDomain(ctx, plan) // https addresses: on the domain, or on the tailnet in Home mode
	return nil
}

// autoDomain gives the apps just started their hostnames in Nginx Proxy
// Manager (and the tunnel, for public ones), as Set up the domain would.
func (h *homelab) autoDomain(ctx context.Context, plan *install.Plan) {
	var ids []string
	for _, a := range plan.Start {
		ids = append(ids, a.ID)
	}
	if len(ids) == 0 {
		return
	}
	h.UI.Println()
	if err := h.domainSetup(ctx, []string{"--auto", "--apps", strings.Join(ids, ",")}); err != nil {
		h.UI.Warn("could not give the new apps their addresses: %v (Setup › Set up the domain tries again)", err)
	}
	for _, id := range ids {
		if id == adguardID || id == tailnet.DNSApp {
			if err := h.adguardSetup(ctx, true); err != nil {
				h.UI.Warn("could not set up AdGuard Home: %v (homelab adguard setup tries again)", err)
			}
			break
		}
	}
}

// askRuntime starts the container runtime without a password, where it
// can (host.AskRuntime). Tests replace it.
var askRuntime = host.AskRuntime

// waitForRuntime gives the container runtime time to start after login:
// the startup job often runs before OrbStack or Docker Desktop is up. It is
// asked to start once (its app, or the user's own Docker service).
func (h *homelab) waitForRuntime(ctx context.Context, limit time.Duration) {
	deadline := time.Now().Add(limit)
	for asked := false; ; {
		if _, err := h.Docker(ctx); err == nil || time.Now().After(deadline) {
			return
		}
		if !asked {
			_, _ = askRuntime(h.Host)
			asked = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (h *homelab) showPlan(title string, p *install.Plan) {
	u := h.UI
	u.Title(title)
	for _, n := range p.Selection.Notes {
		u.Info("%s", n)
	}
	env := p.Env.Map()
	if len(p.Start) > 0 {
		u.Printf("\n  %s\n", u.Bold(fmt.Sprintf("Start (%d)", len(p.Start))))
		var rows [][]string
		for _, a := range p.Start {
			why := a.Meta.Description
			if parent, ok := p.Selection.RequiredBy[a.ID]; ok {
				why = "needed by " + parent
			}
			rows = append(rows, []string{u.Green("+"), a.ID, u.Dim(a.Project()), u.Dim(why), u.Cyan(ports.WebURL(a, p.Ports.Bindings, compose.MapLookup(env)))})
		}
		u.Table(nil, rows)
	}
	if len(p.Skips) > 0 {
		u.Printf("\n  %s\n", u.Bold(fmt.Sprintf("Skip (%d)", len(p.Skips))))
		var rows [][]string
		for _, s := range p.Skips {
			rows = append(rows, []string{u.Dim("="), s.App.ID, u.Dim(s.Reason)})
		}
		u.Table(nil, rows)
	}
	if len(p.Ports.Changes) > 0 {
		u.Printf("\n  %s\n", u.Bold("Port changes"))
		for _, c := range p.Ports.Changes {
			u.Info("%s %d → %d (%s)", c.Var, c.From, c.To, c.Reason)
		}
	}
	var created bool
	secrets := 0
	var other []envfile.Change
	for _, c := range p.EnvChanges {
		switch {
		case c.Key == ".env":
			created = true
		case c.Secret:
			secrets++
		default:
			other = append(other, c)
		}
	}
	if created || secrets > 0 || len(other) > 0 || len(p.Dirs) > 0 || len(p.Networks) > 0 || len(p.Seeds) > 0 {
		u.Printf("\n  %s\n", u.Bold("Setup"))
		if created {
			u.Info("create .env from .env.example")
		}
		if secrets > 0 {
			u.Info("generate %d secret(s) in .env (save the passwords in your password manager: each app's ⚙ on Home)", secrets)
		}
		added := 0
		for _, c := range other {
			if c.Reason == "added from .env.example" {
				added++
				continue
			}
			u.Info("%s: %s %s", c.Key, c.Reason, u.Dim(c.Value))
		}
		if added > 0 {
			u.Info("add %d new setting(s) from .env.example", added)
		}
		if len(p.Dirs) > 0 {
			u.Info("create %d data folder(s)", len(p.Dirs))
		}
		for _, sd := range p.Seeds {
			u.Info("give %s its starter files: %s", sd.App, strings.Join(sd.Files, ", "))
		}
		for _, n := range p.Networks {
			u.Info("make sure the %s network exists", n)
		}
	}
	if len(p.Warnings) > 0 {
		u.Printf("\n  %s\n", u.Bold("Warnings"))
		for _, w := range p.Warnings {
			u.Warn("%s", w)
		}
	}
	if len(p.Problems) > 0 {
		u.Printf("\n  %s\n", u.Bold("Problems"))
		for _, pr := range p.Problems {
			u.Fail("%s", pr)
		}
	}
}

// pick shows the grouped catalog and reads a selection.
func (h *homelab) pick(report *detect.Report) ([]string, error) {
	u := h.UI
	u.Title("Pick apps to install")
	u.Printf("%s\n", u.Dim("Apps already running are marked; they will be skipped."))
	items := u.ShowPicker(h.Catalog.Grouped(false), func(a *catalog.App) string {
		if a.Native() != nil {
			return "native app"
		}
		if st, _ := report.State(a.ID); st != detect.NotInstalled {
			return st.String()
		}
		if !a.Optional() {
			return "baseline"
		}
		return ""
	})
	var bundles []string
	for _, b := range h.Catalog.Bundles {
		bundles = append(bundles, "@"+b.ID)
	}
	u.Printf("\n  %s %s\n", u.Dim("Bundles:"), strings.Join(bundles, " "))
	for {
		in, err := u.Ask("\nApps (e.g. 1 4 7-9, sonarr, *-arr; blank to cancel):")
		if err != nil || in == "" {
			return nil, cli.ErrCancelled
		}
		tokens, err := ui.ParsePick(in, items)
		if err != nil {
			u.Fail("%v", err)
			continue
		}
		if _, err := selector.Resolve(h.Catalog, tokens, nil); err != nil {
			u.Fail("%v", err)
			continue
		}
		return tokens, nil
	}
}
