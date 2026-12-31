package jobscmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

const agentCalls = "HOMELAB_AGENT_CALLS"

// asHomelab is this test binary standing in for the homelab the agent starts as its own process for each job: it
// notes what it was asked to do; the one named in _FAIL fails.
func asHomelab() {
	path := os.Getenv(agentCalls)
	if path == "" || strings.TrimSuffix(strings.ToLower(filepath.Base(os.Args[0])), ".exe") != "homelab" {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		os.Exit(3)
	}
	fmt.Fprintln(f, strings.Join(os.Args[1:], " "))
	f.Close()
	fmt.Println("said by", os.Args[1])
	if os.Args[1] == os.Getenv(agentCalls+"_SLOW") {
		time.Sleep(time.Minute)
	}
	if os.Args[1] == os.Getenv(agentCalls+"_FAIL") {
		os.Exit(1)
	}
	os.Exit(0)
}

// newAgent is an agent whose jobs are the stand-in's, and what they were asked since the last look.
func newAgent(t *testing.T, env ...string) (*agentRun, func() []string) {
	t.Helper()
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, env...)
	h, err := newCmd(&ui.UI{Out: io.Discard}, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.MakeLogsDir(); err != nil {
		t.Fatal(err)
	}
	bin, calls := t.TempDir(), filepath.Join(t.TempDir(), "calls")
	clitest.InstallFake(t, bin, "homelab")
	t.Setenv(agentCalls, calls)
	// What runs inside the agent is noted beside what it starts, with its own mark.
	h.Here = func(_ context.Context, u *ui.UI, args ...string) error {
		f, err := os.OpenFile(calls, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = fmt.Fprintln(f, "inside:"+strings.Join(args, " "))
		return err
	}
	a := &agentRun{h: h, ctx: context.Background(), self: filepath.Join(bin, "homelab"+clitest.ExeSuffix())}
	a.state = filepath.Join(h.LogsDir(), "agent.json")
	return a, func() []string {
		a.wg.Wait()
		data, _ := os.ReadFile(calls)
		_ = os.Remove(calls)
		return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(data)), " ", "_"))
	}
}

func wantCalls(t *testing.T, when string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: ran %q, want %q", when, got, want)
	}
}

// One night: the backup at 03:30, the updates at 04:00, each once, and the backup first when both were missed.
func TestAgentsNight(t *testing.T) {
	a, ran := newAgent(t)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, time.Local) }
	if err := saveAgentState(a.state, agentState{LastBackup: at(21, 12, 0), LastUpdate: at(21, 12, 0)}); err != nil {
		t.Fatal(err)
	}
	const backup, update = "backup_--apply", "update_--all_--nightly_--apply"
	a.nightly(at(22, 3, 29))
	wantCalls(t, "before 03:30", ran())
	a.nightly(at(22, 3, 30))
	wantCalls(t, "at 03:30", ran(), backup)
	a.nightly(at(22, 3, 31))
	wantCalls(t, "a minute on", ran())
	a.nightly(at(22, 4, 0))
	wantCalls(t, "at 04:00", ran(), update)
	// Asleep or off all night: both at the first chance, the copy of the data before anything changes it.
	a.nightly(at(23, 9, 15))
	wantCalls(t, "woken at 09:15", ran(), backup, update)
	a.nightly(at(23, 9, 16))
	wantCalls(t, "a minute on", ran())
	if s := loadAgentState(a.state); !s.LastBackup.Equal(at(23, 9, 15)) || !s.LastUpdate.Equal(at(23, 9, 15)) {
		t.Errorf("remembered %v and %v", s.LastBackup, s.LastUpdate)
	}
}

// OrbStack closed at 03:30 and all night: that night's backup and updates
// run once it answers again, not the next night.
func TestAgentsNightWaitsForDocker(t *testing.T) {
	a, ran := newAgent(t)
	at := func(hour, minute int) time.Time { return time.Date(2026, 12, 22, hour, minute, 0, 0, time.Local) }
	before := agentState{LastBackup: at(3, 30).AddDate(0, 0, -1), LastUpdate: at(4, 0).AddDate(0, 0, -1)}
	if err := saveAgentState(a.state, before); err != nil {
		t.Fatal(err)
	}
	var said strings.Builder
	a.h.UI = &ui.UI{Out: &said}
	t.Setenv("FAKE_FAILS", "info")
	a.nightly(at(3, 30))
	a.nightly(at(3, 31))
	a.nightly(at(4, 0))
	wantCalls(t, "Docker not answering", ran())
	if s := loadAgentState(a.state); !s.LastBackup.Equal(before.LastBackup) || !s.LastUpdate.Equal(before.LastUpdate) {
		t.Errorf("a night with nothing done was counted: %+v", s)
	}
	if n := strings.Count(said.String(), "waiting until"); n != 1 {
		t.Errorf("said %d times, want once:\n%s", n, said.String())
	}
	t.Setenv("FAKE_FAILS", "")
	a.nightly(at(9, 10))
	wantCalls(t, "OrbStack opened in the morning", ran(), "backup_--apply", "update_--all_--nightly_--apply")
	a.nightly(at(9, 11))
	wantCalls(t, "a minute on", ran())
}

