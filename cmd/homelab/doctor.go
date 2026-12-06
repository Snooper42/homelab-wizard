package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/docs"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/host"
)

// airPlayPorts are ports macOS's AirPlay Receiver holds.
func airPlayPorts(hp host.Profile) []int {
	if hp.OS == "darwin" {
		return []int{5000, 7000}
	}
	return nil
}

func (h *homelab) doctor(ctx context.Context, args []string) error {
	if slices.Contains(args, "--live") {
		return h.verifyLive(ctx, slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--live" }))
	}
	home, _ := os.UserHomeDir()
	d := &doctorRun{h: h, u: h.UI, hp: h.Host, home: home}
	d.machine()
	d.runtime(ctx)
	d.apps(ctx)
	d.network(ctx)
	d.settings()
	d.disks()
	d.drives(ctx)
	d.jobs(ctx)
	if d.hp.OS == "darwin" {
		h.afterRestart(ctx, macCommand)
	}
	d.upgrades(ctx)
	if d.problems > 0 {
		return fmt.Errorf("%d problem(s) found", d.problems)
	}
	d.u.Printf("\n  %s\n", d.u.Green("No blocking problems."))
	return nil
}

func (h *homelab) docsGenerator() (docs.Generator, error) {
	ex, err := envfile.Load(filepath.Join(h.Root, ".env.example"))
	if err != nil {
		return docs.Generator{}, err
	}
	return docs.Generator{Catalog: h.Catalog, Env: ex.Map(), Version: h.RepoVersion()}, nil
}

// docs refreshes the generated facts in docs/ and services/ and creates a
// note for any app that has none yet.
func (h *homelab) docs(_ context.Context, args []string) error {
	fs := cli.NewFlags("docs")
	check := fs.Bool("check", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	g, err := h.docsGenerator()
	if err != nil {
		return err
	}
	changed, issues, err := g.Sync(!*check)
	if err != nil {
		return err
	}
	for _, c := range changed {
		h.UI.OK("updated %s", c)
	}
	for _, i := range issues {
		h.UI.Fail("%s: %s", i.Path, i.Message)
	}
	if len(issues) > 0 {
		return fmt.Errorf("%d doc problem(s)", len(issues))
	}
	if len(changed) == 0 {
		h.UI.OK("docs are up to date")
	}
	return nil
}

// validate checks compose metadata and the knowledge base (CI runs this).
func (h *homelab) validate(_ context.Context, _ []string) error {
	issues := h.Catalog.Validate(h.declaredVars())
	errs, warnings := 0, 0
	for _, i := range issues {
		if i.Error {
			errs++
			h.UI.Fail("%s", i.Message)
		} else {
			warnings++
			h.UI.Warn("%s", i.Message)
		}
	}
	version := h.RepoVersion()
	if version == "" {
		errs++
		h.UI.Fail("VERSION is missing")
	}
	g, err := h.docsGenerator()
	if err != nil {
		return err
	}
	_, docIssues, err := g.Sync(false)
	if err != nil {
		return err
	}
	docIssues = append(docIssues, docs.CheckVersions(h.Root, version, "docs", "services")...)
	docIssues = append(docIssues, docs.CheckLinks(h.Root, "README.md", "CHANGELOG.md", "CONTRIBUTING.md", "app/README.md", "docs", "services")...)
	docIssues = append(docIssues, docs.CheckConflicts(h.Root, "README.md", "CHANGELOG.md", "CONTRIBUTING.md", "app/README.md", "docs", "services", "compose", "stacks", "compose.yaml", ".env.example", ".github")...)
	for _, i := range docIssues {
		errs++
		h.UI.Fail("%s: %s", i.Path, i.Message)
	}
	if errs > 0 {
		return fmt.Errorf("%d error(s)", errs)
	}
	h.UI.OK("%d apps in %d Compose projects, docs at %s (%d warning(s))", len(h.Catalog.Apps), len(h.Catalog.Files), version, warnings)
	return nil
}

func (h *homelab) declaredVars() map[string]bool {
	ex, err := envfile.Load(filepath.Join(h.Root, ".env.example"))
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, k := range ex.Keys() {
		out[k] = true
	}
	return out
}

func versionAtLeast(v string, major, minor int) bool {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return false
	}
	ma, _ := strconv.Atoi(parts[0])
	mi, _ := strconv.Atoi(strings.TrimRightFunc(parts[1], func(r rune) bool { return r < '0' || r > '9' }))
	return ma > major || ma == major && mi >= minor
}

func (h *homelab) menu(ctx context.Context) error {
	u := h.UI
	items := []struct {
		label string
		run   func() error
	}{
		{"Start everything (homelab up)", func() error { return h.up(ctx, nil) }},
		{"Status and addresses", func() error { return h.status(ctx, nil) }},
		{"Add an optional app", func() error { return h.install(ctx, nil) }},
		{"Set up the domain (proxy, DNS, tunnel)", func() error { return h.domainCmd().DomainSetup(ctx, nil) }},
		{"Back up now", func() error { return h.backup(ctx, nil) }},
		{"Run the watchdog", func() error { return h.watchdog(ctx, nil) }},
		{"Scheduled jobs", func() error { return h.schedule(ctx, []string{"status"}) }},
		{"Check " + h.Host.Machine + " (doctor)", func() error { return h.doctor(ctx, nil) }},
	}
	for {
		u.Printf("\n%s  %s\n\n", u.Bold("Homelab "+h.RepoVersion()), u.Dim(h.Root))
		for i, it := range items {
			u.Printf("  %s  %s\n", u.Cyan(strconv.Itoa(i+1)), it.label)
		}
		u.Printf("  %s  Quit\n", u.Cyan("0"))
		choice, err := u.Ask("\nChoose:")
		if err != nil || choice == "0" || strings.EqualFold(choice, "q") {
			return nil
		}
		n, err := strconv.Atoi(choice)
		if err != nil || n < 1 || n > len(items) {
			u.Fail("pick a number from the list")
			continue
		}
		if err := items[n-1].run(); err != nil && err != cli.ErrCancelled {
			u.Fail("%v", err)
		}
		if _, err := u.Ask(u.Dim("\nPress Return to continue")); err != nil {
			return nil
		}
	}
}

// containerMemory adds up the memory the running containers use, in bytes.
func containerMemory(ctx context.Context, client *docker.Client) (float64, error) {
	out, err := client.Runner.Output(ctx, client.Bin, "stats", "--no-stream", "--format", "{{.MemUsage}}")
	if err != nil {
		return 0, err
	}
	total := 0.0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		used, _, _ := strings.Cut(line, "/")
		total += parseSize(used)
	}
	return total, nil
}

