package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// fakeLaunchctl is a launchctl that knows which jobs were loaded, as the real one does: the usual stand-in says yes to
// each it is asked about, one never installed too.
func fakeLaunchctl(t *testing.T) {
	t.Helper()
	bin, loaded := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
case "$1" in
bootstrap) : >"` + loaded + `/$(basename "$3" .plist)" ;;
bootout) rm "` + loaded + `/${2##*/}" 2>/dev/null || exit 3 ;;
print) [ -e "` + loaded + `/${2##*/}" ] || exit 113; echo "	state = running" ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "launchctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// A job only some homelabs want is there while its setting is on and gone once it is off, never said to be missing;
// quit and resume carry it, and uninstall leaves none.
func TestAnOptionalJobFollowsItsSetting(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows' scheduler (the Run key) has no stand-in here")
	}
	was, addr := schedule.Optional, core.TrayAddr
	t.Cleanup(func() { schedule.Optional, core.TrayAddr = was, addr })
	core.TrayAddr = "127.0.0.1:1" // no menu bar item
	const label = "com.homelab.extra"
	schedule.Optional = []schedule.OptionalJob{{
		Job: schedule.Job{Label: label, Description: "an extra", Args: []string{"version"}, RunAtLoad: true, KeepAlive: true},
		On:  func(env map[string]string) bool { return env["EXTRA"] == "on" },
	}}
	clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	fakeLaunchctl(t)
	root, _ := clitest.RepoCopy(t)
	run := func(args ...string) string {
		t.Helper()
		out, code := homelabCmd(t, root, "", args...)
		if code != 0 {
			t.Fatalf("%v (exit %d):\n%s", args, code, out)
		}
		return out
	}
	set := func(to string) {
		t.Helper()
		h, err := cli.New(&ui.UI{Out: io.Discard}, root)
		if err == nil {
			err = h.SetEnv("EXTRA", to)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	there := func(when string, want bool) {
		t.Helper()
		l, err := schedule.For(host.Current())
		if err != nil {
			t.Fatal(err)
		}
		if got := l.Status(label).Installed; got != want {
			t.Errorf("%s: installed %v, want %v", when, got, want)
		}
		if !l.Status("com.homelab.agent").Installed {
			t.Errorf("%s: the agent is gone", when)
		}
	}

	run("schedule", "install", "--apply")
	there("off from the start", false)
	if out := run("schedule", "status"); strings.Contains(out, label) || strings.Contains(out, "not installed") {
		t.Errorf("one that is off is said to be missing:\n%s", out)
	}
	set("on")
	if out := run("schedule", "status"); !strings.Contains(out, label) || !strings.Contains(out, "not installed") {
		t.Errorf("on and not installed isn't said:\n%s", out)
	}
	run("schedule", "install", "--apply")
	run("schedule", "install", "--apply")
	there("on", true)
	if out := run("quit", "--apply"); !strings.Contains(out, "stopped "+label) {
		t.Errorf("quit leaves it running:\n%s", out)
	}
	there("after quit", true)
	run("resume")
	there("after resume", true)

	set("off")
	if out := run("schedule", "status"); !strings.Contains(out, label) {
		t.Errorf("off and still there isn't said:\n%s", out)
	}
	run("schedule", "install", "--apply")
	there("off", false)
	if out := run("quit", "--apply"); strings.Contains(out, label) {
		t.Errorf("quit speaks of one that isn't there:\n%s", out)
	}

	for _, how := range [][]string{{"schedule", "remove", "--apply"}, {"uninstall", "--apply"}} {
		set("on")
		run("schedule", "install", "--apply")
		there("on again", true)
		set("off") // turned off, and never installed since: removed all the same
		run(how...)
		l, err := schedule.For(host.Current())
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range schedule.Every() {
			if l.Status(j.Label).Installed {
				t.Errorf("%v leaves %s behind", how, j.Label)
			}
		}
	}
}
