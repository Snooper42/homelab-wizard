package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/dnsguard"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

const adguardYAML = `users:
  - name: admin
    password: $2a$10$notarealhashnotarealhashnotarealhashnotarealhash
dns:
  bind_hosts:
    - 0.0.0.0
  port: 53
  upstream_dns:
    - https://dns10.quad9.net/dns-query
schema_version: 29
`

// adguardConf writes AdGuardHome.yaml where the homelab at root keeps it.
func adguardConf(t *testing.T, root, content string) string {
	t.Helper()
	dir := filepath.Join(root, "data", "appdata", "adguard-home", "conf")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dnsguard.ConfigFile(dir), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// What happened on the owner's Mac (Nov 29, 2026): every device pointed at
// the Mac's address for DNS, and the router gave the Mac another. AdGuard
// Home still answered on the Mac itself, so every check passed. Now the
// watchdog says what changed and how to fix it for good, on Home (the
// watchdog's problems) and in an alert.
func TestWatchdogSaysWhenTheMacsAddressMoved(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	fakeProbe(t)
	lan := "192.168.1.10"
	fakeLAN(t, &lan)

	if out, _ := homelabCmd(t, root, "", "watchdog"); !strings.Contains(out, "✓ "+domaincmd.HomeDNSCheck) {
		t.Fatalf("first look:\n%s", out)
	}
	if rec := dnsguard.Load(dnsguard.Path(root)); rec.LAN != "192.168.1.10" || rec.Network != "192.168.1.0/24" {
		t.Fatalf("the devices' address not recorded: %+v", rec)
	}

	lan = "192.168.1.23"
	homelabCmd(t, root, "", "watchdog")
	out, _ := homelabCmd(t, root, "", "watchdog")
	// "Your Mac's" on a Mac, "Your PC's" on Windows: the rest is every system's.
	want := "network address changed from 192.168.1.10 to 192.168.1.23, so devices using AdGuard (192.168.1.10) lost DNS"
	if !strings.Contains(out, want) {
		t.Fatalf("the move not said:\n%s", out)
	}
	if p := health.LoadState(health.StatePath(root)).Problems[domaincmd.HomeDNSCheck]; !strings.Contains(p, want) || !strings.Contains(p, "reserve 192.168.1.10 for ") {
		t.Fatalf("Home has no words for it: %q", p)
	}
	// The move is not taken by itself: the record keeps the devices' address.
	if rec := dnsguard.Load(dnsguard.Path(root)); rec.LAN != "192.168.1.10" {
		t.Fatalf("moved by itself: %+v", rec)
	}

	// The devices were pointed at the new address: accept says so.
	if out, code := homelabCmd(t, root, "", "adguard", "accept"); code != 0 || !strings.Contains(out, "192.168.1.23") {
		t.Fatalf("accept (exit %d):\n%s", code, out)
	}
	if out, _ := homelabCmd(t, root, "", "watchdog"); !strings.Contains(out, "✓ "+domaincmd.HomeDNSCheck) {
		t.Fatalf("after accept:\n%s", out)
	}
}

// AdGuard Home answers on the Mac, but not at the address the devices ask.
func TestWatchdogSaysWhenAdguardStopsAnsweringAtTheHomeAddress(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	fakeProbe(t)
	homelabCmd(t, root, "", "watchdog")

	fakeProbe(t, "192.168.1.10:53")
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "✓ adguard-home") || !strings.Contains(out, "but not at 192.168.1.10, the address the phones and computers ask") {
		t.Fatalf("not said:\n%s", out)
	}
}

// Nothing recorded, and AdGuard Home not answering at the home address:
// nothing is recorded that the devices could not use.
func TestWatchdogRecordsOnlyAnAddressAdguardAnswers(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	fakeProbe(t, "192.168.1.10:53")
	homelabCmd(t, root, "", "watchdog")
	if rec := dnsguard.Load(dnsguard.Path(root)); rec.LAN != "" {
		t.Fatalf("recorded %+v", rec)
	}
}

