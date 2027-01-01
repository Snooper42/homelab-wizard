package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeKapowarr answers as 1.3.2 does: its key to anyone until it has a
// sign-in, and a value it refuses repeated in the answer.
type fakeKapowarr struct {
	cfg    map[string]any
	roots  []map[string]any
	refuse string
	breaks string // "PUT auth_username" or "GET /api/rootfolder": a fault of its own there, which repeats what it was sent
	saves  int
	away   time.Duration // how long it is gone once its proxy changes, which restarts it
	back   time.Time
	cut    atomic.Int32 // changes it had taken when the connection was dropped
	down   bool         // the proxy it was given goes nowhere: it tries it again at every save
}

func (f *fakeKapowarr) serve(w http.ResponseWriter, r *http.Request) {
	if time.Now().Before(f.back) { // restarting: the connection is dropped
		if r.Method != http.MethodGet {
			f.cut.Add(1)
		}
		panic(http.ErrAbortHandler)
	}
	var b map[string]any
	if r.Method != http.MethodGet {
		json.NewDecoder(r.Body).Decode(&b)
	}
	say := func(code int, result any) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]any{"error": nil, "result": result})
	}
	if r.URL.Path == "/api/auth" {
		if p := f.cfg["auth_password"]; p != "" && (p != b["password"] || f.cfg["auth_username"] != b["username"]) {
			say(http.StatusUnauthorized, map[string]any{})
			return
		}
		say(200, map[string]any{"api_key": "kapkey"})
		return
	}
	if r.URL.Query().Get("api_key") != "kapkey" {
		say(http.StatusUnauthorized, map[string]any{})
		return
	}
	if r.Method != http.MethodGet {
		f.saves++
	}
	method, at, _ := strings.Cut(f.breaks, " ")
	if _, sent := b[at]; f.breaks != "" && r.Method == method && (sent || r.URL.Path == at) {
		say(http.StatusInternalServerError, b)
		return
	}
	switch r.URL.Path {
	case "/api/settings":
		if r.Method == http.MethodPut && f.down && f.cfg["proxy_type"] != nil {
			// Comic Vine's key is tried first, and through the same proxy.
			if v, ok := b["comicvine_api_key"]; ok {
				say(http.StatusBadRequest, map[string]any{"key": "comicvine_api_key", "value": v})
				return
			}
			say(http.StatusBadRequest, map[string]any{"key": "proxy_host", "value": f.cfg["proxy_host"]})
			return
		}
		for k, v := range b {
			if k == f.refuse {
				say(http.StatusBadRequest, map[string]any{"key": k, "value": v})
				return
			}
			f.cfg[k] = v
		}
		if _, proxy := b["proxy_type"]; proxy && f.away > 0 {
			f.back = time.Now().Add(f.away)
		}
		out := map[string]any{}
		for k, v := range f.cfg {
			out[k] = v
			if strings.HasPrefix(k, "auth_") && v != "" {
				out[k] = "[HIDDEN]"
			}
		}
		say(200, out)
	case "/api/rootfolder":
		if b != nil {
			f.roots = append(f.roots, map[string]any{"id": len(f.roots) + 1, "folder": fmt.Sprint(b["folder"]) + "/"})
			say(http.StatusCreated, f.roots[len(f.roots)-1])
			return
		}
		say(200, f.roots)
	default:
		http.NotFound(w, r)
	}
}

