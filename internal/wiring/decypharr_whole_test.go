package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// holdApp is Sonarr or Radarr as far as its download clients go (DownloadClientProvider.cs, TagService.cs and
// ProviderControllerBase.cs): the tags, the bulk change, and which client a title without tags gets.
type holdApp struct {
	clients []map[string]any
	tags    []map[string]any
	other   []string // any other change it was asked for
	bulk    int
}

func (a *holdApp) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v3/") {
	case "GET system/status":
		fmt.Fprint(rw, "{}")
	case "GET downloadclient":
		_ = json.NewEncoder(rw).Encode(a.clients)
	case "GET tag":
		_ = json.NewEncoder(rw).Encode(a.tags)
	case "POST tag":
		var t map[string]any
		_ = json.NewDecoder(r.Body).Decode(&t)
		t["id"] = float64(len(a.tags) + 3)
		a.tags = append(a.tags, t)
		rw.WriteHeader(http.StatusCreated)
		fmt.Fprint(rw, t["id"])
	case "PUT downloadclient/bulk":
		var b struct {
			IDs   []float64 `json:"ids"`
			Tags  []float64 `json:"tags"`
			Apply string    `json:"applyTags"`
		}
		if json.NewDecoder(r.Body).Decode(&b) != nil || len(b.IDs) == 0 || b.Apply != "add" && b.Apply != "remove" {
			http.Error(rw, "bad", http.StatusBadRequest)
			return
		}
		a.bulk++
		for _, c := range a.clients {
			if !slices.Contains(b.IDs, c["id"].(float64)) {
				continue
			}
			tags := slices.DeleteFunc(slices.Clone(c["tags"].([]float64)), func(t float64) bool { return slices.Contains(b.Tags, t) })
			if b.Apply == "add" {
				tags = append(tags, b.Tags...)
			}
			c["tags"] = tags
		}
		fmt.Fprint(rw, "[]")
	default:
		a.other = append(a.other, r.Method+" "+r.URL.Path)
		http.NotFound(rw, r)
	}
}

// gets is the clients a torrent and a Usenet release for a title with no tags could go to.
func (a *holdApp) gets() string {
	var out []string
	for _, c := range a.clients {
		if c["enable"] == true && len(c["tags"].([]float64)) == 0 {
			out = append(out, c["name"].(string))
		}
	}
	return strings.Join(out, " ")
}

func holdSonarr(t *testing.T) (*holdApp, *Wirer) {
	t.Helper()
	client := func(id float64, name, impl, host string, tags ...float64) map[string]any {
		return map[string]any{"id": id, "name": name, "implementation": impl, "enable": true, "tags": append([]float64{}, tags...),
			"fields": []map[string]any{{"name": "host", "value": host}, {"name": "password", "value": "********"}}}
	}
	a := &holdApp{tags: []map[string]any{{"id": float64(1), "label": "mine"}}, clients: []map[string]any{
		client(1, "Decypharr", "QBittorrent", "decypharr"), client(2, "qBittorrent", "QBittorrent", "gluetun"),
		client(3, "SABnzbd", "Sabnzbd", "sabnzbd"), client(4, "Second", "QBittorrent", "elsewhere", 1), client(5, "Hers", "Transmission", "box")}}
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>k</ApiKey></Config>"), 0o600); err != nil {
		t.Fatal(err)
	}
	return a, &Wirer{Apps: map[string]App{"sonarr": {ID: "sonarr", Name: "Sonarr", URL: srv.URL, ConfigDir: dir}}}
}

func TestHoldWhole(t *testing.T) {
	a, w := holdSonarr(t)
	hold := func(on, changes bool) {
		t.Helper()
		if changed, err := w.HoldWhole(context.Background(), "sonarr", on); err != nil || changed != changes {
			t.Fatalf("hold %v: changed %v, %v", on, changed, err)
		}
	}
	hold(false, false)
	if len(a.tags) != 1 {
		t.Fatalf("a tag made with nothing to hold: %v", a.tags)
	}
	hold(true, true)
	if got := a.gets(); got != "Decypharr Hers" {
		t.Errorf("held, a title with no tags could go to %q", got)
	}
	if got := fmt.Sprint(a.clients[3]["tags"]); got != "[1 4]" {
		t.Errorf("the one with a tag of its own has %s", got)
	}
	hold(true, false) // again: nothing to change
	hold(false, true)
	if got := a.gets(); got != "Decypharr qBittorrent SABnzbd Hers" {
		t.Errorf("let go, a title with no tags could go to %q", got)
	}
	if got := fmt.Sprint(a.clients[3]["tags"]); got != "[1]" {
		t.Errorf("its own tag is %s", got)
	}
	// The one tag is used again, and nothing but tags was ever changed: what is downloading goes on.
	hold(true, true)
	if len(a.tags) != 2 || a.bulk != 3 || len(a.other) != 0 {
		t.Errorf("tags %v, %d changes, others %v", a.tags, a.bulk, a.other)
	}
	for _, c := range a.clients {
		if c["enable"] != true {
			t.Errorf("%v was turned off", c["name"])
		}
	}
	// Decypharr turned off in the app: there is no other way in, so none is held.
	a.clients[0]["enable"] = false
	hold(true, true)
	if got := a.gets(); got != "qBittorrent SABnzbd Hers" {
		t.Errorf("without Decypharr, a title with no tags could go to %q", got)
	}
}

func TestHoldWholeSaysWhatWentWrong(t *testing.T) {
	a, w := holdSonarr(t)
	a.clients[1]["id"] = float64(2)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			http.Error(rw, "no", http.StatusInternalServerError)
			return
		}
		a.ServeHTTP(rw, r)
	}))
	defer srv.Close()
	app := w.Apps["sonarr"]
	app.URL = srv.URL
	w.Apps["sonarr"] = app
	if _, err := w.HoldWhole(context.Background(), "sonarr", true); err == nil {
		t.Error("a change Sonarr refused wasn't said")
	}
}

func TestStatusSaysTheDriveIsLow(t *testing.T) {
	b := Best{On: true, Titles: map[string]BestTry{"film-1": {App: "radarr", Name: "A", Why: WhyNotReady}, "film-2": {App: "radarr", Name: "B", Why: WhyNone}}}
	b.DriveLow()
	got := b.Status(true).Status.Waiting
	if len(got) != 2 || got[0].Why != WhyDriveLow || got[1].Why != WhyNone {
		t.Errorf("waiting: %+v", got)
	}
}
