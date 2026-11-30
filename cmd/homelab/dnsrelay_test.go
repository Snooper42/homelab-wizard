package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func envOf(t *testing.T, root string) map[string]string {
	t.Helper()
	f, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	return f.Map()
}

// homelab adguard relay on: the switch on, AdGuard Home's DNS moved to
// 127.0.0.1 and AdGuard Home started again there; off puts both back.
func TestAdguardRelaySwitchesAndMovesAdguardsDNS(t *testing.T) {
	prev := relayLetGo
	relayLetGo = 0
	t.Cleanup(func() { relayLetGo = prev })
	calls := fakeDocker(t, adguardRunning())
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	lan := "10.0.0.16"
	fakeLAN(t, &lan)

	out, code := homelabCmd(t, root, "", "adguard", "relay", "on")
	if code != 0 || !strings.Contains(out, "answers the house at 10.0.0.16:53") {
		t.Fatalf("on (exit %d):\n%s", code, out)
	}
	if env := envOf(t, root); env[relayKey] != "true" || env["ADGUARD_DNS_BIND_IP"] != "127.0.0.1" {
		t.Fatalf("on: %s=%q ADGUARD_DNS_BIND_IP=%q", relayKey, env[relayKey], env["ADGUARD_DNS_BIND_IP"])
	}
	if !strings.Contains(readCalls(t, calls), "up --detach --no-deps adguard-home") {
		t.Fatalf("AdGuard Home not started again on its new address:\n%s", readCalls(t, calls))
	}
	adguardConf(t, root, adguardYAML)
	fakeProbe(t)
	if out, _ := homelabCmd(t, root, "", "adguard", "check"); !strings.Contains(out, "The DNS relay                        on: this machine answers the house on port 53 and passes it to 127.0.0.1:53") {
		t.Errorf("the check doesn't say the relay is on:\n%s", out)
	}

	if out, code := homelabCmd(t, root, "", "adguard", "relay", "off"); code != 0 || !strings.Contains(out, "the relay is off") {
		t.Fatalf("off (exit %d):\n%s", code, out)
	}
	if env := envOf(t, root); env[relayKey] != "false" || env["ADGUARD_DNS_BIND_IP"] != "" {
		t.Fatalf("off: %s=%q ADGUARD_DNS_BIND_IP=%q", relayKey, env[relayKey], env["ADGUARD_DNS_BIND_IP"])
	}
}

// An address the household chose for AdGuard Home's DNS is never taken
// over: on refuses, and changes nothing.
func TestAdguardRelayLeavesAnAddressTheHouseholdChose(t *testing.T) {
	prev := relayLetGo
	relayLetGo = 0
	t.Cleanup(func() { relayLetGo = prev })
	fakeDocker(t, adguardRunning())
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "ADGUARD_DNS_BIND_IP=192.168.1.5")
	out, code := homelabCmd(t, root, "", "adguard", "relay", "on")
	if code == 0 || !strings.Contains(out, "ADGUARD_DNS_BIND_IP is 192.168.1.5") {
		t.Fatalf("on over a chosen address (exit %d):\n%s", code, out)
	}
	if env := envOf(t, root); env[relayKey] == "true" || env["ADGUARD_DNS_BIND_IP"] != "192.168.1.5" {
		t.Fatalf("changed: %v", env)
	}
	// Off leaves it too: it is the household's, not the relay's.
	homelabCmd(t, root, "", "adguard", "relay", "off")
	if env := envOf(t, root); env["ADGUARD_DNS_BIND_IP"] != "192.168.1.5" {
		t.Fatalf("off took the household's address: %v", env)
	}
}

// The relay runs only when switched on and AdGuard Home's DNS is on
// 127.0.0.1; otherwise it says why and ends cleanly (the agent looks
// again later). On, it answers at the home-network address.
func TestAdguardRelayRunsOnlyWhenItCan(t *testing.T) {
	lan := "127.0.0.1"
	fakeLAN(t, &lan)
	prev := relayPort
	relayPort = 0
	t.Cleanup(func() { relayPort = prev })
	run := func(env ...string) string {
		root, _ := repoCopy(t, env...)
		var out strings.Builder
		h, err := newHomelab(&ui.UI{Out: &out}, root)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		if err := h.adguardRelay(ctx, nil); err != nil {
			t.Fatalf("%v: %v\n%s", env, err, out.String())
		}
		return out.String()
	}
	if out := run(); !strings.Contains(out, "the DNS relay is off") {
		t.Errorf("off by default:\n%s", out)
	}
	if out := run(relayKey + "=true"); !strings.Contains(out, "published on every address") {
		t.Errorf("on, with AdGuard Home on every address:\n%s", out)
	}
	if out := run(relayKey+"=true", "ADGUARD_DNS_BIND_IP=127.0.0.1"); !strings.Contains(out, "relaying DNS at 127.0.0.1:") || !strings.Contains(out, "to AdGuard Home at 127.0.0.1:53") {
		t.Errorf("on:\n%s", out)
	}
	if _, code := homelabCmd(t, t.TempDir(), "", "adguard", "relay", "sideways"); code == 0 {
		t.Error("a word relay doesn't know")
	}
}
