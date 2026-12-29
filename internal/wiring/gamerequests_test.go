package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const gameDat = `clrmamepro (
	name "Nintendo - Game Boy"
)

game (
	name "Tetris (World) (Rev 1)"
	rom ( name "Tetris (World) (Rev 1).gb" size 1 )
)
game (
	name "Tetris (Japan)"
	rom ( name "Tetris (Japan).gb" size 1 )
)
game (
	name "Kirby (Europe)"
	rom ( name "Kirby (Europe).gb" size 1 )
)
game (
	name "Kirby (USA, Europe) (Beta)"
	rom ( name "beta" size 1 )
)
game (
	name "Kirby (USA, Europe)"
	rom ( name "Kirby (USA, Europe).gb" size 1 )
)
game (
	name "Only in Japan (Japan)"
	rom ( name "x" size 1 )
)
game (
	name "Action Replay (USA)"
	rom ( name "x" size 1 )
)
`

// One English release of each game stays, the best region's; betas, cheat
// discs and other languages go; the list's own head stays, or ROMarrNG can't
// tell the console.
func TestAGameListIsOneEntryAGame(t *testing.T) {
	got, n := slimGameList(gameDat)
	if n != 2 || !strings.HasPrefix(got, "clrmamepro (\n\tname \"Nintendo - Game Boy\"\n)\n") {
		t.Fatalf("%d games:\n%s", n, got)
	}
	for _, want := range []string{`"Kirby (USA, Europe).gb"`, `"Tetris (World) (Rev 1).gb"`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s", want)
		}
	}
	for _, gone := range []string{"Japan", "Beta", "beta", "Replay", "Kirby (Europe)"} {
		if strings.Contains(got, gone) {
			t.Errorf("%s stayed", gone)
		}
	}
	if strings.Count(got, "(") != strings.Count(got, ")") {
		t.Error("an entry was cut")
	}
	if _, n := slimGameList("<html>not a list</html>"); n != 0 {
		t.Error("a page that is no list")
	}
}

type fakeGames struct {
	cfg                    map[string]any
	libs, sites, clients   []map[string]any
	software, main, people map[string]any
	dir                    string // SeerrNG's settings folder
	saves                  []string
}

func (f *fakeGames) serve(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	var b map[string]any
	if r.Method != http.MethodGet {
		json.NewDecoder(r.Body).Decode(&b)
		f.saves = append(f.saves, r.Method+" "+p)
	}
	items := func(l *[]map[string]any) {
		if r.Method == http.MethodPost {
			b["id"], b["ok"] = fmt.Sprint(len(*l)), true
			*l = append(*l, b)
		}
		out := []map[string]any{}
		for _, i := range *l {
			c := map[string]any{}
			for k, v := range i {
				if k != "password" && k != "api_key" {
					c[k] = v
				}
			}
			out = append(out, c)
		}
		json.NewEncoder(w).Encode(map[string]any{"items": out})
	}
	key := r.Header.Get("X-Api-Key")
	switch {
	case key == "romkey" && p == "config":
		for k, v := range b {
			f.cfg[k] = v
		}
		json.NewEncoder(w).Encode(f.cfg)
	case key == "romkey" && p == "library":
		items(&f.libs)
	case key == "romkey" && p == "indexer":
		items(&f.sites)
	case key == "romkey" && p == "downloadclient":
		items(&f.clients)
	case key == "romkey" && strings.HasPrefix(p, "downloadclient/"):
		b["id"], b["ok"] = "0", true
		f.clients[0] = b
	case key == "arrkey" && p == "system/status":
		fmt.Fprint(w, `{}`)
	case key == "arrkey" && p == "indexer":
		fmt.Fprint(w, `[{"id":1}]`)
	case key == "pagekey" && p == "settings/software-acquisition":
		if r.Method == http.MethodPut {
			f.software = b
			f.write()
		}
		out := map[string]any{}
		for k, v := range f.software {
			out[k] = v
		}
		if rom, ok := out["romarr"].(map[string]any); ok {
			out["romarr"] = map[string]any{"hostname": rom["hostname"], "port": rom["port"], "apiKey": "[REDACTED]"}
		}
		json.NewEncoder(w).Encode(out)
	case key == "pagekey" && p == "settings/main":
		for k, v := range b {
			f.main[k] = v
		}
		json.NewEncoder(w).Encode(f.main)
	case key == "pagekey" && p == "user" && r.Method == http.MethodPut:
		f.people = b
	case key == "pagekey" && p == "user":
		fmt.Fprintf(w, `{"results":[{"id":1,"permissions":2},{"id":2,"permissions":%d},{"id":3,"permissions":0}]}`, int64(bookPermissions))
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeGames) write() {
	data, _ := json.Marshal(map[string]any{"main": map[string]any{"apiKey": "pagekey"}, "public": map[string]any{"initialized": true}, "softwareAcquisition": f.software})
	os.WriteFile(filepath.Join(f.dir, "settings.json"), data, 0o600)
}

func gameHome(t *testing.T) (*fakeGames, *Wirer) {
	t.Helper()
	f := &fakeGames{cfg: map[string]any{"dat_path": ""}, dir: t.TempDir(), software: map[string]any{},
		main: map[string]any{"applicationTitle": "Books", "defaultPermissions": int64(bookPermissions),
			"enabledMediaCategories": map[string]any{"movie": false, "ebook": true, "retro": false}}}
	f.write()
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	lists := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "Wii") {
			http.Error(w, "gone", http.StatusNotFound) // one that can't be fetched doesn't stop the rest
			return
		}
		fmt.Fprint(w, gameDat)
	}))
	was := gameListsURL
	gameListsURL = lists.URL + "/"
	t.Cleanup(func() { gameListsURL = was; srv.Close(); lists.Close() })
	w := &Wirer{
		Apps: map[string]App{
			"romarrng":    {ID: "romarrng", Name: "ROMarrNG", URL: srv.URL, Internal: "http://romarrng:6868", ConfigDir: t.TempDir()},
			"seerrng":     {ID: "seerrng", Name: "SeerrNG", URL: srv.URL, ConfigDir: f.dir},
			"prowlarr":    {ID: "prowlarr", Name: "Prowlarr", URL: srv.URL, Internal: "http://prowlarr:9696", ConfigDir: configDir(t, "arrkey")},
			"qbittorrent": {ID: "qbittorrent", Name: "qBittorrent", URL: srv.URL, Internal: "http://gluetun:8082"},
		},
		Env:  map[string]string{"DOWNLOADS_ROOT": t.TempDir(), "ROMARRNG_API_KEY": "romkey", "ROMARRNG_SEERR_KEY": "askkey", "QBITTORRENT_PASSWORD": "pw"},
		Wait: time.Second, keys: map[string]string{}, notUp: map[string]error{},
	}
	return f, w
}

