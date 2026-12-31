//go:build darwin || linux

package diskspace

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// A disk mounted read-only is told from one that can be written to: a Mac's
// own system disk ("/") always is, and on Linux /proc/mounts names any.
func TestReadOnly(t *testing.T) {
	if ReadOnly(t.TempDir()) {
		t.Error("a folder just made reads as read-only")
	}
	if ReadOnly("/no/such/folder") {
		t.Error("a folder that isn't there reads as read-only")
	}
	if runtime.GOOS == "darwin" {
		if !ReadOnly("/") {
			t.Error("the Mac's system disk doesn't read as read-only")
		}
		return
	}
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		t.Fatal(err)
	}
	last := map[string]bool{} // what is mounted last on a folder is what's seen there
	for line := range strings.Lines(string(data)) {
		if f := strings.Fields(line); len(f) > 3 {
			last[f[1]] = slices.Contains(strings.Split(f[3], ","), "ro")
		}
	}
	for at, ro := range last {
		if _, err := os.ReadDir(at); ro && err == nil && !ReadOnly(at) {
			t.Errorf("%s is mounted read-only and doesn't read as it", at)
		}
	}
}
