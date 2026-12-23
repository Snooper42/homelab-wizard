package wiring

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// fakeDecypharr serves GET and POST /api/config as Decypharr v2.7 does
// with sign-in on: a Bearer token, and a POST laid over the settings, key
// by key; and GET and PUT /api/repair/config, a PUT replacing it whole.
// posts counts each key sent.
func fakeDecypharr(t *testing.T, token string, cfg map[string]any) (url string, posts map[string]int, mu *sync.Mutex) {
	t.Helper()
	posts, mu = map[string]int{}, &sync.Mutex{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/api/repair/config" { // replaced whole by a PUT
			if r.Method == http.MethodPut {
				var body map[string]any
				json.NewDecoder(r.Body).Decode(&body)
				cfg["repair"] = body
				posts["repair"]++
			}
			json.NewEncoder(w).Encode(cfg["repair"])
			return
		}
		if r.URL.Path != "/api/config" {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPost {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "Invalid request body", http.StatusBadRequest)
				return
			}
			for k, v := range body {
				cfg[k] = v
				posts[k]++
			}
			w.Write([]byte(`{"status":"success","restarted":false}`))
			return
		}
		json.NewEncoder(w).Encode(cfg)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, posts, mu
}

func arrEntry(cfg map[string]any, name string) map[string]any {
	list, _ := cfg["arrs"].([]any)
	for _, a := range list {
		if m, _ := a.(map[string]any); m["name"] == name {
			return m
		}
	}
	return nil
}

