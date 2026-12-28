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
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Seerr leaves the search to the homelab only while the homelab can do it.
func TestLinksBestGivesSeerrItsSearchBack(t *testing.T) {
	waits := map[string]bool{}
	seerr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/settings/"), "/")[0]
		if r.Method == http.MethodPut {
			var s struct {
				Wait bool `json:"preventSearch"`
			}
			json.NewDecoder(r.Body).Decode(&s)
			waits[app] = s.Wait
			return
		}
		json.NewEncoder(w).Encode([]map[string]any{{"id": 0, "preventSearch": waits[app]}})
	}))
	defer seerr.Close()
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"total":0,"torrents":[]}`))
	}))
	defer dx.Close()
	su, _ := url.Parse(seerr.URL)
	du, _ := url.Parse(dx.URL)
	decypharr := docker.FakeContainer{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"}
	seer := docker.FakeContainer{Name: "homelab_media_automation-seerr-1", Image: "ghcr.io/seerr-team/seerr:latest", Running: true, Project: "homelab_media_automation", Service: "seerr"}
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+du.Port(), "SEERR_PORT="+su.Port(), "DECYPHARR_API_TOKEN=dtok", "TORBOX_API_KEY=tkey")
	conf := filepath.Join(root, "data", "appdata", "seerr")
	os.MkdirAll(conf, 0o755)
	os.WriteFile(filepath.Join(conf, "settings.json"), []byte(`{"main":{"apiKey":"k"},"public":{"initialized":true}}`), 0o600)
	for _, step := range []struct {
		say  string
		up   []docker.FakeContainer
		args []string
		wait bool
	}{
		{"turned on", []docker.FakeContainer{decypharr, seer}, []string{"best", "--on"}, true},
		{"Decypharr gone", []docker.FakeContainer{seer}, []string{"best"}, false},
		{"Decypharr back", []docker.FakeContainer{decypharr, seer}, []string{"best"}, true},
		{"turned off, Seerr stopped", []docker.FakeContainer{decypharr}, []string{"best", "--off"}, true},
		{"Seerr back", []docker.FakeContainer{decypharr, seer}, []string{"file"}, false},
	} {
		clitest.FakeDocker(t, step.up)
		if out, code := homelabCmd(t, root, "", append([]string{"links"}, step.args...)...); code != 0 || waits["radarr"] != step.wait || waits["sonarr"] != step.wait {
			t.Fatalf("%s: Seerr waits %v (exit %d):\n%s", step.say, waits, code, out)
		}
	}
}

// homelab links best, from off to a requested film filed and Jellyfin told.
func TestLinksBest(t *testing.T) {
	const hash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	var sent, told []string
	serve := func(h http.HandlerFunc) string {
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		u, _ := url.Parse(srv.URL)
		return u.Port()
	}
	// One old download Radarr fails on each time: what's asked for is looked for all the same.
	const broken = `{"info_hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","category":"radarr","is_complete":true,"content_path":"/downloads/radarr/Old"}`
	radarr := serve(func(w http.ResponseWriter, r *http.Request) {
		switch p := strings.TrimPrefix(r.URL.Path, "/api/v3/"); {
		case p == "history" && strings.HasPrefix(r.URL.Query().Get("downloadId"), "AAAA"):
			http.Error(w, "{}", http.StatusInternalServerError)
		case p == "movie":
			w.Write([]byte(`[{"id":7,"title":"Film","monitored":true,"isAvailable":true}]`))
		case p == "movie/7":
			w.Write([]byte(`{"id":7,"runtime":100,"path":"/movies/Film (2002)"}`))
		case p == "downloadclient":
			w.Write([]byte(`[{"id":5,"enable":true,"implementation":"QBittorrent","fields":[{"name":"host","value":"decypharr"}]}]`))
		case p == "release" && r.Method == http.MethodGet:
			w.Write([]byte(`[{"guid":"g","indexerId":2,"protocol":"torrent","title":"Film","infoHash":"` + hash + `","mappedMovieId":7,"quality":{"quality":{"name":"Remux-2160p","resolution":2160}}}]`))
		case p == "release":
			b, _ := io.ReadAll(r.Body)
			sent = append(sent, string(b))
			w.Write([]byte(`{}`))
		case p == "history":
			if len(sent) > 0 {
				w.Write([]byte(`{"records":[{"eventType":"downloadFolderImported"}]}`))
				return
			}
			w.Write([]byte(`{}`))
		default:
			w.Write([]byte(`{}`))
		}
	})
	dx := serve(func(w http.ResponseWriter, _ *http.Request) {
		if len(sent) == 0 {
			w.Write([]byte(`{"total":1,"torrents":[` + broken + `]}`))
			return
		}
		w.Write([]byte(`{"total":2,"torrents":[` + broken + `,{"info_hash":"` + hash + `","category":"radarr","is_complete":true,"content_path":"/downloads/radarr/Film"}]}`))
	})
	jellyfin := serve(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Items" { // its films and shows, matched to Radarr's and Sonarr's
			io.WriteString(w, `{"Items":[]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		told = append(told, r.URL.Path+" "+string(b))
		if r.Header.Get("Authorization") != `MediaBrowser Token="jkey"` {
			t.Errorf("signed in with %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusNoContent)
	})
	torbox := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"success":true,"data":{"` + hash + `":{}}}`))
	}))
	defer torbox.Close()
	api, wait, poll := linkscmd.TorBoxAPI, linkscmd.FileWait, linkscmd.FilePoll
	linkscmd.TorBoxAPI, linkscmd.FileWait, linkscmd.FilePoll = torbox.URL, 5*time.Second, 10*time.Millisecond
	t.Cleanup(func() { linkscmd.TorBoxAPI, linkscmd.FileWait, linkscmd.FilePoll = api, wait, poll })

	movies := t.TempDir()
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
		{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Running: true, Project: "homelab_media_automation", Service: "radarr",
			Mounts: []docker.Mount{{Type: "bind", Source: movies, Target: "/movies"}}},
	})
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+dx, "RADARR_PORT="+radarr, "JELLYFIN_PORT="+jellyfin, "DECYPHARR_API_TOKEN=dtok", "JELLYFIN_API_KEY=jkey", "TORBOX_API_KEY=tkey")
	conf := filepath.Join(root, "data", "appdata", "radarr")
	os.MkdirAll(conf, 0o755)
	os.WriteFile(filepath.Join(conf, "config.xml"), []byte("<Config><ApiKey>rakey</ApiKey></Config>"), 0o600)

	if out, code := homelabCmd(t, root, "", "links", "best"); code != 0 || !strings.Contains(out, "off") || len(sent) != 0 {
		t.Fatalf("it doesn't start off (exit %d): %s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "links", "best", "--again"); code == 0 || wiring.Asked(wiring.BestPath(root)) {
		t.Fatalf("looked again while off: %s", out)
	}
	if out, code := homelabCmd(t, root, "", "links", "best", "--on", "--off"); code == 0 {
		t.Fatalf("took both: %s", out)
	}
	if out, code := homelabCmd(t, root, "", "links", "best", "--on"); code != 0 || !wiring.LoadBest(wiring.BestPath(root)).On || len(sent) != 0 {
		t.Fatalf("on (exit %d): %s", code, out)
	}
	out, code := homelabCmd(t, root, "", "--json", "links", "best")
	if code != 0 || len(sent) != 1 || !strings.Contains(sent[0], `"downloadClientId":5`) {
		t.Fatalf("sent %q (exit %d): %s", sent, code, out)
	}
	var line struct {
		Data linkscmd.BestData `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &line); err != nil || line.Data != (linkscmd.BestData{On: true, Wanted: 1, Looked: 1, Sent: 1}) {
		t.Errorf("said %s (%v)", out, err)
	}
	wantPath, _ := json.Marshal(filepath.Join(movies, "Film (2002)"))
	if len(told) != 1 || !strings.HasPrefix(told[0], "/Library/Media/Updated ") || !strings.Contains(told[0], string(wantPath)) {
		t.Errorf("Jellyfin was told %q", told)
	}
	if _, ok := wiring.LoadFiled(wiring.FiledPath(root)).Done[strings.ToUpper(hash)]; !ok {
		t.Error("the round ended before it was filed")
	}
	out, code = homelabCmd(t, root, "", "--json", "links", "best", "--status")
	line.Data = linkscmd.BestData{}
	if err := json.Unmarshal([]byte(out), &line); err != nil || code != 0 || line.Data.Status == nil || !line.Data.Status.Key || len(line.Data.Status.Done) != 1 || line.Data.Status.Done[0].Name != "Film" || len(sent) != 1 {
		t.Errorf("the status (exit %d): %s", code, out)
	}
	if strings.Contains(out, "tkey") || strings.Contains(out, "jkey") {
		t.Errorf("a key was shown: %s", out)
	}
	if out, code := homelabCmd(t, root, "", "links", "best", "--again"); code != 0 || !wiring.Asked(wiring.BestPath(root)) {
		t.Errorf("look again (exit %d): %s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "links", "best"); code != 0 || wiring.Asked(wiring.BestPath(root)) {
		t.Errorf("the round didn't take the ask (exit %d): %s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "links", "best", "--off"); code != 0 || wiring.LoadBest(wiring.BestPath(root)).On {
		t.Fatalf("off (exit %d): %s", code, out)
	}
}
