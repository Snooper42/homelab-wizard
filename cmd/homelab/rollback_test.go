package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

func sonarr(imageID, health string) docker.FakeContainer {
	return docker.FakeContainer{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr:latest", ImageID: imageID, Running: true, Health: health,
		Project: "homelab_media_automation", Service: "sonarr"}
}

func TestUpdatesAreKeptAndRolledBack(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "AUTO_ROLLBACK=true")
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: c}}
	fake := &docker.FakeRunner{Containers: []docker.FakeContainer{sonarr("sha256:old", "")}}
	client := &docker.Client{Runner: fake, Bin: "docker"}
	ctx := context.Background()
	look := func() []string {
		cs, err := client.Containers(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return h.BackupCmd().TrackUpdates(ctx, client, cs, true)
	}

	look() // the first look notes the image
	fake.Containers = []docker.FakeContainer{sonarr("sha256:new", "unhealthy")}
	fake.Calls = nil
	if notes := look(); len(notes) != 0 {
		t.Fatalf("too soon to roll back: %v", notes)
	}
	if calls := strings.Join(fake.Calls, "\n"); !strings.Contains(calls, "image tag sha256:old homelab-rollback/sonarr:previous") {
		t.Fatalf("the old image is not kept:\n%s", calls)
	}
	path := updates.HistoryPath(root)
	hist := updates.LoadHistory(path)
	if !hist.CanRollBack("sonarr") {
		t.Fatalf("history: %+v", hist.Apps["sonarr"])
	}

	// Half an hour after the update it is still unhealthy: back it goes.
	hist.Apps["sonarr"].Updated = time.Now().Add(-30 * time.Minute)
	if err := hist.Save(path); err != nil {
		t.Fatal(err)
	}
	fake.Calls = nil
	notes := look()
	calls := strings.Join(fake.Calls, "\n")
	if len(notes) != 1 || !strings.Contains(notes[0], "went back") ||
		!strings.Contains(calls, "image tag homelab-rollback/sonarr:previous lscr.io/linuxserver/sonarr:latest") ||
		!strings.Contains(calls, "up --detach --no-deps --force-recreate sonarr") {
		t.Fatalf("rollback (%v):\n%s", notes, calls)
	}
	env, _ := envfile.Load(h.EnvFile)
	if v, _ := env.Get(updates.HeldKey); v != "sonarr" {
		t.Errorf("UPDATES_HELD = %q", v)
	}
	if updates.LoadHistory(path).CanRollBack("sonarr") {
		t.Error("after a rollback there is nothing left to go back to")
	}
}

func TestRollbackCommand(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{sonarr("sha256:new", "")})
	root, _ := clitest.RepoCopy(t)
	hist := updates.LoadHistory(updates.HistoryPath(root))
	hist.Apps["sonarr"] = &updates.Record{Ref: "lscr.io/linuxserver/sonarr:latest", Current: "sha256:new", Previous: "sha256:old", Updated: time.Now().Add(-2 * time.Hour)}
	if err := hist.Save(updates.HistoryPath(root)); err != nil {
		t.Fatal(err)
	}
	if out, code := homelabCmd(t, root, "", "rollback", "radarr", "--apply"); code == 0 || !strings.Contains(out, "not installed") {
		t.Errorf("radarr is not installed (exit %d):\n%s", code, out)
	}
	out, code := homelabCmd(t, root, "", "rollback", "sonarr", "--apply")
	if code != 0 || !strings.Contains(clitest.ReadCalls(t, calls), "up --detach --no-deps --force-recreate sonarr") {
		t.Fatalf("exit %d:\n%s\n%s", code, out, clitest.ReadCalls(t, calls))
	}
	if out, _ := homelabCmd(t, root, "", "updates"); !strings.Contains(out, "Held (not updated): sonarr") {
		t.Errorf("updates status:\n%s", out)
	}
	if out, code := homelabCmd(t, root, "", "updates", "release", "sonarr"); code != 0 {
		t.Fatalf("release (exit %d):\n%s", code, out)
	}
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	if v, _ := env.Get(updates.HeldKey); v != "" {
		t.Errorf("released, yet UPDATES_HELD = %q", v)
	}
}

