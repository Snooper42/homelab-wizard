package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/hashicorp/mdns"
)

// mirrorHost is a host's companion (homelab serve's handler) with a few methods, reached as from another computer:
// over the home Wi-Fi (plain http from a home address) or encrypted (as Tailscale's https is).
type testHost struct {
	srv   *httptest.Server
	store *companion.Store
	calls atomic.Int32
	mu    sync.Mutex
	evs   []string
}

func newTestHost(t *testing.T, wifi bool) *testHost {
	t.Helper()
	h := &testHost{store: companion.NewStore(filepath.Join(t.TempDir(), "phones.json"))}
	methods := map[string]companion.Method{
		"Status": {Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			return map[string]any{"apps": []string{"vikunja"}}, []string{"read 1 app"}, nil
		}},
		"Finances": {Finances: companion.FinancesView, Call: func(context.Context, []json.RawMessage) (any, []string, error) { return "money", nil, nil }},
		"StatusBoard": {Stream: func(_ context.Context, _ []json.RawMessage, result func(any, error), event func(string, any)) {
			event("status:card", map[string]string{"name": "watchdog"})
			result("board", nil)
			event("status:card", map[string]string{"name": "storage"})
		}},
	}
	s := &companion.Server{Store: h.store, Methods: methods, Version: "1.2.3", Name: "Mac mini"}
	handler := s.Handler()
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/call/") {
			h.calls.Add(1)
		}
		if wifi {
			r.RemoteAddr = net.JoinHostPort("192.168.1.20", "52000") // another computer on the home Wi-Fi
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(h.srv.Close)
	return h
}

// mirrorApp is an App mirroring nothing yet, its pairing kept in a temp folder and its events kept.
func mirrorTestApp(t *testing.T) (*App, func(string) []any) {
	t.Helper()
	dir := t.TempDir()
	prevFile, prevEmit, prevReload := mirrorFile, emitEvent, reloadWindow
	mirrorFile = func() string { return filepath.Join(dir, "Homelab Wizard", "mirror.json") }
	var mu sync.Mutex
	events := map[string][]any{}
	emitEvent = func(_ context.Context, name string, data ...interface{}) {
		mu.Lock()
		defer mu.Unlock()
		var v any
		if len(data) > 0 {
			v = data[0]
		}
		events[name] = append(events[name], v)
	}
	reloadWindow = func(context.Context) {}
	hostMirror.set(nil)
	// The host's stream may still send a line after the test (followHost stops with ctx): never to Wails' own, which
	// needs a window.
	ctx, cancel := context.WithCancel(context.Background())
	// Before the host closes (it's made first, so closed after): the mirror stops reading it, then the next test may
	// set its own stand-ins.
	t.Cleanup(func() {
		cancel()
		hostMirror.running.Wait()
		mirrorFile, emitEvent, reloadWindow = prevFile, prevEmit, prevReload
		hostMirror.set(nil)
	})
	return &App{ctx: ctx}, func(name string) []any { mu.Lock(); defer mu.Unlock(); return append([]any(nil), events[name]...) }
}

func pairTestMirror(t *testing.T, a *App, h *testHost, canChange bool, finances string) {
	t.Helper()
	code, err := h.store.NewPairing("Study PC", canChange, finances)
	if err != nil {
		t.Fatal(err)
	}
	info, err := a.MirrorPair(h.srv.URL, strings.ToLower(code), "wifi")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Connected || info.Host != "Mac mini" {
		t.Fatalf("after pairing: %+v", info)
	}
}

// Paired with the Mac's code, every call goes to the Mac: its result, the lines it printed as cli:log here, and an
// answer in lines (Status' cards) as this window's own events. The pairing is kept readable by this account alone.
func TestTheMirrorCallsTheMac(t *testing.T) {
	h := newTestHost(t, false)
	a, events := mirrorTestApp(t)
	pairTestMirror(t, a, h, true, companion.FinancesView)

	st, err := os.Stat(mirrorFile())
	if err != nil {
		t.Fatal(err)
	}
	// Windows keeps no mode bits (Go reports 0666 for every file): there the folder is the account's own AppData.
	if goruntime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("the pairing is kept %v, want 0600: it holds the key to the Mac", st.Mode().Perm())
	}
	if c := loadMirror(); c == nil || c.Host != "Mac mini" || c.Token == "" || c.URL != h.srv.URL {
		t.Errorf("kept %+v", c)
	}

	got, err := a.MirrorCall("Status", nil)
	if err != nil || !strings.Contains(string(got), "vikunja") {
		t.Fatalf("Status from the Mac: %s, %v", got, err)
	}
	if lines := events("cli:log"); len(lines) != 1 || lines[0] != "read 1 app" {
		t.Errorf("the Mac's lines here: %v", lines)
	}
	board, err := a.MirrorCall("StatusBoard", []json.RawMessage{json.RawMessage(`1`)})
	if err != nil || string(board) != `"board"` {
		t.Fatalf("StatusBoard: %s, %v", board, err)
	}
	if got, err := a.MirrorCall("Finances", nil); err != nil || string(got) != `"money"` {
		t.Errorf("Finances over an encrypted link: %s, %v", got, err)
	}
	// The card after the result still comes.
	for i := 0; i < 100 && len(events("status:card")) < 2; i++ {
		waitABit()
	}
	if n := len(events("status:card")); n != 2 {
		t.Errorf("Status' cards here: %d, want 2", n)
	}
	if info := a.MirrorState(); !info.Reachable {
		t.Errorf("the Mac answered, but the foot would say otherwise: %+v", info)
	}
}

