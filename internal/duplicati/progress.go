package duplicati

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// StuckAfter is how long a running backup may show no change before it is
// said to wait: a changed byte anywhere starts it again.
const StuckAfter = 5 * time.Minute

// GiveUpAfter is how long nothing at all may move before the wait for it
// ends with ErrStuck. A backup whose folder stopped answering never ends by
// itself, and keeps every other one waiting behind it.
const GiveUpAfter = 30 * time.Minute

// ErrStuck is a Duplicati that hasn't moved for GiveUpAfter. Its own Stop
// does nothing then (tried on 2.4.1.1): only starting it again does.
var ErrStuck = errors.New("The backup stopped moving. Open the backup folder's app on the Mac and let it finish syncing, then try again: that starts Duplicati again first") //nolint:staticcheck // shown as it is

// Paused is a backup that waits because Duplicati is paused, as Library does
// while it moves files.
const Paused = "paused"

// Waiting is a backup that hasn't moved for StuckAfter.
const Waiting = "waiting for the backup folder"

// follow turns what Duplicati says of the running backup into a few words,
// each said once: "checking", "45%", "finishing", or Waiting.
type follow struct {
	said, seen string
	moved      time.Time
}

// next is the words for one answer of progressstate, "" when they are the
// last ones again or it isn't about backup id. Its OverallProgress stays 0
// until a backup's end (seen on 2.4.1.1), so how far comes from the files read.
func (f *follow) next(raw []byte, id string, now time.Time) string {
	var p struct {
		BackupID          string
		Phase             string
		ProcessedFileSize int64
		CurrentFileoffset int64
		TotalFileSize     int64
		StillCounting     bool
	}
	if json.Unmarshal(raw, &p) != nil || p.BackupID != id {
		return ""
	}
	if string(raw) != f.seen {
		f.seen, f.moved = string(raw), now
	}
	words := "finishing"
	switch {
	case now.Sub(f.moved) >= StuckAfter:
		words = Waiting
	case p.Phase == "" || strings.Contains(p.Phase, "Begin") || strings.Contains(p.Phase, "PreBackup") || p.Phase == "Starting_Operation":
		words = "checking"
	case p.Phase == "Backup_ProcessingFiles":
		words = "backing up"
		if p.TotalFileSize > 0 && !p.StillCounting {
			// In fives, so that a log of it stays short.
			words = fmt.Sprintf("%d%%", min(99, 100*(p.ProcessedFileSize+p.CurrentFileoffset)/p.TotalFileSize)/5*5)
		}
	}
	return f.once(words)
}

// once is words, or "" when they were the last ones said.
func (f *follow) once(words string) string {
	if words == f.said {
		return ""
	}
	f.said = words
	return words
}

// behind is the words while backup id isn't the one Duplicati runs: st is
// its server state, and running the progress of the one that does.
func (f *follow) behind(st serverState, running []byte, id string, name func(string) string, now time.Time) string {
	if st.ProgramState == "Paused" {
		f.moved = now // paused on purpose, not stuck
		return f.once(Paused)
	}
	if st.ActiveTask == nil || st.ActiveTask.Item2 == id {
		return ""
	}
	if string(running) != f.seen {
		f.seen, f.moved = string(running), now
	}
	return f.once("waiting for " + name(st.ActiveTask.Item2))
}

// serverState is what of Duplicati's state a run looks at.
type serverState struct {
	ProgramState string
	// The task that runs (Item1) and its backup's ID (Item2).
	ActiveTask *struct {
		Item1 int64
		Item2 string
	}
}

// Still is what Duplicati runs right now: its task and that one's progress
// as it stands, "" when it runs nothing. The same words later mean it hasn't
// moved in between.
func (c *Client) Still(ctx context.Context) string {
	var st serverState
	var raw json.RawMessage
	if c.call(ctx, http.MethodGet, "/api/v1/serverstate", nil, &st) != nil || st.ActiveTask == nil {
		return ""
	}
	_ = c.call(ctx, http.MethodGet, "/api/v1/progressstate", nil, &raw)
	return fmt.Sprintf("%d %s", st.ActiveTask.Item1, raw)
}

// watch says how far backup id is, or what it waits behind, until ctx ends.
// What it can't read it says nothing of: the backup's own end tells how it
// went. stuck is called once nothing has moved for GiveUpAfter.
func (c *Client) watch(ctx context.Context, id string, name func(string) string, say func(string), stuck func()) {
	f := follow{moved: time.Now()}
	for {
		var raw json.RawMessage
		var of struct{ BackupID string }
		words := ""
		if c.call(ctx, http.MethodGet, "/api/v1/progressstate", nil, &raw) == nil && json.Unmarshal(raw, &of) == nil && of.BackupID == id {
			words = f.next(raw, id, time.Now())
		} else {
			var st serverState
			if c.call(ctx, http.MethodGet, "/api/v1/serverstate", nil, &st) == nil {
				words = f.behind(st, raw, id, name, time.Now())
			}
		}
		if ctx.Err() != nil {
			return
		}
		if words != "" {
			say(words)
		}
		if time.Since(f.moved) >= giveUpAfter {
			stuck()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pollEvery):
		}
	}
}

// giveUpAfter is GiveUpAfter; a test makes it shorter.
var giveUpAfter = GiveUpAfter