// An app whose image the fetch left as it was is not dumped, copied,
// stopped or started again (the owner, Dec 21: Update all went through
// every app and its database when AdGuard alone had a new image).
func TestUpdateLeavesAnAppWithNoNewImageAlone(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "paperless", Image: "ghcr.io/paperless-ngx/paperless-ngx:latest", ImageID: "sha256:p1", Running: true, Project: "homelab_paperless", Service: "paperless"},
		{Name: "paperless-db", Image: "postgres:16", ImageID: "sha256:d1", Running: true, Project: "homelab_paperless", Service: "paperless-db"},
	})
	t.Setenv("FAKE_IMAGE_ID", "sha256:p1")
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "update", "paperless")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	log := clitest.ReadCalls(t, calls)
	if !strings.Contains(log, "pull --ignore-buildable --quiet paperless") {
		t.Errorf("its image was not fetched:\n%s", log)
	}
	for _, mark := range []string{"pg_dumpall", " stop paperless", " up --detach", "tar czf"} {
		if strings.Contains(log, mark) {
			t.Errorf("%q ran for an app with no new image:\n%s", mark, log)
		}
	}
	if strings.Contains(out, "dumping") || !strings.Contains(out, "No new images") {
		t.Errorf("output:\n%s", out)
	}
}

func TestUpdateDumpsTheDatabaseFirst(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "paperless", Image: "ghcr.io/paperless-ngx/paperless-ngx:latest", ImageID: "sha256:p1", Running: true, Project: "homelab_paperless", Service: "paperless"},
		{Name: "paperless-db", Image: "postgres:16", ImageID: "sha256:d1", Running: true, Project: "homelab_paperless", Service: "paperless-db"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "update", "paperless")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	log := clitest.ReadCalls(t, calls)
	// The image is fetched first, which changes nothing the app runs; the
	// dump comes before the app is stopped or moved to it.
	dump, pull := strings.Index(log, "pg_dumpall"), strings.Index(log, " pull ")
	stop, up := strings.Index(log, " stop paperless"), strings.Index(log, " up --detach paperless")
	if dump < 0 || pull < 0 || stop < 0 || up < 0 || pull > dump || dump > stop || dump > up {
		t.Fatalf("the dump must come before the app is stopped or started on its new image:\n%s", log)
	}
	if !strings.Contains(out, "dumping paperless-db first") {
		t.Errorf("output:\n%s", out)
	}
}

func TestUpdateAll(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		sonarr("sha256:s1", ""),
		{Name: "paperless", Image: "ghcr.io/paperless-ngx/paperless-ngx:latest", ImageID: "sha256:p1", Running: true, Project: "homelab_paperless", Service: "paperless"},
		{Name: "paperless-db", Image: "postgres:16", ImageID: "sha256:d1", Running: true, Project: "homelab_paperless", Service: "paperless-db"},
	})
	root, _ := clitest.RepoCopy(t)
	out, _ := homelabCmd(t, root, "", "update", "--all")
	// In plain words, by name (usability task 4, item 11): the two nightly
	// apps, not the database; whose data is copied first; nothing a terminal
	// says before anything has happened.
	if !strings.Contains(out, "These 2 apps have updates: Paperless-ngx, Sonarr.") && !strings.Contains(out, "These 2 apps have updates: Sonarr, Paperless-ngx.") {
		t.Fatalf("the plan should name the two nightly apps, not the database:\n%s", out)
	}
	if !strings.Contains(out, "Their data is copied first, so each update can be undone: Paperless-ngx, Sonarr.") && !strings.Contains(out, "Their data is copied first, so each update can be undone: Sonarr, Paperless-ngx.") {
		t.Errorf("the plan doesn't say both apps' data is copied first:\n%s", out)
	}
	for _, mark := range []string{"✓", "→", "paperless-db", "sonarr,"} {
		if strings.Contains(out, mark) {
			t.Errorf("the plan says %q before anything happened:\n%s", mark, out)
		}
	}
	if strings.Contains(clitest.ReadCalls(t, calls), " pull ") {
		t.Fatalf("pulled without --apply:\n%s", clitest.ReadCalls(t, calls))
	}

	env, _ := envfile.Load(filepath.Join(root, ".env"))
	env.Set(updates.HeldKey, "sonarr")
	if err := env.Save(); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "update", "--all", "--apply")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	log := clitest.ReadCalls(t, calls)
	pulled := false
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "pull --ignore-buildable") {
			pulled = pulled || strings.Contains(line, " paperless")
			if strings.Contains(line, "paperless-db") {
				t.Errorf("the database was pulled: %s", line)
			}
		}
	}
	if !pulled {
		t.Errorf("paperless was not pulled:\n%s", log)
	}
	if strings.Contains(log, "pull --ignore-buildable sonarr") || !strings.Contains(out, "Held, so left alone: Sonarr") {
		t.Errorf("held sonarr should be left alone:\n%s\n%s", out, log)
	}
}

