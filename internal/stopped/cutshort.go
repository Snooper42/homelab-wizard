package stopped

import (
	"os"
	"path/filepath"
	"time"
)

// A rollback marks the copy of today's data it set aside, in
// recovery-staging/rolled-back/<app>/<time>/, while it replaces the app's own
// (internal/backup, Begin and Finish). The mark is what counts: this
// package's record only keeps the jobs that start several apps from trying.
const (
	// RolledBackFolder is where a rollback sets aside what an app held.
	RolledBackFolder = "rolled-back"
	// UnfinishedFile is the mark: the app's data is being replaced.
	UnfinishedFile = "unfinished"
	// RanFile, beside it: the app was started since, outside the homelab, so
	// what it holds is its own, and newer than the copy.
	RanFile = "ran"
)

// CutShort says whether a rollback of app was cut short, so that what it
// holds is a mix of two days no version should start on.
func CutShort(root, app string) bool {
	marks, _ := filepath.Glob(filepath.Join(root, "recovery-staging", RolledBackFolder, app, "*", UnfinishedFile))
	for _, m := range marks {
		if _, err := os.Stat(filepath.Join(filepath.Dir(m), RanFile)); err != nil {
			return true
		}
	}
	return false
}

// CutShortError is why an app isn't started: CutShort.
type CutShortError struct{ App string }

func (e *CutShortError) Error() string {
	return "the last rollback of " + e.App + " was cut short, so its data is a mix of two days, for no version to run on: homelab rollback " + e.App + " --undo puts back what it held before"
}

// HoldHalf notes that id's data is about to be replaced: nothing starts it
// until HalfDone. A person's own stop is kept, for after.
func HoldHalf(path string, now time.Time, id string) error {
	return Update(path, func(r Record) bool {
		s := Stop{Since: now.Truncate(time.Second), Why: HalfPutBack}
		switch was, ok := r[id]; {
		case ok && was.Why == HalfPutBack:
			return false
		case ok && was.Why != ForAJob:
			s.Was = &was
		}
		r[id] = s
		return true
	})
}

// HalfDone takes HoldHalf back, once id has one day's data again.
func HalfDone(path, id string) error {
	return Update(path, func(r Record) bool {
		s, ok := r[id]
		if !ok || s.Why != HalfPutBack {
			return false
		}
		if s.Was != nil {
			r[id] = *s.Was
		} else {
			delete(r, id)
		}
		return true
	})
}
