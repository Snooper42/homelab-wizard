// Package turn is the homelab's queue for changes, shared by every
// process that makes one: the app, homelab serve for a phone, the agent's
// nightly backup and update, and homelab in a terminal. Two of them
// changing the apps at once (an update in the app while the nightly backup
// stops a database, or a phone's Restart in the middle of it) would race
// on Docker Compose. Each job that changes something takes a ticket in
// data/turns, named by when it asked; it goes when its ticket is the
// oldest held by a process still running, and its ticket goes when it
// ends, however it ends. A process that died leaves a ticket no one
// waits for. A job's own children (homelab backup from homelab update)
// have its turn already: it is passed down in HOMELAB_TURN.
package turn

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/proc"
)

// Env names the ticket a process holds, for its children.
const Env = "HOMELAB_TURN"

// Ticket is one job's place: which process, what it does, when it asked.
type Ticket struct {
	PID  int       `json:"pid"`
	What string    `json:"what"`
	At   time.Time `json:"at"`
	// Host is the machine it was made on: one that came with a homelab
	// folder copied from another machine stands for no job here.
	Host string `json:"host,omitempty"`
	file string
}

// Dir is where the tickets are.
func Dir(root string) string { return filepath.Join(root, "data", "turns") }

// What tests replace: this process, whether one runs, how often a job
// that waits looks again, and how old a ticket may be before it is taken
// for one a process left behind (a process ID used again after a crash).
// hostname is this machine's name, as tickets keep it.
func hostname() string {
	h, _ := os.Hostname()
	return h
}

var (
	pid     = os.Getpid
	alive   = proc.Alive
	started = proc.Started
	now     = time.Now
	poll    = 250 * time.Millisecond
	MaxAge  = 12 * time.Hour
	// Ahead is how far a ticket's time may be ahead of this clock (another
	// process's clock read a moment later) before it is taken for one that
	// holds no one up.
	Ahead = 10 * time.Minute
)

// Take waits for this process's turn to change the homelab and holds it
// until release. waiting is told the job ahead whenever it changes, so the
// one that waits can say what it waits for. A ctx that ends while it waits
// gives up its place.
func Take(ctx context.Context, root, what string, waiting func(ahead Ticket)) (release func(), err error) {
	if held := os.Getenv(Env); held != "" {
		if _, err := os.Stat(held); err == nil {
			return func() {}, nil // a child of the job that has the turn
		}
	}
	file, err := wait(ctx, root, what, waiting)
	if err != nil {
		return nil, err
	}
	_ = os.Setenv(Env, file)
	return func() {
		_ = os.Unsetenv(Env)
		_ = os.Remove(file)
	}, nil
}

// Hold is Take for a part of a process that goes on doing other things (the
// agent): the turn is that part's alone. Its environment, which every other
// job the process starts would take for its own turn, stays as it was.
func Hold(ctx context.Context, root, what string) (release func(), err error) {
	file, err := wait(ctx, root, what, nil)
	if err != nil {
		return nil, err
	}
	return func() { _ = os.Remove(file) }, nil
}

// asking keeps two jobs of this process from being given the same ticket.
var asking sync.Mutex

// ticket puts a new ticket in dir. Tickets are named by when they asked, and
// a clock can read the same for two jobs of one process (Windows' moves on
// in steps): the later one asked a nanosecond after.
func ticket(dir, what string) (string, error) {
	asking.Lock()
	defer asking.Unlock()
	t := Ticket{PID: pid(), What: what, At: now().UTC(), Host: hostname()}
	name := func() string { return filepath.Join(dir, fmt.Sprintf("%020d-%d.json", t.At.UnixNano(), t.PID)) }
	file := name()
	for {
		if _, err := os.Lstat(file); err != nil {
			break
		}
		t.At = t.At.Add(time.Nanosecond)
		file = name()
	}
	data, _ := json.Marshal(t)
	// Whole or not at all: a ticket read half-written would be taken for
	// one a process left behind, and cleared.
	return file, lockedfile.Write(file, data, 0o600)
}

// wait puts a ticket in and waits until it is first; file is the ticket.
func wait(ctx context.Context, root, what string, waiting func(ahead Ticket)) (file string, err error) {
	dir := Dir(root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if file, err = ticket(dir, what); err != nil {
		return "", err
	}
	told := ""
	for {
		ahead, ok := First(root)
		if !ok || ahead.file == file {
			return file, nil
		}
		if waiting != nil && ahead.file != told {
			told = ahead.file
			waiting(ahead)
		}
		select {
		case <-ctx.Done():
			_ = os.Remove(file)
			return "", ctx.Err()
		case <-time.After(poll):
		}
	}
}

// First is the job whose turn it is: the oldest ticket held by a process
// still running. Tickets a process left behind are cleared on the way.
func First(root string) (Ticket, bool) {
	all := Queue(root)
	if len(all) == 0 {
		return Ticket{}, false
	}
	return all[0], true
}

// Queue is every job with a ticket, the one whose turn it is first.
func Queue(root string) []Ticket {
	dir := Dir(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names) // named by when they asked
	var out []Ticket
	for _, n := range names {
		file := filepath.Join(dir, n)
		var t Ticket
		data, err := os.ReadFile(file)
		if err != nil {
			continue // its job ended as we looked
		}
		// A ticket dated ahead of now (a clock set back, or a file someone
		// else made) would never grow too old: it holds no one up either.
		bad := json.Unmarshal(data, &t) != nil
		age := time.Since(t.At)
		// A ticket's process that started after it asked is another program
		// given the ID later (after a restart): the job is gone. A minute
		// old at least, so a job waiting its turn doesn't ask ps four times
		// a second.
		since := t.At
		if age < time.Minute {
			since = time.Time{}
		}
		if bad || t.PID <= 0 || t.Host != hostname() || !(proc.Process{Alive: alive, Started: started}).Holds(t.PID, since) || age > MaxAge || age < -Ahead {
			_ = os.Remove(file)
			continue
		}
		t.file = file
		out = append(out, t)
	}
	return out
}
