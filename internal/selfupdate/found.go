package selfupdate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Found is what the app's last look for updates found (the homelab files
// and its own build, as one update), kept for what runs apart from the
// window: the menu bar item and homelab serve's web page. With the window
// closed the item looks itself, at most as often.
type Found struct {
	Looked  time.Time `json:"looked"`
	Ready   bool      `json:"ready"`
	Version string    `json:"version,omitempty"` // "0.15.0", when known
	// Asks: putting it in place asks for a password or approval on this
	// machine, so nobody away from it can.
	Asks bool `json:"asks,omitempty"`
	// Drive is the external drive macOS asks about again once this update is
	// in: someone at the Mac clicks Allow, and Library waits until then.
	Drive string `json:"drive,omitempty"`
	// Notes is what it brings, in words.
	Notes []string `json:"notes,omitempty"`
	// News is the same for What's new: grouped, a title and a sentence each.
	News []News `json:"news,omitempty"`
	// Step is how far putting it in place has come (files, wait, app), with
	// Percent of the whole, for a page that isn't the app's window; ""
	// when nobody is. Error says why the last try stopped.
	Step    string    `json:"step,omitempty"`
	Percent int       `json:"percent,omitempty"`
	StepAt  time.Time `json:"stepAt,omitzero"`
	Error   string    `json:"error,omitempty"`
}

// stepFor is how long a step counts with no newer one: the app that made it
// was closed halfway.
const stepFor = 15 * time.Minute

// FoundPath is where Found is kept, beside appearance.json.
func FoundPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Homelab Wizard", "found.json")
}

// LoadFound reads the last look; zero when there was none.
func LoadFound() Found {
	var f Found
	if data, err := os.ReadFile(FoundPath()); err == nil { // #nosec G304 -- the app's own file, in this user's settings folder
		_ = json.Unmarshal(data, &f)
	}
	if f.Step != "" && time.Since(f.StepAt) > stepFor {
		f.Step, f.Percent = "", 0
	}
	return f
}

// SaveFound keeps f for the next reading.
func SaveFound(f Found) error { return saveWhole(FoundPath(), f) }

// saveWhole writes one of the app's small files beside appearance.json.
func saveWhole(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { // #nosec G301 -- holds a version number, nothing private
		return err
	}
	data, _ := json.MarshalIndent(v, "", "  ")
	// Whole or not at all: a page reading half of it would take the update
	// for gone in.
	tmp, err := os.CreateTemp(filepath.Dir(path), "found-*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
