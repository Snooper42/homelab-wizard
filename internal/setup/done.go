package setup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// donePath keeps the manual steps marked done, next to the homelab's data.
func donePath(root string) string { return filepath.Join(root, "data", "setup.json") }

// saved is data/setup.json: the manual steps marked done, the optional
// ones marked not needed, and when Setup was first opened. Nothing of it is
// in .env, so marking a step never touches a setting.
type saved struct {
	Done    map[string]bool `json:"done"`
	Skipped map[string]bool `json:"skipped,omitempty"`
	Since   time.Time       `json:"since,omitzero"`
	// Asked is what was wrong the last time an app could be asked, by step (Remember).
	Asked map[string]Asked `json:"asked,omitempty"`
}

func load(root string) saved {
	data, _ := os.ReadFile(donePath(root))
	return parseSaved(data)
}

func parseSaved(data []byte) saved {
	var f saved
	_ = json.Unmarshal(data, &f)
	if f.Done == nil {
		f.Done = map[string]bool{}
	}
	if f.Skipped == nil {
		f.Skipped = map[string]bool{}
	}
	return f
}

// change changes data/setup.json under the lock beside it, and saves it
// whole (only this account's to read) when change says it changed: the
// app and homelab setup each write it.
func change(root string, change func(*saved) bool) error {
	return lockedfile.Update(donePath(root), 0o600, func(old []byte) ([]byte, bool) {
		f := parseSaved(old)
		if !change(&f) {
			return nil, false
		}
		data, err := json.MarshalIndent(f, "", "  ")
		return data, err == nil
	})
}

// LoadDone reads the manual steps marked done.
func LoadDone(root string) map[string]bool { return load(root).Done }

// MarkDone records a manual step as done (or not).
func MarkDone(root, id string, done bool) error {
	return change(root, func(f *saved) bool {
		if done {
			f.Done[id] = true
		} else {
			delete(f.Done, id)
		}
		return true
	})
}

// LoadSkipped reads the optional steps marked not needed.
func LoadSkipped(root string) map[string]bool { return load(root).Skipped }

// ErrNotOptional is Skip's answer for a step Setup needs: only an optional
// one (stage 3: the tunnel, the backups, the alerts) can be not needed.
var ErrNotOptional = errors.New("only an optional step can be marked not needed")

// Skip records an optional step as not needed (or needed again): it is
// then neither counted nor asked for, on Setup, Home or Settings.
func Skip(root, id string, skip bool) error {
	if stages[id] != StageMore {
		return ErrNotOptional
	}
	return change(root, func(f *saved) bool {
		if skip == f.Skipped[id] {
			return false
		}
		if skip {
			f.Skipped[id] = true
		} else {
			delete(f.Skipped, id)
		}
		return true
	})
}

// Started is when Setup was first opened (FirstSeen), without recording
// it: zero when it never was.
func Started(root string) time.Time { return load(root).Since }

// FirstSeen is when Setup was first opened for the homelab at root,
// noted now if it never was.
func FirstSeen(root string) time.Time {
	if f := load(root); !f.Since.IsZero() {
		return f.Since
	}
	var since time.Time
	_ = change(root, func(f *saved) bool {
		if since = f.Since; !since.IsZero() {
			return false
		}
		since = time.Now().UTC().Truncate(time.Second)
		f.Since = since
		return true
	})
	if since.IsZero() { // the record could not be written: now, unsaved
		since = time.Now().UTC().Truncate(time.Second)
	}
	return since
}
