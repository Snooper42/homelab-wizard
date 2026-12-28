package move

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
)

// Folder is a folder named in .env that isn't on this computer.
type Folder struct {
	Key  string `json:"key"`  // the setting
	What string `json:"what"` // in plain words
	Path string `json:"path"` // as the setting has it
}

// machinePaths are settings that name folders on this machine, which a
// move to another machine may need changed.
var machinePaths = []struct{ key, what string }{
	{"MEDIA_ROOT", "the media drive"},
	{"DOWNLOADS_ROOT", "downloads"},
	{"IMMICH_UPLOAD_LOCATION", "the photos"},
	{"SYNC_ROOT", "the synced folders"},
	{"JELLYFIN_DATA_DIR", "Jellyfin's data"},
	{"BACKUP_DESTINATION", "the backup folder"},
	{"KOPIA_REPOSITORY", "Kopia's backup folder"},
	{"KIWIX_ZIM_ROOT", "Kiwix's library"},
	{"FRIGATE_RECORDINGS", "Frigate's recordings"},
}

// Away is each folder the settings in env name that isn't on this computer.
func Away(root string, env map[string]string) []Folder {
	away := []Folder{}
	for _, p := range machinePaths {
		v := env[p.key]
		// Jellyfin's usual folder is in the home folder on every system, and
		// not there before Jellyfin is.
		home := strings.HasPrefix(v, "~/") && p.key != "JELLYFIN_DATA_DIR"
		if v == "" || !home && !filepath.IsAbs(v) && !elsewhere(v) {
			continue
		}
		if _, err := os.Stat(appdata.Resolve(root, v)); err != nil {
			away = append(away, Folder{p.key, p.what, v})
		}
	}
	return away
}

// AppsAway is the apps' data folder where it can't be made here: neither it
// is there, nor the folder it goes in (a new drive, still empty, is).
func AppsAway(root string, env map[string]string) []Folder {
	v := env[appdata.Key]
	if v == "" {
		return nil
	}
	dir := appdata.Resolve(root, v)
	if filepath.IsAbs(v) || !elsewhere(v) {
		if _, err := os.Stat(dir); err == nil {
			return nil
		}
		if _, err := os.Stat(filepath.Dir(dir)); err == nil {
			return nil
		}
	}
	return []Folder{{appdata.Key, "the apps' data", v}}
}

// elsewhere reports whether a folder is absolute on another system: a
// Mac or Linux path on Windows, or a Windows drive path elsewhere. Moved
// from there, it is not a folder on this machine.
func elsewhere(v string) bool {
	if strings.HasPrefix(v, "/") {
		return true
	}
	return len(v) >= 3 && v[1] == ':' && (v[2] == '\\' || v[2] == '/') && ('A' <= v[0] && v[0] <= 'Z' || 'a' <= v[0] && v[0] <= 'z')
}

// Left is a move in that stopped with every file here, to carry on without
// its file: where it came from, "" for none.
func Left(root string) string {
	if _, half := Started(root); half {
		return ""
	}
	m, err := LoadKept(filepath.Join(root, "data", ManifestName))
	if err != nil {
		return ""
	}
	return m.From
}

// Missing is every folder a stopped move or rebuild waits for.
func Missing(root string, env map[string]string) []Folder {
	return append(AppsAway(root, env), Away(root, env)...)
}

// SetFolder puts one Missing folder at path in .env: only one that is
// missing, as two of them are not in Settings, and only a folder that is here.
func SetFolder(root, key, path string) error {
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(Missing(root, env.Map()), func(f Folder) bool { return f.Key == key }) {
		return fmt.Errorf("%s isn't a folder this homelab is waiting for", key)
	}
	if info, err := os.Stat(path); err != nil || !filepath.IsAbs(path) || !info.IsDir() || strings.ContainsAny(path, "\r\n") {
		return fmt.Errorf("%s is not a folder on this computer", path)
	}
	env.Set(key, path)
	return env.Save()
}
