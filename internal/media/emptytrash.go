package media

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// originals is what a day's folder of shrunk files' originals is called after its date (media_trash.py's ORIGINALS).
const originals = " originals"

// TrashDays are the day folders in Library's trash at the top of drive, oldest first: only real folders named for a
// date, never a link, and none when the trash itself is a link. Anything else there isn't Library's.
func TrashDays(drive string) ([]string, error) {
	top := TidyTrash(drive)
	info, err := os.Lstat(top)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s isn't a folder", top)
	}
	entries, err := os.ReadDir(top)
	if err != nil {
		return nil, err
	}
	var days []string
	for _, e := range entries {
		if _, err := time.Parse(time.DateOnly, strings.TrimSuffix(e.Name(), originals)); err == nil && e.IsDir() {
			days = append(days, filepath.Join(top, e.Name()))
		}
	}
	return days, nil
}

// EmptyTrash deletes Library's trash on drive for good, and says how much that was. It holds Library's lock, as a job
// that runs may still need back what it threw away.
func EmptyTrash(root, drive string) (freed uint64, err error) {
	if _, err := Acquire(root, "trash", "empty", ""); err != nil {
		if errors.Is(err, ErrBusy) {
			return 0, errors.New("Library is working on its files: try again when it's done")
		}
		return 0, err
	}
	defer func() { err = errors.Join(err, Release(root)) }()
	days, err := TrashDays(drive)
	if err != nil {
		return 0, err
	}
	before := TidyTrashBytes(drive)
	for _, day := range days {
		err = errors.Join(err, os.RemoveAll(day))
	}
	if after := TidyTrashBytes(drive); after < before {
		freed = before - after
	}
	return freed, err
}
