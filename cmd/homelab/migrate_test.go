package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func TestMigrateMovesAppsIntoTheirCategoryProjects(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_core-stirling-pdf-1", Image: "stirlingtools/stirling-pdf:latest", Running: true, Project: "homelab_core", Service: "stirling-pdf"},
		{Name: "homelab_core-flaresolverr-1", Image: "ghcr.io/flaresolverr/flaresolverr", Running: false, Project: "homelab_core", Service: "flaresolverr"},
		{Name: "homelab_media-feishin-1", Image: "ghcr.io/jeffvli/feishin", Running: true, Project: "homelab_media", Service: "feishin"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "doctor")
	if !strings.Contains(out, "2 app(s) still run in an old Compose project (homelab_core): homelab migrate") {
		t.Errorf("doctor should point at migrate (exit %d):\n%s", code, out)
	}
	if out, _ := homelabCmd(t, root, "", "migrate"); !strings.Contains(out, "homelab_documents: Stirling PDF") || !strings.Contains(out, "homelab_media_automation: FlareSolverr") || strings.Contains(clitest.ReadCalls(t, calls), "rm --force") {
		t.Fatalf("the preview should list the moves and change nothing:\n%s", out)
	}
	out, code = homelabCmd(t, root, "", "migrate", "--apply")
	log := clitest.ReadCalls(t, calls)
	if code != 0 || !strings.Contains(out, "moved 2 app(s)") {
		t.Fatalf("migrate exit %d:\n%s\n%s", code, out, log)
	}
	for _, want := range []string{"rm --force homelab_core-stirling-pdf-1", "rm --force homelab_core-flaresolverr-1", "-p homelab_documents --env-file " + filepath.Join(root, ".env") + " --profile optional up --detach --no-recreate stirling-pdf"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if strings.Contains(log, "rm --force homelab_media-feishin-1") || strings.Contains(log, "up --detach --no-recreate flaresolverr") {
		t.Error("an app already in its project, or one that was stopped, must not be started")
	}
	if _, err := os.Stat(filepath.Join(root, "recovery-staging", "secrets", "homelab.env")); err != nil {
		t.Error("the backup should run before anything is removed")
	}
}

// An app that stopped by itself has no sound copy of its database that night, so the backup before the move fails, and
// nothing is moved.
func TestMigrateRefusesWhenADatabaseCannotBeCopiedFirst(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_core-stirling-pdf-1", Image: "stirlingtools/stirling-pdf:latest", Running: true, Project: "homelab_core", Service: "stirling-pdf"},
		{Name: "homelab_core-bazarr-1", Image: "lscr.io/linuxserver/bazarr", Running: false, Project: "homelab_core", Service: "bazarr"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "migrate", "--apply")
	if code == 0 || !strings.Contains(out, "bazarr is not running: not backed up") || !strings.Contains(out, "nothing was moved") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "rm --force") || strings.Contains(log, " up ") {
		t.Errorf("something was moved all the same:\n%s", log)
	}
}

// A move that stops midway leaves nothing down: what was already removed
// starts in its new project, the rest stays as it was, and running it again
// finishes. A stopped app isn't started for it.
func TestMigrateStoppedMidwayStartsWhatItMoved(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_core-stirling-pdf-1", Image: "stirlingtools/stirling-pdf:latest", Running: true, Project: "homelab_core", Service: "stirling-pdf"},
		{Name: "homelab_core-feishin-1", Image: "ghcr.io/jeffvli/feishin", Running: true, Project: "homelab_core", Service: "feishin"},
	})
	root, _ := clitest.RepoCopy(t)
	const first, last = "feishin", "stirling-pdf"
	t.Setenv("FAKE_FAILS", "rm --force homelab_core-"+last+"-1")
	out, code := homelabCmd(t, root, "", "migrate", "--apply")
	log := clitest.ReadCalls(t, calls)
	if !strings.Contains(log, "rm --force homelab_core-"+first+"-1") {
		t.Fatalf("the test needs %s moved before %s:\n%s", first, last, log)
	}
	if code == 0 || !strings.Contains(out, "no space left on device") || !strings.Contains(out, "1 of 2 moved") || !strings.Contains(out, "homelab migrate again") {
		t.Errorf("a move stopped midway should fail, and say how far it got (exit %d):\n%s", code, out)
	}
	if !strings.Contains(log, "up --detach --no-recreate navidrome "+first) { // Navidrome, which it plays from, with it
		t.Errorf("%s was taken down and never started again:\n%s", first, log)
	}
	if strings.Contains(log, "up --detach --no-recreate "+last) {
		t.Errorf("%s was never taken down:\n%s", last, log)
	}
}

// One moved app that can't start leaves no other down, and is named.
func TestMigrateNamesTheAppThatDidNotStart(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_core-stirling-pdf-1", Image: "stirlingtools/stirling-pdf:latest", Running: true, Project: "homelab_core", Service: "stirling-pdf"},
		{Name: "homelab_core-feishin-1", Image: "ghcr.io/jeffvli/feishin", Running: true, Project: "homelab_core", Service: "feishin"},
	})
	root, _ := clitest.RepoCopy(t)
	t.Setenv("FAKE_FAILS", "--no-recreate stirling-pdf")
	out, code := homelabCmd(t, root, "", "migrate", "--apply")
	if code == 0 || !strings.Contains(out, "not started: stirling-pdf") || strings.Contains(out, "not started: feishin") || strings.Contains(out, "moved 2 app(s)") {
		t.Errorf("only stirling-pdf didn't start (exit %d):\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "up --detach --no-recreate navidrome feishin") {
		t.Errorf("feishin was left down with it:\n%s", log)
	}
}