// After an update, it says what changed (usability task 4, item 12): an
// app on a new image with the versions its tags say, one on a newer build of
// the same tag, and one already up to date, each by its name.
func TestUpdateSaysWhatChanged(t *testing.T) {
	paperless := func(tag, id string) docker.FakeContainer {
		return docker.FakeContainer{Name: "paperless", Image: "ghcr.io/paperless-ngx/paperless-ngx:" + tag, ImageID: id, Running: true, Project: "homelab_paperless", Service: "paperless"}
	}
	db := docker.FakeContainer{Name: "paperless-db", Image: "postgres:16", ImageID: "sha256:d1", Running: true, Project: "homelab_paperless", Service: "paperless-db"}
	before := []docker.FakeContainer{sonarr("sha256:s1", ""), paperless("2.11.0", "sha256:p1"), db}
	clitest.FakeDocker(t, before)
	after := []docker.FakeContainer{sonarr("sha256:s1", ""), paperless("2.12.1", "sha256:p2"), db}
	inspect, _ := (&docker.FakeRunner{Containers: after}).Output(context.Background(), "docker", "inspect")
	src := filepath.Join(t.TempDir(), "after.json")
	if err := os.WriteFile(src, inspect, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_AFTER_UP", src)
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "update", "--all", "--apply")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "Updated: Paperless-ngx 2.11.0 → 2.12.1.") {
		t.Errorf("not said what Paperless went from and to:\n%s", out)
	}
	if !strings.Contains(out, "Already up to date: Sonarr.") {
		t.Errorf("not said Sonarr was already up to date:\n%s", out)
	}

	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var buf strings.Builder
	h := &homelab{Homelab: &cli.Homelab{Root: root, UI: &ui.UI{Out: &buf}, Catalog: c}}
	h.AppsCmd().SayUpdated(map[string]appscmd.RanImage{"x": {ImageID: "sha256:1", Version: "latest"}}, map[string]appscmd.RanImage{"x": {ImageID: "sha256:2", Version: "latest"}}, []string{"x"})
	if !strings.Contains(buf.String(), "Updated: x (a newer build).") {
		t.Errorf("a newer build of the same tag: %q", buf.String())
	}
}

