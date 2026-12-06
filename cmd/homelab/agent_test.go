package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestBackupDue(t *testing.T) {
	at := func(day, hour, min int) time.Time { return time.Date(2026, 10, day, hour, min, 0, 0, time.Local) }
	cases := []struct {
		now, last time.Time
		want      bool
	}{
		{at(17, 3, 31), at(16, 3, 30), true},  // tonight's slot has come
		{at(17, 3, 29), at(16, 3, 30), false}, // not yet
		{at(17, 9, 0), at(16, 3, 30), true},   // asleep at 03:30: as soon as it wakes
		{at(17, 9, 0), at(17, 3, 31), false},  // already ran today
		{at(17, 2, 0), at(15, 3, 30), true},   // missed last night's
	}
	for _, c := range cases {
		if got := backupDue(c.now, c.last); got != c.want {
			t.Errorf("backupDue(%v, %v) = %v", c.now, c.last, got)
		}
	}
}

// The nightly updates at WATCHTOWER_SCHEDULE's time, 4:00 by default, at
// the first chance after when the machine slept through it.
func TestUpdateDue(t *testing.T) {
	at := func(day, hour, min int) time.Time { return time.Date(2026, 10, day, hour, min, 0, 0, time.Local) }
	cases := []struct {
		schedule  string
		now, last time.Time
		want      bool
	}{
		{"", at(17, 4, 1), at(16, 4, 0), true},
		{"", at(17, 3, 59), at(16, 4, 0), false},
		{"0 0 4 * * *", at(17, 9, 0), at(16, 4, 0), true},  // asleep at 4:00
		{"0 0 4 * * *", at(17, 9, 0), at(17, 4, 2), false}, // already ran today
		{"0 30 2 * * *", at(17, 2, 31), at(16, 2, 30), true},
		{"0 30 2 * * *", at(17, 2, 29), at(16, 2, 30), false},
		{"@daily", at(17, 4, 1), at(16, 4, 0), true}, // unreadable: 4:00
	}
	for _, c := range cases {
		if got := updateDue(c.now, c.last, map[string]string{"WATCHTOWER_SCHEDULE": c.schedule}); got != c.want {
			t.Errorf("updateDue(%q, %v, %v) = %v", c.schedule, c.now, c.last, got)
		}
	}
}

// A year of the watchdog's runs, every 15 minutes, as the agent logs them:
// the folder stays under 30 MB, neither file passes the limit by more than
// one run, and the report still finds the newest lines and the ones just
// before the split.
func TestJobLogsTrimmedOverAYear(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const runs = 365 * 24 * 4
	quiet := strings.Repeat("watchdog: 47 checks passed, nothing to do\n", 14)                             // about 600 bytes
	bad := strings.Repeat("watchdog: photos.example.com: HTTP 530 through the tunnel (since 03:12)\n", 56) // about 4 KB
	for i := 0; i < runs; i++ {
		f, err := cli.OpenJobLog(dir, "watchdog", cli.JobLogLimit)
		if err != nil {
			t.Fatal(err)
		}
		out := quiet
		if i/96 >= 200 && i/96 < 207 { // a bad week in July
			out = bad
		}
		fmt.Fprintf(f, "\n== %s\n%s", start.Add(time.Duration(i)*watchdogEvery).Format(time.RFC3339), out)
		f.Close()
	}
	var total int64
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		fi, _ := e.Info()
		total += fi.Size()
		if fi.Size() > cli.JobLogLimit+8<<10 {
			t.Errorf("%s is %d bytes, over the limit", e.Name(), fi.Size())
		}
	}
	if total > 30<<20 {
		t.Errorf("the folder is %d MB after a year", total>>20)
	}
	if len(entries) != 2 {
		t.Errorf("want watchdog.log and watchdog.1.log, have %d files", len(entries))
	}
	last := start.Add((runs - 1) * watchdogEvery).Format(time.RFC3339)
	path := filepath.Join(dir, "watchdog.log")
	if tail := tailFile(path, 40, filepath.Join(dir, "watchdog.1.log")); !strings.Contains(tail, last) {
		t.Errorf("the newest run (%s) is not in the last lines", last)
	}

	// Just after a split the job's own log is short: the report reads on
	// into the older half for the rest of its 40 lines.
	_ = os.WriteFile(filepath.Join(dir, "backup.1.log"), []byte("older 1\nolder 2\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "backup.log"), []byte("newer 1\n"), 0o644)
	if got := tailFile(filepath.Join(dir, "backup.log"), 2, filepath.Join(dir, "backup.1.log")); got != "older 2\nnewer 1\n" {
		t.Errorf("tail across the split = %q", got)
	}
}

// Started as the app's login item, the agent has no --root and runs from
// /: it finds the homelab folder as the app does (here HOMELAB_ROOT).
func TestFindsTheAppsFolderWithoutRoot(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	t.Setenv("HOMELAB_ROOT", root)
	t.Chdir(t.TempDir())
	h, err := newHomelab(&ui.UI{Out: io.Discard}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.EvalSymlinks(root); h.Root != root && h.Root != want {
		t.Fatalf("found %q, want %q", h.Root, root)
	}
}

// The watchdog every 15 minutes, and at once when the machine wakes: a
// minute's tick that comes more than 3 minutes late means it slept.
func TestWatchDue(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 11, 5, h, m, 0, 0, time.Local) }
	for _, c := range []struct {
		name                   string
		now, lastWatch, lastTk time.Time
		due, woke              bool
	}{
		{"the first run", at(9, 0), time.Time{}, at(8, 59), true, false},
		{"4 minutes after the last", at(9, 4), at(9, 0), at(9, 3), false, false},
		{"15 minutes after the last", at(9, 15), at(9, 0), at(9, 14), true, false},
		{"awake again after the night, 7 minutes after the last run", at(7, 7), at(7, 0).Add(-8 * time.Hour), at(7, 0).Add(-8*time.Hour + 7*time.Minute), true, true},
		{"a tick 2 minutes late is no sleep", at(9, 6), at(9, 0), at(9, 4), false, false},
		{"a short sleep, 10 minutes after the last run", at(9, 10), at(9, 0), at(9, 5), true, true},
	} {
		due, woke := watchDue(c.now, c.lastWatch, c.lastTk)
		if due != c.due || woke != c.woke {
			t.Errorf("%s: due %v woke %v, want %v %v", c.name, due, woke, c.due, c.woke)
		}
	}
	// Times that carry a monotonic reading are compared on the wall clock too.
	now := time.Now()
	if due, woke := watchDue(now, now.Add(-time.Minute), now.Add(-time.Minute)); due || woke {
		t.Errorf("a minute on: due %v woke %v", due, woke)
	}
}

// An agent started from an older plist keeps its PATH's order and gains the
// folders JobPath has since added (Docker Desktop's ~/.docker/bin, its
// credential helper's): nothing it found first changes, and none is twice.
func TestMergePath(t *testing.T) {
	sep := string(os.PathListSeparator)
	have := strings.Join([]string{"/Users/a/.orbstack/bin", "/opt/homebrew/bin", "/usr/bin"}, sep)
	more := strings.Join([]string{"/Users/a/.orbstack/bin", "/opt/homebrew/bin", "/Users/a/.docker/bin", "/usr/bin", ""}, sep)
	want := strings.Join([]string{"/Users/a/.orbstack/bin", "/opt/homebrew/bin", "/usr/bin", "/Users/a/.docker/bin"}, sep)
	if got := mergePath(have, more); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := mergePath("", "/usr/bin"); got != "/usr/bin" {
		t.Errorf("an empty PATH: %q", got)
	}
}
