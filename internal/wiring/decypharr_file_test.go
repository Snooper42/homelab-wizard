package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeArrFiling answers what filing asks an *arr app: its status, its
// history by download ID (records imported marks filed), and commands,
// which it keeps.
type fakeArrFiling struct {
	mu       sync.Mutex
	imported map[string]bool
	broken   map[string]bool // download IDs whose history it fails on
	commands []map[string]any
}

func (f *fakeArrFiling) serve(t *testing.T, key string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/system/status"):
			w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/history"):
			records := []map[string]any{}
			if f.broken[r.URL.Query().Get("downloadId")] {
				http.Error(w, "database disk image is malformed", http.StatusInternalServerError)
				return
			}
			if id := r.URL.Query().Get("downloadId"); f.imported[id] {
				records = append(records, map[string]any{"eventType": "grabbed"}, map[string]any{"eventType": "downloadFolderImported"})
			} else if id != "" {
				records = append(records, map[string]any{"eventType": "grabbed"})
			}
			json.NewEncoder(w).Encode(map[string]any{"page": 1, "records": records})
		case strings.HasSuffix(r.URL.Path, "/command") && r.Method == http.MethodPost:
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			f.commands = append(f.commands, body)
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id":1}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// Each of Decypharr's finished grabs is filed by its own app, by download
// ID, from its link folder, copied; one the app's history shows imported
// is never asked about again; others aren't Sonarr's or Radarr's, or not
// finished, and are left. A grab the app can't match is asked again after
// FileEvery, FileTries times in all, then left.
func TestFileLinks(t *testing.T) {
	sonarr, radarr := &fakeArrFiling{imported: map[string]bool{}}, &fakeArrFiling{imported: map[string]bool{"BBBB": true}}
	cfg := map[string]any{"torrents": []any{
		map[string]any{"info_hash": "aaaa", "category": "sonarr", "is_complete": true, "content_path": "/downloads/sonarr/Show.S01E02.1080p"},
		map[string]any{"info_hash": "bbbb", "category": "radarr", "is_complete": true, "content_path": "/downloads/radarr/Film.2020.1080p"},
		map[string]any{"info_hash": "cccc", "category": "sonarr", "is_complete": false, "content_path": "/downloads/sonarr/Still.Getting"},
		map[string]any{"info_hash": "dddd", "category": "lidarr", "is_complete": true, "content_path": "/downloads/lidarr/Album"},
		map[string]any{"info_hash": "eeee", "is_complete": true, "content_path": "/downloads/Uncategorised"},
	}, "total": 5}
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer dtoken" || r.URL.Path != "/api/torrents" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(cfg)
	}))
	t.Cleanup(dx.Close)
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarr.serve(t, "skey"), ConfigDir: configDir(t, "skey")},
			"radarr":    {ID: "radarr", Name: "Radarr", URL: radarr.serve(t, "rkey"), ConfigDir: configDir(t, "rkey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dx.URL},
		},
		Env:  map[string]string{"DECYPHARR_API_TOKEN": "dtoken"},
		Wait: time.Second,
	}
	path := FiledPath(t.TempDir())
	now := time.Date(2026, 12, 17, 16, 0, 0, 0, time.UTC)
	round := func(at time.Time) FileReport {
		t.Helper()
		f := LoadFiled(path)
		r, err := w.FileLinks(context.Background(), &f, at)
		if err != nil {
			t.Fatal(err)
		}
		if err := SaveFiled(path, f); err != nil {
			t.Fatal(err)
		}
		return r
	}

	if r := round(now); r != (FileReport{Asked: 1, Filed: 1}) {
		t.Fatalf("first round: %+v", r)
	}
	if len(sonarr.commands) != 1 || len(radarr.commands) != 0 {
		t.Fatalf("commands: Sonarr %v, Radarr %v", sonarr.commands, radarr.commands)
	}
	c := sonarr.commands[0]
	if c["name"] != "DownloadedEpisodesScan" || c["path"] != "/downloads/strm/Show.S01E02.1080p" || c["downloadClientId"] != "AAAA" || c["importMode"] != "Copy" {
		t.Fatalf("Sonarr asked: %v", c)
	}
	if f := LoadFiled(path); f.Done["BBBB"].IsZero() || f.Tries["AAAA"].Count != 1 {
		t.Fatalf("record: %+v", f)
	}

	// A minute later, nothing is asked again; after FileEvery, it is.
	if r := round(now.Add(time.Minute)); r != (FileReport{Waiting: 1}) || len(sonarr.commands) != 1 {
		t.Fatalf("a minute on: %+v, %d asked", r, len(sonarr.commands))
	}
	if r := round(now.Add(FileEvery + time.Minute)); r.Asked != 1 || len(sonarr.commands) != 2 {
		t.Fatalf("after FileEvery: %+v", r)
	}

	// Filed now: it's done, and never asked about again (not even its history).
	sonarr.mu.Lock()
	sonarr.imported["AAAA"] = true
	sonarr.mu.Unlock()
	if r := round(now.Add(2*FileEvery + time.Minute)); r != (FileReport{Filed: 1}) {
		t.Fatalf("filed: %+v", r)
	}
	if r := round(now.Add(3 * FileEvery)); r != (FileReport{}) || len(sonarr.commands) != 2 {
		t.Fatalf("after filed: %+v, %d asked", r, len(sonarr.commands))
	}
	if f := LoadFiled(path); len(f.Tries) != 0 || len(f.Done) != 2 || filepath.Base(path) != "links-filed.json" {
		t.Fatalf("record at the end: %+v", f)
	}
}

