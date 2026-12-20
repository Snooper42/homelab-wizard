package main

import (
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func TestCleanupRemovesOnlyReplacedContainers(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		{Name: "vaultwarden", Image: "vaultwarden/server:latest"},
		{Name: "kavita", Image: "jvmilazz0/kavita:latest"}, // not moved yet: kept
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "cleanup", "--apply")
	if code != 0 || !strings.Contains(out, "remove container vaultwarden") || strings.Contains(out, "container kavita") {
		t.Fatalf("cleanup exit %d:\n%s", code, out)
	}
	log := clitest.ReadCalls(t, calls)
	if !strings.Contains(log, "rm vaultwarden\n") || strings.Contains(log, "kavita") {
		t.Fatalf("docker calls:\n%s", log)
	}
}

// Home's sheet reads the plan: each old container with the app that replaced it, and nothing removed.
func TestCleanupPlanJSONRemovesNothing(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		{Name: "vaultwarden", Image: "vaultwarden/server:latest"},
		{Name: "kavita", Image: "jvmilazz0/kavita:latest"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "--json", "cleanup")
	want := `{"schema":1,"type":"cleanup-plan","data":{"containers":[{"name":"vaultwarden","image":"vaultwarden/server:latest","app":"vaultwarden","appName":"Vaultwarden"}]}}`
	if code != 0 || !strings.Contains(out, want) {
		t.Fatalf("cleanup --json exit %d:\n%s\nwant %s", code, out, want)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "rm ") {
		t.Fatalf("the plan removed something:\n%s", log)
	}
}

// Nothing left behind: an empty list, not null, so the sheet says Nothing to remove.
func TestCleanupPlanJSONEmpty(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "--json", "cleanup")
	if code != 0 || !strings.Contains(out, `"type":"cleanup-plan","data":{"containers":[]}`) {
		t.Fatalf("cleanup --json exit %d:\n%s", code, out)
	}
}
