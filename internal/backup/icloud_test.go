package backup

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Desktop and Documents are plain folders until iCloud Drive has them: what
// macOS answers says which, never their name.
func TestSyncedByAsksMacOSAboutDesktopAndDocuments(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"Desktop", "Documents/Moves", "Elsewhere", "Dropbox"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldCloud, oldFinder := inTheCloud, finderSays
	t.Cleanup(func() { inTheCloud, finderSays = oldCloud, oldFinder })
	for _, tc := range []struct {
		name, goos, file string
		macOS, finder    bool
		want             string
	}{
		{"Desktop in iCloud", "darwin", "Desktop/move.tar", true, false, "iCloud Drive"},
		{"a folder in Documents, in iCloud", "darwin", "Documents/Moves/move.tar", true, false, "iCloud Drive"},
		{"a folder still to be made there", "darwin", "Documents/New/Deep/move.tar", true, false, "iCloud Drive"},
		{"Desktop on this Mac only", "darwin", "Desktop/move.tar", false, false, ""},
		{"only Finder says Desktop is", "darwin", "Desktop/move.tar", false, true, "iCloud Drive"},
		{"Finder's switches are not about other folders", "darwin", "Elsewhere/move.tar", false, true, ""},
		{"some other drive's folder", "darwin", "Elsewhere/move.tar", true, false, "A cloud drive"},
		{"the home folder", "darwin", "move.tar", false, true, ""},
		{"Linux's own Desktop", "linux", "Desktop/move.tar", true, true, ""},
		{"Dropbox's folder on Linux", "linux", "Dropbox/move.tar", false, false, "Dropbox"},
	} {
		inTheCloud = func(dir string) bool {
			if !isDir(dir) {
				t.Errorf("%s: macOS was asked about %q, which isn't there", tc.name, dir)
			}
			return tc.macOS
		}
		finderSays = func(string) bool { return tc.finder }
		if got := SyncedBy(tc.goos, home, filepath.Join(home, filepath.FromSlash(tc.file))); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := SyncedBy("darwin", home, ""); got != "" {
		t.Errorf("no file at all: %q", got)
	}
	if err := os.Symlink(filepath.Join(home, "Desktop"), filepath.Join(home, "handy")); err == nil {
		inTheCloud = func(dir string) bool { return dir == filepath.Join(home, "Desktop") }
		if got := SyncedBy("darwin", home, filepath.Join(home, "handy", "move.tar")); got != "iCloud Drive" {
			t.Errorf("through a link to the Desktop: %q", got)
		}
	} else if runtime.GOOS != "windows" {
		t.Fatal(err)
	}
}

func TestFindersSwitches(t *testing.T) {
	prefs := []byte("{\n    FXICloudDriveDesktop = 1;\n    FXICloudDriveDocuments = 0;\n}\n")
	if !switchedOn(prefs, "FXICloudDriveDesktop") || switchedOn(prefs, "FXICloudDriveDocuments") || switchedOn(prefs, "FXICloudDrive") {
		t.Error("Finder's switches are misread")
	}
}
