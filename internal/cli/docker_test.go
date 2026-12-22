package cli_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// docker on PATH is this binary (clitest), never a real engine.
func TestMain(m *testing.M) {
	if clitest.AsFakeCommand(nil) {
		return
	}
	os.Setenv("DOCKER_API", "off")
	os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	os.Exit(m.Run())
}

// Lookups that start at once open Docker once and share it: Update apps asks
// the registries and the releases together, each by way of Docker.
func TestDockerOpenedAtOnceIsShared(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	h, err := cli.New(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]*docker.Client, 4)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := h.Docker(context.Background())
			if err != nil {
				t.Error(err)
			}
			got[i] = c
		}()
	}
	wg.Wait()
	for i, c := range got {
		if c == nil || c != got[0] {
			t.Errorf("lookup %d got a connection of its own (%p, %p)", i, c, got[0])
		}
	}
}
