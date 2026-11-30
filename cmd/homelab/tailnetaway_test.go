package main

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

// COMPANION_TAILNET_AWAY: yes or true, in any case and with spaces, lets tailnet devices in away from home; anything
// else keeps the web page at home.
func TestTailnetAway(t *testing.T) {
	for v, want := range map[string]bool{
		"yes": true, "true": true, " YES ": true, "True": true,
		"": false, "no": false, "false": false, "1": false, "tailnet": false,
	} {
		if got := tailnetAway(map[string]string{"COMPANION_TAILNET_AWAY": v}); got != want {
			t.Errorf("COMPANION_TAILNET_AWAY=%q: %v, want %v", v, got, want)
		}
	}
	if tailnetAway(map[string]string{}) {
		t.Error("unset: lets the tailnet in away from home")
	}
}

// With COMPANION_TAILNET_AWAY=yes, every tailnet device is let in without asking Tailscale; without it, a device
// Tailscale can't vouch for (here, no Tailscale to ask) is still turned away. The setting is read on each request, so
// changing .env takes effect without restarting the companion.
func TestAtHomeTailnetAway(t *testing.T) {
	root := t.TempDir()
	env := filepath.Join(root, ".env")
	h := &homelab{root: root, envFile: env}
	away := netip.MustParseAddr("100.64.0.8")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(env, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write("COMPANION_TAILNET_AWAY=\n")
	atHome := h.atHome(context.Background())
	if atHome(away) {
		t.Fatal("empty: a device Tailscale can't vouch for got in")
	}

	write("COMPANION_TAILNET_AWAY=yes\n")
	if !atHome(away) {
		t.Error("yes: a tailnet device away from home was turned away")
	}
	if !atHome(netip.MustParseAddr("fd7a:115c:a1e0::8")) {
		t.Error("yes: a tailnet device away from home, IPv6, was turned away")
	}

	write("COMPANION_TAILNET_AWAY=no\n")
	if atHome(away) {
		t.Error("no: still let in after the setting was turned off")
	}
}

// A paired phone can't turn it on: it would let every away device in.
func TestTailnetAwayIsComputerOnly(t *testing.T) {
	if !phoneConnects["COMPANION_TAILNET_AWAY"] {
		t.Error("COMPANION_TAILNET_AWAY is not in phoneConnects: a paired phone could change it")
	}
}
