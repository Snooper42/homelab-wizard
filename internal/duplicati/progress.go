package duplicati

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// StuckAfter is how long a running backup may show no change before it is
// said to wait: a changed byte anywhere starts it again.
const StuckAfter = 5 * time.Minute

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
	case p.Phase == "" || strings.Contains(p.Phase, "Begin") || strings.Contains(p.Phase, "PreBackup"):
		words = "checking"
	case p.Phase == "Backup_ProcessingFiles":
		words = "backing up"
		if p.TotalFileSize > 0 && !p.StillCounting {
			// In fives, so that a log of it stays short.
			words = fmt.Sprintf("%d%%", min(99, 100*(p.ProcessedFileSize+p.CurrentFileoffset)/p.TotalFileSize)/5*5)
		}
	}
	if words == f.said {
		return ""
	}
	f.said = words
	return words
}

// watch says how far backup id is, until ctx ends. What it can't read it
// says nothing of: the backup's own end tells how it went.
func (c *Client) watch(ctx context.Context, id string, say func(string)) {
	var f follow
	for {
		var raw json.RawMessage
		if c.call(ctx, http.MethodGet, "/api/v1/progressstate", nil, &raw) == nil {
			if words := f.next(raw, id, time.Now()); words != "" && ctx.Err() == nil {
				say(words)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pollEvery):
		}
	}
}
