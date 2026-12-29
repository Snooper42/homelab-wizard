package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
)

// agentLabel is the background agent's launchd label.
const agentLabel = "com.homelab.agent"

// Login Items lists Homelab Wizard once, by its name and with its icon: the app opens itself at login (SMAppService's
// main app, macOS 13 and later) and starts the agent's launchd job, whose plist is kept out of LaunchAgents
// (schedule.UseSession), then leaves. A job in LaunchAgents is listed as a black "homelab". A helper of the app's own
// (agentServiceWithPlistName) macOS refuses without a Developer ID, "Operation not permitted", on every Mac (the
// owner's, Dec 27; GitHub's, Dec 28): one it did take before stays.

// agentJobs is what switching needs of launchd (schedule.Launchd).
type agentJobs interface {
	Status(label string) schedule.Status
	FromApp(label string) bool
	InSession(label string) bool
	UseSession(label string) error
}

// loginItem makes Homelab Wizard what opens at login.
type loginItem struct {
	jobs  agentJobs
	state func() int          // the app at login (openAtLoginState)
	set   func(on bool) error // openAtLoginSet
	// helper takes back an item of the kind macOS refuses, which would keep a row of its own.
	helper func()
}

// on is whether Login Items has the app, and it starts the agent.
func (li loginItem) on() bool {
	return li.jobs.FromApp(agentLabel) || li.state() == itemEnabled && li.jobs.InSession(agentLabel)
}

// use has the app open at login in place of the job in LaunchAgents, and says what happened ("" when there was nothing
// to do). The agent runs on through it, and where macOS says no its job stays where it is.
func (li loginItem) use() string {
	if li.state() == itemNone || !li.jobs.Status(agentLabel).Loaded || li.on() {
		return "" // macOS 12, before Setup installs the jobs, or done already
	}
	var err error
	if li.state() != itemEnabled { // switched on in the list since
		err = li.set(true)
	}
	switch s := li.state(); {
	case s == itemEnabled:
	case s == itemRequiresApproval:
		return "waiting for approval"
	case err != nil:
		return err.Error()
	default:
		return "not enabled"
	}
	li.helper()
	if err := li.jobs.UseSession(agentLabel); err != nil {
		return "the job stays in LaunchAgents: " + err.Error()
	}
	return "registered"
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
		li.dropAlone()
		li.once(loginItemNotePath(), version)
	}
}

// dropAlone takes the app out of Login Items where there is no agent to start (the jobs were removed): it would only
// open its window at each login.
func (li loginItem) dropAlone() {
	if s := li.jobs.Status(agentLabel); li.state() == itemEnabled && !s.Installed && !s.Loaded {
		_ = li.set(false)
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
	return loginItem{jobs: ld, state: openAtLoginState, set: openAtLoginSet, helper: func() {
		if s := loginItemState(); s == itemEnabled || s == itemRequiresApproval {
			_ = loginItemSet(false)
		}
	}}, true
}

// first has the app open at login before the jobs are installed, on a Mac that has none yet: their install then keeps
// the agent's plist out of LaunchAgents, and macOS lists Homelab Wizard with its icon from the start.
func (li loginItem) first() bool {
	if s := li.jobs.Status(agentLabel); li.state() == itemNone || s.Installed || s.Loaded {
		return false // there already: use moves it
	}
	_ = li.set(true)
	return li.state() == itemEnabled && li.jobs.UseSession(agentLabel) == nil
}

// LoginItemOff reports whether Login Items lacks Homelab Wizard while its agent runs: a job in LaunchAgents, which that
// list shows as a black "homelab", or the app taken out of the list, and then nothing starts after a restart.
// Only once this build has tried: an update's first start moves it over by
// itself, and Home would say it is off meanwhile.
func (a *App) LoginItemOff() bool {
	li, ok := a.loginItem()
	return ok && (li.jobs.InSession(agentLabel) || triedLoginItem(loginItemNotePath(), version)) && li.off()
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
	return li.state() != itemNone && li.jobs.Status(agentLabel).Loaded && !li.on()
}

// UseLoginItem tries it now, not only once per version, and reports whether
// Homelab Wizard has it. Where it only waits to be switched on, show opens the list it is in; refused for another
// reason, it has no row there, so the reason is said instead.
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
	waits := li.state() == itemRequiresApproval
	if show && waits {
		loginItemsOpen()
	}
	// Nothing to list without the agent.
	if !li.jobs.Status(agentLabel).Loaded {
		return false, errors.New("the background helper isn't running: open Setup and start it")
	}
	if !waits {
		return false, errors.New(loginItemWhy(readLoginItemNote(loginItemNotePath()).Result))
	}
	return false, nil
}

// loginItemWhy is what macOS said of a login item it didn't take, from the last try's note.
func loginItemWhy(note string) string {
	if note == "" || note == "not enabled" {
		return "macOS didn't add Homelab Wizard to Login Items, and didn't say why"
	}
	return "macOS didn't add Homelab Wizard to Login Items: " + note
}

// now moves the agent over if macOS allows it, and notes how it went.
func (li loginItem) now(path, build string) bool {
	li.try(path, build)
	return li.on()
}

// once tries the login item once per build, noting the result at path; one switched on in the list since is seen to at
// the next start. One taken out of the list stays out, whatever the build, and Home says so.
func (li loginItem) once(path, build string) string {
	note := readLoginItemNote(path)
	if li.state() != itemEnabled && (note.Version == build || li.jobs.InSession(agentLabel)) {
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
