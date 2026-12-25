package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// quickMoves has a moved app looked at at once, not for minutes.
func quickMoves(t *testing.T) {
	t.Helper()
	wait, look := appscmd.MoveWait, appscmd.MoveLook
	appscmd.MoveWait, appscmd.MoveLook = 50*time.Millisecond, time.Millisecond
	t.Cleanup(func() { appscmd.MoveWait, appscmd.MoveLook = wait, look })
}

// movedOver has the old containers stop, and the apps of the homelab run
// once started.
func movedOver(t *testing.T, old []docker.FakeContainer, now ...docker.FakeContainer) {
	t.Helper()
	quickMoves(t)
	off := make([]docker.FakeContainer, len(old))
	for i, c := range old {
		c.Running = false
		off[i] = c
	}
	clitest.AfterStop(t, off)
	clitest.AfterUp(t, append(off, now...))
}

func TestAdoptStopsTheOldContainerAndStartsTheApp(t *testing.T) {
	old := []docker.FakeContainer{{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true}}
	calls := clitest.FakeDocker(t, old)
	movedOver(t, old, docker.FakeContainer{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden"})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "adopt", "vaultwarden")
	if code != 0 || !strings.Contains(out, "from container vaultwarden") || !strings.Contains(out, "Preview only") {
		t.Fatalf("preview exit %d:\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "stop") {
		t.Fatalf("the preview stopped something:\n%s", log)
	}
	out, code = homelabCmd(t, root, "", "adopt", "vaultwarden", "--apply")
	if code != 0 || !strings.Contains(out, "To go back: homelab remove vaultwarden --apply, then docker update --restart unless-stopped vaultwarden && docker start vaultwarden") {
		t.Fatalf("adopt exit %d:\n%s", code, out)
	}
	// Its restart policy goes too: started again with the machine, it would take the app's port back.
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "stop vaultwarden") || !strings.Contains(out, "Start in the homelab") || !strings.Contains(log, "update --restart no vaultwarden") {
		t.Fatalf("docker was not called as expected:\n%s\n%s", log, out)
	}
}

// An app that couldn't start in the homelab (a key missing from .env) is
// never adopted: the old container keeps running, nothing is copied, and
// it says why (Dec 17: the owner's Decypharr was stopped, then its start
// held for TORBOX_API_KEY). With the key set, the adoption goes ahead.
func TestAdoptChecksTheStartBeforeStoppingAnything(t *testing.T) {
	old := []docker.FakeContainer{{Name: "decypharr", Image: "cy01/blackhole:latest", Running: true, Project: "homelab-torbox", Service: "decypharr"}}
	calls := clitest.FakeDocker(t, old)
	movedOver(t, old, docker.FakeContainer{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "decypharr"})
	root, _ := clitest.RepoCopy(t, "DECYPHARR_API_TOKEN=dtok")
	out, code := homelabCmd(t, root, "", "adopt", "decypharr", "--apply")
	if code == 0 || !strings.Contains(out, "decypharr wouldn't start: set TORBOX_API_KEY in .env first") || !strings.Contains(out, "nothing was changed") {
		t.Fatalf("adopted without its key (exit %d):\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "stop decypharr") || strings.Contains(log, "cp -a") {
		t.Fatalf("the old container was stopped or copied though its start was held:\n%s", log)
	}

	root, _ = clitest.RepoCopy(t, "DECYPHARR_API_TOKEN=dtok", "TORBOX_API_KEY=tb")
	if out, code = homelabCmd(t, root, "", "adopt", "decypharr", "--apply"); code != 0 || strings.Contains(out, "wouldn't start") {
		t.Fatalf("with its key (exit %d):\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "stop decypharr") {
		t.Fatalf("not adopted with its key set:\n%s", log)
	}
}

// An adoption whose copy runs out of space leaves the homelab as it found
// it: the old container it stopped runs again, nothing is started in its
// place, and it says where the part copied is.
func TestAnAdoptionThatCannotCopyStartsTheOldContainerAgain(t *testing.T) {
	old := t.TempDir()
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true,
			Mounts: []docker.Mount{{Type: "bind", Source: old, Target: "/data", Writable: true}}},
	})
	root, _ := clitest.RepoCopy(t)
	t.Setenv("FAKE_COPY_FAILS", "1")
	out, code := homelabCmd(t, root, "", "adopt", "vaultwarden", "--apply")
	if code == 0 || !strings.Contains(out, "not adopted, and running as before: vaultwarden") || !strings.Contains(out, "move it aside before trying again") {
		t.Fatalf("a copy that failed (exit %d):\n%s", code, out)
	}
	log := clitest.ReadCalls(t, calls)
	stop, start := strings.Index(log, "stop vaultwarden"), strings.Index(log, "\nstart vaultwarden")
	if stop < 0 || start < stop {
		t.Errorf("the old container was not started again after its stop:\n%s", log)
	}
	if strings.Contains(log, " up ") || strings.Contains(out, "Start in the homelab") {
		t.Errorf("the app was started without its data:\n%s", log)
	}
}

// A server someone set up themselves: what can come along whole is ready,
// and each of the others says what would be left behind.
func TestMoveInFindsEveryAppAndHoldsWhatWouldNotComeWhole(t *testing.T) {
	data := func(from, to string) docker.Mount {
		return docker.Mount{Type: "bind", Source: from, Target: to, Writable: true}
	}
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true, Mounts: []docker.Mount{data("/srv/vw", "/data"), data("/etc/localtime", "/etc/localtime")}},
		{Name: "sonarr", Image: "hotio/sonarr:latest", Running: true, Mounts: []docker.Mount{data("/srv/sonarr", "/config"), data("/mnt/shows", "/tv")}},
		{Name: "docs-web-1", Image: "docmost/docmost:latest", Running: true, Project: "docs", Service: "web"},
		{Name: "docs-db-1", Image: "postgres:9.6", Running: true, Project: "docs", Service: "db", Mounts: []docker.Mount{data("/srv/pg", "/var/lib/postgresql/data")}},
		{Name: "links", Image: "ghcr.io/linkwarden/linkwarden:latest", Running: true},
		{Name: "my-bot", Image: "me/bot:1", Running: true},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "--json", "adopt", "--all")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var line struct {
		Type string
		Data api.MoveInPlan
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &line); err != nil || line.Type != "movein-plan" {
		t.Fatalf("%v:\n%s", err, out)
	}
	got := map[string]api.MoveInApp{}
	for _, a := range line.Data.Apps {
		got[a.ID] = a
	}
	if v := got["vaultwarden"]; !v.Ready || len(v.Why) > 0 || len(v.From) != 1 {
		t.Errorf("vaultwarden: %+v", v)
	}
	for id, why := range map[string]string{"sonarr": "its /tv is /mnt/shows, but Settings says", "docmost": "PostgreSQL 9", "linkwarden": "its database (linkwarden-db) wasn't found"} {
		if a := got[id]; a.Ready || !strings.Contains(strings.Join(a.Why, "\n"), why) {
			t.Errorf("%s: %+v, want %q", id, a, why)
		}
	}
	if len(line.Data.Others) != 1 || line.Data.Others[0] != "my-bot" {
		t.Errorf("others: %v (docmost's database is its own)", line.Data.Others)
	}
	if out, _ = homelabCmd(t, root, "", "adopt", "--all"); !strings.Contains(out, "left running as they are: my-bot") || !strings.Contains(out, "stays as it is") {
		t.Errorf("in words:\n%s", out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "stop ") || strings.Contains(log, "cp -a") {
		t.Errorf("looking changed something:\n%s", log)
	}
}

