package media

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// A tool a job runs can open programs of its own: Calibre opens a whole
// browser to look a book up. When that tool is stopped for taking too long,
// or the job is, what it opened stayed for days: a row each in the computer's
// own list of what runs, near 1 GB together (the owner, Dec 24). leftovers
// closes them: only what this job was seen to open, and only once whatever
// opened it has ended.
type leftovers struct {
	job  int             // the job's own process
	seen map[int]running // what it opened, by process ID
	lost map[int]bool    // of those, the ones on their own at the last look
}

// running is one process as ps lists it. started tells a process from a
// later one given the same ID.
type running struct {
	parent  int
	started string
	path    string
}

// leftoverEvery is how often a job's programs are looked at; tests change it.
var leftoverEvery = 5 * time.Second

// listRunning reads every process, nil where that can't be done (Windows,
// where a job's programs are left as they are). Tests replace it.
var listRunning = func() map[int]running {
	if runtime.GOOS == "windows" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "ps", "-A", "-ww", "-o", "pid=,ppid=,lstart=,comm=")
	c.Env = append(os.Environ(), "LC_ALL=C")
	out, err := c.Output()
	if err != nil {
		return nil
	}
	return parseRunning(out)
}

// closeProcess ends one; tests replace it.
var closeProcess = func(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

// parseRunning reads "pid ppid Thu Dec 24 17:00:00 2026 path with spaces".
func parseRunning(data []byte) map[int]running {
	out := map[int]running{}
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) < 8 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		parent, err2 := strconv.Atoi(f[1])
		if err == nil && err2 == nil {
			out[pid] = running{parent, strings.Join(f[2:7], " "), strings.Join(f[7:], " ")}
		}
	}
	return out
}

// stays is a program that outlives a job on purpose: the container engine,
// which a docker command can wake, and the homelab's own.
func stays(p string) bool {
	switch path.Base(p) {
	case "docker", "dockerd", "containerd", "colima", "limactl", "homelab", "homelab-wizard":
		return true
	}
	return strings.Contains(p, "/OrbStack.app/") || strings.Contains(p, "/Docker.app/") || strings.Contains(p, "/Homelab Wizard.app/")
}

// look notes what the job has open, and closes what is on its own at two
// looks in a row, or at once when the job is over.
func (l *leftovers) look(now map[int]running, over bool) {
	if now == nil {
		return
	}
	for pid, was := range l.seen {
		if p, ok := now[pid]; !ok || p.started != was.started {
			delete(l.seen, pid)
			delete(l.lost, pid)
		}
	}
	mine := func(pid int) bool { _, ok := l.seen[pid]; return ok || (pid == l.job && !over) }
	for more := true; more; {
		more = false
		for pid, p := range now {
			if pid > 1 && pid != l.job && !mine(pid) && mine(p.parent) && !stays(p.path) {
				l.seen[pid], more = p, true
			}
		}
	}
	lost := map[int]bool{}
	for pid := range l.seen {
		// Its opener ended when nothing of the job's is above it any more.
		if up := now[pid].parent; over || !mine(up) {
			lost[pid] = true
		}
	}
	for pid := range lost {
		if over || l.lost[pid] {
			closeProcess(pid)
		}
	}
	l.lost = lost
}

// tidyUp follows the job whose process is pid; the function it gives ends
// that, closing what the job left, and is called once the job is over.
func tidyUp(pid int) (done func()) {
	l := &leftovers{job: pid, seen: map[int]running{}, lost: map[int]bool{}}
	stop, ended, every, list := make(chan struct{}), make(chan struct{}), leftoverEvery, listRunning
	go func() {
		defer close(ended)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-stop:
				l.look(list(), true)
				return
			case <-t.C:
				l.look(list(), false)
			}
		}
	}()
	return func() { close(stop); <-ended }
}
