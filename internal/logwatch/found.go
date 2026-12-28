package logwatch

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Found is what the watchdog's last look through every app's log and at the saved keys found (data/problems.json).
type Found struct {
	At time.Time `json:"at,omitzero"`
	// Apps are the problems that keep coming back, by app.
	Apps map[string][]Problem `json:"apps,omitempty"`
	// Keys are the saved keys turned away, by setting, and by what.
	Keys map[string]string `json:"keys,omitempty"`
	// Right is when a known problem was put right, by "app/known": what its log said before then is over, though it
	// stands there for hours yet.
	Right map[string]time.Time `json:"right,omitempty"`
}

// Still are the problems in app's log that weren't put right since they were last said.
func (f Found) Still(app string, list []Problem) []Problem {
	return slices.DeleteFunc(list, func(p Problem) bool {
		at, ok := f.Right[app+"/"+p.Known]
		return ok && p.Known != "" && !p.Last.After(at)
	})
}

// PutRight notes that app's known problems were just put right, so that they go at once rather than hours later. One
// said again after now is back.
func PutRight(root, app string, now time.Time, known ...string) error {
	f := Load(root)
	if f.Right == nil {
		f.Right = map[string]time.Time{}
	}
	maps.DeleteFunc(f.Right, func(_ string, at time.Time) bool { return now.Sub(at) > 48*time.Hour })
	for _, k := range known {
		f.Right[app+"/"+k] = now
	}
	if left := f.Still(app, f.Apps[app]); len(left) > 0 {
		f.Apps[app] = left
	} else {
		delete(f.Apps, app)
	}
	return f.Save(root)
}

func path(root string) string { return filepath.Join(root, "data", "problems.json") }

// Load is the last look; empty before the first.
func Load(root string) Found {
	var f Found
	data, _ := os.ReadFile(path(root))
	_ = json.Unmarshal(data, &f)
	return f
}

// Save keeps f, for this account only: a log's line can say whose homelab it is.
func (f Found) Save(root string) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path(root)), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path(root), append(data, '\n'), 0o600)
}

// first is the problem an app's row speaks of: a known one somebody has to see to, before one that settles by itself.
func (f Found) first(app string) (Problem, bool) {
	list := f.Apps[app]
	if len(list) == 0 {
		return Problem{}, false
	}
	if i := slices.IndexFunc(list, func(p Problem) bool { return p.Known != "" && !slices.Contains(settles, p.Known) }); i >= 0 {
		return list[i], true
	}
	return list[0], true
}

// Words are what an app's row says of its problems, the first of them: a known one's name, or how often the same error
// came. "" with none.
func (f Found) Words(app string) string {
	p, ok := f.first(app)
	switch {
	case !ok:
		return ""
	case p.Title != "":
		return p.Title
	}
	return fmt.Sprintf("Same error, %d times", p.Count)
}

// Settles reports whether what Words says puts itself right, with nothing for anyone to do.
func (f Found) Settles(app string) bool {
	p, _ := f.first(app)
	return slices.Contains(settles, p.Known)
}
