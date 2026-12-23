package wiring

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeBooks answers as ReadMeABook v1.4 did when it was tried for real, with
// Prowlarr, Audiobookshelf and qBittorrent beside it: everything set in one
// call to /api/setup/complete, once; then each setting only with the admin's
// token, keys masked, and qBittorrent tested before it is saved.
type fakeBooks struct {
	t        *testing.T
	users    map[string]string
	token    string
	settings map[string]map[string]any
	sites    []map[string]any
	clients  []map[string]any
	saves    []string // each request that changed something

	prowlarr  []map[string]any
	libraries []map[string]any
	absKey    string
	qbit      string // qBittorrent's real password
}

func (f *fakeBooks) serve(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	out := func(v any) { json.NewEncoder(w).Encode(v) }
	refuse := func(code int, why string) {
		w.WriteHeader(code)
		out(map[string]any{"success": false, "error": why})
	}
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	const admin = "/api/admin/settings"
	p := r.URL.Path
	switch p {
	case "/api/v1/system/status":
		out(map[string]any{})
		return
	case "/api/v1/indexer":
		out(f.prowlarr)
		return
	case "/api/libraries":
		if r.Header.Get("Authorization") != "Bearer "+f.absKey {
			refuse(http.StatusUnauthorized, "Unauthorized")
			return
		}
		out(map[string]any{"libraries": f.libraries})
		return
	case "/api/health":
		out(map[string]any{"status": "healthy"})
		return
	case "/api/setup/status":
		out(map[string]any{"setupComplete": len(f.users) > 0})
		return
	case "/api/setup/complete":
		if len(f.users) > 0 {
			refuse(http.StatusForbidden, "Setup has already been completed")
			return
		}
		f.saves = append(f.saves, "setup")
		a := section(body, "admin")
		f.users[str(a, "username")] = str(a, "password")
		abs, pr, paths := section(body, "audiobookshelf"), section(body, "prowlarr"), section(body, "paths")
		f.settings["audiobookshelf"] = map[string]any{"serverUrl": abs["server_url"], "apiToken": abs["api_token"], "libraryId": abs["library_id"], "triggerScanAfterImport": abs["trigger_scan_after_import"]}
		f.settings["prowlarr"] = map[string]any{"url": pr["url"], "apiKey": pr["api_key"]}
		// Its own folder names and options: the setup call takes none.
		f.settings["paths"] = map[string]any{"downloadDir": paths["download_dir"], "mediaDir": paths["media_dir"], "metadataTaggingEnabled": paths["metadata_tagging_enabled"],
			"audiobookPathTemplate": "{author}/{title} {asin}", "ebookPathTemplate": "{author}/{title} {asin}", "chapterMergingEnabled": false, "filePlacement": "copy"}
		for _, s := range pr["indexers"].([]any) {
			f.sites = append(f.sites, s.(map[string]any))
		}
		for _, c := range body["downloadClient"].([]any) {
			f.clients = append(f.clients, c.(map[string]any))
		}
		f.token = "first"
		out(map[string]any{"success": true, "accessToken": f.token})
		return
	case "/api/auth/admin/login":
		if pw, ok := f.users[str(body, "username")]; !ok || pw != body["password"] {
			refuse(http.StatusUnauthorized, "Invalid username or password")
			return
		}
		f.token = "again"
		out(map[string]any{"success": true, "accessToken": f.token})
		return
	}
	if !strings.HasPrefix(p, admin) || r.Header.Get("Authorization") != "Bearer "+f.token || f.token == "" {
		refuse(http.StatusUnauthorized, "Unauthorized")
		return
	}
	if r.Method != http.MethodGet && !strings.HasSuffix(p, "/test") {
		f.saves = append(f.saves, r.Method+" "+strings.TrimPrefix(p, admin))
	}
	opens := func(c map[string]any) bool { return c["password"] == f.qbit }
	switch {
	case p == admin:
		masked := map[string]any{}
		for name, s := range f.settings {
			m := map[string]any{}
			for k, v := range s {
				if k == "apiToken" || k == "apiKey" {
					v = "••••••••"
				}
				m[k] = v
			}
			masked[name] = m
		}
		out(masked)
	case p == admin+"/audiobookshelf/libraries":
		if f.settings["audiobookshelf"]["apiToken"] != f.absKey {
			refuse(http.StatusUnauthorized, "Failed to fetch libraries from Audiobookshelf")
			return
		}
		out(map[string]any{"success": true})
	case p == admin+"/prowlarr/indexers" && r.Method == http.MethodGet:
		list := []map[string]any{}
		for _, s := range f.prowlarr {
			row := map[string]any{"id": s["id"], "name": s["name"], "protocol": s["protocol"], "isAdded": false}
			for _, mine := range f.sites {
				if same(mine["id"], s["id"]) {
					row["isAdded"], row["priority"], row["seedingTimeMinutes"] = true, mine["priority"], mine["seedingTimeMinutes"]
				}
			}
			list = append(list, row)
		}
		out(map[string]any{"indexers": list})
	case p == admin+"/prowlarr/indexers":
		f.sites = nil
		for _, s := range body["indexers"].([]any) {
			f.sites = append(f.sites, s.(map[string]any))
		}
		out(map[string]any{"success": true})
	case p == admin+"/audiobookshelf" || p == admin+"/prowlarr" || p == admin+"/paths":
		f.settings[strings.TrimPrefix(p, admin+"/")] = body
		out(map[string]any{"success": true})
	case p == admin+"/download-clients" && r.Method == http.MethodGet:
		list := []map[string]any{}
		for _, c := range f.clients {
			m := map[string]any{}
			for k, v := range c {
				m[k] = v
			}
			m["password"] = "••••••••"
			list = append(list, m)
		}
		out(map[string]any{"clients": list})
	case p == admin+"/download-clients/test":
		// No password sent: the one it keeps.
		if _, sent := body["password"]; !sent {
			for _, c := range f.clients {
				if c["id"] == body["clientId"] {
					body["password"] = c["password"]
				}
			}
		}
		if !opens(body) {
			refuse(http.StatusBadRequest, "Invalid username or password")
			return
		}
		out(map[string]any{"success": true})
	case p == admin+"/download-clients" || strings.HasPrefix(p, admin+"/download-clients/"):
		if !opens(body) {
			refuse(http.StatusBadRequest, "Connection test failed: Invalid username or password")
			return
		}
		if r.Method == http.MethodPost {
			f.clients = append(f.clients, body)
		}
		for _, c := range f.clients {
			if c["id"] == strings.TrimPrefix(p, admin+"/download-clients/") {
				for k, v := range body {
					c[k] = v
				}
			}
		}
		out(map[string]any{"success": true})
	default:
		f.t.Errorf("asked for %s %s", r.Method, p)
		refuse(http.StatusNotFound, "Not found")
	}
}

