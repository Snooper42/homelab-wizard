package jobscmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/crash"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/engine"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/secondcopy"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/updates"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// sleptAfter is how late a minute's tick may come before the machine is
// taken to have slept (a closed lid, a sleeping Mac).
const sleptAfter = 3 * time.Minute

// WatchDue says whether the watchdog runs now: every WatchdogEvery, and at
// once after the machine slept (woke), rather than at its next run. Both
// are counted on the wall clock: Go's monotonic clock stops while the
// machine sleeps on macOS and Linux, so after a night asleep the watchdog
// would otherwise wait 15 more minutes of being awake.
func WatchDue(now, lastWatch, lastTick time.Time) (due, woke bool) {
	wall := func(a, b time.Time) time.Duration { return a.Round(0).Sub(b.Round(0)) }
	woke = !lastTick.IsZero() && wall(now, lastTick) > sleptAfter
	due = lastWatch.IsZero() || woke || wall(now, lastWatch) >= WatchdogEvery
	return due, woke
}

// The agent's timetable: the watchdog every 15 minutes, the backup daily
// at backupHour:backupMinute, the nightly updates at WATCHTOWER_
// SCHEDULE's hour (4:00 unless changed), and the backups' check on Sundays
// from verifyHour, each at the first chance after if the machine was
// asleep or off then: the backup first.
const (
	WatchdogEvery = 15 * time.Minute
	backupHour    = 3
	backupMinute  = 30
)

// Agent is the one background job: it starts the apps after login, keeps
// the machine awake on power, serves the phone companion, runs the
// watchdog, the nightly backup, and the nightly updates. One login item and
// one program that is always there: what runs all the time runs inside it,
// each part with its own log, and one that fails is started again. So does what
// it looks at every minute (Library's tick, requests, Decypharr's links): a
// program started and ended each time was a second homelab in the machine's own
// list. A job (the watchdog, a backup, one of Library's) still runs as its own
// process, and ends.
func (h *Cmd) Agent(ctx context.Context, args []string) error {
	self, err := cli.Program()
	if err != nil {
		return err
	}
	if err := h.MakeLogsDir(); err != nil {
		return err
	}
	a := &agentRun{h: h, ctx: ctx, self: self}
	if slices.Contains(args, "--login-item") {
		f, err := a.loginItem()
		if err != nil {
			return err
		}
		defer f.Close()
	} else {
		a.olderPlist()
	}
	// A crash here goes to scripts/logs/crash-<date>.log (internal/crash).
	if err := crash.Watch(h.LogsDir(), "agent", cli.Version); err != nil {
		h.UI.Warn("agent: no crash log: %v", err)
	}
	a.startAlwaysOn()
	if !MenuBar {
		startTrayHelper(self)
	}
	a.state = filepath.Join(h.LogsDir(), "agent.json")
	a.startState()
	a.startApps()
	return a.timetable()
}

// MenuBar is that this program shows the menu bar item itself (the Mac
// app's own agent; cmd/homelab sets it), so no helper is started for it.
var MenuBar bool