// Sonarr and Radarr send their grabs to Decypharr first, signed in with
// their own address and key, which Decypharr knows them by; qBittorrent
// stays, ranked after it, and keeps its own address. Another app in
// Decypharr is sent back as it was. A second run changes nothing, and
// never rewrites the link files.
func TestDecypharrIsTheFirstDownloadClient(t *testing.T) {
	sonarrURL, sonarr := fakeArr(t, "skey", map[string][]resource{
		"downloadclient": {template("QBittorrent", "host", "port", "username", "password", "tvCategory")},
	})
	radarrURL, radarr := fakeArr(t, "rkey", map[string][]resource{
		"downloadclient": {template("QBittorrent", "host", "port", "username", "password", "movieCategory")},
	})
	// qBittorrent, set up before Decypharr came, at rank 1.
	qb := template("QBittorrent", "host", "port", "username", "password", "tvCategory")
	qb["id"], qb["name"], qb["priority"] = float64(1), "qBittorrent", float64(1)
	setFieldOf(qb, "host", "gluetun")
	setFieldOf(qb, "port", float64(8082))
	sonarr["downloadclient"] = append(sonarr["downloadclient"], qb)

	cfg := map[string]any{
		"app_url": "https://decypharr.example.net",
		"arrs":    []any{map[string]any{"name": "lidarr", "host": "http://lidarr:8686", "token": "lkey", "skip_repair": true}},
	}
	dxURL, posts, mu := fakeDecypharr(t, "dtoken", cfg)
	downloads := t.TempDir()
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")},
			"radarr":    {ID: "radarr", Name: "Radarr", URL: radarrURL, Internal: "http://radarr:7878", ConfigDir: configDir(t, "rkey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dxURL, Internal: "http://decypharr:8282", Household: "https://decypharr.example.net"},
		},
		Env:  map[string]string{"DECYPHARR_API_TOKEN": "dtoken", "DOWNLOADS_ROOT": downloads},
		Wait: time.Second,
	}
	got := linkStates(w.Apply(context.Background(), nil))
	if l := got["Decypharr is the first download client for Sonarr"]; l.State != "done" || l.Detail != "qBittorrent second" {
		t.Fatalf("sonarr: %+v", l)
	}
	if l := got["Decypharr is the first download client for Radarr"]; l.State != "done" || l.Detail != "" {
		t.Fatalf("radarr: %+v", l)
	}
	if l := got["Decypharr's links open at https://decypharr.example.net"]; l.State != "already" {
		t.Fatalf("app_url: %+v", l)
	}

	mu.Lock()
	for _, c := range []struct{ name, host, token string }{{"sonarr", "http://sonarr:8989", "skey"}, {"radarr", "http://radarr:7878", "rkey"}} {
		a := arrEntry(cfg, c.name)
		if a == nil || a["host"] != c.host || a["token"] != c.token || a["download_uncached"] != true || a["source"] != "manual" {
			t.Fatalf("%s in Decypharr: %+v", c.name, a)
		}
	}
	if a := arrEntry(cfg, "lidarr"); a == nil || a["token"] != "lkey" || a["skip_repair"] != true || a["download_uncached"] != nil {
		t.Fatalf("lidarr in Decypharr changed: %+v", a)
	}
	if posts["app_url"] != 0 {
		t.Fatalf("app_url sent though it was right: %v", posts)
	}
	if cfg["folder_naming"] != "filename_no_ext" {
		t.Fatalf("folder naming %v: the links' folders aren't where Sonarr looks", cfg["folder_naming"])
	}
	mu.Unlock()

	// Each files the links itself: Decypharr's /downloads/<category>/ is
	// its /downloads/strm/.
	for app, m := range map[string]map[string][]resource{"sonarr": sonarr, "radarr": radarr} {
		rp := m["remotepathmapping"]
		if len(rp) != 1 || rp[0]["host"] != "decypharr" || rp[0]["remotePath"] != "/downloads/"+app+"/" || rp[0]["localPath"] != "/downloads/strm/" {
			t.Fatalf("%s's path mapping: %+v", app, rp)
		}
	}

	var dx, qbit resource
	for _, r := range sonarr["downloadclient"] {
		switch r["name"] {
		case "Decypharr":
			dx = r
		case "qBittorrent":
			qbit = r
		}
	}
	if dx == nil || field(dx, "host") != "decypharr" || field(dx, "port") != float64(8282) || field(dx, "username") != "http://sonarr:8989" ||
		field(dx, "password") != "skey" || field(dx, "tvCategory") != "sonarr" || dx["priority"] != float64(1) || dx["enable"] != true ||
		dx["removeCompletedDownloads"] != false {
		t.Fatalf("Decypharr in Sonarr: %+v", dx)
	}
	if qbit == nil || qbit["priority"] != float64(2) || field(qbit, "host") != "gluetun" {
		t.Fatalf("qBittorrent in Sonarr: %+v", qbit)
	}
	if rd := radarr["downloadclient"]; len(rd) != 1 || field(rd[0], "movieCategory") != "radarr" || field(rd[0], "username") != "http://radarr:7878" {
		t.Fatalf("Radarr's download clients: %+v", rd)
	}
	for _, cat := range []string{"sonarr", "radarr"} {
		if fi, err := os.Stat(filepath.Join(downloads, cat)); err != nil || !fi.IsDir() {
			t.Fatalf("%s's downloads folder: %v", cat, err)
		}
	}

	mu.Lock()
	before := posts["arrs"]
	mu.Unlock()
	for _, l := range w.Apply(context.Background(), nil) {
		if strings.Contains(l.Text, "Decypharr") && l.State != "already" {
			t.Fatalf("second run: %+v", l)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if posts["arrs"] != before || posts["app_url"] != 0 || posts["folder_naming"] != 1 {
		t.Fatalf("second run sent Decypharr settings: %v", posts)
	}
	if len(sonarr["remotepathmapping"]) != 1 || len(radarr["remotepathmapping"]) != 1 || len(sonarr["downloadclient"]) != 2 {
		t.Fatalf("second run added again: %d, %d mappings, %d clients", len(sonarr["remotepathmapping"]), len(radarr["remotepathmapping"]), len(sonarr["downloadclient"]))
	}
}

// A Decypharr added by hand, removing finished grabs and with its links'
// folder mapped elsewhere, is corrected: removing the entry would stop the
// filed link playing.
func TestDecypharrAddedByHandKeepsItsGrabs(t *testing.T) {
	sonarrURL, sonarr := fakeArr(t, "skey", nil)
	dx := template("QBittorrent", "host", "port", "username", "password", "tvCategory")
	dx["id"], dx["name"], dx["priority"], dx["removeCompletedDownloads"] = float64(1), "Decypharr", float64(1), true
	for f, v := range map[string]any{"host": "decypharr", "port": float64(8282), "username": "http://sonarr:8989", "password": "skey", "tvCategory": "sonarr"} {
		setFieldOf(dx, f, v)
	}
	sonarr["downloadclient"] = []resource{dx}
	sonarr["remotepathmapping"] = []resource{{"id": float64(1), "host": "decypharr", "remotePath": "/downloads/sonarr/", "localPath": "/tv/"}}
	cfg := map[string]any{"folder_naming": "filename_no_ext", "arrs": []any{map[string]any{
		"name": "sonarr", "host": "http://sonarr:8989", "token": "skey", "download_uncached": true, "source": "manual",
		"skip_repair": false, "selected_debrid": "",
	}}}
	dxURL, posts, mu := fakeDecypharr(t, "dtoken", cfg)
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dxURL},
		},
		Env:  map[string]string{"DECYPHARR_API_TOKEN": "dtoken"},
		Wait: time.Second,
	}
	if l := linkStates(w.Apply(context.Background(), nil))["Decypharr is the first download client for Sonarr"]; l.State != "done" {
		t.Fatalf("%+v", l)
	}
	if got := sonarr["downloadclient"]; len(got) != 1 || got[0]["removeCompletedDownloads"] != false {
		t.Fatalf("Decypharr's client: %+v", got)
	}
	if rp := sonarr["remotepathmapping"]; len(rp) != 1 || rp[0]["localPath"] != "/downloads/strm/" {
		t.Fatalf("mapping: %+v", rp)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(posts) != 0 {
		t.Fatalf("Decypharr's settings were right, yet sent: %v", posts)
	}
}

