package wiring

import (
	"context"
	"encoding/json"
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
