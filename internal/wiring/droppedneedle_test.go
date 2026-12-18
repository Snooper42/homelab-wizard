package wiring

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeNeedle answers as DroppedNeedle v3.4's API does
// (server/openapi/openapi.json): a first account from /auth/setup, then
// /auth/login, each giving a Bearer token with "transport": "bearer"; its
// settings only to that token; a library save only with the revision last
// read, and only LibrarySettings' own fields; a policy save refusing the
// view's verdict; keys read back masked, and a masked key sent back keeping
// the stored one. puts counts each save, by path.
type fakeNeedle struct {
	mu           sync.Mutex
	users        map[string]string
	codeRequired bool
	token        string
	library      map[string]any
	revision     int
	policy       map[string]any
	conns        map[string]map[string]any // by settings path
	keys         map[string]string         // the key each connection's test takes
	backend      string
	puts         map[string]int
}

const needleMask = "••••••••"

func newFakeNeedle(t *testing.T) (*fakeNeedle, string) {
	t.Helper()
	f := &fakeNeedle{
		users: map[string]string{},
		// A fresh install: one library folder of the setup guide's, and
		// the starting policy (FLAC first, upgrades off).
		library: map[string]any{"enabled": true, "import_write_tags": true, "import_embed_artwork": false, "import_external_cover": false,
			"import_move_sidecars": true, "naming_script": "{albumartist}/{album}/{title}.{ext}", "staging_path": "", "acoustid_api_key": "", "acoustid_user_key": "",
			"library_roots": []any{}},
		policy: map[string]any{"upgrade_allowed": false, "background_upgrade_scan_enabled": false, "max_concurrent_downloads": float64(3),
			"quality_recipe": []any{map[string]any{"format": "flac", "quality": "cd"}, map[string]any{"format": "mp3", "quality": "320_plus"}}},
		conns: map[string]map[string]any{},
		keys:  map[string]string{},
		puts:  map[string]int{},
	}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func needleError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "REFUSED", "message": msg}})
}

func (f *fakeNeedle) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var body map[string]any
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&body)
	}
	out := func(v any) { json.NewEncoder(w).Encode(v) }
	p := r.URL.Path
	switch p {
	case "/health":
		out(map[string]string{"status": "ok"})
		return
	case "/api/v3/auth/setup/status":
		out(map[string]bool{"setup_required": len(f.users) == 0, "code_required": len(f.users) == 0 && f.codeRequired})
		return
	case "/api/v3/auth/setup":
		if len(f.users) > 0 {
			needleError(w, http.StatusConflict, "Setup has already been completed")
			return
		}
		if body["transport"] != "bearer" {
			needleError(w, http.StatusBadRequest, "cookie only")
			return
		}
		f.users[body["username"].(string)] = body["password"].(string)
		f.token = "session-1"
		w.WriteHeader(http.StatusCreated)
		out(map[string]any{"user": map[string]any{"username": body["username"]}, "token": f.token})
		return
	case "/api/v3/auth/login":
		u, _ := body["username"].(string)
		if pw, ok := f.users[u]; !ok || pw != body["password"] {
			needleError(w, http.StatusUnauthorized, "Invalid username or password")
			return
		}
		f.token = "session-2"
		out(map[string]any{"user": map[string]any{"username": u}, "token": f.token})
		return
	}
	if f.token == "" || r.Header.Get("Authorization") != "Bearer "+f.token {
		needleError(w, http.StatusUnauthorized, "Sign in first")
		return
	}
	if r.Method == http.MethodPut {
		f.puts[p]++
	}
	switch p {
	case "/api/v3/settings/library":
		if r.Method == http.MethodPut {
			if body["expected_policy_revision"] != rev(f.revision) {
				needleError(w, http.StatusConflict, "stale revision")
				return
			}
			s, _ := body["settings"].(map[string]any)
			for k := range s {
				if !slices.Contains(needleLibraryKeys, k) {
					needleError(w, http.StatusBadRequest, "unknown field "+k)
					return
				}
			}
			f.library = s
			f.revision++
		}
		view := map[string]any{"policy_revision": rev(f.revision), "naming_example": "A/B/C.flac", "warnings": []any{}}
		for k, v := range f.library {
			view[k] = v
		}
		out(view)
	case "/api/v3/settings/download-clients/policy":
		if r.Method == http.MethodPut {
			if _, ok := body["quality_recipe_status"]; ok {
				needleError(w, http.StatusBadRequest, "unknown field quality_recipe_status")
				return
			}
			f.policy = body
		}
		view := map[string]any{"quality_recipe_status": "ok"}
		for k, v := range f.policy {
			view[k] = v
		}
		out(view)
	case "/api/v3/settings/indexers/search-backend":
		if r.Method == http.MethodPut {
			f.backend, _ = body["backend"].(string)
		}
		out(map[string]string{"backend": cmpOr(f.backend, "indexers")})
	case "/api/v3/settings/navidrome", "/api/v3/settings/download-client/config", "/api/v3/settings/prowlarr/config", "/api/v3/settings/download-clients/sabnzbd":
		secret := "api_key"
		if p == "/api/v3/settings/navidrome" {
			secret = "password"
		}
		if r.Method == http.MethodPut {
			if body[secret] == needleMask {
				body[secret] = f.conns[p][secret]
			}
			f.conns[p] = body
		}
		view := map[string]any{"enabled": false}
		for k, v := range f.conns[p] {
			view[k] = v
		}
		if view[secret] != nil && view[secret] != "" {
			view[secret] = needleMask
		}
		out(view)
	case "/api/v3/settings/download-client/test", "/api/v3/settings/prowlarr/test", "/api/v3/settings/download-clients/sabnzbd/test":
		conf := strings.TrimSuffix(p, "/test")
		if conf == "/api/v3/settings/download-client" {
			conf += "/config"
		} else if strings.HasSuffix(conf, "prowlarr") {
			conf += "/config"
		}
		key, _ := body["api_key"].(string)
		if key == needleMask {
			key, _ = f.conns[conf]["api_key"].(string)
		}
		out(map[string]any{"valid": key == f.keys[conf], "message": "wrong key"})
	default:
		needleError(w, http.StatusNotFound, "no route "+p)
	}
}

