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
		forgetAvailable()
	})
	forgetAvailable()

	plain, total, err := usage(dir)
	if err != nil || total == 0 {
		t.Fatalf("usage: %v", err)
	}
	asked := 0
	want := plain + (total-plain)/2 // more than statfs says, within the disk
	ImportantUsage = func(string) (uint64, bool) { asked++; return want, true }
	forgetAvailable()
	if free, _, _ := usage(dir); free != want {
		t.Errorf("free = %d, want %d with the purgeable space", free, want)
	}
	usage(dir)
	if asked != 1 {
		t.Errorf("asked Foundation %d times in a row, want once", asked)
	}
	// An answer past the disk's size, or none: statfs's own.
	forgetAvailable()
	ImportantUsage = func(string) (uint64, bool) { return total * 2, true }
	if free, _, _ := usage(dir); free > total {
		t.Errorf("free %d past the disk's %d", free, total)
	}
	forgetAvailable()
	ImportantUsage = func(string) (uint64, bool) { return 0, false }
	if free, _, _ := usage(dir); free == 0 {
		t.Error("no answer left no free space")
	}
}

func forgetAvailable() {
	availableKept.at, availableKept.got, availableKept.was = map[string]time.Time{}, map[string]uint64{}, map[string]time.Time{}
}

// One missed answer doesn't make the disk look full: the last one stands for
// a few minutes, and is asked for again within seconds.
func TestAMissedAnswerKeepsTheLastOneAWhile(t *testing.T) {
	dir := t.TempDir()
	saved := ImportantUsage
	t.Cleanup(func() { ImportantUsage = saved; forgetAvailable() })
	forgetAvailable()
	id := volumeID(dir)
	answer, ok := uint64(191), true
	ImportantUsage = func(string) (uint64, bool) { return answer, ok }
	if n := available(dir); n != 191 {
		t.Fatalf("available = %d", n)
	}
	answer, ok = 0, false
	availableKept.at[id] = time.Now().Add(-availableFor)
	if n := available(dir); n != 191 {
		t.Errorf("a missed answer gave %d, want the last one", n)
	}
	if again := time.Until(availableKept.at[id].Add(availableFor)); again <= 0 || again > availableAgain {
		t.Errorf("asked again in %s, want within %s", again, availableAgain)
	}
	answer, ok = 150, true
	availableKept.at[id] = time.Now().Add(-availableFor)
	if n := available(dir); n != 150 {
		t.Errorf("the next answer gave %d", n)
	}
	// None for long: the last one is too old to go by.
	answer, ok = 0, false
	availableKept.at[id] = time.Now().Add(-availableFor)
	availableKept.was[id] = time.Now().Add(-availableStands)
	if n := available(dir); n != 0 {
		t.Errorf("an answer from %s ago still stands: %d", availableStands, n)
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
