package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/schedule"
)

// fakeJobs is launchd for the switch: the agent's job loaded or not, and
// what was done to it.
type fakeJobs struct {
	loaded  bool
	fromApp bool
	did     []string
}

func (f *fakeJobs) Status(string) schedule.Status {
	return schedule.Status{Installed: f.loaded, Loaded: f.loaded}
}
func (f *fakeJobs) Remove(string) error {
	f.did = append(f.did, "remove")
	f.loaded = false
	return nil
}
func (f *fakeJobs) FromApp(string) bool { return f.fromApp }
func (f *fakeJobs) Enable(string)       { f.did = append(f.did, "enable") }

// The agent moves from its launchd job to the app's login item only once
// the jobs run, and comes back to the launchd job when the login item does
// not end up enabled, so the homelab always has its agent.
func TestLoginItem(t *testing.T) {
	run := func(state int, loaded bool, registers int, setErr error) (string, *fakeJobs, []string) {
		jobs := &fakeJobs{loaded: loaded}
		var calls []string
		li := loginItem{jobs: jobs,
			state: func() int { return state },
			set: func(on bool) error {
				if on {
					calls = append(calls, "register")
					state = registers
					return setErr
				}
				calls = append(calls, "unregister")
				state = itemNotRegistered
				return nil
			},
			fallback: func() error { calls = append(calls, "schedule install"); return nil }}
		return li.use(), jobs, calls
	}
	if got, jobs, calls := run(itemNotRegistered, true, itemEnabled, nil); got != "registered" || strings.Join(jobs.did, " ") != "remove enable" || strings.Join(calls, " ") != "register" {
		t.Errorf("switched: %q, launchd %q, calls %q", got, jobs.did, calls)
	}
	// Before Setup installs the jobs, or while Quit has stopped the agent.
	if got, jobs, calls := run(itemNotRegistered, false, itemEnabled, nil); got != "" || len(jobs.did) != 0 || len(calls) != 0 {
		t.Errorf("jobs not running: %q, %q, %q", got, jobs.did, calls)
	}
	for _, c := range []struct {
		name  string
		after int
		err   error
		calls string
	}{
		// Asked again while the old job's name frees, then given up.
		{"refused", itemNotRegistered, errors.New("Operation not permitted"), strings.Repeat("register ", registerTries) + "unregister schedule install"},
		// It keeps its row in Login Items, or there is nothing there to switch on (the owner's Mac, Dec 27).
		{"waiting for approval", itemRequiresApproval, nil, "register schedule install"},
		{"waiting for approval, said as a refusal", itemRequiresApproval, errors.New("Operation not permitted"), "register schedule install"},
	} {
		got, _, calls := run(itemNotRegistered, true, c.after, c.err)
		if strings.Join(calls, " ") != c.calls || !strings.HasSuffix(got, "the launchd job again") {
			t.Errorf("%s: %q, calls %q", c.name, got, calls)
		}
	}
	// One left waiting for approval from before: the launchd job runs meanwhile.
	if got, _, calls := run(itemRequiresApproval, false, itemEnabled, nil); strings.Join(calls, " ") != "schedule install" || !strings.Contains(got, "approval") {
		t.Errorf("waiting from before: %q, %q", got, calls)
	}
	// Never registered, which macOS calls "not found" (the owner's Mac, 29
	// Oct, which kept the bare launchd job): registered, or else back to
	// the launchd job.
	if got, jobs, calls := run(itemNotFound, true, itemEnabled, nil); got != "registered" || strings.Join(jobs.did, " ") != "remove enable" || strings.Join(calls, " ") != "register" {
		t.Errorf("not found yet: %q, launchd %q, calls %q", got, jobs.did, calls)
	}
	if got, _, calls := run(itemNotFound, true, itemNotFound, nil); strings.Join(calls, " ") != "register unregister schedule install" || !strings.HasSuffix(got, "the launchd job again") {
		t.Errorf("still not found after register: %q, calls %q", got, calls)
	}
	if got, jobs, calls := run(itemRequiresApproval, true, itemEnabled, nil); len(calls)+len(jobs.did) != 0 || !strings.Contains(got, "approval") {
		t.Errorf("waiting, its launchd job running: %q, %q, %q", got, jobs.did, calls)
	}
	// Switched on while the launchd job ran: that one goes, and one Homelab Wizard is left.
	if got, jobs, calls := run(itemEnabled, true, itemEnabled, nil); got != "registered" || strings.Join(jobs.did, " ") != "remove enable" || strings.Join(calls, " ") != "unregister register" {
		t.Errorf("switched on beside the launchd job: %q, %q, %q", got, jobs.did, calls)
	}
	// Done already, or macOS 12: nothing to do.
	for _, st := range []int{itemEnabled, itemNone} {
		if got, jobs, calls := run(st, st == itemNone, itemEnabled, nil); got != "" || len(jobs.did)+len(calls) != 0 {
			t.Errorf("state %d: %q, %q, %q", st, got, jobs.did, calls)
		}
	}
}

