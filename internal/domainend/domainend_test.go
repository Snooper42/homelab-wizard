package domainend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC)

// registry stands in for IANA's list and one registry, both over https; seen is every path asked.
type registry struct {
	*httptest.Server
	seen []string
	// answer is the registry's, for a domain's path.
	answer http.HandlerFunc
	// list is IANA's own list, when not the usual one.
	list string
}

func newRegistry(t *testing.T) *registry {
	t.Helper()
	r := &registry{}
	r.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.seen = append(r.seen, q.URL.RequestURI())
		if q.URL.Path == "/dns.json" {
			list := r.list
			if list == "" {
				list = fmt.Sprintf(`{"services":[[["plain"],["http://rdap.plain/"]],[["com","net"],["http://old.example/","%[1]s/com/v1"]],[["uk"],["%[1]s/uk/"]]]}`, r.URL)
			}
			_, _ = io.WriteString(w, list)
			return
		}
		r.answer(w, q)
	}))
	t.Cleanup(r.Close)
	oldList, oldClient := bootstrap, client
	bootstrap = r.URL + "/dns.json"
	client = func() *http.Client {
		c := oldClient()
		c.Transport = r.Client().Transport
		return c
	}
	t.Cleanup(func() { bootstrap, client = oldList, oldClient })
	return r
}

