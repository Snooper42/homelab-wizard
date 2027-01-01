package secondcopy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/diskspace"
)

// drives stands in for this computer's: the library's, and one beside it.
func drives(t *testing.T) (root, home, library, other string, env map[string]string) {
	t.Helper()
	dir := t.TempDir()
	root, home, library, other = filepath.Join(dir, "lab"), filepath.Join(dir, "home"), filepath.Join(dir, "Hobbies"), filepath.Join(dir, "Spare")
	for _, d := range []string{root, home, other, filepath.Join(library, "music"), filepath.Join(library, "comics"), filepath.Join(library, "downloads"), filepath.Join(library, "backups")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	wasList, wasSame := listDrives, sameDisk
	t.Cleanup(func() { listDrives, sameDisk = wasList, wasSame })
	listDrives = func() []diskspace.Drive {
		return []diskspace.Drive{{Path: home, Internal: true, Free: 5}, {Path: library, Name: "Hobbies", Free: 1}, {Path: other, Name: "Spare", Free: 9}}
	}
	on := func(p string) string {
		rel, _ := filepath.Rel(dir, p)
		return strings.Split(filepath.ToSlash(rel), "/")[0]
	}
	sameDisk = func(a, b string) bool { return on(a) == on(b) }
	return root, home, library, other, map[string]string{"MEDIA_ROOT": library, "BACKUP_DESTINATION": filepath.Join(library, "backups", "duplicati")}
}

func TestPickADriveAndFolders(t *testing.T) {
	root, home, library, other, env := drives(t)
	v := Look(root, env, home, night)
	if v.On || len(v.Choices) != 2 || v.Choices[0].Name != "comics" || v.Choices[1].Name != "music" {
		t.Errorf("%+v", v)
	}
	if len(v.Drives) != 2 || v.Drives[0].Path != home || v.Drives[1].Path != other {
		t.Errorf("the library's own drive is offered: %+v", v.Drives)
	}
	for name, c := range map[string]struct {
		drive   string
		folders []string
		says    string
	}{
		"its own drive":  {library, []string{"music"}, "lost with it"},
		"no such drive":  {"/Volumes/Gone", []string{"music"}, "is connected"},
		"no folder":      {other, nil, "at least one"},
		"the downloads":  {other, []string{"downloads"}, "no folder"},
		"the backups":    {other, []string{"backups"}, "no folder"},
		"out of it":      {other, []string{"../home"}, "no folder"},
		"one of them no": {other, []string{"music", "films"}, "no folder"},
	} {
		if err := Set(root, env, home, c.drive, c.folders, night); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
		if Load(root).On() {
			t.Fatalf("%s turned it on", name)
		}
	}
	if err := Set(root, env, home, "spare", []string{"music"}, night); err != nil {
		t.Fatal(err)
	}
	v = Look(root, env, home, night)
	if !v.On || !v.Connected || v.To != filepath.Join(other, Folder) || !v.Drives[1].Has {
		t.Errorf("%+v", v)
	}
	// Other folders on the same drive: how it last went stays.
	_ = Change(root, func(s *State) { s.Last = &Result{Files: 3} })
	if err := Set(root, env, home, other, []string{"music", "comics", "music"}, night.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if s := Load(root); s.Last == nil || strings.Join(s.Folders, " ") != "comics music" || !s.Since.Equal(night) {
		t.Errorf("%+v", s)
	}
	// Another drive starts anew.
	if err := Set(root, env, home, home, []string{"music"}, night); err != nil {
		t.Fatal(err)
	}
	if s := Load(root); s.Last != nil || s.To != filepath.Join(home, Folder) {
		t.Errorf("%+v", s)
	}
	if err := Off(root); err != nil {
		t.Fatal(err)
	}
	if v := Look(root, env, home, night); v.On {
		t.Errorf("%+v", v)
	}
	if _, err := os.Stat(filepath.Join(other, Folder, marker)); err != nil {
		t.Error("turning it off removed the copy")
	}
}

func TestTheLibrarysDriveAway(t *testing.T) {
	root, home, library, other, env := drives(t)
	if err := os.RemoveAll(library); err != nil {
		t.Fatal(err)
	}
	if v := Look(root, env, home, night); len(v.Drives)+len(v.Choices) != 0 {
		t.Errorf("%+v", v)
	}
	if err := Set(root, env, home, other, []string{"music"}, night); err == nil || !strings.Contains(err.Error(), "connected") {
		t.Errorf("%v", err)
	}
}
