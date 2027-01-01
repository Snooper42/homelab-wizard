package media

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmptyTrash(t *testing.T) {
	root, drive, library := t.TempDir(), t.TempDir(), t.TempDir()
	put := func(path string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, 1000), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	top := TidyTrash(drive)
	put(filepath.Join(top, "2026-12-30", "a.flac"))
	put(filepath.Join(top, "2026-12-31 originals", "b.flac"))
	song := put(filepath.Join(library, "song.m4a"))
	mine := put(filepath.Join(top, "kept by hand", "c.flac"))
	linked := os.Symlink(library, filepath.Join(top, "2026-12-29")) == nil // Windows may refuse one
	_ = os.Symlink(library, filepath.Join(top, "2026-12-30", "link"))

	// While a job runs, nothing goes.
	if _, err := Acquire(root, "music", "run", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := EmptyTrash(root, drive); err == nil || !strings.Contains(err.Error(), "try again when it's done") {
		t.Fatalf("emptied under a job that runs: %v", err)
	}
	if got := TidyTrashBytes(drive); got != 3000 {
		t.Fatalf("%d bytes left of 3000", got)
	}
	if err := Release(root); err != nil {
		t.Fatal(err)
	}

	freed, err := EmptyTrash(root, drive)
	if err != nil || freed != 2000 {
		t.Fatalf("freed %d, %v", freed, err)
	}
	for _, kept := range []string{song, mine} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s went too", kept)
		}
	}
	if _, err := os.Lstat(filepath.Join(top, "2026-12-29")); linked && err != nil {
		t.Error("a link isn't Library's to delete")
	}
	if Held(root) {
		t.Error("Library's lock is still held")
	}
	if freed, err := EmptyTrash(root, t.TempDir()); err != nil || freed != 0 {
		t.Errorf("no trash there: %d, %v", freed, err)
	}
}

func TestATrashThatIsALinkIsLeftAlone(t *testing.T) {
	drive, library := t.TempDir(), t.TempDir()
	day := filepath.Join(library, "2026-12-30")
	if err := os.Mkdir(day, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(library, TidyTrash(drive)); err != nil {
		t.Skip("no links here")
	}
	if _, err := EmptyTrash(t.TempDir(), drive); err == nil {
		t.Error("it went through the link")
	}
	if _, err := os.Stat(day); err != nil {
		t.Error("a folder of the library's went")
	}
}
