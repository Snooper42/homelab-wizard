//go:build !windows

package diskspace

import (
	"io/fs"
	"syscall"
)

// allocated is the space a file takes on its disk: its blocks, so a cloud
// folder's file that is only online (a Proton Drive or iCloud placeholder)
// takes nothing, and a sparse file only what it holds.
func allocated(info fs.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Blocks * 512
	}
	return info.Size()
}
