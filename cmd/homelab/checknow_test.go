package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/proc"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func quietDesktop(t *testing.T) {
	saved := cli.DesktopNotify
	cli.DesktopNotify = func(context.Context, string, string) error { return nil }
	t.Cleanup(func() { cli.DesktopNotify = saved })
}

func vaultwarden(health string) []docker.FakeContainer {
	return []docker.FakeContainer{{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: health, Project: "homelab_security", Service: "vaultwarden"}}
}

func failingNow(root string) []string {
	var names []string
	for _, f := range core.WatchdogSummary(root).Failing {
		names = append(names, f.Name)
	}
	return names
}

// Check now (homelab watchdog --now): a warning fixed since the last run is
// gone at once, not at the next run in up to 15 minutes, and the phone hears
// it recovered, as it would have from that run.
func TestCheckNowClearsAWarningFixedSinceTheLastRun(t *testing.T) {
	quietDesktop(t)
	clitest.FakeDocker(t, vaultwarden("unhealthy"))
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "AUTO_HEAL=false")
	for range 2 { // confirmed on its second failing run
		homelabCmd(t, root, "", "watchdog")
	}
	if !slices.Contains(failingNow(root), "vaultwarden") {
		t.Fatalf("vaultwarden failing after two runs: %v", failingNow(root))
	}
	last := health.LoadState(health.StatePath(root)).LastRun
	clitest.FakeDocker(t, vaultwarden("healthy"))
	if out, _ := homelabCmd(t, root, "", "watchdog", "--now", "--quiet"); strings.Contains(out, "flag provided but not defined") {
		t.Fatalf("no --now: %s", out)
	}
	if got := failingNow(root); slices.Contains(got, "vaultwarden") {
		t.Fatalf("fixed, still failing after Check now: %v", got)
	}
	got, _ := history.AlertsIn(root, 0)
	if !slices.ContainsFunc(got, func(a history.Alert) bool {
		return a.Title == "Homelab: recovered" && strings.Contains(a.Body, "vaultwarden")
	}) {
		t.Fatalf("no recovered alert: %+v", got)
	}
	s := health.LoadState(health.StatePath(root))
	if !s.LastRun.Equal(last) || s.Checked.IsZero() || !s.Checked.After(last) {
		t.Fatalf("Check now is not the schedule's run (last run %v, then %v, checked %v)", last, s.LastRun, s.Checked)
	}
	if w := core.WatchdogSummary(root); w.Checked.IsZero() {
		t.Fatalf("the app isn't told when it last checked: %+v", w)
	}
}

// Check now sends nothing for what is unchanged, and never confirms a new
// failure or restarts an app: those stay the schedule's, two runs apart, so
// one blip still never alerts. A new failure is shown on Home at once (the
// owner, Dec 3), marked found.
func TestCheckNowRepeatsNoAlertAndConfirmsNothing(t *testing.T) {
	quietDesktop(t)
	clitest.FakeDocker(t, vaultwarden("unhealthy"))
	// No word of the disk of the machine the test runs on, which may well be getting full.
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "AUTO_HEAL=false", "DISK_WARN_PERCENT=0")
	for range 2 {
		homelabCmd(t, root, "", "watchdog")
	}
	before, _ := history.AlertsIn(root, 0)
	if len(before) == 0 {
		t.Fatal("no down alert to begin with")
	}
	for range 3 {
		homelabCmd(t, root, "", "watchdog", "--now", "--quiet")
	}
	if after, _ := history.AlertsIn(root, 0); len(after) != len(before) {
		t.Fatalf("Check now alerted about what is unchanged: %+v", after[:len(after)-len(before)])
	}
	if !slices.Contains(failingNow(root), "vaultwarden") {
		t.Fatalf("still failing, still shown: %v", failingNow(root))
	}

	// A new failure: seen once by the schedule, then Check now twice.
	quietDesktop(t)
	calls := clitest.FakeDocker(t, vaultwarden("unhealthy"))
	fresh, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "DISK_WARN_PERCENT=0")
	homelabCmd(t, fresh, "", "watchdog")
	for range 2 {
		homelabCmd(t, fresh, "", "watchdog", "--now", "--quiet")
	}
	if health.LoadState(health.StatePath(fresh)).Confirmed("vaultwarden") {
		t.Fatal("Check now confirmed a new failure")
	}
	w := core.WatchdogSummary(fresh)
	if i := slices.IndexFunc(w.Failing, func(f health.Failure) bool { return f.Name == "vaultwarden" }); i < 0 || !w.Failing[i].Found {
		t.Fatalf("the new failure isn't shown on Home: %+v", w.Failing)
	}
	if got, _ := history.AlertsIn(fresh, 0); len(got) != 0 {
		t.Fatalf("Check now alerted: %+v", got)
	}
	if strings.Contains(clitest.ReadCalls(t, calls), "restart") {
		t.Fatalf("Check now restarted an app:\n%s", clitest.ReadCalls(t, calls))
	}
	if s := health.LoadState(health.StatePath(fresh)); s.Pending["vaultwarden"] != 1 {
		t.Fatalf("the schedule's count changed: %+v", s.Pending)
	}
}