func ends(name, at string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"objectClassName":"domain","ldhName":%q,"events":[{"eventAction":"registration","eventDate":"1995-08-14T04:00:00Z"},{"eventAction":"expiration","eventDate":%q}]}`, name, at)
	}
}

// The name bought, whatever comes before it; nothing for a name the household didn't buy from a registry.
func TestBought(t *testing.T) {
	for in, want := range map[string]string{
		"example.com":              "example.com",
		"Home.Example.COM.":        "example.com",
		"example.co.uk":            "example.co.uk",
		"apps.home.example.co.uk":  "example.co.uk",
		"bücher.de":                "xn--bcher-kva.de",
		"sam.duckdns.org":          "", // DuckDNS's, given out free
		"box.tail1234.ts.net":      "",
		"home.lan":                 "",
		"homelab.home.arpa":        "",
		"com":                      "",
		"co.uk":                    "",
		"localhost":                "",
		"":                         "",
		"192.168.1.10":             "",
		"example.com/../../secret": "",
	} {
		if got, ok := Bought(in); got != want || ok != (want != "") {
			t.Errorf("%q: %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestAskSendsOnlyTheNameBought(t *testing.T) {
	r := newRegistry(t)
	for _, c := range []struct{ host, name, path string }{
		{"home.example.com", "EXAMPLE.COM", "/com/v1/domain/example.com"},
		{"apps.example.co.uk", "example.co.uk.", "/uk/domain/example.co.uk"},
	} {
		r.seen, r.answer = nil, func(w http.ResponseWriter, q *http.Request) {
			if q.Header.Get("Cookie") != "" || q.Referer() != "" || q.Header.Get("Authorization") != "" {
				t.Errorf("it also sent %v", q.Header)
			}
			ends(c.name, "2028-03-03T04:00:00Z")(w, q)
		}
		end, err := ask(context.Background(), c.host)
		if err != nil || !end.Equal(time.Date(2028, 3, 3, 4, 0, 0, 0, time.UTC)) {
			t.Errorf("%s: %v, %v", c.host, end, err)
		}
		if got := strings.Join(r.seen, " "); got != "/dns.json "+c.path {
			t.Errorf("%s asked %s", c.host, got)
		}
	}
}

// No registry to ask, or only one over plain http: said as such, and no name sent.
func TestAskWithNoRegistry(t *testing.T) {
	r := newRegistry(t)
	r.answer = func(http.ResponseWriter, *http.Request) { t.Error("a registry was asked") }
	for _, host := range []string{"example.org", "example.fr"} {
		if _, err := ask(context.Background(), host); !errors.Is(err, errNoRegistry) {
			t.Errorf("%s: %v", host, err)
		}
	}
	r.list = `{"services":[[["org"],["http://rdap.org.example/"]]]}`
	if _, err := ask(context.Background(), "example.org"); !errors.Is(err, errNoRegistry) {
		t.Errorf("over http: %v", err)
	}
}

func TestAskRefusesADamagedAnswer(t *testing.T) {
	r := newRegistry(t)
	say := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status); _, _ = io.WriteString(w, body) }
	}
	for name, a := range map[string]http.HandlerFunc{
		"half":         say(200, `{"ldhName":"example.com","events":[{"eventAc`),
		"a page":       say(200, `<html>Welcome</html>`),
		"no end":       say(200, `{"ldhName":"example.com","events":[{"eventAction":"registration","eventDate":"1995-08-14T04:00:00Z"}]}`),
		"no date":      say(200, `{"ldhName":"example.com","events":[{"eventAction":"expiration","eventDate":"soon"}]}`),
		"another name": ends("example.net", "2027-02-02T00:00:00Z"),
		"no name":      ends("", "2027-02-02T00:00:00Z"),
		"not found":    say(404, `{"errorCode":404}`),
		"too often":    say(429, ``),
		"endless":      say(200, `{"ldhName":"example.com","x":"`+strings.Repeat("a", maxAnswer)+`","events":[{"eventAction":"expiration","eventDate":"2027-02-02T00:00:00Z"}]}`),
	} {
		r.answer = a
		if end, err := ask(context.Background(), "example.com"); err == nil {
			t.Errorf("%s: took %v", name, end)
		}
	}
	for _, list := range []string{`{"services":[[["com"]]]}`, `{"services":[[["com"],["://"]]]}`, `{`, `[]`} {
		r.list = list
		if _, err := ask(context.Background(), "example.com"); err == nil {
			t.Errorf("list %s: no error", list)
		}
	}
}

// A redirect stays on https, and away from this computer and the home network.
func TestAskRefusesABadRedirect(t *testing.T) {
	r := newRegistry(t)
	for _, to := range []string{"http://registry.example/domain/example.com", "ftp://registry.example/"} {
		r.answer = func(w http.ResponseWriter, q *http.Request) { http.Redirect(w, q, to, http.StatusFound) }
		if _, err := ask(context.Background(), "example.com"); err == nil || !strings.Contains(err.Error(), "https") {
			t.Errorf("to %s: %v", to, err)
		}
	}
	rounds := 0
	r.answer = func(w http.ResponseWriter, q *http.Request) {
		rounds++
		http.Redirect(w, q, r.URL+"/com/v1/domain/again", http.StatusFound)
	}
	if _, err := ask(context.Background(), "example.com"); err == nil || rounds > 4 {
		t.Errorf("round and round: %v after %d", err, rounds)
	}
}

// The client in use itself refuses a home address at the moment of connecting, whatever name led there.
func TestClientRefusesAHomeAddress(t *testing.T) {
	asked := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer srv.Close()
	res, err := client().Get(srv.URL)
	if err == nil {
		res.Body.Close()
	}
	if err == nil || asked || !strings.Contains(err.Error(), "home network") {
		t.Errorf("asked %v: %v", asked, err)
	}
	for _, to := range []string{"https://10.0.0.1/", "https://192.168.1.10:8443/"} {
		if _, err := client().Get(to); err == nil || !strings.Contains(err.Error(), "home network") {
			t.Errorf("%s: %v", to, err)
		}
	}
}

// Keep asks once a week, and keeps what it heard through a restart; an answer that fails leaves it, and waits a day.
func TestKeepAsksOnceAWeek(t *testing.T) {
	root := t.TempDir()
	asked, end, fail := 0, now.AddDate(1, 0, 0), error(nil)
	old := Ask
	Ask = func(context.Context, string) (time.Time, error) { asked++; return end, fail }
	t.Cleanup(func() { Ask = old })
	keep := func(host string, at time.Time, want time.Time, asks int) {
		t.Helper()
		before := asked
		if got := Keep(context.Background(), root, host, at); !got.Equal(want) || asked-before != asks {
			t.Errorf("%s at %v: %v after %d asks, want %v after %d", host, at, got, asked-before, want, asks)
		}
	}
	keep("example.com", now, end, 1)
	keep("example.com", now.Add(15*time.Minute), end, 0)
	keep("example.com", now.Add(week-time.Minute), end, 0)
	first := end
	fail = errors.New("no answer")
	keep("example.com", now.Add(week), first, 1)
	keep("example.com", now.Add(week+23*time.Hour), first, 0)
	fail = nil
	end = now.Add(20 * day)
	keep("example.com", now.Add(week+day), end, 1)
	// Near its end it is asked each day, so a renewal is seen the next day.
	keep("example.com", now.Add(week+2*day-time.Minute), end, 0)
	near := end
	end = now.AddDate(1, 0, 20)
	keep("example.com", now.Add(week+2*day), end, 1)
	if near.Equal(end) {
		t.Fatal("the test renewed nothing")
	}
	// Another domain is another question, and never the first one's date.
	fail = errNoRegistry
	keep("example.org", now.Add(week+2*day), time.Time{}, 1)
	keep("example.org", now.Add(week+4*day), time.Time{}, 0)
	// The clock set back (or a file from the future) doesn't stop the asking for good.
	fail = nil
	keep("example.org", now.AddDate(-1, 0, 0), end, 1)
}

// What can't be kept isn't asked: else every run of the watchdog would ask again.
func TestKeepAsksNothingItCannotKeep(t *testing.T) {
	old := Ask
	Ask = func(context.Context, string) (time.Time, error) { t.Error("asked"); return time.Time{}, nil }
	t.Cleanup(func() { Ask = old })
	// A file where the folder goes.
	root := filepath.Join(t.TempDir(), "homelab")
	if err := os.WriteFile(root, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Keep(context.Background(), root, "example.com", now); !got.IsZero() {
		t.Error(got)
	}
	if got := Keep(context.Background(), t.TempDir(), "sam.duckdns.org", now); !got.IsZero() {
		t.Error(got)
	}
}

func TestKeptIsForItsOwnDomain(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Kept(root, "example.com"); !got.IsZero() {
		t.Errorf("nothing kept: %v", got)
	}
	data, _ := json.Marshal(record{Domain: "example.com", Ends: now})
	if err := os.WriteFile(path(root), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Kept(root, "home.example.com"); !got.Equal(now) {
		t.Errorf("kept: %v", got)
	}
	if got := Kept(root, "example.org"); !got.IsZero() {
		t.Errorf("another domain's: %v", got)
	}
	if err := os.WriteFile(path(root), []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Kept(root, "example.com"); !got.IsZero() {
		t.Errorf("a damaged file: %v", got)
	}
}
