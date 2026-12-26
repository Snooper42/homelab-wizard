package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/links"
)

// Two releases' hashes, as TorBox and the link files give them.
const linkKept, linkDropped = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

// homelab links asks the homelab's own Decypharr how its links stand, in
// words and as --json; homelab links check reads every link file in
// Sonarr's and Radarr's library folders (in a throwaway container, the
// folders read-only) and compares them with TorBox's list, a preview first;
// with --apply it keeps the result and has the app that filed a link TorBox
// dropped delete it and search again. With none running it says so; one
// started outside the homelab is never asked.
func TestLinks(t *testing.T) {
	var asked atomic.Int32
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Header.Get("Authorization") != "Bearer dtok" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/api/torrents" && r.URL.Query().Get("state") == "downloading":
			w.Write([]byte(`{"torrents":[],"total":2}`))
		case r.URL.Path == "/api/torrents":
			w.Write([]byte(`{"torrents":[],"total":0}`))
		default:
			http.Error(w, "the check doesn't ask Decypharr", http.StatusTeapot)
		}
	}))
	defer dx.Close()
	tb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tbkey" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		if r.URL.Query().Get("offset") != "0" {
			w.Write([]byte(`{"success":true,"data":[]}`))
			return
		}
		w.Write([]byte(`{"success":true,"data":[{"hash":"` + linkKept + `","download_present":true},{"hash":"` + linkDropped + `","download_present":false}]}`))
	}))
	defer tb.Close()
	// Sonarr filed both episodes; Radarr's film is still in TorBox.
	var deleted []string
	var mu sync.Mutex
	sonarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "sokey" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/api/v3/system/status":
			w.Write([]byte(`{}`))
		case r.URL.Path == "/api/v3/series":
			w.Write([]byte(`[{"id":1,"path":"/tv/Show"}]`))
		case r.URL.Path == "/api/v3/episodefile":
			w.Write([]byte(`[{"id":11,"path":"/tv/Show/Season 1/One.strm"},{"id":12,"path":"/tv/Show/Season 1/Two.strm"}]`))
		case r.URL.Path == "/api/v3/episode":
			w.Write([]byte(`[{"id":101,"episodeFileId":11},{"id":102,"episodeFileId":12}]`))
		case r.Method == http.MethodDelete:
			deleted = append(deleted, r.URL.Path)
		case r.URL.Path == "/api/v3/episode/monitor", r.URL.Path == "/api/v3/command":
			w.Write([]byte(`{}`))
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusTeapot)
		}
	}))
	defer sonarr.Close()
	radarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/system/status":
			w.Write([]byte(`{}`))
		case "/api/v3/movie":
			w.Write([]byte(`[{"id":7,"movieFile":{"id":70,"path":"/movies/Film (2020)/Film.strm"}}]`))
		default:
			mu.Lock()
			deleted = append(deleted, "radarr "+r.Method+" "+r.URL.Path)
			mu.Unlock()
		}
	}))
	defer radarr.Close()
	defer func(u string) { linkscmd.TorBoxAPI = u }(linkscmd.TorBoxAPI)
	linkscmd.TorBoxAPI = tb.URL
	u, _ := url.Parse(dx.URL)
	su, _ := url.Parse(sonarr.URL)
	ru, _ := url.Parse(radarr.URL)

	media := t.TempDir()
	link := func(rel, hash string) {
		p := filepath.Join(media, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("http://decypharr.example/stream/"+hash+"/f/x.mkv?s=sig\n"), 0o644)
	}
	link("tv/Show/Season 1/One.strm", linkKept)
	link("tv/Show/Season 1/Two.strm", linkDropped)
	link("tv/Show/Season 1/._Two.strm", linkDropped) // macOS's own, not a link
	link("movies/Film (2020)/Film.strm", linkKept)
	running := []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr:latest", Running: true, Project: "homelab_media_automation", Service: "sonarr",
			Mounts: []docker.Mount{{Type: "bind", Source: filepath.Join(media, "tv"), Target: "/tv"}, {Type: "bind", Source: media, Target: "/downloads"}}},
		{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Running: true, Project: "homelab_media_automation", Service: "radarr",
			Mounts: []docker.Mount{{Type: "bind", Source: filepath.Join(media, "movies"), Target: "/movies"}}},
	}
	env := []string{"DECYPHARR_PORT=" + u.Port(), "SONARR_PORT=" + su.Port(), "RADARR_PORT=" + ru.Port(), "DECYPHARR_API_TOKEN=dtok", "TORBOX_API_KEY=tbkey"}
	arrKeys := func(root string) {
		for app, key := range map[string]string{"sonarr": "sokey", "radarr": "rakey"} {
			dir := filepath.Join(root, "data", "appdata", app)
			os.MkdirAll(dir, 0o755)
			os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>"+key+"</ApiKey></Config>"), 0o600)
		}
	}

	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, env...)
	arrKeys(root)
	for _, args := range [][]string{{"links"}, {"links", "check", "--apply"}} {
		if out, code := homelabCmd(t, root, "", args...); code != 0 || !strings.Contains(out, "Decypharr isn't running in the homelab") {
			t.Fatalf("%v, none running (exit %d):\n%s", args, code, out)
		}
	}
	if out, code := homelabCmd(t, root, "", "links", "file"); code != 0 || strings.TrimSpace(out) != "" {
		t.Fatalf("links file with no Decypharr (exit %d) said:\n%s", code, out)
	}

	calls := clitest.FakeDocker(t, running)
	for _, bad := range []string{"0", "-3"} {
		if out, code := homelabCmd(t, root, "", "links", "check", "--apply", "--max", bad); code == 0 || len(deleted) != 0 {
			t.Fatalf("--max %s was taken (exit %d, %v deleted):\n%s", bad, code, deleted, out)
		}
	}
	out, code := homelabCmd(t, root, "", "links", "check")
	if code != 0 || len(deleted) != 0 || links.LoadReport(links.CheckPath(root)) != nil || !strings.Contains(out, "Preview only") {
		t.Fatalf("a preview changed something (exit %d, %v deleted):\n%s", code, deleted, out)
	}
	log, _ := os.ReadFile(calls)
	if !strings.Contains(string(log), "dst=/tv,readonly") || !strings.Contains(string(log), "dst=/movies,readonly") || strings.Contains(string(log), "dst=/downloads") ||
		!strings.Contains(string(log), "--network none") {
		t.Fatalf("the library wasn't read with only its folders, read-only and offline:\n%s", log)
	}
	if out, code = homelabCmd(t, root, "", "links", "check", "--apply", "--max", "30"); code != 0 || strings.Join(deleted, " ") != "/api/v3/episodefile/12" {
		t.Fatalf("--apply (exit %d) deleted %v, not the linkDropped episode alone:\n%s", code, deleted, out)
	}
	if r := links.LoadReport(links.CheckPath(root)); r == nil || r.Links != 3 || r.Playing != 2 || r.Broken != 1 || r.Refetched != 1 || r.Held != "" {
		t.Fatalf("linkKept: %+v", r)
	}

	// Resting, as they mostly do at 05:00, Sonarr and Radarr still say where the library is: never an empty one.
	resting := append([]docker.FakeContainer{}, running...)
	resting[1].Running, resting[2].Running = false, false
	clitest.FakeDocker(t, resting)
	if out, code = homelabCmd(t, root, "", "links", "check"); code != 0 || !regexp.MustCompile(`Playing\s+2`).MatchString(out) || !regexp.MustCompile(`Broken\s+1`).MatchString(out) {
		t.Fatalf("with Sonarr and Radarr resting (exit %d):\n%s", code, out)
	}
	clitest.FakeDocker(t, running)

	// No TorBox key: the check says so, and reads nothing.
	nokey, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+u.Port(), "DECYPHARR_API_TOKEN=dtok")
	if out, code := homelabCmd(t, nokey, "", "links", "check"); code == 0 || !strings.Contains(out, "no TorBox key") {
		t.Fatalf("without a TorBox key (exit %d):\n%s", code, out)
	}

	out, code = homelabCmd(t, root, "", "--json", "links")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var line struct {
		Type string `json:"type"`
		Data struct {
			Installed bool          `json:"installed"`
			Links     *links.Status `json:"links"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &line); err != nil {
		t.Fatalf("not one JSON line: %v\n%s", err, out)
	}
	st := line.Data.Links
	if line.Type != "links" || !line.Data.Installed || st == nil || !st.Reached || st.Playing != 2 || st.Broken != 1 || st.Refetching != 1 || st.Fetching != 2 ||
		!st.CheckOn || st.CheckedAt == nil || st.NextCheck == nil || st.Words != "1 fetching again" || st.Warn {
		t.Fatalf("--json: %+v\n%s", st, out)
	}
	if strings.Contains(out, "dtok") || strings.Contains(out, "tbkey") {
		t.Fatalf("a key in the output:\n%s", out)
	}

	// With no token in .env, Decypharr's own auth.json is used (v2.7 drops
	// DECYPHARR_API_TOKEN; its API takes the one it minted).
	own, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+u.Port(), "TORBOX_API_KEY=tbkey")
	app := filepath.Join(own, "data", "appdata", "decypharr")
	os.MkdirAll(app, 0o755)
	os.WriteFile(filepath.Join(app, "auth.json"), []byte(`{"api_token":"dtok"}`), 0o600)
	if out, code = homelabCmd(t, own, "", "--json", "links"); code != 0 || !strings.Contains(out, `"reached":true`) {
		t.Fatalf("with the token only in auth.json (exit %d):\n%s", code, out)
	}

	// The owner's own Decypharr, from ~/homelab-torbox, isn't the homelab's.
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "decypharr", Image: "cy01/blackhole:latest", Running: true, Project: "homelab-torbox", Service: "decypharr"},
	})
	before := asked.Load()
	for _, args := range [][]string{{"links"}, {"links", "check", "--apply"}} {
		if out, code = homelabCmd(t, root, "", args...); code != 0 || !strings.Contains(out, "isn't running in the homelab") || asked.Load() != before {
			t.Fatalf("%v: a Decypharr outside the homelab was asked (exit %d, %d calls):\n%s", args, code, asked.Load()-before, out)
		}
	}
}
