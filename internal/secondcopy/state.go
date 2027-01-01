package secondcopy

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// State is what was picked and how the last run went (data/second-copy.json).
type State struct {
	To      string    `json:"to,omitempty"` // the copy's folder; "" is off
	ID      string    `json:"id,omitempty"`
	Folders []string  `json:"folders,omitempty"`
	Since   time.Time `json:"since,omitzero"` // when it was turned on
	// Last is the last run that got to its end, Tried the last of any, and
	// Problem why that one didn't.
	Last    *Result   `json:"last,omitempty"`
	Tried   time.Time `json:"tried,omitzero"`
	Problem string    `json:"problem,omitempty"`
	Kind    string    `json:"kind,omitempty"` // of Problem: away, room, stopped, or other
	Doing   *Doing    `json:"doing,omitempty"`
}

// Doing is a run under way: one that hasn't said so for a while died.
type Doing struct {
	Beat   time.Time `json:"beat"`
	Folder string    `json:"folder,omitempty"`
	Done   int64     `json:"done"`
	Total  int64     `json:"total"`
	Stop   bool      `json:"stop,omitempty"` // asked to stop
}

// What Kind says.
const (
	Away    = "away"
	Room    = "room"
	Stopped = "stopped"
	Other   = "other"
)

const (
	hour = 5 // the night's run is due from 5:00, after the backup and the updates
	dead = 3 * time.Minute
	// Late is how long without a run that got to its end before it is an alert.
	Late = 7 * 24 * time.Hour
)

var (
	// ErrRunning is a run asked for while one is under way.
	ErrRunning = errors.New("the second copy is being made already")
	// ErrOff is a run with no drive picked.
	ErrOff = errors.New("no second copy is set up")
	beat   = 2 * time.Second
)

// Path is where the state is kept in the homelab folder.
func Path(root string) string { return filepath.Join(root, "data", "second-copy.json") }

// On reports whether a drive is picked.
func (s State) On() bool { return s.To != "" }

// Running reports whether a run is under way.
func (s State) Running(now time.Time) bool { return s.Doing != nil && now.Sub(s.Doing.Beat) < dead }

// Due reports whether the night's run should start: none tried since 5:00
// today, and one that couldn't is tried again in an hour while the drive is
// away, else in six.
func (s State) Due(now time.Time) bool {
	if !s.On() || s.Running(now) {
		return false
	}
	from := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	if now.Before(from) {
		from = from.AddDate(0, 0, -1)
	}
	switch {
	case s.Tried.Before(from):
		return now.Hour() >= hour || now.Sub(s.Tried) > 24*time.Hour
	case s.Problem == "", s.Kind == Stopped:
		return false
	case s.Kind == Away:
		return now.Sub(s.Tried) >= time.Hour
	}
	return now.Sub(s.Tried) >= 6*time.Hour
}

// Load reads the state; none, or one that can't be read, is off.
func Load(root string) State {
	var s State
	if data, err := lockedfile.Read(Path(root)); err == nil && json.Unmarshal(data, &s) != nil {
		return State{}
	}
	return s
}

// Change changes the state as it is now.
func Change(root string, change func(*State)) error {
	return lockedfile.Update(Path(root), 0o600, func(old []byte) ([]byte, bool) {
		var s State
		if len(old) > 0 && json.Unmarshal(old, &s) != nil {
			s = State{}
		}
		change(&s)
		data, err := json.MarshalIndent(s, "", "  ")
		return data, err == nil
	})
}

// Stop asks a run under way to stop.
func Stop(root string) error {
	return Change(root, func(s *State) {
		if s.Doing != nil {
			s.Doing.Stop = true
		}
	})
}

// Make runs the copy that is set up and keeps how it went, one at a time.
func Make(ctx context.Context, root, from string, letGo bool, room func(string) (uint64, error)) (Result, error) {
	var s State
	claimed := errors.New("unclaimed")
	if err := Change(root, func(now *State) {
		switch {
		case !now.On():
			claimed = ErrOff
		case now.Running(time.Now()):
			claimed = ErrRunning
		default:
			claimed = nil
			now.Doing = &Doing{Beat: time.Now()}
		}
		s = *now
	}); err != nil {
		return Result{}, err
	}
	if claimed != nil {
		return Result{}, claimed
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	at := make(chan Doing, 1)
	over := make(chan struct{})
	go func() {
		defer close(over)
		tick := time.NewTicker(beat)
		defer tick.Stop()
		var d Doing
		for {
			select {
			case <-ctx.Done():
				return
			case d = <-at:
				continue
			case <-tick.C:
			}
			stop := false
			_ = Change(root, func(now *State) {
				stop = now.To != s.To || now.Doing != nil && now.Doing.Stop
				if now.Doing != nil {
					d.Beat, d.Stop = time.Now(), stop
					now.Doing = &d
				}
			})
			if stop {
				cancel()
			}
		}
	}()
	r, err := Run(ctx, Job{From: from, To: s.To, ID: s.ID, Folders: s.Folders, LetGo: letGo, Free: room, Now: time.Now(),
		Progress: func(done, total int64, folder string) {
			select { // the newest only
			case <-at:
			default:
			}
			select {
			case at <- Doing{Done: done, Total: total, Folder: folder}:
			default:
			}
		}})
	cancel()
	<-over
	if saved := Change(root, func(now *State) {
		now.Doing = nil
		if now.To != s.To {
			return // turned off or moved meanwhile: this isn't about that one
		}
		now.Tried, now.Problem, now.Kind = time.Now(), "", ""
		if err == nil {
			now.Last = &r
			return
		}
		var full *NoRoomError
		now.Problem, now.Kind = err.Error(), Other
		switch {
		case errors.Is(err, ErrNotThere):
			now.Kind = Away
		case errors.As(err, &full):
			now.Kind = Room
		case errors.Is(err, context.Canceled):
			now.Problem, now.Kind = "stopped", Stopped
		}
	}); saved != nil && err == nil {
		err = saved
	}
	return r, err
}

// Trouble is what an alert says, "" while all is well. A drive put away for
// a few days is no alert.
func (s State) Trouble(now time.Time) string {
	if !s.On() || s.Running(now) {
		return ""
	}
	if s.Kind == Room {
		return "its drive is too full: free some space on it, or copy fewer folders (Backups)"
	}
	if s.Last != nil && s.Problem == "" {
		for _, h := range s.Last.Held {
			return h.ask()
		}
	}
	last := s.Since
	if s.Last != nil {
		last = s.Last.At
	}
	if now.Sub(last) < Late {
		return ""
	}
	if s.Kind == Away {
		return "not made for over a week: " + s.Problem
	}
	return "not made for over a week"
}

// Folders are the folders of the library that can be copied, without
// leave (the downloads, a cache).
func Folders(from string, leave func(path string) bool) []string {
	entries, err := os.ReadDir(from)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && FolderName(e.Name()) && !leave(filepath.Join(from, e.Name())) {
			out = append(out, e.Name())
		}
	}
	return out
}