// A grab the app never matches is asked FileTries times, then left to the
// app's own Activity.
func TestFileLinksGivesUp(t *testing.T) {
	sonarr := &fakeArrFiling{imported: map[string]bool{}}
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"total":1,"torrents":[{"info_hash":"ffff","category":"sonarr","is_complete":true,"content_path":"/downloads/sonarr/Unknown.Show"}]}`))
	}))
	t.Cleanup(dx.Close)
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarr.serve(t, "skey"), ConfigDir: configDir(t, "skey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dx.URL},
		},
		Env:  map[string]string{"DECYPHARR_API_TOKEN": "dtoken"},
		Wait: time.Second,
	}
	f := LoadFiled(FiledPath(t.TempDir()))
	at := time.Date(2026, 12, 17, 16, 0, 0, 0, time.UTC)
	var last FileReport
	for i := 0; i < FileTries+2; i++ {
		r, err := w.FileLinks(context.Background(), &f, at.Add(time.Duration(i)*(FileEvery+time.Minute)))
		if err != nil {
			t.Fatal(err)
		}
		last = r
	}
	if len(sonarr.commands) != FileTries || last != (FileReport{GaveUp: 1}) {
		t.Fatalf("asked %d times, last round %+v", len(sonarr.commands), last)
	}
}

// A grab the app fails on doesn't hold back the ones after it, and is given up on like one it can't match.
func TestFileLinksGoesPastOneThatFails(t *testing.T) {
	sonarr := &fakeArrFiling{imported: map[string]bool{}, broken: map[string]bool{"AAAA": true}}
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"total":2,"torrents":[{"info_hash":"aaaa","category":"sonarr","is_complete":true,"content_path":"/downloads/sonarr/Bad.Show"},
			{"info_hash":"bbbb","category":"sonarr","is_complete":true,"content_path":"/downloads/sonarr/Good.Show"}]}`))
	}))
	t.Cleanup(dx.Close)
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarr.serve(t, "skey"), ConfigDir: configDir(t, "skey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dx.URL},
		},
		Env:  map[string]string{"DECYPHARR_API_TOKEN": "dtoken"},
		Wait: time.Second,
	}
	f := LoadFiled(FiledPath(t.TempDir()))
	at := time.Date(2026, 12, 17, 16, 0, 0, 0, time.UTC)
	r, err := w.FileLinks(context.Background(), &f, at)
	if err == nil || !strings.Contains(err.Error(), "Bad.Show") || r.Asked != 1 || len(sonarr.commands) != 1 || sonarr.commands[0]["downloadClientId"] != "BBBB" {
		t.Fatalf("%+v, %v, asked %v", r, err, sonarr.commands)
	}
	// A minute later is the same try.
	if _, err := w.FileLinks(context.Background(), &f, at.Add(time.Minute)); err == nil || f.Tries["AAAA"].Count != 1 {
		t.Fatalf("a minute on: %v, %+v", err, f.Tries)
	}
	// Not answering at all is no try.
	w.Apps["sonarr"] = App{ID: "sonarr", Name: "Sonarr", URL: "http://127.0.0.1:1", ConfigDir: configDir(t, "skey")}
	if _, err := w.FileLinks(context.Background(), &f, at.Add(time.Hour)); err == nil || f.Tries["AAAA"].Count != 1 || f.Tries["BBBB"].Count != 1 {
		t.Fatalf("with Sonarr down: %v, %+v", err, f.Tries)
	}
}

