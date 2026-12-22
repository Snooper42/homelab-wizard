package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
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

// Fix it (Home's Apply new settings) makes the move too: once done nothing
// is left to apply, and one that can't be made names the app and why on one
// line, as the app's Fix it sheet reads it (web/src/status/FixRows.tsx).
func TestFixMovesCalibreWebOrSaysWhyNot(t *testing.T) {
	for _, damaged := range []bool{false, true} {
		root, media := clitest.RepoCopy(t)
		config, books := filepath.Join(root, "data", "appdata", "calibre-web"), filepath.Join(media, "Books")
		for _, p := range []string{filepath.Join(config, "app.db"), filepath.Join(books, "metadata.db")} {
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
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
		calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_media-calibre-web-1", Image: "lscr.io/linuxserver/calibre-web:latest", Running: true, ConfigHash: "old",
			Project: "homelab_media", Service: "calibre-web", Mounts: []docker.Mount{{Type: "bind", Source: config, Target: "/config", Writable: true}}}})
		t.Setenv("FAKE_CONFIG_HASHES", "calibre-web new\\n")
		out, _ := homelabCmd(t, root, "", "fix", "--apply")
		up := strings.Contains(clitest.ReadCalls(t, calls), "up --detach --no-deps calibre-web")
		said := regexp.MustCompile(`(?m)^\s*! recreate calibre-web: .*metadata\.db`).MatchString(out)
		if up == damaged || said != damaged {
			t.Errorf("damaged %v: up %v, said why %v:\n%s", damaged, up, said, out)
		}
	}
}
