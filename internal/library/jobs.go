// Running a job: the lock, starting and stopping, and the engines' events passed on.

package library

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// readEvents sends each line as an event: the engines' JSON as it is, the
// CLI's own lines (homelab media arr) as "info".
func readEvents(r io.Reader, send func(map[string]any)) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev map[string]any
		if strings.HasPrefix(line, "{") && json.Unmarshal([]byte(line), &ev) == nil && ev["type"] != nil {
			send(ev)
			continue
		}
		// A line the command marked ✗ is a failure (red on the screen); the rest are what it says.
		typ := "info"
		if strings.HasPrefix(line, "✗") {
			typ = "fail"
		}
		send(map[string]any{"type": typ, "text": strings.TrimSpace(strings.TrimLeft(line, " ✓!✗•"))})
	}
}

// tailLines keeps the last lines a command wrote, for its error.
type tailLines struct {
	mu    sync.Mutex
	lines []string
}

func (t *tailLines) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, l := range strings.Split(string(p), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			t.lines = append(t.lines, l)
		}
	}
	if len(t.lines) > 20 {
		t.lines = t.lines[len(t.lines)-20:]
	}
	return len(p), nil
}

func (t *tailLines) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := len(t.lines) - 1; i >= 0; i-- {
		l := strings.TrimLeft(t.lines[i], "✗ ")
		if !strings.HasPrefix(l, "exit status") {
			return l
		}
	}
	return ""
}

// TidyRunning is a Tidy Up job that holds the lock (another window's, the
// agent's, a terminal's), and where its log says it has got to.
type TidyRunning struct {
	Lock *media.Lock     `json:"lock,omitempty"`
	Now  media.Following `json:"now"`
}

// Lock is the job holding Tidy Up's lock now, if any, with its step and
// bar: light enough for the screen to ask every few seconds while one runs
// (TidyUp also checks this machine's tools, which takes longer).
func Lock(root string) TidyRunning {
	l, running := media.ReadLock(root)
	if !running {
		return TidyRunning{}
	}
	return TidyRunning{Lock: &l, Now: media.Follow(root, l)}
}

// StopElsewhere asks a job this window didn't start (the agent's
// Collect, a terminal's run) to stop at its next safe point, as Stop asks
// the window's own: only the job the screen showed (its process and when
// it took the lock), and only while that process is still the one that
// took it (media.ReadLock: a process ID handed to another program since is
// not), read again just before it's asked. A job that has ended is
// nothing to stop.
func StopElsewhere(root string, pid int, start string) error {
	shown, err := time.Parse(time.RFC3339Nano, start)
	if err != nil {
		return errors.New("that isn't a job Library showed")
	}
	l, running := media.ReadLock(root)
	if !running {
		// Ended, or its process ID is another program's now: nothing of it is left to stop.
		return nil
	}
	if l.PID != pid || !l.Start.Equal(shown) {
		return errors.New("another Library job is running now; stop that one from its own card")
	}
	if pid <= 1 || pid == os.Getpid() {
		return errors.New("that job is this window's own: use its Stop")
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	// Read once more, just before: the process may have ended and its ID gone to another program.
	if again, ok := media.ReadLock(root); !ok || again.PID != pid || !again.Start.Equal(shown) {
		return nil
	}
	return Interrupt(p)
}

// StopFix asks a Fix all another window or device started to stop where it's safe, as its own Stop does. One that has
// ended is nothing to stop.
func StopFix(root string) error {
	st := LoadFix(root)
	if st.Running() == "" {
		return nil
	}
	if st.Now.PID <= 1 || st.Now.PID == os.Getpid() {
		return errors.New("that job is this window's own: use its Stop")
	}
	p, err := os.FindProcess(st.Now.PID)
	if err != nil {
		return err
	}
	return Interrupt(p)
}

// Interrupt asks a job to stop as Ctrl-C would, so the engine saves where
// it got to; Windows has no such signal for another process: it ends.
func Interrupt(p *os.Process) error {
	if goruntime.GOOS == "windows" {
		return p.Kill()
	}
	return p.Signal(os.Interrupt)
}

// Job is the one Library job a window, or homelab serve, runs at a time, for Stop.
type Job struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

// Start takes the job's place: the context the job runs in, and done, for when it ends. Another
// job running is an error.
func (j *Job) Start(parent context.Context) (context.Context, func(), error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cancel != nil {
		return nil, nil, errors.New("a Library job is running: wait for it, or stop it")
	}
	ctx, cancel := context.WithCancel(parent)
	j.cancel = cancel
	return ctx, func() {
		j.mu.Lock()
		j.cancel = nil
		j.mu.Unlock()
		cancel()
	}, nil
}

// Stop stops the job running, if any; the engine saves where it got to.
func (j *Job) Stop() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cancel != nil {
		j.cancel()
	}
}

// ErrStopped is a job's end when Stop stopped it.
var ErrStopped = errors.New("stopped: it picks up where it left off next time")

// Prepare is the command line for one of the screen's jobs (Args), refusing a Needs a look
// answer for a download Needs a look no longer lists.
func Prepare(root, kind, action string, args []string, yes bool, staged func([]string) ([]string, error)) ([]string, error) {
	cli, err := Args(kind, action, args, yes, staged)
	if err != nil {
		return nil, err
	}
	// Needs a look's answers move only what Needs a look listed.
	if kind == "inbox" && NeedsAnswer(action) {
		asked := args[:1]
		if action == "leave" {
			asked = args
		}
		for _, p := range asked {
			if !NeedsListed(root, p) {
				return nil, errors.New("that download isn't waiting in Needs a look any more")
			}
		}
	}
	// Let go moves only what was marked, and is still unwatched.
	if action == "letgo" {
		if err := letGoArgs(root, kind, args); err != nil {
			return nil, err
		}
	}
	return cli, nil
}

// Run runs a job's command (homelab media …, from Prepare's command line), sending each of the
// engine's events as it comes. Its context ending asks the engine to stop as Ctrl-C would, so it
// saves where it got to. A failure says its reason, not "exit status 1": what the command wrote
// last on its errors, or the last line it marked ✗.
func Run(c *exec.Cmd, emit func(map[string]any)) error {
	c.Cancel = func() error { return Interrupt(c.Process) }
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	var tail, failed tailLines
	c.Stderr = &tail
	if err := c.Start(); err != nil {
		return err
	}
	readEvents(out, func(ev map[string]any) {
		// What the command said went wrong, on its own output (ffmpeg not installed): the reason, if it fails.
		if ev["type"] == "fail" {
			_, _ = failed.Write([]byte(fmt.Sprint(ev["text"]) + "\n"))
		}
		emit(ev)
	})
	err = c.Wait()
	if err != nil {
		for _, t := range []*tailLines{&tail, &failed} {
			if why := t.last(); why != "" {
				return errors.New(why)
			}
		}
	}
	return err
}

// OrganizeKinds are the libraries Organize files into; auto files each by what it is.
var OrganizeKinds = []string{"music", "movies", "tv", "books", "audiobooks", "auto"}
