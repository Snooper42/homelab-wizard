package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/releases"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/started"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/sysmem"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/updates"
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
	fs := newFlags(name)
	var o installOptions
	apply := applyFlag(fs)
	fs.BoolVar(&o.dryRun, "dry-run", false, "")
	fs.BoolVar(&o.includeExisting, "include-existing", false, "")
	fs.StringVar(&o.exclude, "exclude", "", "")
	fs.DurationVar(&o.waitMedia, "wait-media", 0, "")
	fs.Func("set", "", o.addSetting)
	setStdin := fs.Bool("set-stdin", false, "")
	tokens, err := parseFlags(fs, args)
	o.apply = *apply
	if err == nil && *setStdin {
		err = h.readSettings(&o)
	}
	return o, tokens, err
}

// readSettings reads KEY=value lines from stdin; blank lines and # comments
// are skipped.
func (h *homelab) readSettings(o *installOptions) error {
	sc := bufio.NewScanner(h.ui.In)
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
			h.ui.OK("started what could not start before its drive was there: %s", strings.Join(started, ", "))
		}
		if opened := h.openMacApps(ctx); len(opened) > 0 {
			h.ui.OK("opened %s", strings.Join(opened, ", "))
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
	client, err := h.docker(ctx)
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
				h.ui.Warn("could not remove %s (%s): %v", c.Name, r.why, err)
				continue
			}
			_ = client.RemoveImage(ctx, c.Image)
			h.ui.OK("removed %s: %s", c.Name, r.why)
		}
	}
}

// baselineToStart is the baseline less the apps stopped on purpose
// (data/stopped.json), which up leaves stopped, at login too, and less the
// apps that need one of them, since starting those would start it with
// them (Feishin starts Navidrome). One of those that was running before
// still comes back by itself: Docker restarts it without its dependency.
func (h *homelab) baselineToStart() []string {
	held := stopped.Load(stopped.Path(h.root))
	if len(held) == 0 {
		return h.baselineIDs()
	}
	var needsHeld func(id string, seen map[string]bool) bool
	needsHeld = func(id string, seen map[string]bool) bool {
		if held.Has(id) {
			return true
		}
		a, ok := h.catalog.Get(id)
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
		h.ui.Info("left stopped, as they were stopped on purpose: %s (homelab start starts one)", strings.Join(left, ", "))
	}
	if len(with) > 0 {
		h.ui.Info("not started, as they need an app stopped on purpose: %s", strings.Join(with, ", "))
	}
	return ids
}

