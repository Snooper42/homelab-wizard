package jobscmd

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// ISSUE-0007, in doctor: a Mac with FileVault on says it waits at the unlock
// screen after a restart, what to do for a planned one, and how the owner
// hears of it (the heartbeat).
func TestAfterRestartSaysWhatHappens(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "HEARTBEAT_URL=https://hc-ping.com/abc")
	var out strings.Builder
	h, err := newCmd(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}
	run := func(_ context.Context, name string, _ ...string) ([]byte, error) {
		switch name {
		case "fdesetup":
			return []byte("FileVault is On.\n"), nil
		case "pmset":
			return []byte(" autorestart          0\n"), nil
		}
		return []byte("The domain/default pair of (x, autoLoginUser) does not exist"), errors.New("exit status 1")
	}
	h.AfterRestart(context.Background(), run)
	for _, want := range []string{"After a restart", "FileVault's unlock screen", "fdesetup authrestart", "presses the power button", "the heartbeat stops"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}

	// Logs in by itself and starts after a power cut: nothing to do, no heartbeat line.
	out.Reset()
	h.AfterRestart(context.Background(), func(_ context.Context, name string, _ ...string) ([]byte, error) {
		return map[string][]byte{"fdesetup": []byte("FileVault is Off.\n"), "defaults": []byte("homelab\n"), "pmset": []byte(" autorestart 1\n")}[name], nil
	})
	if s := out.String(); !strings.Contains(s, "logs in as homelab by itself") || strings.Contains(s, "heartbeat") {
		t.Errorf("unattended:\n%s", s)
	}
}

// A MacBook has no "Start up automatically after a power failure": doctor
// says its battery carries it, with no warning and no autorestart advice.
func TestAfterRestartOnALaptop(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	var out strings.Builder
	h, err := newCmd(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}
	h.AfterRestart(context.Background(), func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch strings.Join(append([]string{name}, args...), " ") {
		case "fdesetup status":
			return []byte("FileVault is On.\n"), nil
		case "pmset -g":
			return []byte("System-wide power settings:\nCurrently in use:\n sleep                1\n"), nil
		case "pmset -g batt":
			return []byte("Now drawing from 'AC Power'\n -InternalBattery-0 (id=12345)\t100%; charged; 0:00 remaining present: true\n"), nil
		}
		return []byte("The domain/default pair of (x, autoLoginUser) does not exist"), errors.New("exit status 1")
	})
	s := out.String()
	if !strings.Contains(s, "After a power cut, it runs on its battery") {
		t.Errorf("no battery line:\n%s", s)
	}
	for _, gone := range []string{"Could not read whether it turns on again", "autorestart", "presses the power button"} {
		if strings.Contains(s, gone) {
			t.Errorf("%q still shows on a laptop:\n%s", gone, s)
		}
	}
	// FileVault still waits at its unlock screen: that warning stays.
	if !strings.Contains(s, "FileVault's unlock screen") {
		t.Errorf("the FileVault line went:\n%s", s)
	}
}