// This machine restarts in the middle of the backup: it runs again when the
// agent is back, and the updates wait for it.
func TestAgentsNightEndedHalfwayIsStillDue(t *testing.T) {
	a, ran := newAgent(t)
	now := time.Date(2026, 12, 22, 3, 30, 0, 0, time.Local)
	before := agentState{LastBackup: now.AddDate(0, 0, -1), LastUpdate: now.AddDate(0, 0, -2)}
	if err := saveAgentState(a.state, before); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	a.ctx = ctx
	t.Setenv(agentCalls+"_SLOW", "backup")
	go func() {
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if data, _ := os.ReadFile(os.Getenv(agentCalls)); len(data) > 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		stop()
	}()
	a.nightly(now)
	wantCalls(t, "ended halfway", ran(), "backup_--apply")
	if s := loadAgentState(a.state); !s.LastBackup.Equal(before.LastBackup) || !s.LastUpdate.Equal(before.LastUpdate) {
		t.Errorf("counted as done: %+v", s)
	}
	t.Setenv(agentCalls+"_SLOW", "")
	a.ctx = context.Background()
	a.nightly(now.Add(5 * time.Minute))
	wantCalls(t, "back again", ran(), "backup_--apply", "update_--all_--nightly_--apply")
}

// Updates paused: the night passes without one, and unpausing next morning doesn't start last night's.
func TestAgentsNightPaused(t *testing.T) {
	a, ran := newAgent(t, "UPDATES_PAUSED=true")
	night := time.Date(2026, 12, 22, 4, 5, 0, 0, time.Local)
	if err := saveAgentState(a.state, agentState{LastBackup: night.Add(-time.Minute), LastUpdate: night.Add(-20 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	a.nightly(night)
	wantCalls(t, "paused", ran())
	if !loadAgentState(a.state).LastUpdate.Equal(night) {
		t.Error("the paused night was not counted as passed")
	}
}

// A new homelab waits for tonight; one from before the agent did the updates keeps its backup's time.
func TestAgentStateStarts(t *testing.T) {
	a, _ := newAgent(t)
	start := time.Now()
	a.startState()
	s := loadAgentState(a.state)
	if s.LastBackup.Before(start.Add(-time.Second)) || s.LastUpdate.Before(start.Add(-time.Second)) {
		t.Errorf("a new homelab would back up and update at once: %+v", s)
	}
	before := time.Date(2026, 11, 1, 3, 30, 0, 0, time.UTC)
	if err := saveAgentState(a.state, agentState{LastBackup: before}); err != nil {
		t.Fatal(err)
	}
	a.startState()
	if s = loadAgentState(a.state); !s.LastBackup.Equal(before) || s.LastUpdate.Before(start.Add(-time.Second)) {
		t.Errorf("an older version's note: %+v", s)
	}
}

// The watchdog: at the start, every 15 minutes, at once after a sleep, and early when DNS stopped answering.
func TestAgentWatches(t *testing.T) {
	a, ran := newAgent(t)
	const watchdog = "watchdog_--quiet"
	at := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	a.watch(at)
	wantCalls(t, "at the start", ran(), watchdog)
	a.watch(at.Add(time.Minute))
	wantCalls(t, "a minute on", ran())
	a.dnsEarly.Store(true)
	a.watch(at.Add(2 * time.Minute))
	wantCalls(t, "DNS not answering", ran(), watchdog)
	a.watch(at.Add(3 * time.Minute))
	wantCalls(t, "said once", ran())
	a.watch(at.Add(10 * time.Minute))
	wantCalls(t, "asleep 7 minutes", ran(), watchdog)
}

// With the best versions on, what TorBox dropped is looked for every day.
func TestAgentsLinksDailyWithBestVersions(t *testing.T) {
	a, ran := newAgent(t)
	if err := wiring.SaveBest(wiring.BestPath(a.h.Root), wiring.Best{On: true}); err != nil {
		t.Fatal(err)
	}
	wednesday := time.Date(2026, 12, 23, 5, 0, 0, 0, time.Local)
	if err := saveAgentState(a.state, agentState{LastLinks: wednesday.AddDate(0, 0, -1)}); err != nil {
		t.Fatal(err)
	}
	a.checkLinks(wednesday.Add(-time.Minute))
	wantCalls(t, "before 05:00", ran())
	a.checkLinks(wednesday)
	wantCalls(t, "Wednesday 05:00", ran(), "links_check_--apply")
	a.checkLinks(wednesday.Add(time.Hour))
	wantCalls(t, "an hour on", ran())
}

// Decypharr's links: checked once a week and remembered beside the backup's time, filed every five minutes.
func TestAgentsLinks(t *testing.T) {
	a, ran := newAgent(t)
	sunday := time.Date(2026, 12, 20, 5, 0, 0, 0, time.Local)
	backup := sunday.Add(-time.Hour)
	if err := saveAgentState(a.state, agentState{LastBackup: backup, LastLinks: sunday.AddDate(0, 0, -7)}); err != nil {
		t.Fatal(err)
	}
	a.checkLinks(sunday.Add(-time.Minute))
	wantCalls(t, "before Sunday 05:00", ran())
	t.Setenv("FAKE_FAILS", "info")
	a.checkLinks(sunday)
	wantCalls(t, "Sunday 05:00, Docker not answering", ran())
	t.Setenv("FAKE_FAILS", "")
	a.checkLinks(sunday)
	wantCalls(t, "Sunday 05:00", ran(), "links_check_--apply")
	a.checkLinks(sunday.Add(time.Minute))
	wantCalls(t, "a minute on", ran())
	if s := loadAgentState(a.state); !s.LastLinks.Equal(sunday) || !s.LastBackup.Equal(backup) {
		t.Errorf("remembered %+v", s)
	}
	a.fileLinks(sunday)
	wantCalls(t, "filing", ran(), "inside:links_file")
	a.fileLinks(sunday.Add(4 * time.Minute))
	wantCalls(t, "4 minutes on", ran())
	a.fileLinks(sunday.Add(5 * time.Minute))
	wantCalls(t, "5 minutes on", ran(), "inside:links_file")
	if err := wiring.SaveBest(wiring.BestPath(a.h.Root), wiring.Best{On: true}); err != nil {
		t.Fatal(err)
	}
	a.fileLinks(sunday.Add(6 * time.Minute))
	wantCalls(t, "best versions on", ran(), "inside:links_best")
}

// A job still running is not started again beside itself.
func TestAgentRunsEachJobOnce(t *testing.T) {
	a, ran := newAgent(t)
	a.tidying.Store(true)
	a.handing.Store(true)
	a.tidy()
	a.filingLinks.Store(true)
	a.fileLinks(time.Now())
	wantCalls(t, "both running", ran())
	a.tidying.Store(false)
	a.tidy()
	wantCalls(t, "tidying done", ran(), "inside:media_tick_--inside")
	// What's asked for in Seerr is handed over while Library's own minute is busy with a job.
	a.tidying.Store(true)
	a.handing.Store(false)
	a.tidy()
	wantCalls(t, "requests beside a long job", ran(), "inside:media_requests")
}

// Each job's own words go to its own log, and a job that fails says so without stopping the rest of the night.
func TestAgentJobsLogAndFail(t *testing.T) {
	a, ran := newAgent(t)
	t.Setenv(agentCalls+"_FAIL", "backup")
	if err := a.run("backup", "backup", "--apply"); err == nil {
		t.Error("a failed job came back as done")
	}
	log, err := os.ReadFile(filepath.Join(a.h.LogsDir(), "backup.log"))
	if err != nil || !strings.Contains(string(log), "said by backup") {
		t.Errorf("backup's log: %q %v", log, err)
	}
	ran()
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local)
	if err := saveAgentState(a.state, agentState{LastBackup: now.AddDate(0, 0, -2), LastUpdate: now.AddDate(0, 0, -2)}); err != nil {
		t.Fatal(err)
	}
	a.nightly(now)
	wantCalls(t, "the backup fails", ran(), "backup_--apply", "update_--all_--nightly_--apply")
}

// The agent stopped: its always-on parts end rather than being started again.
func TestAgentStops(t *testing.T) {
	a, ran := newAgent(t)
	ctx, stop := context.WithCancel(context.Background())
	a.ctx = ctx
	up := make(chan string, 9)
	a.h.Here = func(ctx context.Context, u *ui.UI, args ...string) error {
		u.Info("serving")
		up <- strings.Join(args, " ")
		<-ctx.Done()
		return nil
	}
	a.startAlwaysOn()
	got := []string{<-up, <-up, <-up}
	slices.Sort(got)
	stop()
	// Inside the agent: no program of their own was started for them.
	wantCalls(t, "stopped", ran())
	if want := []string{"adguard relay", "awake", "serve"}; !slices.Equal(got, want) || len(up) > 0 {
		t.Errorf("ran %q inside the agent (and %d more), want %q", got, len(up), want)
	}
	if log, _ := os.ReadFile(filepath.Join(a.h.LogsDir(), "serve.log")); !strings.Contains(string(log), "serving") {
		t.Errorf("serve's own log: %q", log)
	}
}

// A part that fails is started again a minute later, so what it left running beside itself must end with it: the
// agent never stops, and each start would add to it.
func TestWhatAPartStartsEndsWithIt(t *testing.T) {
	a, _ := newAgent(t)
	left := make(chan struct{})
	a.h.Here = func(ctx context.Context, _ *ui.UI, _ ...string) error {
		go func() { <-ctx.Done(); close(left) }()
		return errors.New("its port is taken")
	}
	if a.here("serve", "serve") == nil {
		t.Fatal("a part that failed says it ended well")
	}
	select {
	case <-left:
	case <-time.After(10 * time.Second):
		t.Fatal("what it started goes on without it")
	}
	if a.ctx.Err() != nil {
		t.Fatal("the agent stopped with it")
	}
}

// A part that panics is a part that failed: said in its log, and the agent goes on.
func TestAnAlwaysOnPartThatPanicsFailsAlone(t *testing.T) {
	a, _ := newAgent(t)
	a.h.Here = func(context.Context, *ui.UI, ...string) error { panic("lost its way") }
	if err := a.here("serve", "serve"); err == nil || !strings.Contains(err.Error(), "lost its way") {
		t.Errorf("came back with %v", err)
	}
	if log, _ := os.ReadFile(filepath.Join(a.h.LogsDir(), "serve.log")); !strings.Contains(string(log), "lost its way") {
		t.Errorf("its log: %q", log)
	}
}

// A watchdog held for good is stopped, so the night's jobs still run after it.
func TestAgentStopsAWatchdogThatHangs(t *testing.T) {
	a, ran := newAgent(t)
	saved := watchdogLimit
	watchdogLimit = 2 * time.Second
	t.Cleanup(func() { watchdogLimit = saved })
	t.Setenv(agentCalls+"_SLOW", "watchdog")
	start := time.Now()
	a.watch(start)
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("the agent waited %s for it", took)
	}
	wantCalls(t, "held", ran(), "watchdog_--quiet")
	if a.ctx.Err() != nil {
		t.Error("the agent ended with it")
	}
}

// A night's job held for hours is left to end, with the watchdog running beside it; one that ends in time runs alone.
func TestAgentWatchesBesideALongNight(t *testing.T) {
	a, ran := newAgent(t)
	a.runWatched("backup", "backup", "--apply")
	wantCalls(t, "a quick backup", ran(), "backup_--apply")
	saved := watchAfter
	watchAfter = time.Second
	t.Cleanup(func() { watchAfter = saved })
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	a.ctx = ctx
	t.Setenv(agentCalls+"_SLOW", "backup")
	over := make(chan struct{})
	go func() { defer close(over); a.runWatched("backup", "backup", "--apply") }()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if data, _ := os.ReadFile(os.Getenv(agentCalls)); strings.Contains(string(data), "watchdog") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case <-over:
		t.Error("the backup was not left to end")
	default:
	}
	stop()
	<-over
	wantCalls(t, "a held backup", ran(), "backup_--apply", "watchdog_--quiet")
}

// The apps' start held by a Docker that stopped answering: the watchdog runs beside it all the same, and says so.
func TestAgentWatchesBesideAHeldStart(t *testing.T) {
	a, _ := newAgent(t)
	saved := watchAfter
	watchAfter = 500 * time.Millisecond
	t.Cleanup(func() { watchAfter = saved })
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	a.ctx = ctx
	t.Setenv(agentCalls+"_SLOW", "up")
	over := make(chan struct{})
	go func() { defer close(over); a.startApps() }()
	var calls string
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end) && !strings.Contains(calls, "watchdog --quiet"); time.Sleep(50 * time.Millisecond) {
		data, _ := os.ReadFile(os.Getenv(agentCalls))
		calls = string(data)
	}
	select {
	case <-over:
		t.Error("the start was not held")
	default:
	}
	stop()
	<-over
	if !strings.HasPrefix(calls, "up --apply") || !strings.Contains(calls, "watchdog --quiet") {
		t.Errorf("while the start was held, ran %q; want the watchdog beside it", calls)
	}
}
