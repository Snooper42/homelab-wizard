package rebuild

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/duplicati"
)

func backupIn(t *testing.T, folder string, jobs ...string) {
	t.Helper()
	for _, job := range jobs {
		write(t, filepath.Join(folder, job, "duplicati-20261030T050000Z.dlist.zip.aes"), "")
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Whatever level someone opens in the picker, the backups are found: the
// folder, one job's inside it, the cloud drive's folder, or the drive.
func TestFolder(t *testing.T) {
	drive := t.TempDir()
	want := filepath.Join(drive, "Cloud", "Homelab [backups]")
	backupIn(t, want, "secrets", "appdata")
	for _, chosen := range []string{want, filepath.Join(want, "appdata"), filepath.Join(want, "secrets"), filepath.Dir(want), drive} {
		if got := Folder(chosen); got != want {
			t.Errorf("Folder(%s) = %q, want %q", chosen, got, want)
		}
	}
	// Backups with no Secrets job can't be opened, so they are none.
	other := t.TempDir()
	backupIn(t, other, "appdata")
	for _, chosen := range []string{other, filepath.Join(other, "appdata"), filepath.Join(other, "gone")} {
		if got := Folder(chosen); got != "" {
			t.Errorf("Folder(%s) = %q, want none", chosen, got)
		}
	}
}

func TestLeft(t *testing.T) {
	root := t.TempDir()
	if from, _ := Left(root); from != "" {
		t.Errorf("a rebuild left in a new folder: %q", from)
	}
	for body, want := range map[string]struct {
		from     string
		restored bool
	}{
		`{"from":"/backups","restored":"0001-01-01T00:00:00Z"}`: {"/backups", false},
		`{"from":"/backups","restored":"2026-12-25T10:00:00Z"}`: {"/backups", true},
		`{"from":`: {"", false},
	} {
		write(t, Mark(root), body)
		if from, restored := Left(root); from != want.from || restored != want.restored {
			t.Errorf("%s: %q, %v", body, from, restored)
		}
	}
}

// Only what was backed up and isn't here is named: photos already on their
// drive are left out, a folder with only the Finder's file is empty.
func TestNotBack(t *testing.T) {
	from, root, media := t.TempDir(), t.TempDir(), t.TempDir()
	backupIn(t, from, "secrets", "photos", "calibre", "files")
	write(t, filepath.Join(media, "photos", "2026", "a.jpg"), "x")
	write(t, filepath.Join(media, "Books", ".DS_Store"), "x")
	env := map[string]string{"MEDIA_ROOT": media, "IMMICH_UPLOAD_LOCATION": filepath.Join(media, "photos")}
	if got := strings.Join(NotBack(from, root, env), ", "); got != "Books, Synced files" {
		t.Errorf("not back: %s", got)
	}
	if got := NotBack("", root, env); len(got) != 0 {
		t.Errorf("not back, with no backups: %v", got)
	}
	for _, j := range duplicati.HomelabJobs {
		if j.Large && large[j.Folder] == "" {
			t.Errorf("%s has no name of its own here", j.Folder)
		}
	}
}
