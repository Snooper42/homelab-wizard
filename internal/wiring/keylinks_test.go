package wiring

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const madeUpKey = "made-up-key-0123"

// An app's key is read from its own folder only: one behind a link that leads
// out is never sent anywhere, and what asks for it says why at once. A link
// that stays inside works.
func TestKeysStayInTheirFolder(t *testing.T) {
	sent := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("X-Api-Key") + r.Header.Get("Authorization"); a != "" {
			sent = a
		}
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(srv.Close)
	seerr := `{"main":{"apiKey":"` + madeUpKey + `"},"public":{"initialized":true}}`
	for _, c := range []struct {
		app, file, holds string
		ask              func(w *Wirer) error
	}{
		{"sonarr", "config.xml", "<Config><ApiKey>" + madeUpKey + "</ApiKey></Config>", func(w *Wirer) error {
			_, err := w.ready(context.Background(), "sonarr")
			return err
		}},
		{"bazarr", "config/config.yaml", "auth:\n  apikey: " + madeUpKey + "\n", func(w *Wirer) error {
			_, _, err := w.bazarrSettings(context.Background())
			return err
		}},
		{"seerr", "settings.json", seerr, func(w *Wirer) error {
			_, _, err := w.seerr(context.Background(), "radarr", "/movies")
			return err
		}},
		{"decypharr", "auth.json", `{"api_token":"` + madeUpKey + `"}`, func(w *Wirer) error {
			return w.decypharrCall(context.Background(), http.MethodGet, "/api/config", nil, nil)
		}},
	} {
		for _, out := range []bool{true, false} {
			dir, elsewhere := t.TempDir(), filepath.Join(t.TempDir(), "theirs")
			at, to := filepath.Join(dir, filepath.FromSlash(c.file)), "kept-beside"
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			real := filepath.Join(filepath.Dir(at), to)
			if out {
				real, to = elsewhere, elsewhere
			}
			if err := os.WriteFile(real, []byte(c.holds), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(to, at); err != nil {
				t.Skipf("no links here: %v", err)
			}
			sent = ""
			w := &Wirer{HTTP: srv.Client(), Env: map[string]string{"DECYPHARR_API_TOKEN": "from-settings"},
				Apps: map[string]App{c.app: {ID: c.app, Name: c.app, URL: srv.URL, ConfigDir: dir}}}
			err := c.ask(w)
			if out && (err == nil || !strings.Contains(err.Error(), "leads out of that folder") || !strings.Contains(err.Error(), c.file) || sent != "") {
				t.Errorf("%s, a link out: %v; sent %q", c.app, err, sent)
			}
			if !out && c.app != "seerr" && (err != nil || !strings.Contains(sent, madeUpKey)) {
				t.Errorf("%s, a link inside: %v; sent %q", c.app, err, sent)
			}
			if !out && err != nil && strings.Contains(err.Error(), "leads out") {
				t.Errorf("%s, a link inside, is refused: %v", c.app, err)
			}
			if c.app == "decypharr" || c.app == "bazarr" {
				continue // bazarr's is the same function as below; Decypharr's isn't in Sign-in details
			}
			if key, err := KeptKey(dir, c.file); out != (err != nil) || out && key != "" || !out && key != madeUpKey {
				t.Errorf("%s in Sign-in details, a link out %v: %q, %v", c.app, out, key, err)
			}
		}
	}
}

// Search sites say why Prowlarr can't be asked, not that it is still starting.
func TestSearchSitesSayAKeyIsElsewhere(t *testing.T) {
	dir, elsewhere := t.TempDir(), filepath.Join(t.TempDir(), "theirs.xml")
	if err := os.WriteFile(elsewhere, []byte("<ApiKey>"+madeUpKey+"</ApiKey>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(dir, "config.xml")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	w := &Wirer{Apps: map[string]App{"prowlarr": {ID: "prowlarr", Name: "Prowlarr", URL: "http://127.0.0.1:1", ConfigDir: dir}}}
	if s := w.SearchSites(context.Background()); !strings.Contains(s.Said, "leads out of that folder") {
		t.Errorf("said %q", s.Said)
	}
}
