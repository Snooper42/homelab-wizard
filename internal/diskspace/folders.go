package diskspace

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
	var out []Measure
	sizes := media.LoadSizes(home)
	for _, kind := range media.Kinds {
		folder := media.Library(env, home, kind)
		if !isDir(folder) {
			continue
		}
		n := sizes[kind].Bytes
		if s, ok := sizes[kind]; fresh || !ok || now.Sub(s.At) > LibraryMeasureAge {
			m, err := media.MeasureFolder(folder)
			if err != nil {
				continue
			}
			n = m
		}
		out = append(out, Measure{Name: libraryNames[kind], Kind: kind, Path: folder, Bytes: n})
	}
	for _, f := range folderKinds {
		p := resolve(env[f.key], root, home)
		if p == "" || !isDir(p) {
			continue
		}
		if n, err := Allocated(p); err == nil {
			out = append(out, Measure{Name: f.name, Kind: f.kind, Path: p, Bytes: n})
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
