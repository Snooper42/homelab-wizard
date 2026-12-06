package main

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/core"
)

func TestChoosingTheFolder(t *testing.T) {
	a, w := testApp(t)
	root := a.root
	w.pick = ""
	if h, err := a.ChooseRoot(); err != nil || h.Root != root {
		t.Fatalf("cancelled: %+v %v", h, err)
	}
	w.pick = t.TempDir()
	if _, err := a.ChooseRoot(); err == nil || !strings.Contains(err.Error(), "no compose.yaml") {
		t.Fatalf("not a homelab: %v", err)
	}
	w.pick = root
	if h, err := a.ChooseRoot(); err != nil || !h.RootOK || core.Root() != root {
		t.Fatalf("the homelab: %+v %v (remembered %q)", h, err, core.Root())
	}
	w.pick = "/picked"
	if got, err := a.ChooseFolder("MEDIA_ROOT"); err != nil || got != "/picked" {
		t.Fatalf("ChooseFolder: %q %v", got, err)
	}
	// ~/Homelab is there already, so it is chosen as it is.
	if h, err := a.CreateHomelab(); err != nil || h.Root != root {
		t.Fatalf("CreateHomelab with ~/Homelab there: %+v %v", h, err)
	}
	a.root = ""
	os.RemoveAll(root)
	if _, err := a.CreateHomelab(); err == nil || !strings.Contains(err.Error(), "does not carry the homelab files") {
		t.Fatalf("CreateHomelab without a kit: %v", err)
	}
	if _, err := a.Settings(); err == nil {
		t.Fatal("Settings without a folder")
	}
	if _, err := a.PairPhone("Kitchen", false, ""); err == nil {
		t.Fatal("PairPhone without a folder")
	}
}

// Start on a native app (Jellyfin) on Linux asks for the password through
// pkexec. Closing that prompt, or a service that fails, says what happened
// and what to do in plain words, never "exit status 126" or pkexec's own
// "Error executing command as another user".
func TestStartingANativeAppSaysWhyPlainly(t *testing.T) {
	if goruntime.GOOS != "linux" {
		t.Skip("the Linux path: systemctl through pkexec")
	}
	a, _ := testApp(t)
	for _, c := range []struct {
		name, pkexec, want string
	}{
		{"dismissed", "echo 'Error executing command as another user: Request dismissed' >&2; exit 126",
			"Jellyfin did not start: it needs your password. Press Start again and enter it."},
		{"not allowed", "echo 'Error executing command as another user: Not authorized' >&2; exit 127",
			"Jellyfin did not start: this account may not start it. Ask whoever set up this computer, or start Jellyfin as its installer says."},
		{"service fails", "echo 'Job for jellyfin.service failed because the control process exited with error code.' >&2; exit 1",
			"Jellyfin did not start: Job for jellyfin.service failed because the control process exited with error code."},
	} {
		t.Run(c.name, func(t *testing.T) {
			bin := t.TempDir()
			for name, body := range map[string]string{"systemctl": "exit 0", "pkexec": c.pkexec} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			err := a.OpenNativeApp("jellyfin")
			if err == nil || err.Error() != c.want {
				t.Errorf("Start says %q\nwant      %q", err, c.want)
			}
		})
	}
}
