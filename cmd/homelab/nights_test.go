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
	// 5:30 AM here, given in another zone than the machine's own: what is shown is this machine's. time.Local stays as
	// it is, as changing it races with the servers of tests before this one.
	given := func(month time.Month, day, hour, minute int) string {
		return time.Date(2026, month, day, hour, minute, 0, 0, time.Local).In(time.FixedZone("", 5*3600+45*60)).Format(time.RFC3339)
	}
	broken, signIn, jobs := false, true, true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.URL.Path != "/api/v1/auth/login" {
			t.Errorf("it only looks: %s %s", r.Method, r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/v1/auth/login":
			if !signIn {
				http.Error(w, `{"Error":"wrong password"}`, http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"AccessToken":"tok"}`))
		case "/api/v1/backups":
			if !jobs {
				http.Error(w, `{"Error":"starting"}`, http.StatusServiceUnavailable)
				return
			}
			ran := `"LastBackupFinished":"` + time.Now().UTC().Format("20060102T150405Z") + `"`
			w.Write([]byte(`[{"Backup":{"ID":"1","Name":"Homelab AppData","Metadata":{` + ran + `}}},{"Backup":{"ID":"2","Name":"Homelab Photos","Metadata":{"LastErrorDate":"20261230T103000Z","LastErrorMessage":"folder-missing"}}}]`))
		case "/api/v1/backup/1/filesets":
			if broken {
				http.Error(w, `{"Error":"database is locked"}`, http.StatusInternalServerError)
				return
			}
			w.Write([]byte(`[{"Version":0,"Time":"` + given(12, 31, 5, 30) + `"},{"Version":1,"Time":"` + given(12, 30, 5, 30) + `"},{"Version":2,"Time":"` + given(12, 1, 5, 30) + `"}]`))
		case "/api/v1/snapshots":
			w.Write([]byte(`{"snapshots":[{"id":"a","rootID":"k1","startTime":"` + given(12, 28, 22, 45) + `"}]}`))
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
	inOrder(out, "Homelab AppData", "Thu, Dec 31 2026, 5:30 AM", "Wed, Dec 30 2026, 5:30 AM", "Tue, Dec 1 2026, 5:30 AM", "Homelab Photos", "No backup finished on this computer yet", "Kopia", "Mon, Dec 28 2026, 10:45 PM")

	broken = true
	out, code = homelabCmd(t, root, "", "restore")
	if code == 0 {
		t.Errorf("one that can't be read passed:\n%s", out)
	}
	inOrder(out, "Homelab AppData", "Could not be read", "Kopia", "Mon, Dec 28 2026, 10:45 PM", "Homelab AppData: ")

	// Duplicati not answering as it should, or not at all: a row, and Kopia's nights all the same.
	broken = false
	duplicatiOut := func(what string) {
		t.Helper()
		out, code := homelabCmd(t, root, "", "restore")
		if code == 0 {
			t.Errorf("%s passed:\n%s", what, out)
		}
		inOrder(out, "Duplicati", "Could not be read", "Kopia", "Mon, Dec 28 2026, 10:45 PM", "Duplicati: ")
	}
	signIn = false
	duplicatiOut("a wrong password")
	signIn, jobs = true, false
	duplicatiOut("no list of jobs")
	jobs = true
	gone, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, closed, _ := net.SplitHostPort(gone.Addr().String())
	gone.Close()
	envFile := filepath.Join(root, ".env")
	env, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envFile, []byte(strings.Replace(string(env), "DUPLICATI_PORT="+port, "DUPLICATI_PORT="+closed, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	duplicatiOut("a Duplicati that is stopped")
}
