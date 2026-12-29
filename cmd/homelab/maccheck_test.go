package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/homelabcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/maccheck"
)

// files is every file under root with what it holds.
func files(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		out[p] = string(b)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// homelab mac-check answers every item in a line, changes no file, asks Docker for nothing that changes anything, and
// says none of what .env holds.
func TestMacCheckOnlyReads(t *testing.T) {
	was := homelabcmd.MemoryWait
	homelabcmd.MemoryWait = 0
	t.Cleanup(func() { homelabcmd.MemoryWait = was })
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=zebra-private.example", "DUPLICATI_PASSWORD=zebra-secret", "LAN_BIND_IP=127.0.0.1", "NPM_HTTPS_PORT=1")
	log := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media-automation-gluetun-1", Image: "qmcgaw/gluetun", Running: true, Project: "homelab_media-automation", Service: "gluetun"},
		{Name: "homelab_media-automation-slskd-1", Image: "slskd/slskd", Running: true, Project: "homelab_media-automation", Service: "slskd", NetworkMode: "container:id0"},
		{Name: "homelab_security-crowdsec-1", Image: "crowdsecurity/crowdsec", Running: true, Project: "homelab_security", Service: "crowdsec"},
		{Name: "homelab_network-adguard-home-1", Image: "adguard/adguardhome", Running: true, Project: "homelab_network", Service: "adguard-home"},
		{Name: "homelab_backup-duplicati-1", Image: "duplicati/duplicati", Running: true, Project: "homelab_backup", Service: "duplicati"},
	})
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "links-check.json"), []byte(`{"checkedAt":"`+time.Now().Add(-2*time.Hour).Format(time.RFC3339)+`","playing":7,"gone":["/movies/zebra-private.strm"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	before := files(t, root)
	out, code := homelabCmd(t, root, "", "mac-check")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, c := range maccheck.Checks {
		if !regexp.MustCompile(`(?m)^ISSUE-` + c.Issue + `  (ok|no|can't tell) +\S`).MatchString(out) {
			t.Errorf("no line for ISSUE-%s", c.Issue)
		}
	}
	for _, want := range []string{"ISSUE-0058  ok ", "ISSUE-0313  ok          7 play", "ISSUE-0076  ok ", " can't tell\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "zebra") {
		t.Errorf("it says something of the household's:\n%s", out)
	}
	after := files(t, root)
	for p, b := range after {
		if was, there := before[p]; !there || was != b {
			t.Errorf("it changed %s", p)
		}
	}
	if len(after) < len(before) {
		t.Errorf("it removed files: %d, now %d", len(before), len(after))
	}
	for _, call := range strings.Split(strings.TrimSpace(clitest.ReadCalls(t, log)), "\n") {
		if !regexp.MustCompile(`^(ps|inspect|info|version|context|network ls|volume ls|exec \S+ (cscli \S+ list|ls -A /shared|wget -qO- https://ipinfo.io/ip))\b`).MatchString(call) {
			t.Errorf("not a call that only reads: %s", call)
		}
	}

	if out, code := homelabCmd(t, root, "", "mac-check", "sonarr"); code == 0 || !strings.Contains(out, "usage") {
		t.Errorf("an argument it doesn't take (exit %d):\n%s", code, out)
	}
}

// With Docker down it still answers every item, and passes none that Docker had to answer.
func TestMacCheckWithDockerDown(t *testing.T) {
	was := homelabcmd.MemoryWait
	homelabcmd.MemoryWait = 0
	t.Cleanup(func() { homelabcmd.MemoryWait = was })
	root, _ := clitest.RepoCopy(t)
	log := clitest.FakeDocker(t, nil)
	if err := os.WriteFile(filepath.Join(filepath.Dir(log), "down"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "mac-check")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if n := len(regexp.MustCompile(`(?m)^ISSUE-\d{4}  `).FindAllString(out, -1)); n != len(maccheck.Checks) {
		t.Errorf("%d lines, want %d:\n%s", n, len(maccheck.Checks), out)
	}
	for _, app := range []string{"0045", "0058", "0076"} {
		if regexp.MustCompile(`(?m)^ISSUE-` + app + `  ok`).MatchString(out) {
			t.Errorf("ISSUE-%s passed with Docker down:\n%s", app, out)
		}
	}
}

// What homelab knows of its apps reaches the checks: an app whose folder is empty while the drive has files here lost
// its drive, and a removed app's own database is left behind, the part between them gone.
func TestMacCheckAsksOfTheApps(t *testing.T) {
	was, has := homelabcmd.MemoryWait, jobscmd.HasFiles
	homelabcmd.MemoryWait, jobscmd.HasFiles = 0, func(string) bool { return true }
	t.Cleanup(func() { homelabcmd.MemoryWait, jobscmd.HasFiles = was, has })
	root, _ := clitest.RepoCopy(t)
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "removed.json"), []byte(`{"apps":["moneymatter-frontend"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	const music = "/Volumes/zebra-private/music"
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media-navidrome-1", Image: "x", Running: true, Project: "homelab_media", Service: "navidrome", Mounts: []docker.Mount{{Type: "bind", Source: music, Target: "/music"}}},
		{Name: "homelab_media-beets-1", Image: "x", Project: "homelab_media", Service: "beets", Mounts: []docker.Mount{{Type: "bind", Source: music, Target: "/music"}}},
		{Name: "theirs", Image: "x", Running: true, Project: "theirs", Service: "moneymatter-frontend", Mounts: []docker.Mount{{Type: "bind", Source: music, Target: "/music"}}},
		{Name: "homelab_budget_tracker-moneymatter-db-1", Image: "x", Running: true, Project: "homelab_budget_tracker", Service: "moneymatter-db"},
		{Name: "homelab_media-sonarr-1", Image: "x", Running: true, Project: "homelab_media", Service: "sonarr"},
	})
	out, code := homelabCmd(t, root, "", "mac-check")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, want := range []string{"ISSUE-0354  no          1 of 1 apps lost their drive", "ISSUE-0363  no          1 containers of a removed app are left"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "zebra") {
		t.Errorf("it says something of the household's:\n%s", out)
	}
}
