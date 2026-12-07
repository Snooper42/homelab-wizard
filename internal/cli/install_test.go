package cli_test

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// planFor builds the real install plan for ids on a fresh homelab (no .env
// yet), with every port free.
func planFor(t *testing.T, ids ...string) (*cli.Homelab, *bytes.Buffer, *install.Plan) {
	t.Helper()
	root := clitest.RepoDir()
	c := clitest.CatalogOf(t)
	var out bytes.Buffer
	h := &cli.Homelab{UI: &ui.UI{Out: &out}, Root: root, EnvFile: filepath.Join(t.TempDir(), ".env"), Catalog: c}
	sel, err := selector.Resolve(c, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := install.Build(install.Inputs{
		Catalog: c, EnvFile: h.EnvFile, EnvExample: filepath.Join(root, ".env.example"),
		Prober: clitest.FreePorts{}, Identity: domain.HostIdentity(), Home: t.TempDir(),
	}, sel)
	if err != nil {
		t.Fatal(err)
	}
	return h, &out, p
}

// A first install's plan: .env made from .env.example with its secrets,
// and an app that can't start yet skipped with why, the one waiting on it
// too; nothing starts, and no heading shows with nothing under it.
func TestShowPlanSkipsAndSetup(t *testing.T) {
	h, out, p := planFor(t, "qbittorrent")
	h.ShowPlan("Installing", p)
	got := out.String()
	for _, want := range []string{"Installing", "Skip (2)", "gluetun", "set PROTONVPN_WIREGUARD_PRIVATE_KEY in .env first", "qbittorrent", "waits for gluetun", "Setup", "create .env from .env.example", "secret(s) in .env"} {
		if !strings.Contains(got, want) {
			t.Errorf("plan lacks %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"Start (", "Port changes", "Warnings", "Problems"} {
		if strings.Contains(got, not) {
			t.Errorf("plan shows %q with nothing under it:\n%s", not, got)
		}
	}
}

// What starts, with why an app nobody asked for comes too; port changes,
// warnings and problems each under their own heading.
func TestShowPlanStartsChangesWarningsProblems(t *testing.T) {
	h, out, p := planFor(t, "uptime-kuma")
	if len(p.Start) != 1 {
		t.Fatalf("uptime-kuma's plan starts %d apps, want 1", len(p.Start))
	}
	p.Selection.RequiredBy[p.Start[0].ID] = "a-parent-app"
	p.Ports.Changes = append(p.Ports.Changes, ports.Change{Var: "KUMA_PORT", From: 3001, To: 3002, Reason: "3001 is taken"})
	p.Warnings = append(p.Warnings, "a warning to read")
	p.Problems = append(p.Problems, "a problem to fix")
	h.ShowPlan("Installing", p)
	got := out.String()
	for _, want := range []string{"Start (1)", "uptime-kuma", "needed by a-parent-app", "Port changes", "KUMA_PORT 3001 → 3002 (3001 is taken)", "Warnings", "a warning to read", "Problems", "a problem to fix"} {
		if !strings.Contains(got, want) {
			t.Errorf("plan lacks %q:\n%s", want, got)
		}
	}
}

// An app the catalog doesn't have stops InstallApps before it reads or
// starts anything.
func TestInstallAppsUnknownApp(t *testing.T) {
	h, _, _ := planFor(t, "qbittorrent")
	if err := h.InstallApps(context.Background(), nil, nil, []string{"no-such-app"}); err == nil {
		t.Fatal("InstallApps of an app not in the catalog: no error")
	}
}
