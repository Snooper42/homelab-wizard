package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLeftoversClosesOnlyWhatTheJobOpened(t *testing.T) {
	var closed []int
	was := closeProcess
	closeProcess = func(pid int) { closed = append(closed, pid) }
	defer func() { closeProcess = was }()
	take := func() []int { sort.Ints(closed); c := closed; closed = nil; return c }

	const at = "Thu Dec 24 17:00:00 2026"
	now := map[int]running{
		1:   {0, at, "/sbin/launchd"},
		100: {1, at, "/usr/bin/python3"},
		101: {100, at, "/Applications/calibre.app/Contents/MacOS/fetch-ebook-metadata"},
		102: {101, at, "/x/camoufox"},
		103: {102, at, "/x/plugin-container"},
		104: {100, at, "/usr/local/bin/docker"},
		200: {1, at, "/x/camoufox"}, // one the owner opened: never this job's
		201: {200, at, "/x/plugin-container"},
	}
	l := &leftovers{job: 100, seen: map[int]running{}, lost: map[int]bool{}}
	l.look(now, false)
	if c := take(); c != nil {
		t.Fatalf("closed %v while everything was in use", c)
	}
	// Calibre is stopped for taking too long: the browser it opened is on its own.
	delete(now, 101)
	now[102] = running{1, at, "/x/camoufox"}
	l.look(now, false)
	if c := take(); c != nil {
		t.Fatalf("closed %v at the first look: it may be ending by itself", c)
	}
	l.look(now, false)
	if c := take(); !reflect.DeepEqual(c, []int{102}) {
		t.Fatalf("closed %v, want the browser", c)
	}
	// Its tab, then on its own too; its ID is given to a program of the owner's before the job ends.
	delete(now, 102)
	now[103] = running{1, "Thu Dec 24 17:09:00 2026", "/Applications/Mail.app/Contents/MacOS/Mail"}
	now[105] = running{100, at, "/usr/bin/caffeinate"}
	l.look(now, false)
	delete(now, 100)
	l.look(now, true)
	if c := take(); !reflect.DeepEqual(c, []int{105}) {
		t.Fatalf("at the end closed %v, want 105 alone", c)
	}
	// A list that can't be read closes nothing.
	l.look(nil, true)
	if c := take(); c != nil {
		t.Fatalf("closed %v on no list", c)
	}
}

func TestParseRunningKeepsAPathWithSpaces(t *testing.T) {
	got := parseRunning([]byte("  12   1 Thu Dec  4 07:05:09 2026     /Applications/OrbStack Helper.app/x y\nshort line\n"))
	want := map[int]running{12: {1, "Thu Dec 4 07:05:09 2026", "/Applications/OrbStack Helper.app/x y"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

// With real programs: one whose opener was killed, in a session of its own as a browser's is, is gone after the job.
func TestAJobLeavesNothingRunning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no ps on Windows; a job's programs are left as they are there")
	}
	every := leftoverEvery
	leftoverEvery = 60 * time.Millisecond
	defer func() { leftoverEvery = every }()
	note := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// The job, a tool it runs, and what the tool opens; then the tool is killed, as a time limit does.
	job := exec.CommandContext(ctx, "sh", "-c", `sh -c 'sleep 300 & echo $! > "$0"; wait' "$0" & tool=$!; sleep 1; kill -9 $tool; sleep 1`, note)
	if err := job.Start(); err != nil {
		t.Fatal(err)
	}
	done := tidyUp(job.Process.Pid)
	_ = job.Wait()
	done()
	b, err := os.ReadFile(note)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	for i := 0; i < 50; i++ {
		if p, ok := listRunning()[pid]; !ok || strings.Contains(p.path, "defunct") {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	closeProcess(pid)
	t.Errorf("process %d still runs after the job", pid)
}
