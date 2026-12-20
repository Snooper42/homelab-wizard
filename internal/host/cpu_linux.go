package host

import (
	"os"
	"sync"
	"time"
)

var (
	statMu              sync.Mutex
	lastBusy, lastTotal uint64
	// procStat and pause are the file read and the wait before a first
	// second reading; tests swap them.
	procStat = "/proc/stat"
	pause    = time.Sleep
)

// cpuUsed is how busy the processor was since the last reading (a fifth of a
// second's, the first time).
func cpuUsed() float64 {
	statMu.Lock()
	defer statMu.Unlock()
	read := func() (uint64, uint64, bool) {
		data, err := os.ReadFile(procStat)
		if err != nil {
			return 0, 0, false
		}
		return parseProcStat(data)
	}
	if lastTotal == 0 {
		b, t, ok := read()
		if !ok {
			return 0
		}
		lastBusy, lastTotal = b, t
		pause(200 * time.Millisecond)
	}
	b, t, ok := read()
	if !ok || t <= lastTotal || b < lastBusy {
		return 0
	}
	p := 100 * float64(b-lastBusy) / float64(t-lastTotal)
	lastBusy, lastTotal = b, t
	return clampPercent(p)
}
