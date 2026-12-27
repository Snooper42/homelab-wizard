package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
)

// agentLabel is the background agent's launchd label.
const agentLabel = "com.homelab.agent"

// The agent as the app's login item: on a Mac with macOS 13 or later, the
// app registers it through SMAppService (its plist inside the app, in
// Contents/Library/LaunchAgents), so System Settings › Login Items lists it
// as Homelab Wizard instead of a bare "homelab", which an ad-hoc-signed
// launchd job gets. Where that cannot be done, the launchd job stays.

// agentJobs is what switching needs of launchd (schedule.Launchd).
type agentJobs interface {
	Status(label string) schedule.Status
	Remove(label string) error
	Enable(label string)
}

// loginItem switches the agent from its launchd job to the login item.
type loginItem struct {
	jobs     agentJobs
	state    func() int          // SMAppService's state (loginItemState)
	set      func(on bool) error // register or unregister (loginItemSet)
	fallback func() error        // the launchd job again (homelab schedule install)
}

// use makes the agent the login item when its launchd job runs it now,
// and says what happened ("" when there was nothing to do). A login item
// that does not end up enabled (an error, or one waiting for approval in
// System Settings) is taken back, and the launchd job installed again, so
// the homelab is never left without its agent.
func (li loginItem) use() string {
	// macOS says "not found" for a login item it has never seen, until its
	// first register, so that one is tried too (useLoginItem has checked
	// this build carries its plist); one still not enabled after it falls
	// back to the launchd job below.
	switch li.state() {
	case itemEnabled, itemNone:
		return "" // done already, or macOS 12
	case itemRequiresApproval:
		_ = li.set(false)
		if err := li.fallback(); err != nil {
			return "waiting for approval; the launchd job could not come back: " + err.Error()
		}
		return "waiting for approval: the launchd job again"
	}
	// Only once the jobs are installed (Setup does that) and the agent is
	// not stopped by Quit.
	if !li.jobs.Status(agentLabel).Loaded {
		return ""
	}
	if err := li.jobs.Remove(agentLabel); err != nil {
		return "the launchd job stays: " + err.Error()
	}
	li.jobs.Enable(agentLabel)
	err := li.set(true)
	if err == nil && li.state() == itemEnabled {
		return "registered"
	}
	_ = li.set(false)
	why := "not enabled"
	if err != nil {
		why = err.Error()
	}
	if ferr := li.fallback(); ferr != nil {
		return why + "; the launchd job could not come back: " + ferr.Error()
	}
	return why + ": the launchd job again"
}

// loginItemNote is what the app remembers of its last try, so it tries
// once per build.
type loginItemNote struct {
	Version string    `json:"version"`
	Result  string    `json:"result"`
	At      time.Time `json:"at"`
}

func loginItemNotePath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Homelab Wizard", "login-item.json")
}

// bundledLoginItem reports whether this build carries the login item's
// plist (a release; not wails dev).
func bundledLoginItem() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return fileExists(filepath.Join(filepath.Dir(exe), "..", "Library", "LaunchAgents", schedule.LoginItemPlist))
}

// useLoginItem tries the login item once per build, on a Mac whose build
// carries it.
func (a *App) useLoginItem() {
	if li, ok := a.loginItem(); ok {
		a.loginItemTurn.Lock()
		defer a.loginItemTurn.Unlock()
		li.once(loginItemNotePath(), version)
	}
}

// loginItemFirst is first, on such a Mac.
func (a *App) loginItemFirst() {
	if li, ok := a.loginItem(); ok {
		li.first()
	}
}

// loginItem is this Mac's, false where the build carries none.
func (a *App) loginItem() (loginItem, bool) {
	if !bundledLoginItem() {
		return loginItem{}, false
	}
	l, err := schedule.For(host.Current())
	if err != nil {
		return loginItem{}, false
	}
	ld, ok := l.(schedule.Launchd)
	if !ok {
		return loginItem{}, false
	}
	return loginItem{jobs: ld, state: loginItemState, set: loginItemSet,
		fallback: func() error { return core.CLI(a.root, "schedule", "install", "--apply").Run() }}, true
}

// first makes the agent the login item before the jobs are installed, on a
// Mac that has none yet: macOS then lists Homelab Wizard with its icon from
// the start, in place of a bare "homelab" until the app's next start. The
// jobs' install then finds the agent loaded, and adds no launchd job of its
// own. One that does not end up enabled is taken back, and the install goes
// on with its launchd job.
func (li loginItem) first() bool {
	if s := li.state(); s != itemNotRegistered && s != itemNotFound {
		return s == itemEnabled
	}
	if s := li.jobs.Status(agentLabel); s.Installed || s.Loaded {
		return false // there already: use moves it
	}
	li.jobs.Enable(agentLabel)
	if li.set(true) == nil && li.state() == itemEnabled {
		return true
	}
	_ = li.set(false)
	return false
}

// LoginItemOff reports whether the agent runs as a bare launchd job, which
// Login Items lists as a black "homelab", on a Mac whose app could run it as
// Homelab Wizard: it is switched off in that list (the owner's Mac, Dec 26).
// Only once this build has tried: an update's first start moves it over by
// itself, and Home would say it is off meanwhile.
func (a *App) LoginItemOff() bool {
	li, ok := a.loginItem()
	return ok && triedLoginItem(loginItemNotePath(), version) && li.off()
}

// triedLoginItem is whether this build has tried it, by its note.
func triedLoginItem(path, build string) bool { return readLoginItemNote(path).Version == build }

func readLoginItemNote(path string) loginItemNote {
	var note loginItemNote
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &note)
	}
	return note
}

func (li loginItem) off() bool {
	s := li.state()
	return s != itemEnabled && s != itemNone && li.jobs.Status(agentLabel).Loaded
}

// UseLoginItem tries it now, not only once per version, and reports whether
// Homelab Wizard has it. Where macOS still refuses, show opens the list it is
// switched on in.
func (a *App) UseLoginItem(show bool) (bool, error) {
	li, ok := a.loginItem()
	if !ok {
		return false, errors.New("Login Items are the Mac app's")
	}
	a.loginItemTurn.Lock()
	defer a.loginItemTurn.Unlock()
	if li.now(loginItemNotePath(), version) {
		return true, nil
	}
	if show {
		loginItemsOpen()
	}
	// Never left without its agent: the launchd job is back, or this says so.
	if !li.jobs.Status(agentLabel).Loaded {
		return false, errors.New("the background helper isn't running: open Setup and start it")
	}
	return false, nil
}

// now moves the agent over if macOS allows it, and notes how it went.
func (li loginItem) now(path, build string) bool {
	if li.state() == itemRequiresApproval {
		_ = li.set(false) // a try from before; the launchd job runs the agent
	}
	li.try(path, build)
	return li.state() == itemEnabled
}

// once tries the login item once per build, noting the result at path;
// one waiting for approval is tried again at each start.
func (li loginItem) once(path, build string) string {
	note := readLoginItemNote(path)
	if note.Version == build && li.state() != itemRequiresApproval {
		return ""
	}
	return li.try(path, build)
}

// try is use, with its result noted at path.
func (li loginItem) try(path, build string) string {
	result := li.use()
	if result == "" || path == "" {
		return result
	}
	data, _ := json.MarshalIndent(loginItemNote{Version: build, Result: result, At: time.Now()}, "", "  ")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, data, 0o644)
	return result
}