// What only someone at the Mac may do never leaves this computer (rule 6 for taking it off or moving it); what this
// computer does itself is never asked of the Mac.
func TestTheMirrorNeverAsksTheMacForWhatIsItsOwn(t *testing.T) {
	h := newTestHost(t, false)
	a, _ := mirrorTestApp(t)
	pairTestMirror(t, a, h, true, "")
	before := h.calls.Load()
	for _, m := range []string{"Uninstall", "Move", "MoveLeft", "MissingFolder", "RestoreBackup", "RestoreFolder", "ChooseFolder", "TidyReveal", "FreeUpSpace", "StopFreeUpSpace", "EmptyRecycleBin"} {
		_, err := a.MirrorCall(m, nil)
		if err == nil || err.Error() != "[HostOnly] "+companion.HostOnly(hostMirror.get().OS) {
			t.Errorf("%s from the mirror: %v", m, err)
		}
	}
	// Library's jobs that remove media or change many files, and every Undo, stay here too.
	for _, job := range companion.OnlyOnHostJobs {
		kind, action, _ := strings.Cut(job, " ")
		args := []json.RawMessage{json.RawMessage(`"` + kind + `"`), json.RawMessage(`"` + action + `"`), json.RawMessage(`["--apply"]`), json.RawMessage(`true`)}
		if _, err := a.MirrorCall("TidyRun", args); err == nil || err.Error() != "[HostOnly] "+companion.HostOnly(hostMirror.get().OS) {
			t.Errorf("TidyRun %s from the mirror: %v", job, err)
		}
	}
	if _, err := a.MirrorCall("Appearance", nil); err == nil {
		t.Error("the look is this computer's own: MirrorCall should not send it")
	}
	if n := h.calls.Load() - before; n != 0 {
		t.Errorf("%d calls reached the Mac", n)
	}
}

// Over the home Wi-Fi (plain http) the Mac sends no Finances and takes no change, as for a phone: the mirror says
// the Mac's own reason.
func TestFinancesAreRefusedOverTheWiFi(t *testing.T) {
	h := newTestHost(t, true)
	a, _ := mirrorTestApp(t)
	pairTestMirror(t, a, h, true, companion.FinancesView)
	if _, err := a.MirrorCall("Status", nil); err != nil {
		t.Fatalf("looking over the Wi-Fi: %v", err)
	}
	_, err := a.MirrorCall("Finances", nil)
	if err == nil || !strings.Contains(err.Error(), "Finances") || !strings.Contains(err.Error(), "https") {
		t.Errorf("Finances over plain http: %v", err)
	}
}

