package backup

import (
	"os"
	"path/filepath"
	"strings"
)

// SyncedBy is the cloud drive that would send off a file written at dest, ""
// for none: CloudApp's folders, a link's own folder looked at too, and on a
// Mac whatever macOS keeps in the cloud, such as Desktop and Documents once
// iCloud Drive has them, which look like any other folder.
func SyncedBy(goos, home, dest string) string {
	if dest == "" {
		return ""
	}
	dir := nearestFolder(filepath.Dir(dest))
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		real = dir
	}
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		realHome = home
	}
	if app := CloudApp(goos, home, dest); app != "" {
		return app
	}
	if app := CloudApp(goos, realHome, real); app != "" {
		return app
	}
	if goos != "darwin" {
		return ""
	}
	inCloud := inTheCloud(real)
	for _, name := range []string{"Desktop", "Documents"} {
		// Either is enough: refusing a folder costs another choice, and a
		// miss would send every password off.
		if within(real, filepath.Join(realHome, name)) && (inCloud || finderSays("FXICloudDrive"+name)) {
			return "iCloud Drive"
		}
	}
	if inCloud {
		return "A cloud drive"
	}
	return ""
}

// nearestFolder is dir, or the first folder above it that exists.
func nearestFolder(dir string) string {
	for !isDir(dir) {
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return dir
}

// cloudPathEnv hands the folder to macOS's script, so it is never code.
const cloudPathEnv = "HOMELAB_CLOUD_PATH"

func withCloudPath(dir string) []string { return append(os.Environ(), cloudPathEnv+"="+dir) }

// switchedOn finds a switch that is on in what `defaults read` prints ("key = 1;").
func switchedOn(prefs []byte, key string) bool {
	for _, line := range strings.Split(string(prefs), "\n") {
		if strings.TrimSpace(line) == key+" = 1;" {
			return true
		}
	}
	return false
}
