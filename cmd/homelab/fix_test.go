package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/carecmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/host"
)

func TestFixRestartsThenRecreatesAnUnwellApp(t *testing.T) {
	carecmd.FixWait = 0
	t.Cleanup(func() { carecmd.FixWait = 90 * time.Second })
	var ctrs []docker.FakeContainer
	for _, id := range []string{"nginx-proxy-manager", "adguard-home", "crowdsec", "vaultwarden", "uptime-kuma", "ntfy", "duplicati", "navidrome", "feishin", "audiobookshelf", "calibre-web", "komga"} {
		a, _ := clitest.CatalogOf(t).Get(id)
		ctrs = append(ctrs, docker.FakeContainer{Name: a.Project() + "-" + id + "-1", Image: "x", Running: true, Health: "healthy", Project: a.Project(), Service: id})
	}
	ctrs[7].Health = "unhealthy" // navidrome
	calls := clitest.FakeDocker(t, ctrs)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, code := homelabCmd(t, root, "", "fix", "--apply")
	log := clitest.ReadCalls(t, calls)
	// Navidrome stays unwell, so the fix did not work: it says so and fails.
	if code != 1 || !strings.Contains(out, "restart the apps that are unwell") || !strings.Contains(out, "Navidrome") || !strings.Contains(out, "1 of the fixes did not work") || strings.Contains(out, "✓ done") {
		t.Fatalf("fix exit %d:\n%s", code, out)
	}
	if !strings.Contains(log, "restart navidrome") || !strings.Contains(log, "up --detach --force-recreate --no-deps navidrome") {
		t.Errorf("want a restart, then a recreate:\n%s", log)
	}
	if !strings.Contains(log, "up --detach --no-recreate") {
		t.Errorf("the baseline apps that are down should be started:\n%s", log)
	}
	if !strings.Contains(out, "still unwell: Navidrome") {
		t.Errorf("an app that stays unwell should be named:\n%s", out)
	}
	// The fake bouncer last pulled in 2020; each of its entries goes.
	if !strings.Contains(out, "reconnect the proxy to CrowdSec") || !strings.Contains(log, "cscli bouncers delete nginx_proxy_manager nginx_proxy_manager@172.18.0.9") || !strings.Contains(log, "restart nginx-proxy-manager") {
		t.Errorf("a stale bouncer should be reconnected:\n%s\n%s", out, log)
	}
}

// Fix offers to remove unused images only when the disk that holds them is
// low: a media drive getting full gains nothing from it (the owner, Dec 21).
func TestFixOffersSpaceForTheImagesDiskOnly(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "MEDIA_ROOT=/Volumes/Media")
	t.Cleanup(func() { cli.CheckDisks = diskspace.Check })
	for name, c := range map[string]struct {
		images, media uint64
		offered       bool
	}{
		"the media drive low":     {235e9, 6e9, false},
		"the images' disk is low": {6e9, 900e9, true},
	} {
		cli.CheckDisks = func(locs []diskspace.Location) (vols []diskspace.Volume) {
			for _, l := range locs {
				free := c.images
				if strings.HasPrefix(l.Path, "/Volumes/Media") {
					free = c.media
				}
				vols = append(vols, diskspace.Volume{Names: []string{l.Name}, Path: l.Path, Free: free, Total: 994e9})
			}
			return vols
		}
		out, code := homelabCmd(t, root, "", "fix", "--json")
		if code != 0 || strings.Contains(out, `"space"`) != c.offered {
			t.Errorf("%s: offered %v, want %v (exit %d):\n%s", name, !c.offered, c.offered, code, out)
		}
	}
}

// With Docker off, Fix it starts it, then goes on to what is wrong inside; one that doesn't start is said, with
// nothing tried on the apps.
func TestFixStartsDockerFirst(t *testing.T) {
	saved, wait := carecmd.StartRuntime, carecmd.FixWait
	t.Cleanup(func() { carecmd.StartRuntime, carecmd.FixWait = saved, wait })
	carecmd.FixWait = 50 * time.Millisecond
	calls := clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	down := filepath.Join(os.Getenv(clitest.FakeBinDir), "down")
	for _, c := range []struct {
		name  string
		start func(host.Profile) error
		want  string
	}{
		{"it can't be started", func(host.Profile) error { return errors.New("no app of that name") }, "no app of that name"},
		{"it never answers", func(host.Profile) error { return nil }, "did not start within"},
	} {
		if err := os.WriteFile(down, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		carecmd.StartRuntime = c.start
		out, code := homelabCmd(t, root, "", "fix", "--apply")
		if code == 0 || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d:\n%s", c.name, code, out)
		}
		if log := clitest.ReadCalls(t, calls); strings.Contains(log, " up ") {
			t.Errorf("%s: apps were started without Docker:\n%s", c.name, log)
		}
	}
	carecmd.StartRuntime = func(host.Profile) error { return os.Remove(down) }
	out, _ := homelabCmd(t, root, "", "fix", "--apply")
	if !strings.Contains(out, "is running") || !strings.Contains(clitest.ReadCalls(t, calls), "up --detach --no-recreate") {
		t.Errorf("with Docker started, the apps that are down should follow:\n%s", out)
	}
}

// Freeing space removes unused images and build leftovers, never a volume (an app's data); one that fails is said,
// and the other still runs.
func TestFixFreesSpace(t *testing.T) {
	saved, wait := cli.CheckDisks, carecmd.FixWait
	t.Cleanup(func() { cli.CheckDisks, carecmd.FixWait = saved, wait })
	carecmd.FixWait = 0
	cli.CheckDisks = func(locs []diskspace.Location) (vols []diskspace.Volume) {
		for _, l := range locs {
			vols = append(vols, diskspace.Volume{Names: []string{l.Name}, Path: l.Path, Free: 6e9, Total: 994e9})
		}
		return vols
	}
	calls := clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	t.Setenv("FAKE_FAILS", "image prune")
	out, code := homelabCmd(t, root, "", "fix", "--apply")
	log := clitest.ReadCalls(t, calls)
	if code == 0 || !strings.Contains(out, "docker image prune --force") || !strings.Contains(log, "builder prune --force") {
		t.Errorf("exit %d:\n%s\n%s", code, out, log)
	}
	if strings.Contains(log, "volume prune") || strings.Contains(log, "--volumes") || strings.Contains(log, "prune --all") {
		t.Errorf("more than unused images was removed:\n%s", log)
	}
}