// Removed on the Mac (Settings › Phones › Remove): the next call forgets the pairing here, and the window opens on
// this computer again to pair anew.
func TestAMirrorRemovedOnTheMacForgetsItsPairing(t *testing.T) {
	h := newTestHost(t, false)
	a, _ := mirrorTestApp(t)
	pairTestMirror(t, a, h, false, "")
	for _, p := range h.store.Phones() {
		if _, err := h.store.Remove(p.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.MirrorCall("Status", nil); err == nil || !strings.Contains(err.Error(), "pair it again") {
		t.Errorf("after removal: %v", err)
	}
	if _, err := os.Stat(mirrorFile()); !os.IsNotExist(err) {
		t.Errorf("the pairing is still kept: %v", err)
	}
	if hostMirror.get() != nil {
		t.Error("still mirroring")
	}
}

// The stream of the Mac's changes may find the removal before any call does: a call after it says the same, and
// forgetting the Mac here says only that none is paired.
func TestARemovalTheStreamFindsSaysToPairAgain(t *testing.T) {
	h := newTestHost(t, false)
	a, _ := mirrorTestApp(t)
	pairTestMirror(t, a, h, false, "")
	c := hostMirror.get()
	for _, p := range h.store.Phones() {
		if _, err := h.store.Remove(p.ID); err != nil {
			t.Fatal(err)
		}
	}
	a.followOnce(c)
	if _, err := a.MirrorCall("Status", nil); err == nil || !strings.Contains(err.Error(), "Mac mini no longer knows this computer: pair it again") {
		t.Errorf("after the stream found it: %v", err)
	}
	if err := a.MirrorForget(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.MirrorCall("Status", nil); err == nil || !strings.Contains(err.Error(), "mirrors no homelab") {
		t.Errorf("after forgetting it here: %v", err)
	}
}

// The computer asleep or away: the stream finds it out, and the pairing stays.
func TestAMacTheStreamCantReachIsAwayAndStaysPaired(t *testing.T) {
	h := newTestHost(t, false)
	a, _ := mirrorTestApp(t)
	pairTestMirror(t, a, h, false, "")
	if _, err := a.MirrorCall("Status", nil); err != nil || !a.MirrorState().Reachable {
		t.Fatalf("while it is there: %v, %+v", err, a.MirrorState())
	}
	h.srv.Close()
	a.followOnce(hostMirror.get())
	if s := a.MirrorState(); s.Reachable || !s.Connected {
		t.Errorf("away: %+v", s)
	}
}

// A wrong code says the Mac's reason and keeps nothing.
func TestAWrongCodeKeepsNothing(t *testing.T) {
	h := newTestHost(t, false)
	a, _ := mirrorTestApp(t)
	if _, err := a.MirrorPair(h.srv.URL, "ZZZZ2222", "wifi"); err == nil {
		t.Fatal("a wrong code paired")
	}
	if _, err := os.Stat(mirrorFile()); !os.IsNotExist(err) {
		t.Errorf("kept a pairing after a wrong code: %v", err)
	}
	if _, err := a.MirrorPair("file:///etc/passwd", "ABCD2345", "wifi"); err == nil {
		t.Error("paired with something that is not a homelab's address")
	}
}

// The mirror's page: marked with the Mac's name and system, escaped, before any script runs.
func TestMirrorPageMarksTheHost(t *testing.T) {
	a, _ := mirrorTestApp(t)
	_ = a
	hostMirror.set(&mirrorConf{URL: "https://x", Token: "t", Host: `Mac "mini" <1>`, OS: "darwin"})
	h := mirrorPage(func() ([]byte, error) { return []byte(`<html lang="en"><body></body></html>`), nil })(http.NotFoundHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Body.String(); !strings.Contains(got, `class="mirror" data-host="Mac &#34;mini&#34; &lt;1&gt;" data-host-os="darwin"`) {
		t.Errorf("the page: %s", got)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/app.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("another file was changed: %d", rec.Code)
	}
}

// A PC's homelab, mirrored here: what only someone at it may do says the PC, never the Mac.
func TestMirrorOfAPCSaysThePC(t *testing.T) {
	a, _ := mirrorTestApp(t)
	hostMirror.set(&mirrorConf{URL: "https://x", Token: "t", Host: "Study", OS: "windows"})
	if _, err := a.MirrorCall("Uninstall", nil); err == nil || err.Error() != "[HostOnly] Only on the PC" {
		t.Errorf("Uninstall: %v", err)
	}
}

// Bonjour's answer: the Mac's name as its owner wrote it, its home address, and the https address its TXT names
// (only an https one is taken).
func TestBonjourEntry(t *testing.T) {
	e := &mdns.ServiceEntry{Name: `Mac\ mini._homelab-wizard._tcp.local.`, AddrV4: net.ParseIP("192.168.1.10"), Port: 8099,
		InfoFields: []string{"v=0.52.0", "secure=https://homelab.example.com"}}
	name, base, secure := bonjourEntry(e)
	if name != "Mac mini" || base != "http://192.168.1.10:8099" || secure != "https://homelab.example.com" {
		t.Errorf("got %q %q %q", name, base, secure)
	}
	e.InfoFields = []string{"secure=javascript:alert(1)"}
	if _, _, secure := bonjourEntry(e); secure != "" {
		t.Errorf("took %q as the https address", secure)
	}
}

// The tailnet's devices online now, from this computer's own Tailscale, by their full names.
func TestOnlinePeers(t *testing.T) {
	status := []byte(`{"Self":{"DNSName":"study.tail0000.ts.net."},"Peer":{"a":{"DNSName":"homelab.tail0000.ts.net.","Online":true},"b":{"DNSName":"old.tail0000.ts.net.","Online":false},"c":{"DNSName":"friend.other.ts.net.","Online":true,"ShareeNode":true}}}`)
	if got := onlinePeers(status); len(got) != 1 || got[0] != "homelab.tail0000.ts.net" {
		t.Errorf("got %v", got)
	}
}

// Found on the tailnet: only a device whose companion says it is a homelab.
func TestFindOnTailnetAsksEachPeer(t *testing.T) {
	h := newTestHost(t, false)
	var found []MirrorFound
	host := strings.TrimPrefix(h.srv.URL, "http://")
	client := &http.Client{Transport: rewriteTo{to: host}}
	findOnTailnet(context.Background(), client, []string{"homelab.tail0000.ts.net", "printer.tail0000.ts.net"}, func(f MirrorFound) { found = append(found, f) })
	if len(found) != 1 || found[0].Name != "Mac mini" || found[0].Via != "tailscale" || found[0].URL != "https://homelab.tail0000.ts.net:8099" {
		t.Errorf("found %+v", found)
	}
}

func waitABit() { time.Sleep(10 * time.Millisecond) }

// rewriteTo sends homelab's requests to the test host and fails every other one, as a printer would.
type rewriteTo struct{ to string }

func (r rewriteTo) RoundTrip(req *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(req.URL.Host, "homelab.") {
		return nil, &net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}
	}
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host = "http", r.to
	return http.DefaultTransport.RoundTrip(req)
}

// Open a homelab lists each homelab once, those on this Wi-Fi first, then by name: a Mac found both by
// Bonjour and on the tailnet at the same address is one line.
func TestOpenAHomelabListsEachOnceWiFiFirst(t *testing.T) {
	h := newTestHost(t, false)
	a, _ := mirrorTestApp(t)
	prevWiFi, prevPeers, prevHTTP := lookOnWiFi, tailnetPeers, hostMirror.http
	t.Cleanup(func() { lookOnWiFi, tailnetPeers, hostMirror.http = prevWiFi, prevPeers, prevHTTP })
	hostMirror.http = &http.Client{Transport: rewriteTo{to: strings.TrimPrefix(h.srv.URL, "http://")}}
	tailnetPeers = func(context.Context) []string { return []string{"homelab.tail0000.ts.net", "printer.tail0000.ts.net"} }
	lookOnWiFi = func(_ context.Context, _ *http.Client, add func(MirrorFound)) {
		add(MirrorFound{Name: "Studio", URL: "http://192.168.1.11:8099", Via: "wifi"})
		add(MirrorFound{Name: "attic", URL: "http://192.168.1.10:8099", Via: "wifi"})
		add(MirrorFound{Name: "Studio again", URL: "http://192.168.1.11:8099", Via: "wifi"})
	}
	var got []string
	for _, f := range a.MirrorFind() {
		got = append(got, f.Name+" "+f.Via)
	}
	if want := []string{"attic wifi", "Studio wifi", "Mac mini tailscale"}; strings.Join(got, ", ") != strings.Join(want, ", ") {
		t.Errorf("Open a homelab lists %v, want %v", got, want)
	}
}

// DEV-20: a refusal without the companion's JSON says who turned it down, never a bare "403 Forbidden": the
// companion's own plain-text answer as it is, CrowdSec's block page as the proxy's, another proxy page as the proxy's.
func TestARefusalSaysWho(t *testing.T) {
	cases := []struct {
		name, kind, server, body string
		code                     int
		want                     string
	}{
		{"the companion's guard", "text/plain; charset=utf-8", "", "the phone companion answers only at home and on the tailnet\n", 403,
			"the phone companion answers only at home and on the tailnet"},
		{"CrowdSec's block page", "text/html", "openresty", "<html><title>CrowdSec Ban</title><body>This request has been blocked</body></html>", 403,
			"Mac mini's proxy blocked it (CrowdSec)"},
		{"another page from the proxy", "text/html", "openresty", "<html><center>403 Forbidden</center></html>", 403,
			"Mac mini's proxy turned it down (403)"},
		{"too large", "text/html", "openresty", "<html>413</html>", 413, "too large for Mac mini's proxy"},
		{"nothing at all", "", "", "", 403, "Mac mini turned it down (403)"},
		{"the companion down behind the proxy", "text/html", "openresty", "<html>502 Bad Gateway</html>", 502, "Homelab Wizard on Mac mini isn't answering"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, _ := mirrorTestApp(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if c.kind != "" {
					w.Header().Set("Content-Type", c.kind)
				}
				if c.server != "" {
					w.Header().Set("Server", c.server)
				}
				w.WriteHeader(c.code)
				w.Write([]byte(c.body))
			}))
			t.Cleanup(srv.Close)
			hostMirror.set(&mirrorConf{URL: srv.URL, Token: "t", Host: "Mac mini", Via: "wifi"})
			_, err := a.MirrorCall("SaveFinances", nil)
			if err == nil || err.Error() != c.want {
				t.Fatalf("got %v, want %q", err, c.want)
			}
			if strings.Contains(err.Error(), "Forbidden") {
				t.Fatalf("a bare status: %v", err)
			}
		})
	}
}