// agentRun is one agent: what its parts share, and the timetable's state
// (what runs beside it now, and when each last ran).
type agentRun struct {
	h    *Cmd
	ctx  context.Context
	self string
	wg   sync.WaitGroup
	// state is agent.json: when the last backup and update ran; noting is
	// held while one of them changes it (remember).
	state  string
	noting sync.Mutex
	// waiting is that a job is due and Docker doesn't answer: said once.
	waiting bool

	lastWatch, lastTick time.Time
	// Tidy Up's minute (homelab media tick): the inbox, Tdarr's finished
	// work, and the 03:00 scrubber, beside the timetable, never holding it up.
	tidying atomic.Bool
	// What's asked for in Seerr is handed over beside Library's minute, which waits for its jobs.
	handing atomic.Bool
	// Sunday's check of the backups runs on its own too: it can take
	// minutes, and the watchdog's next run should not wait for it.
	verifying   atomic.Bool
	verifyTried time.Time
	// Decypharr's links, at 05:00 on Sunday or each day (internal/links), beside the
	// timetable too: TorBox's list can take a while to read.
	checkingLinks atomic.Bool
	// The library's copy on another drive, hours long the first time.
	copying atomic.Bool
	// Decypharr's finished grabs, filed every few minutes (homelab links
	// file), beside the timetable too.
	filingLinks atomic.Bool
	lastFile    time.Time
	// The bank's daily read into Finances, beside the timetable too.
	readingBank atomic.Bool
	// A sample of what the apps use every 5 minutes, for Analytics (lane D, D2), beside the timetable too: docker
	// stats takes a second or two. A runtime that doesn't answer is said once, not every 5 minutes.
	sampling, sampleFailed atomic.Bool
	lastSample             time.Time
	// AdGuard Home's DNS every minute, beside the timetable too: when it
	// stops answering, the watchdog runs at once rather than in up to 15
	// minutes, and restarts it on its second run (dnscheck.go).
	probing, dnsEarly atomic.Bool
	// The apps' containers and the watched addresses every minute, beside the
	// timetable too, so what stops is alerted about in minutes (glance.go).
	glancing atomic.Bool
	looks    looks
	dns      domaincmd.DNSWatch
}

// loginItem is the agent started by macOS as the app's login item
// (SMAppService), from a plist fixed when the app was built: no log file,
// and launchd's short PATH. The agent opens its own log, which the caller
// closes, and finds the runtime.
func (a *agentRun) loginItem() (*os.File, error) {
	f, err := cli.OpenJobLog(a.h.LogsDir(), "agent", cli.JobLogLimit)
	if err != nil {
		return nil, err
	}
	a.h.UI.Out, os.Stdout, os.Stderr = f, f, f
	home, _ := os.UserHomeDir()
	os.Setenv("PATH", a.h.Host.JobPath(home)+string(os.PathListSeparator)+os.Getenv("PATH"))
	// macOS starts it in /; the parts that run in it expect the homelab folder.
	if err := os.Chdir(a.h.Root); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// olderPlist is the agent started from a plist written by an older
// version, whose PATH lacks folders JobPath has since gained (Docker
// Desktop's ~/.docker/bin, where its credential helper is): they are added
// after its own, so the agent pulls images without homelab schedule
// install again.
func (a *agentRun) olderPlist() {
	home, _ := os.UserHomeDir()
	os.Setenv("PATH", cli.MergePath(os.Getenv("PATH"), a.h.Host.JobPath(home)))
}

// run runs homelab with args as its own process, into the job log name.
func (a *agentRun) run(name string, args ...string) error {
	return a.runIn(a.ctx, name, args...)
}

// watchdogLimit is far past any watchdog run, one that rolls an update back
// included. The timetable waits for it, so one held for good (by a Docker that
// stopped answering halfway) would be the last check, and the last backup.
var watchdogLimit = time.Hour

// runFor is run, stopped after limit: context.DeadlineExceeded then.
func (a *agentRun) runFor(limit time.Duration, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(a.ctx, limit)
	defer cancel()
	err := a.runIn(ctx, name, args...)
	if err != nil && a.ctx.Err() == nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (a *agentRun) runIn(ctx context.Context, name string, args ...string) error {
	f, err := cli.OpenJobLog(a.h.LogsDir(), name, cli.JobLogLimit)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintf(f, "\n== %s\n", time.Now().Format(time.RFC3339))
	c := procattr.Hide(exec.CommandContext(ctx, a.self, args...))
	c.Dir, c.Stdout, c.Stderr = a.h.Root, f, f
	return c.Run()
}

// watchAfter is how long a job the timetable waits for may run before the watchdog runs beside
// it: past what one takes, so one held by a Docker that stopped answering
// halfway doesn't keep that from being said. The job itself is left to end:
// stopped halfway, it could leave an app stopped.
var watchAfter = 2 * time.Hour

// runWatched is run for a job the timetable waits for: a night's, or the
// apps' start.
func (a *agentRun) runWatched(name string, args ...string) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = a.run(name, args...)
	}()
	for wait := watchAfter; ; wait = min(WatchdogEvery, watchAfter) {
		select {
		case <-done:
			return
		case <-time.After(wait):
			now := time.Now()
			a.lastTick = now // held up here, not asleep
			a.watch(now)
		}
	}
}

