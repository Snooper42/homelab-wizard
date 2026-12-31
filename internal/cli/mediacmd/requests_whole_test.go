package mediacmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestWholeHeld(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		what, set, min string
		known          bool
		free           uint64
		coming         int64
		want           string
	}{
		{"room", "true", "50", true, 151 * gb, 0, ""},
		{"never set", "", "50", true, 151 * gb, 0, ""},
		{"the owner's, Dec 31", "true", "50", true, 113 * gb, 0, "low"},
		{"what is coming counts", "true", "50", true, 160 * gb, 11 * gb, "low"},
		{"a smaller minimum", "true", "10", true, 113 * gb, 0, ""},
		{"the drive away", "true", "50", false, 0, 0, "away"},
		{"turned off", "false", "50", true, 900 * gb, 0, "off"},
	} {
		if got := wholeHeld(map[string]string{"WHOLE_FILES": c.set, "IMPORT_MIN_FREE_GB": c.min}, c.known, c.free, c.coming); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
}

// The minute, with Sonarr and qBittorrent as one stand-in.
func TestWholeFilesWaitForRoom(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	var tagged, sent []string
	held, links, made, qbitDown, left := false, true, false, false, int64(0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.URL.Path != "/api/v2/auth/login" {
			sent = append(sent, r.Method+" "+r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/v2/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "s"})
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/torrents/info":
			if qbitDown {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{{"hash": "aaa", "state": "downloading", "progress": 0.5, "amount_left": left}})
		case "/api/v3/system/status":
			_, _ = w.Write([]byte("{}"))
		case "/api/v3/downloadclient":
			tags := "[]"
			if held {
				tags = "[4]"
			}
			fmt.Fprintf(w, `[{"id":1,"name":"Decypharr","implementation":"QBittorrent","enable":true,"tags":[]},{"id":2,"name":"qBittorrent","implementation":"QBittorrent","enable":true,"tags":%s}]`, tags)
		case "/api/v3/tag":
			if made = made || r.Method == http.MethodPost; made {
				_, _ = w.Write([]byte(`[{"id":4,"label":"homelab-whole-files"}]`))
				return
			}
			_, _ = w.Write([]byte("[]"))
		case "/api/v3/downloadclient/bulk":
			var b struct {
				IDs   []int  `json:"ids"`
				Apply string `json:"applyTags"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			links = links && !slices.Contains(b.IDs, 1) // Decypharr's own is never held
			held = b.Apply == "add"
			tagged = append(tagged, b.Apply)
			_, _ = w.Write([]byte("[]"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	_, port, _ := net.SplitHostPort(u.Host)
	set := func(line string) {
		t.Helper()
		f, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString("\n" + line + "\n"); err != nil {
			t.Fatal(err)
		}
	}
	set("SONARR_PORT=" + port + "\nQBITTORRENT_PORT=" + port + "\nQBITTORRENT_PASSWORD=pw\nTORBOX_API_KEY=k\nIMPORT_MIN_FREE_GB=50\nWHOLE_FILES=true\nDOWNLOADS_ROOT=" + t.TempDir() + "\nMEDIA_ROOT=" + t.TempDir())
	was, free, unread := cli.CheckDisks, uint64(400<<30), false
	cli.CheckDisks = func([]diskspace.Location) []diskspace.Volume {
		if unread {
			return nil
		}
		return []diskspace.Volume{{Free: free, Total: 1 << 40}}
	}
	t.Cleanup(func() { cli.CheckDisks = was })
	ctr := func(service string, running bool) docker.FakeContainer {
		return docker.FakeContainer{Name: service, Image: "x", Running: running, Health: "healthy", Project: "homelab_media_automation", Service: service}
	}
	decypharr := []docker.FakeContainer{ctr("decypharr", true)}
	pass := func(what string, want string, hold bool) {
		t.Helper()
		clitest.FakeDocker(t, append([]docker.FakeContainer{ctr("sonarr", true), ctr("qbittorrent", true)}, decypharr...))
		if err := h.tendWhole(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := loadRequests(root).Whole; got != want || held != hold || !links || h.WholeLow() != (want == "low") {
			t.Fatalf("%s: %q, held %v, links go on %v (%v)", what, got, held, links, tagged)
		}
	}
	clitest.FakeDocker(t, []docker.FakeContainer{ctr("sonarr", true)})
	apps, _, err := h.arrRunning(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(apps["sonarr"].ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(apps["sonarr"].ConfigDir, "config.xml"), []byte("<Config><ApiKey>k</ApiKey></Config>"), 0o600); err != nil {
		t.Fatal(err)
	}

	pass("room", "", false)
	free = 113 << 30
	pass("low", "low", true)
	pass("still low", "low", true)
	free = 400 << 30
	pass("room again", "", false)
	left = 300 << 30
	pass("most of it still to come", "low", true)
	left = 0
	pass("it came", "", false)
	qbitDown = true
	pass("qBittorrent doesn't say", "away", true)
	qbitDown = false
	pass("it does", "", false)
	unread = true
	pass("the drive's room can't be read", "away", true)
	unread = false
	pass("it can", "", false)
	set("WHOLE_FILES=false")
	pass("turned off", "off", true)
	decypharr[0].Running = false
	pass("Decypharr stopped", "off", true)
	decypharr = nil
	pass("Decypharr removed", "", false)
	if got := strings.Join(tagged, " "); got != "add remove add remove add remove add remove add remove" {
		t.Errorf("changed: %s", got)
	}
	for _, s := range sent { // what qBittorrent is already downloading is never touched
		if s != "POST /api/v3/tag" && s != "PUT /api/v3/downloadclient/bulk" {
			t.Errorf("sent %s", s)
		}
	}
}
