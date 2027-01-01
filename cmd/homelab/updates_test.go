package main

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The agent's nightly run: update --all --nightly updates without asking
// GitHub for each app's notes, and tells the phone what it did.
func TestNightlyUpdateAlerts(t *testing.T) {
	var shown []string
	saved := cli.DesktopNotify
	cli.DesktopNotify = func(_ context.Context, title, body string) error { shown = append(shown, title+": "+body); return nil }
	t.Cleanup(func() { cli.DesktopNotify = saved })
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "ntfy"},
	})
	root, _ := clitest.RepoCopy(t, "TUNNEL_TOKEN=")
	if out, code := homelabCmd(t, root, "", "update", "ntfy", "--nightly", "--apply"); code == 0 || !strings.Contains(out, "--nightly goes with --all") {
		t.Fatalf("--nightly without --all (exit %d):\n%s", code, out)
	}
	out, code := homelabCmd(t, root, "", "update", "--all", "--nightly", "--apply")
	if code != 0 {
		t.Fatalf("update --all --nightly (exit %d):\n%s", code, out)
	}
	if strings.Contains(out, "What is new") {
		t.Errorf("the nightly run asked for release notes:\n%s", out)
	}
	// The fake gives ntfy a new image: it was updated, and the alert says so.
	if len(shown) != 1 || !strings.Contains(shown[0], "apps updated tonight: Updated: ntfy.") {
		t.Fatalf("the night's alert: %q", shown)
	}
	shown = nil
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: clitest.CatalogOf(t)}}
	h.AppsCmd().NightlyAlert(context.Background(), nil, nil)
	h.AppsCmd().NightlyAlert(context.Background(), []string{"ntfy", "vikunja"}, nil)
	h.AppsCmd().NightlyAlert(context.Background(), []string{"ntfy"}, map[string]error{"immich-server": errors.New("database is damaged")})
	if len(shown) != 2 || !strings.Contains(shown[0], "apps updated tonight: Updated: ntfy, Vikunja.") ||
		!strings.Contains(shown[1], "1 app wasn't updated") || !strings.Contains(shown[1], "Updated: ntfy.") || !strings.Contains(shown[1], "\nImmich: its library's database is damaged.") {
		t.Errorf("alerts (a night with nothing new sends none): %q", shown)
	}
}
