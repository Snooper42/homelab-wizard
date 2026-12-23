package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	root, _ := clitest.RepoCopy(t, "QBITTORRENT_USER=owner", "QBITTORRENT_PASSWORD=a-made-up-password")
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
