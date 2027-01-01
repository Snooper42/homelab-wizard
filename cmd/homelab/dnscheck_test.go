package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domainend"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// No test asks real DNS: AdGuard Home and public DNS answer unless a test
// says otherwise.
func init() {
	domaincmd.ProbeDNS = func(context.Context, string, time.Duration) error { return nil }
	// Nor a domain's registry.
	domainend.Ask = func(context.Context, string) (time.Time, error) {
		return time.Time{}, errors.New("no registry in the tests")
	}
	// Nor the daily image check.
	appscmd.ImageCheck = func(context.Context) ([]byte, error) { return nil, errors.New("no image check in the tests") }
	// Nor is this machine's own address read: a test that needs one says
	// what it is (fakeLAN).
	domaincmd.LanAddress = func() (string, error) { return "", errors.New("no home network in the tests") }
	// Nor this machine's own Tailscale (a Mac running the tests may have
	// the app): none, unless a test says (fakeHostTailnet).
	domaincmd.HostTailnet = func(context.Context) (tailnet.Host, error) { return tailnet.Host{}, domaincmd.ErrNoHostTailscale }
}

// fakeLAN makes ip this machine's home-network address until the test ends.
func fakeLAN(t *testing.T, ip *string) {
	t.Helper()
	prev := domaincmd.LanAddress
	domaincmd.LanAddress = func() (string, error) { return *ip, nil }
	t.Cleanup(func() { domaincmd.LanAddress = prev })
}

// fakeProbe answers for the addresses in down with an error, and for every
// other address as working, until the test ends.
func fakeProbe(t *testing.T, down ...string) *[]string {
	t.Helper()
	var asked []string
	prev := domaincmd.ProbeDNS
	domaincmd.ProbeDNS = func(_ context.Context, addr string, _ time.Duration) error {
		asked = append(asked, addr)
		for _, d := range down {
			if d == addr {
				return errors.New("i/o timeout")
			}
		}
		return nil
	}
	t.Cleanup(func() { domaincmd.ProbeDNS = prev })
	return &asked
}

func TestAdguardDNSAddr(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{}, "127.0.0.1:53"},
		{map[string]string{"LAN_BIND_IP": "0.0.0.0"}, "127.0.0.1:53"},
		{map[string]string{"LAN_BIND_IP": "10.0.0.30"}, "10.0.0.30:53"},
		{map[string]string{"LAN_BIND_IP": "10.0.0.30", "ADGUARD_DNS_BIND_IP": "10.0.0.20"}, "10.0.0.20:53"},
	} {
		if got := domaincmd.AdguardDNSAddr(c.env); got != c.want {
			t.Errorf("%v: %s, want %s", c.env, got, c.want)
		}
	}
}

func TestCheckDNSTellsAdguardFromTheInternet(t *testing.T) {
	ctx, env := context.Background(), map[string]string{"LAN_BIND_IP": "10.0.0.30"}

	fakeProbe(t)
	if st, err := domaincmd.CheckDNS(ctx, env, true); st != domaincmd.DNSOK || err != nil {
		t.Errorf("answering: %v %v", st, err)
	}

	// Its upstream gone, public DNS fine: AdGuard Home's fault.
	fakeProbe(t, "10.0.0.30:53")
	if st, err := domaincmd.CheckDNS(ctx, env, true); st != domaincmd.DNSAdguardDown || err == nil {
		t.Errorf("AdGuard Home down: %v %v", st, err)
	}
	// One public resolver down is enough to go on.
	fakeProbe(t, "10.0.0.30:53", "1.1.1.1:53")
	if st, _ := domaincmd.CheckDNS(ctx, env, true); st != domaincmd.DNSAdguardDown {
		t.Errorf("one public resolver answering: %v", st)
	}

	// Nothing answers: the internet, and a restart would not help.
	fakeProbe(t, append([]string{"10.0.0.30:53"}, domaincmd.PublicResolvers...)...)
	if st, _ := domaincmd.CheckDNS(ctx, env, true); st != domaincmd.DNSOffline {
		t.Errorf("offline: %v", st)
	}

	// Not asked to compare: public DNS is left alone.
	asked := fakeProbe(t, "10.0.0.30:53")
	if st, _ := domaincmd.CheckDNS(ctx, env, false); st != domaincmd.DNSAdguardDown || len(*asked) != 1 {
		t.Errorf("without public DNS: %v, asked %v", st, *asked)
	}
}

