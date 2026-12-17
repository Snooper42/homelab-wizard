package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// An app the battery saver paused reads "paused on battery" in homelab
// status, not as plainly stopped (over SSH on Dec 17 the owner took the
// download apps for broken). One stopped for another reason doesn't, and
// --json keeps its state as it was.
func TestStatusSaysPausedOnBattery(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-qbittorrent-1", Image: "lscr.io/linuxserver/qbittorrent:latest", Project: "homelab_media_automation", Service: "qbittorrent"},
		{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Project: "homelab_media_automation", Service: "radarr"},
	})
	root, _ := clitest.RepoCopy(t)
	os.MkdirAll(filepath.Join(root, "data"), 0o755)
	if err := os.WriteFile(filepath.Join(root, "data", "battery.json"), []byte(`{"paused":["qbittorrent"],"since":"2026-12-17T08:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "status")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	row := func(app string) string {
		for _, l := range strings.Split(out, "\n") {
			if f := strings.Fields(l); len(f) > 0 && f[0] == app {
				return l
			}
		}
		t.Fatalf("no row for %s:\n%s", app, out)
		return ""
	}
	if q := row("qbittorrent"); !strings.Contains(q, "stopped") || !strings.Contains(q, "paused on battery") {
		t.Errorf("qBittorrent, paused by the saver: %q", q)
	}
	if r := row("radarr"); !strings.Contains(r, "stopped") || strings.Contains(r, "paused on battery") {
		t.Errorf("Radarr, stopped but not by the saver: %q", r)
	}
	js, _ := homelabCmd(t, root, "", "--json", "status")
	if strings.Contains(js, "paused on battery") || !strings.Contains(js, `"state":"stopped"`) {
		t.Errorf("--json changed:\n%s", js)
	}
}
