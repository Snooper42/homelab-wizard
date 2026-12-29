package dnsguard

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const yamlV107 = `http:
  address: 0.0.0.0:80
users:
  - name: admin
    password: $2a$10$notarealhashnotarealhashnotarealhashnotarealhash
dns:
  bind_hosts:
    - 0.0.0.0
  port: 53
  upstream_dns:
    - https://dns10.quad9.net/dns-query
  bootstrap_dns:
    - 9.9.9.10
    - 149.112.112.10
filtering:
  rewrites:
    - domain: '*.example.com'
      answer: 192.168.1.10
schema_version: 29
`

func TestParseSettingsReadsOnlyTheDNSSection(t *testing.T) {
	s, err := ParseSettings([]byte(yamlV107))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(s.BindHosts, ",") != "0.0.0.0" || s.Port != 53 || len(s.Upstream) != 1 || len(s.Bootstrap) != 2 {
		t.Fatalf("settings: %+v", s)
	}
	// Older AdGuard Homes kept one address, bind_host.
	old, err := ParseSettings([]byte("dns:\n  bind_host: 192.168.1.10\n  port: 53\n  upstream_dns: [1.1.1.1]\n"))
	if err != nil || strings.Join(old.BindHosts, ",") != "192.168.1.10" {
		t.Fatalf("bind_host: %+v %v", old, err)
	}
	// Before its first-run wizard there are no DNS settings: not a change.
	if _, err := ParseSettings([]byte("http:\n  address: 0.0.0.0:3000\n")); err == nil {
		t.Fatal("a file without dns settings read as settings")
	}
	if _, err := ParseSettings([]byte("dns: [unclosed")); err == nil {
		t.Fatal("broken YAML read as settings")
	}
}

