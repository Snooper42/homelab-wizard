package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/proc"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/turn"
)

// Another process changing the homelab (the agent's nightly update, a
// phone's restart, the app) holds the turn: a Restart from here waits for
// it, says what for, and goes once it ends; a preview never waits.
func TestAChangeWaitsForAnotherProcesssTurn(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "sonarr"},
	})
	root, _ := clitest.RepoCopy(t)
	t.Setenv(turn.Env, "")
	// This test's parent process runs: its ticket is one no one may skip.
	if err := os.MkdirAll(turn.Dir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	at := askedBy(t, os.Getppid())
	other := filepath.Join(turn.Dir(root), fmt.Sprintf("%020d-%d.json", at.UnixNano(), os.Getppid()))
	data, _ := json.Marshal(turn.Ticket{PID: os.Getppid(), What: "the nightly update", At: at, Host: hostnameForTest(t)})
	if err := os.WriteFile(other, data, 0o600); err != nil {
		t.Fatal(err)
	}

	// A preview goes straight away, beside it.
	start := time.Now()
	if out, code := homelabCmd(t, root, "", "update", "--all"); code != 0 || strings.Contains(out, "Waiting for") || time.Since(start) > 5*time.Second {
		t.Fatalf("a preview waited (exit %d, %v):\n%s", code, time.Since(start), out)
	}

	type result struct {
		out  string
		code int
	}
	done := make(chan result, 1)
	go func() {
		out, code := homelabCmd(t, root, "", "restart", "sonarr")
		done <- result{out, code}
	}()
	select {
	case r := <-done:
		t.Fatalf("restarted while the nightly update ran (exit %d):\n%s", r.code, r.out)
	case <-time.After(1500 * time.Millisecond):
	}
	if strings.Contains(clitest.ReadCalls(t, calls), "restart sonarr") {
		t.Fatal("Docker was asked to restart while the nightly update ran")
	}
	_ = os.Remove(other) // the nightly update ends
	r := <-done
	if r.code != 0 || !strings.Contains(r.out, "Waiting for “the nightly update” to finish first…") {
		t.Fatalf("restart (exit %d):\n%s", r.code, r.out)
	}
	if !strings.Contains(clitest.ReadCalls(t, calls), "restart sonarr") {
		t.Fatalf("not restarted after its turn:\n%s", clitest.ReadCalls(t, calls))
	}
	if q := turn.Queue(root); len(q) != 0 {
		t.Errorf("tickets left: %+v", q)
	}
}

// What another job waiting sees a command as.
func TestTurnWhat(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(nil, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		cmd  string
		args []string
		want string
	}{
		{"update", []string{"--all", "--nightly", "--apply"}, "the nightly update"},
		{"update", []string{"--all", "--apply"}, "Update all apps now"},
		{"restart", []string{"immich", "jellyfin"}, "Restarting Immich, Jellyfin"},
		{"backup", []string{"--apply"}, "a backup"},
		{"restore-test", []string{"--auto"}, "a restore test"},
		{"restore", []string{"check", "memos", "--night", "2026-12-30"}, "the check of a backup"},
		{"restore", []string{"app", "memos", "--night", "2026-12-30", "--apply"}, "taking Memos back to an earlier night"},
		{"fix", []string{"--apply"}, "Fix it"},
		{"domain", []string{"setup", "--apply"}, "homelab domain"},
	} {
		if got := h.AppsCmd().TurnWhat(c.cmd, c.args); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.cmd, c.args, got, c.want)
		}
	}
	for _, c := range []struct {
		cmd  string
		args []string
		want bool
	}{
		{"restart", []string{"immich"}, true},
		{"update", []string{"immich"}, true},
		{"update", []string{"--all"}, false},
		{"update", []string{"--all", "--apply"}, true},
		{"backup", nil, false},
		{"backup", []string{"--apply"}, true},
		{"fix", []string{"-y"}, true},
		{"restore-test", []string{"--auto"}, true},
		{"restore", nil, false},
		{"restore", []string{"check", "memos", "--night", "2026-12-30"}, true},
		{"restore", []string{"app", "memos", "--night", "2026-12-30"}, false},
		{"restore", []string{"app", "memos", "--night", "2026-12-30", "--apply"}, true},
		{"status", nil, false},
		{"media", []string{"inbox", "--apply"}, false},
		{"agent", nil, false},
		{"up", []string{"--apply"}, true},
		{"up", []string{"--apply", "--wait-media", "15m"}, false},
		{"up", []string{"--apply", "--wait-media=15m"}, false},
	} {
		if got := appscmd.Changes(c.cmd, c.args); got != c.want {
			t.Errorf("changes(%s %v) = %v, want %v", c.cmd, c.args, got, c.want)
		}
	}
}

