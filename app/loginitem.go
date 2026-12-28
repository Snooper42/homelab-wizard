package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	FromApp(label string) bool
}

// loginItem switches the agent from its launchd job to the login item.
type loginItem struct {
	jobs     agentJobs
	state    func() int          // SMAppService's state (loginItemState)
	set      func(on bool) error // register or unregister (loginItemSet)
	fallback func() error        // the launchd job again (homelab schedule install)
	wait     func(time.Duration) // time passes
}

// use makes the agent the login item when its launchd job runs it now, and says what happened ("" when there was nothing
// to do). A login item that does not end up enabled leaves the launchd job running, so the homelab is never without its
// agent. One macOS wants approved stays registered: taken back, it would have no row to switch on (the owner's Mac, Dec 27).
func (li loginItem) use() string {
	job := li.jobs.Status(agentLabel)
	// macOS says "not found" for a login item it has never seen, until its first register, so that one is tried too
	// (useLoginItem has checked this build carries its plist).
	switch li.state() {
	case itemNone:
		return "" // macOS 12
	case itemEnabled:
		if !job.Loaded || li.jobs.FromApp(agentLabel) {
			return "" // done already
		}
		// Switched on while the launchd job had its name: that one goes, and the login item is made again to start.
		_ = li.set(false)
	case itemRequiresApproval:
		if !job.Loaded {
			if err := li.fallback(); err != nil {
				return "waiting for approval; the launchd job could not come back: " + err.Error()
			}
		}
		return "waiting for approval: the launchd job runs"
	default:
		// Only once the jobs are installed (Setup does that) and the agent is not stopped by Quit.
		if !job.Loaded {
			return ""
		}
	}
	if err := li.jobs.Remove(agentLabel); err != nil {
		return "the launchd job stays: " + err.Error()
	}
	li.jobs.Enable(agentLabel)
	err := li.register()
	if li.state() == itemEnabled {
		return "registered"
	}
	why := "not enabled"
	if err != nil {
		why = err.Error()
	}
	if li.state() == itemRequiresApproval {
		why = "waiting for approval"
	} else {
		_ = li.set(false)
	}
	if ferr := li.fallback(); ferr != nil {
		return why + "; the launchd job could not come back: " + ferr.Error()
	}
	return why + ": the launchd job again"
}

// registerTries is how often register asks, half a second apart: the old job can take ten seconds to put its parts away.
const registerTries = 30

// register adds the login item. Right after another job of its name goes, macOS refuses it for a moment, so it asks again
// until it's in, or waits only for a person.
func (li loginItem) register() error {
	var err error
	for try := 0; try < registerTries; try++ {
		if err = li.set(true); err == nil || li.state() == itemEnabled || li.state() == itemRequiresApproval {
			return err
		}
		if li.wait != nil {
			li.wait(500 * time.Millisecond)
		}
	}
	return err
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
		if li.isMe(a) {
			// Switched on in the list since: moved over now. Otherwise it waits for Turn on…, as trying restarts it.
			if li.state() == itemEnabled {
				_ = moveApart(a.row.shown.Load())
			}
			return
		}
		li.once(loginItemNotePath(), version)
	}
}

// isMe is whether this very program is the launchd job. Moving it over ends it, so that is another program's to do
// (moveApart): on its own it would end halfway, and leave the homelab without its agent.
func (li loginItem) isMe(a *App) bool { return a.row != nil && !li.jobs.FromApp(agentLabel) }

// moveArg starts the app's program only to move the agent over (moveApart); openArg after it has the window open again.
const moveArg, openArg = "--move-login-item", "open"

// movesLoginItem does what moveApart asked for, and reports whether this program was started for that.
func movesLoginItem(args []string) bool {
	if len(args) == 0 || args[0] != moveArg {
		return false
	}
	a := &App{root: core.Root()}
	li, ok := a.loginItem()
	if !ok {
		return true
	}
	li.now(loginItemNotePath(), version)
	if len(args) > 1 && args[1] == openArg {
		askOpen("")
		openApp()
		if li.state() == itemRequiresApproval {
			loginItemsOpen()
		}
	}
	return true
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
	return loginItem{jobs: ld, state: loginItemState, set: loginItemSet, wait: time.Sleep,
		fallback: func() error { return core.CLI(a.root, "schedule", "install", "--apply").Run() }}, true
}

// first makes the agent the login item before the jobs are installed, on a
// Mac that has none yet: macOS then lists Homelab Wizard with its icon from
// the start, in place of a bare "homelab" until the app's next start. The
// jobs' install then finds the agent loaded, and adds no launchd job of its
// own. One that does not end up enabled leaves the install to go on with its
// launchd job.
func (li loginItem) first() bool {
	if s := li.state(); s != itemNotRegistered && s != itemNotFound {
		return s == itemEnabled
	}
	if s := li.jobs.Status(agentLabel); s.Installed || s.Loaded {
		return false // there already: use moves it
	}
	li.jobs.Enable(agentLabel)
	_ = li.register()
	switch li.state() {
	case itemEnabled:
		return true
	case itemRequiresApproval:
		return false // its row waits there to be switched on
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
	return ok && (li.isMe(a) || triedLoginItem(loginItemNotePath(), version)) && li.off()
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
	return s != itemNone && (s != itemEnabled || !li.jobs.FromApp(agentLabel)) && li.jobs.Status(agentLabel).Loaded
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
	if li.isMe(a) {
		return li.fromMe(show, loginItemsOpen, moveApart)
	}
	if li.now(loginItemNotePath(), version) {
		return true, nil
	}
	waits := li.state() == itemRequiresApproval
	if show && waits {
		loginItemsOpen()
	}
	// Never left without its agent: the launchd job is back, or this says so.
	if !li.jobs.Status(agentLabel).Loaded {
		return false, errors.New("the background helper isn't running: open Setup and start it")
	}
	if !waits {
		return false, errors.New(loginItemWhy(readLoginItemNote(loginItemNotePath()).Result))
	}
	return false, nil
}

// fromMe is UseLoginItem in the program that is the launchd job: one that waits to be switched on is shown in its list,
// and any other is moved over by a program of its own, which opens the window again.
func (li loginItem) fromMe(show bool, list func(), move func(open bool) error) (bool, error) {
	if li.state() == itemRequiresApproval {
		if show {
			list()
		}
		return false, nil
	}
	if err := move(true); err != nil {
		return false, err
	}
	return true, nil
}

// loginItemWhy is what macOS said of a login item it didn't take, from the last try's note.
func loginItemWhy(note string) string {
	why, _, _ := strings.Cut(note, ": the launchd job again")
	if why == "" || why == "not enabled" {
		return "macOS didn't add Homelab Wizard to Login Items, and didn't say why"
	}
	return "macOS didn't add Homelab Wizard to Login Items: " + why
}

// now moves the agent over if macOS allows it, and notes how it went.
func (li loginItem) now(path, build string) bool {
	li.try(path, build)
	return li.state() == itemEnabled
}

// once tries the login item once per build, noting the result at path;
// one waiting for approval, or switched on since beside the launchd job, is
// seen to again at each start.
func (li loginItem) once(path, build string) string {
	note := readLoginItemNote(path)
	if note.Version == build && li.state() != itemRequiresApproval && !(li.state() == itemEnabled && li.off()) {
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
