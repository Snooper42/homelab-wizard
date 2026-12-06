package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/proc"
)

// One watchdog run at a time: the schedule's every 15 minutes, and Check now
// from Home. Two at once would each read the apps and the drives, and could
// count one failure twice toward its alert. A run waits for the one before
// it, which takes seconds to a minute.
var (
	watchdogPoll = 250 * time.Millisecond
	// watchdogStale is how old a lock may be before it is taken over: a run
	// stuck that long (a drive that doesn't answer) holds no one up.
	watchdogStale = 10 * time.Minute
)

type watchdogHolder struct {
	PID   int       `json:"pid"`
	Start time.Time `json:"start"`
}

func watchdogLockPath(root string) string { return filepath.Join(root, "data", "watchdog.lock") }

// watchdogLock waits for the watchdog's lock and holds it until release. A
// lock whose process is gone, or that is older than watchdogStale, is taken
// over.
func (h *homelab) watchdogLock(ctx context.Context) (release func(), err error) {
	path := watchdogLockPath(h.Root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	me := watchdogHolder{PID: os.Getpid(), Start: time.Now().UTC()}
	data, _ := json.Marshal(me)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, werr := f.Write(data)
			if cerr := f.Close(); werr == nil {
				werr = cerr
			}
			if werr != nil {
				_ = os.Remove(path)
				return nil, werr
			}
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		var held watchdogHolder
		raw, rerr := os.ReadFile(path)
		gone := false
		switch {
		case rerr != nil: // let go a moment ago: try again
		case json.Unmarshal(raw, &held) != nil:
			// Being written this moment, or left half-written by a run that died.
			fi, serr := os.Stat(path)
			gone = serr == nil && time.Since(fi.ModTime()) > 5*time.Second
		default:
			gone = !(proc.Process{Alive: proc.Alive, Started: proc.Started}).Holds(held.PID, held.Start) || time.Since(held.Start) > watchdogStale
		}
		if gone {
			_ = os.Remove(path)
			continue
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(watchdogPoll):
		}
	}
}
