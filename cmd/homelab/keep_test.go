package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// ntfyWith is ntfy's container with its own folder, a file it only reads,
// and a folder outside the homelab.
func ntfyWith(root, imageID string) docker.FakeContainer {
	return docker.FakeContainer{Name: "ntfy", Image: "binwiederhier/ntfy:latest", ImageID: imageID, Running: true, Project: "homelab_security", Service: "ntfy",
		Mounts: []docker.Mount{
			{Type: "bind", Source: filepath.Join(root, "data", "appdata", "ntfy"), Target: "/var/lib/ntfy", Writable: true},
			{Type: "bind", Source: filepath.Join(root, "config", "ntfy"), Target: "/etc/ntfy", Writable: false},
			{Type: "bind", Source: filepath.Join(root, "recovery-staging"), Target: "/staging", Writable: true},
			{Type: "volume", Name: "homelab_security_ntfy-cache", Target: "/var/cache/ntfy", Writable: true},
			{Type: "volume", Name: "0123456789abcdef", Target: "/tmp", Writable: true},
		}}
}

func TestUpdateKeepsACopyFirst(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	_ = os.MkdirAll(filepath.Join(root, "data", "appdata", "ntfy"), 0o755)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:old")})

	// No newer image: no copy, and ntfy is not stopped.
	t.Setenv("FAKE_IMAGE_ID", "sha256:old")
	if out, code := homelabCmd(t, root, "", "update", "ntfy"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if strings.Contains(clitest.ReadCalls(t, calls), "stop ntfy") || len(backup.Copies(filepath.Join(root, "recovery-staging"), "ntfy")) > 0 {
		t.Fatalf("copied with no newer image:\n%s", clitest.ReadCalls(t, calls))
	}

	// A newer image: stopped, its folder and volume copied, then started on it.
	t.Setenv("FAKE_IMAGE_ID", "sha256:new")
	out, code := homelabCmd(t, root, "", "update", "ntfy")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	log := clitest.ReadCalls(t, calls)
	pull, stop, tar, up := strings.Index(log, "pull --ignore-buildable --quiet ntfy"), strings.Index(log, "stop ntfy"), strings.Index(log, "tar czf"), strings.LastIndex(log, "up --detach ntfy")
	if pull < 0 || stop < pull || tar < stop || up < tar {
		t.Fatalf("pull, stop, copy, then up:\n%s", log)
	}
	cp, ok := backup.LatestCopy(filepath.Join(root, "recovery-staging"), "ntfy")
	if !ok || cp.ImageID != "sha256:old" || len(cp.Mounts) != 2 {
		t.Fatalf("copy: %+v", cp)
	}
	for _, m := range cp.Mounts {
		if st, err := os.Stat(filepath.Join(cp.Dir, m.Archive)); err != nil || st.Size() == 0 {
			t.Errorf("%s: no archive", m.Source)
		}
	}
	if cp.Mounts[0].Kind != "folder" || cp.Mounts[1].Source != "homelab_security_ntfy-cache" || !strings.Contains(out, "copied data/appdata/ntfy, homelab_security_ntfy-cache") {
		t.Errorf("copy %+v\n%s", cp.Mounts, out)
	}

	// Over UPDATE_COPY_LIMIT: left out, and said.
	t.Setenv("FAKE_DU_KB", "3000000")
	out, code = homelabCmd(t, root, "", "update", "ntfy")
	if code != 0 || !strings.Contains(out, "not copied") || !strings.Contains(out, "UPDATE_COPY_LIMIT") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if cs := backup.Copies(filepath.Join(root, "recovery-staging"), "ntfy"); len(cs) != 1 || len(cs[0].Skipped) != 2 {
		t.Errorf("only the newest copy is kept, with both left out: %+v", cs)
	}
}

// An app an update stops is noted before it stops, so that this machine going
// down right then doesn't leave it off for good: Docker starts no container it
// was told to stop. The awake job starts it; one updated to its end is no
// longer noted.
func TestAnUpdateNotesTheAppItStops(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	_ = os.MkdirAll(filepath.Join(root, "data", "appdata", "ntfy"), 0o755)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:old")})
	t.Setenv("FAKE_IMAGE_ID", "sha256:new")
	seen := filepath.Join(t.TempDir(), "stopped.json")
	t.Setenv("FAKE_ON_STOP", stopped.Path(root)+">"+seen)
	if out, code := homelabCmd(t, root, "", "update", "ntfy"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	at := stopped.Load(seen)
	if at["ntfy"].Why != stopped.ForAJob {
		t.Fatalf("not noted as it stopped: %+v", at)
	}
	if r := stopped.Load(stopped.Path(root)); len(r) != 0 {
		t.Fatalf("still noted once updated: %+v", r)
	}

	// This machine went down there.
	if err := at.Save(stopped.Path(root)); err != nil {
		t.Fatal(err)
	}
	down := ntfyWith(root, "sha256:old")
	down.Running = false
	calls = clitest.FakeDocker(t, []docker.FakeContainer{down})
	var out bytes.Buffer
	h, err := newHomelab(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}
	client, err := h.Docker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	containers, err := client.Containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h.jobsCmd().StartWhenDue(context.Background(), client, containers, time.Now())
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "start ntfy") {
		t.Fatalf("left off:\n%s", log)
	}
	if r := stopped.Load(stopped.Path(root)); len(r) != 0 || !strings.Contains(out.String(), "started ntfy again: the job that had stopped it for a moment ended first") {
		t.Errorf("record %+v, said:\n%s", r, out.String())
	}
}

// One a person stopped, updated by name, is still theirs if the job ends first.
func TestAJobKeepsAPersonsStop(t *testing.T) {
	path := stopped.Path(t.TempDir())
	yours := stopped.Stop{Since: time.Now().Truncate(time.Second)}
	if err := (stopped.Record{"ntfy": yours}).Save(path); err != nil {
		t.Fatal(err)
	}
	if err := stopped.NoteForAJob(path, time.Now().Add(time.Hour), "ntfy"); err != nil {
		t.Fatal(err)
	}
	if err := stopped.JobDone(path, "ntfy"); err != nil {
		t.Fatal(err)
	}
	if got := stopped.Load(path)["ntfy"]; got.Why != "" || !got.Since.Equal(yours.Since) || !got.Until.IsZero() {
		t.Errorf("a person's stop became %+v", got)
	}
}

func TestRollbackPutsTheDataBack(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	_ = os.MkdirAll(filepath.Join(root, "data", "appdata", "ntfy"), 0o755)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:old")})
	t.Setenv("FAKE_IMAGE_ID", "sha256:new")
	if out, code := homelabCmd(t, root, "", "update", "ntfy"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	path := updates.HistoryPath(root)
	hist := updates.LoadHistory(path)
	hist.Apps["ntfy"] = &updates.Record{Ref: "binwiederhier/ntfy:latest", Current: "sha256:new", Previous: "sha256:old", Updated: time.Now().Add(-time.Hour)}
	if err := hist.Save(path); err != nil {
		t.Fatal(err)
	}
	calls = clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:new")})

	out, code := homelabCmd(t, root, "", "rollback", "ntfy")
	if code != 0 || !strings.Contains(out, "put back its data from just before the update") {
		t.Fatalf("preview: exit %d\n%s", code, out)
	}
	out, code = homelabCmd(t, root, "", "rollback", "ntfy", "--apply")
	log := clitest.ReadCalls(t, calls)
	if code != 0 || !strings.Contains(out, "what it held since is in recovery-staging/rolled-back/ntfy") {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
	// Today's set aside before anything is put back, then the earlier image.
	aside, load, up := strings.LastIndex(log, "tar czf"), strings.Index(log, "tar xzf"), strings.LastIndex(log, "up --detach --no-deps --force-recreate ntfy")
	if aside < 0 || load < aside || up < load {
		t.Fatalf("set aside, put back, then started:\n%s", log)
	}
	if r := stopped.Load(stopped.Path(root)); len(r) != 0 {
		t.Errorf("still noted as stopped once rolled back: %+v", r)
	}
	if dirs, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "rolled-back", "ntfy", "*", "*.tar.gz")); len(dirs) != 2 {
		t.Errorf("today's data set aside: %v", dirs)
	}

	// --data on its own, after a rollback that kept today's data.
	clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:old")})
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--data", "--apply"); code != 0 || !strings.Contains(out, "data is as it was before the update") {
		t.Fatalf("--data: exit %d\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--data", "--image-only"); code == 0 || !strings.Contains(out, "usage") {
		t.Errorf("both: exit %d\n%s", code, out)
	}
}

// An app the catalog moved to another image moves to it on its next update,
// with its data copied first, and goes back on a rollback. Before, the
// update asked after the image it was started from, which had nothing new:
// the app never moved, or moved with no copy.
func TestAnAppTheCatalogMovedToAnotherImage(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	_ = os.MkdirAll(filepath.Join(root, "data", "appdata", "ntfy"), 0o755)
	was := ntfyWith(root, "sha256:old")
	was.Image = "example/ntfy-before:latest"
	calls := clitest.FakeDocker(t, []docker.FakeContainer{was})
	ids := `{"example/ntfy-before:latest": "sha256:old", "binwiederhier/ntfy:latest": "sha256:new"}`
	if err := os.WriteFile(filepath.Join(filepath.Dir(calls), "imageids.json"), []byte(ids), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "update", "ntfy")
	log := clitest.ReadCalls(t, calls)
	stop, tar, up := strings.Index(log, "stop ntfy"), strings.Index(log, "tar czf"), strings.LastIndex(log, "up --detach ntfy")
	if code != 0 || stop < 0 || tar < stop || up < tar {
		t.Fatalf("exit %d; stop, copy, then up on the new image:\n%s\n%s", code, out, log)
	}
	cp, ok := backup.LatestCopy(filepath.Join(root, "recovery-staging"), "ntfy")
	if !ok || cp.ImageID != "sha256:old" || len(cp.Mounts) != 2 {
		t.Fatalf("copy: %+v", cp)
	}

	path := updates.HistoryPath(root)
	hist := updates.LoadHistory(path)
	hist.Apps["ntfy"] = &updates.Record{Ref: "example/ntfy-before:latest", Current: "sha256:new", Previous: "sha256:old", Updated: time.Now().Add(-time.Hour)}
	if err := hist.Save(path); err != nil {
		t.Fatal(err)
	}
	calls = clitest.FakeDocker(t, []docker.FakeContainer{ntfyWith(root, "sha256:new")})
	out, code = homelabCmd(t, root, "", "rollback", "ntfy", "--apply")
	// Up starts what its compose file names, so the earlier image takes that name.
	if log := clitest.ReadCalls(t, calls); code != 0 || !strings.Contains(log, "image tag homelab-rollback/ntfy:previous binwiederhier/ntfy:latest") {
		t.Fatalf("exit %d:\n%s\n%s", code, out, log)
	}
}