func TestChangesSaysWhatTheDevicesWouldNotice(t *testing.T) {
	before, _ := ParseSettings([]byte(yamlV107))
	same := before
	same.Bootstrap = []string{"149.112.112.10", "9.9.9.10"} // the same servers in another order
	if got := Changes(before, same); len(got) != 0 {
		t.Fatalf("an order change is no change: %v", got)
	}
	after := before
	after.BindHosts = []string{"127.0.0.1"}
	after.Port = 5353
	after.Upstream = nil
	got := Changes(before, after)
	want := []string{"Listens on: 0.0.0.0 → 127.0.0.1", "DNS port: 53 → 5353", "Upstream DNS servers: https://dns10.quad9.net/dns-query → none"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("changes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestProblem(t *testing.T) {
	rec := Record{LAN: "192.168.1.10", Network: "192.168.1.0/24", Tailnet: "100.64.0.7"}
	for _, c := range []struct {
		name string
		rec  Record
		now  Look
		want string // a part of the words; "" for no problem
	}{
		{"nothing recorded yet", Record{}, Look{LAN: "192.168.1.23", Answers: true}, ""},
		{"the same address, answering", rec, Look{LAN: "192.168.1.10", Tailnet: "100.64.0.7", Answers: true}, ""},
		{"the router renumbered this Mac", rec, Look{LAN: "192.168.1.23", Answers: true},
			"Your Mac's network address changed from 192.168.1.10 to 192.168.1.23, so devices using AdGuard (192.168.1.10) lost DNS"},
		{"another network: away from home, not drift", rec, Look{LAN: "10.0.0.5", Answers: true}, ""},
		{"Tailscale's address moved", rec, Look{LAN: "192.168.1.10", Tailnet: "100.64.0.9", Answers: true}, "change the nameserver 100.64.0.7 to 100.64.0.9"},
		// The Mac's own Tailscale (Dec 1): its address comes first, and devices still set up with the
		// homelab's container's address have DNS, so that is no move.
		{"the Mac's own Tailscale, devices on the container's", rec, Look{LAN: "192.168.1.10", Tailnet: "100.64.0.9", TailnetAlso: "100.64.0.7", Answers: true}, ""},
		{"the Mac's own Tailscale, devices on it", Record{LAN: "192.168.1.10", Network: "192.168.1.0/24", Tailnet: "100.64.0.9"}, Look{LAN: "192.168.1.10", Tailnet: "100.64.0.9", TailnetAlso: "100.64.0.7", Answers: true}, ""},
		// The container stopped, not a move: the drill on the owner's Mac.
		{"the container the devices use is stopped", rec, Look{LAN: "192.168.1.10", Tailnet: "100.64.0.9", ContainerStopped: true, Answers: true}, "The homelab's Tailscale container is stopped, and the tailnet's DNS was set up with its address, 100.64.0.7"},
		{"the container the devices use is stopped: how to fix it", rec, Look{LAN: "192.168.1.10", Tailnet: "100.64.0.9", ContainerStopped: true, Answers: true}, "change that nameserver to 100.64.0.9"},
		{"neither Tailscale address is the devices'", Record{LAN: "192.168.1.10", Network: "192.168.1.0/24", Tailnet: "100.64.0.3"}, Look{LAN: "192.168.1.10", Tailnet: "100.64.0.9", TailnetAlso: "100.64.0.7", Answers: true}, "change the nameserver 100.64.0.3 to 100.64.0.9"},
		{"answers on the Mac but not at its address", rec, Look{LAN: "192.168.1.10", Answers: false}, "not at 192.168.1.10"},
		{"published on an address that left", rec, Look{LAN: "192.168.1.23", Bound: "192.168.1.10"}, "listens only on 192.168.1.10"},
		{"published on loopback is no drift", Record{}, Look{LAN: "192.168.1.23", Bound: "127.0.0.1", Answers: true}, ""},
		// The owner's house, Nov 30: AdGuard Home answered on the Mac but nothing on the home network reached
		// it, and with no address recorded yet nothing said so.
		{"never reached from the house, nothing recorded", Record{}, Look{LAN: "10.0.0.30", Here: true},
			"nothing on your home network reaches it at 10.0.0.30"},
		{"never reached, but Tailscale devices have their way in", Record{}, Look{LAN: "10.0.0.30", Here: true, Tailnet: "100.64.0.7"}, ""},
		{"down on the Mac too: AdGuard Home's own check says so", Record{}, Look{LAN: "10.0.0.30"}, ""},
	} {
		c.now.Machine = "this Mac"
		got := Problem(c.rec, c.now)
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// A stopped container is not a move: the old words are gone.
	if p := Problem(rec, Look{LAN: "192.168.1.10", Tailnet: "100.64.0.9", ContainerStopped: true, Answers: true, Machine: "this Mac"}); strings.Contains(p, "new address") || !strings.Contains(p, "Your Mac's own Tailscale") && !strings.Contains(p, "your Mac's own Tailscale") {
		t.Errorf("a stopped container read as a move, or without the Mac's own Tailscale: %s", p)
	}
	// The fix for good is in the words, with where this system renews its address.
	mac := Look{LAN: "192.168.1.23", Machine: "this Mac", Renew: "System Settings › Network › Details › TCP/IP › Renew DHCP Lease"}
	if p := Problem(rec, mac); !strings.Contains(p, "reserve 192.168.1.10 for this Mac") || !strings.Contains(p, "(System Settings › Network") || !strings.Contains(p, "100.64.0.7") || !strings.Contains(p, "homelab adguard accept") {
		t.Errorf("no fix in: %s", p)
	}
	// Each system in its own words: a PC's, and a machine's when the word isn't known.
	if p := Problem(rec, Look{LAN: "192.168.1.23", Machine: "this PC"}); !strings.HasPrefix(p, "Your PC's network address changed") || !strings.Contains(p, "for this PC") || !strings.Contains(p, "(or restart it)") || strings.Contains(p, "Mac") {
		t.Errorf("a PC: %s", p)
	}
	if p := Problem(rec, Look{LAN: "192.168.1.23"}); !strings.HasPrefix(p, "Your machine's network address changed") {
		t.Errorf("no word: %s", p)
	}
	if p := Problem(rec, Look{LAN: "192.168.1.23", Bound: "192.168.1.10", Machine: "this PC"}); !strings.Contains(p, "but your PC's network address is now 192.168.1.23") {
		t.Errorf("published on an address that left, a PC: %s", p)
	}
	// Never reached from the house: what to do now, the way round it, and OrbStack's own switch only on OrbStack.
	unreached := Look{LAN: "10.0.0.30", Here: true, Machine: "this Mac"}
	p := Problem(Record{}, unreached)
	for _, w := range []string{"answers on this Mac itself", "Automatic", "homelab install tailnet-dns", "have this Mac answer the house itself: homelab adguard relay on"} {
		if !strings.Contains(p, w) {
			t.Errorf("never reached: no %q in %s", w, p)
		}
	}
	if strings.Contains(p, "OrbStack") {
		t.Errorf("OrbStack named on another engine: %s", p)
	}
	// Where the relay can't take port 53 (macOS), never offered: the Mac's own Tailscale in its place.
	onMac := unreached
	onMac.NoRelay = true
	if p := Problem(Record{}, onMac); strings.Contains(p, "relay") || !strings.Contains(p, "your Mac's own Tailscale: homelab adguard names tailnet") || !strings.Contains(p, "Automatic") {
		t.Errorf("on a Mac: %s", p)
	}
	if d := (Record{}).Devices(onMac); !d.NoRelay {
		t.Errorf("the page isn't told: %+v", d)
	}
	unreached.Engine = "OrbStack"
	if p := Problem(Record{}, unreached); !strings.Contains(p, "Local Network") || !strings.Contains(p, "orb stop") {
		t.Errorf("OrbStack's switch not named: %s", p)
	}
}

// Devices is what AdGuard Home's page shows: the one address to give the
// devices, whether it answers now, and the Tailscale one.
func TestDevicesSaysWhichAddressToGiveTheDevices(t *testing.T) {
	for _, c := range []struct {
		name string
		rec  Record
		now  Look
		want Devices
	}{
		{"the house reaches it", Record{}, Look{LAN: "10.0.0.30", Here: true, Answers: true},
			Devices{LAN: "10.0.0.30", LANAnswers: true, Here: true}},
		{"the house can't", Record{}, Look{LAN: "10.0.0.30", Here: true, Machine: "this Mac"},
			Devices{LAN: "10.0.0.30", Here: true}},
		{"set up with another address", Record{LAN: "10.0.0.9", Network: "10.0.0.0/24"}, Look{LAN: "10.0.0.30", Here: true, Answers: true, Machine: "this Mac"},
			Devices{LAN: "10.0.0.30", LANAnswers: true, Here: true, Recorded: "10.0.0.9"}},
		{"with Tailscale", Record{Tailnet: "100.64.0.7"}, Look{LAN: "10.0.0.30", Here: true, Answers: true, Tailnet: "100.64.0.7"},
			Devices{LAN: "10.0.0.30", LANAnswers: true, Here: true, Tailnet: "100.64.0.7"}},
	} {
		got := c.rec.Devices(c.now)
		want := c.want
		want.Problem = Problem(c.rec, c.now)
		if got != want {
			t.Errorf("%s: %+v, want %+v", c.name, got, want)
		}
	}
	if d := (Record{}).Devices(Look{LAN: "10.0.0.30", Here: true}); d.Problem == "" {
		t.Error("the house can't reach it, and the page wouldn't say so")
	}
	// The engine is told only when it may be the reason.
	if d := (Record{}).Devices(Look{LAN: "10.0.0.30", Here: true, Engine: "OrbStack"}); d.Engine != "OrbStack" {
		t.Errorf("the house can't reach it on OrbStack: %+v", d)
	}
	if d := (Record{}).Devices(Look{LAN: "10.0.0.30", Here: true, Answers: true, Engine: "OrbStack"}); d.Engine != "" {
		t.Errorf("an engine named with nothing wrong: %+v", d)
	}
}

func TestRememberKeepsTheFirstAddressUntilAccepted(t *testing.T) {
	at := time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC)
	// Not answering: nothing to record.
	if _, changed := (Record{}).Remember(Look{LAN: "192.168.1.10"}, at); changed {
		t.Fatal("recorded an address AdGuard Home didn't answer at")
	}
	r, changed := Record{}.Remember(Look{LAN: "192.168.1.10", Tailnet: "100.64.0.7", Answers: true}, at)
	if !changed || r.LAN != "192.168.1.10" || r.Network != "192.168.1.0/24" || r.Tailnet != "100.64.0.7" || !r.Since.Equal(at) {
		t.Fatalf("first: %+v", r)
	}
	// A later address is not taken by itself: the move is said until fixed.
	if again, changed := r.Remember(Look{LAN: "192.168.1.23", Answers: true}, at.Add(time.Hour)); changed || again.LAN != "192.168.1.10" {
		t.Fatalf("moved by itself: %+v", again)
	}
	acc := r.Accept(Look{LAN: "192.168.1.23"}, at.Add(time.Hour))
	if acc.LAN != "192.168.1.23" || acc.Tailnet != "100.64.0.7" || Problem(acc, Look{LAN: "192.168.1.23", Answers: true}) != "" {
		t.Fatalf("accepted: %+v", acc)
	}
}

func TestRecordRoundTrip(t *testing.T) {
	path := Path(t.TempDir())
	if r := Load(path); r.LAN != "" || r.Settings != nil {
		t.Fatalf("none yet: %+v", r)
	}
	s := Settings{BindHosts: []string{"0.0.0.0"}, Port: 53}
	want := Record{LAN: "192.168.1.10", Network: "192.168.1.0/24", Settings: &s}
	if err := want.Save(path); err != nil {
		t.Fatal(err)
	}
	got := Load(path)
	if got.LAN != want.LAN || got.Settings == nil || got.Settings.Port != 53 {
		t.Fatalf("read back: %+v", got)
	}
	// A record from before a field existed still loads.
	if err := os.WriteFile(path, []byte(`{"lan":"192.168.1.10"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := Load(path); r.LAN != "192.168.1.10" || r.Settings != nil {
		t.Fatalf("old record: %+v", r)
	}
}

func writeConf(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ConfigFile(dir), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestKeepRotatesAndBeforeFindsTheOldSettings(t *testing.T) {
	dir := t.TempDir()
	if _, err := Keep(dir, time.Now()); err == nil {
		t.Fatal("kept a copy of a file that isn't there")
	}
	writeConf(t, dir, yamlV107)
	start := time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC)
	first, err := Keep(dir, start)
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(first); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("a copy holds the login hash, so 0600: %v", info.Mode().Perm())
	}
	if got := CopyTime(first); !got.Equal(start) {
		t.Errorf("its time: %v", got)
	}
	// A second copy in the same second is kept beside it, not over it.
	if again, err := Keep(dir, start); err != nil || again == first || len(Copies(dir)) != 2 {
		t.Fatalf("the same second: %q %v %d", again, err, len(Copies(dir)))
	}
	_ = os.Remove(Copies(dir)[0])
	// The settings change (an update, say), and the watchdog keeps more
	// copies than are kept: the newest KeepCopies stay.
	changed := strings.Replace(yamlV107, "https://dns10.quad9.net/dns-query", "127.0.0.1:5335", 1)
	writeConf(t, dir, changed)
	for i := 1; i <= KeepCopies+2; i++ {
		if _, err := Keep(dir, start.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	copies := Copies(dir)
	if len(copies) != KeepCopies || !CopyTime(copies[0]).Equal(start.Add(time.Duration(KeepCopies+2)*time.Hour)) {
		t.Fatalf("%d copies, newest %v", len(copies), CopyTime(copies[0]))
	}
	now, _ := ReadSettings(ConfigFile(dir))
	if from, _ := Before(dir, now); from != "" {
		t.Fatalf("every kept copy has today's settings, yet %s", from)
	}
	// With the change inside the kept copies, Before finds the old ones.
	writeConf(t, dir, yamlV107)
	if _, err := Keep(dir, start.Add(100*time.Hour)); err != nil {
		t.Fatal(err)
	}
	writeConf(t, dir, changed)
	now, _ = ReadSettings(ConfigFile(dir))
	from, old := Before(dir, now)
	if from == "" || old.Upstream[0] != "https://dns10.quad9.net/dns-query" {
		t.Fatalf("before: %q %+v", from, old)
	}
}

func TestKeepBeforeIsApartFromTheRotation(t *testing.T) {
	dir := t.TempDir()
	writeConf(t, dir, yamlV107)
	if err := KeepBefore(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(BeforeHomelab(dir)); err != nil {
		t.Fatal(err)
	}
	if len(Copies(dir)) != 0 {
		t.Fatal("the homelab's own copy counts against the rotation")
	}
	if filepath.Dir(BeforeHomelab(dir)) != CopiesDir(dir) {
		t.Fatal("kept elsewhere")
	}
}

func TestSameNetwork(t *testing.T) {
	if !SameNetwork("192.168.1.0/24", "192.168.1.200") || SameNetwork("192.168.1.0/24", "192.168.2.1") || SameNetwork("", "192.168.1.2") {
		t.Fatal("SameNetwork")
	}
	if networkOf("fe80::1") != "" || networkOf("10.0.0.9") != "10.0.0.0/24" {
		t.Fatal("networkOf")
	}
}

func TestUpstreamsSaidWhenOneServerCarriesTheHouse(t *testing.T) {
	if !SingleUpstream(Settings{Upstream: []string{"https://dns10.quad9.net/dns-query"}}) || !SingleUpstream(Settings{}) {
		t.Fatal("one upstream (or none) is single")
	}
	if !SingleUpstream(Settings{Upstream: []string{"# my old one", "  ", "tls://dns.quad9.net"}}) {
		t.Fatal("a comment and a blank line are not servers")
	}
	if SingleUpstream(Settings{Upstream: []string{"tls://1dot1dot1dot1.cloudflare-dns.com", "tls://dns.quad9.net"}}) {
		t.Fatal("two servers are not single")
	}
	// The owner's AdGuard Home log (Nov 29), with a line that isn't a failure and one that failed otherwise.
	log := strings.Join([]string{
		`2026/11/29 21:04:11.123 [info] dnsproxy: exchange failed upstream=https://dns10.quad9.net:443/dns-query question=";homelab-dns-check-1a2b.example.com. IN A" duration=1.2s err="requesting https://dns10.quad9.net:443/dns-query: unexpected EOF"`,
		`2026/11/29 21:05:02.000 [info] dnsproxy: exchange failed upstream=https://dns10.quad9.net:443/dns-query question=";apple.com. IN A" err="expected status 200, got 502"`,
		`2026/11/29 21:06:00.000 [info] dnsproxy: exchange failed upstream=tls://dns.quad9.net:853 question=";x. IN A" err="i/o timeout"`,
		`2026/11/29 21:07:00.000 [info] served 120 queries`,
		`2026/11/29 21:08:11.123 [info] dnsproxy: exchange failed upstream=https://dns10.quad9.net:443/dns-query err="unexpected EOF"`,
	}, "\n")
	n, server := UpstreamFailures(log)
	if n != 3 || server != "https://dns10.quad9.net:443/dns-query" {
		t.Fatalf("%d failures, last %q", n, server)
	}
	if n, _ := UpstreamFailures(""); n != 0 {
		t.Fatal("no log, no failures")
	}
}

// Where AdGuard Home's DNS is published, and where this machine asks it:
// one address when .env pins it, else every address and 127.0.0.1.
func TestBoundAndHereAddr(t *testing.T) {
	for _, c := range []struct {
		env         map[string]string
		bound, here string
	}{
		{map[string]string{}, "", "127.0.0.1:53"},
		{map[string]string{"LAN_BIND_IP": "0.0.0.0"}, "", "127.0.0.1:53"},
		{map[string]string{"LAN_BIND_IP": "10.0.0.30"}, "10.0.0.30", "10.0.0.30:53"},
		{map[string]string{"LAN_BIND_IP": "10.0.0.30", "ADGUARD_DNS_BIND_IP": "127.0.0.1"}, "127.0.0.1", "127.0.0.1:53"},
		{map[string]string{"ADGUARD_DNS_BIND_IP": "0.0.0.0", "LAN_BIND_IP": "10.0.0.30"}, "", "127.0.0.1:53"},
	} {
		if b, h := Bound(c.env), HereAddr(c.env); b != c.bound || h != c.here {
			t.Errorf("%v: bound %q, here %q; want %q, %q", c.env, b, h, c.bound, c.here)
		}
	}
}

// What it reads and keeps stays in AdGuard Home's own folder: a link in there
// to a file elsewhere is not read, copied, or cleared away.
func TestCopiesStayInTheirFolder(t *testing.T) {
	outside := t.TempDir()
	theirs := filepath.Join(outside, "theirs.yaml")
	if err := os.WriteFile(theirs, []byte(yamlV107), 0o600); err != nil {
		t.Fatal(err)
	}
	link := func(to, at string) {
		t.Helper()
		if err := os.Symlink(to, at); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	dir := t.TempDir()
	link(theirs, ConfigFile(dir))
	if _, err := ReadSettings(ConfigFile(dir)); err == nil {
		t.Error("read the settings of a file elsewhere")
	}
	if _, err := Keep(dir, time.Now()); err == nil {
		t.Error("kept a copy of a file elsewhere")
	}
	if err := KeepBefore(dir); err == nil {
		t.Error("kept a file elsewhere from before")
	}
	if kept, _ := filepath.Glob(filepath.Join(CopiesDir(dir), "*")); len(kept) != 0 {
		t.Errorf("kept %v", kept)
	}

	// The copies' folder is a link to one elsewhere, full of files of that name.
	dir = t.TempDir()
	writeConf(t, dir, yamlV107)
	var names []string
	for i := range KeepCopies + 2 {
		n := filepath.Join(outside, "AdGuardHome-"+time.Date(2020, 1, 1, i, 0, 0, 0, time.UTC).Format(copyStamp)+".yaml")
		if err := os.WriteFile(n, []byte("theirs"), 0o600); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	link(outside, CopiesDir(dir))
	if _, err := Keep(dir, time.Now()); err == nil {
		t.Error("kept a copy elsewhere")
	}
	if err := KeepBefore(dir); err == nil {
		t.Error("kept the one from before elsewhere")
	}
	for _, n := range names {
		if data, _ := os.ReadFile(n); string(data) != "theirs" {
			t.Errorf("%s is gone or changed", filepath.Base(n))
		}
	}
	if all, _ := os.ReadDir(outside); len(all) != len(names)+1 {
		t.Errorf("%d files elsewhere, not %d", len(all), len(names)+1)
	}

	// One copy is a link elsewhere: not what a restore puts back.
	dir = t.TempDir()
	writeConf(t, dir, strings.Replace(yamlV107, "https://dns10.quad9.net/dns-query", "127.0.0.1:5335", 1))
	if err := os.Mkdir(CopiesDir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	link(theirs, filepath.Join(CopiesDir(dir), "AdGuardHome-2026-11-01T03-00-00.yaml"))
	now, err := ReadSettings(ConfigFile(dir))
	if err != nil {
		t.Fatal(err)
	}
	if from, _ := Before(dir, now); from != "" {
		t.Errorf("a restore would put back %s", from)
	}
}
