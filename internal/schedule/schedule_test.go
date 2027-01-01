package schedule

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPlist(t *testing.T) {
	j := Job{Label: "com.homelab.backup", Args: []string{"backup", "--apply"}, Daily: true, Hour: 4, Minute: 30}
	p := string(j.Plist("/Users/a/Homelab/bin/homelab", "/Users/a/Homelab", "/Users/a/Homelab/scripts/logs", "/usr/bin:/bin"))
	for _, want := range []string{
		"<string>com.homelab.backup</string>",
		"<string>/Users/a/Homelab/bin/homelab</string>\n\t\t<string>--root</string>\n\t\t<string>/Users/a/Homelab</string>",
		"<string>backup</string>\n\t\t<string>--apply</string>",
		"<key>Hour</key>\n\t\t<integer>4</integer>",
		"<string>/Users/a/Homelab/scripts/logs/backup.log</string>",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("plist is missing %q:\n%s", want, p)
		}
	}
	if j.When() != "daily at 04:30" {
		t.Errorf("When = %q", j.When())
	}
	w := Job{Label: "x", Interval: 900, RunAtLoad: true}
	if !strings.Contains(string(w.Plist("b", "r & d", "l", "p")), "<string>r &amp; d</string>") || w.When() != "at login, every 15 min" {
		t.Errorf("escaping or When: %q", w.When())
	}
}

func TestLaunchd(t *testing.T) {
	var calls []string
	loaded := map[string]bool{}
	l := Launchd{Dir: t.TempDir(), Domain: "gui/501", Run: func(args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(args, " "))
		switch args[0] {
		case "bootstrap":
			loaded[filepath.Base(args[2])] = true
		case "print":
			if !loaded["com.homelab.watchdog.plist"] {
				return nil, fmt.Errorf("not found")
			}
			return []byte("\tstate = not running\n\truns = 3\n\tlast exit code = 0\n"), nil
		}
		return nil, nil
	}}
	if s := l.Status("com.homelab.watchdog"); s.Installed || s.Loaded {
		t.Fatalf("before install: %+v", s)
	}
	if err := l.Install("com.homelab.watchdog", []byte("<plist/>")); err != nil {
		t.Fatal(err)
	}
	s := l.Status("com.homelab.watchdog")
	if !s.Installed || !s.Loaded || s.Runs != "3" || s.LastExit != "0" || s.State != "not running" {
		t.Fatalf("after install: %+v", s)
	}
	if err := l.Remove("com.homelab.watchdog"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(l.PlistPath("com.homelab.watchdog")); !os.IsNotExist(err) {
		t.Fatal("plist should be deleted")
	}
	if !strings.Contains(strings.Join(calls, "|"), "bootstrap gui/501 "+l.PlistPath("com.homelab.watchdog")) {
		t.Fatalf("calls %v", calls)
	}
}

func TestLaunchdRetriesBootstrap(t *testing.T) {
	retryDelay = 0
	tries := 0
	l := Launchd{Dir: t.TempDir(), Domain: "gui/501", Run: func(args ...string) ([]byte, error) {
		if args[0] == "bootstrap" {
			if tries++; tries < 3 {
				return []byte("Bootstrap failed: 5: Input/output error"), fmt.Errorf("exit status 5")
			}
		}
		return nil, nil
	}}
	if err := l.Install("com.homelab.watchdog", []byte("<plist/>")); err != nil || tries != 3 {
		t.Fatalf("Install = %v after %d tries; want success on the third", err, tries)
	}
}

func TestKeepAliveJob(t *testing.T) {
	// One job, so the system's login items list one entry.
	if len(Jobs()) != 1 {
		t.Fatalf("want the one agent job, got %+v", Jobs())
	}
	awake := Jobs()[0]
	if awake.Label != "com.homelab.agent" || !awake.KeepAlive || awake.When() != "always" {
		t.Fatalf("agent job: %+v", awake)
	}
	plist := string(awake.Plist("/bin/homelab", "/r", "/l", "/usr/bin"))
	if !strings.Contains(plist, "<key>KeepAlive</key>\n\t<dict>\n\t\t<key>SuccessfulExit</key>\n\t\t<false/>") || !strings.Contains(plist, "<key>RunAtLoad</key>") {
		t.Errorf("plist:\n%s", plist)
	}
	service, timer := awake.Units("/bin/homelab", "/r", "/l", "/usr/bin")
	if timer != nil || !strings.Contains(string(service), "Type=simple\nRestart=on-failure") || !strings.Contains(string(service), "WantedBy=default.target") {
		t.Errorf("units:\n%s", service)
	}
}

