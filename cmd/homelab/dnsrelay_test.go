package main

import (
	"context"
	"net"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/dnsrelay"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// relayCan sets whether the relay can take port 53 on this system (macOS
// can't: dnsrelay.NoPort53), so each test reads the same on every runner.
func relayCan(t *testing.T, can bool) {
	t.Helper()
	prev := dnsrelay.NoPort53
	dnsrelay.NoPort53 = !can
	t.Cleanup(func() { dnsrelay.NoPort53 = prev })
}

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
	relayCan(t, true)
	prev := domaincmd.RelayLetGo
	domaincmd.RelayLetGo = 0
	t.Cleanup(func() { domaincmd.RelayLetGo = prev })
	calls := clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	lan := "10.0.0.16"
	fakeLAN(t, &lan)

	out, code := homelabCmd(t, root, "", "adguard", "relay", "on")
	if code != 0 || !strings.Contains(out, "answers the house at 10.0.0.16:53") {
		t.Fatalf("on (exit %d):\n%s", code, out)
	}
	if env := envOf(t, root); env[domaincmd.RelayKey] != "true" || env["ADGUARD_DNS_BIND_IP"] != "127.0.0.1" {
		t.Fatalf("on: %s=%q ADGUARD_DNS_BIND_IP=%q", domaincmd.RelayKey, env[domaincmd.RelayKey], env["ADGUARD_DNS_BIND_IP"])
	}
	if !strings.Contains(clitest.ReadCalls(t, calls), "up --detach --no-deps adguard-home") {
		t.Fatalf("AdGuard Home not started again on its new address:\n%s", clitest.ReadCalls(t, calls))
	}
	adguardConf(t, root, adguardYAML)
	fakeProbe(t)
	if out, _ := homelabCmd(t, root, "", "adguard", "check"); !strings.Contains(out, "The DNS relay                        on: this machine answers the house on port 53 and passes it to 127.0.0.1:53") {
		t.Errorf("the check doesn't say the relay is on:\n%s", out)
	}

	if out, code := homelabCmd(t, root, "", "adguard", "relay", "off"); code != 0 || !strings.Contains(out, "the relay is off") {
		t.Fatalf("off (exit %d):\n%s", code, out)
	}
	if env := envOf(t, root); env[domaincmd.RelayKey] != "false" || env["ADGUARD_DNS_BIND_IP"] != "" {
		t.Fatalf("off: %s=%q ADGUARD_DNS_BIND_IP=%q", domaincmd.RelayKey, env[domaincmd.RelayKey], env["ADGUARD_DNS_BIND_IP"])
	}
}

// An address the household chose for AdGuard Home's DNS is never taken
// over: on refuses, and changes nothing.
func TestAdguardRelayLeavesAnAddressTheHouseholdChose(t *testing.T) {
	relayCan(t, true)
	prev := domaincmd.RelayLetGo
	domaincmd.RelayLetGo = 0
	t.Cleanup(func() { domaincmd.RelayLetGo = prev })
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "ADGUARD_DNS_BIND_IP=192.168.1.5")
	out, code := homelabCmd(t, root, "", "adguard", "relay", "on")
	if code == 0 || !strings.Contains(out, "ADGUARD_DNS_BIND_IP is 192.168.1.5") {
		t.Fatalf("on over a chosen address (exit %d):\n%s", code, out)
	}
	if env := envOf(t, root); env[domaincmd.RelayKey] == "true" || env["ADGUARD_DNS_BIND_IP"] != "192.168.1.5" {
		t.Fatalf("changed: %v", env)
	}
	// Off leaves it too: it is the household's, not the relay's.
	homelabCmd(t, root, "", "adguard", "relay", "off")
	if env := envOf(t, root); env["ADGUARD_DNS_BIND_IP"] != "192.168.1.5" {
		t.Fatalf("off took the household's address: %v", env)
	}
}

// On a Mac (ISSUE-0029) the relay is never offered: on refuses, changing
// nothing, and points to the Mac's own Tailscale; the check says the same.
func TestAdguardRelayOnAMacPointsToTailscale(t *testing.T) {
	relayCan(t, false)
	calls := clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	out, code := homelabCmd(t, root, "", "adguard", "relay", "on")
	if code == 0 || !strings.Contains(out, "homelab adguard names tailnet") {
		t.Fatalf("on, on a Mac (exit %d):\n%s", code, out)
	}
	if env := envOf(t, root); env[domaincmd.RelayKey] == "true" || env["ADGUARD_DNS_BIND_IP"] != "" {
		t.Fatalf("changed: %s=%q ADGUARD_DNS_BIND_IP=%q", domaincmd.RelayKey, env[domaincmd.RelayKey], env["ADGUARD_DNS_BIND_IP"])
	}
	if strings.Contains(clitest.ReadCalls(t, calls), "up --detach") {
		t.Fatalf("AdGuard Home started again:\n%s", clitest.ReadCalls(t, calls))
	}
	adguardConf(t, root, adguardYAML)
	fakeProbe(t)
	out, _ = homelabCmd(t, root, "", "adguard", "check")
	if !strings.Contains(out, "The DNS relay                        not on a Mac (homelab adguard names tailnet)") || strings.Contains(out, "relay on") {
		t.Errorf("the check offers the relay on a Mac:\n%s", out)
	}
}