// here is run in this process (Cmd.Here): the parts that run all the time
// are the agent itself, so the machine's own list of programs has one
// homelab, not one for each. A panic in one is said in its log, and it is
// started again as any that failed. What it left running beside itself ends
// with it, or each new start would add to it.
func (a *agentRun) here(name string, args ...string) (err error) {
	f, err := cli.OpenJobLog(a.h.LogsDir(), name, cli.JobLogLimit)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintf(f, "\n== %s\n", time.Now().Format(time.RFC3339))
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(f, "%v\n%s\n", p, debug.Stack())
			err = fmt.Errorf("%s: %v", name, p)
		}
	}()
	ctx, stop := context.WithCancel(a.ctx)
	defer stop()
	return a.h.Here(ctx, &ui.UI{Out: f, In: bufio.NewReader(strings.NewReader(""))}, args...)
}

// always runs an always-on part: it comes back a minute after failing; one
// that exits cleanly was switched off in .env, and is looked at again later.
func (a *agentRun) always(name string, args ...string) {
	defer a.wg.Done()
	for a.ctx.Err() == nil {
		wait := time.Minute
		if a.here(name, args...) == nil {
			wait = WatchdogEvery
		}
		select {
		case <-a.ctx.Done():
		case <-time.After(wait):
		}
	}
}

func (a *agentRun) startAlwaysOn() {
	a.wg.Add(5)
	go a.always("awake", "awake")
	go a.always("serve", "serve")
	// The DNS relay (homelab adguard relay on): off, it ends at once and is
	// looked at again in 15 minutes.
	go a.always("dnsrelay", "adguard", "relay")
	go a.serveEngine()
	go a.wakeByAddress()
}

// serveEngine serves the app and the menu bar item: status and changes, and
// Status's cards, read once for the window and the phone.
func (a *agentRun) serveEngine() {
	h, ctx := a.h, a.ctx
	defer a.wg.Done()
	cards := core.Cards(h.Root)
	cards["week"] = func(ctx context.Context) (any, error) {
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		title, body, problems := h.weekly(ctx)
		return map[string]any{"title": title, "body": body, "problems": problems}, nil
	}
	srv := &engine.Server{Root: h.Root, Cards: cards,
		Status: func(ctx context.Context) (api.Status, error) { return core.Status(ctx, h.Root) },
		Now:    func(ctx context.Context) (api.Status, error) { return core.StatusHere(ctx, h.Root) }}
	if err := srv.Serve(ctx); err != nil && !errors.Is(err, engine.ErrServed) {
		h.UI.Warn("agent: serving the engine: %v", err)
	}
}

func (a *agentRun) startState() {
	if _, err := os.Stat(a.state); err != nil {
		// Counting starts now: the first backup is tonight's, not one at once.
		_ = saveAgentState(a.state, agentState{LastBackup: time.Now(), LastUpdate: time.Now()})
	} else if s := loadAgentState(a.state); s.LastUpdate.IsZero() {
		// From a version that left the updates to Watchtower: tonight's
		// is the first.
		s.LastUpdate = time.Now()
		_ = saveAgentState(a.state, s)
	}
}

func (a *agentRun) startApps() {
	h := a.h
	h.UI.Info("agent: starting the apps")
	// What homelab quit stopped first: up starts only the baseline. With
	// the runtime not up yet, again once up has waited for it.
	a.restarted()
	a.runWatched("startup", "up", "--apply", "--wait-media", "15m")
	if h.Quitted() {
		a.restarted()
	}
}

func (a *agentRun) restarted() {
	if n, err := a.h.startStopped(a.ctx); err != nil {
		a.h.UI.Warn("agent: the apps homelab quit stopped: %v", err)
	} else if n > 0 {
		a.h.UI.OK("agent: started %d containers homelab quit stopped", n)
	}
}

