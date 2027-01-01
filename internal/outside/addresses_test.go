package outside

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/health"
)

func TestAddressTyped(t *testing.T) {
	for typed, want := range map[string]string{
		"https://example.com": "http", "http://192.168.1.1:8080/status": "http", "https://[fd00::1]:8443": "http",
		"nas.local:445": "tcp", "192.168.1.5:22": "tcp", "[fd00::1]:22": "tcp",
		"nas.local": "ping", "192.168.1.1": "ping", "fd00::1": "ping", "printer": "ping",
	} {
		if got, err := kind(typed); err != nil || got != want {
			t.Errorf("%s: %q %v, want %s", typed, got, err, want)
		}
	}
	for _, typed := range []string{"", "-c", "--help", "ftp://example.com", "file:///etc/passwd", "https://", "example.com/page", "nas.local:0", "nas.local:99999",
		"nas:port", "a b", "$(id)", "nas;id", "https://-x", "https://me:secret@example.com", "https://example.com/?key=secret", "https://example.com/#secret"} {
		if got, err := kind(typed); err == nil {
			t.Errorf("%q was taken as %s", typed, got)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: its refusal repeats it: %v", typed, err)
		}
	}
}

func TestAddressesKept(t *testing.T) {
	root := t.TempDir()
	if err := AddAddress(root, "  My   router ", " 192.168.1.1 "); err != nil {
		t.Fatal(err)
	}
	if err := AddAddress(root, "Site", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	// The same name takes a new address, and stays one.
	if err := AddAddress(root, "my router", "192.168.1.254"); err != nil {
		t.Fatal(err)
	}
	list, err := Addresses(root)
	if err != nil || len(list) != 2 || list[0] != (Address{Name: "My router", Address: "192.168.1.254"}) {
		t.Fatalf("kept: %+v %v", list, err)
	}
	if fi, err := os.Stat(addressesFile(root)); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Errorf("the record: %v, %v", fi, err)
	}
	for name, address := range map[string]string{"": "192.168.1.1", strings.Repeat("x", 61): "192.168.1.1", "Bad": "ftp://x"} {
		if AddAddress(root, name, address) == nil {
			t.Errorf("took %q at %s", name, address)
		}
	}
	if had, err := RemoveAddress(root, "Site"); err != nil || !had {
		t.Errorf("remove: %v %v", had, err)
	}
	if had, err := RemoveAddress(root, "Site"); err != nil || had {
		t.Errorf("removed twice: %v %v", had, err)
	}
	for i := range maxAddresses {
		if err := AddAddress(root, "n"+strings.Repeat("x", i), "192.168.1.1"); (err != nil) != (i == maxAddresses-1) {
			t.Fatalf("number %d: %v", i+2, err)
		}
	}
	// One that can't be read is left as it is, and a failing check.
	write(t, addressesFile(root), `{"addresses": [`)
	if AddAddress(root, "New", "192.168.1.1") == nil {
		t.Error("wrote over a record it couldn't read")
	}
	if got := CheckAddresses(context.Background(), root, "", time.Now()); len(got) != 1 || got[0].OK() {
		t.Errorf("checks: %+v", got)
	}
}