// Homelab Wizard switched off in Login Items keeps the launchd job, and
// Settings says so. A try that macOS refuses leaves the agent running, and
// one after it's switched on moves it over, this same version (the owner's
// Mac, Dec 26: it would have waited for the next one).
func TestLoginItemSwitchedOnLater(t *testing.T) {
	jobs, state, allowed := &fakeJobs{loaded: true}, itemNotRegistered, false
	li := loginItem{jobs: jobs, state: func() int { return state },
		set: func(on bool) error {
			switch {
			case !on:
				t.Error("taken out of Login Items, where it is to be switched on")
			case !allowed:
				state = itemRequiresApproval
				return errors.New("Operation not permitted")
			default:
				state = itemEnabled
			}
			return nil
		},
		fallback: func() error { jobs.loaded = true; return nil }}
	path := filepath.Join(t.TempDir(), "login-item.json")
	li.once(path, "1.0")
	for i := 0; i < 2; i++ {
		if li.now(path, "1.0") || !li.off() || !jobs.loaded {
			t.Fatalf("refused: state %d, off %v, agent running %v", state, li.off(), jobs.loaded)
		}
	}
	state = itemNotRegistered
	allowed = true
	if li.once(path, "1.0"); state == itemEnabled {
		t.Fatal("the once-per-version try went again")
	}
	if !li.now(path, "1.0") || li.off() || jobs.loaded {
		t.Fatalf("switched on: state %d, off %v, launchd job left %v", state, li.off(), jobs.loaded)
	}
	// One waiting for approval from before counts as off too, and macOS 12 never does.
	jobs.loaded, jobs.fromApp = true, true
	for st, want := range map[int]bool{itemRequiresApproval: true, itemNotFound: true, itemEnabled: false, itemNone: false} {
		if state = st; li.off() != want {
			t.Errorf("state %d: off %v", st, li.off())
		}
	}
	// Switched on in the list with the app closed, the launchd job still there: the next start leaves one.
	set := li.set
	li.set = func(on bool) error {
		if !on {
			state = itemNotRegistered
			return nil
		}
		return set(on)
	}
	state, jobs.fromApp, jobs.loaded = itemEnabled, false, true
	if !li.off() {
		t.Error("two helpers, and nothing says so")
	}
	if li.once(path, "1.0"); state != itemEnabled || jobs.loaded {
		t.Errorf("the next start: state %d, launchd job left %v", state, jobs.loaded)
	}
}

// On a Mac with no jobs yet the agent is the login item from the start, so
// macOS never lists a bare "homelab" (a relative's Mac, Dec 25). One macOS
// does not take is taken back, for the launchd job the install then adds.
func TestLoginItemFirst(t *testing.T) {
	run := func(state int, loaded bool, registers int, setErr error) (bool, string, string) {
		jobs := &fakeJobs{loaded: loaded}
		var calls []string
		li := loginItem{jobs: jobs, state: func() int { return state }, set: func(on bool) error {
			if !on {
				calls = append(calls, "unregister")
				state = itemNotRegistered
				return nil
			}
			calls = append(calls, "register")
			if setErr == nil {
				state = registers
			}
			return setErr
		}}
		ok := li.first()
		return ok, strings.Join(jobs.did, " "), strings.Join(calls, " ")
	}
	for _, c := range []struct {
		name       string
		state      int
		loaded     bool
		after      int
		err        error
		ok         bool
		did, calls string
	}{
		{"a new Mac", itemNotFound, false, itemEnabled, nil, true, "enable", "register"},
		{"registered before", itemEnabled, false, itemEnabled, nil, true, "", ""},
		{"its launchd job runs already", itemNotRegistered, true, itemEnabled, nil, false, "", ""},
		{"refused", itemNotRegistered, false, itemNotRegistered, errors.New("Operation not permitted"), false, "enable", strings.Repeat("register ", registerTries) + "unregister"},
		{"waiting for approval", itemNotRegistered, false, itemRequiresApproval, nil, false, "enable", "register"},
		{"macOS 12", itemNone, false, itemNone, nil, false, "", ""},
	} {
		if ok, did, calls := run(c.state, c.loaded, c.after, c.err); ok != c.ok || did != c.did || calls != c.calls {
			t.Errorf("%s: %v, launchd %q, calls %q", c.name, ok, did, calls)
		}
	}
}

