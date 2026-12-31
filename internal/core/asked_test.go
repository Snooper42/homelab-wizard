package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/setup"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

func setupStep(ctx context.Context, root, id string) *setup.Step {
	for _, s := range Setup(ctx, root) {
		if s.ID == id {
			return &s
		}
	}
	return nil
}

// While the download apps rest, Setup asks for nothing about them; what was
// wrong as they went to rest, and a qBittorrent outside the VPN, it still says.
func TestSetupWhileTheDownloadAppsRest(t *testing.T) {
	away(t)
	ctx := context.Background()
	root := homelab(t, "")
	at := func(service string) docker.FakeContainer {
		c := running("homelab_media_automation", service)
		c.Running = false
		return c
	}
	withDocker(t, &runner{FakeRunner: &docker.FakeRunner{Containers: []docker.FakeContainer{at("prowlarr"), at("qbittorrent"), at("gluetun")}}})
	if p, s := setupStep(ctx, root, privateStep), setupStep(ctx, root, sitesStep); p != nil || s != nil {
		t.Fatalf("at rest: %+v %+v", p, s)
	}

	indexers := "[]"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/indexer") {
			w.Write([]byte(indexers))
			return
		}
		w.Write([]byte("[]"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>key</ApiKey></Config>"), 0o600)
	apps := map[string]wiring.App{"prowlarr": {ID: "prowlarr", URL: srv.URL, ConfigDir: dir},
		"qbittorrent": {ID: "qbittorrent", Internal: "http://gluetun:8082"}, "gluetun": {ID: "gluetun", ConfigDir: t.TempDir()}}
	rest := []string{"prowlarr", "qbittorrent", "gluetun"}
	NoteBeforeRest(ctx, root, apps, nil, rest)
	if s := setupStep(ctx, root, sitesStep); s == nil || s.State == "done" || s.Title != "No search sites yet" {
		t.Fatalf("none as it went to rest: %+v", s)
	}
	if p := setupStep(ctx, root, privateStep); p == nil || p.State == "done" || !strings.Contains(askPrivate(ctx, root).Said, "hasn't connected") {
		t.Fatalf("the VPN never connected: %+v", p)
	}
	indexers = `[{"id":1,"enable":true}]`
	NoteBeforeRest(ctx, root, apps, nil, []string{"prowlarr"})
	if s := setupStep(ctx, root, sitesStep); s != nil {
		t.Fatalf("a site works, and it rests: %+v", s)
	}

	// Its compose file gives qBittorrent a network of its own: said, running or not, and gone once put right.
	file := filepath.Join(root, "compose", "media-automation.yaml")
	was, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(file, []byte(strings.ReplaceAll(string(was), "network_mode: service:gluetun", "network_mode: bridge")), 0o644)
	if p := setupStep(ctx, root, privateStep); p == nil || p.State == "done" || askPrivate(ctx, root).Said != wiring.OwnNetwork {
		t.Fatalf("a network of its own, at rest: %+v", p)
	}
	os.WriteFile(file, was, 0o644)
	if p := setupStep(ctx, root, privateStep); p != nil {
		t.Fatalf("put right: %+v", p)
	}

	// qBittorrent up without its VPN: said, unless the VPN was stopped on purpose.
	withDocker(t, &runner{FakeRunner: &docker.FakeRunner{Containers: []docker.FakeContainer{running("homelab_media_automation", "qbittorrent"), at("gluetun")}}})
	if p := setupStep(ctx, root, privateStep); p == nil || p.State == "done" || !strings.Contains(askPrivate(ctx, root).Said, "VPN isn't running") {
		t.Fatalf("no VPN: %+v", p)
	}
	if err := stopped.Update(stopped.Path(root), func(r stopped.Record) bool { r["gluetun"] = stopped.Stop{Why: "tidy"}; return true }); err != nil {
		t.Fatal(err)
	}
	if p := setupStep(ctx, root, privateStep); p != nil {
		t.Fatalf("the VPN rests: %+v", p)
	}
}

// "No search sites yet" is only for a Prowlarr that said there are none.
func TestSearchSitesTitles(t *testing.T) {
	for want, s := range map[string]wiring.SearchSites{
		"No search sites yet":       {Read: true},
		"Search sites are off":      {Read: true, Off: true},
		"Search sites don't answer": {Read: true, On: 2},
		"A search site works":       {Read: true, On: 2, Working: 1},
	} {
		if a := sitesAsked(s); a.Title != want || a.Done != (s.Working > 0) {
			t.Errorf("%+v: %+v, want %q", s, a, want)
		}
	}
}
