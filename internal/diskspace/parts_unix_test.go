//go:build !windows

package diskspace

import (
	"os"
	"path/filepath"
	"testing"
)

// A file longer than what it holds (an online-only placeholder, a sparse disk
// image) counts what it takes on disk, as Finder's Get Info does, not its
// length (allocated_unix.go; Windows counts the length).
func TestAllocatedCountsBlocksNotLength(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "photo.jpg"), make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(d, "online-only.mov"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(10 << 30); err != nil { // 10 GB long, nothing on disk
		t.Fatal(err)
	}
	f.Close()
	n, err := Allocated(d)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1<<20 || n > 2<<20 {
		t.Errorf("Allocated = %d bytes, want the 1 MB photo's (not the 10 GB placeholder's length)", n)
	}
}
