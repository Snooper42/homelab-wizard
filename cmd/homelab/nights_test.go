package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

// homelab restore lists every night of every backup; one backup that can't be read hides none of the others, and fails
// the command.
func TestRestoreListsTheNights(t *testing.T) {
	local := time.Local
	time.Local = time.FixedZone("EST", -5*3600)
	t.Cleanup(func() { time.Local = local })
	broken := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.URL.Path != "/api/v1/auth/login" {
			t.Errorf("it only looks: %s %s", r.Method, r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/v1/auth/login":
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "/api/v1/backups":
			ran := `"LastBackupFinished":"` + time.Now().UTC().Format("20060102T150405Z") + `"`
			w.Write([]byte(`[{"Backup":{"ID":"1","Name":"Homelab AppData","Metadata":{` + ran + `}}},{"Backup":{"ID":"2","Name":"Homelab Photos","Metadata":{"LastErrorDate":"20261230T103000Z","LastErrorMessage":"folder-missing"}}}]`))
		case "/api/v1/backup/1/filesets":
			if broken {
				http.Error(w, `{"Error":"database is locked"}`, http.StatusInternalServerError)
				return
			}
			w.Write([]byte(`[{"Version":0,"Time":"2026-12-31T10:30:00+00:00"},{"Version":1,"Time":"2026-12-30T10:30:00+00:00"},{"Version":2,"Time":"2026-12-01T10:30:00+00:00"}]`))
		case "/api/v1/snapshots":
			w.Write([]byte(`{"snapshots":[{"id":"a","rootID":"k1","startTime":"2026-12-29T03:45:00Z"}]}`))
		case "/", "/api/v1/serverstate": // signing in to Kopia; when each job runs next
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("asked for %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))

	bare, _ := clitest.RepoCopy(t, "DUPLICATI_PASSWORD=")
	if out, code := homelabCmd(t, bare, "", "restore"); code != 0 || !strings.Contains(out, "No off-site backup is set up yet") {
		t.Errorf("nothing set up (exit %d):\n%s", code, out)
	}

	root, _ := clitest.RepoCopy(t, "DUPLICATI_PASSWORD=pw", "DUPLICATI_PORT="+port, "KOPIA_PORT="+port, "KOPIA_SERVER_PASSWORD=pw")
	repo := filepath.Join(root, "data", "appdata", "kopia", "config", "repository.config")
	if err := os.MkdirAll(filepath.Dir(repo), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repo, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	inOrder := func(out string, want ...string) {
		t.Helper()
		rest := out
		for _, w := range want {
			_, after, ok := strings.Cut(rest, w)
			if !ok {
				t.Fatalf("no %q, in this order: %q\n%s", w, want, out)
			}
			rest = after
		}
	}
	out, code := homelabCmd(t, root, "", "restore")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	inOrder(out, "Homelab AppData", "Thu, Dec 31 2026, 5:30 AM", "Wed, Dec 30 2026, 5:30 AM", "Tue, Dec 1 2026, 5:30 AM", "Homelab Photos", "None yet", "Kopia", "Mon, Dec 28 2026, 10:45 PM")

	broken = true
	out, code = homelabCmd(t, root, "", "restore")
	if code == 0 {
		t.Errorf("one that can't be read passed:\n%s", out)
	}
	inOrder(out, "Homelab AppData", "Could not be read", "Kopia", "Mon, Dec 28 2026, 10:45 PM", "Homelab AppData: ")
}
