package diskspace

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// What the homelab keeps beside its apps' folders, measured for what grew
// (growth.go) and for each disk's parts (parts.go): each library, and the
// photos, downloads and backups folders.

// libraryNames are Library's libraries as people say them.
var libraryNames = map[string]string{"music": "Music", "books": "Books", "movies": "Movies", "tv": "TV", "audiobooks": "Audiobooks", "comics": "Comics"}

// LibraryMeasureAge is how old Library's own measure of a library may be
// for a reading; an older one is measured again (Library measures when its
// screen is open, which may not be every week).
const LibraryMeasureAge = 6 * 24 * time.Hour

// LibraryMeasureFresh: a measure this new is used even when asked for a fresh one (Measure now), so pressing it soon
// after Library measured doesn't walk a drive of media again.
const LibraryMeasureFresh = 10 * time.Minute

// folderKinds are the folder settings measured beside the libraries.
var folderKinds = []struct{ key, kind, name string }{
	{"IMMICH_UPLOAD_LOCATION", "photos", "Photos"},
	{"DOWNLOADS_ROOT", "downloads", "Downloads"},
	{"BACKUP_DESTINATION", "backups", "Backups"},
}

// Folders measures each library set up (Library's own measure while it is
// fresh, unless fresh asks for a new one) and the photos, downloads and
// backups folders, by the space they take on disk. A folder not set, or
// on a drive unplugged, is left out.
func Folders(env map[string]string, root, home string, now time.Time, fresh bool) []Measure {
	sizes := media.LoadSizes(home)
	// What to measure, in its order: a library, or a folder setting (photos, downloads, backups). Walking a USB drive's
	// libraries one after another took minutes (the owner, Dec 20: "takes forever"), so they're measured three at a time,
	// and a library Library measured minutes ago isn't walked again even when asked fresh.
	type job struct {
		m    Measure
		walk func(string) (int64, error)
		keep bool
	}
	var jobs []job
	for _, kind := range media.Kinds {
		folder := media.Library(env, home, kind)
		if !isDir(folder) {
			continue
		}
		m := Measure{Name: libraryNames[kind], Kind: kind, Path: folder, Bytes: sizes[kind].Bytes}
		s, ok := sizes[kind]
		age := now.Sub(s.At)
		if !ok || age > LibraryMeasureAge || fresh && age > LibraryMeasureFresh {
			jobs = append(jobs, job{m: m, walk: media.MeasureFolder, keep: true})
		} else {
			jobs = append(jobs, job{m: m})
		}
	}
	for _, f := range folderKinds {
		p := resolve(env[f.key], root, home)
		if p == "" || !isDir(p) {
			continue
		}
		jobs = append(jobs, job{m: Measure{Name: f.name, Kind: f.kind, Path: p}, walk: Allocated})
	}
	var on []string
	for _, j := range jobs {
		on = append(on, j.m.Path)
	}
	for _, m := range trashes(on, ExternalDrive) {
		jobs = append(jobs, job{m: m, walk: Allocated})
	}
	out := make([]Measure, len(jobs))
	ok := make([]bool, len(jobs))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for i, j := range jobs {
		out[i], ok[i] = j.m, j.walk == nil
		if j.walk == nil {
			continue
		}
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			n, err := j.walk(j.m.Path)
			if err != nil {
				return
			}
			out[i].Bytes, ok[i] = n, true
			if j.keep {
				_ = media.KeepSize(home, j.m.Kind, n, now) // Library's drive card has it too
			}
		}(i, j)
	}
	wg.Wait()
	var kept []Measure
	for i, m := range out {
		if ok[i] && (m.Kind != "trash" || m.Bytes > 0) { // an empty one, or one macOS won't let homelab read
			kept = append(kept, m)
		}
	}
	return kept
}

// trashes are the Trash of each external drive the paths are on, and Library's
// own there, each by its drive, as growth is told by name: 84 GB sat in one
// the page didn't show. Windows' Recycle Bin is every user's, so left out.
func trashes(paths []string, driveOf func(string) string) []Measure {
	var out []Measure
	seen := map[string]bool{}
	for _, p := range paths {
		drive := driveOf(p)
		if drive == "" || seen[drive] {
			continue
		}
		seen[drive] = true
		uid := strconv.Itoa(os.Getuid())
		on := " on " + driveName(drive)
		for _, t := range []struct{ name, path string }{
			{"Trash" + on, filepath.Join(drive, ".Trashes", uid)},
			{"Trash" + on, filepath.Join(drive, ".Trash-"+uid)},
			{"Library's trash" + on, media.TidyTrash(drive)},
		} {
			if isDir(t.path) {
				out = append(out, Measure{Name: t.name, Kind: "trash", Path: t.path})
			}
		}
	}
	return out
}

// Allocated is the space a folder's files take on disk, its own system
// folders (a drive's trash, Spotlight's index) left out.
func Allocated(dir string) (int64, error) {
	if _, err := os.Stat(dir); err != nil {
		return 0, err
	}
	var total int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() && p != dir {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != dir && systemFolder(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				total += allocated(info)
			}
		}
		return nil
	})
	return total, err
}

func systemFolder(name string) bool {
	switch name {
	case "$RECYCLE.BIN", "System Volume Information", "lost+found", ".Trashes", ".Trash", ".Spotlight-V100", ".fseventsd", ".DocumentRevisions-V100", ".TemporaryItems":
		return true
	}
	return false
}

// resolve is a folder setting as a path: "~/" under home, a relative one
// under the homelab folder (as Locations reads them).
func resolve(p, root, home string) string {
	switch {
	case p == "":
		return ""
	case strings.HasPrefix(p, "~/"):
		return filepath.Join(home, p[2:])
	case !filepath.IsAbs(p):
		return filepath.Join(root, p)
	}
	return p
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