func TestDNSWatchRunsTheWatchdogTwiceWhenAdguardStops(t *testing.T) {
	var w domaincmd.DNSWatch
	steps := func(hs ...domaincmd.DNSHealth) (runs []int) {
		for i, h := range hs {
			if w.Step(h) {
				runs = append(runs, i)
			}
		}
		return runs
	}
	// Never answered since the agent started (not set up, or stopped):
	// left to the watchdog's own round.
	if runs := steps(domaincmd.DNSAdguardDown, domaincmd.DNSAdguardDown, domaincmd.DNSAdguardDown, domaincmd.DNSAdguardDown); len(runs) != 0 {
		t.Fatalf("ran for an AdGuard Home that never answered: %v", runs)
	}
	// Working, then not: the second and fourth failing minute, then quiet.
	runs := steps(domaincmd.DNSOK, domaincmd.DNSAdguardDown, domaincmd.DNSAdguardDown, domaincmd.DNSAdguardDown, domaincmd.DNSAdguardDown, domaincmd.DNSAdguardDown, domaincmd.DNSAdguardDown)
	if want := []int{2, 4}; len(runs) != 2 || runs[0] != want[0] || runs[1] != want[1] {
		t.Fatalf("watchdog runs at %v, want %v", runs, want)
	}
	// Answering again starts over.
	if runs := steps(domaincmd.DNSOK, domaincmd.DNSAdguardDown, domaincmd.DNSAdguardDown); len(runs) != 1 {
		t.Errorf("after it answered again: %v", runs)
	}
	// The internet down: no early runs, and the count it had stays.
	w = domaincmd.DNSWatch{}
	if runs := steps(domaincmd.DNSOK, domaincmd.DNSAdguardDown, domaincmd.DNSOffline, domaincmd.DNSOffline, domaincmd.DNSAdguardDown); len(runs) != 1 || runs[0] != 4 {
		t.Errorf("offline minutes counted: %v", runs)
	}
}

func adguardRunning() []docker.FakeContainer {
	return []docker.FakeContainer{
		{Name: "homelab_network-adguard-home-1", Image: "adguard/adguardhome:latest", Running: true, Health: "healthy", Project: "homelab_network", Service: "adguard-home"},
	}
}

// What happened on Nov 28, 2026: AdGuard Home up, its page fine, its DNS
// gone. The watchdog says so, and restarts it on its second run.
func TestWatchdogRestartsAdguardWhenItsDNSStops(t *testing.T) {
	calls := clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	fakeProbe(t, "127.0.0.1:53")
	restarts := func() int { return strings.Count(clitest.ReadCalls(t, calls), "restart adguard-home") }

	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "adguard-home: not answering DNS") {
		t.Fatalf("the DNS failure not shown:\n%s", out)
	}
	if n := restarts(); n != 0 {
		t.Fatalf("restarted after one failing check (%d)", n)
	}
	out, _ = homelabCmd(t, root, "", "watchdog")
	if n := restarts(); n != 1 || !strings.Contains(out, "restarted AdGuard Home (not answering DNS") {
		t.Fatalf("not restarted on the second failing check (%d):\n%s", n, out)
	}
}

// The internet down: AdGuard Home's check fails and says why, but a restart
// would not help, so there is none.
func TestWatchdogLeavesAdguardWhenTheInternetIsDown(t *testing.T) {
	calls := clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	fakeProbe(t, append([]string{"127.0.0.1:53"}, domaincmd.PublicResolvers...)...)

	homelabCmd(t, root, "", "watchdog")
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "this machine's internet looks down") {
		t.Errorf("why not said:\n%s", out)
	}
	if strings.Contains(clitest.ReadCalls(t, calls), "restart adguard-home") {
		t.Error("restarted AdGuard Home with the internet down")
	}
}

func TestWatchdogPassesAdguardWhenItsDNSAnswers(t *testing.T) {
	clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	asked := fakeProbe(t)
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "✓ adguard-home") || !strings.Contains(out, "✓ "+domaincmd.HomeDNSCheck) {
		t.Errorf("AdGuard Home not passed:\n%s", out)
	}
	// AdGuard Home alone is asked, no public DNS: on this machine, and at
	// the address the household's devices ask (dnsguard.go).
	if strings.Join(*asked, " ") != "127.0.0.1:53 192.168.1.10:53" {
		t.Errorf("asked %v, want AdGuard Home alone, on this machine and at its home address", *asked)
	}
}

// Ad blocking paused from AdGuard Home's page is AdGuard Home's to end: the watchdog says nothing of it and touches
// nothing, as long as names are looked up.
func TestWatchdogLeavesAnAdBlockingPauseAlone(t *testing.T) {
	var changed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			changed = append(changed, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"running":true,"protection_enabled":false,"protection_disabled_duration":1500000}`))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	calls := clitest.FakeDocker(t, adguardRunning())
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "ADGUARD_PASSWORD=x", "ADGUARD_PORT="+u.Port())
	fakeProbe(t)
	lan := "192.168.1.10"
	fakeLAN(t, &lan)
	homelabCmd(t, root, "", "watchdog")
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "✓ adguard-home") || strings.Contains(strings.ToLower(out), "ad blocking") {
		t.Errorf("a pause worried the watchdog:\n%s", out)
	}
	if len(changed) != 0 || strings.Contains(clitest.ReadCalls(t, calls), "restart adguard-home") {
		t.Errorf("a pause was undone: %v", changed)
	}
}
