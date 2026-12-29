package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// libraryHost is a homelab with Library's engines stubbed (mediaHomelab), served as homelab serve
// serves it, and a token for another computer paired with it that may make changes (a mirror).
type libraryHost struct {
	root, home, calls, token string
	srv                      *httptest.Server
}

func newLibraryHost(t *testing.T, fx pythonFixture) *libraryHost {
	t.Helper()
	clitest.FakeDocker(t, nil)
	root, calls := mediaHomelab(t, fx, "TZ=Europe/Lisbon", "PHONE_COMPANION=true")
	// What homelab serve runs (homelab media …) is this test binary, answering as the CLI.
	t.Setenv(asCLI, "1")
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	store := companion.NewStore(companion.StorePath(root))
	code, err := store.NewPairing("Study PC", true, "")
	if err != nil {
		t.Fatal(err)
	}
	_, token, err := store.Pair(code, "Study PC")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer((&companion.Server{Store: store, Methods: h.ServeCmd().ServedMethods()}).Handler())
	t.Cleanup(srv.Close)
	return &libraryHost{root: root, home: os.Getenv("HOME"), calls: calls, token: token, srv: srv}
}

// libraryAnswer is what the host answers a call: its status, its result (or each line's, for an
// answer in lines), the events among those lines, and what it said went wrong.
type libraryAnswer struct {
	status   int
	result   json.RawMessage
	events   []map[string]any
	err      string
	hostOnly bool
}

// call is one of the desktop app's methods as the mirror sends it (app/mirror.go MirrorCall).
func (l *libraryHost) call(t *testing.T, method string, args ...any) libraryAnswer {
	t.Helper()
	if args == nil {
		args = []any{}
	}
	body, _ := json.Marshal(args)
	req, _ := http.NewRequest(http.MethodPost, l.srv.URL+"/api/call/"+method, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+l.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := libraryAnswer{status: res.StatusCode}
	if strings.HasPrefix(res.Header.Get("Content-Type"), "application/x-ndjson") {
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 64<<10), 16<<20)
		for sc.Scan() {
			var line struct {
				Result json.RawMessage `json:"result"`
				Error  *string         `json:"error"`
				Event  string          `json:"event"`
				Data   map[string]any  `json:"data"`
			}
			if json.Unmarshal(sc.Bytes(), &line) != nil {
				continue
			}
			switch {
			case line.Event == "media:event":
				out.events = append(out.events, line.Data)
			case line.Error != nil:
				out.err = *line.Error
			case line.Event == "":
				out.result = line.Result
			}
		}
		return out
	}
	var b struct {
		Result   json.RawMessage `json:"result"`
		Error    string          `json:"error"`
		HostOnly bool            `json:"hostOnly"`
	}
	_ = json.NewDecoder(res.Body).Decode(&b)
	out.result, out.err, out.hostOnly = b.Result, b.Error, b.HostOnly
	return out
}

// served: the host answered it (not Only on the Mac, not missing), and without an error.
func (a libraryAnswer) served(t *testing.T, method string) {
	t.Helper()
	if a.status != http.StatusOK || a.hostOnly || a.err != "" {
		t.Fatalf("%s from the other computer: %d %q (only on the host %v), want it answered", method, a.status, a.err, a.hostOnly)
	}
}

