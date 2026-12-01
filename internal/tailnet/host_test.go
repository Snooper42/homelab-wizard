package tailnet

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestParsePrefs(t *testing.T) {
	for _, tc := range []struct {
		in      string
		accepts bool
		bad     bool
	}{
		// What the Mac app's `tailscale debug prefs` prints, cut down.
		{in: `{"ControlURL":"https://controlplane.tailscale.com","RouteAll":false,"CorpDNS":false,"WantRunning":true}`},
		{in: `{"CorpDNS":true}`, accepts: true},
		// No CorpDNS at all is not taken as "off": the caller can't know.
		{in: `{"WantRunning":true}`, bad: true},
		{in: `Tailscale is stopped.`, bad: true},
	} {
		got, err := ParsePrefs([]byte(tc.in))
		if (err != nil) != tc.bad || got != tc.accepts {
			t.Errorf("ParsePrefs(%q) = %v, %v; want accepts %v, error %v", tc.in, got, err, tc.accepts, tc.bad)
		}
	}
}

func TestHostCLI(t *testing.T) {
	dir := t.TempDir()
	old := macCLI
	defer func() { macCLI = old }()
	macCLI = filepath.Join(dir, "no-app", "Tailscale")
	t.Setenv("PATH", dir)
	if got := HostCLI(); got != "" {
		t.Fatalf("no tailscale anywhere: %q", got)
	}
	name := "tailscale"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(dir, name)
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := HostCLI(); got != bin {
		t.Fatalf("tailscale on the PATH: %q, want %q", got, bin)
	}
	// On a Mac, the app's own command line comes first, before one on the
	// PATH; elsewhere the Mac app's path means nothing.
	app := filepath.Join(dir, "Tailscale.app", "Tailscale")
	if err := os.MkdirAll(filepath.Dir(app), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	macCLI = app
	if got := hostCLI("darwin"); got != app {
		t.Fatalf("a Mac with the app: %q, want %q", got, app)
	}
	if got := hostCLI("linux"); got != bin {
		t.Fatalf("Linux, the Mac app's path set: %q, want %q", got, bin)
	}
	// A Mac without the app still finds tailscale on the PATH.
	macCLI = filepath.Join(dir, "no-app", "Tailscale")
	if got := hostCLI("darwin"); got != bin {
		t.Fatalf("a Mac without the app: %q, want %q", got, bin)
	}
}
