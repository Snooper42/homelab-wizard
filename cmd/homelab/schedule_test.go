package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestTransientPath(t *testing.T) {
	cases := []struct {
		path, appDir string
		want         bool
	}{
		{"/tmp/.mount_HomelaAbC123/usr/bin/homelab", "", true},
		{"/tmp/appimage_extracted_d0f6/usr/bin/homelab", "", true},
		{"/opt/apps/AppDir/usr/bin/homelab", "/opt/apps/AppDir", true},
		{"/private/var/folders/x/AppTranslocation/1234/d/Homelab Wizard.app/Contents/Helpers/homelab", "", true},
		{"/Applications/Homelab Wizard.app/Contents/Helpers/homelab", "", false},
		{"/home/deck/Homelab/bin/homelab", "/opt/apps/AppDir", false},
		{"/usr/bin/homelab", "", false},
	}
	for _, c := range cases {
		if got := transientPath(c.path, c.appDir); got != c.want {
			t.Errorf("transientPath(%q, %q) = %v", c.path, c.appDir, got)
		}
	}
}

func TestScheduleCopiesTransientCLI(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	appDir := t.TempDir()
	bin := filepath.Join(appDir, "usr", "bin", "homelab")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDIR", appDir)
	h := &homelab{Homelab: &cli.Homelab{Root: root, UI: &ui.UI{Out: io.Discard}}}
	got, err := h.lastingBinary(bin)
	if runtime.GOOS == "windows" {
		// No AppImage or translocated app there: the CLI stays where it is.
		if err != nil || got != bin {
			t.Fatalf("lastingBinary on Windows = %q, %v", got, err)
		}
		return
	}
	if err != nil || got != filepath.Join(root, "bin", "homelab") {
		t.Fatalf("lastingBinary = %q, %v", got, err)
	}
	if fi, err := os.Stat(got); err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Fatalf("copy missing or not executable: %v", err)
	}
	if same, _ := h.lastingBinary("/usr/bin/homelab"); same != "/usr/bin/homelab" {
		t.Errorf("a lasting path was replaced: %q", same)
	}
}
