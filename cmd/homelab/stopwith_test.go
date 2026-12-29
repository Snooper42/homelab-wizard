package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func paperless(app, helpers bool, since time.Time) []docker.FakeContainer {
	var cs []docker.FakeContainer
	for _, id := range []string{"paperless", "paperless-db", "paperless-broker"} {
		cs = append(cs, docker.FakeContainer{Name: "homelab_paperless-" + id + "-1", Image: "x", Running: app && id == "paperless" || helpers && id != "paperless", Project: "homelab_paperless", Service: id, StartedAt: since})
	}
	return cs
}

// The owner (Dec 28): Paperless was stopped, and its database and cache still ran. They stop and start with it.
func TestStoppingAnAppTakesItsDatabaseWithIt(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	path, up := stopped.Path(root), time.Now().Add(-time.Hour)
	calls := clitest.FakeDocker(t, paperless(true, true, up))
	if out, code := homelabCmd(t, root, "", "stop", "paperless"); code != 0 {
		t.Fatal(out)
	}
	log := clitest.ReadCalls(t, calls)
	for _, id := range []string{"paperless", "paperless-db", "paperless-broker"} {
		if !strings.Contains(log, " "+id) {
			t.Errorf("%s left running:\n%s", id, log)
		}
	}
	rec := stopped.Load(path)
	if len(rec) != 3 || rec["paperless"].Why != "" || rec["paperless-db"].Why != stopped.WithApp {
		t.Fatalf("%+v", rec)
	}

	// At night its database runs for its copy alone.
	calls = clitest.FakeDocker(t, paperless(false, false, up))
	out, _ := homelabCmd(t, root, "", "backup", "--apply", "--apps", "paperless-db")
	log = clitest.ReadCalls(t, calls)
	start, dump, stop := strings.Index(log, "start paperless-db"), strings.Index(log, "pg_dumpall"), strings.LastIndex(log, "stop paperless-db")
	if start < 0 || dump < start || stop < dump || strings.Contains(out, "is not running") {
		t.Errorf("start %d, dump %d, stop %d:\n%s\n%s", start, dump, stop, log, out)
	}
	if rec := stopped.Load(path); len(rec) != 3 {
		t.Errorf("the copy forgot who is stopped: %+v", rec)
	}

	calls = clitest.FakeDocker(t, paperless(false, false, up))
	if out, code := homelabCmd(t, root, "", "start", "paperless"); code != 0 {
		t.Fatal(out)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "paperless-db") || !strings.Contains(log, "paperless-broker") {
		t.Errorf("started without them:\n%s", log)
	}
	if rec := stopped.Load(path); len(rec) != 0 {
		t.Errorf("still noted: %+v", rec)
	}
}

// A database only one person started by hand is theirs; one left up since before Stop took it along goes.
func TestDatabasesLeftUpForAStoppedAppStop(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	path, since := stopped.Path(root), time.Now().Add(-time.Hour)
	look := func(cs []docker.FakeContainer) (string, stopped.Record) {
		t.Helper()
		if err := setStopped(path, stopped.Record{"paperless": {Since: since}}); err != nil {
			t.Fatal(err)
		}
		calls := clitest.FakeDocker(t, cs)
		h.JobsCmd().StopLeft(context.Background())
		return clitest.ReadCalls(t, calls), stopped.Load(path)
	}
	if log, rec := look(paperless(false, true, since.Add(time.Minute))); strings.Contains(log, "stop paperless") || len(rec) != 1 {
		t.Errorf("started by hand, and stopped: %+v\n%s", rec, log)
	}
	if log, rec := look(paperless(true, true, since.Add(-time.Hour))); strings.Contains(log, "stop paperless") || len(rec) != 1 {
		t.Errorf("Paperless runs, and lost its database: %+v\n%s", rec, log)
	}
	if log, rec := look(paperless(false, true, since.Add(-time.Hour))); !strings.Contains(log, "stop paperless") || rec["paperless-db"].Why != stopped.WithApp || rec["paperless-broker"].Why != stopped.WithApp {
		t.Errorf("left up for nobody: %+v\n%s", rec, log)
	}
}

// Started in Docker without them: they come back too.
func TestAnAppStartedInDockerGetsItsDatabaseBack(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	path := stopped.Path(root)
	if err := setStopped(path, stopped.Record{"paperless": {Since: time.Now()}, "paperless-db": {Since: time.Now(), Why: stopped.WithApp}}); err != nil {
		t.Fatal(err)
	}
	calls := clitest.FakeDocker(t, paperless(true, false, time.Now()))
	client, err := h.Docker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cs, err := client.Containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h.JobsCmd().StartWhenDue(context.Background(), client, cs, time.Now())
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "start paperless-db") {
		t.Errorf("left without its database:\n%s", log)
	}
	if rec := stopped.Load(path); len(rec) != 0 {
		t.Errorf("%+v", rec)
	}
}
