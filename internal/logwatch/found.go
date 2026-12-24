package logwatch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Found is what the watchdog's last look through every app's log and at the saved keys found (data/problems.json).
type Found struct {
	At time.Time `json:"at,omitzero"`
	// Apps are the problems that keep coming back, by app.
	Apps map[string][]Problem `json:"apps,omitempty"`
	// Keys are the saved keys turned away, by setting, and by what.
	Keys map[string]string `json:"keys,omitempty"`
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

// Words are what an app's row says of its problems, the first of them: a known one's name, or how often the same error
// came. "" with none.
func (f Found) Words(app string) string {
	list := f.Apps[app]
	if len(list) == 0 {
		return ""
	}
	if list[0].Title != "" {
		return list[0].Title
	}
	return fmt.Sprintf("Same error, %d times", list[0].Count)
}
