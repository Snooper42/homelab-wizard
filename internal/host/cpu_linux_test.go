package host

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// cpuUsed against a /proc/stat the test writes: the first reading waits and
// reads twice, later ones count from the last; a broken or missing file, or
// counters that went back, give 0.
func TestCPUUsedBetweenReadings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "stat")
	write := func(line string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(line+"\nintr 1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oldFile, oldPause := procStat, pause
	t.Cleanup(func() { procStat, pause = oldFile, oldPause; lastBusy, lastTotal = 0, 0 })
	procStat, lastBusy, lastTotal = file, 0, 0

	// First reading: one, a pause (the counters move meanwhile), another.
	write("cpu  100 0 100 800 0 0 0 0 0 0")
	paused := 0
	pause = func(time.Duration) { paused++; write("cpu  130 0 130 840 0 0 0 0 0 0") }
	if got := cpuUsed(); paused != 1 || got != 60 { // 60 busy of 100
		t.Fatalf("first reading: %v after %d pauses, want 60 after 1", got, paused)
	}
	// Later: from the last reading, no pause.
	write("cpu  140 0 140 920 0 0 0 0 0 0")
	if got := cpuUsed(); paused != 1 || got != 20 { // 20 busy of 100
		t.Fatalf("next reading: %v after %d pauses, want 20 and no new pause", got, paused)
	}
	// Counters that went back (a reboot under a long-lived process): 0.
	write("cpu  1 0 1 9 0 0 0 0 0 0")
	if got := cpuUsed(); got != 0 {
		t.Fatalf("counters went back: %v", got)
	}
	// A broken file and a missing one: 0, and nothing panics.
	write("cpu  x")
	if got := cpuUsed(); got != 0 {
		t.Fatalf("broken file: %v", got)
	}
	procStat, lastBusy, lastTotal = filepath.Join(t.TempDir(), "none"), 0, 0
	if got := cpuUsed(); got != 0 {
		t.Fatalf("missing file: %v", got)
	}
}

func TestCPUUsedOnThisMachine(t *testing.T) {
	if p := CPUUsed(); p < 0 || p > 100 {
		t.Fatalf("CPUUsed %v outside 0–100", p)
	}
}