func same(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func newBooks(t *testing.T) (*fakeBooks, *Wirer) {
	t.Helper()
	f := &fakeBooks{t: t, users: map[string]string{}, settings: map[string]map[string]any{}, absKey: "abs-key", qbit: "qbit-pass",
		prowlarr: []map[string]any{{"id": 1, "name": "One", "protocol": "torrent", "enable": true},
			{"id": 2, "name": "Off", "protocol": "torrent", "enable": false}, {"id": 3, "name": "Usenet", "protocol": "usenet", "enable": true}},
		libraries: []map[string]any{{"id": "pods", "mediaType": "podcast"}, {"id": "other", "mediaType": "book", "folders": []any{map[string]any{"fullPath": "/kids"}}},
			{"id": "books", "mediaType": "book", "folders": []any{map[string]any{"fullPath": "/audiobooks"}}}}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	conf, dl := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(conf, "config.xml"), []byte("<Config><ApiKey>prow-key</ApiKey></Config>"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := func(name string) App {
		return App{ID: strings.ToLower(name), Name: name, URL: srv.URL, Internal: "http://" + strings.ToLower(name)}
	}
	pr := app("Prowlarr")
	pr.ConfigDir = conf
	return f, &Wirer{Wait: 20 * time.Millisecond,
		Apps: map[string]App{"readmeabook": app("ReadMeABook"), "audiobookshelf": app("Audiobookshelf"), "prowlarr": pr, "qbittorrent": app("qBittorrent")},
		Env: map[string]string{"READMEABOOK_USER": "homelab", "READMEABOOK_PASSWORD": "book-pass", "AUDIOBOOKSHELF_API_KEY": "abs-key",
			"QBITTORRENT_USER": "me", "QBITTORRENT_PASSWORD": "qbit-pass", "DOWNLOADS_ROOT": dl}}
}

// bookLinks applies ReadMeABook's links alone: state by label, and all that was said.
func bookLinks(t *testing.T, w *Wirer) (map[string]Link, string) {
	t.Helper()
	w.keys, w.notUp, w.bookToken = map[string]string{}, map[string]error{}, ""
	got, said := map[string]Link{}, ""
	for _, l := range w.Apply(context.Background(), nil) {
		if l.App == "readmeabook" {
			got[l.Label] = l
			said += l.Text + ": " + l.State + " " + l.Detail + l.Fix + "\n"
		}
	}
	for _, secret := range []string{"book-pass", "abs-key", "qbit-pass", "prow-key"} {
		if strings.Contains(said, secret) {
			t.Fatalf("a secret is said: %s", said)
		}
	}
	return got, said
}

const (
	bookSignsIn  = "Sign-in"
	bookFiles    = "Files into its folder in downloads"
	bookKnows    = "Knows the audiobooks you have"
	bookSearches = "Searches through Prowlarr"
	bookGets     = "Fetches books with qBittorrent"
)

// TestReadMeABookSetUpOnce: the first run sets it up whole, a second changes
// nothing.
func TestReadMeABookSetUpOnce(t *testing.T) {
	f, w := newBooks(t)
	got, said := bookLinks(t, w)
	for _, l := range []string{bookSignsIn, bookFiles, bookKnows, bookSearches, bookGets} {
		if s := got[l].State; s != "done" && s != "already" {
			t.Fatalf("%s: %q\n%s", l, s, said)
		}
	}
	if f.users["homelab"] != "book-pass" || f.settings["audiobookshelf"]["libraryId"] != "books" || f.settings["audiobookshelf"]["serverUrl"] != "http://audiobookshelf" {
		t.Fatalf("set up as %v, %v", f.users, f.settings)
	}
	// Prowlarr's torrent sites that are on, each letting its download go once shared.
	if len(f.sites) != 1 || f.sites[0]["name"] != "One" || f.sites[0]["seedingTimeMinutes"] == float64(0) || f.sites[0]["seedingTimeMinutes"] == nil {
		t.Fatalf("sites %v", f.sites)
	}
	if p := f.settings["paths"]; p["mediaDir"] != "/downloads/readmeabook-audiobooks" || p["downloadDir"] != "/downloads/readmeabook-downloads" ||
		strings.Contains(p["audiobookPathTemplate"].(string), "/") || p["ebookPathTemplate"] != "{author}/{title} {asin}" {
		t.Fatalf("paths %v", p)
	}
	for _, n := range []string{BookInbox, BookRaw} {
		if fi, err := os.Stat(filepath.Join(w.Env["DOWNLOADS_ROOT"], n)); err != nil || !fi.IsDir() {
			t.Errorf("%s wasn't made (%v)", n, err)
		}
	}
	f.saves = nil
	got, said = bookLinks(t, w)
	for l, link := range got {
		if link.State != "already" {
			t.Errorf("a second run: %s is %q\n%s", l, link.State, said)
		}
	}
	if len(got) != 5 || len(f.saves) != 0 {
		t.Fatalf("a second run saved %v (%d links)", f.saves, len(got))
	}
}

// TestReadMeABookKeptRight: what changed since is put right, and only that.
func TestReadMeABookKeptRight(t *testing.T) {
	f, w := newBooks(t)
	bookLinks(t, w)

	// A site added in Prowlarr joins; how the first is set in ReadMeABook stays.
	f.sites[0]["priority"] = float64(25)
	f.prowlarr = append(f.prowlarr, map[string]any{"id": 4, "name": "New", "protocol": "torrent", "enable": true})
	f.settings["paths"]["chapterMergingEnabled"] = true
	f.settings["paths"]["mediaDir"] = "/somewhere"
	f.saves = nil
	got, said := bookLinks(t, w)
	if l := got[bookSearches]; l.State != "done" || !strings.Contains(l.Detail, "New") {
		t.Fatalf("a new site: %+v\n%s", l, said)
	}
	if len(f.sites) != 2 || !same(f.sites[0]["priority"], 25) {
		t.Fatalf("sites %v", f.sites)
	}
	if p := f.settings["paths"]; got[bookFiles].State != "done" || p["mediaDir"] != "/downloads/readmeabook-audiobooks" || p["chapterMergingEnabled"] != true {
		t.Fatalf("paths %v (%s)", p, got[bookFiles].State)
	}
	if len(f.saves) != 2 {
		t.Fatalf("saved %v", f.saves)
	}

	// New passwords in .env reach it.
	f.qbit, w.Env["QBITTORRENT_PASSWORD"] = "qbit-pass-2", "qbit-pass-2"
	f.absKey, w.Env["AUDIOBOOKSHELF_API_KEY"] = "abs-key-2", "abs-key-2"
	got, said = bookLinks(t, w)
	if got[bookGets].State != "done" || f.clients[0]["password"] != "qbit-pass-2" || len(f.clients) != 1 || got[bookKnows].State != "done" || f.settings["audiobookshelf"]["apiToken"] != "abs-key-2" {
		t.Fatalf("new passwords: %+v %v\n%s", got, f.clients, said)
	}
	// Changed in qBittorrent alone, so neither opens it: said, never "done".
	f.qbit = "elsewhere"
	if got, _ = bookLinks(t, w); got[bookGets].State != "failed" || !strings.Contains(got[bookGets].Detail, "Invalid username or password") {
		t.Fatalf("a wrong qBittorrent password: %+v", got[bookGets])
	}
	// Taken out in ReadMeABook, qBittorrent goes back in.
	f.qbit, f.clients = "qbit-pass-2", nil
	if got, _ = bookLinks(t, w); got[bookGets].State != "done" || len(f.clients) != 1 {
		t.Fatalf("no client: %+v %v", got[bookGets], f.clients)
	}
}

// TestReadMeABookSaysWhatItNeeds: each thing its first setup can't do
// without is said, and nothing is half made.
func TestReadMeABookSaysWhatItNeeds(t *testing.T) {
	for name, tc := range map[string]struct {
		change  func(f *fakeBooks, w *Wirer)
		says    string
		setting string // the one Open Settings goes to
	}{
		"no site":         {func(f *fakeBooks, _ *Wirer) { f.prowlarr = f.prowlarr[1:] }, "no site to search yet", ""},
		"no ABS key":      {func(_ *fakeBooks, w *Wirer) { delete(w.Env, "AUDIOBOOKSHELF_API_KEY") }, "AUDIOBOOKSHELF_API_KEY", "AUDIOBOOKSHELF_API_KEY"},
		"ABS refuses":     {func(f *fakeBooks, _ *Wirer) { f.absKey = "changed" }, "refused its key", "AUDIOBOOKSHELF_API_KEY"},
		"no library":      {func(f *fakeBooks, _ *Wirer) { f.libraries = f.libraries[:1] }, "no audiobook library yet", ""},
		"no qbit":         {func(_ *fakeBooks, w *Wirer) { delete(w.Env, "QBITTORRENT_PASSWORD") }, "QBITTORRENT_PASSWORD", "QBITTORRENT_PASSWORD"},
		"no password":     {func(_ *fakeBooks, w *Wirer) { delete(w.Env, "READMEABOOK_PASSWORD") }, "READMEABOOK_PASSWORD", "READMEABOOK_PASSWORD"},
		"Prowlarr is off": {func(_ *fakeBooks, w *Wirer) { delete(w.Apps, "prowlarr") }, "it needs Prowlarr running", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f, w := newBooks(t)
			tc.change(f, w)
			got, said := bookLinks(t, w)
			if l := got[bookSignsIn]; l.State != "manual" || !strings.Contains(l.Detail, tc.says) {
				t.Fatalf("says %+v\n%s", l, said)
			}
			if at := strings.Join(got[bookSignsIn].Settings, " "); (tc.setting == "") != (at == "") || !strings.HasPrefix(at, tc.setting) {
				t.Fatalf("Open Settings goes to %q, not %q", at, tc.setting)
			}
			if len(f.users) != 0 || len(f.saves) != 0 {
				t.Fatalf("half set up: %v %v", f.users, f.saves)
			}
			for l, link := range got {
				if l != bookSignsIn && link.State == "failed" && !link.Blocked {
					t.Errorf("%s stands as a trouble of its own: %+v", l, link)
				}
			}
		})
	}
}

// TestReadMeABookMadeByHand: an account of the household's own is left
// alone, with the way out.
func TestReadMeABookMadeByHand(t *testing.T) {
	f, w := newBooks(t)
	f.users["anna"] = "hers"
	got, _ := bookLinks(t, w)
	if l := got[bookSignsIn]; l.State != "manual" || !strings.Contains(l.Detail, "made by hand") || len(l.Settings) != 2 || l.Settings[0] != "READMEABOOK_PASSWORD" {
		t.Fatalf("says %+v", l)
	}
	if len(f.saves) != 0 || !got[bookFiles].Blocked || !got[bookGets].Blocked {
		t.Fatalf("saved %v; links %+v", f.saves, got)
	}
	w.Env["READMEABOOK_USER"], w.Env["READMEABOOK_PASSWORD"] = "anna", "hers"
	f.settings["paths"], f.settings["prowlarr"], f.settings["audiobookshelf"] = map[string]any{}, map[string]any{}, map[string]any{}
	if got, said := bookLinks(t, w); got[bookSignsIn].State != "already" || got[bookGets].State != "done" || len(f.sites) != 1 {
		t.Fatalf("with the account's login: %s", said)
	}
	// A client of another kind, set by hand, isn't replaced.
	f.clients = []map[string]any{{"id": "x", "type": "transmission", "name": "Mine"}}
	if got, _ := bookLinks(t, w); got[bookGets].State != "manual" || !strings.Contains(got[bookGets].Detail, "Mine") || len(f.clients) != 1 {
		t.Fatalf("another client: %+v", got[bookGets])
	}
}

// TestReadMeABookNotUp: one that doesn't answer is waited for once.
func TestReadMeABookNotUp(t *testing.T) {
	_, w := newBooks(t)
	a := w.Apps["readmeabook"]
	a.URL = "http://127.0.0.1:1"
	w.Apps["readmeabook"] = a
	got, _ := bookLinks(t, w)
	if l := got[bookSignsIn]; l.State != "failed" || !strings.Contains(l.Detail, "did not answer") {
		t.Fatalf("says %+v", l)
	}
	delete(w.Apps, "readmeabook")
	if got, _ = bookLinks(t, w); len(got) != 0 {
		t.Fatalf("not installed: %v", got)
	}
}
