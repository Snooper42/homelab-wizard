package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/crash"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/engine"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// sleptAfter is how late a minute's tick may come before the machine is
// taken to have slept (a closed lid, a sleeping Mac).
const sleptAfter = 3 * time.Minute

// watchDue says whether the watchdog runs now: every watchdogEvery, and at
// once after the machine slept (woke), rather than at its next run. Both
// are counted on the wall clock: Go's monotonic clock stops while the
// machine sleeps on macOS and Linux, so after a night asleep the watchdog
// would otherwise wait 15 more minutes of being awake.
func watchDue(now, lastWatch, lastTick time.Time) (due, woke bool) {
	wall := func(a, b time.Time) time.Duration { return a.Round(0).Sub(b.Round(0)) }
	woke = !lastTick.IsZero() && wall(now, lastTick) > sleptAfter
	due = lastWatch.IsZero() || woke || wall(now, lastWatch) >= watchdogEvery
	return due, woke
}

// The agent's timetable: the watchdog every 15 minutes, the backup daily
// at backupHour:backupMinute, the nightly updates at WATCHTOWER_
// SCHEDULE's hour (4:00 unless changed), and the backups' check on Sundays
// from verifyHour, each at the first chance after if the machine was
// asleep or off then: the backup first.
const (
	watchdogEvery = 15 * time.Minute
	backupHour    = 3
	backupMinute  = 30
)

