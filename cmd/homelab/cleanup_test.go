package main

import (
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func TestCleanupRemovesOnlyReplacedContainers(t *testing.T) {
	calls := fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		{Name: "vaultwarden", Image: "vaultwarden/server:latest"},
		{Name: "kavita", Image: "jvmilazz0/kavita:latest"}, // not moved yet: kept
	})
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "", "cleanup", "--apply")
	if code != 0 || !strings.Contains(out, "remove container vaultwarden") || strings.Contains(out, "container kavita") {
		t.Fatalf("cleanup exit %d:\n%s", code, out)
	}
	log := readCalls(t, calls)
	if !strings.Contains(log, "rm vaultwarden\n") || strings.Contains(log, "kavita") {
		t.Fatalf("docker calls:\n%s", log)
	}
}