// The relay runs only when switched on and AdGuard Home's DNS is on
// 127.0.0.1; otherwise it says why and ends cleanly (the agent looks
// again later). On, it answers at the home-network address.
func TestAdguardRelayRunsOnlyWhenItCan(t *testing.T) {
	lan := "127.0.0.1"
	fakeLAN(t, &lan)
	prev := domaincmd.RelayPort
	domaincmd.RelayPort = 0
	t.Cleanup(func() { domaincmd.RelayPort = prev })
	run := func(env ...string) string {
		root, _ := clitest.RepoCopy(t, env...)
		var out strings.Builder
		h, err := newHomelab(&ui.UI{Out: &out}, root)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		if err := h.domainCmd().AdguardRelay(ctx, nil); err != nil {
			t.Fatalf("%v: %v\n%s", env, err, out.String())
		}
		return out.String()
	}
	if out := run(); !strings.Contains(out, "the DNS relay is off") {
		t.Errorf("off by default:\n%s", out)
	}
	if out := run(domaincmd.RelayKey + "=true"); !strings.Contains(out, "published on every address") {
		t.Errorf("on, with AdGuard Home on every address:\n%s", out)
	}
	if out := run(domaincmd.RelayKey+"=true", "ADGUARD_DNS_BIND_IP=127.0.0.1"); !strings.Contains(out, "relaying DNS at 127.0.0.1:") || !strings.Contains(out, "to AdGuard Home at 127.0.0.1:53") {
		t.Errorf("on:\n%s", out)
	}
	if _, code := homelabCmd(t, t.TempDir(), "", "adguard", "relay", "sideways"); code == 0 {
		t.Error("a word relay doesn't know")
	}
}

// The relay waits while it is off rather than ending, so the switch acts in
// seconds; it keeps where it answers, or why it doesn't, for AdGuard Home's
// page; and a port it can't take is said there and tried again.
func TestAdguardRelayKeepsItsStateForThePage(t *testing.T) {
	lan := "127.0.0.1"
	fakeLAN(t, &lan)
	prevPort, prevTick, prevRetry := domaincmd.RelayPort, domaincmd.RelayTick, domaincmd.RelayRetry
	domaincmd.RelayPort, domaincmd.RelayTick, domaincmd.RelayRetry = 0, 10*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { domaincmd.RelayPort, domaincmd.RelayTick, domaincmd.RelayRetry = prevPort, prevTick, prevRetry })
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	status := func() dnsrelay.Status { return dnsrelay.LoadStatus(dnsrelay.StatusPath(root)) }
	setEnv := func(k, v string) {
		if err := h.SetEnv(k, v); err != nil {
			t.Fatal(err)
		}
	}
	waitFor := func(what string, ok func(dnsrelay.Status) bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if s := status(); ok(s) {
				return
			}
		}
		t.Fatalf("%s: %+v", what, status())
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.domainCmd().AdguardRelay(ctx, nil) }()

	waitFor("off", func(s dnsrelay.Status) bool { return !s.At.IsZero() && s.Listening == "" && s.Problem == "" })
	setEnv(domaincmd.RelayKey, "true")
	waitFor("on, AdGuard still on every address", func(s dnsrelay.Status) bool { return strings.Contains(s.Problem, "every address") })
	setEnv("ADGUARD_DNS_BIND_IP", "127.0.0.1")
	waitFor("answering", func(s dnsrelay.Status) bool { return strings.HasPrefix(s.Listening, "127.0.0.1:") })
	setEnv(domaincmd.RelayKey, "false")
	waitFor("switched off", func(s dnsrelay.Status) bool { return s.Listening == "" && s.Problem == "" })
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("the relay after its context ended: %v", err)
	}

	// A port it can't take: the page says why, and it tries again.
	taken, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	domaincmd.RelayPort = taken.LocalAddr().(*net.UDPAddr).Port
	setEnv(domaincmd.RelayKey, "true")
	ctx, cancel = context.WithCancel(context.Background())
	go func() { done <- h.domainCmd().AdguardRelay(ctx, nil) }()
	waitFor("a taken port", func(s dnsrelay.Status) bool { return strings.Contains(s.Problem, "couldn't take port") })
	cancel()
	<-done
}

// The setup's "check a device": the last device other than this machine the
// relay answered, by its address and when; this machine and loopback are
// not devices of the house's; where it answers keeps it.
func TestRelayNotesTheLastDeviceItAnswered(t *testing.T) {
	lan := "10.0.0.16"
	fakeLAN(t, &lan)
	path := dnsrelay.StatusPath(t.TempDir())
	st := &domaincmd.RelayState{Path: path, Warn: t.Logf}
	st.Tell(dnsrelay.Status{Listening: "10.0.0.16:53"})
	st.Seen(netip.MustParseAddr("127.0.0.1"))
	st.Seen(netip.MustParseAddr("10.0.0.16"))
	if s := dnsrelay.LoadStatus(path); s.LastFrom != "" {
		t.Fatalf("this machine counted as a device: %+v", s)
	}
	st.Seen(netip.MustParseAddr("10.0.0.42"))
	s := dnsrelay.LoadStatus(path)
	if s.LastFrom != "10.0.0.42" || s.LastAt.IsZero() || s.Listening != "10.0.0.16:53" {
		t.Fatalf("a phone: %+v", s)
	}
	// Moving to a new address keeps it; switched off forgets it.
	st.Tell(dnsrelay.Status{Listening: "10.0.0.17:53"})
	if s := dnsrelay.LoadStatus(path); s.LastFrom != "10.0.0.42" {
		t.Fatalf("moved: %+v", s)
	}
	st.Tell(dnsrelay.Status{})
	if s := dnsrelay.LoadStatus(path); s.LastFrom != "" {
		t.Fatalf("off: %+v", s)
	}
}