// Library on the mirror (Homelab Wizard on another computer): each of its methods that only
// reads or makes a change Library can undo is answered by the host, as on the Mac itself.
func TestLibraryWorksFromTheMirror(t *testing.T) {
	l := newLibraryHost(t, pythonFixture{Lines: []string{
		`{"type": "step", "n": 1, "total": 1, "text": "Reading 3 videos"}`,
		`{"type": "ok", "text": "Read them"}`,
		`{"type": "result", "action": "scan", "ok": true, "media": "movies", "files": 3}`,
	}})
	// The host's libraries, where its .env keeps them.
	media0 := filepath.Dir(media.Library(core.Env(l.root), l.home, "music"))
	for _, k := range []string{"music", "movies"} {
		if err := os.MkdirAll(filepath.Join(media0, k, "Someone"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// The screen: its libraries, as the host has them.
	a := l.call(t, "TidyUp")
	a.served(t, "TidyUp")
	var up struct {
		Libraries []struct {
			Kind  string `json:"kind"`
			Found bool   `json:"found"`
		} `json:"libraries"`
		MediaRoot string `json:"mediaRoot"`
	}
	if err := json.Unmarshal(a.result, &up); err != nil || len(up.Libraries) != len(media.Kinds) || up.MediaRoot != media0 {
		t.Fatalf("TidyUp from the other computer: %s (%v), want the host's %d libraries in %s", a.result, err, len(media.Kinds), media0)
	}
	if !up.Libraries[slices.IndexFunc(up.Libraries, func(x struct {
		Kind  string `json:"kind"`
		Found bool   `json:"found"`
	}) bool {
		return x.Kind == "music"
	})].Found {
		t.Errorf("the host's music library should be found: %s", a.result)
	}

	// A job: the engine runs on the host, its events come to the mirror as they come.
	a = l.call(t, "TidyRun", "movies", "scan", []string{}, false)
	a.served(t, "TidyRun")
	if len(a.events) < 3 || a.events[0]["type"] != "step" || a.events[len(a.events)-1]["type"] != "result" {
		t.Errorf("TidyRun's events on the other computer: %v, want the engine's step, ok and result", a.events)
	}
	if c := pythonCalls(t, l.calls); len(c) != 1 || !slices.Contains(anyStrings(c[0]["args"]), "scan") {
		t.Errorf("the engine on the host should have run the scan once: %v", c)
	}

	// Its settings, kept in the host's .env.
	l.call(t, "TidySetPace", "fast").served(t, "TidySetPace")
	// Comic Vine's key, pasted from another computer: refused before it is asked about, and never kept.
	if a := l.call(t, "TidyComicKey", "not a key"); a.status == http.StatusOK || !strings.Contains(a.err, "40 letters and numbers") || core.Env(l.root)["COMICVINE_API_KEY"] != "" {
		t.Errorf("a pasted word kept as Comic Vine's key: %+v", a)
	}
	l.call(t, "TidySetHidden", []string{"games"}).served(t, "TidySetHidden")
	// The collection's pages read from the host (covers stay the host window's own).
	l.call(t, "TidyItems", "movies", "", "", 0, 20).served(t, "TidyItems")
	l.call(t, "TidyNewest").served(t, "TidyNewest")
	l.call(t, "TidyCarryOn").served(t, "TidyCarryOn")
	l.call(t, "TidyTonight", 90, "Funny", []string{}).served(t, "TidyTonight")
	downloads := filepath.Join(l.home, "Downloads")
	_ = os.MkdirAll(downloads, 0o755)
	l.call(t, "TidySetInbox", []string{downloads}, "daily").served(t, "TidySetInbox")
	// A folder it doesn't watch yet, and where the libraries live, are chosen on the host, as in Settings.
	moved := filepath.Join(l.home, "Elsewhere")
	for _, add := range [][]string{{downloads, moved}, {downloads + ";" + moved}} {
		if a := l.call(t, "TidySetInbox", add, "arrive"); a.status == http.StatusOK || !strings.Contains(a.err, "on the computer") {
			t.Errorf("a new folder to watch from the other computer: %d %q, want it refused", a.status, a.err)
		}
	}
	if a := l.call(t, "TidySetMediaRoot", moved); a.status != http.StatusForbidden || !a.hostOnly {
		t.Errorf("where the libraries live from the other computer: %d %q, want 403", a.status, a.err)
	}
	env := core.Env(l.root)
	if env["TIDY_HIDDEN"] != "games" {
		t.Errorf("Hide from the other computer: TIDY_HIDDEN %q", env["TIDY_HIDDEN"])
	}
	if env["TIDY_TDARR_PACE"] != "fast" || env["TIDY_INBOX_WHEN"] != "daily" || env["TIDY_INBOX_FOLDERS"] != downloads || env["MEDIA_ROOT"] == moved {
		t.Errorf("the host's .env after the other computer's changes: pace %q, when %q, folders %q, media %q",
			env["TIDY_TDARR_PACE"], env["TIDY_INBOX_WHEN"], env["TIDY_INBOX_FOLDERS"], env["MEDIA_ROOT"])
	}
	if _, err := os.Stat(moved); !os.IsNotExist(err) {
		t.Errorf("a refused folder was made on the host: %v", err)
	}

	// Where the libraries could live: the host's drives and folders.
	a = l.call(t, "TidyPlace", media0)
	a.served(t, "TidyPlace")
	// Parsed, not matched as text: a Windows path's backslashes are escaped in JSON.
	var place struct {
		Libraries []struct {
			Kind, Folder string
			Found        bool
			Items        int
		}
	}
	if err := json.Unmarshal(a.result, &place); err != nil {
		t.Fatalf("TidyPlace: %v: %s", err, a.result)
	}
	music := false
	for _, lib := range place.Libraries {
		music = music || lib.Kind == "music" && lib.Folder == filepath.Join(media0, "music") && lib.Found && lib.Items == 1
	}
	if !music {
		t.Errorf("TidyPlace from the other computer: %s, want the host's music folder with its one artist", a.result)
	}
	l.call(t, "TidyDrives").served(t, "TidyDrives")

	// The rest: the lock, the books' review and covers, stopping a job, Look it up.
	for _, c := range []struct {
		method string
		args   []any
		want   string
	}{
		{"TidyLock", nil, `{"now":`},
		{"TidyReview", nil, `[]`},
		{"TidyCover", []any{1, "new"}, `""`},
		{"TidyStop", nil, `null`},
		{"TidyStopElsewhere", []any{4242, time.Now().Format(time.RFC3339Nano)}, `null`},
	} {
		a := l.call(t, c.method, c.args...)
		a.served(t, c.method)
		if !strings.HasPrefix(string(a.result), c.want) {
			t.Errorf("%s from the other computer: %s, want %s…", c.method, a.result, c.want)
		}
	}

	// It's a film…'s Look it up: what the host has to ask (its Jellyfin), asked from the host.
	jf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Items/RemoteSearch/Movie" || r.Header.Get("Authorization") != `MediaBrowser Token="jf-key"` {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`[{"Name":"Heat","ProductionYear":1995}]`))
	}))
	defer jf.Close()
	f, _ := os.OpenFile(filepath.Join(l.root, ".env"), os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString("JELLYFIN_API_KEY=jf-key\nJELLYFIN_PORT=" + jf.URL[strings.LastIndex(jf.URL, ":")+1:] + "\n")
	f.Close()
	a = l.call(t, "TidyFindTitles", "movie", "heat")
	a.served(t, "TidyFindTitles")
	if string(a.result) != `[{"name":"Heat","year":1995,"from":"Jellyfin"}]` {
		t.Errorf("TidyFindTitles from the other computer: %s, want the host's Jellyfin's film", a.result)
	}

	// Choose album' Look it up: MusicBrainz, asked from the host.
	mb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"releases":[{"id":"0a1b2c3d-0000-4000-8000-000000000001","title":"Blue","date":"1971","artist-credit":[{"name":"Joni Mitchell"}],"media":[{"track-count":10}]}]}`))
	}))
	defer mb.Close()
	saved := media.MusicBrainz
	media.MusicBrainz = mb.URL
	defer func() { media.MusicBrainz = saved }()
	a = l.call(t, "TidyFindAlbums", "Joni Mitchell", "Blue")
	a.served(t, "TidyFindAlbums")
	if !strings.Contains(string(a.result), "0a1b2c3d-0000-4000-8000-000000000001") {
		t.Errorf("TidyFindAlbums from the other computer: %s, want MusicBrainz's album", a.result)
	}
}

func anyStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// Rule 6, and the owner's list (Dec 4): what removes media, every Undo, and what needs the
// host's own screen (its pickers, its file manager, a drop on its window) is Only on the Mac,
// from another computer that may make changes too. Nothing runs on the host.
func TestLibraryKeepsItsRemovalsOnTheHost(t *testing.T) {
	l := newLibraryHost(t, pythonFixture{Lines: []string{`{"type": "result", "ok": true}`}})
	for _, job := range [][]any{
		{"music", "free-space", []string{}, true},
		{"music", "delete-backup", []string{}, true},
		{"music", "undo", []string{}, true},
		{"books", "undo", []string{}, true},
		{"movies", "dedupe", []string{}, true},
		{"tv", "dedupe", []string{"--apply"}, true},
		{"movies", "leftovers", []string{}, true},
		{"tv", "leftovers", []string{}, true},
		{"inbox", "discard", []string{"/x/Downloads/Some.Album"}, true},
		{"inbox", "undo", []string{"0123456789ab"}, true},
		{"trash", "restore", []string{"music-free-space-1"}, true},
		// What changes many files at once (the owner, Dec 22).
		{"music", "finalize", []string{}, true},
		{"music", "lyrics", []string{}, false},
		{"books", "apply", []string{}, true},
		{"movies", "run", []string{}, false},
		{"tv", "run", []string{}, false},
		{"audiobooks", "run", []string{}, false},
		{"inbox", "scan", []string{"--apply"}, false},
		// What was dropped on the host's window waits there, to be organized there.
		{"inbox", "organize", []string{"music", "s1", "--apply"}, true},
	} {
		a := l.call(t, "TidyRun", job...)
		if a.status != http.StatusForbidden || !a.hostOnly || a.err != companion.HostOnly(runtime.GOOS) {
			t.Errorf("TidyRun %v from the other computer: %d %q, want 403 and %q", job[:2], a.status, a.err, companion.HostOnly(runtime.GOOS))
		}
	}
	for _, m := range []string{"TidyPickFolder", "TidyPickMediaFolder", "TidyChooseFiles", "TidyChooseBios", "TidyReveal", "TidyStaged", "TidyUnstage"} {
		if a := l.call(t, m, "/x"); a.status != http.StatusForbidden || !a.hostOnly {
			t.Errorf("%s from the other computer: %d %q, want Only on the Mac", m, a.status, a.err)
		}
	}
	if c := pythonCalls(t, l.calls); len(c) != 0 {
		t.Errorf("nothing should have run on the host: %v", c)
	}
}

// Stop on the other computer stops the job it started on the host, where it is safe, and says so.
func TestLibraryStopsFromTheMirror(t *testing.T) {
	hold := filepath.Join(t.TempDir(), "never")
	l := newLibraryHost(t, pythonFixture{Lines: []string{`{"type": "step", "n": 1, "total": 1, "text": "Reading"}`}, Hold: hold})
	ran := make(chan libraryAnswer, 1)
	go func() { ran <- l.call(t, "TidyRun", "movies", "scan", []string{}, false) }()
	deadline := time.Now().Add(time.Minute)
	for len(pythonCalls(t, l.calls)) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the job never started on the host")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// A second job waits for the first, as on the Mac.
	if a := l.call(t, "TidyRun", "tv", "scan", []string{}, false); !strings.Contains(a.err, "a Library job is running") {
		t.Errorf("a second job while one runs: %q, want it refused", a.err)
	}
	l.call(t, "TidyStop").served(t, "TidyStop")
	select {
	case a := <-ran:
		if a.err != library.ErrStopped.Error() {
			t.Errorf("the stopped job's end on the other computer: %q, want %q", a.err, library.ErrStopped)
		}
	case <-time.After(time.Minute):
		t.Fatal("Stop from the other computer didn't stop the job on the host")
	}
}

// Best versions, from an iPhone or a browser: how it stands, and look now, as this homelab's own command says.
func TestBestVersionsFromAnotherDevice(t *testing.T) {
	l := newLibraryHost(t, pythonFixture{})
	t.Setenv(fakePython, "") // the command itself answers
	if a := l.call(t, "BestVersions"); a.status != http.StatusOK || !strings.HasPrefix(string(a.result), `{"on":false`) {
		t.Fatalf("%d %s %q", a.status, a.result, a.err)
	}
	if a := l.call(t, "LookAgain"); a.err != "Best versions is off" {
		t.Errorf("look now while off: %d %s %q", a.status, a.result, a.err)
	}
	p := wiring.BestPath(l.root)
	b := wiring.LoadBest(p)
	b.On, b.Titles["film-7"] = true, wiring.BestTry{App: "radarr", Name: "Film", Looks: 7, Next: time.Now().Add(time.Hour)}
	if err := wiring.SaveBest(p, b); err != nil {
		t.Fatal(err)
	}
	if a := l.call(t, "LookAgain"); a.status != http.StatusOK || !strings.Contains(string(a.result), `"next":"0001-01-01`) || !wiring.Asked(p) {
		t.Errorf("look now: %d %s %q", a.status, a.result, a.err)
	}
	if a := l.call(t, "SetBestVersions", "yes"); a.status == http.StatusOK {
		t.Error("took a wrong argument")
	}
}

// Decypharr's Links card, from an iPhone or a browser: this homelab's own homelab links; Fix only from a device that
// may make changes.
func TestLinksFromAnotherDevice(t *testing.T) {
	l := newLibraryHost(t, pythonFixture{})
	t.Setenv(fakePython, "") // the command itself answers
	if a := l.call(t, "Links"); a.status != http.StatusOK || !strings.HasPrefix(string(a.result), `{"installed":`) {
		t.Fatalf("%d %s %q", a.status, a.result, a.err)
	}
	if a := l.call(t, "Homelab", "links-check", "", true); strings.Contains(a.err, "unknown action") {
		t.Errorf("the check: %d %s %q", a.status, a.result, a.err)
	}
}
