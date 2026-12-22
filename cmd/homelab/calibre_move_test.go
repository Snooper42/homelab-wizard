package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/calibre"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// Calibre-Web's update to Calibre-Web Automated: its data and the library's
// database are copied before the new image starts, and a library that can't
// be copied leaves it on the old one.
func TestCalibreWebMovesToAutomatedWithItsDatabasesKept(t *testing.T) {
	for _, damaged := range []bool{false, true} {
		root, media := clitest.RepoCopy(t)
		config, books := filepath.Join(root, "data", "appdata", "calibre-web"), filepath.Join(media, "Books")
		for _, d := range []string{config, books} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range []string{filepath.Join(config, "app.db"), filepath.Join(books, "metadata.db")} {
			db, err := sql.Open("sqlite", p)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("CREATE TABLE t (x TEXT)"); err != nil {
				t.Fatal(err)
			}
			db.Close()
		}
		if damaged {
			if err := os.WriteFile(filepath.Join(books, "metadata.db"), []byte(strings.Repeat("damaged ", 200)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_media-calibre-web-1", Image: "lscr.io/linuxserver/calibre-web:latest", ImageID: "sha256:old", Running: true,
			Project: "homelab_media", Service: "calibre-web", Mounts: []docker.Mount{{Type: "bind", Source: config, Target: "/config", Writable: true}}}})
		ids := `{"lscr.io/linuxserver/calibre-web:latest": "sha256:old", "crocodilestick/calibre-web-automated:latest": "sha256:new"}`
		if err := os.WriteFile(filepath.Join(filepath.Dir(calls), "imageids.json"), []byte(ids), 0o600); err != nil {
			t.Fatal(err)
		}
		out, code := homelabCmd(t, root, "", "update", "calibre-web")
		log := clitest.ReadCalls(t, calls)
		_, err := os.Stat(filepath.Join(root, "recovery-staging", calibre.KeptFolder, "metadata.db"))
		up := strings.Contains(log, "up --detach calibre-web")
		if damaged {
			if up || err == nil || strings.Contains(log, " stop calibre-web") || !strings.Contains(out, "metadata.db") {
				t.Errorf("damaged: up %v, copy %v, exit %d:\n%s\n%s", up, err, code, out, log)
			}
			continue
		}
		if code != 0 || err != nil || !up || !strings.Contains(log, "tar czf") {
			t.Errorf("exit %d, copy %v:\n%s\n%s", code, err, out, log)
		}
	}
}
