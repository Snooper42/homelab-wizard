package linkscmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Told again and again, Jellyfin's quiet minute never comes: its scan is started, once, and not when one runs or when
// a library's folder is away.
func TestJellyfinHeldOffIsScanned(t *testing.T) {
	library := t.TempDir()
	if err := os.WriteFile(filepath.Join(library, "Film.strm"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state, folder, scans := "Idle", library, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != `MediaBrowser Token="k"` {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method + r.URL.Path {
		case "GET/ScheduledTasks":
			_ = json.NewEncoder(w).Encode([]map[string]string{{"Id": "c", "Key": "CleanCache", "State": "Idle"}, {"Id": "s1", "Key": "RefreshLibrary", "State": state}})
		case "GET/Library/VirtualFolders":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"Name": "Films", "Locations": []string{folder}}})
		case "POST/ScheduledTasks/Running/s1":
			scans++
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("asked for %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	j := jellyfin{port: srv.URL[strings.LastIndex(srv.URL, ":")+1:], key: "k"}
	path, now := filepath.Join(t.TempDir(), "told.json"), time.Now()
	tell := func(after time.Duration, want int, why string) {
		t.Helper()
		now = now.Add(after)
		if err := j.lookIfHeldOff(context.Background(), path, now); err != nil {
			t.Fatal(err)
		}
		if scans != want {
			t.Fatalf("%s: %d scans, want %d", why, scans, want)
		}
	}
	tell(0, 0, "the first")
	tell(5*time.Minute, 0, "one more after a quiet while: Jellyfin looks by itself")
	tell(time.Minute, 0, "a minute on")
	state = "Running"
	tell(time.Minute, 0, "one already runs")
	state, folder = "Idle", filepath.Join(library, "away")
	tell(time.Minute, 0, "the drive is away")
	folder = library
	tell(time.Minute, 1, "held off")
	tell(time.Minute, 1, "just started")
	tell(time.Minute, 2, "still held off")

	j.key = "old"
	now = now.Add(2 * time.Minute / 2)
	_ = j.lookIfHeldOff(context.Background(), path, now)
	if err := j.lookIfHeldOff(context.Background(), path, now.Add(time.Minute)); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("a refused key said %v", err)
	}
}