// parseSize reads docker's sizes: "512KiB", "1.5GiB", "300MB".
func parseSize(s string) float64 {
	s = strings.TrimSpace(s)
	units := []struct {
		suffix string
		mult   float64
	}{{"KiB", 1 << 10}, {"MiB", 1 << 20}, {"GiB", 1 << 30}, {"TiB", 1 << 40}, {"kB", 1e3}, {"MB", 1e6}, {"GB", 1e9}, {"TB", 1e12}, {"B", 1}}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			v, err := strconv.ParseFloat(strings.TrimSuffix(s, u.suffix), 64)
			if err != nil {
				return 0
			}
			return v * u.mult
		}
	}
	return 0
}

// crowdsecBouncer asks CrowdSec whether the proxy's bouncer pulls its ban
// decisions. checked is false unless CrowdSec and the proxy both run.
func crowdsecBouncer(ctx context.Context, client *docker.Client, report *detect.Report, now time.Time) (checked, ok bool, msg string) {
	ctr, running := cli.RunningContainer(report, crowdsec.App)
	if _, proxy := cli.RunningContainer(report, crowdsec.Proxy); !running || !proxy {
		return false, false, ""
	}
	out, err := client.Exec(ctx, ctr.Name, crowdsec.ListCommand...)
	if err != nil && len(out) == 0 {
		return true, false, fmt.Sprintf("could not ask CrowdSec for its bouncers: %v", err)
	}
	ok, msg = crowdsec.Verdict(out, now)
	return true, ok, msg
}

// tsVerdict is how doctor shows Tailscale's state: fine, a note, or a
// warning.
type tsVerdict int

const (
	tsBad tsVerdict = iota
	tsGood
	tsNote
)

// tailscaleVerdict reads `tailscale status --json`: whether the node is
// logged in, and whether the tailnet approved the home-network route it
// advertises (approved routes show up as the node's primary routes).
// routes is TAILSCALE_ROUTES as .env (over .env.example) has it: empty
// means the container offers no route (compose/network.yaml), which is
// fine. With the apps' names on this machine's own Tailscale
// (namesOnTailnet), an unapproved route is not needed, so it is a note
// saying how to stop offering it, not a warning.
func tailscaleVerdict(status []byte, routes string, namesOnTailnet bool) (tsVerdict, string) {
	var st struct {
		BackendState string
		Self         struct{ PrimaryRoutes []string }
	}
	if err := json.Unmarshal(status, &st); err != nil {
		return tsBad, "Tailscale's status could not be read"
	}
	if st.BackendState != "Running" {
		return tsBad, fmt.Sprintf("Tailscale is %s, not connected: homelab tailnet login opens its sign-in page", strings.ToLower(st.BackendState))
	}
	var want, missing []string
	for _, r := range cli.SplitList(routes) {
		if r = strings.TrimSpace(r); r != "" {
			want = append(want, r)
			if !slices.Contains(st.Self.PrimaryRoutes, r) {
				missing = append(missing, r)
			}
		}
	}
	switch {
	case len(want) == 0:
		return tsGood, "Tailscale is connected, and offers no home-network route (TAILSCALE_ROUTES is empty)"
	case len(missing) > 0 && namesOnTailnet:
		return tsNote, fmt.Sprintf("Tailscale is connected. The route %s isn't approved, and isn't needed: the apps' names go through this machine's own Tailscale. To stop offering it, set TAILSCALE_ROUTES= (empty) in .env, then ./homelab restart tailscale", strings.Join(missing, ", "))
	case len(missing) > 0:
		return tsBad, fmt.Sprintf("Tailscale is connected, but the route %s is not approved yet: Tailscale admin console › Machines › homelab › Edit route settings", strings.Join(missing, ", "))
	}
	return tsGood, "Tailscale is connected and the home-network route " + strings.Join(want, ", ") + " is approved"
}

// selinuxEnforcing reports whether SELinux is on and enforcing. Tests
// replace it.
var selinuxEnforcing = func() bool {
	b, err := os.ReadFile("/sys/fs/selinux/enforce")
	return err == nil && strings.TrimSpace(string(b)) == "1"
}

// exampleValue is key's value in .env.example: what a setting is before anyone changed it.
func exampleValue(root, key string) string {
	env, err := envfile.Load(filepath.Join(root, ".env.example"))
	if err != nil {
		return ""
	}
	v, _ := env.Get(key)
	return v
}
