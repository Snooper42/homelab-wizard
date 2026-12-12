// Where the libraries live: the drives to choose from, where each library would be, and the paths the
// screen may show in the file manager.

package library

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Revealable is a Tidy Up folder or report the file manager may show (TidyReveal): one of
// the libraries, the reports, or a file in them, as it is there now.
func Revealable(root, path string) (string, error) {
	env := core.Env(root)
	home, _ := os.UserHomeDir()
	allowed := []string{media.ReportsDir(root), media.LogDir(root)}
	for _, k := range media.Kinds {
		allowed = append(allowed, media.Library(env, home, k))
	}
	allowed = append(allowed, media.InboxFolders(env, home)...)
	clean := filepath.Clean(path)
	for _, root := range allowed {
		if clean == filepath.Clean(root) || strings.HasPrefix(clean, filepath.Clean(root)+string(filepath.Separator)) {
			if _, err := os.Stat(clean); err != nil {
				return "", errors.New("it isn't there any more")
			}
			return clean, nil
		}
	}
	return "", errors.New("that isn't one of Library's folders")
}

// NeedsListed: the path is one Needs a look lists.
func NeedsListed(root, path string) bool {
	for _, n := range media.NeedsLook(root) {
		if filepath.Clean(n.Path) == filepath.Clean(path) {
			return true
		}
	}
	return false
}

// TidyDriveChoice is a drive the libraries could live on, for Where should your
// libraries live?
type TidyDriveChoice struct {
	// Root is where the libraries would go on it: the drive's top, a Media
	// folder in your home on this computer's own disk, or where they are now.
	Root     string `json:"root"`
	Name     string `json:"name"`
	Internal bool   `json:"internal"`
	Free     uint64 `json:"free"`
	Total    uint64 `json:"total"`
	// Found is the libraries already there: music, movies, tv, books, audiobooks, comics.
	Found []string `json:"found"`
	// Backups: Duplicati backs up to it, so the libraries stay off it.
	Backups bool `json:"backups,omitempty"`
	// Current: the libraries live on it now.
	Current bool `json:"current,omitempty"`
}

// TidyPlace is where each library would be were the libraries at Root.
type TidyPlace struct {
	Root      string           `json:"root"`
	Libraries []TidyPlaceShelf `json:"libraries"`
}

// TidyPlaceShelf is one library's folder in a TidyPlace.
type TidyPlaceShelf struct {
	Kind   string `json:"kind"`
	Folder string `json:"folder"`
	Found  bool   `json:"found"`
	// Items is what's directly in it (artists, films, shows, authors); 0 when it's new.
	Items int `json:"items"`
	// Calibre: a Calibre library (metadata.db).
	Calibre bool `json:"calibre,omitempty"`
	// Own: kept where TIDY_<KIND>_LIBRARY says, whichever drive is picked.
	Own bool `json:"own,omitempty"`
}

// ListDrives is diskspace.Drives; tests replace it.
var ListDrives = diskspace.Drives

func mediaRoot(env map[string]string, home string) string {
	return filepath.Dir(media.Library(map[string]string{"MEDIA_ROOT": env["MEDIA_ROOT"]}, home, "music"))
}

// under: p is dir or in it.
func under(p, dir string) bool {
	p, dir = filepath.Clean(p), filepath.Clean(dir)
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))
}

// Drives lists this computer's own disk and every drive plugged in,
// with their space, where the libraries would go on each, which libraries
// are there already, the one Duplicati backs up to, and the one they're on.
func Drives(root string) []TidyDriveChoice {
	env := core.Env(root)
	home, _ := os.UserHomeDir()
	now := mediaRoot(env, home)
	backup := ""
	if b := strings.TrimSpace(env["BACKUP_DESTINATION"]); b != "" {
		backup = media.Expand(b, home)
	}
	drives := ListDrives()
	out := []TidyDriveChoice{}
	for i, d := range drives {
		t := TidyDriveChoice{Name: d.Name, Internal: d.Internal, Free: d.Free, Total: d.Total, Root: d.Path, Found: []string{}}
		if d.Internal {
			t.Root = filepath.Join(home, "Media")
		}
		// The libraries are on this drive now, and not on one mounted inside it.
		onIt := under(now, d.Path) && !slices.ContainsFunc(drives[i+1:], func(o diskspace.Drive) bool { return under(now, o.Path) })
		if onIt {
			t.Root, t.Current = now, true
		}
		t.Backups = !d.Internal && backup != "" && under(backup, d.Path)
		for _, k := range media.Kinds {
			if fi, err := os.Stat(media.Library(map[string]string{"MEDIA_ROOT": t.Root}, home, k)); err == nil && fi.IsDir() {
				t.Found = append(t.Found, k)
			}
		}
		out = append(out, t)
	}
	return out
}

// Place says where each library would be were the libraries at root (homelab: the homelab's folder),
// and what is in each folder already.
func Place(homelab, root string) (TidyPlace, error) {
	if !filepath.IsAbs(root) {
		return TidyPlace{}, errors.New("choose a folder or a drive")
	}
	env := core.Env(homelab)
	home, _ := os.UserHomeDir()
	out := TidyPlace{Root: filepath.Clean(root)}
	for _, k := range media.Kinds {
		own := strings.TrimSpace(env["TIDY_"+strings.ToUpper(k)+"_LIBRARY"]) != ""
		e := map[string]string{"MEDIA_ROOT": out.Root}
		if own {
			e["TIDY_"+strings.ToUpper(k)+"_LIBRARY"] = env["TIDY_"+strings.ToUpper(k)+"_LIBRARY"]
		}
		s := TidyPlaceShelf{Kind: k, Folder: media.Library(e, home, k), Own: own}
		if entries, err := os.ReadDir(s.Folder); err == nil {
			s.Found = true
			for _, en := range entries {
				if en.IsDir() && !strings.HasPrefix(en.Name(), ".") {
					s.Items++
				}
			}
			if _, err := os.Stat(filepath.Join(s.Folder, "metadata.db")); err == nil {
				s.Calibre = true
			}
		}
		out.Libraries = append(out.Libraries, s)
	}
	return out, nil
}