// agent is the one background job: it starts the apps after login, keeps
// the machine awake on power, serves the phone companion, runs the
// watchdog, the nightly backup, and the nightly updates. One login item instead of five; each
// part still runs as its own process, with its own log, so one failing
// leaves the others running.
func (h *homelab) agent(ctx context.Context, args []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := h.makeLogsDir(); err != nil {
		return err
	}
	if slices.Contains(args, "--login-item") {
		// Started by macOS as the app's login item (SMAppService), from a
		// plist fixed when the app was built: no log file, and launchd's
		// short PATH. The agent opens its own log and finds the runtime.
		f, err := openJobLog(h.logsDir(), "agent", jobLogLimit)
		if err != nil {
			return err
		}
		defer f.Close()
		h.ui.Out, os.Stdout, os.Stderr = f, f, f
		home, _ := os.UserHomeDir()
		os.Setenv("PATH", h.host.JobPath(home)+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else {
		// Started from a plist written by an older version, whose PATH lacks
		// folders JobPath has since gained (Docker Desktop's ~/.docker/bin,
		// where its credential helper is): they are added after its own, so
		// the agent pulls images without homelab schedule install again.
		home, _ := os.UserHomeDir()
		os.Setenv("PATH", mergePath(os.Getenv("PATH"), h.host.JobPath(home)))
	}
	// A crash here goes to scripts/logs/crash-<date>.log (internal/crash).
	if err := crash.Watch(h.logsDir(), "agent", version); err != nil {
		h.ui.Warn("agent: no crash log: %v", err)
	}
	run := func(name string, args ...string) error {
		f, err := openJobLog(h.logsDir(), name, jobLogLimit)
		if err != nil {
			return err
		}
		defer f.Close()
		fmt.Fprintf(f, "\n== %s\n", time.Now().Format(time.RFC3339))
		c := procattr.Hide(exec.CommandContext(ctx, self, args...))
		c.Dir, c.Stdout, c.Stderr = h.root, f, f
		return c.Run()
	}
	var wg sync.WaitGroup
	// Always-on parts come back a minute after failing; one that exits
	// cleanly was switched off in .env, and is looked at again later.
	always := func(name string, args ...string) {
		defer wg.Done()
		for ctx.Err() == nil {
			wait := time.Minute
			if run(name, args...) == nil {
				wait = watchdogEvery
			}
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
		}
	}
	wg.Add(4)
	go always("awake", "awake")
	go always("serve", "serve")
	// The DNS relay (homelab adguard relay on): off, it ends at once and is
	// looked at again in 15 minutes.
	go always("dnsrelay", "adguard", "relay")
	// The engine for the app and the menu bar item: status and changes,
	// and Status's cards, read once for the window and the phone.
	go func() {
		defer wg.Done()
		cards := core.Cards(h.root)
		cards["week"] = func(ctx context.Context) (any, error) {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			title, body, problems := h.weekly(ctx)
			return map[string]any{"title": title, "body": body, "problems": problems}, nil
		}
		srv := &engine.Server{Root: h.root, Cards: cards,
			Status: func(ctx context.Context) (api.Status, error) { return core.Status(ctx, h.root) },
			Now:    func(ctx context.Context) (api.Status, error) { return core.StatusHere(ctx, h.root) }}
		if err := srv.Serve(ctx); err != nil && !errors.Is(err, engine.ErrServed) {
			h.ui.Warn("agent: serving the engine: %v", err)
		}
	}()
	startTrayHelper(self)
	state := filepath.Join(h.logsDir(), "agent.json")
	if _, err := os.Stat(state); err != nil {
		// Counting starts now: the first backup is tonight's, not one at once.
		_ = saveAgentState(state, agentState{LastBackup: time.Now(), LastUpdate: time.Now()})
	} else if s := loadAgentState(state); s.LastUpdate.IsZero() {
		// From a version that left the updates to Watchtower: tonight's
		// is the first.
		s.LastUpdate = time.Now()
		_ = saveAgentState(state, s)
	}
	h.ui.Info("agent: starting the apps")
	// What homelab quit stopped first: up starts only the baseline. With
	// the runtime not up yet, again once up has waited for it.
	restarted := func() {
		if n, err := h.startStopped(ctx); err != nil {
			h.ui.Warn("agent: the apps homelab quit stopped: %v", err)
		} else if n > 0 {
			h.ui.OK("agent: started %d containers homelab quit stopped", n)
		}
	}
	restarted()
	_ = run("startup", "up", "--apply", "--wait-media", "15m")
	if h.quitted() {
		restarted()
	}
	lastWatch, lastTick := time.Time{}, time.Now()
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	// Tidy Up's minute (homelab media tick): the inbox, Tdarr's finished
	// work, and the 03:00 scrubber, beside the timetable, never holding it up.
	var tidying atomic.Bool
	// Sunday's check of the backups runs on its own too: it can take
	// minutes, and the watchdog's next run should not wait for it.
	var verifying atomic.Bool
	var verifyTried time.Time
	// A sample of what the apps use every 5 minutes, for Analytics (lane D, D2), beside the timetable too: docker
	// stats takes a second or two. A runtime that doesn't answer is said once, not every 5 minutes.
	var sampling, sampleFailed atomic.Bool
	var lastSample time.Time
	// AdGuard Home's DNS every minute, beside the timetable too: when it
	// stops answering, the watchdog runs at once rather than in up to 15
	// minutes, and restarts it on its second run (dnscheck.go).
	var probing, dnsEarly atomic.Bool
	var dns dnsWatch
	for {
		now := time.Now()
		if probing.CompareAndSwap(false, true) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer probing.Store(false)
				st, _ := checkDNS(ctx, h.envMap(), dns.answered)
				if dns.step(st) && ctx.Err() == nil {
					dnsEarly.Store(true)
				}
			}()
		}
		if tidying.CompareAndSwap(false, true) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer tidying.Store(false)
				_ = run("media", "media", "tick")
			}()
		}
		if usageDue(now, lastSample) && sampling.CompareAndSwap(false, true) {
			lastSample = now
			wg.Add(1)
			go func(at time.Time) {
				defer wg.Done()
				defer sampling.Store(false)
				if err := h.sampleUsage(ctx, at); err == nil {
					sampleFailed.Store(false)
				} else if !sampleFailed.Swap(true) && ctx.Err() == nil {
					h.ui.Warn("agent: no sample of what the apps use for Analytics: %v", err)
				}
			}(now)
		}
		early := dnsEarly.Swap(false)
		if due, woke := watchDue(now, lastWatch, lastTick); due || early {
			switch {
			case woke:
				h.ui.Info("agent: awake again: checking every app now")
			case early && !due:
				h.ui.Warn("agent: AdGuard Home is not answering DNS: checking every app now")
			}
			lastWatch = now
			_ = run("watchdog", "watchdog", "--quiet")
		}
		lastTick = now
		if s := loadAgentState(state); backupDue(now, s.LastBackup) {
			h.nightlyJob("backup", now)
			_ = run("backup", "backup", "--apply")
			s.LastBackup = now
			_ = saveAgentState(state, s)
		}
		env := h.envMap()
		if s := loadAgentState(state); updateDue(now, s.LastUpdate, env) {
			// Paused (Status, the menu): the night passes without one.
			if !updates.Paused(env) {
				h.nightlyJob("update", now)
				_ = run("update", "update", "--all", "--nightly", "--apply")
			}
			s.LastUpdate = now
			_ = saveAgentState(state, s)
		}
		if verifyDue(now, duplicati.LoadChecks(duplicati.CheckPath(h.root)).At) && now.Sub(verifyTried) > 6*time.Hour && verifying.CompareAndSwap(false, true) {
			verifyTried = now
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer verifying.Store(false)
				h.nightlyJob("backup-check", time.Now())
				_ = run("backup-check", "backup-check", "--quiet")
			}()
		}
		select {
		case <-ctx.Done():
			wg.Wait()
			return nil
		case <-tick.C:
		}
	}
}

