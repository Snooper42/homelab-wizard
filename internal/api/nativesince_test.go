package api

import (
	"context"
	"net"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestFirstPID(t *testing.T) {
	for in, want := range map[string]string{
		"4242\n":        "4242",
		"  4242\n981\n": "4242",
		"":              "",
		"\n":            "",
		"lsof: no\n":    "",
		"42a\n":         "",
	} {
		if got := firstPID(in); got != want {
			t.Errorf("firstPID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStartedAt(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"Sat Nov 28 12:25:47 2026\n": "2026-11-28T17:25:47Z",
		"Mon Nov  2 09:05:00 2026\n": "2026-11-02T14:05:00Z", // ps pads a one-digit day
		"":                           "",
		"yesterday":                  "",
	} {
		if got := startedAt(in, ny); got != want {
			t.Errorf("startedAt(%q) = %q, want %q", in, got, want)
		}
	}
}

// For real: the program listening on a port is this test, so NativeSince
// says when this test started, where lsof and ps are on the machine.
func TestNativeSinceForReal(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	got := NativeSince(context.Background(), port)
	_, lsofErr := exec.LookPath("lsof")
	if (runtime.GOOS != "darwin" && runtime.GOOS != "linux") || lsofErr != nil {
		if got != "" {
			t.Fatalf("NativeSince = %q without lsof, want none", got)
		}
		return
	}
	at, err := time.Parse(time.RFC3339, got)
	if err != nil {
		t.Fatalf("NativeSince = %q, want a time: %v", got, err)
	}
	if now := time.Now(); at.After(now.Add(time.Second)) || at.Before(now.Add(-6*time.Hour)) {
		t.Fatalf("NativeSince = %s, want this test's start, before %s", at, now)
	}
}