// The login item's plist (fixed in the app) is the same job as homelab
// schedule install's: the agent's label, kept running, started at login; run by the app's own program (onerow.go).
func TestLoginItemPlistIsTheAgentsJob(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("agent", schedule.LoginItemPlist))
	if err != nil {
		t.Fatal(err)
	}
	job := schedule.Jobs()[0]
	text := string(data)
	for _, want := range []string{
		"<key>Label</key>\n\t<string>" + job.Label + "</string>",
		"<string>Contents/MacOS/homelab-wizard</string>",
		"<array>\n\t\t<string>homelab-wizard</string>\n\t\t<string>" + loginItemArg + "</string>\n\t</array>", // staysOpen: it runs the agent itself
		"<key>AbandonProcessGroup</key>\n\t<true/>",                                                           // a backup outlives a window that crashes
		"<key>RunAtLoad</key>\n\t<true/>",
		"<key>SuccessfulExit</key>\n\t\t<false/>",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the login item's plist has no %q", want)
		}
	}
	if job.Label+".plist" != schedule.LoginItemPlist || !job.RunAtLoad || !job.KeepAlive {
		t.Errorf("the agent's job is %+v", job)
	}
}

// The app tries once per build, and again at each start while macOS waits
// for approval.
func TestLoginItemOncePerBuild(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Homelab Wizard", "login-item.json")
	state, tries := itemNotRegistered, 0
	li := loginItem{jobs: &fakeJobs{loaded: true},
		state:    func() int { return state },
		set:      func(on bool) error { tries++; return nil },
		fallback: func() error { return nil }}
	if triedLoginItem(path, "1.0") {
		t.Error("tried, before the first try: Home would say it is off while an update moves it over")
	}
	if got := li.once(path, "1.0"); !strings.Contains(got, "not enabled") || tries == 0 {
		t.Fatalf("the first try: %q after %d calls", got, tries)
	}
	var note loginItemNote
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &note) != nil || note.Version != "1.0" || note.Result == "" {
		t.Fatalf("the note: %s, %v", data, err)
	}
	if !triedLoginItem(path, "1.0") || triedLoginItem(path, "1.1") {
		t.Error("tried is this build's own")
	}
	tries = 0
	if got := li.once(path, "1.0"); got != "" || tries != 0 {
		t.Errorf("the same build tried again: %q", got)
	}
	state = itemRequiresApproval
	if got := li.once(path, "1.0"); !strings.Contains(got, "approval") {
		t.Errorf("waiting for approval is not tried again: %q", got)
	}
	state, li.jobs = itemNotRegistered, &fakeJobs{loaded: true}
	if got := li.once(path, "1.1"); got == "" {
		t.Error("a new build is not tried")
	}
	if loginItemNotePath() == "" && os.Getenv("HOME") != "" {
		t.Error("no place for the note")
	}
	if bundledLoginItem() {
		t.Error("a test binary carries the login item")
	}
}

// Refused for another reason than waiting to be allowed, Turn on… says what macOS said, not an empty list.
func TestLoginItemSaysWhyMacOSRefused(t *testing.T) {
	for note, want := range map[string]string{
		"Invalid signature: the launchd job again": "macOS didn't add Homelab Wizard to Login Items: Invalid signature",
		"not enabled: the launchd job again":       "macOS didn't add Homelab Wizard to Login Items, and didn't say why",
		"":                                         "macOS didn't add Homelab Wizard to Login Items, and didn't say why",
	} {
		if got := loginItemWhy(note); got != want {
			t.Errorf("%q: %q", note, got)
		}
	}
}

// Where macOS refuses the login item, the launchd job is the app's own program. Moving that over ends it, so it never
// does so itself: it shows the list, or leaves the move to a program of its own.
func TestLoginItemMovesApartFromItsOwnJob(t *testing.T) {
	jobs := &fakeJobs{loaded: true}
	li := loginItem{jobs: jobs}
	stays, window := &App{row: &row{}}, &App{}
	if !li.isMe(stays) || li.isMe(window) {
		t.Error("the program that stays is the job; a window opened beside it isn't")
	}
	jobs.fromApp = true
	if li.isMe(stays) {
		t.Error("the login item itself has nothing to move")
	}
	jobs.fromApp = false
	for _, c := range []struct {
		state      int
		show, on   bool
		list, move int
	}{
		{itemRequiresApproval, true, false, 1, 0},
		{itemRequiresApproval, false, false, 0, 0}, // back from the list, still off
		{itemEnabled, false, true, 0, 1},           // back from the list, on
		{itemNotRegistered, true, true, 0, 1},
	} {
		var list, move int
		li.state = func() int { return c.state }
		on, err := li.fromMe(c.show, func() { list++ }, func(open bool) error {
			if !open {
				t.Error("the window doesn't come back")
			}
			move++
			return nil
		})
		if err != nil || on != c.on || list != c.list || move != c.move || len(jobs.did) != 0 {
			t.Errorf("%+v: on %v, list %d, move %d, launchd %q, %v", c, on, list, move, jobs.did, err)
		}
	}
	if on, err := li.fromMe(true, func() {}, func(bool) error { return errors.New("no") }); on || err == nil {
		t.Error("a move that didn't start isn't said")
	}
	if movesLoginItem(nil) || movesLoginItem([]string{loginItemArg}) || !movesLoginItem([]string{moveArg, openArg}) {
		t.Error("only a program started to move it does")
	}
}
