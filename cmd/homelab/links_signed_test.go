package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/links"
)

// homelab links file, on a homelab from before links were checked: each is signed again, Jellyfin is told of it, and
// the check goes on once Jellyfin has them all and nothing plays. No secret or signature is said, or on a command line.
func TestLinksAreCheckedBeforeTheyPlay(t *testing.T) {
	const secret = "made-up-secret"
	serve := func(h http.HandlerFunc) string {
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		u, _ := url.Parse(srv.URL)
		return u.Port()
	}
	library := t.TempDir()
	at := "http://decypharr.example/stream/" + linkKept + "/f1/x.mkv?s="
	right, _ := links.Sign(at, secret)
	files := map[string]string{
		"tv/Show/One.strm": at + "old\n", "tv/Show/Two.strm": right + "\n", "movies/Film (2020)/Film.strm": at + "old&amp;n=1\n",
	}
	for p, body := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(library, p)), 0o755)
		os.WriteFile(filepath.Join(library, p), []byte(body), 0o644)
	}
	first := func(p string) string {
		b, _ := os.ReadFile(filepath.Join(library, p))
		line, _, _ := strings.Cut(string(b), "\n")
		return line
	}
	conf := ""
	dx := serve(func(w http.ResponseWriter, r *http.Request) {
		set, _ := decypharrconf.ReadLinks(conf)
		_, how := links.Sign("http://x"+r.URL.String(), secret)
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"):
			w.Write([]byte(`{"total":0,"torrents":[]}`))
		case set.Checked && how != links.Right:
			w.WriteHeader(http.StatusUnauthorized)
		case strings.Contains(r.URL.Path, strings.Repeat("0", 40)):
			w.WriteHeader(http.StatusNotFound)
		}
	})
	var told []string
	jellyfin := serve(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Sessions":
			w.Write([]byte(`[{}]`))
		case "/Items":
			var its []string
			for p := range files {
				a, _ := json.Marshal(first(p))
				its = append(its, `{"MediaSources":[{"Path":`+string(a)+`}]}`)
			}
			io.WriteString(w, `{"Items":[`+strings.Join(its, ",")+`]}`)
		default:
			b, _ := io.ReadAll(r.Body)
			told = append(told, r.URL.Path+" "+string(b))
			w.WriteHeader(http.StatusNoContent)
		}
	})
	arr := serve(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{}`)) })
	t.Setenv("FAKE_LIBRARY", library)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr:latest", Running: true, Project: "homelab_media_automation", Service: "sonarr",
			Mounts: []docker.Mount{{Type: "bind", Source: filepath.Join(library, "tv"), Target: "/tv"}}},
		{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Running: true, Project: "homelab_media_automation", Service: "radarr",
			Mounts: []docker.Mount{{Type: "bind", Source: filepath.Join(library, "movies"), Target: "/movies"}}},
	})
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+dx, "SONARR_PORT="+arr, "RADARR_PORT="+arr, "JELLYFIN_PORT="+jellyfin, "JELLYFIN_API_KEY=jkey", "DECYPHARR_API_TOKEN=dtok")
	for _, app := range []string{"sonarr", "radarr"} {
		dir := filepath.Join(root, "data", "appdata", app)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>key</ApiKey></Config>"), 0o600)
	}
	conf = filepath.Join(root, "data", "appdata", "decypharr")
	os.MkdirAll(conf, 0o755)
	os.WriteFile(filepath.Join(conf, decypharrconf.Path), []byte(`{"app_url":"http://decypharr.example","port":"8282","strm":{"secret":"`+secret+`"}}`), 0o600)

	out, code := homelabCmd(t, root, "", "links", "file")
	if set, err := decypharrconf.ReadLinks(conf); code != 0 || err != nil || !set.Checked {
		t.Fatalf("not checked (exit %d, %v):\n%s", code, err, out)
	}
	if first("tv/Show/One.strm") != right || first("tv/Show/Two.strm") != right || first("movies/Film (2020)/Film.strm") != right+"&amp;n=1" {
		t.Error("a link isn't signed as it should be")
	}
	show, _ := json.Marshal(filepath.Join(library, "tv", "Show"))
	film, _ := json.Marshal(filepath.Join(library, "movies", "Film (2020)"))
	if len(told) != 1 || !strings.Contains(told[0], string(show)) || !strings.Contains(told[0], string(film)) {
		t.Errorf("Jellyfin was told %q", told)
	}
	log, _ := os.ReadFile(calls)
	_, sig, _ := strings.Cut(right, "s=")
	said := out + string(log)
	for _, name := range []string{"links-signed.json", "history.jsonl"} {
		b, _ := os.ReadFile(filepath.Join(root, "data", name))
		said += string(b)
	}
	if strings.Contains(said, secret) || strings.Contains(said, sig) || strings.Contains(said, "s=old") {
		t.Error("a secret or a signature was said, kept or on a command line")
	}
	if n := strings.Count(string(log), "stop homelab_media_automation-decypharr-1"); n != 1 {
		t.Errorf("Decypharr stopped %d times, want once", n)
	}
	// The next round has nothing to do.
	if out, code := homelabCmd(t, root, "", "links", "file"); code != 0 || len(told) != 1 {
		t.Errorf("again (exit %d, told %d times):\n%s", code, len(told), out)
	}
}
