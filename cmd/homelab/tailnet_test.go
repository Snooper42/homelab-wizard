package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

func TestTailnetSetupServesTheRunningApps(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "tailscale", Image: "tailscale/tailscale:latest", Running: true, Project: "homelab_network", Service: "tailscale"},
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=")

	out, code := homelabCmd(t, root, "", "tailnet", "setup")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "https://homelab.tail1.ts.net:8087") {
		t.Errorf("vaultwarden's address is missing:\n%s", out)
	}
	cfg, err := os.ReadFile(filepath.Join(root, tailnet.ConfigFile))
	if err != nil || !strings.Contains(string(cfg), "8087") || strings.Contains(string(cfg), "41641") {
		t.Errorf("serve config (%v):\n%s", err, cfg)
	}
	// No Syncthing, no sync port.
	if strings.Contains(string(cfg), "TCPForward") || strings.Contains(out, "tcp://") {
		t.Errorf("a sync port without Syncthing:\n%s\n%s", cfg, out)
	}
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	if v, _ := env.Get("TAILSCALE_HOST"); v != "homelab.tail1.ts.net" {
		t.Errorf("TAILSCALE_HOST = %q", v)
	}
	if v, _ := env.Get("VAULTWARDEN_URL"); v != "https://homelab.tail1.ts.net:8087" {
		t.Errorf("VAULTWARDEN_URL = %q", v)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "up --detach --no-deps vaultwarden") {
		t.Errorf("vaultwarden was not recreated with its address:\n%s", log)
	}
	// A copy first: its database is dumped before it starts on its new address.
	if log := clitest.ReadCalls(t, calls); strings.Index(log, "--volumes-from vaultwarden homelab/sqlite") < 0 || strings.Index(log, "--volumes-from vaultwarden homelab/sqlite") > strings.Index(log, "up --detach --no-deps vaultwarden") {
		t.Errorf("no dump before vaultwarden restarted on its tailnet address:\n%s", log)
	}

	// After an install, an unchanged config says nothing.
	if out, code = homelabCmd(t, root, "", "tailnet", "setup", "--auto"); code != 0 || strings.Contains(out, "On your tailnet") {
		t.Errorf("auto with nothing new (exit %d):\n%s", code, out)
	}
}

// With a domain the apps keep https://<name>.<domain>: setup still serves
// them on the tailnet and records TAILSCALE_HOST, but writes no app's URL
// setting and restarts nothing.
func TestTailnetSetupLeavesAppURLsAloneWithADomain(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "tailscale", Image: "tailscale/tailscale:latest", Running: true, Project: "homelab_network", Service: "tailscale"},
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		{Name: "ntfy", Image: "binwiederhier/ntfy:latest", Running: true, Project: "homelab_security", Service: "ntfy"},
	})
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", "VAULTWARDEN_URL=", "NTFY_URL=")

	out, code := homelabCmd(t, root, "", "tailnet", "setup")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "apps keep their example.com addresses") {
		t.Errorf("want one line saying the apps keep their domain addresses:\n%s", out)
	}
	cfg, err := os.ReadFile(filepath.Join(root, tailnet.ConfigFile))
	if err != nil || !strings.Contains(string(cfg), "8087") {
		t.Errorf("the tailnet should still serve Vaultwarden (%v):\n%s", err, cfg)
	}
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	if v, _ := env.Get("TAILSCALE_HOST"); v != "homelab.tail1.ts.net" {
		t.Errorf("TAILSCALE_HOST = %q", v)
	}
	for _, k := range []string{"VAULTWARDEN_URL", "NTFY_URL"} {
		if v, _ := env.Get(k); v != "" {
			t.Errorf("%s = %q, want it left blank (the domain address)", k, v)
		}
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "up --detach --no-deps") {
		t.Errorf("an app was recreated on a homelab with a domain:\n%s", log)
	}
	// Run by an install (--auto) on a domain homelab: the same, and quiet.
	if out, code = homelabCmd(t, root, "", "tailnet", "setup", "--auto"); code != 0 || strings.Contains(out, "keep their") {
		t.Errorf("auto (exit %d):\n%s", code, out)
	}
	if v, _ := envfile.Load(filepath.Join(root, ".env")); v != nil {
		if u, _ := v.Get("VAULTWARDEN_URL"); u != "" {
			t.Errorf("auto wrote VAULTWARDEN_URL = %q", u)
		}
	}
}

