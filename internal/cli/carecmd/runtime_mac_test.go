package carecmd

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// DEV-11: Install OrbStack runs brew install --cask orbstack and opens it;
// with OrbStack running or installed there is nothing to install, and
// without Homebrew it says where to download it. Every part is answered
// here, so it runs on every system.
func TestInstallOrbStack(t *testing.T) {
	type got struct {
		ran    []string
		opened bool
	}
	mac := func(answering, installed bool, brew string, runErr error) (orbStack, *got) {
		g := &got{}
		return orbStack{
			brew:      func() string { return brew },
			answering: func(context.Context) bool { return answering },
			installed: func() bool { return installed },
			run:       func(_ context.Context, _ *ui.UI, args []string) error { g.ran = args; return runErr },
			open:      func() error { g.opened = true; return nil },
		}, g
	}
	var out strings.Builder
	u := &ui.UI{Out: &out}

	m, g := mac(false, false, "/opt/homebrew/bin/brew", nil)
	if err := m.install(context.Background(), u, true); err != nil || strings.Join(g.ran, " ") != "/opt/homebrew/bin/brew install --cask orbstack" || !g.opened {
		t.Fatalf("with Homebrew: %v %+v\n%s", err, g, out.String())
	}
	if !strings.Contains(out.String(), "OrbStack installed") {
		t.Errorf("it does not say it installed it:\n%s", out.String())
	}

	m, g = mac(false, false, "/opt/homebrew/bin/brew", nil)
	if err := m.install(context.Background(), u, false); err == nil || g.ran != nil {
		t.Errorf("without --apply and no one to ask, it installed: %v %+v", err, g)
	}

	m, g = mac(true, true, "/opt/homebrew/bin/brew", nil)
	if err := m.install(context.Background(), u, true); err != nil || g.ran != nil || g.opened {
		t.Errorf("OrbStack running: %v %+v", err, g)
	}

	m, g = mac(false, true, "", nil)
	if err := m.install(context.Background(), u, true); err != nil || g.ran != nil || !g.opened {
		t.Errorf("OrbStack installed, stopped: it opens it: %v %+v", err, g)
	}

	m, g = mac(false, false, "", nil)
	if err := m.install(context.Background(), u, true); err == nil || !strings.Contains(err.Error(), "orbstack.dev/download") || g.ran != nil {
		t.Errorf("no Homebrew: %v %+v", err, g)
	}

	m, g = mac(false, false, "/usr/local/bin/brew", errors.New("exit status 1"))
	if err := m.install(context.Background(), u, true); err == nil || !strings.Contains(err.Error(), "brew install --cask orbstack") || g.opened {
		t.Errorf("brew failing: %v %+v", err, g)
	}
}
