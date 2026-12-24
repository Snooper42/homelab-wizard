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
}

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
	return f
}

// SaveFound keeps f for the next reading.
func SaveFound(f Found) error {
	path := FoundPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { // #nosec G301 -- holds a version number, nothing private
		return err
	}
	data, _ := json.MarshalIndent(f, "", "  ")
	return os.WriteFile(path, data, 0o644) // #nosec G306 -- a version number, nothing private
}
