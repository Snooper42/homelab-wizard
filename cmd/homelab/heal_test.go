package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/started"
)

func TestWatchdogRestartsAHungApp(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "unhealthy", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	restarts := func() int { return strings.Count(clitest.ReadCalls(t, calls), "restart vaultwarden") }

	homelabCmd(t, root, "", "watchdog")
	if n := restarts(); n != 0 {
		t.Fatalf("restarted after one failing check (%d)", n)
	}
	out, _ := homelabCmd(t, root, "", "watchdog")
	if n := restarts(); n != 1 || !strings.Contains(out, "restarted Vaultwarden (container unhealthy), unwell on two checks in a row") {
		t.Fatalf("not restarted once on the second failing check (%d):\n%s", n, out)
	}
	// Status's "up 9 minutes" says the watchdog restarted it.
	if s := started.Load(started.Path(root))["vaultwarden"]; s.Why != started.Watchdog {
		t.Fatalf("kept why it started: %+v", s)
	}
	homelabCmd(t, root, "", "watchdog")
	if n := restarts(); n != 1 {
		t.Errorf("restarted again within 6 hours (%d)", n)
	}
}

func TestWatchdogLeavesACrashLoop(t *testing.T) {
	// Docker restarts it already; another restart does not help.
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Status: "restarting", Health: "starting", Project: "homelab_security", Service: "ntfy"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	homelabCmd(t, root, "", "watchdog")
	homelabCmd(t, root, "", "watchdog")
	if strings.Contains(clitest.ReadCalls(t, calls), "restart ntfy") {
		t.Error("restarted an app in a crash loop")
	}
}

func TestWatchdogHealsOnlyWhenAllowed(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "unhealthy", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "AUTO_HEAL=false")
	homelabCmd(t, root, "", "watchdog")
	homelabCmd(t, root, "", "watchdog")
	if strings.Contains(clitest.ReadCalls(t, calls), "restart vaultwarden") {
		t.Error("restarted with AUTO_HEAL=false")
	}
}

func TestWatchdogMakesAGoneAppAgain(t *testing.T) {
	vaultwarden := docker.FakeContainer{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden"}
	clitest.FakeDocker(t, []docker.FakeContainer{vaultwarden})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	homelabCmd(t, root, "", "watchdog") // it runs, and the watchdog sees it

	calls := clitest.FakeDocker(t, nil) // then its container is removed
	homelabCmd(t, root, "", "watchdog")
	if strings.Contains(clitest.ReadCalls(t, calls), "up --detach --no-deps vaultwarden") {
		t.Fatal("made again after one failing check")
	}
	out, _ := homelabCmd(t, root, "", "watchdog")
	log := clitest.ReadCalls(t, calls)
	if !strings.Contains(log, "up --detach --no-deps vaultwarden") || !strings.Contains(out, "its container was gone") {
		t.Fatalf("not made again on the second failing check:\n%s\n%s", out, log)
	}
	if strings.Contains(log, "up --detach --no-deps ntfy") {
		t.Errorf("made an app the watchdog never saw running:\n%s", log)
	}
}

func TestFixRecreatesAppsWithChangedSettings(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "ntfy", ConfigHash: "old"},
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden", ConfigHash: "same"},
	})
	t.Setenv("FAKE_CONFIG_HASHES", "ntfy new\\nvaultwarden same\\n")
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, _ := homelabCmd(t, root, "", "status")
	if !strings.Contains(out, "settings changed") || !strings.Contains(out, "1 app(s) still run the settings they started with") {
		t.Errorf("status:\n%s", out)
	}
	out, _ = homelabCmd(t, root, "", "fix", "--apply")
	if !strings.Contains(out, "recreate the apps whose settings changed since they started, so they use them: ntfy") {
		t.Errorf("fix plan:\n%s", out)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "up --detach --no-deps ntfy") || strings.Contains(log, "--no-deps vaultwarden") {
		t.Errorf("recreated:\n%s", log)
	}
}

// Restart applies settings that changed since an app started: a plain
// restart kept the container as it was made, so "its settings changed"
// outlived it (the owner's AdGuard Home, Dec 1). An app whose settings
// didn't change is restarted as before.
func TestRestartAppliesChangedSettings(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "ntfy", ConfigHash: "old"},
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden", ConfigHash: "same"},
	})
	t.Setenv("FAKE_CONFIG_HASHES", "ntfy new\\nvaultwarden same\\n")
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, code := homelabCmd(t, root, "", "restart", "ntfy")
	log := clitest.ReadCalls(t, calls)
	if code != 0 || !strings.Contains(log, "up --detach --no-deps ntfy") || strings.Contains(log, " restart ntfy") || !strings.Contains(out, "made again with them") {
		t.Fatalf("changed (exit %d):\n%s\n%s", code, out, log)
	}
	out, code = homelabCmd(t, root, "", "restart", "vaultwarden")
	log = clitest.ReadCalls(t, calls)
	if code != 0 || !strings.Contains(log, "restart vaultwarden") || strings.Contains(log, "--no-deps vaultwarden") {
		t.Fatalf("unchanged (exit %d):\n%s\n%s", code, out, log)
	}
}

