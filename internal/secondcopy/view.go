package secondcopy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// View is the second copy as Backups shows it.
type View struct {
	On        bool     `json:"on"`
	To        string   `json:"to,omitempty"`
	Drive     string   `json:"drive,omitempty"` // its name; "" for this computer's own disk
	Connected bool     `json:"connected"`
	Folders   []string `json:"folders"`
	// Library is the drive the originals are on; "" when they aren't there now.
	Library string   `json:"library,omitempty"`
	Choices []Choice `json:"choices"`
	Drives  []Drive  `json:"drives"`
	Last    *Result  `json:"last,omitempty"`
	Problem string   `json:"problem,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Running bool     `json:"running"`
	Doing   *Doing   `json:"doing,omitempty"`
}

// Choice is a folder of the library.
type Choice struct {
	Name string `json:"name"`
	Size int64  `json:"size"` // as the nightly run measured it; 0 when it didn't
}

// Drive is one the copy could be on: never the library's own.
type Drive struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Internal bool   `json:"internal,omitempty"`
	Free     uint64 `json:"free"`
	Total    uint64 `json:"total"`
	// Has: a second copy is on it already.
	Has bool `json:"has,omitempty"`
}

// What a computer has; tests replace them.
var (
	listDrives = diskspace.Drives
	sameDisk   = diskspace.SameDisk
)

// Library is the folder the library's folders are in (MEDIA_ROOT).
func Library(env map[string]string, home string) string {
	return filepath.Dir(media.Library(map[string]string{"MEDIA_ROOT": env["MEDIA_ROOT"]}, home, "music"))
}

func copyAt(d diskspace.Drive, home string) string {
	if d.Internal {
		return filepath.Join(home, Folder)
	}
	return filepath.Join(d.Path, Folder)
}

// Look is the second copy now, and what could be picked.
func Look(root string, env map[string]string, home string, now time.Time) View {
	s, from := Load(root), Library(env, home)
	v := View{On: s.On(), To: s.To, Folders: s.Folders, Choices: []Choice{}, Drives: []Drive{},
		Last: s.Last, Problem: s.Problem, Kind: s.Kind, Running: s.Running(now)}
	if v.Folders == nil {
		v.Folders = []string{}
	}
	if v.Running {
		v.Doing = s.Doing
	}
	if s.On() {
		v.Drive = driveName(s.To)
		b, err := os.ReadFile(filepath.Join(s.To, marker))
		v.Connected = err == nil && strings.TrimSpace(string(b)) == s.ID
	}
	if _, err := os.Stat(from); err != nil {
		return v
	}
	v.Library = driveName(from)
	sizes := map[string]int64{}
	if rs := diskspace.LoadGrowth(diskspace.GrowthPath(root)); len(rs) > 0 {
		for _, m := range rs[len(rs)-1].Measures {
			sizes[filepath.Clean(m.Path)] = m.Bytes
		}
	}
	for _, name := range Folders(from, leave(env, home)) {
		v.Choices = append(v.Choices, Choice{Name: name, Size: sizes[filepath.Join(from, name)]})
	}
	for _, d := range listDrives() {
		if sameDisk(d.Path, from) || d.Internal && sameDisk(home, from) {
			continue
		}
		_, err := os.Stat(filepath.Join(copyAt(d, home), marker))
		v.Drives = append(v.Drives, Drive{Path: d.Path, Name: d.Name, Internal: d.Internal, Free: d.Free, Total: d.Total, Has: err == nil})
	}
	return v
}

func driveName(path string) string {
	d := strings.TrimRight(diskspace.ExternalDrive(path), `\/`)
	return d[strings.LastIndexAny(d, `\/`)+1:]
}

// leave is what isn't offered: the downloads, which are filed into the
// library, what Tdarr is working on, and the backups.
func leave(env map[string]string, home string) func(string) bool {
	var out []string
	for _, k := range []string{"DOWNLOADS_ROOT", "BACKUP_DESTINATION", "KOPIA_REPOSITORY"} {
		if p := strings.TrimSpace(env[k]); p != "" {
			out = append(out, filepath.Clean(media.Expand(p, home)))
		}
	}
	return func(p string) bool {
		switch strings.ToLower(filepath.Base(p)) {
		case "downloads", "tdarr-cache", strings.ToLower(Folder):
			return true
		}
		return slices.ContainsFunc(out, func(o string) bool { return backup.Within(o, p) })
	}
}

// Set picks the drive and the folders, and makes the copy's folder there.
// The same drive again only changes the folders; a folder no longer picked
// keeps its copy as it is.
func Set(root string, env map[string]string, home, drive string, folders []string, now time.Time) error {
	from := Library(env, home)
	can := Folders(from, leave(env, home))
	if len(can) == 0 {
		return errors.New("the library isn't there: is its drive connected?")
	}
	if len(folders) == 0 {
		return errors.New("pick at least one folder")
	}
	for _, f := range folders {
		if !slices.Contains(can, f) {
			return fmt.Errorf("the library has no folder %q to copy; there is: %s", f, strings.Join(can, ", "))
		}
	}
	for _, d := range listDrives() {
		if d.Path != drive && !strings.EqualFold(d.Name, drive) {
			continue
		}
		to := copyAt(d, home)
		if sameDisk(d.Path, from) || d.Internal && sameDisk(home, from) {
			return errors.New("the library is on that drive: a copy beside it is lost with it")
		}
		id, err := Start(to)
		if err != nil {
			return fmt.Errorf("the copy can't be kept there: %s", why(err))
		}
		folders = slices.Clone(folders)
		slices.Sort(folders)
		return Change(root, func(s *State) {
			if s.To != to || s.ID != id {
				*s = State{To: to, ID: id, Since: now, Doing: s.Doing}
			}
			s.Folders, s.Problem, s.Kind = slices.Compact(folders), "", ""
		})
	}
	return fmt.Errorf("no drive %q is connected", drive)
}

// Off ends it. What was copied stays on the drive.
func Off(root string) error {
	return Change(root, func(s *State) {
		if s.Doing != nil {
			s.Doing.Stop = true
		}
		*s = State{Doing: s.Doing}
	})
}