func TestAnUpdateThatStopsAnsweringIsRolledBack(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "AUTO_ROLLBACK=true")
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: c}}
	fake := &docker.FakeRunner{Containers: []docker.FakeContainer{sonarr("sha256:old", "")}}
	client := &docker.Client{Runner: fake, Bin: "docker"}
	ctx := context.Background()
	look := func() []string {
		cs, err := client.Containers(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return h.BackupCmd().TrackUpdates(ctx, client, cs, true)
	}
	look()
	fake.Containers = []docker.FakeContainer{sonarr("sha256:new", "")} // no health check: it just runs
	look()
	path := updates.HistoryPath(root)
	hist := updates.LoadHistory(path)
	hist.Apps["sonarr"].Updated = time.Now().Add(-30 * time.Minute)
	if err := hist.Save(path); err != nil {
		t.Fatal(err)
	}
	answers := api.Answers
	defer func() { api.Answers = answers }()
	api.Answers = func(_ context.Context, urls []string) map[string]string {
		out := map[string]string{}
		for _, u := range urls {
			out[u] = "HTTP 502"
		}
		return out
	}

	// Once is not enough: the watchdog's last run has to have seen it too.
	if notes := look(); len(notes) != 0 {
		t.Fatalf("rolled back on one failure: %v", notes)
	}
	state := health.LoadState(health.StatePath(root))
	state.Update([]health.Result{{Name: "sonarr", Err: errors.New("HTTP 502")}}, time.Now())
	if err := state.Save(health.StatePath(root)); err != nil {
		t.Fatal(err)
	}
	if notes := look(); len(notes) != 1 || !strings.Contains(notes[0], "Sonarr was not answering (HTTP 502) after its update, so it went back") {
		t.Fatalf("not rolled back: %v", notes)
	}
}

// TestTheWatchdogPutsDataBackOnlyIfItNeverCameUpWell: the copy made
// before the update goes back with the image when the app was never well
// after it (nothing new can have been written), and stays a step for a
// person otherwise (ADR-0020).
func TestTheWatchdogPutsDataBackOnlyIfItNeverCameUpWell(t *testing.T) {
	for _, wellFirst := range []bool{false, true} {
		root, _ := clitest.RepoCopy(t, "AUTO_ROLLBACK=true")
		calls := clitest.FakeDocker(t, nil) // the docker on PATH, for loading the copy back
		c, err := catalog.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: c}}
		fake := &docker.FakeRunner{Containers: []docker.FakeContainer{sonarr("sha256:old", "")}}
		client := &docker.Client{Runner: fake, Bin: "docker"}
		ctx := context.Background()
		look := func() []string {
			cs, err := client.Containers(ctx)
			if err != nil {
				t.Fatal(err)
			}
			return h.BackupCmd().TrackUpdates(ctx, client, cs, true)
		}
		answers := api.Answers
		api.Answers = func(_ context.Context, urls []string) map[string]string { return map[string]string{} }
		look()
		// The copy homelab update made of Sonarr's data on the old image.
		cp := backup.NewCopy(h.StagingDir(), "sonarr", "sha256:old", time.Now().Add(-31*time.Minute))
		_ = os.MkdirAll(cp.Dir, 0o700)
		_ = os.WriteFile(filepath.Join(cp.Dir, "1-sonarr.tar.gz"), []byte("archive"), 0o600)
		cp.Mounts = []backup.CopiedMount{{Kind: "folder", Source: filepath.Join(root, "data", "appdata", "sonarr"), Archive: "1-sonarr.tar.gz"}}
		if err := cp.Save(); err != nil {
			t.Fatal(err)
		}
		check := "starting"
		if wellFirst {
			check = "healthy"
		}
		fake.Containers = []docker.FakeContainer{sonarr("sha256:new", check)}
		look()
		path := updates.HistoryPath(root)
		hist := updates.LoadHistory(path)
		if r := hist.Apps["sonarr"]; r.HealthyAfter.IsZero() == wellFirst {
			t.Fatalf("well first %v: HealthyAfter %v", wellFirst, r.HealthyAfter)
		}
		hist.Apps["sonarr"].Updated = time.Now().Add(-30 * time.Minute)
		if err := hist.Save(path); err != nil {
			t.Fatal(err)
		}
		fake.Containers = []docker.FakeContainer{sonarr("sha256:new", "unhealthy")}
		notes := look()
		api.Answers = answers
		if len(notes) != 1 || !strings.Contains(notes[0], "went back to the image it ran before") {
			t.Fatalf("well first %v: %v", wellFirst, notes)
		}
		loaded := strings.Contains(clitest.ReadCalls(t, calls), "tar xzf")
		switch {
		case !wellFirst && (!loaded || !strings.Contains(notes[0], "with its data from just before the update")):
			t.Errorf("never well: the data should go back (%v): %v\n%s", loaded, notes, clitest.ReadCalls(t, calls))
		case wellFirst && (loaded || !strings.Contains(notes[0], "homelab rollback sonarr --data")):
			t.Errorf("well for a while: today's data stays, and --data is offered (%v): %v", loaded, notes)
		}
	}
}

