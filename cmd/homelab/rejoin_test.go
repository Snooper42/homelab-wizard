package main

import (
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

const mediaProject = "homelab_media_automation"

// behindVPN is Gluetun just started again, and the apps in its network:
// Prowlarr in one that is gone, qBittorrent from before it restarted, slskd
// stopped on purpose, and SABnzbd as it should be.
func behindVPN(health string) []docker.FakeContainer {
	early, now, late := time.Now().Add(-time.Hour), time.Now().Add(-time.Minute), time.Now()
	return []docker.FakeContainer{
		{Name: mediaProject + "-gluetun-1", Image: "qmcgaw/gluetun:latest", ImageID: "sha256:a", Running: true, Health: health, Project: mediaProject, Service: "gluetun", StartedAt: now},
		{Name: mediaProject + "-prowlarr-1", Image: "x", ImageID: "sha256:b", Running: true, Project: mediaProject, Service: "prowlarr", NetworkMode: "container:cd2425abc947", StartedAt: early},
		{Name: mediaProject + "-qbittorrent-1", Image: "x", ImageID: "sha256:c", Running: true, Project: mediaProject, Service: "qbittorrent", NetworkMode: "container:id0", StartedAt: early},
		{Name: mediaProject + "-slskd-1", Image: "x", ImageID: "sha256:d", Running: true, Project: mediaProject, Service: "slskd", NetworkMode: "container:cd2425abc947", StartedAt: early},
		{Name: mediaProject + "-sabnzbd-1", Image: "x", ImageID: "sha256:e", Running: true, Project: mediaProject, Service: "sabnzbd", NetworkMode: "container:id0", StartedAt: late},
	}
}

func rejoined(t *testing.T, log string) (remade, restarted string) {
	t.Helper()
	for _, line := range strings.Split(log, "\n") {
		if _, ids, ok := strings.Cut(line, " up --detach --force-recreate "); ok {
			remade = ids
		}
		if _, ids, ok := strings.Cut(line, " restart "); ok && !strings.Contains(ids, "gluetun") {
			restarted = ids
		}
	}
	return remade, restarted
}

// The owner's Mac, Dec 27: Gluetun was updated on its own, and Prowlarr,
// qBittorrent and slskd stopped answering. Whatever starts it again brings
// back the ones in its network.
func TestRestartingTheVPNBringsItsAppsBack(t *testing.T) {
	calls := clitest.FakeDocker(t, behindVPN("starting"))
	root, _ := clitest.RepoCopy(t, "TUNNEL_TOKEN=")
	if err := stopped.Update(stopped.Path(root), func(r stopped.Record) bool {
		r["slskd"] = stopped.Stop{Since: time.Now()}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "restart", "gluetun")
	remade, restarted := rejoined(t, clitest.ReadCalls(t, calls))
	if code != 0 || restarted != "qbittorrent" || remade != "prowlarr" || !strings.Contains(out, "qBittorrent: back online through Gluetun") {
		t.Fatalf("exit %d, made again %q, restarted %q:\n%s", code, remade, restarted, out)
	}
}

// The schedule sees to it too, whatever restarted the VPN: on the first look,
// and never with a plain restart of one whose network is gone.
func TestWatchdogBringsBackAppsBehindTheVPN(t *testing.T) {
	calls := clitest.FakeDocker(t, behindVPN("healthy"))
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	homelabCmd(t, root, "", "watchdog")
	remade, restarted := rejoined(t, clitest.ReadCalls(t, calls))
	if restarted != "qbittorrent" || remade != "prowlarr slskd" && remade != "slskd prowlarr" {
		t.Errorf("made again %q, restarted %q", remade, restarted)
	}

	// With the VPN down there is nothing to join: they are left as they are (SABnzbd,
	// in its network, may be restarted for not answering, as any app is).
	calls = clitest.FakeDocker(t, behindVPN("unhealthy"))
	root, _ = clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	homelabCmd(t, root, "", "watchdog")
	homelabCmd(t, root, "", "watchdog")
	if remade, restarted := rejoined(t, clitest.ReadCalls(t, calls)); remade != "" || restarted != "" && restarted != "sabnzbd" {
		t.Errorf("the VPN is down: made again %q, restarted %q", remade, restarted)
	}
}