func TestStatusTiming(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, code := homelabCmd(t, root, "", "status", "--timing")
	for _, want := range []string{"reaching the runtime", "reading through the docker command", "the containers (list and inspect, 1)", "asking the apps' pages", "docker compose config", "(stats)", " ms"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("missing %q (exit %d):\n%s", want, code, out)
		}
	}
}

// Every app a new household installs is optional (HOMELAB_BASELINE=small):
// one the watchdog saw running is made again when its container goes,
// found by the nightly run; one taken out with homelab remove is not.
func TestWatchdogMakesAGoneOptionalAppAgain(t *testing.T) {
	wallos := docker.FakeContainer{Name: "homelab_finance-wallos-1", Image: "bellamy/wallos:latest", Running: true, Health: "healthy", Project: "homelab_finance", Service: "wallos"}
	clitest.FakeDocker(t, []docker.FakeContainer{wallos})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	homelabCmd(t, root, "", "watchdog") // it runs, and the watchdog sees it

	calls := clitest.FakeDocker(t, nil) // then its container is removed
	homelabCmd(t, root, "", "watchdog")
	out, _ := homelabCmd(t, root, "", "watchdog")
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "up --detach --no-deps wallos") || !strings.Contains(out, "Wallos (its container was gone") {
		t.Fatalf("not made again on the second failing check:\n%s\n%s", out, log)
	}

	clitest.FakeDocker(t, []docker.FakeContainer{wallos})
	homelabCmd(t, root, "", "watchdog")
	if out, code := homelabCmd(t, root, "", "remove", "wallos", "--apply"); code != 0 {
		t.Fatalf("remove exit %d:\n%s", code, out)
	}
	calls = clitest.FakeDocker(t, nil)
	homelabCmd(t, root, "", "watchdog")
	out, _ = homelabCmd(t, root, "", "watchdog")
	if strings.Contains(clitest.ReadCalls(t, calls), "no-deps wallos") || strings.Contains(out, "wallos: not running") {
		t.Errorf("an app taken out with remove was brought back or missed:\n%s", out)
	}
}

// TestFixCopiesBeforeNewSettings: an app whose settings changed since it
// started has its database dumped before Fix it recreates it on them.
func TestFixCopiesBeforeNewSettings(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "karakeep", Image: "ghcr.io/karakeep-app/karakeep:release", Running: true, Health: "healthy", Project: "homelab_karakeep", Service: "karakeep", ConfigHash: "old"},
	})
	t.Setenv("FAKE_CONFIG_HASHES", "karakeep new\\n")
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, _ := homelabCmd(t, root, "", "fix", "--apply")
	log := clitest.ReadCalls(t, calls)
	dump, up := strings.Index(log, "--volumes-from karakeep homelab/sqlite"), strings.Index(log, "up --detach --no-deps karakeep")
	if dump < 0 || up < 0 || dump > up || !strings.Contains(out, "dumping karakeep first, before they start on their new settings") {
		t.Errorf("no dump before the recreate (dump at %d, recreate at %d):\n%s\n%s", dump, up, out, log)
	}
}

// homelab fix --json says what Fix it would do, one item per kind with its apps (the Fix it sheet's rows), and changes
// nothing even if --apply is not given: no compose call. Read again after a fix, an app fixed is no longer in it.
func TestFixJSONSaysThePlanAndChangesNothing(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "ntfy", ConfigHash: "old"},
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden", ConfigHash: "same"},
	})
	t.Setenv("FAKE_CONFIG_HASHES", "ntfy new\\nvaultwarden same\\n")
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, code := homelabCmd(t, root, "", "--json", "fix")
	plan := fixPlanOf(t, out)
	if code != 0 || !plan.Runtime {
		t.Fatalf("exit %d, runtime %v:\n%s", code, plan.Runtime, out)
	}
	var changed *api.FixItem
	for i := range plan.Items {
		if plan.Items[i].Kind == "changed" {
			changed = &plan.Items[i]
		}
	}
	if changed == nil || len(changed.Apps) != 1 || changed.Apps[0].ID != "ntfy" || changed.Apps[0].Name == "" {
		t.Fatalf("changed: %+v\n%s", plan.Items, out)
	}
	// Vaultwarden's settings didn't change (the fake serves no page, so it may read as unwell: not this test's).
	for _, a := range changed.Apps {
		if a.ID == "vaultwarden" {
			t.Errorf("vaultwarden, unchanged, among the changed")
		}
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "compose") && (strings.Contains(log, " up ") || strings.Contains(log, " restart ")) {
		t.Errorf("--json changed something:\n%s", log)
	}

	// Its settings applied (the container made again on them), it's no longer in the plan.
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "ntfy", ConfigHash: "new"},
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden", ConfigHash: "same"},
	})
	out, _ = homelabCmd(t, root, "", "--json", "fix")
	for _, it := range fixPlanOf(t, out).Items {
		if it.Kind == "changed" {
			t.Errorf("still changed after it was made again: %+v", it)
		}
	}
}

func fixPlanOf(t *testing.T, out string) api.FixPlan {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		var l struct {
			Type string      `json:"type"`
			Data api.FixPlan `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "fix" {
			return l.Data
		}
	}
	t.Fatalf("no fix line:\n%s", out)
	return api.FixPlan{}
}