// The owner's house, Nov 30: AdGuard Home answered on the Mac, nothing on
// the home network reached it, and no address was ever recorded, so the
// watchdog said nothing while a device pointed at the Mac got no answers.
// Now Home says so, with OrbStack's own switch (the fake engine is OrbStack).
func TestWatchdogSaysWhenTheHouseNeverReachesAdguard(t *testing.T) {
	relayCan(t, true)
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	fakeProbe(t, "192.168.1.10:53")
	out, _ := homelabCmd(t, root, "", "watchdog")
	want := "nothing on your home network reaches it at 192.168.1.10"
	if !strings.Contains(out, want) {
		t.Fatalf("not said:\n%s", out)
	}
	p := health.LoadState(health.StatePath(root)).Problems[domaincmd.HomeDNSCheck]
	for _, w := range []string{want, "Automatic", "homelab install tailnet-dns", "Local Network"} {
		if !strings.Contains(p, w) {
			t.Errorf("Home's words have no %q: %q", w, p)
		}
	}
	// It answers there again: the problem goes, and only now is the address kept.
	fakeProbe(t)
	if out, _ := homelabCmd(t, root, "", "watchdog"); !strings.Contains(out, "✓ "+domaincmd.HomeDNSCheck) {
		t.Fatalf("still a problem once it answers:\n%s", out)
	}
	if rec := dnsguard.Load(dnsguard.Path(root)); rec.LAN != "192.168.1.10" {
		t.Fatalf("not recorded once it answered: %+v", rec)
	}
}

// On a Mac the watchdog's words point to the Mac's own Tailscale, never to
// the relay macOS won't let answer (ISSUE-0029).
func TestWatchdogOnAMacNeverOffersTheRelay(t *testing.T) {
	relayCan(t, false)
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	fakeProbe(t, "192.168.1.10:53")
	homelabCmd(t, root, "", "watchdog")
	p := health.LoadState(health.StatePath(root)).Problems[domaincmd.HomeDNSCheck]
	if !strings.Contains(p, "homelab adguard names tailnet") || strings.Contains(p, "relay") {
		t.Fatalf("Home's words on a Mac: %q", p)
	}
}

// AdGuard Home's DNS published on one address (ADGUARD_DNS_BIND_IP) that is
// no longer this machine's: it can't answer the devices at all.
func TestWatchdogSaysWhenAdguardIsPublishedOnAnAddressThatLeft(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "ADGUARD_DNS_BIND_IP=192.168.1.10")
	lan := "192.168.1.23"
	fakeLAN(t, &lan)
	fakeProbe(t)
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "listens only on 192.168.1.10, but your ") {
		t.Fatalf("not said:\n%s", out)
	}
}

// AdGuard Home's DNS settings change (an update migrated them, or someone on
// its page): a copy from before is kept, and the alert says what changed.
// restore shows the copy before, and with --apply puts it back.
func TestWatchdogKeepsAdguardSettingsAndRestorePutsThemBack(t *testing.T) {
	calls := clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	fakeProbe(t)
	dir := adguardConf(t, root, adguardYAML)

	homelabCmd(t, root, "", "watchdog")
	if n := len(dnsguard.Copies(dir)); n != 1 {
		t.Fatalf("%d copies after the first look", n)
	}
	homelabCmd(t, root, "", "watchdog")
	if n := len(dnsguard.Copies(dir)); n != 1 {
		t.Fatalf("a copy of unchanged settings (%d)", n)
	}
	alerts := func() string {
		list, err := history.AlertsIn(root, 0)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, a := range list {
			b.WriteString(a.Title + "\n" + a.Body + "\n")
		}
		return b.String()
	}
	if strings.Contains(alerts(), "DNS settings changed") {
		t.Fatal("alerted before anything changed")
	}

	changed := strings.Replace(adguardYAML, "https://dns10.quad9.net/dns-query", "127.0.0.1:5335", 1)
	adguardConf(t, root, changed)
	homelabCmd(t, root, "", "watchdog")
	got := alerts()
	if !strings.Contains(got, "AdGuard Home's DNS settings changed") || !strings.Contains(got, "Upstream DNS servers: https://dns10.quad9.net/dns-query → 127.0.0.1:5335") || !strings.Contains(got, "homelab adguard restore") {
		t.Fatalf("the alert:\n%s", got)
	}
	if strings.Contains(got, "notarealhash") {
		t.Fatal("the login hash is in an alert")
	}
	if n := len(dnsguard.Copies(dir)); n != 2 {
		t.Fatalf("%d copies after the change", n)
	}

	out, code := homelabCmd(t, root, "", "adguard", "restore")
	if code != 0 || !strings.Contains(out, "Upstream DNS servers: 127.0.0.1:5335 → https://dns10.quad9.net/dns-query") || !strings.Contains(out, "--apply") {
		t.Fatalf("restore (exit %d):\n%s", code, out)
	}
	if data, _ := os.ReadFile(dnsguard.ConfigFile(dir)); string(data) != changed {
		t.Fatal("restore without --apply changed the file")
	}
	if out, code = homelabCmd(t, root, "", "adguard", "restore", "--apply"); code != 0 {
		t.Fatalf("restore --apply (exit %d):\n%s", code, out)
	}
	if data, _ := os.ReadFile(dnsguard.ConfigFile(dir)); string(data) != adguardYAML {
		t.Fatalf("not put back:\n%s", data)
	}
	c := clitest.ReadCalls(t, calls)
	if stop, start := strings.Index(c, "\nstop homelab_network-adguard-home-1"), strings.LastIndex(c, "\nstart homelab_network-adguard-home-1"); stop < 0 || start < stop {
		t.Fatalf("AdGuard Home not stopped, then started:\n%s", c)
	}
	// Today's settings were kept before being replaced, and the watchdog
	// takes the restored ones as they are: no alert for putting them back.
	before := alerts()
	homelabCmd(t, root, "", "watchdog")
	if alerts() != before {
		t.Fatal("alerted about the restore")
	}
	if out, _ := homelabCmd(t, root, "", "adguard", "restore"); !strings.Contains(out, "127.0.0.1:5335") {
		t.Fatalf("today's settings were not kept before the restore:\n%s", out)
	}
}