func TestLaunchdLeavesAnUnchangedJobAlone(t *testing.T) {
	var calls []string
	l := Launchd{Dir: t.TempDir(), Domain: "gui/501", Run: func(args ...string) ([]byte, error) {
		calls = append(calls, args[0])
		return nil, nil
	}}
	if err := l.Install("com.homelab.x", []byte("a")); err != nil {
		t.Fatal(err)
	}
	calls = nil
	if err := l.Install("com.homelab.x", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, ",") != "print" {
		t.Fatalf("an unchanged, loaded job was reloaded: %v", calls)
	}
}

func TestPlistNamesTheApp(t *testing.T) {
	app := filepath.Join(t.TempDir(), "Homelab Wizard.app")
	os.MkdirAll(filepath.Join(app, "Contents", "Helpers"), 0o755)
	os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte("<dict>\n\t<key>CFBundleIdentifier</key>\n\t<string>com.example.wizard</string>\n</dict>"), 0o644)
	bin := filepath.Join(app, "Contents", "Helpers", "homelab")
	p := string(Job{Label: "com.homelab.up"}.Plist(bin, "/r", "/l", "/usr/bin"))
	if !strings.Contains(p, "<key>AssociatedBundleIdentifiers</key>") || !strings.Contains(p, "<string>com.example.wizard</string>") {
		t.Fatalf("plist:\n%s", p)
	}
	AppBundle = filepath.Join(t.TempDir(), "none.app")
	if p := string(Job{Label: "com.homelab.up"}.Plist("/r/homelab", "/r", "/l", "/usr/bin")); strings.Contains(p, "AssociatedBundleIdentifiers") {
		t.Fatalf("no app, no association:\n%s", p)
	}
}

func TestStale(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"com.homelab.backup.plist", "com.homelab.old-thing.plist", "com.other.app.plist"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o644)
	}
	got := Launchd{Dir: dir}.Stale([]Job{{Label: "com.homelab.backup"}})
	if strings.Join(got, ",") != "com.homelab.old-thing" {
		t.Fatalf("stale: %v", got)
	}
}

