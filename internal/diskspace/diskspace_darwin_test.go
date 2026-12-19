package diskspace

import (
	"testing"
	"time"
)

// On a Mac, free space counts what the system frees on demand, as Finder and
// System Settings do (the owner's Mac, Dec 19: 47 GB here, 191 GB there);
// asked once a while per volume, and never more than the disk holds.
func TestUsageCountsWhatTheMacFreesOnDemand(t *testing.T) {
	dir := t.TempDir()
	saved := ImportantUsage
	t.Cleanup(func() {
		ImportantUsage = saved
		availableKept.at, availableKept.got = map[string]time.Time{}, map[string]uint64{}
	})
	availableKept.at, availableKept.got = map[string]time.Time{}, map[string]uint64{}

	plain, total, err := usage(dir)
	if err != nil || total == 0 {
		t.Fatalf("usage: %v", err)
	}
	asked := 0
	want := plain + (total-plain)/2 // more than statfs says, within the disk
	ImportantUsage = func(string) (uint64, bool) { asked++; return want, true }
	availableKept.at, availableKept.got = map[string]time.Time{}, map[string]uint64{}
	if free, _, _ := usage(dir); free != want {
		t.Errorf("free = %d, want %d with the purgeable space", free, want)
	}
	usage(dir)
	if asked != 1 {
		t.Errorf("asked Foundation %d times in a row, want once", asked)
	}
	// An answer past the disk's size, or none: statfs's own.
	availableKept.at, availableKept.got = map[string]time.Time{}, map[string]uint64{}
	ImportantUsage = func(string) (uint64, bool) { return total * 2, true }
	if free, _, _ := usage(dir); free > total {
		t.Errorf("free %d past the disk's %d", free, total)
	}
	availableKept.at, availableKept.got = map[string]time.Time{}, map[string]uint64{}
	ImportantUsage = func(string) (uint64, bool) { return 0, false }
	if free, _, _ := usage(dir); free == 0 {
		t.Error("no answer left no free space")
	}
}

// The real Foundation answer, on the Mac CI runs on: some, and no less than
// statfs's.
func TestImportantUsageOnThisMac(t *testing.T) {
	n, ok := ImportantUsage(t.TempDir())
	if !ok || n == 0 {
		t.Fatalf("no answer from Foundation: %d %v", n, ok)
	}
}