// Syncthing's devices sync with the Mac from anywhere on the tailnet: TCP
// 22000 passes through to its container, and setup lists the address.
func TestTailnetSetupPassesSyncthingsSyncPort(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "tailscale", Image: "tailscale/tailscale:latest", Running: true, Project: "homelab_network", Service: "tailscale"},
		{Name: "syncthing", Image: "lscr.io/linuxserver/syncthing:latest", Running: true, Project: "homelab_cloud", Service: "syncthing"},
	})
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=")
	out, code := homelabCmd(t, root, "", "tailnet", "setup")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "tcp://homelab.tail1.ts.net:22000") || !strings.Contains(out, "https://homelab.tail1.ts.net:8384") {
		t.Errorf("want the sync address and the web page listed:\n%s", out)
	}
	cfg, _ := os.ReadFile(filepath.Join(root, tailnet.ConfigFile))
	if !strings.Contains(string(cfg), `"TCPForward": "syncthing:22000"`) {
		t.Errorf("no sync port in the serve config:\n%s", cfg)
	}
}

func TestTailnetSetupCanKeepAdminAppsOff(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "tailscale", Image: "tailscale/tailscale:latest", Running: true, Project: "homelab_network", Service: "tailscale"},
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		{Name: "duplicati", Image: "lscr.io/linuxserver/duplicati:latest", Running: true, Project: "homelab_system", Service: "duplicati"},
	})
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=", "TAILNET_ADMIN_APPS=false")
	if out, code := homelabCmd(t, root, "", "tailnet", "setup"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	cfg, _ := os.ReadFile(filepath.Join(root, tailnet.ConfigFile))
	if !strings.Contains(string(cfg), "8087") || strings.Contains(string(cfg), "duplicati") {
		t.Errorf("want Vaultwarden served and Duplicati kept off:\n%s", cfg)
	}
}

func TestTailnetSetupWithoutTailscale(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=")
	if out, code := homelabCmd(t, root, "", "tailnet", "setup"); code == 0 || !strings.Contains(out, "homelab install tailscale") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "tailnet", "setup", "--auto"); code != 0 {
		t.Errorf("auto must stay quiet (exit %d):\n%s", code, out)
	}
}