func rev(n int) string { return "rev-" + string(rune('a'+n)) }

func needleLinks(links []Link) map[string]Link {
	out := map[string]Link{}
	for _, l := range links {
		if strings.Contains(l.Text, "DroppedNeedle") {
			out[l.Text] = l
		}
	}
	return out
}

// needleWirer is DroppedNeedle with slskd, SABnzbd, Prowlarr and Navidrome
// running, and a downloads folder that is there.
func needleWirer(t *testing.T) (*Wirer, *fakeNeedle, *fakeSab, string) {
	t.Helper()
	f, needleURL := newFakeNeedle(t)
	sab, sabURL := newFakeSab(t, "sabkey")
	prowlarrURL, _ := fakeArr(t, "pkey", nil)
	f.keys["/api/v3/settings/download-client/config"] = "slskd-key"
	f.keys["/api/v3/settings/prowlarr/config"] = "pkey"
	f.keys["/api/v3/settings/download-clients/sabnzbd"] = "sabkey"
	downloads := t.TempDir()
	w := &Wirer{
		Apps: map[string]App{
			"droppedneedle": {ID: "droppedneedle", Name: "DroppedNeedle", URL: needleURL, Internal: "http://droppedneedle:8688"},
			"slskd":         {ID: "slskd", Name: "slskd", Internal: "http://gluetun:5030"},
			"sabnzbd":       {ID: "sabnzbd", Name: "SABnzbd", URL: sabURL, Internal: "http://gluetun:8080", ConfigDir: sab.dir},
			"prowlarr":      {ID: "prowlarr", Name: "Prowlarr", URL: prowlarrURL, Internal: "http://prowlarr:9696", ConfigDir: configDir(t, "pkey")},
			"navidrome":     {ID: "navidrome", Name: "Navidrome", Internal: "http://navidrome:4533"},
		},
		Env: map[string]string{"DROPPEDNEEDLE_USER": "admin", "DROPPEDNEEDLE_PASSWORD": "dn-password", "SLSKD_API_KEY": "slskd-key",
			"DOWNLOADS_ROOT": downloads, "NAVIDROME_ADMIN_USER": "nd", "NAVIDROME_ADMIN_PASSWORD": "nd-password"},
		Wait: time.Second,
	}
	return w, f, sab, downloads
}

