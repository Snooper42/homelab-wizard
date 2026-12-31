//go:build darwin || linux

package diskspace

import (
	"fmt"
	"os"
	"syscall"
)

func usage(path string) (free, total uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	// Bavail: what an ordinary user may still write (root keeps a reserve).
	free, total = uint64(st.Bavail)*uint64(st.Bsize), uint64(st.Blocks)*uint64(st.Bsize) // #nosec G115 -- block counts and sizes are never negative
	// On a Mac, what Finder calls available counts the space the system
	// frees as soon as something needs it (local snapshots, caches): the
	// owner's Mac read 47 GB free here and 191 GB in System Settings.
	if more := available(path); more > free && more <= total {
		free = more
	}
	return free, total, nil
}

// volumeID is the device the folder is on.
func volumeID(path string) string {
	if fi, err := os.Stat(path); err == nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			return fmt.Sprint(st.Dev)
		}
	}
	return path
}

// ReadOnly is whether the disk the folder is on can't be written to now.
func ReadOnly(path string) bool {
	var st syscall.Statfs_t
	return syscall.Statfs(path, &st) == nil && uint64(st.Flags)&1 != 0 // #nosec G115 -- a bit; MNT_RDONLY and ST_RDONLY are both 1
}
