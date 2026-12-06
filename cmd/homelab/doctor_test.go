package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExampleValue(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env.example"), []byte("# Jellyfin\nJELLYFIN_DATA_DIR=~/.local/share/jellyfin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := exampleValue(root, "JELLYFIN_DATA_DIR"); got != "~/.local/share/jellyfin" {
		t.Errorf("JELLYFIN_DATA_DIR = %q", got)
	}
	if got := exampleValue(root, "MISSING"); got != "" {
		t.Errorf("MISSING = %q", got)
	}
	if got := exampleValue(t.TempDir(), "JELLYFIN_DATA_DIR"); got != "" {
		t.Errorf("without .env.example: %q", got)
	}
}

func TestLoginNameWithoutUSER(t *testing.T) {
	t.Setenv("USER", "")
	if loginName() == "" {
		t.Error("loginName is empty when USER is unset")
	}
	t.Setenv("USER", "sam")
	if got := loginName(); got != "sam" {
		t.Errorf("loginName = %q", got)
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]float64{"512KiB": 512 << 10, "1.5GiB": 1.5 * (1 << 30), "300MB": 300e6, " 20MiB ": 20 << 20, "0B": 0, "junk": 0} {
		if got := parseSize(in); got != want {
			t.Errorf("parseSize(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestTailscaleVerdict(t *testing.T) {
	cases := []struct {
		status, routes string
		names          bool
		v              tsVerdict
		want           string
	}{
		{`{"BackendState":"NeedsLogin","Self":{}}`, "192.168.1.0/24", false, tsBad, "needslogin, not connected"},
		{`{"BackendState":"Running","Self":{}}`, "192.168.1.0/24", false, tsBad, "route 192.168.1.0/24 is not approved"},
		{`{"BackendState":"Running","Self":{"PrimaryRoutes":["10.10.0.0/24"]}}`, "10.10.0.0/24,192.168.1.0/24", false, tsBad, "route 192.168.1.0/24 is not approved"},
		{`{"BackendState":"Running","Self":{"PrimaryRoutes":["192.168.1.0/24"]}}`, "192.168.1.0/24", false, tsGood, "192.168.1.0/24 is approved"},
		{`not json`, "", false, tsBad, "could not be read"},
		// TAILSCALE_ROUTES empty in .env: the container offers no route
		// (compose/network.yaml), so there is nothing to approve.
		{`{"BackendState":"Running","Self":{}}`, "", false, tsGood, "offers no home-network route"},
		{`{"BackendState":"Running","Self":{}}`, " , ", true, tsGood, "offers no home-network route"},
		// Logged out is still a warning with no route.
		{`{"BackendState":"Stopped","Self":{}}`, "", true, tsBad, "stopped, not connected"},
		// The apps' names on this Mac's own Tailscale: the unapproved route
		// isn't needed, so a note with the way to stop offering it.
		{`{"BackendState":"Running","Self":{}}`, "192.168.1.0/24", true, tsNote, "isn't needed: the apps' names go through this machine's own Tailscale. To stop offering it, set TAILSCALE_ROUTES= (empty)"},
		// An approved route with the names on the tailnet stays fine.
		{`{"BackendState":"Running","Self":{"PrimaryRoutes":["192.168.1.0/24"]}}`, "192.168.1.0/24", true, tsGood, "is approved"},
	}
	for _, c := range cases {
		v, msg := tailscaleVerdict([]byte(c.status), c.routes, c.names)
		if v != c.v || !strings.Contains(msg, c.want) {
			t.Errorf("tailscaleVerdict(%s, %q, %v) = %v, %q; want %v, …%s…", c.status, c.routes, c.names, v, msg, c.v, c.want)
		}
		if c.v == tsNote && strings.Contains(msg, "admin console") {
			t.Errorf("a route that isn't needed should not send the owner to approve it: %q", msg)
		}
	}
}