// On a Mac the agent's launchd job runs the app's own program, as its login item does, so one Homelab Wizard runs where
// macOS refuses the login item too. An app from before that keeps its helper.
func TestAgentIsTheAppItself(t *testing.T) {
	bundle, system := AppBundle, goos
	t.Cleanup(func() { AppBundle, goos = bundle, system })
	AppBundle, goos = filepath.Join(t.TempDir(), "Homelab Wizard.app"), "darwin"
	write := func(rel, text string) string {
		p := filepath.Join(AppBundle, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if AgentBinary() != "" {
		t.Error("an agent without an app")
	}
	helper := write("Contents/Library/LoginItems/Homelab Wizard Agent.app/Contents/MacOS/homelab", "")
	if got := AgentBinary(); got != helper {
		t.Errorf("an older app: %q", got)
	}
	own, err := os.ReadFile("../../app/agent/com.homelab.agent.plist")
	if err != nil {
		t.Fatal(err)
	}
	write("Contents/Library/LaunchAgents/"+LoginItemPlist, string(own))
	if got := AgentBinary(); got != helper {
		t.Errorf("its program is missing: %q", got)
	}
	program := write("Contents/MacOS/homelab-wizard", "")
	if got := AgentBinary(); got != program {
		t.Errorf("the agent runs %q", got)
	}
	l := Launchd{Dir: t.TempDir(), Domain: "gui/501", Run: func(...string) ([]byte, error) { return nil, nil }}
	job := Jobs()[0]
	if err := l.InstallJob(job, program, "/r", "/l", "/usr/bin"); err != nil {
		t.Fatal(err)
	}
	p := string(job.Plist(program, "/r", "/l", "/usr/bin"))
	for _, want := range []string{"<string>" + program + "</string>\n\t\t<string>--login-item</string>\n\t</array>", "<key>AbandonProcessGroup</key>\n\t<true/>", "<key>SuccessfulExit</key>"} {
		if !strings.Contains(p, want) {
			t.Errorf("no %q in\n%s", want, p)
		}
	}
	if !l.Installed(job.Label, program) || l.Installed(job.Label, helper) || l.Installed(job.Label, "") {
		t.Error("which program the job runs isn't told apart")
	}
	// A second job is the CLI in the app's agent bundle, never the app itself, nor Contents/Helpers, which an update stops.
	extra := Job{Label: "com.homelab.extra", Args: []string{"extra"}}
	if got := extra.Binary("/usr/local/bin/homelab"); got != helper {
		t.Errorf("a second job runs %q", got)
	}
	if got := job.Binary("/usr/local/bin/homelab"); got != program {
		t.Errorf("the agent is %q", got)
	}
	if p := string(extra.Plist(program, "/r", "/l", "/usr/bin")); strings.Contains(p, LoginItemArg) || !strings.Contains(p, "<string>extra</string>") {
		t.Errorf("a second job starts the app:\n%s", p)
	}
	if p := string(job.Plist(helper, "/r", "/l", "/usr/bin")); !strings.Contains(p, "<string>--root</string>") || strings.Contains(p, "AbandonProcessGroup") {
		t.Errorf("the helper's own plist changed:\n%s", p)
	}
}

// The agent's plist is kept for the app to start at login: out of LaunchAgents, its job left running, and found there by
// everything that asks. A new Mac's first install goes there too.
func TestUseSessionKeepsTheJobOutOfLaunchAgents(t *testing.T) {
	var did []string
	loaded := false
	l := Launchd{Dir: t.TempDir(), Session: filepath.Join(t.TempDir(), "Homelab Wizard"), Domain: "gui/501", Run: func(args ...string) ([]byte, error) {
		did = append(did, args[0])
		switch args[0] {
		case "print":
			if !loaded {
				return nil, errors.New("not loaded")
			}
		case "bootstrap":
			loaded = true
		case "bootout":
			loaded = false
		}
		return nil, nil
	}}
	const label = "com.homelab.agent"
	if err := l.Install(label, []byte("one")); err != nil {
		t.Fatal(err)
	}
	did = nil
	if err := l.UseSession(label); err != nil || !l.InSession(label) || len(did) != 0 {
		t.Fatalf("moved: %v, launchctl %q", err, did)
	}
	if _, err := os.Stat(filepath.Join(l.Dir, label+".plist")); !os.IsNotExist(err) {
		t.Error("still in LaunchAgents, where Login Items lists it apart")
	}
	if s := l.Status(label); !s.Installed || !s.Loaded {
		t.Errorf("it reads %+v", s)
	}
	if err := l.Install(label, []byte("two")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(l.PlistPath(label)); string(data) != "two" || !l.InSession(label) {
		t.Errorf("a changed job went elsewhere: %q", data)
	}
	loaded, did = false, nil // the next login
	if err := l.Resume(label); err != nil || !loaded {
		t.Errorf("not started at login: %v, %q", err, did)
	}
	if err := l.Remove(label); err != nil || l.InSession(label) || loaded {
		t.Errorf("removed: %v", err)
	}
	// Before any job: its place, which counts as none until the install.
	if err := l.UseSession(label); err != nil || l.Status(label).Installed {
		t.Errorf("a place for it: %v, %+v", err, l.Status(label))
	}
	did = nil
	if err := l.Resume(label); err != nil || slices.Contains(did, "bootstrap") {
		t.Errorf("an empty job started: %v, %q", err, did)
	}
	if err := l.Install(label, []byte("one")); err != nil || !l.InSession(label) || !l.Status(label).Installed {
		t.Errorf("the first install: %v", err)
	}
}
