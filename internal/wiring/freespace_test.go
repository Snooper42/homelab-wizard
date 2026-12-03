package wiring

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeMediaManagement serves GET and PUT config/mediamanagement as Sonarr,
// Radarr and Lidarr do (read from the running apps, Dec 2): one object, id 1,
// its minimum in MB (100 out of the box), saved whole with PUT …/1.
func fakeMediaManagement(t *testing.T, key string) (string, *resource, *int) {
	t.Helper()
	cfg := resource{"id": float64(1), "minimumFreeSpaceWhenImporting": float64(100), "skipFreeSpaceCheckWhenImporting": false,
		"recycleBin": "", "copyUsingHardlinks": true}
	puts := 0
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/system/status"):
			w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/config/mediamanagement"):
			json.NewEncoder(w).Encode(cfg)
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/config/mediamanagement/1"):
			var body resource
			json.NewDecoder(r.Body).Decode(&body)
			cfg = body
			puts++
			w.WriteHeader(http.StatusAccepted)
			json.NewEncoder(w).Encode(cfg)
		default:
			w.Write([]byte(`[]`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &cfg, &puts
}

// Downloads stop before the media drive fills (the owner, Dec 2): Sonarr,
// Radarr and Lidarr refuse an import that would leave under
// IMPORT_MIN_FREE_GB free, 50 GB unless set; 0 leaves the apps' own.
func TestImportMinimumFreeSpace(t *testing.T) {
	for _, id := range []string{"sonarr", "radarr", "lidarr"} {
		t.Run(id, func(t *testing.T) {
			url, cfg, puts := fakeMediaManagement(t, "k")
			name := strings.ToUpper(id[:1]) + id[1:]
			w := &Wirer{Apps: map[string]App{id: {ID: id, Name: name, URL: url, Internal: "http://" + id, ConfigDir: configDir(t, "k")}},
				Env: map[string]string{}, Wait: time.Second}
			text := name + " stops importing with under 50 GB free on the drive"
			state := func() string {
				for _, l := range w.Apply(context.Background(), nil) {
					if l.Text == text {
						return l.State + " " + l.Detail
					}
				}
				return "missing"
			}
			if got := state(); got != "done " {
				t.Fatalf("first run: %q", got)
			}
			if (*cfg)["minimumFreeSpaceWhenImporting"] != float64(50*1024) {
				t.Errorf("minimum: %v MB, want %d", (*cfg)["minimumFreeSpaceWhenImporting"], 50*1024)
			}
			if (*cfg)["copyUsingHardlinks"] != true || (*cfg)["id"] != float64(1) {
				t.Errorf("the rest of Media Management is kept as it was: %v", *cfg)
			}
			if got := state(); got != "already " || *puts != 1 {
				t.Errorf("second run: %q after %d saves, want already after 1", got, *puts)
			}
		})
	}
}

func TestImportMinimumFreeSpaceSetting(t *testing.T) {
	url, cfg, puts := fakeMediaManagement(t, "k")
	w := &Wirer{Apps: map[string]App{"sonarr": {ID: "sonarr", Name: "Sonarr", URL: url, Internal: "http://sonarr", ConfigDir: configDir(t, "k")}},
		Env: map[string]string{"IMPORT_MIN_FREE_GB": "120"}, Wait: time.Second}
	w.Apply(context.Background(), nil)
	if (*cfg)["minimumFreeSpaceWhenImporting"] != float64(120*1024) {
		t.Errorf("IMPORT_MIN_FREE_GB=120: %v MB", (*cfg)["minimumFreeSpaceWhenImporting"])
	}
	// Switched off: no step, and the app's own minimum is left alone.
	(*cfg)["minimumFreeSpaceWhenImporting"] = float64(100)
	*puts = 0
	w.Env["IMPORT_MIN_FREE_GB"] = "0"
	for _, l := range w.Apply(context.Background(), nil) {
		if strings.Contains(l.Text, "stops importing") {
			t.Errorf("IMPORT_MIN_FREE_GB=0 has no step: %+v", l)
		}
	}
	if *puts != 0 || (*cfg)["minimumFreeSpaceWhenImporting"] != float64(100) {
		t.Errorf("off: %d saves, minimum %v; want none and the app's 100", *puts, (*cfg)["minimumFreeSpaceWhenImporting"])
	}
	// Something that is not a number is the default, not a minimum of 0.
	if got := ImportMinimumGB(map[string]string{"IMPORT_MIN_FREE_GB": "lots"}); got != 50 {
		t.Errorf("an unreadable setting: %d, want 50", got)
	}
}
