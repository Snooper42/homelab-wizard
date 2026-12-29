package main

import (
	"encoding/json"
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
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Many films asked for at once: one round goes through them all, not waiting for the first to be filed, and Jellyfin
// hears of one that an earlier round sent (or Radarr found by itself) too.
func TestLinksBestGoesOnWithManyAskedFor(t *testing.T) {
	const films = 8
	hash := func(i int) string { return fmt.Sprintf("%040d", i) }
	early := strings.Repeat("e", 40) // came before this round
	var sent []string
	var told strings.Builder
	serve := func(h http.HandlerFunc) string {
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		u, _ := url.Parse(srv.URL)
		return u.Port()
	}
	var finish bool // whether what is sent comes
	radarr := serve(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var id int
		switch p := strings.TrimPrefix(r.URL.Path, "/api/v3/"); {
		case p == "movie":
			var all []string
			for i := 1; i <= films; i++ {
				all = append(all, fmt.Sprintf(`{"id":%d,"title":"Film %d","monitored":true,"isAvailable":true}`, i, i))
			}
			fmt.Fprintf(w, "[%s]", strings.Join(all, ","))
		case strings.HasPrefix(p, "movie/"):
			fmt.Sscanf(p, "movie/%d", &id)
			fmt.Fprintf(w, `{"id":%d,"runtime":100,"path":"/movies/Film %d"}`, id, id)
		case p == "downloadclient":
			w.Write([]byte(`[{"id":5,"enable":true,"implementation":"QBittorrent","fields":[{"name":"host","value":"decypharr"}]}]`))
		case p == "release" && r.Method == http.MethodGet:
			fmt.Sscan(q.Get("movieId"), &id)
			fmt.Fprintf(w, `[{"guid":"g%d","indexerId":2,"protocol":"torrent","title":"Film","infoHash":"%s","mappedMovieId":%d,"quality":{"quality":{"name":"Remux-2160p","resolution":2160}}}]`, id, hash(id), id)
		case p == "release":
			b, _ := io.ReadAll(r.Body)
			sent = append(sent, string(b))
			w.Write([]byte(`{}`))
		case p == "history" && strings.EqualFold(q.Get("downloadId"), early):
			w.Write([]byte(`{"records":[{"eventType":"downloadFolderImported","movieId":99}]}`))
		case p == "history" && finish && q.Get("downloadId") != "":
			w.Write([]byte(`{"records":[{"eventType":"downloadFolderImported"}]}`))
		default:
			w.Write([]byte(`{}`))
		}
	})
	dx := serve(func(w http.ResponseWriter, _ *http.Request) {
		all := []string{`{"info_hash":"` + early + `","category":"radarr","is_complete":true,"content_path":"/downloads/radarr/Early"}`}
		for i := 1; i <= len(sent) && finish; i++ {
			all = append(all, `{"info_hash":"`+hash(i)+`","category":"radarr","is_complete":true,"content_path":"/downloads/radarr/F"}`)
		}
		fmt.Fprintf(w, `{"total":%d,"torrents":[%s]}`, len(all), strings.Join(all, ","))
	})
	jellyfin := serve(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Items" { // its films and shows, matched to Radarr's and Sonarr's
			io.WriteString(w, `{"Items":[]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		told.Write(b)
		w.WriteHeader(http.StatusNoContent)
	})
	torbox := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		have := map[string]any{}
		for i := 1; i <= films; i++ {
			have[hash(i)] = struct{}{}
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": have})
	}))
	defer torbox.Close()
	api, wait, poll, every := linkscmd.TorBoxAPI, linkscmd.FileWait, linkscmd.FilePoll, linkscmd.LookEvery
	linkscmd.TorBoxAPI, linkscmd.FileWait, linkscmd.FilePoll, linkscmd.LookEvery = torbox.URL, 50*time.Millisecond, 10*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() {
		linkscmd.TorBoxAPI, linkscmd.FileWait, linkscmd.FilePoll, linkscmd.LookEvery = api, wait, poll, every
	})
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
	if err := wiring.SaveBest(wiring.BestPath(root), wiring.Best{On: true, Round: 1}); err != nil {
		t.Fatal(err)
	}

	// None of it comes yet: all are sent all the same, and the one from before is shown.
	out, code := homelabCmd(t, root, "", "--json", "links", "best")
	var line struct {
		Data linkscmd.BestData `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &line); err != nil || code != 0 || line.Data != (linkscmd.BestData{On: true, Wanted: films, Looked: films, Sent: films}) || len(sent) != films {
		t.Fatalf("sent %d (exit %d, %v): %s", len(sent), code, err, out)
	}
	has := func(film int) bool {
		p, _ := json.Marshal(filepath.Join(movies, fmt.Sprintf("Film %d", film)))
		return strings.Contains(told.String(), string(p))
	}
	if !has(99) || has(1) {
		t.Errorf("Jellyfin was told %s", told.String())
	}
	// They come after that round: the next one, which sends nothing, says so.
	finish = true
	if out, code := homelabCmd(t, root, "", "links", "best"); code != 0 || len(sent) != films {
		t.Fatalf("the next round sent %d (exit %d): %s", len(sent), code, out)
	}
	if !has(1) || !has(films) {
		t.Errorf("what came later wasn't told: %s", told.String())
	}
}