// Its settings file turned into a link to a file elsewhere: the watchdog goes
// on checking the DNS, keeps no copy, and what it kept before stays usable.
func TestWatchdogGoesOnWithoutItsSettings(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	fakeProbe(t)
	dir := adguardConf(t, root, adguardYAML)
	homelabCmd(t, root, "", "watchdog")
	conf := dnsguard.ConfigFile(dir)
	outside := filepath.Join(t.TempDir(), "theirs.yaml")
	changed := strings.Replace(adguardYAML, "https://dns10.quad9.net/dns-query", "127.0.0.1:5335", 1)
	if err := os.WriteFile(outside, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(conf); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, conf); err != nil {
		t.Skipf("no links here: %v", err)
	}
	fakeProbe(t, "192.168.1.10:53") // and now it stops answering the house
	homelabCmd(t, root, "", "watchdog")
	if p := health.LoadState(health.StatePath(root)).Problems[domaincmd.HomeDNSCheck]; p == "" {
		t.Error("the DNS isn't checked any more")
	}
	if n := len(dnsguard.Copies(dir)); n != 1 {
		t.Errorf("%d copies, not the one from before", n)
	}

	// Its own file there again, changed: the copy from before goes back.
	if err := os.Remove(conf); err != nil {
		t.Fatal(err)
	}
	adguardConf(t, root, changed)
	if out, code := homelabCmd(t, root, "", "adguard", "restore", "--apply"); code != 0 {
		t.Fatalf("restore (exit %d):\n%s", code, out)
	}
	if data, _ := os.ReadFile(conf); string(data) != adguardYAML {
		t.Errorf("not put back:\n%s", data)
	}
	if data, _ := os.ReadFile(outside); string(data) != changed {
		t.Errorf("the file elsewhere changed:\n%s", data)
	}
}

// The owner's one-minute look: everything that decides whether the devices
// can look names up, changing nothing.
func TestAdguardCheckPrintsWhereTheDevicesFindDNS(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	dir := adguardConf(t, root, adguardYAML)
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	fakeProbe(t)
	homelabCmd(t, root, "", "watchdog")
	lan = "192.168.1.23"
	fakeProbe(t, "192.168.1.23:53")

	before := dnsguard.Load(dnsguard.Path(root))
	copies := len(dnsguard.Copies(dir))
	out, code := homelabCmd(t, root, "", "adguard", "check")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, want := range []string{
		"This machine's home-network address  192.168.1.23",
		"The devices were set up to ask       192.168.1.10",
		"AdGuard Home runs",
		"listens on (bind_hosts)  0.0.0.0, port 53",
		"https://dns10.quad9.net/dns-query",
		"127.0.0.1:53 answers",
		"192.168.1.23:53 doesn't answer",
		"changed from 192.168.1.10 to 192.168.1.23",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "notarealhash") {
		t.Error("the login hash is printed")
	}
	if after := dnsguard.Load(dnsguard.Path(root)); after.LAN != before.LAN || len(dnsguard.Copies(dir)) != copies {
		t.Error("check changed something")
	}
}

