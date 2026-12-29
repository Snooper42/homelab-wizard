package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/qbitconf"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// homelab wire --qbit-password writes qBittorrent's login while it is stopped
// (it saves its own settings as it stops) and starts it again; the password
// itself is said and written nowhere. Noted as it stops, it is started again
// even if this machine goes down there.
func TestQbitPasswordIsGivenWhileStopped(t *testing.T) {
	refuse := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuse || r.FormValue("username") != "owner" || r.FormValue("password") != "a-made-up-password" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "QBT_SID_8082", Value: "x"})
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	_, port, _ := strings.Cut(strings.TrimPrefix(srv.URL, "http://"), ":")
	defer func(d time.Duration) { appscmd.WireWait = d }(appscmd.WireWait)
	appscmd.WireWait = time.Millisecond
	root, _ := clitest.RepoCopy(t, "QBITTORRENT_USER=owner", "QBITTORRENT_PASSWORD=a-made-up-password", "QBITTORRENT_PORT="+port)
	conf := filepath.Join(root, "data", "appdata", "qbittorrent", qbitconf.Path)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "qbittorrent", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "qbittorrent"}})

	// Never started: nothing to write in, so it isn't stopped for nothing.
	if out, code := homelabCmd(t, root, "", "wire", "--qbit-password"); code == 0 || !strings.Contains(out, "start it once") {
		t.Fatalf("no settings file (exit %d):\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "stop qbittorrent") {
		t.Fatalf("stopped for nothing:\n%s", log)
	}

	if err := os.MkdirAll(filepath.Dir(conf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conf, []byte("[Preferences]\nWebUI\\Username=admin\nDownloads\\SavePath=/data/\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "wire", "--qbit-password")
	log := clitest.ReadCalls(t, calls)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if stop, start := strings.Index(log, "stop qbittorrent"), strings.LastIndex(log, "start qbittorrent"); stop < 0 || start < stop {
		t.Fatalf("stopped, then started again:\n%s", log)
	}
	got, err := os.ReadFile(conf)
	if err != nil {
		t.Fatal(err)
	}
	if !qbitconf.Verify(got, "a-made-up-password") || !strings.Contains(string(got), `WebUI\Username=owner`) || !strings.Contains(string(got), `Downloads\SavePath=/data/`) {
		t.Errorf("its settings:\n%s", got)
	}
	if strings.Contains(string(got)+out+log, "a-made-up-password") {
		t.Error("the password itself is written or said")
	}
	if r := stopped.Load(stopped.Path(root)); len(r) != 0 {
		t.Errorf("still noted as stopped: %+v", r)
	}

	if !strings.Contains(out, "signs in with the password") {
		t.Errorf("tried, and not said:\n%s", out)
	}

	// It still refuses it: never said to work (it was, with 5.3).
	refuse = true
	if out, code := homelabCmd(t, root, "", "wire", "--qbit-password"); code == 0 || !strings.Contains(out, "still refuses") || strings.Contains(out, "signs in with") {
		t.Errorf("refused (exit %d):\n%s", code, out)
	}
	// No answer in time: given, and said not to be tried yet.
	srv.Close()
	if out, code := homelabCmd(t, root, "", "wire", "--qbit-password"); code != 0 || !strings.Contains(out, "hasn't answered yet") || strings.Contains(out, "signs in with") {
		t.Errorf("no answer (exit %d):\n%s", code, out)
	}

	// It doesn't start (this machine went down there, say): noted as the job's,
	// so the awake job starts it, not as stopped by you.
	t.Setenv("FAKE_START_FAILS", "qbittorrent")
	if out, code := homelabCmd(t, root, "", "wire", "--qbit-password"); code == 0 {
		t.Fatalf("a start that failed reads as done:\n%s", out)
	}
	if r := stopped.Load(stopped.Path(root)); r["qbittorrent"].Why != stopped.ForAJob {
		t.Errorf("not noted as the job's: %+v", r)
	}
}

// The login is written in qBittorrent's own folder only: settings that are a
// link to a file elsewhere are not read, and it isn't stopped for them.
func TestQbitPasswordStaysInItsFolder(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "QBITTORRENT_USER=owner", "QBITTORRENT_PASSWORD=a-made-up-password", "QBITTORRENT_PORT=1")
	defer func(d time.Duration) { appscmd.WireWait = d }(appscmd.WireWait)
	appscmd.WireWait = time.Millisecond
	calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "qbittorrent", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "qbittorrent"}})
	outside := filepath.Join(t.TempDir(), "theirs")
	if err := os.WriteFile(outside, []byte("something of theirs\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(root, "data", "appdata", "qbittorrent", qbitconf.Path)
	if err := os.MkdirAll(filepath.Dir(conf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, conf); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if out, code := homelabCmd(t, root, "", "wire", "--qbit-password"); code == 0 {
		t.Errorf("taken as its settings:\n%s", out)
	}
	if data, _ := os.ReadFile(outside); string(data) != "something of theirs\n" {
		t.Errorf("the file elsewhere now holds %q", data)
	}
	if fi, err := os.Lstat(conf); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		data, _ := os.ReadFile(conf)
		t.Errorf("a copy is in its folder: %q", data)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "stop qbittorrent") {
		t.Errorf("stopped for nothing:\n%s", log)
	}
}