func gameRun(t *testing.T, w *Wirer) map[string]string {
	t.Helper()
	w.keys, w.notUp = map[string]string{}, map[string]error{}
	got := map[string]string{}
	for _, s := range w.gameSteps() {
		state, detail, err := s.do(context.Background())
		if err != nil {
			state = "failed: " + err.Error()
		}
		got[s.text] = strings.TrimSuffix(state+" "+detail, " ")
	}
	return got
}

// One run sets it up: lists on its own disk, one folder in downloads (never
// Games), Prowlarr and qBittorrent, and games on SeerrNG's page for people who
// already ask for books. A second changes nothing, and what the household
// turned off since stays off.
func TestGameRequestsAreSetUpOnce(t *testing.T) {
	f, w := gameHome(t)
	for s, state := range gameRun(t, w) {
		if state != "done" {
			t.Errorf("%s: %s", s, state)
		}
	}
	if len(f.libs) != 1 || f.libs[0]["path"] != "/downloads/romarrng" {
		t.Errorf("files games in: %v", f.libs)
	}
	if f.cfg["dat_path"] != "/config/dats" || f.cfg["import_require_verified"] != false || f.cfg["retain_downloads_after_import"] != false {
		t.Errorf("config: %v", f.cfg)
	}
	dats, _ := os.ReadDir(filepath.Join(w.Apps["romarrng"].ConfigDir, "dats"))
	if len(dats) != len(gameLists)-1 {
		t.Errorf("%d lists", len(dats))
	}
	if c := f.clients; len(c) != 1 || c[0]["host"] != "gluetun" || c[0]["port"] != float64(8082) || c[0]["category"] != RomarrRaw || c[0]["username"] != "admin" {
		t.Errorf("qBittorrent: %v", c)
	}
	if on := f.main["enabledMediaCategories"].(map[string]any); on["retro"] != true || on["movie"] != false || on["ebook"] != true || f.main["applicationTitle"] != "Requests" {
		t.Errorf("the page: %v", f.main)
	}
	if f.main["defaultPermissions"] != float64(gamePermissions) || fmt.Sprint(f.people["ids"]) != "[2]" {
		t.Errorf("who may ask: %v, %v", f.main["defaultPermissions"], f.people)
	}
	if g := f.software["emulationSystemGroups"].(map[string]any); g["gb"] != "retro" || len(g) != len(gameLists) || w.gamePageKey() != "askkey" {
		t.Errorf("consoles: %v", g)
	}

	f.main["enabledMediaCategories"].(map[string]any)["retro"] = false
	f.saves = nil
	gameRun(t, w) // the list that was missing is tried again, and still is
	if len(f.saves) != 0 {
		t.Errorf("a second run changed: %v", f.saves)
	}

	w.Env["ROMARRNG_SEERR_KEY"], f.clients[0]["ok"] = "newkey", false
	got := gameRun(t, w)
	if got["SeerrNG sends game requests to ROMarrNG"] != "done" || w.gamePageKey() != "newkey" || f.main["enabledMediaCategories"].(map[string]any)["retro"] != false {
		t.Errorf("a changed key: %v, %v", got, f.main)
	}
	if got["qBittorrent is the download client for ROMarrNG"] != "done" || len(f.clients) != 1 {
		t.Errorf("a sign-in that stopped working: %v, %v", got, f.clients)
	}
}