// Without Decypharr in the homelab, nothing is asked.
func TestFileLinksWithoutDecypharr(t *testing.T) {
	f := LoadFiled(FiledPath(t.TempDir()))
	if r, err := (&Wirer{Apps: map[string]App{}}).FileLinks(context.Background(), &f, time.Now()); err != nil || r != (FileReport{}) {
		t.Fatalf("%+v, %v", r, err)
	}
}

// Decypharr v2.7 with link files alone takes a grab out of its queue as it
// finishes: it's found among all it holds, on whatever page, and filed. Of
// a title's grabs the newest that came is the one; nothing grabbed before
// the title was last filed, long ago, or still coming is asked about.
func TestFileLinksFindsWhatLeftTheQueue(t *testing.T) {
	now := time.Date(2026, 12, 26, 16, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	rec := func(event, id string, episode int, d time.Duration) map[string]any {
		return map[string]any{"eventType": event, "downloadId": id, "episodeId": episode, "date": ago(d)}
	}
	history := []any{
		rec("grabbed", "COMING", 1, time.Minute), // newer, but not there yet
		rec("grabbed", "NEW1", 1, 10*time.Minute),
		rec("grabbed", "OLD1", 1, 20*time.Minute),
		rec("downloadFolderImported", "X", 2, 5*time.Minute),
		rec("grabbed", "OLD2", 2, 10*time.Minute),
		rec("grabbed", "PACK", 3, 15*time.Minute),
		rec("grabbed", "PACK", 4, 15*time.Minute),
		rec("grabbed", "ONE4", 4, 10*time.Minute), // newer for one of the pack's two
		rec("grabbed", "AGES", 5, 8*24*time.Hour),
		rec("grabbed", "QUEUED", 6, 10*time.Minute),
	}
	var asked []map[string]any
	sonarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/v3/") {
		case "history":
			if r.URL.Query().Get("downloadId") != "" {
				w.Write([]byte(`{"records":[{"eventType":"grabbed"}]}`))
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"records": history})
		case "command":
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			asked = append(asked, b)
			w.Write([]byte(`{}`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(sonarr.Close)
	browsed, down := 0, false
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/torrents":
			w.Write([]byte(`{"total":2,"torrents":[{"info_hash":"queued","category":"sonarr","is_complete":true,"content_path":"/downloads/sonarr/Queued"},
				{"info_hash":"new1","category":"sonarr","is_complete":false,"content_path":"/downloads/sonarr/New.One"}]}`))
		case r.URL.Path == "/api/browse/__all__" && !down:
			browsed++
			names := map[string]string{"1": "old1 old2 ages", "2": "new1 pack one4 someoneelses"}[r.URL.Query().Get("page")]
			entries := []any{}
			for _, n := range strings.Fields(names) {
				entries = append(entries, map[string]any{"name": "Folder." + n, "info_hash": n})
			}
			json.NewEncoder(w).Encode(map[string]any{"entries": entries, "total_pages": 2})
		default:
			http.Error(w, "no", http.StatusBadGateway)
		}
	}))
	t.Cleanup(dx.Close)
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarr.URL, ConfigDir: configDir(t, "skey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dx.URL},
		},
		Env: map[string]string{"DECYPHARR_API_TOKEN": "dtoken"}, Wait: time.Second,
	}
	paths := func() string {
		var out []string
		for _, c := range asked {
			out = append(out, c["downloadClientId"].(string)+" "+c["path"].(string))
		}
		asked = nil
		return strings.Join(out, "\n")
	}

	// What it holds can't be read: the queue's own is still filed, and it says so.
	down = true
	f := LoadFiled("nowhere")
	if _, err := w.FileLinks(context.Background(), &f, now); err == nil || paths() != "QUEUED /downloads/strm/Queued" {
		t.Fatalf("%v", err)
	}
	down, f = false, LoadFiled("nowhere")
	if r, err := w.FileLinks(context.Background(), &f, now); err != nil || r.Asked != 4 {
		t.Fatalf("%+v, %v", r, err)
	}
	if got, want := paths(), "NEW1 /downloads/strm/Folder.new1\nONE4 /downloads/strm/Folder.one4\nPACK /downloads/strm/Folder.pack\nQUEUED /downloads/strm/Queued"; got != want {
		t.Fatalf("asked:\n%s\nwant:\n%s", got, want)
	}
	// With every one filed or given up on, what it holds isn't read again.
	for _, id := range []string{"COMING", "OLD1", "NEW1", "PACK", "ONE4"} {
		f.Done[id] = now
	}
	browsed = 0
	if _, err := w.FileLinks(context.Background(), &f, now.Add(time.Minute)); err != nil || browsed != 0 || len(asked) != 0 {
		t.Fatalf("%v, read %d times, asked %v", err, browsed, asked)
	}
}

