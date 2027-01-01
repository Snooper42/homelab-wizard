package linkscmd

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// said is what a command prints, read while it runs.
type said struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *said) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *said) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// homelab links play plays one title until it is ended, on this computer alone, and changes nothing.
func TestPlayTriesOneTitle(t *testing.T) {
	const hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	has := `{"id":5,"name":"Heat (1995)/Heat.mkv","size":4096}`
	tb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		one := `{"id":3,"hash":"` + hash + `","download_present":true,"files":[` + has + `]}`
		switch {
		case r.Header.Get("Authorization") != "Bearer tbkey" || r.URL.Path != "/api/torrents/mylist":
			http.Error(w, "no", http.StatusForbidden)
		case r.URL.Query().Get("id") == "3":
			_, _ = w.Write([]byte(`{"success":true,"data":` + one + `}`))
		case r.URL.Query().Get("offset") == "0":
			_, _ = w.Write([]byte(`{"success":true,"data":[` + one + `]}`))
		default:
			_, _ = w.Write([]byte(`{"success":true,"data":[]}`))
		}
	}))
	defer tb.Close()
	defer func(was string) { TorBoxAPI = was }(TorBoxAPI)
	TorBoxAPI = tb.URL

	media := t.TempDir()
	for _, name := range []string{"Heat (1995)", "The Heat (2013)", "Ronin (1998)"} {
		if err := os.MkdirAll(filepath.Join(media, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(media, name, name+".strm"), []byte("http://decypharr.example/stream/"+hash+"/f/Heat.mkv?s=sig\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Running: true,
		Project: "homelab_media_automation", Service: "radarr", Mounts: []docker.Mount{{Type: "bind", Source: media, Target: "/movies"}}}})
	root, _ := clitest.RepoCopy(t, "TORBOX_API_KEY=tbkey")
	out := &said{}
	lab, err := cli.New(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	h := &Cmd{Homelab: lab}

	for _, c := range []struct {
		args []string
		says string
	}{
		{nil, "part of a title"},
		{[]string{"--on", "0.0.0.0", "ronin"}, "Tailscale address"},
		{[]string{"--on", "192.168.1.5", "ronin"}, "Tailscale address"},
		{[]string{"--on", "::", "ronin"}, "Tailscale address"},
		{[]string{"--on", "8.8.8.8", "ronin"}, "Tailscale address"},
		{[]string{"--on", "100.100.1.1", "ronin"}, "couldn't listen on"}, // a tailnet's, but not this computer's
		{[]string{"nothing of the kind"}, "no link in the library"},
		{[]string{"heat"}, "2 links are called that; say more of one:\n  Heat (1995)\n  The Heat (2013)"},
	} {
		if err := h.play(t.Context(), c.args); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%v: %v", c.args, err)
		}
	}

	ctx, end := context.WithCancel(t.Context())
	defer end()
	done := make(chan error, 1)
	go func() { done <- h.play(ctx, []string{"RONIN"}) }()
	var at string
	for until := time.Now().Add(20 * time.Second); at == "" && time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		at = regexp.MustCompile(`http://\S+`).FindString(out.String())
	}
	if !strings.HasPrefix(at, "http://127.0.0.1:") || !strings.Contains(at, "/Heat.mkv?e=") {
		t.Fatalf("no address: %q", out.String())
	}
	resp, err := http.Head(at)
	if err != nil || resp.StatusCode != http.StatusOK || resp.ContentLength != 4096 {
		t.Errorf("%v, %v", resp, err)
	}
	if resp, err := http.Head(at[:len(at)-1] + "x"); err != nil || resp.StatusCode != http.StatusNotFound {
		t.Errorf("altered: %v, %v", resp, err)
	}
	end()
	select {
	case err := <-done:
		if err != nil || !strings.Contains(out.String(), "Connections at once, at most: 0") {
			t.Errorf("%v: %s", err, out.String())
		}
		if _, err := http.Head(at); err == nil {
			t.Error("its address answers after its end")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it goes on after its end")
	}
	if strings.Contains(out.String(), "tbkey") {
		t.Error("the key was printed")
	}
	if b, _ := os.ReadFile(calls); !strings.Contains(string(b), "dst=/movies,readonly") {
		t.Errorf("the library wasn't read as read-only: %s", b)
	}

	has = `{"id":5,"name":"Other.mkv","size":4096}`
	if err := h.play(t.Context(), []string{"ronin"}); err == nil || !strings.Contains(err.Error(), "not that file") {
		t.Errorf("another file: %v", err)
	}
	has = `{"id":5,"name":"A/Heat.mkv","size":1},{"id":6,"name":"B/Heat.mkv","size":1}`
	if err := h.play(t.Context(), []string{"ronin"}); err == nil || !strings.Contains(err.Error(), "two files") {
		t.Errorf("two of a name: %v", err)
	}
}
