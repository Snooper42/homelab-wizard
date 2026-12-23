package jobscmd

import (
	"context"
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
	if os.Args[1] == os.Getenv(agentCalls+"_FAIL") {
		os.Exit(1)
	}
	os.Exit(0)
}

// newAgent is an agent whose jobs are the stand-in's, and what they were asked since the last look.
func newAgent(t *testing.T, env ...string) (*agentRun, func() []string) {
	t.Helper()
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
	a.checkLinks(sunday)
	wantCalls(t, "Sunday 05:00", ran(), "links_check_--apply")
	a.checkLinks(sunday.Add(time.Minute))
	wantCalls(t, "a minute on", ran())
	if s := loadAgentState(a.state); !s.LastLinks.Equal(sunday) || !s.LastBackup.Equal(backup) {
		t.Errorf("remembered %+v", s)
	}
	a.fileLinks(sunday)
	wantCalls(t, "filing", ran(), "links_file")
	a.fileLinks(sunday.Add(4 * time.Minute))
	wantCalls(t, "4 minutes on", ran())
	a.fileLinks(sunday.Add(5 * time.Minute))
	wantCalls(t, "5 minutes on", ran(), "links_file")
	if err := wiring.SaveBest(wiring.BestPath(a.h.Root), wiring.Best{On: true}); err != nil {
		t.Fatal(err)
	}
	a.fileLinks(sunday.Add(6 * time.Minute))
	wantCalls(t, "best versions on", ran(), "links_best")
}

// A job still running is not started again beside itself.
func TestAgentRunsEachJobOnce(t *testing.T) {
	a, ran := newAgent(t)
	a.tidying.Store(true)
	a.tidy()
	a.filingLinks.Store(true)
	a.fileLinks(time.Now())
	wantCalls(t, "both running", ran())
	a.tidying.Store(false)
	a.tidy()
	wantCalls(t, "tidying done", ran(), "media_tick")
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
	a.wg.Add(1)
	go a.always("serve", "serve")
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if data, _ := os.ReadFile(os.Getenv(agentCalls)); len(data) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	wantCalls(t, "stopped", ran(), "serve")
}