// While another job changes the homelab (an update takes an app down and up
// again), the watchdog leaves its apps alone, and heals on a later round.
func TestWatchdogWaitsOutAJob(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "unhealthy", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	t.Setenv(turn.Env, "")
	if err := os.MkdirAll(turn.Dir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	at := askedBy(t, os.Getppid())
	other := filepath.Join(turn.Dir(root), fmt.Sprintf("%020d-%d.json", at.UnixNano(), os.Getppid()))
	data, _ := json.Marshal(turn.Ticket{PID: os.Getppid(), What: "Update all apps now", At: at, Host: hostnameForTest(t)})
	if err := os.WriteFile(other, data, 0o600); err != nil {
		t.Fatal(err)
	}
	restarts := func() int { return strings.Count(clitest.ReadCalls(t, calls), "restart vaultwarden") }
	homelabCmd(t, root, "", "watchdog")
	homelabCmd(t, root, "", "watchdog")
	if n := restarts(); n != 0 {
		t.Fatalf("restarted while another job ran (%d)", n)
	}
	_ = os.Remove(other)
	homelabCmd(t, root, "", "watchdog")
	if n := restarts(); n != 1 {
		t.Errorf("not healed once the job ended (%d)", n)
	}
}

// At sign-in the agent's up waits up to 15 minutes for the media drive.
// It takes its turn once the drive is there, not before: waiting for a
// drive changes nothing, and every other change (a phone's Restart,
// removing the agent) would wait behind it.
func TestUpWaitsForTheDriveBeforeItsTurn(t *testing.T) {
	clitest.FakeDocker(t, nil)
	media := filepath.Join(t.TempDir(), "not-mounted")
	root, _ := clitest.RepoCopy(t, "MEDIA_ROOT="+filepath.ToSlash(media))
	t.Setenv(turn.Env, "")
	type result struct {
		out  string
		code int
	}
	done := make(chan result, 1)
	go func() {
		out, code := homelabCmd(t, root, "", "up", "--apply", "--wait-media", "30s")
		done <- result{out, code}
	}()
	select {
	case r := <-done:
		t.Fatalf("up did not wait for the drive (exit %d):\n%s", r.code, r.out)
	case <-time.After(1500 * time.Millisecond):
	}
	if q := turn.Queue(root); len(q) != 0 {
		t.Errorf("the turn is held while only waiting for the drive: %+v", q)
	}
	if err := os.MkdirAll(media, 0o755); err != nil { // the drive comes
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.code != 0 {
			t.Fatalf("up (exit %d):\n%s", r.code, r.out)
		}
	case <-time.After(60 * time.Second): // about 12 s of work under -race, more on a busy machine
		t.Fatal("up did not go on once the drive was there")
	}
	if q := turn.Queue(root); len(q) != 0 {
		t.Errorf("tickets left: %+v", q)
	}
}

func hostnameForTest(t *testing.T) string {
	t.Helper()
	h, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// askedBy is when a running job's ticket was taken: a minute ago, or when
// its process started if that was later. A ticket can't be older than its
// process; one that is was left by another program given the same ID.
func askedBy(t *testing.T, pid int) time.Time {
	t.Helper()
	at := time.Now().Add(-time.Minute)
	if began, ok := proc.Started(pid); ok && began.After(at) {
		at = began.Add(time.Second)
	}
	return at
}

// While another job has the turn (an update takes an app down and up
// again, and Docker may restart it while its database starts), the
// watchdog does not stop it as a restart loop, which would keep it stopped
// for good; it looks again once the job is over.
func TestWatchdogLeavesRestartLoopsToAJob(t *testing.T) {
	ntfy := func(n int) []docker.FakeContainer {
		return []docker.FakeContainer{{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Status: "restarting", Project: "homelab_security", Service: "ntfy", Restarts: n}}
	}
	clitest.FakeDocker(t, ntfy(1))
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	t.Setenv(turn.Env, "")
	homelabCmd(t, root, "", "watchdog")
	if err := os.MkdirAll(turn.Dir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	at := askedBy(t, os.Getppid())
	other := filepath.Join(turn.Dir(root), fmt.Sprintf("%020d-%d.json", at.UnixNano(), os.Getppid()))
	data, _ := json.Marshal(turn.Ticket{PID: os.Getppid(), What: "Update all apps now", At: at, Host: hostnameForTest(t)})
	if err := os.WriteFile(other, data, 0o600); err != nil {
		t.Fatal(err)
	}
	calls := clitest.FakeDocker(t, ntfy(5))
	out, _ := homelabCmd(t, root, "", "watchdog")
	if strings.Contains(clitest.ReadCalls(t, calls), " stop ntfy") || stopped.Load(stopped.Path(root)).Has("ntfy") {
		t.Fatalf("stopped as a restart loop while another job ran:\n%s", out)
	}
	_ = os.Remove(other)
	out, _ = homelabCmd(t, root, "", "watchdog")
	if n := strings.Count(clitest.ReadCalls(t, calls), " stop ntfy"); n != 1 {
		t.Errorf("not stopped once the job ended (%d):\n%s", n, out)
	}
}