// An update whose dump isn't whole would have no data to go back to, so the
// app keeps running on the image it has.
func TestAnUpdateWithoutAWholeDumpUpdatesNothing(t *testing.T) {
	for _, dump := range []string{"fails", "cut"} {
		t.Run(dump, func(t *testing.T) {
			calls := clitest.FakeDocker(t, []docker.FakeContainer{
				{Name: "paperless", Image: "ghcr.io/paperless-ngx/paperless-ngx:latest", ImageID: "sha256:p1", Running: true, Project: "homelab_paperless", Service: "paperless"},
				{Name: "paperless-db", Image: "postgres:16", ImageID: "sha256:d1", Running: true, Project: "homelab_paperless", Service: "paperless-db"},
			})
			t.Setenv("FAKE_DUMP", dump)
			root, _ := clitest.RepoCopy(t)
			out, code := homelabCmd(t, root, "", "update", "paperless")
			if code == 0 || !strings.Contains(out, "so nothing was updated") {
				t.Fatalf("exit %d:\n%s", code, out)
			}
			log := clitest.ReadCalls(t, calls)
			for _, never := range []string{" stop ", " up --detach"} {
				if strings.Contains(log, never) {
					t.Errorf("%q ran with no dump to go back to:\n%s", never, log)
				}
			}
		})
	}
}

// The watchdog's rollback puts the data back too; when it can't (here its database can't be dumped), nothing is changed,
// and it is tried once and said once, not on every run for hours. Healing may then restart the app as any other.
func TestTheWatchdogGivesUpOnceWhenTheDataCannotGoBack(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "AUTO_ROLLBACK=true")
	calls := clitest.FakeDocker(t, nil)
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: c}}
	fake := &docker.FakeRunner{Containers: []docker.FakeContainer{sonarr("sha256:old", "")}}
	client := &docker.Client{Runner: fake, Bin: "docker"}
	ctx := context.Background()
	answers := api.Answers
	defer func() { api.Answers = answers }()
	api.Answers = func(_ context.Context, urls []string) map[string]string { return map[string]string{} }
	look := func() []string {
		cs, err := client.Containers(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return h.BackupCmd().TrackUpdates(ctx, client, cs, true)
	}
	look()
	cp := backup.NewCopy(h.StagingDir(), "sonarr", "sha256:old", time.Now().Add(-31*time.Minute))
	_ = os.MkdirAll(cp.Dir, 0o700)
	cp.Mounts = []backup.CopiedMount{{Kind: "folder", Source: filepath.Join(root, "data", "appdata", "sonarr"), Archive: "1-sonarr.tar.gz"}}
	cp.Dumps = []backup.CopiedDump{{App: "paperless-db", File: "paperless-db-before.sql.gz"}}
	if err := cp.Save(); err != nil {
		t.Fatal(err)
	}
	fake.Containers = []docker.FakeContainer{sonarr("sha256:new", "starting")}
	look()
	path := updates.HistoryPath(root)
	hist := updates.LoadHistory(path)
	hist.Apps["sonarr"].Updated = time.Now().Add(-30 * time.Minute)
	if err := hist.Save(path); err != nil {
		t.Fatal(err)
	}
	fake.Containers = []docker.FakeContainer{sonarr("sha256:new", "unhealthy")}
	if r := hist.Apps["sonarr"]; !r.Deciding(time.Now()) {
		t.Fatal("left to the rollback until it has been tried")
	}
	fake.Calls = nil
	notes := look()
	if len(notes) != 1 || !strings.Contains(notes[0], "going back failed") || !strings.Contains(notes[0], "so nothing was changed") {
		t.Fatalf("said: %v", notes)
	}
	did := strings.Join(fake.Calls, "\n")
	if strings.Contains(did, "image tag") || strings.Contains(did, "--force-recreate") || strings.Contains(clitest.ReadCalls(t, calls), "tar xzf") {
		t.Errorf("something was changed:\n%s", did)
	}
	if stop, start := strings.Index(did, " stop sonarr"), strings.LastIndex(did, " start sonarr"); stop < 0 || start < stop {
		t.Errorf("not started again:\n%s", did)
	}
	fake.Calls = nil
	if notes := look(); len(notes) != 0 || strings.Contains(strings.Join(fake.Calls, "\n"), " stop sonarr") {
		t.Errorf("tried again: %v\n%s", notes, strings.Join(fake.Calls, "\n"))
	}
	r := updates.LoadHistory(path).Apps["sonarr"]
	if r.Deciding(time.Now()) || r.Previous != "sha256:old" || !r.RolledBack.IsZero() {
		t.Errorf("recorded %+v", r)
	}
	// Its next update is watched afresh.
	fake.Containers = []docker.FakeContainer{sonarr("sha256:newer", "starting")}
	look()
	if r := updates.LoadHistory(path).Apps["sonarr"]; !r.Deciding(time.Now()) {
		t.Errorf("the next update isn't watched: %+v", r)
	}
}

