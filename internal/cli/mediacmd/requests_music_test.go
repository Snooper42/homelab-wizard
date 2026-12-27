package mediacmd

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Songs DroppedNeedle gave up on are tried again once a day, only while there is something to fetch them with, and a
// refused sign-in isn't repeated all day.
func TestSongsGivenUpOnAreTriedAgainDaily(t *testing.T) {
	var logins, tries int
	login := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v3/auth/login":
			logins++
			var b struct{ Username, Password string }
			_ = json.NewDecoder(r.Body).Decode(&b)
			if login != http.StatusOK || b.Username != "admin" || b.Password != "needle-pass" {
				w.WriteHeader(max(login, http.StatusUnauthorized))
				return
			}
			_, _ = w.Write([]byte(`{"token":"in"}`))
		case r.URL.Path == "/api/v3/downloads/retry-all-failed" && r.Method == http.MethodPost && r.Header.Get("Authorization") == "Bearer in":
			tries++
			_, _ = w.Write([]byte(`{"retried":2}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	root, _ := clitest.RepoCopy(t)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	f, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\nDROPPEDNEEDLE_PORT=" + port + "\nDROPPEDNEEDLE_PASSWORD=needle-pass\n")
	_ = f.Close()
	var said bytes.Buffer
	h, err := newCmd(&ui.UI{Out: &said}, root)
	if err != nil {
		t.Fatal(err)
	}
	tick := func(at time.Time, slskd bool) {
		t.Helper()
		clitest.FakeDocker(t, []docker.FakeContainer{
			{Name: "homelab_media_automation-droppedneedle-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "droppedneedle"},
			{Name: "homelab_media_automation-slskd-1", Image: "x", Running: slskd, Health: "healthy", Project: "homelab_media_automation", Service: "slskd"},
		})
		if err := h.tendMusic(t.Context(), at); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	if tick(now, false); logins != 0 {
		t.Fatal("asked with nothing to fetch with")
	}
	if tick(now, true); tries != 1 || !strings.Contains(said.String(), "trying 2 request(s) again") {
		t.Fatalf("%d tries: %s", tries, said.String())
	}
	if tick(now.Add(23*time.Hour), true); tries != 1 {
		t.Fatal("tried twice in a day")
	}
	login = http.StatusServiceUnavailable
	at := now.Add(25 * time.Hour)
	tick(at, true)
	login = http.StatusUnauthorized
	if tick(at.Add(16*time.Minute), true); logins != 3 || tries != 1 {
		t.Fatalf("%d sign-ins, %d tries: not answering is asked again soon", logins, tries)
	}
	if tick(at.Add(12*time.Hour), true); logins != 3 {
		t.Fatal("a refused sign-in was repeated the same day")
	}
	login = http.StatusOK
	if tick(at.Add(26*time.Hour), true); tries != 2 {
		t.Fatalf("%d tries the next day", tries)
	}
	if strings.Contains(said.String(), "needle-pass") {
		t.Error("the password was said")
	}
}
