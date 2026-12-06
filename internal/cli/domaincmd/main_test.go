package domaincmd

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/releases"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The tests' stand-ins, as cmd/homelab's TestMain sets them: docker on PATH
// is this binary (clitest), every port free, no desktop alerts, no GitHub,
// the internet's DNS faked, no real engine.
func TestMain(m *testing.M) {
	if clitest.AsFakeCommand(nil) {
		return
	}
	cli.NewProber = func() ports.Prober { return clitest.FreePorts{} }
	cli.DesktopNotify = func(context.Context, string, string) error { return nil }
	releases.API = "http://127.0.0.1:1" // never GitHub
	PublicLookup = clitest.FakePublicLookup
	os.Setenv("DOCKER_API", "off")
	os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	os.Exit(m.Run())
}

// newCmd is the network commands on the homelab at root.
func newCmd(u *ui.UI, root string) (*Cmd, error) {
	c, err := cli.New(u, root)
	if err != nil {
		return nil, err
	}
	return &Cmd{Homelab: c}, nil
}

// fakeLAN makes *ip this machine's address on the home network until the
// test ends (as cmd/homelab's tests' fakeLAN does).
func fakeLAN(t *testing.T, ip *string) {
	t.Helper()
	prev := LanAddress
	LanAddress = func() (string, error) { return *ip, nil }
	t.Cleanup(func() { LanAddress = prev })
}
