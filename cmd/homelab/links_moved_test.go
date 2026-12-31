package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/links"
)

// homelab links file, on a homelab with a new address: every link of the library opens there afterwards, whichever way
// it was filed, those in Decypharr's own folder are left to it, and no signature is said or on a command line.
func TestLinksOpenAtTheNewAddress(t *testing.T) {
	const secret, was = "made-up-secret", "http://links.invalid"
	serve := func(h http.HandlerFunc) string {
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		u, _ := url.Parse(srv.URL)
		return u.Port()
	}
	drive := t.TempDir()
	link := func(base, file, name string) string {
		s, _ := links.Sign(base+"/stream/"+linkKept+"/"+file+"/"+name, secret)
		return s
	}
	const film, theirs = "movies/It's 100% $(x) (2020)/Film.strm", "downloads/strm/Show/One.strm"
	files := map[string]string{
		theirs:              link(was, "f1", "x.mkv"),
		"tv/Show/One.strm":  link(was, "f1", "x.mkv"), // which that one was filed as
		"tv/Show/Two.strm":  link(was, "f2", "x.mkv"), // signed by us
		film:                link(was, "letgo", "x.mkv") + "&amp;n=1",
		"tv/Show/Live.strm": "http://tv.example.org/live/1.ts",
	}
	old := time.Now().Add(-48 * time.Hour)
	for p, body := range files {
		p = filepath.Join(drive, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body+"\n"), 0o640); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	first := func(p string) string {
		b, _ := os.ReadFile(filepath.Join(drive, p))
		line, _, _ := strings.Cut(string(b), "\n")
		return line
	}
	dx := serve(func(w http.ResponseWriter, r *http.Request) {
		_, how := links.Sign("http://x"+r.URL.String(), secret)
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"):
			io.WriteString(w, `{"total":0,"torrents":[]}`)
		case how != links.Right:
			w.WriteHeader(http.StatusUnauthorized)
		case strings.Contains(r.URL.Path, "/letgo/"), strings.Contains(r.URL.Path, strings.Repeat("0", 40)):
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Header().Set("Content-Type", "video/x-matroska")
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader("a film"))
		}
	})
	arr := serve(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{}`) })
	t.Setenv("FAKE_LIBRARY", drive)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr:latest", Running: true, Project: "homelab_media_automation", Service: "sonarr",
			Mounts: []docker.Mount{{Type: "bind", Source: filepath.Join(drive, "tv"), Target: "/tv"}}},
		{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Running: true, Project: "homelab_media_automation", Service: "radarr",
			Mounts: []docker.Mount{{Type: "bind", Source: filepath.Join(drive, "movies"), Target: "/movies"}}},
	})
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+dx, "SONARR_PORT="+arr, "RADARR_PORT="+arr, "DECYPHARR_API_TOKEN=dtok")
	for _, app := range []string{"sonarr", "radarr"} {
		dir := filepath.Join(root, "data", "appdata", app)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>key</ApiKey></Config>"), 0o600)
	}
	conf := filepath.Join(root, "data", "appdata", "decypharr")
	os.MkdirAll(conf, 0o755)
	now := "http://localhost:" + dx
	os.WriteFile(filepath.Join(conf, decypharrconf.Path), []byte(`{"app_url":"`+now+`","enable_webdav_auth":true,"strm":{"secret":"`+secret+`"}}`), 0o600)

	before, err := os.Stat(filepath.Join(drive, film))
	if err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "links", "file")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for p, want := range map[string]string{
		"tv/Show/One.strm": link(now, "f1", "x.mkv"), "tv/Show/Two.strm": link(now, "f2", "x.mkv"),
		film: link(now, "letgo", "x.mkv") + "&amp;n=1", "tv/Show/Live.strm": files["tv/Show/Live.strm"], theirs: files[theirs],
	} {
		if first(p) != want {
			t.Errorf("%s isn't as it should be", p)
		}
	}
	if fi, err := os.Stat(filepath.Join(drive, film)); err != nil || fi.Mode() != before.Mode() { // 0640, or what Windows makes of it
		t.Errorf("the film's link: %v, %v, was %v", fi, err, before.Mode())
	}
	done, _ := history.List(root, history.Filter{App: "decypharr"})
	activity := fmt.Sprint(done)
	if len(done) != 1 || !strings.Contains(activity, "3 links open at the new address") {
		t.Errorf("Activity says: %s", activity)
	}
	log, _ := os.ReadFile(calls)
	kept, _ := os.ReadFile(filepath.Join(root, "data", "links-address.json"))
	_, sig, _ := strings.Cut(files[theirs], "s=")
	if said := out + string(log) + activity + string(kept); strings.Contains(said, secret) || strings.Contains(said, sig) {
		t.Error("a secret or a signature was said, kept or on a command line")
	}
}
