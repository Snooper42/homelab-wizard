package tailnet

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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

// DEV-11: who serves the addresses without a domain, as .env says, else
// this machine's own Tailscale when the container isn't installed.
func TestServeOnHost(t *testing.T) {
	asked := 0
	connected := func(v bool) func() bool { return func() bool { asked++; return v } }
	cases := []struct {
		env       map[string]string
		installed bool
		host      bool
		want      bool
	}{
		{map[string]string{}, false, true, true},
		{map[string]string{}, false, false, false},
		{map[string]string{}, true, true, false},
		{map[string]string{ServeKey: "host"}, true, false, true},
		{map[string]string{ServeKey: "container"}, false, true, false},
		{map[string]string{"HOMELAB_DOMAIN": "example.com"}, false, true, false},
		{map[string]string{"HOMELAB_DOMAIN": "example.com", ServeKey: "host"}, false, true, false},
	}
	for _, c := range cases {
		if got := ServeOnHost(c.env, c.installed, connected(c.host)); got != c.want {
			t.Errorf("%v installed=%v connected=%v: %v", c.env, c.installed, c.host, got)
		}
	}
	asked = 0
	ServeOnHost(map[string]string{"HOMELAB_DOMAIN": "example.com"}, false, connected(true))
	if asked != 0 {
		t.Error("with a domain, it still asked the Mac's Tailscale")
	}
	if ServeOnHost(map[string]string{}, false, nil) {
		t.Error("no way to ask, yet the host serves")
	}
}

func TestHostServeArgs(t *testing.T) {
	// The apps themselves don't change the commands: only their ports.
	got := HostServeArgs([]Route{{Port: 8087}, {Port: 8384}}, []Forward{{Port: 22000}, {Port: 8384}})
	want := [][]string{
		{"serve", "--bg", "--https=8087", "http://127.0.0.1:8087"},
		{"serve", "--bg", "--https=8384", "http://127.0.0.1:8384"},
		{"serve", "--bg", "--tcp=22000", "tcp://127.0.0.1:22000"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("serve: %v", got)
	}
	// Off: only what this homelab served before and no longer does.
	off := HostServeOff(want, want[:1])
	if !reflect.DeepEqual(off, [][]string{{"serve", "--https=8384", "off"}, {"serve", "--tcp=22000", "off"}}) {
		t.Errorf("off: %v", off)
	}
	if HostServeOff(nil, want) != nil {
		t.Error("nothing served before, yet something is taken off")
	}
}

// fakeTailscale puts a tailscale on an otherwise empty PATH that prints out
// (its status --json) and exits with code; the Mac app's path leads nowhere.
func fakeTailscale(t *testing.T, out string, code int) {
	t.Helper()
	dir := t.TempDir()
	old := macCLI
	t.Cleanup(func() { macCLI = old })
	macCLI = filepath.Join(dir, "no-app", "Tailscale")
	t.Setenv("PATH", dir)
	name, script := "tailscale", fmt.Sprintf("#!/bin/sh\necho '%s'\nexit %d\n", out, code)
	if runtime.GOOS == "windows" {
		name, script = "tailscale.bat", fmt.Sprintf("@echo %s\r\n@exit /b %d\r\n", out, code)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// DEV-11: Setup asks whether this machine's own Tailscale is connected
// before it serves the addresses there.
func TestHostConnected(t *testing.T) {
	ctx := context.Background()
	t.Run("none installed", func(t *testing.T) {
		old := macCLI
		defer func() { macCLI = old }()
		macCLI = filepath.Join(t.TempDir(), "no-app", "Tailscale")
		t.Setenv("PATH", t.TempDir())
		if HostConnected(ctx) {
			t.Fatal("connected with no tailscale anywhere")
		}
	})
	for _, tc := range []struct {
		name string
		out  string
		code int
		want bool
	}{
		{"running", `{"BackendState":"Running","Self":{"DNSName":"mac.tail1.ts.net."}}`, 0, true},
		{"signed out", `{"BackendState":"NeedsLogin"}`, 0, false},
		{"stopped, exit 1", `{"BackendState":"Running"}`, 1, false},
		{"not JSON", `Tailscale is stopped.`, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeTailscale(t, tc.out, tc.code)
			if got := HostConnected(ctx); got != tc.want {
				t.Fatalf("HostConnected = %v, want %v", got, tc.want)
			}
		})
	}
}
