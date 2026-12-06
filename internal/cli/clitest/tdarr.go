package clitest

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// FakeTdarr is Tdarr's API for the battery saver: one node, its transcode
// workers' limit, and whether a worker is on a file; it keeps the limit
// changes it was sent. Down: it doesn't answer.
type FakeTdarr struct {
	mu      sync.Mutex
	Limit   int
	Working bool
	Down    bool
	Changes []string
}

// Serve answers as Tdarr on a port of this machine, until the test ends, and returns the port.
func (f *FakeTdarr) Serve(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.Down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.Header.Get("x-api-key") != "tdarr-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v2/get-nodes":
			workers := map[string]any{}
			if f.Working {
				workers["w1"] = map[string]any{"file": "/media/tv/Show/S01E04.mkv", "percentage": 40}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"n1": map[string]any{"nodeName": "homelab",
				"workerLimits": map[string]any{"transcodecpu": f.Limit, "transcodegpu": 0, "healthcheckcpu": 1}, "workers": workers}})
		case "/api/v2/alter-worker-limit":
			var b struct {
				Data struct{ NodeID, Process, WorkerType string } `json:"data"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b.Data.NodeID != "n1" || b.Data.WorkerType != "transcodecpu" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if b.Data.Process == "decrease" {
				f.Limit--
			} else {
				f.Limit++
			}
			f.Changes = append(f.Changes, b.Data.Process)
			_, _ = w.Write([]byte("OK"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	return port
}