// With no internet at the first run it says the lists are missing; later its
// old copies do.
func TestGameListsSurviveBeingOffline(t *testing.T) {
	_, w := gameHome(t)
	up := gameListsURL
	gameListsURL = "http://127.0.0.1:1/"
	const s = "ROMarrNG knows the games of each console"
	if got := gameRun(t, w)[s]; !strings.Contains(got, "couldn't be fetched") {
		t.Errorf("offline: %s", got)
	}
	gameListsURL = up
	gameRun(t, w)
	dir := filepath.Join(w.Apps["romarrng"].ConfigDir, "dats")
	list, _ := os.ReadDir(dir)
	old := time.Now().Add(-gameListsAge - time.Hour)
	for _, l := range list {
		os.Chtimes(filepath.Join(dir, l.Name()), old, old)
	}
	gameListsURL = "http://127.0.0.1:1/"
	if got := gameRun(t, w)[s]; got != "already" {
		t.Errorf("offline with old lists: %s", got)
	}
	if now, _ := os.ReadDir(dir); len(now) != len(list) {
		t.Errorf("%d lists left of %d", len(now), len(list))
	}
}

// Without its keys, or SeerrNG signed in, it says what to do.
func TestGameRequestsSayWhatIsMissing(t *testing.T) {
	f, w := gameHome(t)
	delete(w.Env, "QBITTORRENT_PASSWORD")
	os.WriteFile(filepath.Join(f.dir, "settings.json"), []byte(`{"main":{"apiKey":"pagekey"}}`), 0o600)
	got := gameRun(t, w)
	if !strings.Contains(got["SeerrNG sends game requests to ROMarrNG"], "manual open SeerrNG and sign in") || !strings.HasPrefix(got["qBittorrent is the download client for ROMarrNG"], "manual") {
		t.Errorf("%v", got)
	}
	w.Env["ROMARRNG_API_KEY"] = ""
	if got := gameRun(t, w)["ROMarrNG leaves finished downloads for Library"]; !strings.Contains(got, "ROMARRNG_API_KEY") {
		t.Errorf("no key: %s", got)
	}
}

// The lists are written in ROMarrNG's own folder only: a link there to a file
// elsewhere is replaced or refused, and that file stays as it is.
func TestGameListsStayInTheirFolder(t *testing.T) {
	_, w := gameHome(t)
	outside := filepath.Join(t.TempDir(), "theirs")
	if err := os.WriteFile(outside, []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.Apps["romarrng"].ConfigDir, "dats")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, l := range gameLists {
		for _, end := range []string{".dat", ".dat.part"} {
			if err := os.Symlink(outside, filepath.Join(dir, l.name+end)); err != nil {
				t.Skipf("no links here: %v", err)
			}
		}
	}
	old := time.Now().Add(-gameListsAge - time.Hour)
	if err := os.Chtimes(outside, old, old); err != nil {
		t.Fatal(err)
	}
	gameRun(t, w)
	if data, _ := os.ReadFile(outside); string(data) != "theirs" {
		t.Errorf("the file elsewhere now starts %.40q", data)
	}

	// The lists' folder itself is a link elsewhere.
	_, w = gameHome(t)
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(w.Apps["romarrng"].ConfigDir, "dats")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if got := gameRun(t, w)["ROMarrNG knows the games of each console"]; !strings.HasPrefix(got, "failed") {
		t.Errorf("lists in a folder elsewhere: %s", got)
	}
	if all, _ := os.ReadDir(other); len(all) != 0 {
		t.Errorf("%d files written elsewhere", len(all))
	}
}
