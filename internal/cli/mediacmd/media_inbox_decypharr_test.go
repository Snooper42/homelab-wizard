package mediacmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// An album Decypharr is still downloading, or gave up on, is never filed:
// its songs carry their final names from the first byte. A finished one is
// free; and while Decypharr can't say, its whole folder waits.
func TestInboxLeavesUnfinishedAlbumsToDecypharr(t *testing.T) {
	answer := `[
		{"name":"Artist - Done (2020) [FLAC]","state":"pausedUP","progress":1},
		{"name":"Artist - Half (2021) [FLAC]","state":"downloading","progress":0.4},
		{"name":"Artist - Queued","state":"queuedDL","progress":0},
		{"name":"Artist - Vol. 2","state":"error","progress":0.7},
		{"name":"../../etc","state":"downloading","progress":0}]`
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer dtoken" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/v2/torrents/info" || r.URL.Query().Get("category") != "music" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	a := &wiring.App{ID: "decypharr", Name: "Decypharr", URL: srv.URL}
	env := map[string]string{"DECYPHARR_API_TOKEN": "dtoken", "DOWNLOADS_ROOT": "/dl"}
	music := filepath.FromSlash("/dl/music")
	held := func(a *wiring.App) map[string]string {
		out := map[string]string{}
		for _, h := range decypharrHolds(context.Background(), a, env, t.TempDir(), "/home/me") {
			out[h.Path] = h.Why
		}
		return out
	}

	got := held(a)
	want := map[string]string{
		filepath.Join(music, "Artist - Half (2021) [FLAC]"): "still downloading in Decypharr",
		filepath.Join(music, "Artist - Queued"):             "still downloading in Decypharr",
		filepath.Join(music, "Artist - Vol. 2"):             "Decypharr couldn't finish it",
		filepath.Join(music, "Artist - Vol"):                "Decypharr couldn't finish it",
	}
	if len(got) != len(want) {
		t.Fatalf("held %v, want %v", got, want)
	}
	for p, why := range want {
		if got[p] != why {
			t.Errorf("%s: %q, want %q", p, got[p], why)
		}
	}

	whole := func(name string, got map[string]string, says string) {
		t.Helper()
		if len(got) != 1 || !strings.Contains(got[music], says) || strings.Contains(got[music], "dtoken") {
			t.Errorf("%s: %v, want the whole music folder held, saying %q", name, got, says)
		}
	}
	whole("stopped", held(nil), "isn't running")
	status = http.StatusInternalServerError
	whole("an error", held(a), "500")
	status, answer = http.StatusOK, "<html>"
	whole("not a list", held(a), "couldn't be read")
	env["DECYPHARR_API_TOKEN"] = "wrong"
	whole("a wrong token", held(a), "401")
	delete(env, "DECYPHARR_API_TOKEN")
	whole("no token", held(a), "token")
	env["DECYPHARR_API_TOKEN"] = "dtoken"
	srv.Close()
	whole("gone", held(a), "isn't answering")
}

// Decypharr stopped holds the music folder only where Lidarr sends it
// albums: without Lidarr, or without Decypharr, nothing there is its.
func TestInboxHoldsMusicOnlyForLidarrsDecypharr(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	ctr := func(service string) docker.FakeContainer {
		return docker.FakeContainer{Name: "homelab_media_automation-" + service + "-1", Image: "x", Project: "homelab_media_automation", Service: service}
	}
	env := map[string]string{"DOWNLOADS_ROOT": "/dl"}
	for _, tc := range []struct {
		name string
		ctrs []docker.FakeContainer
		held bool
	}{
		{"both", []docker.FakeContainer{ctr("decypharr"), ctr("lidarr")}, true},
		{"no Lidarr", []docker.FakeContainer{ctr("decypharr")}, false},
		{"no Decypharr", []docker.FakeContainer{ctr("lidarr")}, false},
	} {
		clitest.FakeDocker(t, tc.ctrs)
		if err := h.inboxTorrents(context.Background(), env); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(media.TorrentsPath(root))
		if !tc.held {
			if !os.IsNotExist(err) {
				t.Errorf("%s: nothing should be held, got %s (%v)", tc.name, data, err)
			}
			continue
		}
		var got torrentHolds
		if err != nil || json.Unmarshal(data, &got) != nil || len(got.Held) != 1 || got.Held[0].Path != filepath.FromSlash("/dl/music") {
			t.Errorf("%s: the music folder isn't held: %s (%v)", tc.name, data, err)
		}
	}
}

// OrbStack quit while an album came in: Docker can't say Decypharr is here,
// and half a song looks whole, so the music folder waits all the same.
func TestInboxHoldsMusicWhileDockerIsDown(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir()) // no docker to ask
	env := map[string]string{"DOWNLOADS_ROOT": "/dl"}
	sweep := func() string {
		t.Helper()
		if err := h.inboxTorrents(context.Background(), env); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(media.TorrentsPath(root))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := sweep(); got != "" {
		t.Errorf("held with neither app ever here: %s", got)
	}
	apps := wiring.AppsFrom(h.Catalog, func(string) bool { return true }, h.EnvMap(), HomeDir())
	settings := func(id, file string) {
		t.Helper()
		if err := os.MkdirAll(apps[id].ConfigDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(apps[id].ConfigDir, file), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	settings("decypharr", "config.json")
	if got := sweep(); got != "" {
		t.Errorf("held without Lidarr: %s", got)
	}
	settings("lidarr", "config.xml")
	var got torrentHolds
	if data := sweep(); json.Unmarshal([]byte(data), &got) != nil || len(got.Held) != 1 || got.Held[0].Path != filepath.FromSlash("/dl/music") {
		t.Errorf("the music folder isn't held: %s", data)
	}
}
