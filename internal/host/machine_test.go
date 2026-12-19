package host

import (
	"runtime"
	"testing"
	"time"
)

func TestParseMeminfo(t *testing.T) {
	data := []byte("MemFree:  1000 kB\nMemTotal:       32768000 kB\nMemAvailable: 5 kB\n")
	if got := parseMeminfo(data); got != 32768000*1024 {
		t.Errorf("%d", got)
	}
	for _, bad := range []string{"", "MemTotal:\n", "MemTotal: lots kB\n", "MemFree: 1 kB\n"} {
		if got := parseMeminfo([]byte(bad)); got != 0 {
			t.Errorf("%q: %d", bad, got)
		}
	}
	if got := parseMeminfo([]byte("MemTotal: 2048\n")); got != 2048 {
		t.Errorf("no unit: %d", got)
	}
}

func TestParseBtime(t *testing.T) {
	if got := parseBtime([]byte("cpu  1 2 3\nbtime 1764000000\nprocesses 5\n")); !got.Equal(time.Unix(1764000000, 0)) {
		t.Errorf("%v", got)
	}
	for _, bad := range []string{"", "btime\n", "btime x\n", "btime 0\n"} {
		if got := parseBtime([]byte(bad)); !got.IsZero() {
			t.Errorf("%q: %v", bad, got)
		}
	}
}

// On the systems CI runs (Linux, macOS, Windows), this machine's memory and boot time are told, and make sense.
func TestThisMachine(t *testing.T) {
	switch runtime.GOOS {
	case "linux", "darwin", "windows":
	default:
		t.Skip("not told here")
	}
	if m := Memory(); m < 256<<20 {
		t.Errorf("memory: %d", m)
	}
	if u := MemoryUsed(); u == 0 || u > Memory() {
		t.Errorf("memory used: %d of %d", u, Memory())
	}
	if b := Booted(); b.IsZero() || b.After(time.Now()) || time.Since(b) > 10*365*24*time.Hour {
		t.Errorf("booted: %v", b)
	}
}

// The Mac's memory in use as Activity Monitor adds it: app memory (anonymous
// less purgeable), wired, and the compressor's (the owner's Mac, Dec 19:
// Analytics said 1.6 GB, the apps' alone, while the Mac used 12.5 GB).
func TestParseVMStat(t *testing.T) {
	out := []byte(`Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                                3000.
Pages active:                            300000.
Pages inactive:                          290000.
Pages speculative:                         5000.
Pages throttled:                              0.
Pages wired down:                        150000.
Pages purgeable:                          10000.
"Translation faults":                 123456789.
File-backed pages:                       180000.
Anonymous pages:                         410000.
Pages stored in compressor:              900000.
Pages occupied by compressor:            290000.
`)
	if got, want := parseVMStat(out), uint64(410000-10000+150000+290000)*16384; got != want {
		t.Errorf("used = %d, want %d", got, want)
	}
	// An older vm_stat without anonymous pages: the active ones stand for app memory.
	old := []byte("Mach Virtual Memory Statistics: (page size of 4096 bytes)\nPages active: 100.\nPages wired down: 50.\nPages occupied by compressor: 10.\n")
	if got := parseVMStat(old); got != 160*4096 {
		t.Errorf("older vm_stat: %d", got)
	}
	for _, bad := range []string{"", "Pages wired down: 5.\n", "Mach Virtual Memory Statistics: (page size of 4096 bytes)\nPages active: 1.\n"} {
		if got := parseVMStat([]byte(bad)); got != 0 {
			t.Errorf("%q: %d", bad, got)
		}
	}
}

func TestParseMemAvailable(t *testing.T) {
	if got := parseMemAvailable([]byte("MemTotal: 16000 kB\nMemFree: 1000 kB\nMemAvailable: 6000 kB\n")); got != 10000*1024 {
		t.Errorf("used = %d", got)
	}
	for _, bad := range []string{"", "MemTotal: 16000 kB\n", "MemTotal: 1 kB\nMemAvailable: 2 kB\n", "MemTotal: x kB\nMemAvailable: 1 kB\n"} {
		if got := parseMemAvailable([]byte(bad)); got != 0 {
			t.Errorf("%q: %d", bad, got)
		}
	}
}
