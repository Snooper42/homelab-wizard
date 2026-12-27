package main

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/health"
)

// Home's Check now runs homelab watchdog --now and answers with the summary
// it left: a check fixed since the last run is gone from it, a failing
// check's exit is not an error, and two presses never run at once.
func TestCheckNow(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
	root := t.TempDir()
	path := health.StatePath(root)
	old := health.State{LastRun: time.Now().Add(-10 * time.Minute), Failing: map[string]time.Time{"home dns": time.Now().Add(-time.Hour)}, Problems: map[string]string{"home dns": "no answer"}}
	if err := old.Save(path); err != nil {
		t.Fatal(err)
	}
	// The fake: fails if another run is inside it, takes a moment, then
	// saves what the real one would (home dns answering again, a disk still
	// failing), and exits 1 for that disk.
	busy := filepath.Join(root, "busy")
	cli := `#!/bin/sh
echo "$*" >> "` + root + `/args"
mkdir "` + busy + `" 2>/dev/null || { echo overlap >> "` + root + `/overlap"; }
sleep 0.3
now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
printf '{"failing":{"disk":"2026-12-01T00:00:00Z"},"lastRun":"2026-12-01T00:00:00Z","problems":{"disk":"full"},"checked":"%s"}' "$now" > "` + path + `"
rmdir "` + busy + `"
echo "✗ disk: full"
exit 1
`
	if err := os.WriteFile(filepath.Join(root, "homelab"), []byte(cli), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &App{root: root}
	var wg sync.WaitGroup
	sums := make([]health.Summary, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); sums[i], errs[i] = a.CheckNow() }()
	}
	wg.Wait()
	for i := range 2 {
		if errs[i] != nil {
			t.Fatalf("a failing check made Check now fail: %v", errs[i])
		}
		if len(sums[i].Failing) != 1 || sums[i].Failing[0].Name != "disk" || sums[i].Checked.IsZero() {
			t.Fatalf("the summary after Check now: %+v", sums[i])
		}
	}
	if _, err := os.Stat(filepath.Join(root, "overlap")); err == nil {
		t.Fatal("two Check nows ran at once")
	}
	if args, _ := os.ReadFile(filepath.Join(root, "args")); !strings.Contains(string(args), "watchdog --now --quiet") {
		t.Fatalf("ran %q", args)
	}

	// A run that never saved says why, in its own words.
	cli = "#!/bin/sh\necho '! could not read the drives: permission denied'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(root, "homelab"), []byte(cli), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := old.Save(path); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CheckNow(); err == nil || err.Error() != "could not read the drives: permission denied" {
		t.Fatalf("a run that never saved: %v", err)
	}
}

// Test everything's Copy result is mac-check's own lines, and a run that
// failed says why instead of copying half of it.
func TestMacCheck(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
	root := t.TempDir()
	write := func(cli string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "homelab"), []byte("#!/bin/sh\n"+cli), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{root: root}
	write("echo \"$*\" >> \"" + root + "/args\"\necho 'mac-check, darwin'\necho 'ISSUE-0193  ok  3 jobs ran'\n")
	if got, err := a.MacCheck(); err != nil || got != "mac-check, darwin\nISSUE-0193  ok  3 jobs ran" {
		t.Fatalf("copied %q, %v", got, err)
	}
	if args, _ := os.ReadFile(filepath.Join(root, "args")); !strings.Contains(string(args), "mac-check") {
		t.Fatalf("ran %q", args)
	}
	write("echo '! could not read the drives'\nexit 1\n")
	if got, err := a.MacCheck(); err == nil || got != "" || err.Error() != "could not read the drives" {
		t.Fatalf("a run that failed: %q, %v", got, err)
	}
}