// Decypharr's list has every song of each album it holds, so a hundred albums make it large. What was asked for is
// filed all the same; and a list that ends too soon is said to be Decypharr's.
func TestFileLinksWithManyAlbums(t *testing.T) {
	sonarr := &fakeArrFiling{imported: map[string]bool{}}
	songs := map[string]string{}
	for i := range 150 {
		songs[fmt.Sprintf("%03d %s.flac", i, strings.Repeat("song ", 20))] = "x"
	}
	list := []any{map[string]any{"info_hash": "ffff", "category": "sonarr", "is_complete": true, "content_path": "/downloads/sonarr/Show.S01E02.1080p"}}
	for i := range 99 {
		list = append(list, map[string]any{"info_hash": fmt.Sprintf("%04d", i), "category": "music", "is_complete": true, "files": songs})
	}
	answer, err := json.Marshal(map[string]any{"torrents": list, "total": len(list)})
	if err != nil || len(answer) < 3<<19 {
		t.Fatalf("%d bytes, %v: not as large as the real one", len(answer), err)
	}
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(answer) }))
	t.Cleanup(dx.Close)
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":    {ID: "sonarr", Name: "Sonarr", URL: sonarr.serve(t, "skey"), ConfigDir: configDir(t, "skey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dx.URL},
		},
		Env: map[string]string{"DECYPHARR_API_TOKEN": "dtoken"},
	}
	f := LoadFiled(filepath.Join(t.TempDir(), "filed.json"))
	if r, err := w.FileLinks(context.Background(), &f, time.Now()); err != nil || r.Asked != 1 || len(sonarr.commands) != 1 {
		t.Fatalf("%+v, %v, %d commands", r, err, len(sonarr.commands))
	}
	answer = answer[:len(answer)/2]
	if _, err := w.FileLinks(context.Background(), &f, time.Now()); err == nil || !strings.Contains(err.Error(), "Decypharr's answer") {
		t.Errorf("a list cut short: %v", err)
	}
}
