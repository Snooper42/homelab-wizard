package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func onDrive(service string) docker.Container {
	const music = "/Volumes/Hobbies/music"
	return docker.Container{ID: "id-" + service, Name: service, Running: true, Labels: map[string]string{"com.docker.compose.project": "homelab_media", "com.docker.compose.service": service},
		Binds: []string{music}, Mounts: []docker.Mount{{Type: "bind", Source: "/Users/me/data", Target: "/data"}, {Type: "bind", Source: music, Target: "/music"}}}
}

// The owner (Dec 27): Navidrome ran and answered with every album greyed out. The drive had dropped out and come back,
// and its folder said "Bad file descriptor" there while the Mac listed 2,598 folders.
func TestAnAppThatLostItsDriveIsTold(t *testing.T) {
	yes := func(string) bool { return true }
	for _, c := range []struct {
		name, out string
		err       error
		has       func(string) bool
		want      string
	}{
		{"its handle went stale", "", errors.New("ls: /music: Bad file descriptor"), yes, "/Volumes/Hobbies"},
		{"an empty folder left behind", "", nil, yes, "/Volumes/Hobbies"},
		{"it reads it", "Artist\n", nil, yes, ""},
		{"no ls in it", "", errors.New(`exec: "ls": executable file not found in $PATH`), yes, ""},
		{"not allowed to look", "", errors.New("ls: /music: Permission denied"), yes, ""},
		{"empty, or unplugged, here too", "", nil, func(string) bool { return false }, ""},
	} {
		run := &docker.FakeRunner{Exec: func(string, []string) (string, error) { return c.out, c.err }}
		if got := jobscmd.LostDrive(context.Background(), &docker.Client{Runner: run, Bin: "docker"}, onDrive("navidrome"), c.has); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	stopped := onDrive("navidrome")
	stopped.Running = false
	if got := jobscmd.LostDrive(context.Background(), nil, stopped, yes); got != "" {
		t.Errorf("a stopped app lost %q", got)
	}
}

func TestAnAppThatLostItsDriveIsRestartedOnce(t *testing.T) {
	there, has := jobscmd.DriveThere, jobscmd.HasFiles
	jobscmd.DriveThere, jobscmd.HasFiles = func(string) bool { return true }, func(string) bool { return true }
	t.Cleanup(func() { jobscmd.DriveThere, jobscmd.HasFiles = there, has })
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	run, lost := &docker.FakeRunner{}, true
	run.Exec = func(c string, _ []string) (string, error) {
		// A restart brings it back.
		if n := len(run.Calls); n > 1 && strings.HasSuffix(run.Calls[n-2], "restart id-navidrome") {
			lost = false
		}
		if c == "id-navidrome" && lost {
			return "", errors.New("ls: /music: Bad file descriptor")
		}
		return "Artist", nil
	}
	client, apps := &docker.Client{Runner: run, Bin: "docker"}, []docker.Container{onDrive("navidrome"), onDrive("beets")}
	restarts := func() (n int) {
		for _, c := range run.Calls {
			if strings.Contains(c, "restart ") {
				n++
			}
		}
		return n
	}
	look := func(env map[string]string, scheduled bool, at time.Time) error {
		r := h.jobsCmd().LostDrives(context.Background(), client, apps, env, scheduled, at)
		if len(r) != 1 {
			t.Fatalf("results %v", r)
		}
		return r[0].Err
	}
	now := time.Now()
	// Check now, and with restarts turned off: said, and left alone.
	if look(nil, false, now) == nil || look(map[string]string{"AUTO_HEAL": "false"}, true, now) == nil || restarts() != 0 {
		t.Fatalf("restarted when it may not:\n%s", strings.Join(run.Calls, "\n"))
	}
	if err := look(nil, true, now); err != nil || restarts() != 1 || !slices.ContainsFunc(run.Calls, func(c string) bool { return strings.HasSuffix(c, "restart id-navidrome") }) {
		t.Fatalf("err %v, calls:\n%s", err, strings.Join(run.Calls, "\n"))
	}
	// Lost again 15 minutes later: not again and again, and what helps is said.
	lost = true
	if err := look(nil, true, now.Add(15*time.Minute)); err == nil || !strings.Contains(err.Error(), "Navidrome can't read it: quit ") || restarts() != 1 {
		t.Fatalf("err %v, %d restarts", err, restarts())
	}
	if err := look(nil, true, now.Add(7*time.Hour)); err != nil || restarts() != 2 {
		t.Fatalf("err %v, %d restarts", err, restarts())
	}
	// No app on a drive: no check at all.
	if r := h.jobsCmd().LostDrives(context.Background(), client, []docker.Container{{ID: "x", Running: true}}, nil, true, now); r != nil {
		t.Errorf("checked %v", r)
	}
}

// A film from a TorBox link plays on with the drive lost: the restart waits for it to end.
func TestALostDriveWaitsForWhatPlays(t *testing.T) {
	there, has := jobscmd.DriveThere, jobscmd.HasFiles
	jobscmd.DriveThere, jobscmd.HasFiles = func(string) bool { return true }, func(string) bool { return true }
	t.Cleanup(func() { jobscmd.DriveThere, jobscmd.HasFiles = there, has })
	sessions := `[{"NowPlayingItem":{"Name":"A film"}}]`
	jf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sessions)) }))
	defer jf.Close()
	env := map[string]string{"JELLYFIN_API_KEY": "k", "JELLYFIN_PORT": jf.URL[strings.LastIndex(jf.URL, ":")+1:]}
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	run := &docker.FakeRunner{}
	restarted := func(id string) bool {
		return slices.ContainsFunc(run.Calls, func(c string) bool { return strings.HasSuffix(c, "restart id-"+id) })
	}
	run.Exec = func(c string, _ []string) (string, error) {
		if restarted(strings.TrimPrefix(c, "id-")) {
			return "Artist", nil
		}
		return "", errors.New("ls: /music: Bad file descriptor")
	}
	client := &docker.Client{Runner: run, Bin: "docker"}
	look := func() {
		if r := h.jobsCmd().LostDrives(context.Background(), client, []docker.Container{onDrive("jellyfin"), onDrive("decypharr"), onDrive("navidrome")}, env, true, time.Now()); len(r) != 1 || r[0].Err != nil {
			t.Fatalf("results %v", r)
		}
	}
	look()
	if restarted("jellyfin") || restarted("decypharr") || !restarted("navidrome") {
		t.Fatalf("while a film plays:\n%s", strings.Join(run.Calls, "\n"))
	}
	// It ended: the next pass doesn't wait the 6 hours a tried restart does.
	sessions = `[{}]`
	look()
	if !restarted("jellyfin") || !restarted("decypharr") {
		t.Fatalf("once it ended:\n%s", strings.Join(run.Calls, "\n"))
	}
}

