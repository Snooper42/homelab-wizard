package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/carecmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/releases"
	"github.com/Snooper42/homelab-wizard/internal/setup"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestMain(m *testing.M) {
	if asFakeCommand() {
		return
	}
	cli.NewProber = func() ports.Prober { return clitest.FreePorts{} }
	cli.Brew = func() string { return "" } // never a real install on the Mac running the tests
	cli.DesktopNotify = func(context.Context, string, string) error { return nil }
	carecmd.InstallJobs = func(context.Context, *carecmd.Cmd) error { return nil }
	releases.API = "http://127.0.0.1:1"                                                 // never GitHub
	setup.HardcoverAPI, setup.ComicVineAPI = "http://127.0.0.1:1", "http://127.0.0.1:1" // nor who takes a saved key
	// The internet's DNS, never 1.1.1.1: every name is unknown unless
	// FAKE_PUBLIC_DNS says otherwise (host=ip,ip;host=ip), which commands
	// this binary starts inherit.
	domaincmd.PublicLookup = clitest.FakePublicLookup
	// The tests' stand-in docker answers every read, never a real engine's
	// socket (a CI runner has one); the commands they start inherit it.
	os.Setenv("DOCKER_API", "off")
	// The stand-ins this binary starts (docker, the CLI) are this test binary again. Under -race each one waits a
	// second as it exits, the race runtime's default (atexit_sleep_ms), which was most of the package's time (an
	// hour and more, at about a second a docker call). A race in one is still reported as it happens.
	os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	// A command that runs another through this binary (upgrade's up, the
	// phone's actions) gets the test binary: with this set, it answers as
	// the CLI.
	if os.Getenv(asCLI) == "1" {
		os.Exit(run(context.Background(), ui.New(), os.Args[1:]))
	}
	os.Exit(m.Run())
}

// asCLI makes this test binary answer as the homelab CLI (TestMain).
const asCLI = "HOMELAB_TEST_AS_CLI"

func homelabCmd(t *testing.T, root, input string, args ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	u := &ui.UI{Out: &out, In: bufio.NewReader(strings.NewReader(input))}
	code := run(context.Background(), u, append([]string{"--root", root}, args...))
	return out.String(), code
}

func TestValidateAndUsage(t *testing.T) {
	root := clitest.RepoDir()
	if out, code := homelabCmd(t, root, "", "validate"); code != 0 {
		t.Fatalf("validate failed:\n%s", out)
	}
	if out, code := homelabCmd(t, root, "", "frobnicate"); code != 2 || !strings.Contains(out, "unknown command") {
		t.Fatalf("unknown command: %d %s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "apps", "--category", "media-automation"); code != 0 || !strings.Contains(out, "sonarr") || strings.Contains(out, "jellyfin") {
		t.Fatalf("apps --category media-automation:\n%s", out)
	}
}
