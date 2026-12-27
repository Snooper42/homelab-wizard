package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/turn"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// lostEngine is a Mac whose OrbStack lost a drive: Navidrome's folder answers "Bad file descriptor" until a restart helps.
type lostEngine struct {
	docker.FakeRunner
	lost, helps bool
	away        bool // it doesn't answer after its restart
	slow        int  // looks after the restart before Navidrome runs again
	restarts    int
}

func (e *lostEngine) Output(ctx context.Context, bin string, args ...string) ([]byte, error) {
	switch {
	case e.restarts > 0 && e.away:
		return nil, errors.New("Cannot connect to the Docker daemon")
	case args[0] == "ps" && e.restarts > 0:
		e.slow--
		e.Containers[0].Running = e.slow < 0
	case args[0] == "exec":
		if e.lost {
			return nil, errors.New("ls: /music: Bad file descriptor")
		}
		return []byte("Artist"), nil
	}
	return e.FakeRunner.Output(ctx, bin, args...)
}

// The owner's Mac, Dec 27: OrbStack itself had lost the drive, so restarting Navidrome brought nothing, and only quitting
// OrbStack and opening it again did. Home's button does that, and says it is back only once every app reads it.
func TestRestartingOrbStackBringsTheDriveBack(t *testing.T) {
	has, engine, back, apps, poll := jobscmd.HasFiles, jobscmd.RestartEngine, jobscmd.EngineWait, jobscmd.AppsWait, jobscmd.ReconnectPoll
	t.Cleanup(func() {
		jobscmd.HasFiles, jobscmd.RestartEngine, jobscmd.EngineWait, jobscmd.AppsWait, jobscmd.ReconnectPoll = has, engine, back, apps, poll
	})
	jobscmd.HasFiles = func(string) bool { return true }
	jobscmd.EngineWait, jobscmd.AppsWait, jobscmd.ReconnectPoll = 100*time.Millisecond, 500*time.Millisecond, time.Millisecond
	const music = "/Volumes/Drive/music"

	for _, c := range []struct {
		name     string
		e        lostEngine
		os       string
		sessions string // what plays
		before   func(t *testing.T, root string)
		quits    error // what restarting OrbStack said
		args     string
		restarts int
		says     string // in its error, or in what it printed when it went well
		fails    bool
	}{
		{name: "it helps, and the app takes a while to start", e: lostEngine{lost: true, helps: true, slow: 5}, restarts: 1, says: "the drive is back for Navidrome"},
		{name: "every app reads its drive: nothing is stopped", says: "every app reads its drive"},
		{name: "it didn't help", e: lostEngine{lost: true}, restarts: 1, fails: true, says: "Navidrome still can't read the drive: restart the Mac"},
		{name: "the app never started again", e: lostEngine{lost: true, helps: true, slow: 1 << 30}, restarts: 1, fails: true, says: "Navidrome still can't read the drive"},
		{name: "OrbStack didn't come back", e: lostEngine{lost: true, away: true}, restarts: 1, fails: true, says: "didn't come back: open it on the Mac"},
		{name: "OrbStack didn't open", e: lostEngine{lost: true}, quits: errors.New("OrbStack didn't open again"), restarts: 1, fails: true, says: "didn't open again"},
		{name: "a film plays", e: lostEngine{lost: true}, sessions: `[{"NowPlayingItem":{"Name":"A film"}}]`, fails: true, says: "something is playing"},
		{name: "Library works", e: lostEngine{lost: true}, fails: true, says: "Library is still working", before: func(t *testing.T, root string) {
			if _, err := media.Acquire(root, "music", "cleanup", ""); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "another job runs", e: lostEngine{lost: true}, fails: true, says: "“the nightly backup” is still running", before: func(t *testing.T, root string) {
			release, err := turn.Hold(context.Background(), root, "the nightly backup")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(release)
		}},
		{name: "only a look", e: lostEngine{lost: true}, args: "reconnect", fails: true, says: cli.ErrPreview.Error()},
		{name: "Docker Desktop on a Mac", e: lostEngine{lost: true, FakeRunner: docker.FakeRunner{InfoJSON: `{"OperatingSystem":"Docker Desktop"}`}}, fails: true, says: "the apps run in Docker Desktop"},
		{name: "not a Mac", os: "linux", e: lostEngine{lost: true}, fails: true, says: "open it again"},
		{name: "a word it doesn't know", args: "eject --apply", fails: true, says: "usage"},
	} {
		t.Run(c.name, func(t *testing.T) {
			jf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(c.sessions))
			}))
			defer jf.Close()
			if c.sessions == "" {
				c.sessions = `[{}]`
			}
			root, _ := clitest.RepoCopy(t)
			if err := os.WriteFile(filepath.Join(root, ".env"), []byte("JELLYFIN_API_KEY=k\nJELLYFIN_PORT="+jf.URL[strings.LastIndex(jf.URL, ":")+1:]+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if c.before != nil {
				c.before(t, root)
			}
			var said bytes.Buffer
			h, err := newHomelab(&ui.UI{Out: &said}, root)
			if err != nil {
				t.Fatal(err)
			}
			if c.os == "" {
				c.os = "darwin"
			}
			h.Host = host.For(c.os)
			e := &c.e
			e.Containers = []docker.FakeContainer{{Name: "navidrome", Service: "navidrome", Project: "homelab_media", Running: true, Mounts: []docker.Mount{{Type: "bind", Source: music, Target: "/music"}}}}
			h.Client = &docker.Client{Runner: e, Bin: "docker"}
			jobscmd.RestartEngine = func(context.Context, host.Profile) error {
				e.restarts++
				if _, busy := turn.First(root); !busy {
					t.Error("other jobs could start while every app is stopped")
				}
				e.lost = e.lost && !e.helps
				return c.quits
			}
			if c.args == "" {
				c.args = "reconnect --apply"
			}
			err = h.JobsCmd().DrivesCmd(context.Background(), strings.Fields(c.args))
			h.ReleaseTurn()
			words := said.String()
			if err != nil {
				words = err.Error()
			}
			if (err != nil) != c.fails || !strings.Contains(words, c.says) || e.restarts != c.restarts {
				t.Fatalf("err %v, %d restarts, want %q and %d\n%s", err, e.restarts, c.says, c.restarts, said.String())
			}
			_, held := os.Stat(filepath.Join(root, "data", "watchdog.lock"))
			if held == nil {
				t.Error("the watchdog is still kept waiting")
			}
			lately, err := history.List(root, history.Filter{})
			if err != nil {
				t.Fatal(err)
			}
			told := false
			for _, x := range lately {
				told = told || strings.Contains(x.Text, "the drive is back")
			}
			if told != (c.restarts == 1 && !c.fails) {
				t.Errorf("Lately says it is back: %v", told)
			}
		})
	}
}
