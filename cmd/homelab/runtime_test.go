package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/host"
)

// After a sign-in the runtime is often not up yet: the startup asks it to
// start once (OrbStack's or Docker Desktop's app, the user's Docker
// service), on every system, then carries on.
func TestStartupAsksTheRuntimeToStart(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	down := filepath.Join(os.Getenv(clitest.FakeBinDir), "down")
	if err := os.WriteFile(down, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	asked := 0
	saved := appscmd.AskRuntime
	appscmd.AskRuntime = func(host.Profile) (bool, error) { asked++; return true, os.Remove(down) }
	t.Cleanup(func() { appscmd.AskRuntime = saved })
	out, code := homelabCmd(t, root, "", "up", "--apply", "--wait-media", "1s")
	if code != 0 || asked != 1 {
		t.Fatalf("asked %d time(s), exit %d:\n%s", asked, code, out)
	}
}
