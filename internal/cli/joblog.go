package cli

import (
	"bytes"
	"cmp"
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
		if err := SplitLog(path, filepath.Join(dir, name+".1.log"), limit); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

// SplitLog moves the older half of path, up to a line's end, to older, once
// path has reached limit. Of several at once (two agents, as one hands over to
// the next) the first splits it, and the others find it short again: each
// cutting it would lose the older half. Each file is written beside its place
// and renamed into it, so a split cut short leaves the log whole.
func SplitLog(path, older string, limit int64) error {
	var failed error
	err := lockedfile.Update(path, 0o600, func(data []byte) ([]byte, bool) {
		if len(data) == 0 || int64(len(data)) < limit {
			return nil, false
		}
		cut := len(data) / 2
		if i := bytes.IndexByte(data[cut:], '\n'); i >= 0 {
			cut += i + 1
		}
		failed = lockedfile.Write(older, data[:cut], 0o600)
		return data[cut:], failed == nil
	})
	return cmp.Or(failed, err)
}