// Two runs never overlap: one waits while another (Check now, or the
// schedule's) holds the watchdog's lock, and goes once it is let go.
func TestWatchdogRunsOneAtATime(t *testing.T) {
	root := t.TempDir()
	h := &homelab{Homelab: &cli.Homelab{Root: root}}
	release, err := h.jobsCmd().WatchdogLock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan error, 1)
	go func() {
		r, err := h.jobsCmd().WatchdogLock(context.Background())
		if err == nil {
			r()
		}
		got <- err
	}()
	select {
	case err := <-got:
		t.Fatalf("a second run went while the first held the lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the second run never went after the first let go")
	}
	// A lock a run left behind (its process gone) holds no one up.
	if err := os.WriteFile(filepath.Join(root, "data", "watchdog.lock"), []byte(`{"pid":999999999,"start":"2020-01-01T00:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if proc.Alive(999999999) {
		t.Skip("that process ID is in use here")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r, err := h.jobsCmd().WatchdogLock(ctx)
	if err != nil {
		t.Fatalf("a dead run's lock held this one up: %v", err)
	}
	r()
}

// Check now from the iPad's web page (the owner, Dec 3, by pop-up: "Yes, on the iPad too"): the same checks, run on
// the computer by a device that may make changes, and Home's summary back, the fixed warning gone. A device that
// only looks can't: it is a change, as Pause updates is.
func TestCheckNowFromAPhone(t *testing.T) {
	quietDesktop(t)
	clitest.FakeDocker(t, vaultwarden("unhealthy"))
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "AUTO_HEAL=false")
	for range 2 {
		homelabCmd(t, root, "", "watchdog")
	}
	if !slices.Contains(failingNow(root), "vaultwarden") {
		t.Fatalf("vaultwarden failing after two runs: %v", failingNow(root))
	}
	clitest.FakeDocker(t, vaultwarden("healthy"))
	t.Setenv(asCLI, "1")
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := h.serveCmd().PhoneMethods()["CheckNow"]
	if !ok || m.Call == nil || !m.Change || m.Member {
		t.Fatalf("CheckNow is a change, the owner's devices' only: %+v %v", m, ok)
	}
	phone := companion.WithCaller(context.Background(), companion.Device{ID: "a1", Name: "Sam's iPad", CanChange: true})
	v, _, err := m.Call(phone, nil)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := v.(health.Summary)
	if !ok || s.Checked.IsZero() || slices.ContainsFunc(s.Failing, func(f health.Failure) bool { return f.Name == "vaultwarden" }) {
		t.Fatalf("Home's summary after the checks, vaultwarden well again: %T %+v", v, v)
	}
}