// With qBittorrent also running, the qBittorrent step corrects its own
// client and leaves Decypharr's alone, though both are QBittorrent ones.
func TestQbittorrentStepLeavesDecypharrsClient(t *testing.T) {
	sonarrURL, sonarr := fakeArr(t, "skey", map[string][]resource{
		"downloadclient": {template("QBittorrent", "host", "port", "username", "password", "tvCategory")},
	})
	dx := template("QBittorrent", "host", "port", "username", "password", "tvCategory")
	dx["id"], dx["name"], dx["priority"] = float64(1), "Decypharr", float64(1)
	setFieldOf(dx, "host", "decypharr")
	setFieldOf(dx, "port", float64(8282))
	sonarr["downloadclient"] = append(sonarr["downloadclient"], dx)
	qbitURL, _, _ := fakeQbit(t, "pw")
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":      {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")},
			"qbittorrent": {ID: "qbittorrent", Name: "qBittorrent", URL: qbitURL, Internal: "http://gluetun:8082"},
		},
		Env:  map[string]string{"QBITTORRENT_PASSWORD": "pw"},
		Wait: time.Second,
	}
	if l := linkStates(w.Apply(context.Background(), nil))["qBittorrent is the download client for Sonarr"]; l.State != "done" {
		t.Fatalf("qbit: %+v", l)
	}
	if len(sonarr["downloadclient"]) != 2 {
		t.Fatalf("clients: %+v", sonarr["downloadclient"])
	}
	for _, r := range sonarr["downloadclient"] {
		if r["name"] == "Decypharr" && (field(r, "host") != "decypharr" || field(r, "port") != float64(8282)) {
			t.Fatalf("Decypharr's client was changed: %+v", r)
		}
		if r["name"] == "qBittorrent" && field(r, "host") != "gluetun" {
			t.Fatalf("qBittorrent's client: %+v", r)
		}
	}
}