// The runtime itself lost the drive: one restart shows it, the others are left running, and it isn't called fixed.
func TestARestartThatDoesntHelpIsSaid(t *testing.T) {
	there, has := jobscmd.DriveThere, jobscmd.HasFiles
	jobscmd.DriveThere, jobscmd.HasFiles = func(string) bool { return true }, func(string) bool { return true }
	t.Cleanup(func() { jobscmd.DriveThere, jobscmd.HasFiles = there, has })
	root, _ := clitest.RepoCopy(t)
	var out bytes.Buffer
	h, err := newHomelab(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}
	run := &docker.FakeRunner{Exec: func(string, []string) (string, error) { return "", errors.New("ls: /music: Bad file descriptor") }}
	r := h.jobsCmd().LostDrives(context.Background(), &docker.Client{Runner: run, Bin: "docker"}, []docker.Container{onDrive("navidrome"), onDrive("beets")}, nil, true, time.Now())
	if len(r) != 1 || r[0].Err == nil || !strings.Contains(r[0].Err.Error(), "can't read it: quit ") || !strings.HasPrefix(r[0].Err.Error(), "Navidrome, ") {
		t.Fatalf("results %v", r)
	}
	if n := strings.Count(strings.Join(run.Calls, "\n"), "restart id-"); n != 1 {
		t.Errorf("%d restarts, want 1:\n%s", n, strings.Join(run.Calls, "\n"))
	}
	if strings.Contains(out.String(), "restarted, their drive") {
		t.Errorf("called fixed: %s", out.String())
	}
}
