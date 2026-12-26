package selfupdate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// News is one thing an update brings, as What's new shows it.
type News struct {
	Kind  string `json:"kind,omitempty"`  // new, improved or fixed; "" when the CHANGELOG doesn't say
	Title string `json:"title,omitempty"` // its few words in bold; "" when it has none
	Text  string `json:"text,omitempty"`  // one sentence
}

// Last is the last update that went in, kept so What's new can be read
// again after its "Updated to …" is gone.
type Last struct {
	Version string    `json:"version,omitempty"`
	Notes   []string  `json:"notes"`
	News    []News    `json:"news,omitempty"`
	At      time.Time `json:"at"`
}

// LastPath is where Last is kept, beside found.json.
func LastPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Homelab Wizard", "whatsnew.json")
}

// LoadLast reads it; nil when no update went in yet, or it brought no words.
func LoadLast() *Last {
	var l Last
	data, err := os.ReadFile(LastPath()) // #nosec G304 -- the app's own file, in this user's settings folder
	if err != nil || json.Unmarshal(data, &l) != nil || len(l.Notes)+len(l.News) == 0 {
		return nil
	}
	if l.Notes == nil {
		l.Notes = []string{}
	}
	return &l
}

// SaveLast keeps l for the next reading.
func SaveLast(l Last) error { return saveWhole(LastPath(), l) }
