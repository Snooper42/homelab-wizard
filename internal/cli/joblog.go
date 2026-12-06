package cli

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// JobLogLimit is how large a job's log grows before its older half moves
// to <job>.1.log.
const JobLogLimit = 5 << 20

// OpenJobLog opens a job's log in dir for adding to. One that has reached
// limit is split first: its older half replaces <name>.1.log and the newer
// half stays, so a job keeps at most about one and a half times limit (the
// watchdog writes every 15 minutes, for as long as the homelab runs).
func OpenJobLog(dir, name string, limit int64) (*os.File, error) {
	path := filepath.Join(dir, name+".log")
	if fi, err := os.Stat(path); err == nil && fi.Size() >= limit {
		if err := SplitLog(path, filepath.Join(dir, name+".1.log")); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

// SplitLog moves the older half of path, up to a line's end, to older.
// Each file is written beside its place and renamed into it, so a split
// cut short leaves the old files as they were.
func SplitLog(path, older string) error {
	data, err := lockedfile.Read(path)
	if err != nil {
		return err
	}
	cut := len(data) / 2
	if i := bytes.IndexByte(data[cut:], '\n'); i >= 0 {
		cut += i + 1
	}
	for _, f := range []struct {
		path string
		data []byte
	}{{older, data[:cut]}, {path, data[cut:]}} {
		// A temporary file of its own: two agents rotating one log at
		// once (one handing over to the next) don't trip on each other's.
		if err := lockedfile.Write(f.path, f.data, 0o600); err != nil {
			return err
		}
	}
	return nil
}
