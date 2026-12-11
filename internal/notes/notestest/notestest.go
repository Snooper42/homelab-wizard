// Package notestest is what the notes tests share: stand-ins for
// Syncthing's and CouchDB's APIs, as far as homelab notes uses them.
package notestest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Syncthing answers Syncthing's REST API from what it holds.
type Syncthing struct {
	mu      sync.Mutex
	APIKey  string
	MyID    string
	Folders []map[string]any
	// Devices are its configured devices (this Mac's among them, as
	// Syncthing lists it), with which are connected and when each was seen.
	Devices   []map[string]string
	Connected map[string]bool
	LastSeen  map[string]time.Time
	Pending   map[string]map[string]any
	// Need is what a device still needs of a folder (folder/device).
	Need    map[string]int
	Ignores map[string][]string
	// IgnoresRefused is how many ignores calls fail first, as while a new
	// folder starts.
	IgnoresRefused int
	GUIUser        string
	GUIPassword    string
	Calls          []string
}

// Serve starts it; the server stops with the test.
func (s *Syncthing) Serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	return srv
}

func (s *Syncthing) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Calls = append(s.Calls, r.Method+" "+r.URL.Path)
	if r.Header.Get("X-API-Key") != s.APIKey {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	q := r.URL.Query()
	switch {
	case r.URL.Path == "/rest/system/status":
		send(map[string]string{"myID": s.MyID})
	case r.URL.Path == "/rest/config/folders" && r.Method == http.MethodGet:
		send(s.folders())
	case strings.HasPrefix(r.URL.Path, "/rest/config/folders/") && r.Method == http.MethodPut:
		var f map[string]any
		if err := json.NewDecoder(r.Body).Decode(&f); err != nil || f["id"] != strings.TrimPrefix(r.URL.Path, "/rest/config/folders/") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.Folders = append(s.Folders, f)
	case r.URL.Path == "/rest/db/ignores" && r.Method == http.MethodPost:
		if s.IgnoresRefused > 0 {
			s.IgnoresRefused--
			http.Error(w, "folder is not running", http.StatusInternalServerError)
			return
		}
		var body struct{ Ignore []string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if s.Ignores == nil {
			s.Ignores = map[string][]string{}
		}
		s.Ignores[q.Get("folder")] = body.Ignore
	case r.URL.Path == "/rest/config/gui" && r.Method == http.MethodGet:
		send(map[string]any{"enabled": true, "user": s.GUIUser, "password": s.GUIPassword})
	case r.URL.Path == "/rest/config/gui" && r.Method == http.MethodPatch:
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		// Syncthing keeps a hash, never the password.
		s.GUIUser, s.GUIPassword = body["user"], "$2a$10$hashof"+body["password"][:2]
	case strings.HasPrefix(r.URL.Path, "/rest/config/devices/") && r.Method == http.MethodPut:
		var d map[string]string
		id := strings.TrimPrefix(r.URL.Path, "/rest/config/devices/")
		if err := json.NewDecoder(r.Body).Decode(&d); err != nil || d["deviceID"] != id {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.Devices = append(s.Devices, d)
		delete(s.Pending, id) // Syncthing forgets a device's request once it is added
	case strings.HasPrefix(r.URL.Path, "/rest/config/folders/") && r.Method == http.MethodPatch:
		var patch map[string]any
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/rest/config/folders/")
		for _, f := range s.Folders {
			if f["id"] == id {
				for k, v := range patch {
					f[k] = v
				}
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	case r.URL.Path == "/rest/config/devices":
		devices := []map[string]string{}
		devices = append(devices, s.Devices...)
		send(devices)
	case r.URL.Path == "/rest/system/connections":
		conns := map[string]any{}
		for id, ok := range s.Connected {
			conns[id] = map[string]bool{"connected": ok}
		}
		send(map[string]any{"connections": conns})
	case r.URL.Path == "/rest/stats/device":
		stats := map[string]any{}
		for _, d := range s.Devices {
			seen, ok := s.LastSeen[d["deviceID"]]
			if !ok {
				seen = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
			}
			stats[d["deviceID"]] = map[string]any{"lastSeen": seen}
		}
		send(stats)
	case r.URL.Path == "/rest/cluster/pending/devices":
		p := s.Pending
		if p == nil {
			p = map[string]map[string]any{}
		}
		send(p)
	case r.URL.Path == "/rest/db/completion":
		need := s.Need[q.Get("folder")+"/"+q.Get("device")]
		completion := 100.0
		if need > 0 {
			completion = 50
		}
		send(map[string]any{"completion": completion, "needItems": need})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (s *Syncthing) folders() []map[string]any {
	out := []map[string]any{}
	return append(out, s.Folders...)
}

// CouchDB answers CouchDB's API from what it holds.
type CouchDB struct {
	mu             sync.Mutex
	User, Password string
	// DBs are its databases: each document by ID, a document's
	// "_conflicts" making it one with a conflict.
	DBs   map[string]map[string]map[string]any
	Tasks []map[string]string
	Calls []string
}

// Serve starts it; the server stops with the test.
func (c *CouchDB) Serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(c.serve))
	t.Cleanup(srv.Close)
	return srv
}

func (c *CouchDB) serve(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Calls = append(c.Calls, r.Method+" "+r.URL.Path)
	if u, p, ok := r.BasicAuth(); !ok || u != c.User || p != c.Password {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized", "reason": "Name or password is incorrect."})
		return
	}
	if c.DBs == nil {
		c.DBs = map[string]map[string]map[string]any{}
	}
	send := func(code int, v any) { w.WriteHeader(code); _ = json.NewEncoder(w).Encode(v) }
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)
	switch {
	case r.URL.Path == "/_all_dbs":
		names := []string{"_users"}
		for n := range c.DBs {
			names = append(names, n)
		}
		send(200, names)
	case r.URL.Path == "/_active_tasks":
		tasks := []map[string]string{}
		send(200, append(tasks, c.Tasks...))
	case len(parts) == 1 && r.Method == http.MethodPut:
		if _, ok := c.DBs[parts[0]]; ok {
			send(412, map[string]string{"error": "file_exists"})
			return
		}
		c.DBs[parts[0]] = map[string]map[string]any{}
		send(201, map[string]bool{"ok": true})
	case len(parts) == 1 && r.Method == http.MethodGet:
		if _, ok := c.DBs[parts[0]]; !ok {
			send(404, map[string]string{"error": "not_found"})
			return
		}
		send(200, map[string]any{"db_name": parts[0]})
	case len(parts) == 2:
		db, ok := c.DBs[parts[0]]
		if !ok {
			send(404, map[string]string{"error": "not_found"})
			return
		}
		switch {
		case parts[1] == "_find":
			var q map[string]any
			_ = json.NewDecoder(r.Body).Decode(&q)
			docs := []map[string]any{}
			for id, d := range db {
				if strings.HasPrefix(id, "_local/") {
					continue
				}
				doc := map[string]any{"_id": id}
				if q["conflicts"] == true && d["_conflicts"] != nil {
					doc["_conflicts"] = d["_conflicts"]
				}
				docs = append(docs, doc)
			}
			send(200, map[string]any{"docs": docs, "bookmark": "nil"})
		case r.Method == http.MethodPut:
			var d map[string]any
			_ = json.NewDecoder(r.Body).Decode(&d)
			db[parts[1]] = d
			send(201, map[string]bool{"ok": true})
		case r.Method == http.MethodGet:
			d, ok := db[parts[1]]
			if !ok {
				send(404, map[string]string{"error": "not_found"})
				return
			}
			send(200, d)
		}
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}
