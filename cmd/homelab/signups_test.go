package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func TestSignupsCloseRecreatesVaultwarden(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "VAULTWARDEN_SIGNUPS_ALLOWED=true")
	if out, code := homelabCmd(t, root, "", "signups", "close"); code != 0 {
		t.Fatalf("close exit %d:\n%s", code, out)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if !strings.Contains(string(env), "VAULTWARDEN_SIGNUPS_ALLOWED=false") {
		t.Fatalf(".env:\n%s", env)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "up --detach vaultwarden") {
		t.Fatalf("vaultwarden was not recreated:\n%s", log)
	}
	if out, _ := homelabCmd(t, root, "", "signups"); !strings.Contains(out, "closed") {
		t.Fatalf("status: %s", out)
	}
}

// signupsSetting is .env's, as it is now.
func signupsSetting(t *testing.T, root string) string {
	t.Helper()
	env, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(env), "\n") {
		if v, ok := strings.CutPrefix(line, cli.SignupsKey+"="); ok {
			return v
		}
	}
	return ""
}

// leftOpen is a homelab whose Mac restarted within the 10 minutes: the
// setting on, and the time it was opened until gone by.
func leftOpen(t *testing.T, until string) string {
	t.Helper()
	root, _ := clitest.RepoCopy(t, cli.SignupsKey+"=true", "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "AUTO_HEAL=false")
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "signups-open.json"), []byte(until), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func untilJSON(at time.Time) string { return `{"until":"` + at.Format(time.RFC3339) + `"}` }

// Opened for a while, they close when the time is up, and nothing is left
// to close.
func TestSignupsOpenCloseWhenTheTimeIsUp(t *testing.T) {
	calls := clitest.FakeDocker(t, vaultwarden("healthy"))
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "signups", "open", "--for", "1ms", "--apply")
	if code != 0 || !strings.Contains(out, "sign-ups open until") || !strings.Contains(out, "sign-ups closed") {
		t.Fatalf("open exit %d:\n%s", code, out)
	}
	if got := signupsSetting(t, root); got != "false" {
		t.Errorf("the setting after: %q", got)
	}
	if _, waiting := cli.SignupsUntil(root); waiting {
		t.Error("closed, still noted as open")
	}
	if n := strings.Count(clitest.ReadCalls(t, calls), "up --detach vaultwarden"); n != 2 {
		t.Errorf("Vaultwarden made again %d times, want 2 (open, closed)", n)
	}
}

// Without --apply or a yes nothing opens.
func TestSignupsOpenIsOnlyAPreviewWithoutApply(t *testing.T) {
	calls := clitest.FakeDocker(t, vaultwarden("healthy"))
	root, _ := clitest.RepoCopy(t)
	homelabCmd(t, root, "", "signups", "open")
	if got := signupsSetting(t, root); got == "true" || strings.Contains(clitest.ReadCalls(t, calls), "vaultwarden") {
		t.Fatalf("opened without a yes: %q\n%s", got, clitest.ReadCalls(t, calls))
	}
}

// A close whose restart fails leaves Vaultwarden running with them open,
// whatever .env says: the command fails, and nothing says they are closed
// until they are.
func TestSignupsAreNotClosedUntilVaultwardenIs(t *testing.T) {
	clitest.FakeDocker(t, vaultwarden("healthy"))
	root := leftOpen(t, untilJSON(time.Now().Add(time.Hour)))
	t.Setenv("FAKE_FAILS", "up --detach vaultwarden")
	out, code := homelabCmd(t, root, "", "signups", "close")
	if code == 0 || strings.Contains(out, "sign-ups closed") || !strings.Contains(out, "may still take new accounts") {
		t.Fatalf("a failed close (exit %d):\n%s", code, out)
	}
	if out, _ := homelabCmd(t, root, "", "signups"); !strings.Contains(out, "are open") {
		t.Errorf("status after a failed close: %s", out)
	}
	if out, _ := homelabCmd(t, root, "", "doctor"); !strings.Contains(out, "sign-ups are open") {
		t.Errorf("the checkup says nothing of it:\n%s", out)
	}
	t.Setenv("FAKE_FAILS", "")
	if out, code := homelabCmd(t, root, "", "signups", "close"); code != 0 || !strings.Contains(out, "sign-ups closed") {
		t.Fatalf("the second close (exit %d):\n%s", code, out)
	}
	if out, _ := homelabCmd(t, root, "", "signups"); !strings.Contains(out, "are closed") {
		t.Errorf("status once closed: %s", out)
	}
}

// Left open by a command that ended first, the watchdog closes them; a
// Vaultwarden stopped or removed meanwhile is not brought back for it.
func TestTheWatchdogClosesSignupsLeftOpen(t *testing.T) {
	quietDesktop(t)
	past := untilJSON(time.Now().Add(-time.Hour))
	stopped := vaultwarden("")
	stopped[0].Running = false
	for _, c := range []struct {
		name  string
		ctrs  []docker.FakeContainer
		until string
		want  string // the Compose call that closes them, "" for none
		open  bool   // left as they are
	}{
		{"running", vaultwarden("healthy"), past, "up --detach vaultwarden", false},
		{"a note that doesn't read", vaultwarden("healthy"), "{", "up --detach vaultwarden", false},
		{"stopped", stopped, past, "up --no-start vaultwarden", false},
		{"removed", nil, past, "", false},
		{"still within the time", vaultwarden("healthy"), untilJSON(time.Now().Add(time.Hour)), "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			calls := clitest.FakeDocker(t, c.ctrs)
			root := leftOpen(t, c.until)
			homelabCmd(t, root, "", "watchdog")
			if got, _ := cli.SignupsUntil(root); c.open != (signupsSetting(t, root) == "true") {
				t.Errorf("the setting is %q, noted until %v", signupsSetting(t, root), got)
			}
			if _, waiting := cli.SignupsUntil(root); waiting != c.open {
				t.Errorf("still noted as open: %v, want %v", waiting, c.open)
			}
			log := clitest.ReadCalls(t, calls)
			for _, up := range []string{"up --detach vaultwarden", "up --no-start vaultwarden"} {
				if strings.Contains(log, up) != (up == c.want) {
					t.Errorf("%q called: %v, want only %q", up, strings.Contains(log, up), c.want)
				}
			}
		})
	}
}

// What the watchdog can't close it warns about, and tries again; Check now
// only looks.
func TestTheWatchdogWarnsOfSignupsItCannotClose(t *testing.T) {
	quietDesktop(t)
	calls := clitest.FakeDocker(t, vaultwarden("healthy"))
	root := leftOpen(t, untilJSON(time.Now().Add(-time.Hour)))
	t.Setenv("FAKE_FAILS", "up --detach vaultwarden")
	for range 2 { // confirmed on its second failing run
		homelabCmd(t, root, "", "watchdog")
	}
	if got := failingNow(root); !slices.Contains(got, "vaultwarden sign-ups") {
		t.Fatalf("failing: %v", got)
	}
	t.Setenv("FAKE_FAILS", "")
	before := strings.Count(clitest.ReadCalls(t, calls), "up --detach vaultwarden")
	homelabCmd(t, root, "", "watchdog", "--now", "--quiet")
	if n := strings.Count(clitest.ReadCalls(t, calls), "up --detach vaultwarden"); n != before {
		t.Error("Check now changed something")
	}
	homelabCmd(t, root, "", "watchdog")
	if got := failingNow(root); slices.Contains(got, "vaultwarden sign-ups") {
		t.Errorf("closed, still failing: %v", got)
	}
}
