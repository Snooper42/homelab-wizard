//go:build !windows

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

// The startup an agent began, which waits for the media drive, ends when that
// agent is gone (it crashed): the one that comes back starts its own. While
// what started it is there, it waits.
func TestStartupEndsWithWhatStartedIt(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "MEDIA_ROOT="+filepath.Join(t.TempDir(), "not-mounted"))
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// A shell starts it and stays; killed, it can't end what it started.
	agent := exec.Command("sh", "-c", `"$0" --root "$1" up --apply --wait-media 10m & wait`, self, root)
	agent.Env = append(os.Environ(), asCLI+"=1")
	out, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	agent.Stdout, agent.Stderr = w, w
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	w.Close()
	said := make(chan string, 1)
	go func() { // its output ends when it does
		var b bytes.Buffer
		_, _ = b.ReadFrom(out)
		said <- b.String()
	}()
	select {
	case s := <-said:
		t.Fatalf("it didn't wait for the drive:\n%s", s)
	case <-time.After(5 * time.Second):
	}
	_ = agent.Process.Kill()
	_ = agent.Wait()
	select {
	case s := <-said:
		if !strings.Contains(s, "what started this is gone") || strings.Contains(s, "Start the homelab") {
			t.Errorf("it went on alone:\n%s", s)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("it still waits, with nothing left that started it")
	}
}
