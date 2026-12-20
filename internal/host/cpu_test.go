package host

import "testing"

func TestPSCPUIsAShareOfEveryCore(t *testing.T) {
	ps := []byte("  0.0\n 45.5\n120.0\n  2,5\n\n  junk\n")
	if got := parsePSCPU(ps, 4); got != 42 { // (45.5+120+2.5)/4
		t.Fatalf("4 cores: %v, want 42", got)
	}
	if got := parsePSCPU([]byte("900\n"), 4); got != 100 {
		t.Fatalf("over every core: %v, want 100", got)
	}
	if got := parsePSCPU(ps, 0); got != 0 {
		t.Fatalf("no cores: %v", got)
	}
}

func TestProcStatBusyLeavesIdleAndIOWaitOut(t *testing.T) {
	stat := []byte("cpu  100 5 50 800 40 3 2 0 0 0\ncpu0 50 2 25 400 20 1 1 0 0 0\nintr 1\n")
	busy, total, ok := parseProcStat(stat)
	if !ok || busy != 160 || total != 1000 {
		t.Fatalf("busy %d of %d (%v), want 160 of 1000", busy, total, ok)
	}
	if _, _, ok := parseProcStat([]byte("cpu  1 x 3 4 5\n")); ok {
		t.Fatal("a broken line read as ticks")
	}
	if _, _, ok := parseProcStat([]byte("intr 1\n")); ok {
		t.Fatal("no cpu line read as ticks")
	}
}
