package main

import (
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func TestAdoptStopsTheOldContainerAndStartsTheApp(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "adopt", "vaultwarden")
	if code != 0 || !strings.Contains(out, "from container vaultwarden") || !strings.Contains(out, "Preview only") {
		t.Fatalf("preview exit %d:\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "stop") {
		t.Fatalf("the preview stopped something:\n%s", log)
	}
	out, code = homelabCmd(t, root, "", "adopt", "vaultwarden", "--apply")
	if code != 0 || !strings.Contains(out, "To go back: homelab remove vaultwarden --apply, then docker start vaultwarden") {
		t.Fatalf("adopt exit %d:\n%s", code, out)
	}
	// The fake keeps reporting the old container as running, so the install
	// that follows skips it; on a real engine the stopped container frees it.
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "stop vaultwarden") || !strings.Contains(out, "Start in the homelab") {
		t.Fatalf("docker was not called as expected:\n%s\n%s", log, out)
	}
}

// An app that couldn't start in the homelab (a key missing from .env) is
// never adopted: the old container keeps running, nothing is copied, and
// it says why (Dec 17: the owner's Decypharr was stopped, then its start
// held for TORBOX_API_KEY). With the key set, the adoption goes ahead.
func TestAdoptChecksTheStartBeforeStoppingAnything(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "decypharr", Image: "cy01/blackhole:latest", Running: true, Project: "homelab-torbox", Service: "decypharr"},
	})
	root, _ := clitest.RepoCopy(t, "DECYPHARR_API_TOKEN=dtok")
	out, code := homelabCmd(t, root, "", "adopt", "decypharr", "--apply")
	if code == 0 || !strings.Contains(out, "decypharr wouldn't start: set TORBOX_API_KEY in .env first") || !strings.Contains(out, "nothing was changed") {
		t.Fatalf("adopted without its key (exit %d):\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "stop decypharr") || strings.Contains(log, "cp -a") {
		t.Fatalf("the old container was stopped or copied though its start was held:\n%s", log)
	}

	root, _ = clitest.RepoCopy(t, "DECYPHARR_API_TOKEN=dtok", "TORBOX_API_KEY=tb")
	if out, code = homelabCmd(t, root, "", "adopt", "decypharr", "--apply"); code != 0 || strings.Contains(out, "wouldn't start") {
		t.Fatalf("with its key (exit %d):\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "stop decypharr") {
		t.Fatalf("not adopted with its key set:\n%s", log)
	}
}

// An adoption whose copy runs out of space leaves the homelab as it found
// it: the old container it stopped runs again, nothing is started in its
// place, and it says where the part copied is.
func TestAnAdoptionThatCannotCopyStartsTheOldContainerAgain(t *testing.T) {
	old := t.TempDir()
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true,
			Mounts: []docker.Mount{{Type: "bind", Source: old, Target: "/data", Writable: true}}},
	})
	root, _ := clitest.RepoCopy(t)
	t.Setenv("FAKE_COPY_FAILS", "1")
	out, code := homelabCmd(t, root, "", "adopt", "vaultwarden", "--apply")
	if code == 0 || !strings.Contains(out, "not adopted, and running as before: vaultwarden") || !strings.Contains(out, "move it aside before trying again") {
		t.Fatalf("a copy that failed (exit %d):\n%s", code, out)
	}
	log := clitest.ReadCalls(t, calls)
	stop, start := strings.Index(log, "stop vaultwarden"), strings.Index(log, "\nstart vaultwarden")
	if stop < 0 || start < stop {
		t.Errorf("the old container was not started again after its stop:\n%s", log)
	}
	if strings.Contains(log, " up ") || strings.Contains(out, "Start in the homelab") {
		t.Errorf("the app was started without its data:\n%s", log)
	}
}