// The check ends with what to give the phones and computers: the address
// when the house reaches it, or Automatic until it does.
func TestAdguardCheckSaysWhichAddressToGiveTheDevices(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	adguardConf(t, root, adguardYAML)
	lan := "10.0.0.30"
	fakeLAN(t, &lan)

	fakeProbe(t)
	out, _ := homelabCmd(t, root, "", "adguard", "check")
	if !strings.Contains(out, "Their DNS, or your router's DNS setting: 10.0.0.30") || !strings.Contains(out, "DHCP reservation") {
		t.Errorf("no address to give:\n%s", out)
	}

	fakeProbe(t, "10.0.0.30:53")
	out, _ = homelabCmd(t, root, "", "adguard", "check")
	for _, w := range []string{"No address on your home network answers", "Automatic", "nothing on your home network reaches it at 10.0.0.30", "Local Network"} {
		if !strings.Contains(out, w) {
			t.Errorf("never reached: no %q in:\n%s", w, out)
		}
	}
	if strings.Contains(out, "Their DNS, or your router's DNS setting") {
		t.Errorf("an address given that doesn't answer:\n%s", out)
	}
}

// One upstream carries the house, and it keeps dropping (the owner's log,
// Nov 29): doctor says both, with what to do.
func TestDoctorSaysWhenOneUpstreamCarriesTheHouse(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	adguardConf(t, root, adguardYAML) // its one upstream: Quad9 over HTTPS
	prev := domaincmd.AdguardLogs
	t.Cleanup(func() { domaincmd.AdguardLogs = prev })
	logs := strings.Repeat("[info] dnsproxy: exchange failed upstream=https://dns10.quad9.net:443/dns-query err=\"unexpected EOF\"\n", 6)
	domaincmd.AdguardLogs = func(context.Context, *docker.Client, string) string { return logs }
	out, _ := homelabCmd(t, root, "", "doctor")
	for _, want := range []string{"AdGuard Home asks one upstream DNS server (https://dns10.quad9.net/dns-query)", "couldn't get answers from https://dns10.quad9.net:443/dns-query 6 times in the last hour"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	// Two upstreams, and a quiet log: neither said.
	adguardConf(t, root, strings.Replace(adguardYAML, "    - https://dns10.quad9.net/dns-query\n", "    - tls://1dot1dot1dot1.cloudflare-dns.com\n    - tls://dns.quad9.net\n", 1))
	logs = strings.Repeat("[info] dnsproxy: exchange failed upstream=tls://dns.quad9.net:853 err=\"unexpected EOF\"\n", 2)
	out, _ = homelabCmd(t, root, "", "doctor")
	if strings.Contains(out, "asks one upstream") || strings.Contains(out, "couldn't get answers") || !strings.Contains(out, "AdGuard Home asks 2 upstream DNS servers") {
		t.Errorf("two upstreams, two failures:\n%s", out)
	}
}

// Setup gives AdGuard Home two DNS providers over TLS, asked in parallel,
// when it still has only its wizard's one; upstreams the household chose
// stay as they are.
func TestAdguardSetupGivesItRedundantUpstreamsOnlyInPlaceOfTheDefault(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	for _, c := range []struct {
		name     string
		has      []string
		wantSent bool
	}{
		{"the wizard's own", []string{"https://dns10.quad9.net/dns-query"}, true},
		{"none", nil, true},
		{"the household's own", []string{"https://dns.nextdns.io/abc123"}, false},
	} {
		var sent map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/control/dns_info":
				_ = json.NewEncoder(w).Encode(map[string]any{"upstream_dns": c.has, "bootstrap_dns": []string{"9.9.9.10"}, "upstream_mode": "load_balance"})
			case "/control/dns_config":
				_ = json.NewDecoder(r.Body).Decode(&sent)
			}
		}))
		u, _ := url.Parse(srv.URL)
		root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=", "ADGUARD_PORT="+u.Port(), "ADGUARD_SETUP_PORT=1", "ADGUARD_PASSWORD=pw")
		out, code := homelabCmd(t, root, "", "adguard", "setup")
		srv.Close()
		if code != 0 {
			t.Fatalf("%s: exit %d:\n%s", c.name, code, out)
		}
		if !c.wantSent {
			if sent != nil || !strings.Contains(out, "keeps the upstream DNS servers you set") {
				t.Errorf("%s: changed them (%v):\n%s", c.name, sent, out)
			}
			continue
		}
		if fmt.Sprint(sent["upstream_dns"]) != "[tls://1dot1dot1dot1.cloudflare-dns.com tls://dns.quad9.net]" || sent["upstream_mode"] != "parallel" || fmt.Sprint(sent["bootstrap_dns"]) != "[1.1.1.1 9.9.9.9]" {
			t.Errorf("%s: sent %v", c.name, sent)
		}
	}
}

