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

// fakeJobs is launchd for the switch: the agent's job there or not, and
// where its plist is.
type fakeJobs struct {
	loaded, installed bool
	fromApp, session  bool
	full              error // what moving the plist says
}

func (f *fakeJobs) Status(string) schedule.Status {
	return schedule.Status{Installed: f.loaded || f.installed, Loaded: f.loaded}
}
func (f *fakeJobs) FromApp(string) bool   { return f.fromApp }
func (f *fakeJobs) InSession(string) bool { return f.session }
func (f *fakeJobs) UseSession(string) error {
	f.session = f.full == nil
	return f.full
}

// opens is a login item whose list says after, or refuses, once asked.
func opens(jobs *fakeJobs, state, after int, refuse error) (li loginItem, now *int, calls *[]string) {
	now, calls = &state, &[]string{}
	return loginItem{jobs: jobs, state: func() int { return *now },
		set: func(on bool) error {
			if !on {
				*calls = append(*calls, "off")
				*now = itemNotRegistered
				return nil
			}
			*calls = append(*calls, "on")
			*now = after
			return refuse
		},
		helper: func() { *calls = append(*calls, "helper") }}, now, calls
}

// The app opens at login in place of the job in LaunchAgents, which runs on through it; where macOS says no, the job
// stays there, so the homelab always has its agent.
func TestLoginItem(t *testing.T) {
	for _, c := range []struct {
		name         string
		jobs         fakeJobs
		state, after int
		refuse       error
		want, calls  string
		session      bool
	}{
		{"moved over", fakeJobs{loaded: true}, itemNotFound, itemEnabled, nil, "registered", "on helper", true},
		{"done already", fakeJobs{loaded: true, session: true}, itemEnabled, itemEnabled, nil, "", "", true},
		{"the helper macOS took before", fakeJobs{loaded: true, fromApp: true}, itemNotFound, itemEnabled, nil, "", "", false},
		{"before Setup, or after homelab quit", fakeJobs{installed: true}, itemNotFound, itemEnabled, nil, "", "", false},
		{"macOS 12", fakeJobs{loaded: true}, itemNone, itemNone, nil, "", "", false},
		{"refused", fakeJobs{loaded: true}, itemNotFound, itemNotFound, errors.New("Operation not permitted"), "Operation not permitted", "on", false},
		{"refused without a word", fakeJobs{loaded: true}, itemNotFound, itemNotFound, nil, "not enabled", "on", false},
		{"off in the list", fakeJobs{loaded: true}, itemNotFound, itemRequiresApproval, errors.New("Operation not permitted"), "waiting for approval", "on", false},
		{"no room to move it", fakeJobs{loaded: true, full: errors.New("disk full")}, itemNotFound, itemEnabled, nil, "the job stays in LaunchAgents: disk full", "on helper", false},
	} {
		li, _, calls := opens(&c.jobs, c.state, c.after, c.refuse)
		if got := li.use(); got != c.want || strings.Join(*calls, " ") != c.calls || c.jobs.session != c.session || !c.jobs.loaded && !c.jobs.installed {
			t.Errorf("%s: %q, calls %q, %+v", c.name, got, *calls, c.jobs)
		}
	}
}

// Off, Home and Settings say so, and Turn on… puts it right, this same version. Taken out of the list by a person it
// stays out, a new version or not, until they ask.
func TestLoginItemOffAndOnAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "login-item.json")
	jobs := &fakeJobs{loaded: true}
	li, state, _ := opens(jobs, itemNotFound, itemRequiresApproval, nil)
	li.once(path, "1.0")
	if li.now(path, "1.0") || !li.off() {
		t.Fatalf("refused: state %d, off %v", *state, li.off())
	}
	*state = itemEnabled // switched on in the list, the app closed
	if li.once(path, "1.0"); li.off() || !jobs.session {
		t.Error("switched on since, and still off")
	}
	li, state, calls := opens(jobs, itemEnabled, itemEnabled, nil)
	*state = itemNotRegistered // taken out of it
	if li.once(path, "1.1"); len(*calls) != 0 || !li.off() {
		t.Errorf("put back unasked: %q, off %v", *calls, li.off())
	}
	if !li.now(path, "1.1") || li.off() {
		t.Error("Turn on… did nothing")
	}
	if *state, jobs.loaded = itemNotRegistered, false; li.off() {
		t.Error("off, with nothing that runs")
	}
}

