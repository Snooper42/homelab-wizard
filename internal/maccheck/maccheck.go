// Package maccheck is homelab mac-check: one look at the real machine that answers, a line each, the items in
// docs/Known Issues.md that a command can prove without anyone looking at a screen.
//
// Two rules hold for every check. It only reads: the homelab's own records, what Docker says of the containers, and
// commands that print. And what it says is fixed words and numbers of its own, never a word it read (a name, a title, an
// address, an error), as people paste the answer in public.
package maccheck

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/library"
)

// State is what a check found.
type State string

// The three answers. CantTell is for what isn't installed, hasn't happened yet, or couldn't be read: never a pass.
const (
	OK       State = "ok"
	No       State = "no"
	CantTell State = "can't tell"
)

// Result is one check's answer and a few words of why.
type Result struct {
	State State
	Words string
}

func ok(format string, args ...any) Result { return Result{OK, fmt.Sprintf(format, args...)} }
func no(format string, args ...any) Result { return Result{No, fmt.Sprintf(format, args...)} }
func cantTell(format string, args ...any) Result {
	return Result{CantTell, fmt.Sprintf(format, args...)}
}

// Machine is what the checks read, so that tests stand in for it.
type Machine struct {
	Root    string // the homelab folder
	Home    string // the person's own folder
	Staging string // recovery-staging, where the night's dumps are
	Now     time.Time
	Env     map[string]string // .env
	PID     int               // this command's own, which it doesn't count
	UID     int

	// Up is whether Docker answered; Containers is what it runs, and App an app's container when that runs.
	Up         bool
	Containers []docker.Container
	App        func(id string) (docker.Container, bool)

	// Exec runs a command that only prints in a container, Run one on this machine, and Self one of homelab's own.
	Exec func(ctx context.Context, container string, args ...string) ([]byte, error)
	Run  func(ctx context.Context, name string, args ...string) ([]byte, error)
	Self func(ctx context.Context, args ...string) (string, error)
	HTTP *http.Client

	// Files is how the homelab folder stands to the newest release known here, without asking GitHub.
	Files func(ctx context.Context) (behind int, unfinished bool, err error)
	// Memory is what the whole homelab takes, in bytes; false where it can't be told.
	Memory func(ctx context.Context) (uint64, bool)
	// Python is the app's own, "" where it brings none.
	Python func() string
	// Drive is whether a container uses an external drive that is here, and whether it can no longer read it.
	Drive func(ctx context.Context, c docker.Container) (uses, lost bool)
	// Helpers are the databases and caches in here that nothing needs once these apps are gone.
	Helpers func(gone, here []string) []string
	// Tidy is Fix all as Library shows it, from what's on record, and when the libraries were last looked at.
	Tidy func(ctx context.Context) (*library.FixAll, time.Time)
}

// Check is one item of docs/Known Issues.md.
type Check struct {
	Issue string // "0193"
	Look  func(ctx context.Context, m *Machine) Result
}

// checkWait is how long one check may take.
const checkWait = 45 * time.Second

// Answer is a check and what it found.
type Answer struct {
	Issue string
	Result
}

// Run does every check, several at once, and answers in their order.
func Run(ctx context.Context, m *Machine, checks []Check) []Answer {
	out := make([]Answer, len(checks))
	var wg sync.WaitGroup
	free := make(chan struct{}, 6)
	for i, c := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			free <- struct{}{}
			defer func() { <-free }()
			out[i] = Answer{c.Issue, look(ctx, m, c)}
		}()
	}
	wg.Wait()
	return out
}

// look is one check in its own time. One that breaks on something unforeseen can't tell, and the others go on.
func look(ctx context.Context, m *Machine, c Check) (r Result) {
	ctx, cancel := context.WithTimeout(ctx, checkWait)
	defer cancel()
	defer func() {
		if recover() != nil {
			r = cantTell("the check itself broke")
		}
	}()
	return c.Look(ctx, m)
}

// Write prints the answers, a line each, and the count of each kind.
func Write(w io.Writer, answers []Answer) {
	n := map[State]int{}
	for _, a := range answers {
		n[a.State]++
		fmt.Fprintf(w, "ISSUE-%s  %-10s  %s\n", a.Issue, a.State, a.Words)
	}
	fmt.Fprintf(w, "%d checks: %d ok, %d no, %d can't tell\n", len(answers), n[OK], n[No], n[CantTell])
}
