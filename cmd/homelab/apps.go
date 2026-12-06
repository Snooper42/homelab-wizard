package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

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