// timetable runs every minute until the agent is stopped, then waits for
// what runs beside it.
func (a *agentRun) timetable() error {
	a.lastWatch, a.lastTick = time.Time{}, time.Now()
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		now := time.Now()
		a.probeDNS()
		a.glance(now)
		a.tidy()
		a.sample(now)
		a.watch(now)
		a.nightly(now)
		a.verify(now)
		a.checkLinks(now)
		a.secondCopy(now)
		a.fileLinks(now)
		a.readBank(now)
		select {
		case <-a.ctx.Done():
			a.wg.Wait()
			return nil
		case <-tick.C:
		}
	}
}

func (a *agentRun) probeDNS() {
	if a.probing.CompareAndSwap(false, true) {
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			defer a.probing.Store(false)
			st, _ := domaincmd.CheckDNS(a.ctx, a.h.EnvMap(), a.dns.Answered)
			if a.dns.Step(st) && a.ctx.Err() == nil {
				a.dnsEarly.Store(true)
			}
		}()
	}
}

func (a *agentRun) tidy() {
	if a.handing.CompareAndSwap(false, true) {
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			defer a.handing.Store(false)
			_ = a.here("requests", "media", "requests")
		}()
	}
	if a.tidying.CompareAndSwap(false, true) {
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			defer a.tidying.Store(false)
			_ = a.here("media", "media", "tick", "--inside")
		}()
	}
}

func (a *agentRun) sample(now time.Time) {
	if usageDue(now, a.lastSample) && a.sampling.CompareAndSwap(false, true) {
		a.lastSample = now
		a.wg.Add(1)
		go func(at time.Time) {
			defer a.wg.Done()
			defer a.sampling.Store(false)
			if err := a.h.sampleUsage(a.ctx, at); err == nil {
				a.sampleFailed.Store(false)
			} else if !a.sampleFailed.Swap(true) && a.ctx.Err() == nil {
				a.h.UI.Warn("agent: no sample of what the apps use for Analytics: %v", err)
			}
		}(now)
	}
}

func (a *agentRun) watch(now time.Time) {
	early := a.dnsEarly.Swap(false)
	if due, woke := WatchDue(now, a.lastWatch, a.lastTick); due || early {
		switch {
		case woke:
			a.h.UI.Info("agent: awake again: checking every app now")
		case early && !due:
			a.h.UI.Warn("agent: AdGuard Home is not answering DNS: checking every app now")
		}
		a.lastWatch = now
		if errors.Is(a.runFor(watchdogLimit, "watchdog", "watchdog", "--quiet"), context.DeadlineExceeded) {
			a.h.UI.Warn("agent: the watchdog took over %s, so it was stopped", watchdogLimit)
		}
	}
	a.lastTick = now
}

// nightly runs the backup, then the updates, when each is due. One that
// can't run at all yet (Docker doesn't answer), or that ended because the
// agent did (this machine restarting, the app updating itself), is still
// due: counted as done, that night would have no backup.
func (a *agentRun) nightly(now time.Time) {
	h := a.h
	if BackupDue(now, loadAgentState(a.state).LastBackup) {
		if !a.dockerAnswers("nightly backup") {
			return // the updates wait too: the copy of the data comes first
		}
		h.nightlyJob("backup", now)
		a.runWatched("backup", "backup", "--apply")
		if a.ctx.Err() != nil {
			return
		}
		a.remember(func(s *agentState) { s.LastBackup = now })
	}
	env := h.EnvMap()
	if UpdateDue(now, loadAgentState(a.state).LastUpdate, env) {
		// Paused (Status, the menu): the night passes without one.
		if !updates.Paused(env) {
			if !a.dockerAnswers("nightly updates") {
				return
			}
			h.nightlyJob("update", now)
			a.runWatched("update", "update", "--all", "--nightly", "--apply")
			if a.ctx.Err() != nil {
				return
			}
		}
		a.remember(func(s *agentState) { s.LastUpdate = now })
	}
}

// dockerAnswers says whether a job that is due can run now; when it can't, the
// next minute asks again.
func (a *agentRun) dockerAnswers(job string) bool {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	client, err := docker.New()
	if err == nil {
		_, err = client.Info(ctx)
	}
	if err != nil && !a.waiting {
		a.h.UI.Warn("agent: the %s: waiting until %s answers", job, a.h.Host.Runtime)
	}
	a.waiting = err != nil
	return err == nil
}

