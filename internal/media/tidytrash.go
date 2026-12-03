package media

import (
	"io/fs"
	"path/filepath"
)

// TidyTrash is the folder at the top of a drive where Library keeps what it
// replaced or threw away when the drive's own Trash can't be used (a Mac
// drive whose .Trashes macOS refuses, a Windows USB drive or share): a
// folder a day, kept TrashKeepDays, emptied sooner while the drive is
// getting full (tools/media/media_common.py, make_room).
func TidyTrash(drive string) string { return filepath.Join(drive, ".tidy-trash") }

// TidyTrashBytes is how much Library's trash holds on the drive whose top is
// drive (diskspace.ExternalDrive): space Library gives back by itself, so
// not the drive filling (the disk runway can add it back to free). Links are
// not followed; 0 with no trash there.
func TidyTrashBytes(drive string) uint64 {
	var n uint64
	_ = filepath.WalkDir(TidyTrash(drive), func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				if size := info.Size(); size > 0 {
					n += uint64(size)
				}
			}
		}
		return nil
	})
	return n
}