// With no agent to start, the app doesn't open at login.
func TestLoginItemDropsAlone(t *testing.T) {
	for _, c := range []struct {
		jobs  fakeJobs
		state int
		calls string
	}{
		{fakeJobs{}, itemEnabled, "off"},
		{fakeJobs{installed: true, session: true}, itemEnabled, ""}, // homelab quit, until the next login
		{fakeJobs{loaded: true}, itemEnabled, ""},
		{fakeJobs{}, itemNotFound, ""},
	} {
		li, _, calls := opens(&c.jobs, c.state, itemEnabled, nil)
		if li.dropAlone(); strings.Join(*calls, " ") != c.calls {
			t.Errorf("%+v: %q", c, *calls)
		}
	}
}

// On a new Mac the app is in Login Items before its jobs are installed, so macOS never lists a bare "homelab" (a
// relative's Mac, Dec 25). Refused, the install goes on with its job in LaunchAgents.
func TestLoginItemFirst(t *testing.T) {
	for _, c := range []struct {
		name         string
		jobs         fakeJobs
		state, after int
		ok           bool
		calls        string
	}{
		{"a new Mac", fakeJobs{}, itemNotFound, itemEnabled, true, "on"},
		{"its job is there", fakeJobs{installed: true}, itemNotFound, itemEnabled, false, ""},
		{"refused", fakeJobs{}, itemNotFound, itemNotFound, false, "on"},
		{"off in the list", fakeJobs{}, itemNotFound, itemRequiresApproval, false, "on"},
		{"macOS 12", fakeJobs{}, itemNone, itemNone, false, ""},
	} {
		li, _, calls := opens(&c.jobs, c.state, c.after, nil)
		if ok := li.first(); ok != c.ok || c.jobs.session != c.ok || strings.Join(*calls, " ") != c.calls {
			t.Errorf("%s: %v, calls %q, %+v", c.name, ok, *calls, c.jobs)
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

// It is tried once per build, and what happened is noted.
func TestLoginItemOncePerBuild(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Homelab Wizard", "login-item.json")
	li, _, calls := opens(&fakeJobs{loaded: true}, itemNotFound, itemNotFound, nil)
	if triedLoginItem(path, "1.0") {
		t.Error("tried, before the first try: Home would say it is off while an update moves it over")
	}
	if got := li.once(path, "1.0"); got != "not enabled" || len(*calls) != 1 {
		t.Fatalf("the first try: %q after %q", got, *calls)
	}
	var note loginItemNote
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &note) != nil || note.Version != "1.0" || note.Result == "" {
		t.Fatalf("the note: %s, %v", data, err)
	}
	if !triedLoginItem(path, "1.0") || triedLoginItem(path, "1.1") {
		t.Error("tried is this build's own")
	}
	if got := li.once(path, "1.0"); got != "" || len(*calls) != 1 {
		t.Errorf("the same build tried again: %q", got)
	}
	if li.once(path, "1.1"); len(*calls) != 2 {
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
		"Invalid signature": "macOS didn't add Homelab Wizard to Login Items: Invalid signature",
		"not enabled":       "macOS didn't add Homelab Wizard to Login Items, and didn't say why",
		"":                  "macOS didn't add Homelab Wizard to Login Items, and didn't say why",
	} {
		if got := loginItemWhy(note); got != want {
			t.Errorf("%q: %q", note, got)
		}
	}
}
