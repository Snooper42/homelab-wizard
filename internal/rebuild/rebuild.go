// Package rebuild is what the app and the command share about bringing a
// homelab back from its backups on a new computer (homelab rebuild): finding
// the backups, a rebuild that stopped halfway, and what it leaves alone.
package rebuild

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/duplicati"
)

// State is what Mark holds.
type State struct {
	From string `json:"from"`
	// Settings is set once .env is back: what is changed in it from then on
	// (a folder this machine doesn't have) is never restored over.
	Settings bool `json:"settings,omitempty"`
	// Restored is zero until every file is back.
	Restored time.Time `json:"restored"`
}

// Mark is the file kept while a rebuild runs, so running it again after a
// missing folder is fixed carries on without restoring the files again.
func Mark(root string) string { return filepath.Join(root, "data", "homelab-rebuild.json") }

// Folder finds the backups in a folder someone chose: the folder itself, the
// one above when they opened one job's, or one inside it (the drive, or the
// cloud folder it is in, at most two down). "" for none.
func Folder(dir string) string {
	if has(dir) {
		return dir
	}
	if up := filepath.Dir(dir); duplicati.HasBackup(dir) && has(up) {
		return up
	}
	inside := folders(dir)
	for _, d := range inside {
		if has(d) {
			return d
		}
	}
	for _, d := range inside {
		for _, deeper := range folders(d) {
			if has(deeper) {
				return deeper
			}
		}
	}
	return ""
}

func has(dir string) bool { return duplicati.HasBackup(filepath.Join(dir, "secrets")) }

func folders(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// Left is a rebuild that stopped before its end in this homelab: the
// backups' folder, and whether every file is back already (so no passphrase
// is needed to carry on). "" for none.
func Left(root string) (from string, restored bool) {
	data, err := os.ReadFile(Mark(root))
	if err != nil {
		return "", false
	}
	var st State
	if json.Unmarshal(data, &st) != nil {
		return "", false
	}
	return st.From, !st.Restored.IsZero()
}

// large names the backups a rebuild leaves alone, as people know them.
var large = map[string]string{"photos": "Photos", "jellyfin": "Jellyfin's library", "calibre": "Books", "files": "Synced files"}

// NotBack names the large backups in from (photos, books), which live on
// their own drives, whose place on this computer is empty.
func NotBack(from, root string, env map[string]string) []string {
	home, _ := os.UserHomeDir()
	out := []string{}
	if from == "" {
		return out
	}
	for _, j := range duplicati.HomelabJobs {
		if !j.Large || j.Host == nil || !duplicati.HasBackup(filepath.Join(from, j.Folder)) {
			continue
		}
		place := j.Host(env, home)
		if !filepath.IsAbs(place) {
			place = filepath.Join(root, place)
		}
		if empty(place) {
			out = append(out, large[j.Folder])
		}
	}
	return out
}

// empty is a folder that isn't there, or holds nothing but what the Finder leaves.
func empty(dir string) bool {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			return false
		}
	}
	return true
}