// remember changes the note as it is now: another job may have changed it
// while this one ran.
func (a *agentRun) remember(change func(*agentState)) {
	a.noting.Lock()
	defer a.noting.Unlock()
	s := loadAgentState(a.state)
	change(&s)
	_ = saveAgentState(a.state, s)
}

func (a *agentRun) verify(now time.Time) {
	if backupcmd.VerifyDue(now, duplicati.LoadChecks(duplicati.CheckPath(a.h.Root)).At) && now.Sub(a.verifyTried) > 6*time.Hour && a.verifying.CompareAndSwap(false, true) {
		a.verifyTried = now
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			defer a.verifying.Store(false)
			a.h.nightlyJob("backup-check", time.Now())
			_ = a.run("backup-check", "backup-check", "--quiet")
		}()
	}
}

// checkLinks runs homelab links check --apply once a week, or once a day
// with the best versions on, which renew what TorBox dropped; with no
// Decypharr in the homelab it says so and changes nothing. Like the night's
// jobs, one that can't run yet or is cut short is still due.
func (a *agentRun) checkLinks(now time.Time) {
	daily := wiring.LoadBest(wiring.BestPath(a.h.Root)).On
	if !links.Due(now, loadAgentState(a.state).LastLinks, daily) || a.checkingLinks.Load() || !a.dockerAnswers("links check") || !a.checkingLinks.CompareAndSwap(false, true) {
		return
	}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer a.checkingLinks.Store(false)
		_ = a.run("links", "links", "check", "--apply")
		if a.ctx.Err() != nil {
			return
		}
		a.remember(func(s *agentState) { s.LastLinks = now })
	}()
}

// secondCopy makes the library's copy on another drive once a night, when one
// is set up. It carries on from where it was cut short.
func (a *agentRun) secondCopy(now time.Time) {
	if a.copying.Load() || !secondcopy.Load(a.h.Root).Due(now) || !a.copying.CompareAndSwap(false, true) {
		return
	}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer a.copying.Store(false)
		_ = a.run("second-copy", "second-copy", "run")
	}()
}

// fileEvery is how often Decypharr's finished grabs are filed.
const fileEvery = 5 * time.Minute

// fileLinks runs homelab links file every fileEvery; with no Decypharr in
// the homelab it does nothing. With the best versions on (homelab links
// best --on) it runs that every minute instead, which files too: the two
// keep one record, so they never run at once.
func (a *agentRun) fileLinks(now time.Time) {
	job, every := []string{"links", "file"}, fileEvery
	if wiring.LoadBest(wiring.BestPath(a.h.Root)).On {
		job, every = []string{"links", "best"}, 0
	}
	if now.Sub(a.lastFile) < every || !a.filingLinks.CompareAndSwap(false, true) {
		return
	}
	a.lastFile = now
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer a.filingLinks.Store(false)
		_ = a.here("links-file", job...)
	}()
}

// readBank reads the household's bank into Finances once a day, when one is
// connected (homelab finances bank; internal/banksync picks the time) and
// Finances is on.
func (a *agentRun) readBank(now time.Time) {
	if !a.readingBank.CompareAndSwap(false, true) {
		return
	}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer a.readingBank.Store(false)
		if core.SectionOn(a.h.EnvMap(), core.ShowFinancesKey) && banksync.Due(a.h.Root, banksync.BanksOf(a.h.EnvMap()), now) {
			_ = a.run("finances-bank", "finances", "bank", "--apply")
		}
	}()
}

// BackupDue reports whether the nightly backup should run now: it is past
// today's backup time and none ran since then.
func BackupDue(now, last time.Time) bool { return dueAt(now, last, backupHour, backupMinute) }

// UpdateDue reports whether the nightly updates should run now: past
// today's time in WATCHTOWER_SCHEDULE and none since.
func UpdateDue(now, last time.Time, env map[string]string) bool {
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
	LastLinks  time.Time `json:"lastLinks,omitzero"`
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