// A new household address moves the link files, once: the next run finds
// it right and sends nothing.
func TestDecypharrLinksFollowTheHouseholdAddress(t *testing.T) {
	cfg := map[string]any{"app_url": "http://localhost:8283"}
	dxURL, posts, mu := fakeDecypharr(t, "dtoken", cfg)
	w := &Wirer{
		Apps: map[string]App{"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dxURL, Household: "https://mac.tail1234.ts.net:8283"}},
		Env:  map[string]string{"DECYPHARR_API_TOKEN": "dtoken"},
		Wait: time.Second,
	}
	const text = "Decypharr's links open at https://mac.tail1234.ts.net:8283"
	if l := linkStates(w.Apply(context.Background(), nil))[text]; l.State != "done" || l.Detail != "was http://localhost:8283" {
		t.Fatalf("first run: %+v", l)
	}
	if l := linkStates(w.Apply(context.Background(), nil))[text]; l.State != "already" {
		t.Fatalf("second run: %+v", l)
	}
	mu.Lock()
	defer mu.Unlock()
	if posts["app_url"] != 1 || cfg["app_url"] != "https://mac.tail1234.ts.net:8283" {
		t.Fatalf("app_url sent %d times, now %v", posts["app_url"], cfg["app_url"])
	}
}

// Without the sign-in token, or with one Decypharr turns down, the links
// wait on a person, in words; nothing is sent to Sonarr.
func TestDecypharrNeedsItsSignInToken(t *testing.T) {
	for _, tc := range []struct{ token, want string }{
		{"", errDecypharrNoSignIn.Error()},
		{"wrong", "Decypharr turned down the sign-in token in Sign-in details"},
	} {
		sonarrURL, sonarr := fakeArr(t, "skey", map[string][]resource{
			"downloadclient": {template("QBittorrent", "host", "port", "username", "password", "tvCategory")},
		})
		dxURL, _, _ := fakeDecypharr(t, "dtoken", map[string]any{})
		w := &Wirer{
			Apps: map[string]App{
				"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")},
				"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dxURL, Household: "http://localhost:8283"},
			},
			Env:  map[string]string{"DECYPHARR_API_TOKEN": tc.token},
			Wait: time.Second,
		}
		got := linkStates(w.Apply(context.Background(), nil))
		for _, text := range []string{"Decypharr is the first download client for Sonarr", "Decypharr's links open at http://localhost:8283"} {
			if l := got[text]; l.State != "manual" || l.Detail != tc.want {
				t.Fatalf("token %q, %s: %+v", tc.token, text, l)
			}
		}
		if len(sonarr["downloadclient"]) != 0 {
			t.Fatalf("token %q: Sonarr got a client: %+v", tc.token, sonarr["downloadclient"])
		}
	}
}

// The folder Decypharr names for an app's downloads is made only inside a
// downloads folder that is there: never on a drive that isn't plugged in.
func TestDecypharrFolderNeverOnAMissingDrive(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "Volumes", "Media", "downloads")
	w := &Wirer{Env: map[string]string{"DOWNLOADS_ROOT": gone}}
	w.decypharrFolder("sonarr")
	if _, err := os.Stat(filepath.Dir(gone)); !os.IsNotExist(err) {
		t.Fatalf("made folders on a drive that isn't there: %v", err)
	}
}

// Bazarr stops opening link files (each would stream from TorBox), once.
func TestBazarrLeavesLinkFilesUnopened(t *testing.T) {
	bazarrURL, _, settings := fakeBazarr(t, "bkey")
	settings["general"]["enable_strm_support"], settings["general"]["use_embedded_subs"] = false, true
	bdir := t.TempDir()
	os.MkdirAll(filepath.Join(bdir, "config"), 0o755)
	os.WriteFile(filepath.Join(bdir, "config", "config.yaml"), []byte("auth:\n  apikey: bkey\n"), 0o644)
	dxURL, _, _ := fakeDecypharr(t, "dtoken", map[string]any{})
	w := &Wirer{Apps: map[string]App{
		"bazarr":    {ID: "bazarr", Name: "Bazarr", URL: bazarrURL, ConfigDir: bdir},
		"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dxURL},
	}, Env: map[string]string{"DECYPHARR_API_TOKEN": "dtoken"}, Wait: time.Second}
	const text = "Bazarr leaves link files unopened"
	if l := linkStates(w.Apply(context.Background(), nil))[text]; l.State != "done" {
		t.Fatalf("first run: %+v", l)
	}
	if settings["general"]["enable_strm_support"] != true || settings["general"]["use_embedded_subs"] != false {
		t.Fatalf("bazarr general: %+v", settings["general"])
	}
	if l := linkStates(w.Apply(context.Background(), nil))[text]; l.State != "already" {
		t.Fatalf("second run: %+v", l)
	}
}

