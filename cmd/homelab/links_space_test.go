package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// homelab links space, from reading the drive to an emptied recycle bin:
// nothing is swapped unasked, and only Sonarr's own recycle bin is emptied,
// with --apply.
func TestLinksSpace(t *testing.T) {
	bin, radarrBin := "/downloads/recycle", ""
	port := func(h http.HandlerFunc) string {
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		u, _ := url.Parse(srv.URL)
		return u.Port()
	}
	sonarr := port(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/v3/") {
		case "config/mediamanagement":
			w.Write([]byte(`{"id":1,"recycleBin":"` + bin + `","recycleBinCleanupDays":0}`))
		case "series":
			w.Write([]byte(`[{"id":3,"title":"Show","path":"/tv/Show","statistics":{"sizeOnDisk":3000000000}}]`))
		case "episode":
			w.Write([]byte(`[{"id":21,"seasonNumber":2,"episodeNumber":1,"episodeFileId":1}]`))
		case "episodefile":
			w.Write([]byte(`[{"id":1,"path":"/tv/Show/a.mkv","size":3000000000,"quality":{"quality":{"name":"WEBDL-1080p","resolution":1080}}}]`))
		case "wanted/missing", "history", "queue":
			w.Write([]byte(`{"records":[]}`))
		default:
			w.Write([]byte(`[]`))
		}
	})
	radarr := port(func(w http.ResponseWriter, r *http.Request) {
		switch p := strings.TrimPrefix(r.URL.Path, "/api/v3/"); {
		case p == "config/mediamanagement" && radarrBin == "?":
			http.Error(w, "{}", http.StatusInternalServerError)
		case p == "config/mediamanagement":
			w.Write([]byte(`{"id":1,"recycleBin":"` + radarrBin + `"}`))
		case p == "wanted/missing", p == "history", p == "queue":
			w.Write([]byte(`{"records":[]}`))
		default:
			w.Write([]byte(`[]`))
		}
	})
	dx := port(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"total":0,"torrents":[]}`)) })
	ctrs := []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr:latest", Running: true, Project: "homelab_media_automation", Service: "sonarr"},
		{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Running: true, Project: "homelab_media_automation", Service: "radarr"},
	}
	calls := clitest.FakeDocker(t, ctrs)
	t.Setenv("FAKE_DISK", `f 1 /tv/Show/a.mkv\nb 2000000`)
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+dx, "SONARR_PORT="+sonarr, "RADARR_PORT="+radarr, "DECYPHARR_API_TOKEN=dtok", "TORBOX_API_KEY=tkey")
	conf := filepath.Join(root, "data", "appdata", "sonarr")
	os.MkdirAll(conf, 0o755)
	os.WriteFile(filepath.Join(conf, "config.xml"), []byte("<Config><ApiKey>sokey</ApiKey></Config>"), 0o600)
	conf = filepath.Join(root, "data", "appdata", "radarr")
	os.MkdirAll(conf, 0o755)
	os.WriteFile(filepath.Join(conf, "config.xml"), []byte("<Config><ApiKey>rakey</ApiKey></Config>"), 0o600)
	at := wiring.BestPath(root)
	run := func(ok bool, want string, args ...string) {
		t.Helper()
		out, code := homelabCmd(t, root, "", append([]string{"links"}, args...)...)
		if (code == 0) != ok || !strings.Contains(out, want) {
			t.Fatalf("%v (exit %d): %s", args, code, out)
		}
	}
	emptied := func() bool {
		b, _ := os.ReadFile(calls)
		return strings.Contains(string(b), "rm -rf")
	}

	run(false, "off", "space", "--start", "3")
	run(true, "", "best", "--on")
	run(true, "", "best")
	run(true, "Show", "space")
	if b := wiring.LoadBest(at); b.Space.Running() || len(b.Drive) != 1 {
		t.Fatalf("began unasked, or didn't read the drive: %+v", b)
	}
	run(false, "", "space", "--start", "9")
	run(false, "number", "space", "--start", "Show")
	run(false, "one of", "space", "--start", "3", "--stop")
	run(true, "Freeing space: 0 of 1", "space", "--start", "all")
	run(false, "still freeing", "space", "empty", "--apply")
	run(true, `"running":true`, "space", "--json")
	run(true, "", "space", "--stop")
	run(true, "", "best")
	if b := wiring.LoadBest(at); b.Space.Running() {
		t.Fatalf("still running: %+v", b.Space)
	}

	run(true, "--apply deletes it", "space", "empty")
	if emptied() {
		t.Fatal("emptied without --apply")
	}
	for _, not := range []string{"", "/downloads", "/tv"} {
		bin = not
		run(false, "nothing was emptied", "space", "empty", "--apply")
	}
	if emptied() {
		t.Fatal("emptied a folder that isn't Sonarr's recycle bin")
	}
	bin = "/downloads/recycle"
	ctrs[2].Running = false
	calls2 := clitest.FakeDocker(t, ctrs)
	run(false, "Radarr didn't say", "space", "empty", "--apply")
	if b, _ := os.ReadFile(calls2); strings.Contains(string(b), "rm -rf") {
		t.Fatal("emptied with Radarr stopped")
	}
	ctrs[2].Running = true
	calls = clitest.FakeDocker(t, ctrs)
	for _, films := range []string{"/downloads/recycle", "/downloads/recycle/films", "/downloads"} {
		radarrBin = films
		run(false, "same recycle bin", "space", "empty", "--apply")
	}
	radarrBin = "?"
	run(false, "didn't say", "space", "empty", "--apply")
	if emptied() {
		t.Fatal("emptied a folder with Radarr's films in it")
	}
	radarrBin = "/downloads/recycle-films"
	run(true, "Emptied", "space", "empty", "--apply")
	if b, _ := os.ReadFile(calls); !strings.Contains(string(b), "find /downloads/recycle -mindepth 1 -maxdepth 1 -exec rm -rf {} +") {
		t.Errorf("not emptied: %s", b)
	}
}
