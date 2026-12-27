package library

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Lately is Home's second column: what runs now, and what was done by itself
// or from another device in the last day. It reads only the homelab's own
// files, never a library's drive, so Home can ask while it shows.
type Lately struct {
	Running   TidyRunning   `json:"running"`
	Shrinking []LatelyVideo `json:"shrinking"`
	Done      []LatelyDone  `json:"done"`
}

// LatelyVideo is a film or episode Tdarr shrinks now, and of which library
// (movies or tv).
type LatelyVideo struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Percent int    `json:"percent"`
}

// LatelyDone is one line of what was done: a few words, the rest on hover.
type LatelyDone struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
	More string    `json:"more,omitempty"`
}

const (
	// latelyFor is how long a line stays: things don't hang around.
	latelyFor = 24 * time.Hour
	// latelyMost is how many lines there are at most.
	latelyMost = 5
	// latelySettled is how long a job runs before Home says so: the inbox's
	// look every few minutes is over in seconds.
	latelySettled = 10 * time.Second
)

// ReadLately reads it for the homelab at root.
func ReadLately(root string, now time.Time) (Lately, error) {
	out := Lately{Shrinking: []LatelyVideo{}, Done: []LatelyDone{}}
	if r := Lock(root); r.Lock != nil && now.Sub(r.Lock.Start) >= latelySettled {
		out.Running = r
	}
	home, _ := os.UserHomeDir()
	for _, kind := range []string{"movies", "tv"} {
		if s := engineShrinking(home, kind, now); s != nil {
			for _, v := range s.On {
				out.Shrinking = append(out.Shrinking, LatelyVideo{Kind: kind, Name: v.Name, Percent: v.Percent})
			}
		}
	}
	done, err := history.List(root, history.Filter{Limit: 200})
	if err != nil {
		return out, err
	}
	out.Done = latelyDone(done, media.LoadRecord(root).Activity, now)
	return out, nil
}

// latelyDone is the last day's lines, newest first. What this computer was
// told to do was seen as it happened; settings and Finances aren't news.
func latelyDone(done []history.Entry, library []media.Activity, now time.Time) []LatelyDone {
	since := now.Add(-latelyFor)
	lines := []LatelyDone{}
	var updated []string
	var updatedAt time.Time
	for _, e := range done {
		if e.At.Before(since) {
			continue
		}
		switch e.Kind {
		case "update":
			if name, ok := strings.CutPrefix(e.Text, "Updated "); ok && !slices.Contains(updated, name) {
				updated = append(updated, name)
			}
			if e.At.After(updatedAt) {
				updatedAt = e.At
			}
			continue
		case "heal", "rollback", "cleanup", "add", "books":
		case "stop", "restart", "remove":
			if e.Who == history.ThisComputer {
				continue
			}
		default:
			continue
		}
		text, more, _ := strings.Cut(e.Text, ": ")
		lines = append(lines, LatelyDone{At: e.At, Text: text, More: more})
	}
	switch len(updated) {
	case 0:
	case 1:
		lines = append(lines, LatelyDone{At: updatedAt, Text: "Updated " + updated[0]})
	default:
		slices.Sort(updated)
		lines = append(lines, LatelyDone{At: updatedAt, Text: "Updated " + strconv.Itoa(len(updated)) + " apps", More: strings.Join(updated, ", ")})
	}
	for _, a := range library {
		if !a.At.Before(since) {
			lines = append(lines, LatelyDone{At: a.At, Text: a.Text, More: a.Sub})
		}
	}
	slices.SortStableFunc(lines, func(a, b LatelyDone) int { return b.At.Compare(a.At) })
	// The same thing again that day is one line, its newest.
	seen := map[string]bool{}
	lines = slices.DeleteFunc(lines, func(l LatelyDone) bool {
		again := seen[l.Text]
		seen[l.Text] = true
		return again
	})
	return lines[:min(len(lines), latelyMost)]
}