func comicHome(t *testing.T) (*fakeKapowarr, *Wirer) {
	t.Helper()
	f := &fakeKapowarr{cfg: map[string]any{"auth_username": "", "auth_password": "", "comicvine_api_key": "", "flaresolverr_base_url": "",
		"unmonitor_deleted_issues": false, "create_empty_volume_folders": true}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return f, &Wirer{
		Apps: map[string]App{"kapowarr": {URL: srv.URL, Name: "Kapowarr"}, "flaresolverr": {Name: "FlareSolverr"}},
		Env:  map[string]string{"KAPOWARR_USER": "admin", "KAPOWARR_PASSWORD": "made", "COMICVINE_API_KEY": "vinekey", "DOWNLOADS_ROOT": t.TempDir()},
		keys: map[string]string{}, notUp: map[string]error{},
	}
}

func comicRun(t *testing.T, w *Wirer) map[string]string {
	t.Helper()
	w.keys, w.notUp = map[string]string{}, map[string]error{}
	out := map[string]string{}
	for _, s := range w.comicSteps() {
		state, detail, err := s.do(t.Context())
		if err != nil {
			state = "failed " + err.Error()
		}
		out[s.text] = strings.TrimSpace(state + " " + detail)
	}
	return out
}

const (
	kapLeaves = "Kapowarr leaves finished comics for Library"
	kapFinds  = "Kapowarr finds comics with your Comic Vine key"
)

func TestKapowarrIsSetUpOnce(t *testing.T) {
	f, w := comicHome(t)
	for step, got := range comicRun(t, w) {
		if got != "done" {
			t.Errorf("%s: %s", step, got)
		}
	}
	if f.cfg["unmonitor_deleted_issues"] != true || f.cfg["create_empty_volume_folders"] != false {
		t.Error("it would download a filed comic again")
	}
	if f.cfg["auth_username"] != "admin" || f.cfg["auth_password"] != "made" || f.cfg["comicvine_api_key"] != "vinekey" || f.cfg["flaresolverr_base_url"] != "http://flaresolverr:8191" {
		t.Errorf("settings: %v", f.cfg)
	}
	if len(f.roots) != 1 || f.roots[0]["folder"] != "/downloads/kapowarr/" {
		t.Errorf("folders: %v", f.roots)
	}
	if fi, err := os.Stat(filepath.Join(w.Env["DOWNLOADS_ROOT"], KapowarrInbox)); err != nil || !fi.IsDir() {
		t.Error("its folder isn't in downloads")
	}
	f.saves = 0
	for step, got := range comicRun(t, w) {
		if got != "already" {
			t.Errorf("again, %s: %s", step, got)
		}
	}
	if f.saves != 0 {
		t.Errorf("a second run saved %d times", f.saves)
	}
}

// Kapowarr repeats a refused value: neither key may be in what's shown.
func TestKapowarrNeverShowsAKey(t *testing.T) {
	f, w := comicHome(t)
	f.refuse = "comicvine_api_key"
	got := comicRun(t, w)[kapFinds]
	if !strings.Contains(got, "Comic Vine didn't take the key") {
		t.Errorf("said: %s", got)
	}
	f.refuse, f.cfg["unmonitor_deleted_issues"] = "unmonitor_deleted_issues", false
	w.Env["COMICVINE_API_KEY"] = ""
	all := comicRun(t, w)
	if !strings.HasPrefix(all[kapFinds], "manual") || !strings.HasPrefix(all[kapLeaves], "failed Kapowarr refused it") {
		t.Errorf("%v", all)
	}
	w.keys, w.notUp = map[string]string{"kapowarr": "kapkey"}, map[string]error{}
	w.Apps["kapowarr"] = App{URL: "http://127.0.0.1:1", Name: "Kapowarr"}
	_, _, err := w.kapowarrFolder(t.Context())
	if err == nil || !strings.Contains(err.Error(), "didn't answer") {
		t.Errorf("away: %v", err)
	}
	for _, said := range []string{got, fmt.Sprint(all), fmt.Sprint(err)} {
		if strings.Contains(said, "vinekey") || strings.Contains(said, "kapkey") {
			t.Errorf("a key is shown: %s", said)
		}
	}
}

func TestKapowarrSaysWhatStopsIt(t *testing.T) {
	f, w := comicHome(t)
	f.cfg["auth_username"], f.cfg["auth_password"] = "admin", "another"
	if got := comicRun(t, w)[kapLeaves]; !strings.Contains(got, "isn't the one in Settings") {
		t.Errorf("a changed password: %s", got)
	}
	w.Env["KAPOWARR_PASSWORD"] = ""
	if got := comicRun(t, w)[kapLeaves]; !strings.Contains(got, "install it again") {
		t.Errorf("no password: %s", got)
	}
	w.Env["DOWNLOADS_ROOT"] = filepath.Join(t.TempDir(), "away")
	if got := comicRun(t, w)[kapLeaves]; !strings.Contains(got, "plug in the media drive") {
		t.Errorf("no drive: %s", got)
	}
	delete(w.Apps, "kapowarr")
	if n := len(w.comicSteps()); n != 0 {
		t.Errorf("%d steps without it", n)
	}
}

// Searching through the VPN, Kapowarr leaves by Gluetun's proxy: set once, taken away when that is turned off, and
// never in place of a proxy someone gave it. Refused (the VPN is down), it says the searches still leave from home.
func TestKapowarrSearchesThroughTheVPN(t *testing.T) {
	const step = "Kapowarr searches the way Prowlarr does"
	f, w := comicHome(t)
	f.cfg["proxy_type"], f.cfg["proxy_host"] = nil, ""
	if _, there := comicRun(t, w)[step]; there {
		t.Fatal("no VPN here, but asked about it")
	}
	w.Apps["gluetun"] = App{Name: "Gluetun"}
	run := func(want string) {
		t.Helper()
		if got := comicRun(t, w)[step]; !strings.HasPrefix(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	run("already")
	w.Env["PROTONVPN_WIREGUARD_PRIVATE_KEY"] = "k"
	f.refuse = "proxy_host"
	run("failed Kapowarr couldn't reach the internet through the VPN")
	f.refuse, f.cfg["proxy_type"] = "", nil
	run("done")
	if f.cfg["proxy_type"] != "http" || f.cfg["proxy_host"] != "gluetun" || fmt.Sprint(f.cfg["proxy_port"]) != "8888" {
		t.Fatalf("proxy: %v", f.cfg)
	}
	run("already")
	w.Env["SEARCH_THROUGH_VPN"] = "off"
	run("done")
	if f.cfg["proxy_type"] != nil || f.cfg["proxy_host"] != "" {
		t.Fatalf("still on the VPN's proxy: %v", f.cfg)
	}
	f.cfg["proxy_type"], f.cfg["proxy_host"] = "socks5", "mine"
	w.Env["SEARCH_THROUGH_VPN"] = "on"
	run("already through the proxy it was given")
	if f.cfg["proxy_host"] != "mine" {
		t.Fatal("replaced someone's own proxy")
	}
}

// Each request it can fail on has words of its own, and a fault is said without its answer, which repeats what it was
// sent. Two steps with different causes are never one "blocked" by the other.
func TestKapowarrSaysWhichPartItRefused(t *testing.T) {
	for breaks, want := range map[string]string{
		"GET /api/settings":            "reading its settings",
		"PUT auth_username":            "saving its sign-in",
		"PUT unmonitor_deleted_issues": "saving what it does with filed comics",
		"GET /api/rootfolder":          "reading its folders",
		"POST /api/rootfolder":         "adding its downloads folder",
		"PUT comicvine_api_key":        "saving the Comic Vine key",
		"PUT flaresolverr_base_url":    "saving FlareSolverr's address",
		"PUT proxy_host":               "saving its way through the VPN",
	} {
		f, w := comicHome(t)
		f.cfg["proxy_type"], f.cfg["proxy_host"], f.breaks = nil, "", breaks
		w.Apps["gluetun"], w.Env["PROTONVPN_WIREGUARD_PRIVATE_KEY"] = App{Name: "Gluetun"}, "k"
		all := fmt.Sprint(comicRun(t, w))
		if !strings.Contains(all, "failed Kapowarr refused it while "+want+" (Internal Server Error)") {
			t.Errorf("%s: %s", breaks, all)
		}
		for _, secret := range []string{"vinekey", "kapkey", "made"} {
			if strings.Contains(all, secret) {
				t.Errorf("%s shows %q: %s", breaks, secret, all)
			}
		}
	}
	f, w := comicHome(t)
	f.cfg["proxy_type"], f.breaks = nil, "PUT proxy_host"
	f.refuse = "unmonitor_deleted_issues"
	w.Apps["gluetun"], w.Env["PROTONVPN_WIREGUARD_PRIVATE_KEY"] = App{Name: "Gluetun"}, "k"
	w.Apps["kapowarr"] = App{ID: "kapowarr", URL: w.Apps["kapowarr"].URL, Name: "Kapowarr"}
	failed := 0
	for _, l := range w.Apply(t.Context(), nil) {
		if l.App == "kapowarr" && l.State == "failed" {
			failed++
			if l.Blocked {
				t.Errorf("%s: blocked by another cause than its own (%s)", l.Text, l.Detail)
			}
		}
	}
	if failed != 2 {
		t.Errorf("%d links failed, want 2", failed)
	}
}

// A changed proxy restarts Kapowarr: the steps after it wait for it to answer again, as long as an app may take to
// start, and no longer.
func TestKapowarrIsWaitedForAfterItsProxyChanges(t *testing.T) {
	const solver = "Kapowarr gets past browser checks with FlareSolverr"
	f, w := comicHome(t)
	f.cfg["proxy_type"], f.away, w.Wait = nil, 1500*time.Millisecond, 20*time.Second
	w.Apps["gluetun"], w.Env["PROTONVPN_WIREGUARD_PRIVATE_KEY"] = App{Name: "Gluetun"}, "k"
	if got := comicRun(t, w)[solver]; got != "done" {
		t.Errorf("right after the restart: %s", got)
	}
	if f.cfg["flaresolverr_base_url"] == "" {
		t.Error("FlareSolverr was never given")
	}
	f.cfg["proxy_type"], f.cfg["flaresolverr_base_url"], f.away, w.Wait = nil, "", time.Hour, 2*time.Second
	began := time.Now()
	if got := comicRun(t, w)[solver]; !strings.Contains(got, "didn't answer") {
		t.Errorf("gone for good: %s", got)
	}
	if took := time.Since(began); took > 15*time.Second {
		t.Errorf("waited %s for one that stays away", took)
	}
}

// A change whose answer never came may have been made all the same: it is never sent twice, or a folder could be added
// twice. Every step reads before it changes anything, and the read is what waits.
func TestKapowarrIsNeverSentAChangeTwice(t *testing.T) {
	f, w := comicHome(t)
	w.keys["kapowarr"] = "kapkey"
	f.back, w.comicBack = time.Now().Add(1500*time.Millisecond), time.Now().Add(20*time.Second)
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		f.cut.Store(0)
		if err := w.kapowarr(t.Context(), "adding", method, "/rootfolder", map[string]string{"folder": "/downloads/kapowarr"}, nil); err == nil || f.cut.Load() != 1 {
			t.Errorf("%s: sent %d times, %v", method, f.cut.Load(), err)
		}
	}
	if _, _, err := w.kapowarrFolder(t.Context()); err != nil || len(f.roots) != 1 {
		t.Errorf("once it is back: %v, folders %v", err, f.roots)
	}
}

// kapLog is its log around one fault, as 1.3.2 writes it: what it was sent, its key in it, then the fault last.
func kapLog(at, fault string) string {
	return "[10:00:00][INFO] Settings changed: {'comicvine_api_key': 'vinekey'}\n" +
		"\x1b[1;31:40m[10:00:01][ERROR] Exception on " + at + "\nTraceback (most recent call last):\n" +
		"  File \"/app/backend/internals/settings.py\", line 270, in update\n    get_db().executemany(\n" +
		fault + "\x1b[0m\n[10:00:02][INFO] Task vinekey: done\n"
}

// On a fault of its own Kapowarr says only "Internal Server Error": its log has the cause. Only the kind of fault is
// taken from it, and SQLite's own words when they are ones we know: a key is in the lines around it.
func TestKapowarrsOwnFaultIsRead(t *testing.T) {
	const put, folders = "/api/settings [PUT]", "/api/rootfolder [GET]"
	const plain = "failed Kapowarr refused it while saving its sign-in (Internal Server Error"
	for _, c := range []struct{ name, breaks, log, want string }{
		{"locked", "PUT auth_username", kapLog(put, "sqlite3.OperationalError: database is locked"), "failed Kapowarr can't write its database (database is locked): restart Kapowarr, then connect again"},
		{"disk", "PUT auth_username", kapLog(put, "sqlite3.OperationalError: disk I/O error"), "failed Kapowarr can't write its database (disk I/O error): restart Kapowarr, then connect again"},
		{"read only", "PUT auth_username", kapLog(put, "sqlite3.OperationalError: attempt to write a readonly database"), "failed Kapowarr can't write its database (attempt to write a readonly database): restart Kapowarr, then connect again"},
		{"no file", "PUT auth_username", kapLog(put, "sqlite3.OperationalError: unable to open database file"), "failed Kapowarr can't write its database (unable to open database file): restart Kapowarr, then connect again"},
		{"damaged", "PUT auth_username", kapLog(put, "sqlite3.DatabaseError: database disk image is malformed"), "failed Kapowarr can't write its database (database disk image is malformed): restore Kapowarr from a backup, then connect again"},
		{"a read", "GET /api/rootfolder", kapLog(folders, "sqlite3.OperationalError: disk I/O error"), "failed Kapowarr can't read its database (disk I/O error): restart Kapowarr, then connect again"},
		{"words we don't know", "PUT auth_username", kapLog(put, "sqlite3.OperationalError: near vinekey: syntax error"), plain + ": OperationalError)"},
		{"another fault", "PUT auth_username", kapLog(put, "KeyError: 'vinekey'"), plain + ": KeyError)"},
		{"no words", "PUT auth_username", kapLog(put, "backend.base.BrokenException"), plain + ": BrokenException)"},
		{"the last of two", "PUT auth_username", kapLog(put, "KeyError: 'vinekey'\n\nDuring handling of the above exception, another exception occurred:\n\nsqlite3.OperationalError: disk I/O error"), "failed Kapowarr can't write its database (disk I/O error): restart Kapowarr, then connect again"},
		{"the last fault there", "PUT auth_username", kapLog(put, "KeyError: 'x'") + kapLog(put, "sqlite3.OperationalError: disk I/O error"), "failed Kapowarr can't write its database (disk I/O error): restart Kapowarr, then connect again"},
		{"another request's", "PUT auth_username", kapLog(folders, "sqlite3.OperationalError: disk I/O error"), plain + ")"},
		{"a later line's", "PUT auth_username", kapLog(put, "gone") + "ValueError: vinekey\n", plain + ")"},
		{"nothing", "PUT auth_username", "", plain + ")"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, w := comicHome(t)
			f.breaks = c.breaks
			w.Apps["kapowarr"] = App{URL: w.Apps["kapowarr"].URL, Name: "Kapowarr", container: "media-kapowarr-1"}
			asked := ""
			w.Log = func(_ context.Context, container string) string { asked = container; return c.log }
			all := comicRun(t, w)
			if got := all[kapLeaves]; got != c.want {
				t.Errorf("said %q, want %q", got, c.want)
			}
			if asked != "media-kapowarr-1" {
				t.Errorf("read the log of %q", asked)
			}
			for _, secret := range []string{"vinekey", "kapkey", "made"} {
				if strings.Contains(fmt.Sprint(all), secret) {
					t.Errorf("shows %q: %v", secret, all)
				}
			}
		})
	}
	// What it turns down on purpose is no fault: its log isn't read.
	f, w := comicHome(t)
	f.refuse = "comicvine_api_key"
	w.Log = func(context.Context, string) string { t.Error("read its log for a plain no"); return "" }
	comicRun(t, w)
}

// Kapowarr tries its proxy again at every save, and its Comic Vine key through it: with the VPN down, the VPN is what's
// named, not the key or FlareSolverr.
func TestKapowarrNamesTheProxyThatIsDown(t *testing.T) {
	const solver = "Kapowarr gets past browser checks with FlareSolverr"
	f, w := comicHome(t)
	f.cfg["proxy_type"], f.cfg["proxy_host"], f.down = "http", "gluetun", true
	w.Apps["gluetun"], w.Env["PROTONVPN_WIREGUARD_PRIVATE_KEY"] = App{Name: "Gluetun"}, "k"
	all := comicRun(t, w)
	for _, step := range []string{kapLeaves, kapFinds, solver} {
		if want := "failed Kapowarr can't reach the internet through the VPN: check Gluetun is up, then connect again"; all[step] != want {
			t.Errorf("%s: %q", step, all[step])
		}
	}
	f.cfg["proxy_host"] = "mine"
	all = comicRun(t, w)
	for _, step := range []string{kapLeaves, kapFinds, solver} {
		if want := "failed Kapowarr can't reach the internet through the proxy it was given: check it, then connect again"; all[step] != want {
			t.Errorf("their own, %s: %q", step, all[step])
		}
	}
	// The proxy works: the key is what's wrong, and asking changed nothing.
	f.down, f.refuse = false, "comicvine_api_key"
	if got := comicRun(t, w)[kapFinds]; !strings.Contains(got, "Comic Vine didn't take the key") {
		t.Errorf("a wrong key: %s", got)
	}
	if f.cfg["proxy_host"] != "mine" || f.cfg["comicvine_api_key"] != "" {
		t.Errorf("asking about the proxy changed it: %v", f.cfg)
	}
}