// An update whose app failed to come up, and whose data can't be put back: with the new image's container never started,
// the data is still from before the update, and the earlier version alone is right. One that ran, however briefly, may
// have converted it: nothing is changed, and it stays stopped with its earlier image kept. Neither starts the new one.
func TestAnUpdateThatFailedToStartAndCannotPutItsDataBack(t *testing.T) {
	made := func(started time.Time) []docker.FakeContainer {
		c := sonarr("sha256:new", "")
		c.Running, c.StartedAt = false, started
		return []docker.FakeContainer{c}
	}
	before := sonarr("sha256:old", "")
	before.Running, before.StartedAt = false, time.Now().Add(-time.Hour)
	for _, c := range []struct {
		name string
		now  []docker.FakeContainer
		back bool
	}{
		{"made, never started", made(time.Time{}), true},
		{"not made: the earlier one is still there", []docker.FakeContainer{before}, true},
		{"ran and stopped", made(time.Now().Add(-time.Minute)), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, _ := clitest.RepoCopy(t)
			clitest.FakeDocker(t, nil)
			cat, err := catalog.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			out := &strings.Builder{}
			h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: out}, Catalog: cat}}
			fake := &docker.FakeRunner{Containers: c.now}
			client := &docker.Client{Runner: fake, Bin: "docker"}
			cp := backup.NewCopy(h.StagingDir(), "sonarr", "sha256:old", time.Now())
			_ = os.MkdirAll(cp.Dir, 0o700)
			cp.Dumps = []backup.CopiedDump{{App: "paperless-db", File: "paperless-db-before.sql.gz"}}
			if err := cp.Save(); err != nil {
				t.Fatal(err)
			}
			ran := docker.Container{Image: "lscr.io/linuxserver/sonarr:latest", ImageID: "sha256:old", Running: true}
			h.BackupCmd().BackAfterFailedUp(context.Background(), client, map[string]docker.Container{"sonarr": ran}, errors.New("port taken"), true)
			did := strings.Join(fake.Calls, "\n")
			if strings.Contains(did, " start sonarr") {
				t.Errorf("the new image was tried again:\n%s", did)
			}
			if got := strings.Contains(did, "--force-recreate sonarr"); got != c.back {
				t.Errorf("went back: %v, want %v\n%s\n%s", got, c.back, did, out)
			}
			r := updates.LoadHistory(updates.HistoryPath(root)).Apps["sonarr"]
			if r == nil || r.RolledBack.IsZero() == c.back || !c.back && r.Previous != "sha256:old" {
				t.Errorf("recorded %+v", r)
			}
			if !c.back && !strings.Contains(out.String(), "so nothing was changed") {
				t.Errorf("said:\n%s", out)
			}
		})
	}
}