// TestDroppedNeedle (POST-25): DroppedNeedle gets its admin from .env,
// files into its folder in downloads (first, so it files there) and only
// reads Music, never upgrades, fetches what Library keeps, and is connected
// to slskd, Prowlarr, SABnzbd (under a category of its own, in the folder
// the inbox leaves to it) and Navidrome, its playlist export off. A second
// run signs in and changes nothing.
func TestDroppedNeedle(t *testing.T) {
	w, f, sab, downloads := needleWirer(t)
	links := needleLinks(w.Apply(context.Background(), nil))
	for _, text := range []string{
		"DroppedNeedle signs in with the login in Sign-in details",
		"DroppedNeedle files into its folder in downloads, and only reads Music",
		"DroppedNeedle never upgrades, and fetches what Library keeps",
		"DroppedNeedle asks slskd for songs",
		"DroppedNeedle searches Usenet through Prowlarr",
		"DroppedNeedle sends Usenet downloads to SABnzbd",
		"DroppedNeedle plays through Navidrome",
	} {
		if l := links[text]; l.State != "done" {
			t.Errorf("first run, %s: %+v", text, l)
		}
	}
	if len(links) != 7 {
		t.Errorf("links %v", links)
	}

	f.mu.Lock()
	if f.users["admin"] != "dn-password" {
		t.Errorf("accounts %v", f.users)
	}
	roots := f.library["library_roots"].([]any)
	first, second := roots[0].(map[string]any), roots[1].(map[string]any)
	if len(roots) != 2 || first["path"] != "/data/droppedneedle" || first["policy"] != "automatic" || second["path"] != "/music" || second["policy"] != "local_metadata" {
		t.Errorf("library folders %v", roots)
	}
	if f.library["import_write_tags"] != false || f.library["enabled"] != true {
		t.Errorf("library %v", f.library)
	}
	if f.policy["upgrade_allowed"] != false || f.policy["background_upgrade_scan_enabled"] != false {
		t.Errorf("upgrades %v", f.policy)
	}
	recipe, _ := json.Marshal(f.policy["quality_recipe"])
	if string(recipe) != `[{"format":"mp3","quality":"320_plus"},{"format":"mp3","quality":"256_319"},{"format":"flac","quality":"cd"}]` {
		t.Errorf("recipe %s: Library keeps 256k, so lossless comes last", recipe)
	}
	if f.policy["max_concurrent_downloads"] != float64(3) {
		t.Errorf("the rest of the policy changed: %v", f.policy)
	}
	if c := f.conns["/api/v3/settings/download-client/config"]; c["url"] != "http://gluetun:5030" || c["api_key"] != "slskd-key" || c["enabled"] != true {
		t.Errorf("slskd %v", c)
	}
	if c := f.conns["/api/v3/settings/prowlarr/config"]; c["url"] != "http://prowlarr:9696" || c["api_key"] != "pkey" || f.backend != "prowlarr" {
		t.Errorf("prowlarr %v, backend %q", c, f.backend)
	}
	if c := f.conns["/api/v3/settings/download-clients/sabnzbd"]; c["url"] != "http://gluetun:8080" || c["category"] != "droppedneedle" || c["downloads_mount"] != "/data" {
		t.Errorf("sabnzbd %v", c)
	}
	if c := f.conns["/api/v3/settings/navidrome"]; c["navidrome_url"] != "http://navidrome:4533" || c["username"] != "nd" || c["playlist_sync_enabled"] != false {
		t.Errorf("navidrome %v", c)
	}
	puts := len(f.puts)
	f.mu.Unlock()
	if c := sab.categories["droppedneedle"]; c == nil || c["dir"] != "droppedneedle-usenet" {
		t.Errorf("SABnzbd's category %v", c)
	}
	for _, dir := range []string{"droppedneedle", "droppedneedle-usenet"} {
		if fi, err := os.Stat(filepath.Join(downloads, dir)); err != nil || !fi.IsDir() {
			t.Errorf("%s not made in downloads: %v", dir, err)
		}
	}

	f.mu.Lock()
	before := map[string]int{}
	for k, v := range f.puts {
		before[k] = v
	}
	f.mu.Unlock()
	for text, l := range needleLinks(w.Apply(context.Background(), nil)) {
		if l.State != "already" {
			t.Errorf("second run, %s: %+v", text, l)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.puts) != puts {
		t.Errorf("second run saved %v, first %v", f.puts, before)
	}
	for k, v := range f.puts {
		if before[k] != v {
			t.Errorf("second run saved %s again", k)
		}
	}
}

// A library someone set up: their folders stay, after the two the homelab
// needs, and how they had Music identified is theirs; the inbox goes first
// even where it was last.
func TestDroppedNeedleKeepsTheirFolders(t *testing.T) {
	w, f, _, _ := needleWirer(t)
	f.users["admin"] = "dn-password"
	f.library["library_roots"] = []any{
		map[string]any{"id": "theirs", "label": "Vinyl rips", "path": "/data/vinyl", "policy": "excluded", "rules": []any{}},
		map[string]any{"id": "m", "label": "Music", "path": "/music", "policy": "automatic", "rules": []any{}},
		map[string]any{"id": "i", "label": "Inbox", "path": "/data/droppedneedle", "policy": "excluded", "rules": []any{}},
	}
	if l := needleLinks(w.Apply(context.Background(), nil))["DroppedNeedle files into its folder in downloads, and only reads Music"]; l.State != "done" {
		t.Fatalf("%+v", l)
	}
	var got []string
	for _, r := range f.library["library_roots"].([]any) {
		m := r.(map[string]any)
		got = append(got, m["id"].(string)+":"+m["policy"].(string))
	}
	if strings.Join(got, " ") != "i:automatic m:automatic theirs:excluded" {
		t.Fatalf("folders %v", got)
	}
}

// Lossless kept (TIDY_SHRINK_LOSSLESS=false): lossless first.
func TestDroppedNeedleLosslessKept(t *testing.T) {
	w, f, _, _ := needleWirer(t)
	w.Env["TIDY_SHRINK_LOSSLESS"] = "false"
	w.Apply(context.Background(), nil)
	recipe, _ := json.Marshal(f.policy["quality_recipe"])
	if !strings.HasPrefix(string(recipe), `[{"format":"flac","quality":"cd"}`) {
		t.Fatalf("recipe %s", recipe)
	}
}

// An account made by hand with another password: it says what to do and
// changes nothing; a v2 backup asking for the log's code is left to a
// person; and no downloads folder: nothing is saved.
func TestDroppedNeedleWhenItCant(t *testing.T) {
	w, f, _, _ := needleWirer(t)
	f.users["admin"] = "made by hand"
	links := needleLinks(w.Apply(context.Background(), nil))
	if l := links["DroppedNeedle signs in with the login in Sign-in details"]; l.State != "manual" || !strings.Contains(l.Detail, "DROPPEDNEEDLE_PASSWORD") {
		t.Fatalf("sign-in: %+v", l)
	}
	if l := links["DroppedNeedle never upgrades, and fetches what Library keeps"]; l.State != "failed" || !strings.Contains(l.Detail, "signed in") {
		t.Fatalf("a step after it: %+v", l)
	}
	if len(f.puts) != 0 {
		t.Fatalf("saved without signing in: %v", f.puts)
	}

	w, f, _, _ = needleWirer(t)
	f.codeRequired = true
	links = needleLinks(w.Apply(context.Background(), nil))
	if l := links["DroppedNeedle signs in with the login in Sign-in details"]; l.State != "manual" || !strings.Contains(l.Detail, "code") || len(f.users) != 0 {
		t.Fatalf("code asked: %+v, users %v", l, f.users)
	}

	w, f, _, _ = needleWirer(t)
	w.Env["DOWNLOADS_ROOT"] = filepath.Join(t.TempDir(), "unplugged")
	links = needleLinks(w.Apply(context.Background(), nil))
	if l := links["DroppedNeedle files into its folder in downloads, and only reads Music"]; l.State != "failed" || !strings.Contains(l.Detail, "plug in") {
		t.Fatalf("no drive: %+v", l)
	}
	if f.puts["/api/v3/settings/library"] != 0 {
		t.Fatal("library saved with no downloads folder")
	}
	if _, err := os.Stat(w.Env["DOWNLOADS_ROOT"]); !os.IsNotExist(err) {
		t.Fatal("made a downloads folder where the drive should be")
	}
}

// A wrong slskd key: the test DroppedNeedle runs after saving fails, and
// its words reach the link; its own refusals ({"error": {"message"}}) do
// too.
func TestDroppedNeedleSaysWhy(t *testing.T) {
	w, f, _, _ := needleWirer(t)
	f.keys["/api/v3/settings/download-client/config"] = "another key"
	links := needleLinks(w.Apply(context.Background(), nil))
	if l := links["DroppedNeedle asks slskd for songs"]; l.State != "failed" || !strings.Contains(l.Detail, "wrong key") {
		t.Fatalf("slskd: %+v", l)
	}
	if got := refusal("DroppedNeedle", "409 Conflict", []byte(`{"error":{"code":"STALE","message":"stale revision"}}`)); got != "DroppedNeedle refused it: stale revision" {
		t.Fatalf("refusal %q", got)
	}
}

// Without slskd, SABnzbd or Navidrome, only what is there is connected.
func TestDroppedNeedleAlone(t *testing.T) {
	w, _, _, _ := needleWirer(t)
	for _, id := range []string{"slskd", "sabnzbd", "prowlarr", "navidrome"} {
		delete(w.Apps, id)
	}
	links := needleLinks(w.Apply(context.Background(), nil))
	if len(links) != 3 {
		t.Fatalf("links %v", links)
	}
}