// The owner's Home (Dec 2), after homelab adguard accept recorded the Mac's
// own Tailscale address: the watchdog, in the background, got no answer from
// the Mac's Tailscale app, saw only the homelab container's address, and said
// "Tailscale gave this Mac a new address, 100.64.0.7 in place of 100.64.0.9…
// change the nameserver 100.64.0.9 to 100.64.0.7": the relayed path the
// devices had just been moved off. The recorded address answering a lookup is
// the devices having DNS; one that doesn't answer is still said.
func TestWatchdogAsksTheRecordedTailscaleAddressBeforeCallingItAMove(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	prevSelf := domaincmd.TailnetSelfIP
	domaincmd.TailnetSelfIP = func(context.Context, *docker.Client, *detect.Report) string { return "100.64.0.7" }
	t.Cleanup(func() { domaincmd.TailnetSelfIP = prevSelf })
	// The Mac's own Tailscale can't be read from here: read as switched off.
	host, herr := tailnet.Host{Self: tailnet.Self{State: "Stopped"}}, error(nil)
	fakeHostTailnet(t, &host, &herr)
	if err := (dnsguard.Record{LAN: lan, Network: "192.168.1.0/24", Tailnet: "100.64.0.9"}).Save(dnsguard.Path(root)); err != nil {
		t.Fatal(err)
	}

	asked := fakeProbe(t)
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "✓ "+domaincmd.HomeDNSCheck) || strings.Contains(out, "new address") {
		t.Fatalf("the Mac's own address answers, and a move was said:\n%s", out)
	}
	if p := health.LoadState(health.StatePath(root)).Problems[domaincmd.HomeDNSCheck]; p != "" {
		t.Fatalf("Home has a problem: %q", p)
	}
	if !strings.Contains(strings.Join(*asked, " "), "100.64.0.9:53") {
		t.Errorf("the recorded address wasn't asked: %v", *asked)
	}
	out, _ = homelabCmd(t, root, "", "adguard", "check")
	if strings.Contains(out, "the homelab's Tailscale container, which reaches them only through a relay") || strings.Contains(out, "new address") {
		t.Errorf("adguard check calls the Mac's own address the container's, or a move:\n%s", out)
	}
	if rec := dnsguard.Load(dnsguard.Path(root)); rec.Tailnet != "100.64.0.9" {
		t.Errorf("the record moved by itself: %+v", rec)
	}

	// The recorded address doesn't answer: the devices have no DNS, said.
	fakeProbe(t, "100.64.0.9:53")
	homelabCmd(t, root, "", "watchdog")
	if p := health.LoadState(health.StatePath(root)).Problems[domaincmd.HomeDNSCheck]; p == "" {
		t.Error("the devices' Tailscale address doesn't answer, and nothing is said")
	}
}

// Settings that can't be put back never leave AdGuard Home stopped: every
// device in the house looks names up through it.
func TestAdguardRestoreThatFailsStartsItAgain(t *testing.T) {
	calls := clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	dir := adguardConf(t, root, adguardYAML)
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	fakeProbe(t)
	homelabCmd(t, root, "", "watchdog")
	adguardConf(t, root, strings.Replace(adguardYAML, "https://dns10.quad9.net/dns-query", "127.0.0.1:5335", 1))

	// Its settings file becomes a folder as it stops, so nothing can take
	// its place: the write fails after the stop.
	conf := dnsguard.ConfigFile(dir)
	t.Setenv("FAKE_ON_STOP_BLOCK", conf)
	seen := filepath.Join(t.TempDir(), "stopped.json")
	t.Setenv("FAKE_ON_STOP", stopped.Path(root)+">"+seen)
	out, code := homelabCmd(t, root, "", "adguard", "restore", "--apply")
	if code == 0 || !strings.Contains(out, "putting back AdGuard Home's settings") {
		t.Fatalf("a failed restore should say so (exit %d):\n%s", code, out)
	}
	c := clitest.ReadCalls(t, calls)
	if stop, start := strings.Index(c, "\nstop homelab_network-adguard-home-1"), strings.LastIndex(c, "\nstart homelab_network-adguard-home-1"); stop < 0 || start < stop {
		t.Fatalf("AdGuard Home was left stopped:\n%s", c)
	}
	// Noted as it stopped: started again even if this machine went down there.
	if r := stopped.Load(seen); r[cli.AdguardID].Why != stopped.ForAJob {
		t.Errorf("not noted as it stopped: %+v", r)
	}
}
