package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/links"
)

// homelab links asks the homelab's own Decypharr how its links stand, in
// words and as --json; homelab links check compares them with TorBox's
// list, a preview first, and with --apply keeps the result and has
// Decypharr fetch again what TorBox dropped. With none running it says so;
// one started outside the homelab is never asked.
func TestLinks(t *testing.T) {
	var asked, refetched atomic.Int32
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Header.Get("Authorization") != "Bearer dtok" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/api/torrents" && r.URL.Query().Get("state") == "downloading":
			w.Write([]byte(`{"torrents":[],"total":2}`))
		case r.URL.Path == "/api/torrents" && r.URL.Query().Get("state") != "":
			w.Write([]byte(`{"torrents":[],"total":0}`))
		case r.URL.Path == "/api/torrents":
			w.Write([]byte(`{"total":2,"torrents":[
				{"info_hash":"aaa","name":"Kept","protocol":"torrent","is_complete":true,"files":{"a.mkv":{"id":"fa"}}},
				{"info_hash":"bbb","name":"Dropped","protocol":"torrent","is_complete":true,"files":{"b.mkv":{"id":"fb"}}}]}`))
		case r.URL.Path == "/api/arr/reacquire":
			refetched.Add(1)
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	defer dx.Close()
	tb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tbkey" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		if r.URL.Query().Get("offset") != "0" {
			w.Write([]byte(`{"success":true,"data":[]}`))
			return
		}
		w.Write([]byte(`{"success":true,"data":[{"hash":"AAA","download_present":true},{"hash":"bbb","download_present":false}]}`))
	}))
	defer tb.Close()
	defer func(u string) { linkscmd.TorBoxAPI = u }(linkscmd.TorBoxAPI)
	linkscmd.TorBoxAPI = tb.URL
	u, _ := url.Parse(dx.URL)

	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+u.Port(), "DECYPHARR_API_TOKEN=dtok", "TORBOX_API_KEY=tbkey")
	for _, args := range [][]string{{"links"}, {"links", "check", "--apply"}} {
		if out, code := homelabCmd(t, root, "", args...); code != 0 || !strings.Contains(out, "Decypharr isn't running in the homelab") {
			t.Fatalf("%v, none running (exit %d):\n%s", args, code, out)
		}
	}
	if out, code := homelabCmd(t, root, "", "links", "file"); code != 0 || strings.TrimSpace(out) != "" {
		t.Fatalf("links file with no Decypharr (exit %d) said:\n%s", code, out)
	}

	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
	})
	for _, bad := range []string{"0", "-3"} {
		if out, code := homelabCmd(t, root, "", "links", "check", "--apply", "--max", bad); code == 0 || refetched.Load() != 0 {
			t.Fatalf("--max %s was taken (exit %d, %d fetched again):\n%s", bad, code, refetched.Load(), out)
		}
	}
	out, code := homelabCmd(t, root, "", "links", "check")
	if code != 0 || refetched.Load() != 0 || links.LoadReport(links.CheckPath(root)) != nil || !strings.Contains(out, "Preview only") {
		t.Fatalf("a preview changed something (exit %d, %d fetched again):\n%s", code, refetched.Load(), out)
	}
	if out, code = homelabCmd(t, root, "", "links", "check", "--apply", "--max", "30"); code != 0 || refetched.Load() != 1 {
		t.Fatalf("--apply (exit %d, %d fetched again):\n%s", code, refetched.Load(), out)
	}
	if r := links.LoadReport(links.CheckPath(root)); r == nil || r.Links != 2 || r.Playing != 1 || r.Broken != 1 || r.Refetched != 1 {
		t.Fatalf("kept: %+v", r)
	}

	out, code = homelabCmd(t, root, "", "--json", "links")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var line struct {
		Type string `json:"type"`
		Data struct {
			Installed bool          `json:"installed"`
			Links     *links.Status `json:"links"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &line); err != nil {
		t.Fatalf("not one JSON line: %v\n%s", err, out)
	}
	st := line.Data.Links
	if line.Type != "links" || !line.Data.Installed || st == nil || !st.Reached || st.Playing != 1 || st.Broken != 1 || st.Refetching != 1 || st.Fetching != 2 ||
		!st.CheckOn || st.CheckedAt == nil || st.NextCheck == nil || st.Words != "1 fetching again" || st.Warn {
		t.Fatalf("--json: %+v\n%s", st, out)
	}
	if strings.Contains(out, "dtok") || strings.Contains(out, "tbkey") {
		t.Fatalf("a key in the output:\n%s", out)
	}

	// With no token in .env, Decypharr's own auth.json is used (v2.7 drops
	// DECYPHARR_API_TOKEN; its API takes the one it minted).
	own, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+u.Port(), "TORBOX_API_KEY=tbkey")
	app := filepath.Join(own, "data", "appdata", "decypharr")
	os.MkdirAll(app, 0o755)
	os.WriteFile(filepath.Join(app, "auth.json"), []byte(`{"api_token":"dtok"}`), 0o600)
	before := refetched.Load()
	if out, code = homelabCmd(t, own, "", "links", "check", "--apply"); code != 0 || refetched.Load() != before+1 {
		t.Fatalf("with the token only in auth.json (exit %d, %d fetched again):\n%s", code, refetched.Load()-before, out)
	}

	// The owner's own Decypharr, from ~/homelab-torbox, isn't the homelab's.
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "decypharr", Image: "cy01/blackhole:latest", Running: true, Project: "homelab-torbox", Service: "decypharr"},
	})
	before = int32(asked.Load())
	for _, args := range [][]string{{"links"}, {"links", "check", "--apply"}} {
		if out, code = homelabCmd(t, root, "", args...); code != 0 || !strings.Contains(out, "isn't running in the homelab") || asked.Load() != before {
			t.Fatalf("%v: a Decypharr outside the homelab was asked (exit %d, %d calls):\n%s", args, code, asked.Load()-before, out)
		}
	}
}
