package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The homelab's name on the Wi-Fi goes before serve returns: the phone pages run inside the background agent, and a
// name left behind would point phones and mirrors at a homelab that is not there.
// Linux's Avahi here; a Mac's own is checked for real (TestOneProgramForReal).
func TestServeTakesItsNameWithIt(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "COMPANION_BIND_IP=0.0.0.0")
	h, err := newHomelab(&ui.UI{Out: io.Discard}, root)
	if err != nil {
		t.Fatal(err)
	}
	bin, said := t.TempDir(), filepath.Join(t.TempDir(), "pid")
	script := "#!/bin/sh\necho $$ > " + said + ".new && mv " + said + ".new " + said + "\nexec sleep 300\n"
	if err := os.WriteFile(filepath.Join(bin, "avahi-publish-service"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.serveCmd().Serve(ctx, []string{"--port", "0"}) }()
	var pid int
	for end := time.Now().Add(20 * time.Second); pid == 0; time.Sleep(50 * time.Millisecond) {
		if data, err := os.ReadFile(said); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		}
		if time.Now().After(end) {
			t.Fatal("no name was given out")
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/proc/" + strconv.Itoa(pid)); err == nil {
		t.Error("its name is still given out")
	}
}
