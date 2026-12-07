package main

import (
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/carecmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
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
