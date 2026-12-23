package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The nightly backup sends the week's summary once a week. Not before alerts
// are set up, and then as soon as they are, as nothing notes it as sent.
func TestTheWeeklySummaryGoesOnceAWeek(t *testing.T) {
	var heard []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if title := r.Header.Get("Title"); title != "" {
			heard = append(heard, r.URL.Path+" "+title)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy", Running: true, Project: "homelab_security", Service: "ntfy"}})
	root, _ := clitest.RepoCopy(t, "NTFY_PORT="+u.Port(), "NTFY_PUBLISH_TOKEN=", "DESKTOP_ALERTS=false")
	state := filepath.Join(root, "scripts", "logs", "digest.json")
	if err := os.MkdirAll(filepath.Dir(state), 0o700); err != nil {
		t.Fatal(err)
	}
	// Last sent two weeks ago: due whatever day this test runs.
	old := `{"lastSent":"` + time.Now().AddDate(0, 0, -14).Format(time.RFC3339) + `"}`
	if err := os.WriteFile(state, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	night := func() {
		t.Helper()
		h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
		if err != nil {
			t.Fatal(err)
		}
		h.jobsCmd().SendWeekly(context.Background())
	}

	night()
	if data, _ := os.ReadFile(state); len(heard) != 0 || string(data) != old {
		t.Fatalf("alerts aren't set up: sent %q, noted %s", heard, data)
	}
	env, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte(strings.Replace(string(env), "NTFY_PUBLISH_TOKEN=", "NTFY_PUBLISH_TOKEN=tk_pub", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	night()
	night()
	if len(heard) != 1 || !strings.HasPrefix(heard[0], "/tunnel-watchdog Homelab this week") {
		t.Fatalf("over two nights: %q", heard)
	}
}

// homelab notify test sends to the topic named, and says so when ntfy
// doesn't take it, rather than that it was sent.
func TestNotifyTest(t *testing.T) {
	var heard []string
	refuse := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuse {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		heard = append(heard, r.URL.Path+" "+r.Header.Get("Title"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "NTFY_PORT="+u.Port(), "NTFY_PUBLISH_TOKEN=tk_a_made_up_token")
	if out, code := homelabCmd(t, root, "", "notify", "test"); code != 0 || !strings.Contains(out, "sent a test message to tunnel-watchdog") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "notify", "test", "watchtower"); code != 0 || !strings.Contains(out, "to watchtower") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if got := strings.Join(heard, ", "); got != "/tunnel-watchdog Homelab test, /watchtower Homelab test" {
		t.Errorf("ntfy heard %q", got)
	}
	refuse = true
	if out, code := homelabCmd(t, root, "", "notify", "test"); code == 0 || strings.Contains(out, "sent a test") || strings.Contains(out, "tk_a_made_up_token") {
		t.Errorf("refused (exit %d):\n%s", code, out)
	}
}