// jobLogLimit is how large a job's log grows before its older half moves
// to <job>.1.log.
const jobLogLimit = 5 << 20

// openJobLog opens a job's log in dir for adding to. One that has reached
// limit is split first: its older half replaces <name>.1.log and the newer
// half stays, so a job keeps at most about one and a half times limit (the
// watchdog writes every 15 minutes, for as long as the homelab runs).
func openJobLog(dir, name string, limit int64) (*os.File, error) {
	path := filepath.Join(dir, name+".log")
	if fi, err := os.Stat(path); err == nil && fi.Size() >= limit {
		if err := splitLog(path, filepath.Join(dir, name+".1.log")); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

// splitLog moves the older half of path, up to a line's end, to older.
// Each file is written beside its place and renamed into it, so a split
// cut short leaves the old files as they were.
func splitLog(path, older string) error {
	data, err := lockedfile.Read(path)
	if err != nil {
		return err
	}
	cut := len(data) / 2
	if i := bytes.IndexByte(data[cut:], '\n'); i >= 0 {
		cut += i + 1
	}
	for _, f := range []struct {
		path string
		data []byte
	}{{older, data[:cut]}, {path, data[cut:]}} {
		// A temporary file of its own: two agents rotating one log at
		// once (one handing over to the next) don't trip on each other's.
		if err := lockedfile.Write(f.path, f.data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// backupDue reports whether the nightly backup should run now: it is past
// today's backup time and none ran since then.
func backupDue(now, last time.Time) bool { return dueAt(now, last, backupHour, backupMinute) }

// updateDue reports whether the nightly updates should run now: past
// today's time in WATCHTOWER_SCHEDULE and none since.
func updateDue(now, last time.Time, env map[string]string) bool {
	h, m := updates.At(env[updates.ScheduleKey])
	return dueAt(now, last, h, m)
}

// dueAt reports whether a daily job at hour:minute should run now: it is
// past today's time and it has not run since.
func dueAt(now, last time.Time, hour, minute int) bool {
	slot := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if now.Before(slot) {
		slot = slot.AddDate(0, 0, -1)
	}
	return last.Before(slot)
}

// agentState is what the agent remembers between logins.
type agentState struct {
	LastBackup time.Time `json:"lastBackup"`
	LastUpdate time.Time `json:"lastUpdate,omitzero"`
}

func loadAgentState(path string) agentState {
	var s agentState
	if data, err := lockedfile.Read(path); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

// saveAgentState replaces the note whole: one read half-written says no
// backup yet, and the backup would start at once.
func saveAgentState(path string, s agentState) error {
	data, _ := json.MarshalIndent(s, "", "  ")
	return lockedfile.Write(path, data, 0o600)
}

// mergePath is have's folders in their order, then each of more's that have
// lacks: nothing have finds first changes.
func mergePath(have, more string) string {
	dirs := filepath.SplitList(have)
	for _, d := range filepath.SplitList(more) {
		if d != "" && !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}