// The owner's own Decypharr, started outside the homelab (~/homelab-torbox),
// is never wired: its links and settings are its own until it is moved in.
func TestOwnDecypharrOutsideTheHomelabIsLeftAlone(t *testing.T) {
	c, err := catalog.Load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	project := func(id string) string { a, _ := c.Get(id); return a.Project() }
	ours := func(id string) docker.Container {
		return docker.Container{ID: id + "1", Name: id, Running: true, Image: "x",
			Labels: map[string]string{"com.docker.compose.project": project(id), "com.docker.compose.service": id}}
	}
	theirs := docker.Container{ID: "d1", Name: "decypharr", Running: true, Image: "cy01/blackhole:latest",
		Labels: map[string]string{"com.docker.compose.project": "homelab-torbox", "com.docker.compose.service": "decypharr"}}
	w := New(c, []docker.Container{ours("sonarr"), ours("radarr"), ours("bazarr"), theirs}, map[string]string{"DECYPHARR_API_TOKEN": "t"}, t.TempDir())
	if _, ok := w.Apps["decypharr"]; ok {
		t.Fatal("the Decypharr outside the homelab counts as the homelab's")
	}
	for _, l := range w.Plan() {
		if strings.Contains(l.Text, "Decypharr") || strings.Contains(l.Text, "link files") {
			t.Fatalf("planned for the owner's own Decypharr: %+v", l)
		}
	}
	// The homelab's own one is wired, at the household's address.
	w = New(c, []docker.Container{ours("sonarr"), ours("decypharr")}, map[string]string{"HOMELAB_DOMAIN": "example.net"}, t.TempDir())
	if a := w.Apps["decypharr"]; a.Internal != "http://decypharr:8282" || a.Household != "https://decypharr.example.net" ||
		filepath.Base(a.ConfigDir) != "decypharr" || filepath.Base(filepath.Dir(a.ConfigDir)) != "appdata" {
		t.Fatalf("homelab's Decypharr: %+v", a)
	}
	plan := map[string]bool{}
	for _, l := range w.Plan() {
		plan[l.Text] = true
	}
	if !plan["Decypharr is the first download client for Sonarr"] || !plan["Decypharr's links open at https://decypharr.example.net"] {
		t.Fatalf("plan: %+v", w.Plan())
	}
}

// Sonarr and Radarr keep wanting what the weekly link check has Decypharr
// delete and fetch again, once set; the rest of Media Management is sent
// back with it.
func TestDecypharrAppsKeepLinksFetchedAgainWanted(t *testing.T) {
	sonarrURL, _ := fakeArr(t, "skey", nil)
	dxURL, _, _ := fakeDecypharr(t, "dtoken", map[string]any{})
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dxURL},
		},
		Env:  map[string]string{"DECYPHARR_API_TOKEN": "dtoken"},
		Wait: time.Second,
	}
	const text = "Sonarr keeps a link fetched again wanted"
	if l := linkStates(w.Apply(context.Background(), nil))[text]; l.State != "done" {
		t.Fatalf("first run: %+v", l)
	}
	var mm resource
	if err := w.call(context.Background(), "sonarr", "skey", http.MethodGet, "config/mediamanagement", nil, &mm); err != nil {
		t.Fatal(err)
	}
	if mm["autoUnmonitorPreviouslyDownloadedEpisodes"] != false || mm["id"] != float64(1) || mm["minimumFreeSpaceWhenImporting"] == nil {
		t.Fatalf("media management: %+v", mm)
	}
	if l := linkStates(w.Apply(context.Background(), nil))[text]; l.State != "already" {
		t.Fatalf("second run: %+v", l)
	}
}

// Decypharr takes the token in its own auth.json, not DECYPHARR_API_TOKEN
// (v2.7 drops that one): wiring signs in with auth.json's, whatever .env
// holds (the owner's Mac, Dec 17: every Decypharr step was turned down).
func TestDecypharrTokenFromItsOwnAuthFile(t *testing.T) {
	sonarrURL, sonarr := fakeArr(t, "skey", map[string][]resource{
		"downloadclient": {template("QBittorrent", "host", "port", "username", "password", "tvCategory")},
	})
	dxURL, _, _ := fakeDecypharr(t, "minted-by-decypharr", map[string]any{})
	app := t.TempDir()
	os.WriteFile(filepath.Join(app, "auth.json"), []byte(`{"api_token":"minted-by-decypharr"}`), 0o600)
	for _, env := range []string{"", "a-different-one-in-env"} {
		w := &Wirer{
			Apps: map[string]App{
				"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")},
				"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dxURL, ConfigDir: app},
			},
			Env:  map[string]string{"DECYPHARR_API_TOKEN": env},
			Wait: time.Second,
		}
		if l := linkStates(w.Apply(context.Background(), nil))["Decypharr is the first download client for Sonarr"]; l.State != "done" && l.State != "already" {
			t.Fatalf(".env %q: %+v", env, l)
		}
	}
	if len(sonarr["downloadclient"]) != 1 {
		t.Fatalf("clients: %+v", sonarr["downloadclient"])
	}
}