func TestTailnetLoginWithoutAKey(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_network-tailscale-1", Image: "tailscale/tailscale:latest", Running: true, Project: "homelab_network", Service: "tailscale"}})
	t.Setenv("HOMELAB_NO_BROWSER", "1")
	status := filepath.Join(t.TempDir(), "status.json")
	t.Setenv("FAKE_TS_STATUS", status)
	if err := os.WriteFile(status, []byte(`{"BackendState":"NeedsLogin","AuthURL":"https://login.tailscale.com/a/abc123"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	poll := domaincmd.LoginPoll
	domaincmd.LoginPoll = 20 * time.Millisecond
	defer func() { domaincmd.LoginPoll = poll }()
	// Signed in once the login has read the first status, however long
	// the command takes to get there.
	go func() {
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(status + ".read"); err == nil {
				break
			}
		}
		_ = os.WriteFile(status, []byte(`{"BackendState":"Running","Self":{"DNSName":"homelab.tail1.ts.net."}}`), 0o644)
	}()
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=")
	out, code := homelabCmd(t, root, "", "tailnet", "login")
	if code != 0 || !strings.Contains(out, "https://login.tailscale.com/a/abc123") || !strings.Contains(out, "signed in as homelab.tail1.ts.net") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

// Setup installs Tailscale and sets the addresses up in one go: with an
// auth key, Tailscale still waits for its login a moment after it starts,
// with no link, then signs itself in.
func TestTailnetSetupWaitsForTheAuthKeysSignIn(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_network-tailscale-1", Image: "tailscale/tailscale:latest", Running: true, Project: "homelab_network", Service: "tailscale"}})
	t.Setenv("HOMELAB_NO_BROWSER", "1")
	status := filepath.Join(t.TempDir(), "status.json")
	t.Setenv("FAKE_TS_STATUS", status)
	if err := os.WriteFile(status, []byte(`{"BackendState":"NeedsLogin"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	poll := domaincmd.LoginPoll
	domaincmd.LoginPoll = 20 * time.Millisecond
	defer func() { domaincmd.LoginPoll = poll }()
	go func() {
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(status + ".read"); err == nil {
				break
			}
		}
		_ = os.WriteFile(status, []byte(`{"BackendState":"Running","Self":{"DNSName":"homelab.tail1.ts.net."}}`), 0o644)
	}()
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=", "TAILSCALE_AUTHKEY=tskey-auth-abc")
	out, code := homelabCmd(t, root, "", "tailnet", "setup")
	if code != 0 || !strings.Contains(out, "signed in as homelab.tail1.ts.net") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	if v, _ := env.Get("TAILSCALE_HOST"); v != "homelab.tail1.ts.net" {
		t.Errorf("TAILSCALE_HOST = %q", v)
	}
}

func TestTailnetLoginGivesUpWithoutALink(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_network-tailscale-1", Image: "tailscale/tailscale:latest", Running: true, Project: "homelab_network", Service: "tailscale"}})
	t.Setenv("HOMELAB_NO_BROWSER", "1")
	status := filepath.Join(t.TempDir(), "status.json")
	t.Setenv("FAKE_TS_STATUS", status)
	if err := os.WriteFile(status, []byte(`{"BackendState":"NeedsLogin"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	poll, wait := domaincmd.LoginPoll, domaincmd.LinkWait
	domaincmd.LoginPoll, domaincmd.LinkWait = 10*time.Millisecond, 100*time.Millisecond
	defer func() { domaincmd.LoginPoll, domaincmd.LinkWait = poll, wait }()
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=")
	if out, code := homelabCmd(t, root, "", "tailnet", "login"); code == 0 || !strings.Contains(out, "no sign-in link yet") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

// Sign-ups and the phone's ntfy name the household's address: on the
// domain, on the tailnet in Home mode, and none before either is set up.
func TestHouseholdAddress(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	h := &homelab{Homelab: &cli.Homelab{Root: root, Catalog: c}}
	for _, tc := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"HOMELAB_DOMAIN": "example.com"}, "https://passwords.example.com"},
		{map[string]string{"TAILSCALE_HOST": "homelab.tail1.ts.net", "VAULTWARDEN_PORT": "8087"}, "https://homelab.tail1.ts.net:8087"},
		{map[string]string{}, ""},
	} {
		if got := h.JobsCmd().HouseholdAddress("vaultwarden", tc.env); got != tc.want {
			t.Errorf("householdAddress(vaultwarden, %v) = %q, want %q", tc.env, got, tc.want)
		}
	}
}

// N50: Tailscale's sign-in link comes from its container's status, and the
// system's opener would as readily start a program or open a file: only an
// https page with a host is opened.
func TestOnlyAWebPageIsOpenedForTailscale(t *testing.T) {
	for link, want := range map[string]bool{
		"https://login.tailscale.com/a/1a2b3c":   true,
		"https://headscale.example.net/register": true,
		"file:///etc/passwd":                     false,
		"/Applications/Calculator.app":           false,
		"C:\\Windows\\System32\\calc.exe":        false,
		"http://login.tailscale.com/a/1a2b3c":    false,
		"javascript:alert(1)":                    false,
		"https://user:pw@login.tailscale.com/a":  false,
		"https:///nohost":                        false,
		"-a Calculator":                          false,
		"":                                       false,
	} {
		if got := domaincmd.Browsable(link); got != want {
			t.Errorf("browsable(%q) = %v, want %v", link, got, want)
		}
	}
}

// DEV-11: without a domain and without the Tailscale container, the Mac's
// own Tailscale app serves each running app's page (tailscale serve), the
// addresses go in .env as the container's would, with TAILNET_SERVE=host,
// and a port no longer served is taken off, and only that one.
func TestTailnetSetupOnTheMacsOwnTailscale(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=")
	h, herr := tailnet.Host{Self: tailnet.Self{Running: true, State: "Running", Host: "mac.tail1.ts.net", IP: "100.64.0.7", HTTPS: true}}, error(nil)
	fakeHostTailnet(t, &h, &herr)
	var served [][]string
	prev := domaincmd.HostServe
	domaincmd.HostServe = func(_ context.Context, args ...string) error { served = append(served, args); return nil }
	t.Cleanup(func() { domaincmd.HostServe = prev })

	out, code := homelabCmd(t, root, "", "tailnet", "setup")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if len(served) != 1 || strings.Join(served[0], " ") != "serve --bg --https=8087 http://127.0.0.1:8087" {
		t.Errorf("served on the Mac: %v", served)
	}
	if !strings.Contains(out, "https://mac.tail1.ts.net:8087") {
		t.Errorf("vaultwarden's address is missing:\n%s", out)
	}
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	for k, want := range map[string]string{"TAILSCALE_HOST": "mac.tail1.ts.net", "TAILNET_SERVE": "host", "VAULTWARDEN_URL": "https://mac.tail1.ts.net:8087"} {
		if v, _ := env.Get(k); v != want {
			t.Errorf("%s = %q, want %q", k, v, want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, tailnet.ConfigFile)); err == nil {
		t.Error("the container's serve config was written for the Mac's own Tailscale")
	}

	// Unchanged: nothing is served again, and --auto says nothing.
	served = nil
	if out, code = homelabCmd(t, root, "", "tailnet", "setup", "--auto"); code != 0 || served != nil || strings.Contains(out, "On your tailnet") {
		t.Errorf("auto with nothing new (exit %d, served %v):\n%s", code, served, out)
	}

	// Vaultwarden gone: its port comes off, nothing else is touched.
	clitest.FakeDocker(t, nil)
	served = nil
	if out, code = homelabCmd(t, root, "", "tailnet", "setup"); code != 0 || len(served) != 1 || strings.Join(served[0], " ") != "serve --https=8087 off" {
		t.Errorf("a port no longer served (exit %d): %v\n%s", code, served, out)
	}

	// The Mac app signed out: it says so, and --auto stays quiet.
	h.Running, h.State = false, "Stopped"
	if out, code = homelabCmd(t, root, "", "tailnet", "setup"); code == 0 || !strings.Contains(out, "isn't connected") {
		t.Errorf("signed out (exit %d):\n%s", code, out)
	}
	if out, code = homelabCmd(t, root, "", "tailnet", "setup", "--auto"); code != 0 {
		t.Errorf("signed out, --auto (exit %d):\n%s", code, out)
	}
}

// What it serves is written in Tailscale's own folder only: a link there to a
// file elsewhere is replaced, and that file stays as it is.
func TestTailnetSetupStaysInItsFolder(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "theirs")
	planted := func(root, name string) string {
		t.Helper()
		if err := os.WriteFile(outside, []byte("theirs"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := filepath.Join(root, "data", "appdata", "tailscale", name)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, at); err != nil {
			t.Skipf("no links here: %v", err)
		}
		return at
	}
	check := func(what, at string) {
		t.Helper()
		if data, _ := os.ReadFile(outside); string(data) != "theirs" {
			t.Errorf("%s: the file elsewhere now holds %.60q", what, data)
		}
		if fi, err := os.Lstat(at); err != nil || !fi.Mode().IsRegular() {
			t.Errorf("%s: its own file isn't there (%v)", what, err)
		}
	}
	vault := docker.FakeContainer{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"}
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "tailscale", Image: "tailscale/tailscale:latest", Running: true, Project: "homelab_network", Service: "tailscale"}, vault})
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=")
	at := planted(root, "serve.json")
	if out, code := homelabCmd(t, root, "", "tailnet", "setup"); code != 0 {
		t.Errorf("exit %d:\n%s", code, out)
	}
	check("the container's", at)

	clitest.FakeDocker(t, []docker.FakeContainer{vault})
	root, _ = clitest.RepoCopy(t, "HOMELAB_DOMAIN=")
	h, herr := tailnet.Host{Self: tailnet.Self{Running: true, State: "Running", Host: "mac.tail1.ts.net", IP: "100.64.0.7", HTTPS: true}}, error(nil)
	fakeHostTailnet(t, &h, &herr)
	prev := domaincmd.HostServe
	domaincmd.HostServe = func(context.Context, ...string) error { return nil }
	t.Cleanup(func() { domaincmd.HostServe = prev })
	at = planted(root, "serve-host.json")
	if out, code := homelabCmd(t, root, "", "tailnet", "setup"); code != 0 {
		t.Errorf("exit %d:\n%s", code, out)
	}
	check("this machine's", at)
}