// One that doesn't come up in the homelab runs again as before, on its own
// data, and the copy is set aside so moving in can be tried again.
func TestMoveInPutsBackAnAppThatDoesNotStart(t *testing.T) {
	old := []docker.FakeContainer{{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true,
		Mounts: []docker.Mount{{Type: "bind", Source: t.TempDir(), Target: "/data", Writable: true}}}}
	for name, bad := range map[string]docker.FakeContainer{
		"isn't well":       {Running: true, Health: "unhealthy"},
		"keeps restarting": {Running: true, Restarts: 9},
		"didn't start":     {ExitCode: 1},
	} {
		calls := clitest.FakeDocker(t, old)
		bad.Name, bad.Image, bad.Project, bad.Service = "homelab_security-vaultwarden-1", "vaultwarden/server:latest", "homelab_security", "vaultwarden"
		movedOver(t, old, bad)
		if bad.Restarts > 0 {
			appscmd.MoveWait = time.Hour // not waited out
		}
		root, _ := clitest.RepoCopy(t)
		out, code := homelabCmd(t, root, "", "adopt", "--all", "--apply")
		if code == 0 || !strings.Contains(out, name) || !strings.Contains(out, "running as before: vaultwarden") {
			t.Fatalf("%s: exit %d:\n%s", name, code, out)
		}
		log := clitest.ReadCalls(t, calls)
		if gone, back := strings.Index(log, "rm -f "), strings.LastIndex(log, "\nstart vaultwarden"); gone < 0 || back < gone {
			t.Errorf("%s: the new one should go, then the old one start:\n%s", name, log)
		}
		if aside, _ := filepath.Glob(filepath.Join(root, "data", "appdata", "vaultwarden.not-moved-*")); len(aside) != 1 {
			t.Errorf("%s: the copy wasn't set aside: %v", name, aside)
		}
		if _, err := os.Stat(filepath.Join(root, "data", "appdata", "vaultwarden")); err == nil {
			t.Errorf("%s: a copy in the way of trying again", name)
		}
	}
}

func TestMoveInMovesWhatIsReady(t *testing.T) {
	old := []docker.FakeContainer{
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true},
		{Name: "links", Image: "ghcr.io/linkwarden/linkwarden:latest", Running: true},
	}
	calls := clitest.FakeDocker(t, old)
	movedOver(t, old, docker.FakeContainer{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden"})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "adopt", "--all", "--apply")
	if code != 0 || !strings.Contains(out, "all moved in") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "stop vaultwarden") || strings.Contains(log, "stop links") {
		t.Errorf("only the ready one stops:\n%s", log)
	}
}
