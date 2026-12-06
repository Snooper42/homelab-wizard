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
		{Name: "homelab_core-bazarr-1", Image: "lscr.io/linuxserver/bazarr", Running: false, Project: "homelab_core", Service: "bazarr"},
		{Name: "homelab_media-feishin-1", Image: "ghcr.io/jeffvli/feishin", Running: true, Project: "homelab_media", Service: "feishin"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "doctor")
	if !strings.Contains(out, "2 app(s) still run in an old Compose project (homelab_core): homelab migrate") {
		t.Errorf("doctor should point at migrate (exit %d):\n%s", code, out)
	}
	if out, _ := homelabCmd(t, root, "", "migrate"); !strings.Contains(out, "homelab_documents: Stirling PDF") || !strings.Contains(out, "homelab_media_automation: Bazarr") || strings.Contains(clitest.ReadCalls(t, calls), "rm --force") {
		t.Fatalf("the preview should list the moves and change nothing:\n%s", out)
	}
	out, code = homelabCmd(t, root, "", "migrate", "--apply")
	log := clitest.ReadCalls(t, calls)
	if code != 0 || !strings.Contains(out, "moved 2 app(s)") {
		t.Fatalf("migrate exit %d:\n%s\n%s", code, out, log)
	}
	for _, want := range []string{"rm --force homelab_core-stirling-pdf-1", "rm --force homelab_core-bazarr-1", "-p homelab_documents --env-file " + filepath.Join(root, ".env") + " --profile optional up --detach --no-recreate stirling-pdf"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if strings.Contains(log, "rm --force homelab_media-feishin-1") || strings.Contains(log, "up --detach --no-recreate bazarr") {
		t.Error("an app already in its project, or one that was stopped, must not be started")
	}
	if _, err := os.Stat(filepath.Join(root, "recovery-staging", "secrets", "homelab.env")); err != nil {
		t.Error("the backup should run before anything is removed")
	}
}
