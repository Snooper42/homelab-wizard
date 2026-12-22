package library

import (
	"os"
	"syscall"
)

// addedAt is when a folder came here: when it was made. Shrinking a film or putting lyrics beside a song changes the
// folder's own date, and neither is new. One on a drive that keeps no such date has when it last changed.
func addedAt(fi os.FileInfo) int64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Birthtimespec.Sec > 0 {
		return st.Birthtimespec.Sec
	}
	return fi.ModTime().Unix()
}
