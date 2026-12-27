package main

import (
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

// programSays is what the program prints with these arguments, and its exit code.
func programSays(t *testing.T, args ...string) (string, int) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	real := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = real }()
	said := make(chan string)
	go func() { out, _ := io.ReadAll(r); said <- string(out) }()
	code := program(args)
	w.Close()
	return <-said, code
}

// The program says the version it was built as, and a command it doesn't have ends as a failure.
func TestProgram(t *testing.T) {
	built, told := version, cli.Version
	t.Cleanup(func() { version, cli.Version = built, told; signal.Reset(syscall.SIGPIPE) })
	version = "9.8.7"
	if out, code := programSays(t, "version"); code != 0 || out != "homelab 9.8.7\n" {
		t.Errorf("version: %d %q", code, out)
	}
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	if out, code := programSays(t, "--root", root, "no-such-command"); code == 0 || !strings.Contains(out, `unknown command "no-such-command"`) {
		t.Errorf("a command it doesn't have: %d %q", code, out)
	}
}
