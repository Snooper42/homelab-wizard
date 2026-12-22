package diskspace

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ImportantUsage asks Foundation for the volume's available capacity for
// important usage, which counts purgeable space as Finder and System
// Settings do (statfs leaves it out): through osascript's JavaScript, so
// the CLI needs no cgo. The desktop app, built with cgo, sets its own
// (app/purgeable_darwin.go); tests replace it. macOS now and then gives no
// answer (seen on CI's Mac), so it's asked once more.
var ImportantUsage = func(path string) (uint64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n, ok := askFoundation(ctx, path)
	if !ok && ctx.Err() == nil {
		time.Sleep(300 * time.Millisecond)
		n, ok = askFoundation(ctx, path)
	}
	return n, ok
}

func askFoundation(ctx context.Context, path string) (uint64, bool) {
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", importantJS, path).Output() // #nosec G204 -- a fixed program; the path is an argument, never code
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	return n, err == nil && n > 0
}

const importantJS = `ObjC.import('Foundation');
function run(argv) {
  var key = 'NSURLVolumeAvailableCapacityForImportantUsageKey';
  var vals = $.NSURL.fileURLWithPath(argv[0]).resourceValuesForKeysError($([key]), null);
  if (!vals) return '';
  var n = vals.objectForKey(key);
  return n ? String(ObjC.unwrap(n)) : '';
}`

// availableKept is each volume's last answer for a while: osascript takes
// a moment, and Status asks every few seconds.
var availableKept = struct {
	sync.Mutex
	at  map[string]time.Time // asked
	got map[string]uint64
	was map[string]time.Time // answered
}{at: map[string]time.Time{}, got: map[string]uint64{}, was: map[string]time.Time{}}

const (
	availableFor = 2 * time.Minute
	// A miss after an answer: the answer stands this long, asked for again
	// this soon. The smaller figure would read as a disk suddenly full.
	availableStands = 10 * time.Minute
	availableAgain  = 10 * time.Second
)

// available is the volume's free space counting what the system frees on
// demand, 0 where it can't be told.
func available(path string) uint64 {
	id := volumeID(path)
	availableKept.Lock()
	if at, ok := availableKept.at[id]; ok && time.Since(at) < availableFor {
		n := availableKept.got[id]
		availableKept.Unlock()
		return n
	}
	availableKept.Unlock()
	n, ok := ImportantUsage(path)
	availableKept.Lock()
	defer availableKept.Unlock()
	now := time.Now()
	switch was, before := availableKept.was[id]; {
	case ok:
		availableKept.was[id] = now
	case before && now.Sub(was) < availableStands:
		n = availableKept.got[id]
		now = now.Add(availableAgain - availableFor)
	default:
		n = 0
	}
	availableKept.at[id], availableKept.got[id] = now, n
	return n
}
