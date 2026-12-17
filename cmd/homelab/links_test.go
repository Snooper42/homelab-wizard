package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// homelab links asks the homelab's own Decypharr how its links stand, in
// words and as --json; with none running it says so; one started outside
// the homelab is never asked.
func TestLinks(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Header.Get("Authorization") != "Bearer dtok" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/repair/status":
			w.Write([]byte(`{"enabled":true,"health_counts":{"healthy":12,"broken":1}}`))
		case "/api/torrents":
			w.Write([]byte(`{"torrents":[],"total":0}`))
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)

	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+u.Port(), "DECYPHARR_API_TOKEN=dtok")
	out, code := homelabCmd(t, root, "", "links")
	if code != 0 || !strings.Contains(out, "Decypharr isn't running in the homelab") {
		t.Fatalf("none running (exit %d):\n%s", code, out)
	}

	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
	})
	out, code = homelabCmd(t, root, "", "--json", "links")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var line struct {
		Schema int    `json:"schema"`
		Type   string `json:"type"`
		Data   struct {
			Installed bool `json:"installed"`
			Links     struct {
				Reached bool   `json:"reached"`
				Playing int    `json:"playing"`
				Broken  int    `json:"broken"`
				Words   string `json:"words"`
				Warn    bool   `json:"warn"`
			} `json:"links"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &line); err != nil {
		t.Fatalf("not one JSON line: %v\n%s", err, out)
	}
	if line.Type != "links" || !line.Data.Installed || !line.Data.Links.Reached || line.Data.Links.Playing != 12 || line.Data.Links.Broken != 1 || line.Data.Links.Words != "1 broken" || !line.Data.Links.Warn {
		t.Fatalf("--json: %+v\n%s", line, out)
	}
	if out, _ = homelabCmd(t, root, "", "links"); !strings.Contains(out, "1 broken") || !strings.Contains(out, "Playing") {
		t.Fatalf("in words:\n%s", out)
	}

	// The owner's own Decypharr, from ~/homelab-torbox, isn't the homelab's.
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "decypharr", Image: "cy01/blackhole:latest", Running: true, Project: "homelab-torbox", Service: "decypharr"},
	})
	before := asked.Load()
	if out, code = homelabCmd(t, root, "", "links"); code != 0 || !strings.Contains(out, "isn't running in the homelab") || asked.Load() != before {
		t.Fatalf("a Decypharr outside the homelab was asked (exit %d, %d calls):\n%s", code, asked.Load()-before, out)
	}
}
