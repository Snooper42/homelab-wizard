package main

import (
	"os/exec"
	goruntime "runtime"
	"strings"
	"testing"
)

// A command that fails says why on the page, in the CLI's own words (its
// last "✗" line), not "exit status 1"; its whole log is still in the sheet.
func TestAFailedCommandSaysWhy(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	a, _ := testApp(t)
	sh := func(script string) *exec.Cmd { return exec.Command("sh", "-c", script) }
	err := a.stream(sh(`echo "  • checking Docker"; echo "  ✗ Docker is not running: open OrbStack, then retry" >&2; exit 1`), "cli:log")
	if err == nil || err.Error() != "Docker is not running: open OrbStack, then retry" {
		t.Errorf("with the CLI's ✗ line: %v", err)
	}
	err = a.stream(sh(`echo "pulling vikunja"; echo "no space left on device" >&2; exit 2`), "cli:log")
	if err == nil || err.Error() != "no space left on device" {
		t.Errorf("without one, its last line: %v", err)
	}
	if err := a.stream(sh(`exit 3`), "cli:log"); err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("with nothing printed, the exit is all there is: %v", err)
	}
	if err := a.stream(sh(`echo done`), "cli:log"); err != nil {
		t.Errorf("a command that worked: %v", err)
	}
}
