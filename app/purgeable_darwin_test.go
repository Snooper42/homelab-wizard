package main

import (
	"os"
	"syscall"
	"testing"
)

// macOS's Storage counts free space with what it can purge (the owner, Dec 4: Settings said 53 GB free, macOS
// 99.22 GB). Read on a real Mac (CI's macOS runner): what it adds is never negative and never more than the disk, and
// a folder that isn't there adds nothing.
func TestPurgeableIsReadFromMacOS(t *testing.T) {
	home, _ := os.UserHomeDir()
	var st syscall.Statfs_t
	if err := syscall.Statfs(home, &st); err != nil {
		t.Fatal(err)
	}
	free, total := st.Bavail*uint64(st.Bsize), st.Blocks*uint64(st.Bsize)
	p := purgeable(home, free)
	t.Logf("free %d, total %d, purgeable %d", free, total, p)
	if p > total {
		t.Fatalf("purgeable %d is more than the disk (%d)", p, total)
	}
	// Told nothing is free, all of macOS's available is said: it reads the volume.
	if all := purgeable(home, 0); all == 0 || all < free/2 {
		n, why := importantFree(home) // what macOS says, for a failure on CI's Mac (once in December 2026)
		t.Fatalf("macOS's available read as %d, with %d free (asked again: %d, %q)", all, free, n, why)
	}
	if purgeable("/no/such/folder/here", 0) != 0 {
		t.Fatal("a folder that isn't there has purgeable space")
	}
}