func (h *homelab) baselineIDs() []string {
	var ids []string
	for _, a := range h.catalog.Baseline() {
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
		if !h.ui.Interactive {
			if runtime.GOOS == "windows" {
				// PowerShell takes a bare @adblock for its own splatting
				// and passes nothing.
				return fmt.Errorf("name the apps to install (see: homelab apps); for a bundle, leave out the @ (homelab install adblock), which PowerShell drops")
			}
			return fmt.Errorf("name the apps to install (see: homelab apps)")
		}
		client, err := h.docker(ctx)
		if err != nil {
			return err
		}
		containers, err := client.Containers(ctx)
		if err != nil {
			return err
		}
		if tokens, err = h.pick(detect.Analyze(h.catalog, containers)); err != nil {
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
			if err := h.takeTurn(ctx); err != nil {
				return err
			}
		}
	}
	client, err := h.docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	sel, err := selector.Resolve(h.catalog, tokens, splitList(o.exclude))
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	plan, err := install.Build(install.Inputs{
		Catalog:    h.catalog,
		EnvFile:    h.envFile,
		EnvExample: filepath.Join(h.root, ".env.example"),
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
	j := h.ui.JSON
	if j {
		emit(h.ui, "plan", api.PlanOf(plan))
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
			h.ui.Printf("\n%s\n", h.ui.Dim("Dry run: nothing was changed."))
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
			emit(h.ui, "done", map[string]any{"started": []api.Started{}})
		} else {
			h.ui.Printf("\nNothing to start.\n")
		}
		return nil
	}
	if err := h.goAhead(o.apply, fmt.Sprintf("\nStart %d app(s)?", len(plan.Start))); err != nil {
		return err
	}
	var progress func(install.Event)
	if j {
		progress = func(ev install.Event) { emit(h.ui, "progress", ev) }
	} else {
		h.ui.Println()
	}
	// Each app on the version .env keeps for it, the one that wrote its
	// data, rather than whatever is newest.
	if put := h.useKeptVersions(ctx, client, plan.Start); len(put) > 0 && !j {
		h.ui.OK("on the versions .env keeps: %s", strings.Join(put, ", "))
	}
	if err := install.ApplyWithProgress(ctx, plan, client, h.catalog, h.envFile, progress); err != nil {
		return err
	}
	h.keepVersions(ctx, client) // the apps started for the first time
	h.afterChange(ctx)
	started := api.StartedOf(plan)
	if j {
		emit(h.ui, "done", map[string]any{"started": started})
		return nil
	}
	h.ui.Title("Started")
	var rows [][]string
	for _, s := range started {
		if s.URL != "" {
			rows = append(rows, []string{s.Name, h.ui.Cyan(s.URL)})
		}
	}
	h.ui.Table(nil, rows)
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
	h.ui.Println()
	if err := h.domainSetup(ctx, []string{"--auto", "--apps", strings.Join(ids, ",")}); err != nil {
		h.ui.Warn("could not give the new apps their addresses: %v (Setup › Set up the domain tries again)", err)
	}
	for _, id := range ids {
		if id == adguardID || id == tailnet.DNSApp {
			if err := h.adguardSetup(ctx, true); err != nil {
				h.ui.Warn("could not set up AdGuard Home: %v (homelab adguard setup tries again)", err)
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
		if _, err := h.docker(ctx); err == nil || time.Now().After(deadline) {
			return
		}
		if !asked {
			_, _ = askRuntime(h.host)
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
	u := h.ui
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
	u := h.ui
	u.Title("Pick apps to install")
	u.Printf("%s\n", u.Dim("Apps already running are marked; they will be skipped."))
	items := u.ShowPicker(h.catalog.Grouped(false), func(a *catalog.App) string {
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
	for _, b := range h.catalog.Bundles {
		bundles = append(bundles, "@"+b.ID)
	}
	u.Printf("\n  %s %s\n", u.Dim("Bundles:"), strings.Join(bundles, " "))
	for {
		in, err := u.Ask("\nApps (e.g. 1 4 7-9, sonarr, *-arr; blank to cancel):")
		if err != nil || in == "" {
			return nil, errCancelled
		}
		tokens, err := ui.ParsePick(in, items)
		if err != nil {
			u.Fail("%v", err)
			continue
		}
		if _, err := selector.Resolve(h.catalog, tokens, nil); err != nil {
			u.Fail("%v", err)
			continue
		}
		return tokens, nil
	}
}

func (h *homelab) status(ctx context.Context, args []string) error {
	fs := newFlags("status")
	all := fs.Bool("all", false, "")
	timing := fs.Bool("timing", false, "")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	if *timing {
		h.printTiming(ctx)
		return nil
	}
	st, err := h.statusOf(ctx, *all)
	if err != nil {
		return err
	}
	u := h.ui
	if u.JSON {
		emit(u, "status", st)
		return nil
	}
	u.Title("Homelab status")
	held := stopped.Load(stopped.Path(h.root))
	var rows [][]string
	changed := 0
	for _, a := range st.Apps {
		state, health := a.State, a.Health
		switch state {
		case "running":
			state = u.Green(state)
		case "stopped", "missing":
			state = u.Yellow(state)
		case "elsewhere":
			state = u.Cyan(state)
			health = u.Dim("container " + a.Container)
		default:
			state = u.Dim(state)
		}
		switch health {
		case "healthy":
			health = u.Green(health)
		case "unhealthy":
			health = u.Red(health)
		case "starting":
			health = u.Yellow(health)
		case "native":
			health = u.Dim(health)
		}
		if a.NotAnswering != "" {
			health = u.Red("not answering: " + a.NotAnswering)
		}
		if _, mine := held[a.ID]; a.StoppedWhy != "" && !mine {
			health = u.Red(a.StoppedWhy) // it stopped by itself
		}
		if a.SettingsChanged {
			state += u.Yellow(", settings changed")
			changed++
		}
		rows = append(rows, []string{a.ID, state, health, u.Cyan(a.URL), u.Dim(a.Address)})
	}
	u.Table([]string{"APP", "STATE", "HEALTH", strings.ToUpper("On " + h.host.Machine), "ADDRESS"}, rows)
	if st.Missing > 0 {
		u.Printf("\n  %s\n", u.Yellow(fmt.Sprintf("%d of the homelab's own apps are not running: homelab up shows why.", st.Missing)))
	}
	if changed > 0 {
		u.Printf("\n  %s\n", u.Yellow(fmt.Sprintf("%d app(s) still run the settings they started with: homelab fix (or up) applies the changed ones.", changed)))
	}
	if st.Unmatched > 0 {
		u.Printf("\n  %s\n", u.Dim(fmt.Sprintf("%d other running container(s) are not catalog apps (homelab detect).", st.Unmatched)))
	}
	return nil
}

// statusOf is the state of every app; helpers only with all.
func (h *homelab) statusOf(ctx context.Context, all bool) (api.Status, error) {
	client, err := h.docker(ctx)
	if err != nil {
		return api.Status{}, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return api.Status{}, err
	}
	st := api.StatusOf(ctx, h.catalog, containers, h.envMap(), all)
	st.MarkChanged(api.Changed(ctx, h.catalog, client, h.envFile, containers))
	return st, nil
}

func (h *homelab) apps(_ context.Context, args []string) error {
	fs := newFlags("apps")
	category := fs.String("category", "", "")
	all := fs.Bool("all", false, "")
	gold := fs.Bool("gold", false, "")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	u := h.ui
	if u.JSON {
		emit(u, "catalog", api.CatalogOf(h.catalog))
		return nil
	}
	shown := 0
	for _, g := range h.catalog.Grouped(*all) {
		if *category != "" && g.ID != *category {
			continue
		}
		var rows [][]string
		for _, a := range g.Apps {
			if *gold && a.Tier() != catalog.TierGold {
				continue
			}
			names := a.ID
			if len(a.Meta.Aliases) > 0 {
				names += u.Dim(" (" + strings.Join(a.Meta.Aliases, ", ") + ")")
			}
			kind := u.Green("baseline")
			switch {
			case a.Native() != nil:
				kind = u.Cyan("native")
			case a.Internal():
				kind = u.Dim("helper")
			case a.Optional():
				kind = u.Dim("optional")
			}
			tier := u.Dim("experimental")
			if a.Tier() == catalog.TierGold {
				tier = u.Yellow("gold")
			}
			rows = append(rows, []string{names, kind, tier, u.Dim(a.Meta.Description)})
			shown++
		}
		if len(rows) > 0 {
			u.Printf("\n  %s %s\n", u.Bold(g.Label), u.Dim("cat:"+g.ID))
			u.Table(nil, rows)
		}
	}
	if shown == 0 && *gold {
		return fmt.Errorf("no Gold Tier apps in category %q", *category)
	}
	if shown == 0 {
		return fmt.Errorf("no apps in category %q", *category)
	}
	u.Printf("\n  %s\n", u.Dim(fmt.Sprintf("%d apps. Baseline apps start with homelab up; add optional ones with homelab install <app>.", shown)))
	u.Printf("  %s\n", u.Dim("Gold: the household's core apps, kept working first; experimental: installs and runs, with less behind it (homelab apps --gold)."))
	return nil
}

func (h *homelab) bundles(context.Context, []string) error {
	u := h.ui
	u.Title("Bundles")
	var rows [][]string
	for _, b := range h.catalog.Bundles {
		names := "@" + b.ID
		if len(b.Aliases) > 0 {
			names += u.Dim(" (" + strings.Join(b.Aliases, ", ") + ")")
		}
		rows = append(rows, []string{names, b.Description, u.Dim(strings.Join(b.Apps, " "))})
	}
	u.Table(nil, rows)
	u.Printf("\n  %s\n", u.Dim("Install with: homelab install @arr   (mix with apps: homelab install @arr seerr)"))
	return nil
}

func (h *homelab) detect(ctx context.Context, _ []string) error {
	client, err := h.docker(ctx)
	if err != nil {
		return err
	}
	info, _ := client.Info(ctx)
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.catalog, containers)
	u := h.ui
	u.Title(fmt.Sprintf("Containers on %s (%d)", info.Runtime(), len(containers)))
	var rows [][]string
	for _, m := range report.Summary() {
		state := u.Green("running")
		if !m.Container.Running {
			state = u.Yellow(m.Container.State)
		}
		owner := u.Dim("outside the homelab: install skips it")
		if m.How == detect.ByLabel {
			owner = u.Dim("managed (" + m.Container.Project() + ")")
		}
		rows = append(rows, []string{m.Container.Name, m.App.ID, state, m.How, owner})
	}
	if len(rows) > 0 {
		u.Table([]string{"CONTAINER", "APP", "STATE", "MATCHED BY", ""}, rows)
	} else {
		u.Printf("  No catalog apps are running yet.\n")
	}
	if len(report.Unmatched) > 0 {
		u.Printf("\n  %s\n", u.Bold("Other running containers"))
		var other [][]string
		for _, c := range report.Unmatched {
			var ps []string
			for _, p := range c.Ports {
				ps = append(ps, fmt.Sprintf("%d/%s", p.HostPort, p.Protocol))
			}
			other = append(other, []string{c.Name, u.Dim(c.Image), strings.Join(ps, " ")})
		}
		u.Table(nil, other)
		u.Printf("  %s\n", u.Dim("Their ports are avoided automatically when installing."))
	}
	return nil
}

// byProject groups apps by compose file, in catalog file order.
func (h *homelab) byProject(apps []*catalog.App) []projectApps {
	var out []projectApps
	for _, f := range h.catalog.Files {
		pa := projectApps{file: f}
		seen := map[string]bool{}
		for _, a := range apps {
			if a.File != f || a.Native() != nil {
				continue
			}
			pa.ids = append(pa.ids, a.ID)
			if a.BuildContext != "" {
				pa.built = append(pa.built, a.ID)
			}
			for _, p := range a.Profiles {
				if !seen[p] {
					seen[p] = true
					pa.profiles = append(pa.profiles, p)
				}
			}
		}
		if len(pa.ids) > 0 {
			out = append(out, pa)
		}
	}
	return out
}

type projectApps struct {
	file     *compose.File
	ids      []string
	built    []string
	profiles []string
}

// lifecycle runs compose start/stop/restart/update/remove on selected apps.
func (h *homelab) lifecycle(action string) func(context.Context, []string) error {
	return func(ctx context.Context, args []string) error {
		fs := newFlags(action)
		apply := applyFlag(fs)
		all, nightly := false, false
		var until string
		if action == "stop" {
			// --until: stopped for a while, started again then (homelab
			// stop immich --until 21:00); without it, until someone starts it.
			fs.StringVar(&until, "until", "", "")
		}
		if action == "update" {
			fs.BoolVar(&all, "all", false, "")
			// --nightly: the agent's nightly run. No release notes asked
			// of GitHub for every app, and an alert says what changed.
			fs.BoolVar(&nightly, "nightly", false, "")
		}
		tokens, err := parseFlags(fs, args)
		if err != nil {
			return err
		}
		if nightly && !all {
			return fmt.Errorf("--nightly goes with --all")
		}
		if all {
			if len(tokens) > 0 {
				return fmt.Errorf("homelab update --all takes no app names")
			}
			if tokens, err = h.updatable(ctx); err != nil {
				return err
			}
			if len(tokens) == 0 {
				h.ui.Printf("Nothing to update now: no running app takes image updates today.\n")
				return nil
			}
			// In plain words, by the apps' names (usability task 4): what has
			// an update, whose data is copied first, and what is held.
			names := make([]string, len(tokens))
			for i, id := range tokens {
				names[i] = h.appName(id)
			}
			if len(names) == 1 {
				h.ui.Printf("This app has an update: %s.\n", names[0])
			} else {
				h.ui.Printf("These %d apps have updates: %s.\n", len(names), strings.Join(names, ", "))
			}
			if !*apply {
				if copied := h.copiedFirst(ctx, tokens); len(copied) > 0 {
					h.ui.Printf("Their data is copied first, so each update can be undone: %s.\n", strings.Join(copied, ", "))
				}
			}
			if held := updates.Held(h.envMap()); len(held) > 0 {
				heldNames := make([]string, len(held))
				for i, id := range held {
					heldNames[i] = h.appName(id)
				}
				h.ui.Printf("Held, so left alone: %s.\n", strings.Join(heldNames, ", "))
			}
			if !nightly {
				h.whatsNew(ctx, tokens)
			}
			if err := h.goAhead(*apply, fmt.Sprintf("Update these %d apps now?", len(tokens))); err != nil {
				return err
			}
		}
		if len(tokens) == 0 {
			return fmt.Errorf("name the apps to %s", action)
		}
		end, err := stopped.ParseUntil(until, time.Now())
		if err != nil {
			return err
		}
		sel, err := selector.Resolve(h.catalog, tokens, nil)
		if err != nil {
			return err
		}
		if action == "update" && !all && media.Held(h.root) {
			for _, a := range sel.Apps {
				if sel.Requested[a.ID] && media.IsApp(a.ID) {
					return fmt.Errorf("Library is moving files in the folders %s reads: update it once that's done", a.Name())
				}
			}
		}
		// Only act on what was asked for; dependencies keep running.
		var apps []*catalog.App
		for _, a := range sel.Apps {
			if sel.Requested[a.ID] {
				if a.Native() != nil {
					h.ui.Warn("%s runs as its own program, not in a container; manage it in its own app", a.ID)
					continue
				}
				apps = append(apps, a)
			}
		}
		if len(apps) == 0 {
			return nil
		}
		if action == "remove" {
			var names []string
			for _, a := range apps {
				names = append(names, a.ID)
			}
			if err := h.goAhead(*apply, fmt.Sprintf("Remove the containers for %s? App data on disk is kept.", strings.Join(names, ", "))); err != nil {
				return err
			}
		}
		client, err := h.docker(ctx)
		if err != nil {
			return err
		}
		// What each runs now, to say afterwards what changed (sayUpdated).
		var ranBefore map[string]ranImage
		if action == "update" {
			if !all {
				var ids []string
				for _, a := range apps {
					ids = append(ids, a.ID)
				}
				h.whatsNew(ctx, ids)
			}
			if cs, err := client.Containers(ctx); err == nil {
				ranBefore = h.imagesOf(cs)
			}
			if err := h.beforeUpdate(ctx, client, apps); err != nil {
				return err
			}
		}
		// The nightly updates (--all) wait out a new release's first days for
		// the apps marked hold (items 87, 88); one asked for by name goes now.
		if action == "update" && all {
			apps = h.holdNew(ctx, client, apps)
			if len(apps) == 0 {
				return nil
			}
		}
		// With --all, one project that fails to update leaves the others
		// to go ahead; the failures are listed at the end.
		var failed, updated, done []string
		projects := h.byProject(apps)
		for i, pa := range projects {
			h.ui.Step(i+1, len(projects), "%s %s", stepVerb[action], strings.Join(pa.ids, ", "))
			p := h.project(pa.file)
			run := func(args ...string) error { return client.Compose(ctx, p, pa.profiles, args...) }
			switch action {
			case "update":
				err = run(append([]string{"pull", "--ignore-buildable"}, pa.ids...)...)
				if err == nil && len(pa.built) > 0 {
					err = run(append([]string{"build", "--pull"}, pa.built...)...)
				}
				if err == nil {
					// The new images are here: a copy of each app's
					// data before it moves to its new one.
					ids, notCopied, copied := h.copyUpdating(ctx, client, pa.ids)
					failed = append(failed, notCopied...)
					if len(ids) > 0 {
						if err = run(append([]string{"up", "--detach"}, ids...)...); err == nil {
							updated = append(updated, ids...)
						} else {
							// Stopped for their copies, and not started on the new
							// images: back on the ones they ran, not left stopped.
							h.backAfterFailedUp(ctx, client, copied, err)
						}
					}
				}
			case "remove":
				err = run(append([]string{"rm", "--stop", "--force"}, pa.ids...)...)
			case "start", "restart":
				err = h.startApps(ctx, client, p, pa.profiles, action, pa.ids)
			default:
				err = run(append([]string{action}, pa.ids...)...)
			}
			if err != nil {
				if !all {
					h.markStopped(action, done, end)
					h.noteLifecycle(action, nightly, done, updated)
					return err
				}
				h.ui.Warn("%s: %v", strings.Join(pa.ids, ", "), err)
				failed = append(failed, pa.ids...)
				continue
			}
			if action != "update" {
				done = append(done, pa.ids...)
			}
		}
		h.markStopped(action, append(done, updated...), end)
		h.noteLifecycle(action, nightly, done, updated)
		if action == "update" {
			// Keep what they ran before, to go back to (homelab rollback),
			// and say what changed, in words.
			if cs, err := client.Containers(ctx); err == nil {
				h.trackUpdates(ctx, client, cs, false)
				h.sayUpdated(ranBefore, h.imagesOf(cs), updated)
			}
		}
		if action == "remove" {
			// Taken out on purpose: the watchdog no longer counts them as
			// apps that ran and went missing.
			path := health.StatePath(h.root)
			state := health.LoadState(path)
			for _, a := range apps {
				state.Forget(a.ID)
			}
			if err := state.Save(path); err != nil {
				h.ui.Warn("could not update the watchdog's state: %v", err)
			}
		}
		if action != "update" && action != "restart" {
			h.afterChange(ctx)
		}
		if nightly {
			h.nightlyAlert(ctx, updated, failed)
		}
		if len(failed) > 0 {
			return fmt.Errorf("not updated: %s (the rest were)", strings.Join(failed, ", "))
		}
		return nil
	}
}

// markStopped keeps which apps were stopped on purpose (data/stopped.json):
// stopped ones go in, until end when it is set, so nothing that starts apps
// by itself starts them; started, restarted, updated, or removed ones come
// out, as they are no longer stopped by anyone.
func (h *homelab) markStopped(action string, ids []string, end time.Time) {
	if len(ids) == 0 {
		return
	}
	err := stopped.Update(stopped.Path(h.root), func(r stopped.Record) bool {
		before := len(r)
		for _, id := range ids {
			switch action {
			case "stop":
				r[id] = stopped.Stop{Since: time.Now().Truncate(time.Second), Until: end}
			case "start", "restart", "update", "remove":
				delete(r, id)
			}
		}
		return action == "stop" || len(r) != before
	})
	if err != nil {
		h.ui.Warn("could not keep which apps were stopped on purpose: %v", err)
		return
	}
	if action == "stop" && !end.IsZero() {
		h.ui.Info("starts again by itself at %s", end.Local().Format("Mon 3:04 PM"))
	}
}

// noteLifecycle keeps why the apps a lifecycle command started did: you
// (Start, Restart), or an update, yours or the nightly one's.
func (h *homelab) noteLifecycle(action string, nightly bool, done, updated []string) {
	if action == "update" {
		h.recordLifecycle(action, nightly, updated)
	} else {
		h.recordLifecycle(action, nightly, done)
	}
	switch action {
	case "start", "restart":
		h.noteStarted(started.You, done...)
	case "update":
		why := started.Updated
		if nightly {
			why = started.Nightly
		}
		h.noteStarted(why, updated...)
	}
}

// nightlyAlert tells the phone what the nightly update did, as Watchtower
// did before the agent ran it: the apps on a newer version, and the ones
// that could not be updated. A night with nothing new sends nothing.
func (h *homelab) nightlyAlert(ctx context.Context, updated, failed []string) {
	if len(updated) == 0 && len(failed) == 0 {
		return
	}
	name := func(ids []string) string {
		var names []string
		for _, id := range ids {
			if a, ok := h.catalog.Get(id); ok {
				names = append(names, a.Name())
			} else {
				names = append(names, id)
			}
		}
		return strings.Join(names, ", ")
	}
	m := notify.Message{Title: "Homelab: apps updated tonight", Tags: []string{"arrow_up"}}
	var lines []string
	if len(updated) > 0 {
		lines = append(lines, "Updated: "+name(updated)+". Each one's data was copied first; homelab rollback <app> goes back for a week.")
	}
	if len(failed) > 0 {
		m.Title, m.Priority, m.Tags = "Homelab: the nightly update did not finish", 4, []string{"warning"}
		lines = append(lines, "Not updated: "+name(failed)+". They run as before; homelab update <app> tries again and says why.")
	}
	m.Body = strings.Join(lines, "\n")
	h.alert(ctx, "watchtower", m)
}

// stepVerb names each lifecycle action for its progress steps.
var stepVerb = map[string]string{"update": "Updating", "start": "Starting", "stop": "Stopping", "restart": "Restarting", "remove": "Removing"}

// updatable is every running app that takes image updates, the nightly
// ones and those rebuilt from a Dockerfile, without the held ones and those
// whose update days (data/update-days.json) leave out today: homelab update --all.
func (h *homelab) updatable(ctx context.Context) ([]string, error) {
	client, err := h.docker(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	report := detect.Analyze(h.catalog, containers)
	env := h.envMap()
	held := updates.Held(env)
	tidying := media.Held(h.root)
	today, days := time.Now().Weekday(), updates.LoadDays(updates.DaysPath(h.root))
	var ids, waiting, notToday []string
	for _, a := range h.catalog.Apps {
		how, _ := a.UpdatePolicy()
		if how != "nightly" && how != "built" || slices.Contains(held, a.ID) {
			continue
		}
		if !updates.DueOn(days, a.ID, today) {
			if _, running := runningContainer(report, a.ID); running {
				notToday = append(notToday, a.Name()+" ("+updates.DaysText(days[a.ID])+")")
			}
			continue
		}
		// Tidy Up is moving files: the apps that read the libraries wait
		// for the next night, so none restarts in the middle of a swap.
		if tidying && media.IsApp(a.ID) {
			if _, running := runningContainer(report, a.ID); running {
				waiting = append(waiting, a.ID)
			}
			continue
		}
		if _, running := runningContainer(report, a.ID); running {
			ids = append(ids, a.ID)
		}
	}
	if len(waiting) > 0 {
		h.ui.Printf("Library is moving files, so these wait for the next update: %s.\n", strings.Join(waiting, ", "))
	}
	if len(notToday) > 0 {
		h.ui.Printf("Updated on their own days, so not today: %s.\n", strings.Join(notToday, ", "))
	}
	return ids, nil
}

func (h *homelab) logs(ctx context.Context, args []string) error {
	fs := newFlags("logs")
	follow := fs.Bool("f", false, "")
	tail := fs.String("tail", "200", "")
	explain := fs.Bool("explain", false, "")
	tokens, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(tokens) != 1 {
		return fmt.Errorf("usage: homelab logs <app> [-f] [--explain]")
	}
	a, ok := h.catalog.Get(tokens[0])
	if !ok {
		return fmt.Errorf("unknown app %q", tokens[0])
	}
	if a.Native() != nil {
		return fmt.Errorf("%s runs as its own program, not in a container; see its own logs", a.ID)
	}
	client, err := h.docker(ctx)
	if err != nil {
		return err
	}
	cargs := []string{"logs", "--no-log-prefix", "--tail", *tail}
	if *explain {
		return h.explainLogs(ctx, client, a, append(cargs, a.ID))
	}
	if *follow {
		cargs = append(cargs, "--follow")
	}
	return client.Compose(ctx, h.project(a.File), a.Profiles, append(cargs, a.ID)...)
}

// compose runs any docker compose command in the project of an app or stack:
//
//	homelab compose immich exec immich-database psql -U postgres
//	homelab compose paperless ps
func (h *homelab) compose(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: homelab compose <app|category|stack> <compose args...>")
	}
	f := h.fileFor(args[0])
	if f == nil {
		return fmt.Errorf("no app or stack named %q", args[0])
	}
	client, err := h.docker(ctx)
	if err != nil {
		return err
	}
	// Enable every profile in the file so commands like down or ps see
	// optional services too.
	seen := map[string]bool{}
	var profiles []string
	for _, id := range f.Order {
		for _, p := range f.Services[id].Profiles {
			if !seen[p] {
				seen[p] = true
				profiles = append(profiles, p)
			}
		}
	}
	return client.Compose(ctx, h.project(f), profiles, args[1:]...)
}

// fileFor finds a compose file by app id/alias, stack folder, or project name.
func (h *homelab) fileFor(name string) *compose.File {
	if a, ok := h.catalog.Get(name); ok && a.Native() == nil {
		return a.File
	}
	for _, f := range h.catalog.Files {
		stack := f != h.catalog.Files[0] && f.Category == "" && filepath.Base(f.Dir) == name
		if f.Name == name || f.Name == "homelab_"+strings.ReplaceAll(name, "-", "_") || f.Category == name || stack {
			return f
		}
	}
	return nil
}

// envMap is .env layered over .env.example, so settings missing from an
// older .env still have their defaults.
func (h *homelab) envMap() map[string]string {
	out := map[string]string{}
	for _, path := range []string{filepath.Join(h.root, ".env.example"), h.envFile} {
		if env, err := envfile.Load(path); err == nil {
			for k, v := range env.Map() {
				out[k] = v
			}
		}
	}
	return out
}

// runningContainer returns the running container for an app, if any.
func runningContainer(report *detect.Report, id string) (docker.Container, bool) {
	if st, m := report.State(id); st == detect.Running && m != nil {
		return m.Container, true
	}
	return docker.Container{}, false
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// ranImage is the image an app runs and the version it says (its label or
// tag), as releases.Version reads it; "" when it says none.
type ranImage struct{ imageID, version string }

// imagesOf is each catalog app's running image, by its id.
func (h *homelab) imagesOf(containers []docker.Container) map[string]ranImage {
	report := detect.Analyze(h.catalog, containers)
	out := map[string]ranImage{}
	for _, a := range h.catalog.Apps {
		if ctr, ok := runningContainer(report, a.ID); ok {
			out[a.ID] = ranImage{ctr.ImageID, releases.Version(ctr.Image, ctr.Labels)}
		}
	}
	return out
}

// sayUpdated says what an update did (usability task 4, item 12): each app
// now on a new image, from which version to which when its image says (or
// "a newer build"), then those already up to date. ids are the apps it ran.
func (h *homelab) sayUpdated(before, after map[string]ranImage, ids []string) {
	var changed, same []string
	for _, id := range ids {
		b, was := before[id]
		a, is := after[id]
		if !was || !is {
			continue
		}
		name := h.appName(id)
		switch {
		case a.imageID == b.imageID:
			same = append(same, name)
		case b.version != "" && a.version != "" && a.version != b.version:
			changed = append(changed, fmt.Sprintf("%s %s → %s", name, b.version, a.version))
		default:
			changed = append(changed, name+" (a newer build)")
		}
	}
	if len(changed) > 0 {
		h.ui.Printf("Updated: %s.\n", strings.Join(changed, ", "))
	}
	if len(same) > 0 {
		h.ui.Printf("Already up to date: %s.\n", strings.Join(same, ", "))
	}
}

// startApps starts (or restarts) ids, all of one project. One that lives
// in another container's network (network_mode: service:gluetun) can't
// start once that container has been made anew, by an update say: Docker
// still looks for the old one ("joining network namespace of container:
// No such container"). Those are made again instead, onto the one there
// now; their data is in folders on disk, so nothing is lost.
func (h *homelab) startApps(ctx context.Context, client *docker.Client, p docker.Project, profiles []string, action string, ids []string) error {
	lost := map[string]bool{}
	if cs, err := client.Containers(ctx); err == nil {
		lost = lostNetwork(cs, p.Name)
	}
	// Restart applies settings changed since an app started (an edit to
	// .env, an upgrade): a plain restart keeps the container as it was made,
	// so "its settings changed" outlived it (the owner's AdGuard Home, Dec 1).
	changed := map[string]bool{}
	if action == "restart" {
		changed = h.changedIn(ctx, client, p, ids)
	}
	var plain, remake, apply []string
	for _, id := range ids {
		switch {
		case lost[id]:
			remake = append(remake, id)
		case changed[id]:
			apply = append(apply, id)
		default:
			plain = append(plain, id)
		}
	}
	if len(apply) > 0 {
		h.ui.Info("%s: its settings changed since it started, so it is made again with them", strings.Join(apply, ", "))
		if err := client.Compose(ctx, p, profiles, append([]string{"up", "--detach", "--no-deps"}, apply...)...); err != nil {
			return err
		}
	}
	if len(remake) > 0 {
		h.ui.Info("%s shared a network with a container that has since been replaced; making it again", strings.Join(remake, ", "))
		if err := client.Compose(ctx, p, profiles, append([]string{"up", "--detach", "--force-recreate"}, remake...)...); err != nil {
			return err
		}
	}
	if len(plain) > 0 {
		return client.Compose(ctx, p, profiles, append([]string{action}, plain...)...)
	}
	return nil
}

// changedIn is which of ids, in project p, run a container made from other
// settings than p's compose file and .env give now: only p is asked, so a
// restart doesn't read every project's settings (api.Changed does, for
// Status).
func (h *homelab) changedIn(ctx context.Context, client *docker.Client, p docker.Project, ids []string) map[string]bool {
	changed := map[string]bool{}
	cs, err := client.Containers(ctx)
	if err != nil {
		return changed
	}
	want, err := client.ConfigHashes(ctx, p)
	if err != nil {
		return changed
	}
	for _, c := range cs {
		if c.Project() != p.Name {
			continue
		}
		svc := c.Service()
		made := c.Labels[docker.ConfigHashLabel]
		if made != "" && want[svc] != "" && want[svc] != made && slices.Contains(ids, svc) {
			changed[svc] = true
		}
	}
	return changed
}

// lostNetwork is the services of project whose container joined another
// container's network ("container:<id>") that is no longer there.
func lostNetwork(cs []docker.Container, project string) map[string]bool {
	lost := map[string]bool{}
	for _, c := range cs {
		target, ok := strings.CutPrefix(c.NetworkMode, "container:")
		if !ok || target == "" || c.Project() != project {
			continue
		}
		found := false
		for _, o := range cs {
			// Docker may name it by its full id, a short one, or its name.
			if strings.HasPrefix(o.ID, target) || strings.HasPrefix(target, o.ID) || o.Name == target || o.Name == "/"+target {
				found = true
				break
			}
		}
		if !found {
			lost[c.Service()] = true
		}
	}
	return lost
}
