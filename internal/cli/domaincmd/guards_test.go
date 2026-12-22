package domaincmd

import (
	"strings"
	"testing"
	"time"
)

// ntfy faces the internet only once writing to it needs a token.
func TestPublishable(t *testing.T) {
	token := map[string]string{"NTFY_PUBLISH_TOKEN": "tk_x"}
	for _, c := range []struct {
		id     string
		public bool
		env    map[string]string
		want   bool
	}{
		{"immich-server", true, nil, true},
		{"immich-server", false, token, false},
		{"ntfy", true, nil, false},
		{"ntfy", true, map[string]string{"NTFY_PUBLISH_TOKEN": ""}, false},
		{"ntfy", true, token, true},
		{"ntfy", false, token, false},
	} {
		if got := Publishable(c.id, c.public, c.env); got != c.want {
			t.Errorf("Publishable(%s, %v, %v) = %v", c.id, c.public, c.env, got)
		}
	}
}

// Domain setup changes nothing without --apply, takes the token from .env
// unless one is given, and knows --ssl=false from no --ssl.
func TestDomainFlags(t *testing.T) {
	env := map[string]string{"CLOUDFLARE_API_TOKEN": "from-env"}
	o, pos, sslSet, err := domainFlags([]string{"example.test"}, env)
	if err != nil || *o.apply || sslSet || o.ssl || o.cfToken != "from-env" || len(pos) != 1 || pos[0] != "example.test" {
		t.Fatalf("plain: %+v %v %v %v", o, pos, sslSet, err)
	}
	o, pos, sslSet, err = domainFlags([]string{"example.test", "--ssl=false", "--apply", "--no-tunnel", "--cloudflare-token", "given"}, env)
	if err != nil || !*o.apply || !sslSet || o.ssl || !o.noTunnel || o.cfToken != "given" || len(pos) != 1 {
		t.Fatalf("with flags: %+v %v %v %v", o, pos, sslSet, err)
	}
	if _, _, _, err = domainFlags([]string{"example.test", "--aply"}, env); err == nil {
		t.Fatal("a mistyped --apply is taken for something")
	}
}

// The alert names what changed and since when; with no date it makes none up.
func TestSettingsChangedWords(t *testing.T) {
	lines := []string{"- upstream: 9.9.9.9", "+ upstream: 1.1.1.1"}
	dated := settingsChangedWords(lines, time.Date(2026, 12, 1, 15, 4, 0, 0, time.Local))
	if !strings.Contains(dated, "on Tue Dec 1, 3:04 PM:\n"+strings.Join(lines, "\n")) || !strings.Contains(dated, "homelab adguard restore --apply") {
		t.Errorf("dated: %s", dated)
	}
	if bare := settingsChangedWords(lines, time.Time{}); !strings.Contains(bare, "not what they were:\n") {
		t.Errorf("no date: %s", bare)
	}
}

func TestWhoseAddress(t *testing.T) {
	for addr, tunnel := range map[string]bool{"104.21.3.4": true, "2606:4700:3030::1": true, "203.0.113.7": false, "104.2.1.1": false} {
		if got := strings.Contains(cloudflareOrNot([]string{addr}), "tunnel"); got != tunnel {
			t.Errorf("%s: through the tunnel %v, want %v", addr, got, tunnel)
		}
	}
}
