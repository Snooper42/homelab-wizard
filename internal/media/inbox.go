package media

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// InboxSignature sums up what's in the inbox folders: each entry's name,
// size, and time. The agent runs the inbox only when it changed since a
// sweep that left nothing waiting, so a quiet Downloads costs no Python.
// An entry still within its five quiet minutes changes the signature as
// the clock passes them, so it's looked at once it has settled. An app's own
// folder (apps, AppFolders) is read a few folders down: a new album in
// droppedneedle/Artist changes nothing on droppedneedle itself.
func InboxSignature(folders []string, now time.Time, apps ...string) string {
	h := sha256.New()
	for _, f := range folders {
		entries, err := os.ReadDir(f)
		if err != nil {
			fmt.Fprintf(h, "%s\x00missing\n", f)
			continue
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			names = append(names, e.Name())
		}
		sort.Strings(names)
		for _, n := range names {
			fi, err := os.Stat(filepath.Join(f, n))
			if err != nil {
				continue
			}
			settled := now.Sub(fi.ModTime()) >= 5*time.Minute
			fmt.Fprintf(h, "%s\x00%s\x00%d\x00%d\x00%t\n", f, n, fi.Size(), fi.ModTime().Unix(), settled)
		}
	}
	for _, a := range apps {
		base := strings.Count(filepath.Clean(a), string(filepath.Separator))
		_ = filepath.WalkDir(a, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // not there, or gone while it was read
			}
			if p != a && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			fmt.Fprintf(h, "%s\x00%d\x00%d\x00%t\n", p, fi.Size(), fi.ModTime().Unix(), now.Sub(fi.ModTime()) >= 5*time.Minute)
			if d.IsDir() && strings.Count(filepath.Clean(p), string(filepath.Separator))-base >= 4 {
				return fs.SkipDir
			}
			return nil
		})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// inboxRests is how long after a sweep that left the same things waiting the next one comes: a torrent still shared
// waits for days, and a sweep every few minutes finds nothing new.
var inboxRests = []time.Duration{5 * time.Minute, 10 * time.Minute, 20 * time.Minute, 30 * time.Minute}

// InboxResting reports whether nothing changed in the inbox folders since a sweep that left something waiting, and it
// isn't time to look again.
func (r Record) InboxResting(sig string, now time.Time) bool {
	if r.InboxTries < 1 || sig != r.InboxTried {
		return false
	}
	return now.Sub(r.Last["inbox"]["scan"].At) < inboxRests[min(r.InboxTries, len(inboxRests))-1]
}

// InboxSwept notes what a sweep of the folders with this signature left: nothing waiting, or something still.
func (r *Record) InboxSwept(sig string, waiting bool) {
	switch {
	case !waiting:
		r.InboxSeen, r.InboxTried, r.InboxTries = sig, "", 0
	case sig == r.InboxTried:
		r.InboxTries++
	default:
		r.InboxTried, r.InboxTries = sig, 1
	}
}

// HasTdarrWork reports whether an engine has files with Tdarr: queued for
// shrinking, or downloads waiting in staging (~/.homelab-media/<kind>.json).
func HasTdarrWork(home, kind string) bool {
	data, err := os.ReadFile(filepath.Join(home, ".homelab-media", kind+".json"))
	if err != nil {
		return false
	}
	var st struct {
		Files   map[string]struct{ Status string } `json:"files"`
		Pending map[string]any                     `json:"pending"`
	}
	if json.Unmarshal(data, &st) != nil {
		return false
	}
	if len(st.Pending) > 0 {
		return true
	}
	for _, f := range st.Files {
		if f.Status == "queued" {
			return true
		}
	}
	return false
}

// videoExt are the files Tdarr may shrink (video_engine's VIDEO_EXT).
var videoExt = []string{".mkv", ".mp4", ".m4v", ".avi", ".mov", ".wmv", ".ts", ".m2ts", ".webm", ".mpg", ".mpeg", ".flv"}

// InboxHasVideo reports whether a watched folder holds a video, a few
// folders down (a download's own folder, a season in it): only then may a
// sweep hand Tdarr something to shrink.
func InboxHasVideo(folders []string) bool {
	for _, f := range folders {
		base := strings.Count(filepath.Clean(f), string(filepath.Separator))
		found := false
		_ = filepath.WalkDir(f, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // a folder that can't be read (or a missing one) holds nothing to see
			}
			if p != f && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if strings.Count(filepath.Clean(p), string(filepath.Separator))-base >= 3 {
					return fs.SkipDir
				}
				return nil
			}
			if slices.Contains(videoExt, strings.ToLower(filepath.Ext(p))) {
				found = true
				return fs.SkipAll
			}
			return nil
		})
		if found {
			return true
		}
	}
	return false
}