// Lidarr gets real songs, not links: its grabs ask Decypharr to download
// (Sequential Order), into the folder qBittorrent's albums land in. No path
// mapping, no link settings, and qBittorrent second. Sonarr's grabs still
// ask for links. A second run changes nothing.
func TestLidarrGetsRealSongsFromDecypharr(t *testing.T) {
	fields := func(cat string) resource {
		return template("QBittorrent", "host", "port", "username", "password", cat, "sequentialOrder")
	}
	sonarrURL, sonarr := fakeArr(t, "skey", map[string][]resource{"downloadclient": {fields("tvCategory")}})
	tmpl := fields("musicCategory")
	tmpl["removeCompletedDownloads"] = true
	lidarrURL, lidarr := fakeArr(t, "lkey", map[string][]resource{"downloadclient": {tmpl}})
	qb := fields("musicCategory")
	qb["id"], qb["name"], qb["priority"] = float64(1), "qBittorrent", float64(1)
	setFieldOf(qb, "host", "gluetun")
	lidarr["downloadclient"] = append(lidarr["downloadclient"], qb)

	cfg := map[string]any{"arrs": []any{}}
	dxURL, posts, mu := fakeDecypharr(t, "dtoken", cfg)
	downloads := t.TempDir()
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")},
			"lidarr":    {ID: "lidarr", Name: "Lidarr", URL: lidarrURL, Internal: "http://lidarr:8686", ConfigDir: configDir(t, "lkey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dxURL, Internal: "http://decypharr:8282"},
		},
		Env:  map[string]string{"DECYPHARR_API_TOKEN": "dtoken", "DOWNLOADS_ROOT": downloads},
		Wait: time.Second,
	}
	got := linkStates(w.Apply(context.Background(), nil))
	if l := got["Decypharr is the first download client for Lidarr"]; l.State != "done" || l.Detail != "qBittorrent second" {
		t.Fatalf("lidarr: %+v", l)
	}
	if _, ok := got["Lidarr keeps a link fetched again wanted"]; ok {
		t.Fatal("Lidarr has no links to fetch again")
	}
	client := func(list []resource) resource {
		for _, r := range list {
			if r["name"] == "Decypharr" {
				return r
			}
		}
		return nil
	}
	dx := client(lidarr["downloadclient"])
	if dx == nil || field(dx, "musicCategory") != "music" || field(dx, "sequentialOrder") != true || field(dx, "username") != "http://lidarr:8686" ||
		field(dx, "password") != "lkey" || dx["priority"] != float64(1) || dx["removeCompletedDownloads"] != true {
		t.Fatalf("Decypharr in Lidarr: %+v", dx)
	}
	if s := client(sonarr["downloadclient"]); s == nil || field(s, "sequentialOrder") == true || s["removeCompletedDownloads"] != false {
		t.Fatalf("Sonarr's grabs would fill the drive: %+v", s)
	}
	if len(lidarr["remotepathmapping"]) != 0 {
		t.Fatalf("Lidarr's albums are where Decypharr says: %+v", lidarr["remotepathmapping"])
	}
	mu.Lock()
	if a := arrEntry(cfg, "music"); a == nil || a["host"] != "http://lidarr:8686" || a["token"] != "lkey" || a["download_uncached"] != true {
		t.Fatalf("Lidarr in Decypharr: %+v", a)
	}
	before := posts["arrs"]
	mu.Unlock()
	if fi, err := os.Stat(filepath.Join(downloads, "music")); err != nil || !fi.IsDir() {
		t.Fatalf("the music downloads folder: %v", err)
	}
	for _, l := range w.Apply(context.Background(), nil) {
		if strings.Contains(l.Text, "Decypharr") && l.State != "already" {
			t.Fatalf("second run: %+v", l)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if posts["arrs"] != before {
		t.Fatal("second run sent Decypharr's apps again")
	}

	// Set back by hand to links, which Navidrome can't play: corrected.
	setFieldOf(dx, "sequentialOrder", false)
	mu.Unlock()
	l := linkStates(w.Apply(context.Background(), nil))["Decypharr is the first download client for Lidarr"]
	mu.Lock()
	if l.State != "done" || !strings.Contains(l.Detail, "sequentialOrder") {
		t.Fatalf("not corrected: %+v", l)
	}
}