func TestCheckAddresses(t *testing.T) {
	root := t.TempDir()
	defer func(p func(context.Context, string) string, d time.Duration) { ping, again = p, d }(ping, again)
	again = 0
	pinged := map[string]string{"192.168.1.1": "", "192.168.1.9": "no answer"}
	ping = func(_ context.Context, host string) string { return pinged[host] }

	status, tries := http.StatusOK, 0
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { tries++; w.WriteHeader(status) }))
	defer site.Close()
	own := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer own.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().String()
	for name, address := range map[string]string{"Site": site.URL, "NAS": own.URL, "Port": port, "Router": "192.168.1.1", "Printer": "192.168.1.9"} {
		if err := AddAddress(root, name, address); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	check := func(now time.Time) map[string]health.Result {
		return byName(CheckAddresses(context.Background(), root, "", now))
	}

	got := check(at)
	// The NAS signs its own certificate: at home that is an answer.
	for _, name := range []string{"Site", "NAS", "Port", "Router"} {
		if r := got[CheckName(name)]; !r.OK() || r.Shown != name {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := got[CheckName("Printer")]; r.Err == nil || r.Problem() != "no answer" {
		t.Errorf("Printer: %+v", r)
	}

	_ = l.Close()
	status, tries = http.StatusBadGateway, 0
	got = check(at.Add(time.Hour))
	if p := got[CheckName("Site")].Problem(); p != "it answers with an error (HTTP 502)" || tries != 2 {
		t.Errorf("Site: %q after %d tries", p, tries)
	}
	if p := got[CheckName("Port")].Problem(); p != "nothing answers on its port" {
		t.Errorf("Port: %q", p)
	}

	// Home's rows: since when, and how long it took; the printer's since stays its first.
	rows := map[string]Other{}
	for _, o := range Others(root, nil, nil) {
		rows[o.Name] = o
	}
	if o := rows["Printer"]; o.State != "silent" || !o.Watched || !o.Since.Equal(at) || !o.Checked.Equal(at.Add(time.Hour)) {
		t.Errorf("Printer: %+v", o)
	}
	if o := rows["Site"]; o.State != "silent" || !o.Since.Equal(at.Add(time.Hour)) {
		t.Errorf("Site: %+v", o)
	}
	if o := rows["Router"]; o.State != "running" || o.Ms < 1 || !o.Since.Equal(at) || o.Address != "192.168.1.1" {
		t.Errorf("Router: %+v", o)
	}

	// A new address starts afresh, until it is asked.
	if err := AddAddress(root, "Printer", "192.168.1.1"); err != nil {
		t.Fatal(err)
	}
	for _, o := range Others(root, nil, nil) {
		if o.Name == "Printer" && (o.State != "running" || o.Since != nil) {
			t.Errorf("Printer moved: %+v", o)
		}
	}
	if got := CheckAddresses(context.Background(), root, "printer", at); len(got) != 1 || !got[0].OK() {
		t.Errorf("only the one: %+v", got)
	}
	// Let go of, nothing of it is left.
	if _, err := RemoveAddress(root, "Printer"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "data", "addresses-seen.json")); strings.Contains(string(data), "Printer") {
		t.Errorf("still kept: %s", data)
	}
	// Cut short, it says nothing.
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if got := CheckAddresses(ctx, root, "", at); got != nil {
		t.Errorf("cut short: %+v", got)
	}
}

func TestCertificateAway(t *testing.T) {
	for host, want := range map[string]bool{"nas": true, "nas.local": true, "192.168.1.5": true, "100.100.1.2": true, "127.0.0.1": true, "fd00::1": true,
		"example.com": false, "8.8.8.8": false, "local.example.com": false} {
		if atHome(host) != want {
			t.Errorf("%s at home: %v", host, !want)
		}
	}
}

// A link is only opened: nothing asks it, and it may have what is after ?.
func TestLinks(t *testing.T) {
	root := t.TempDir()
	defer func(p func(context.Context, string) string, d time.Duration) { ping, again = p, d }(ping, again)
	again = 0
	asked := 0
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer site.Close()
	ctx, at := context.Background(), time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	if err := AddAddresses(root, []Address{{Name: "School", Address: "https://example.org/page?id=7#top", Quiet: true, Everyone: true}, {Name: "Site", Address: site.URL}}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []Address{{Name: "a", Address: "192.168.1.1", Quiet: true}, {Name: "b", Address: "nas.local:445", Everyone: true}, {Name: "c", Address: "javascript://x/%0aalert(1)", Quiet: true},
		{Name: "d", Address: "https://me:secret@example.org/", Quiet: true}, {Name: "e", Address: "https://example.org/?key=secret"}, {Name: "f", Address: "file:///etc/passwd", Quiet: true}} {
		if err := AddAddresses(root, []Address{a}); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", a.Address, err)
		}
	}
	if got := CheckAddresses(ctx, root, "", at); len(got) != 1 || got[0].OK() || asked != 2 {
		t.Errorf("checked: %+v, asked %d times", got, asked)
	}
	// Its alerts turned off, what was wrong with it goes too.
	if err := AddAddresses(root, []Address{{Name: "site", Address: site.URL, Quiet: true}}); err != nil {
		t.Fatal(err)
	}
	if got := CheckAddresses(ctx, root, "", at); len(got) != 0 {
		t.Errorf("still checked: %+v", got)
	}
	for _, o := range Others(root, nil, nil) {
		if o.Watched || o.Wrong != "" || o.Since != nil || o.Everyone != (o.Name == "School") {
			t.Errorf("row: %+v", o)
		}
	}
	if data, _ := os.ReadFile(seenFile(root)); strings.Contains(string(data), "Site") {
		t.Errorf("still kept: %s", data)
	}
	// A new address keeps who sees it; one that no longer opens doesn't.
	for address, want := range map[string]int{"https://example.net": 1, "192.168.1.1": 0} {
		if err := AddAddresses(root, []Address{{Name: "School", Address: "https://example.org", Everyone: true}}); err != nil {
			t.Fatal(err)
		}
		if err := AddAddress(root, "school", address); err != nil {
			t.Fatal(err)
		}
		if got, err := Links(root); err != nil || len(got) != want {
			t.Errorf("%s: links %+v %v", address, got, err)
		}
	}
}
