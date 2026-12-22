package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
)

func ghostfolioDB() []docker.FakeContainer {
	return []docker.FakeContainer{{Name: "homelab_ghostfolio-ghostfolio-db-1", Image: "docker.io/library/postgres:17", Running: true, Project: "homelab_ghostfolio", Service: "ghostfolio-db"}}
}

func TestDBUpgrade(t *testing.T) {
	calls := clitest.FakeDocker(t, ghostfolioDB())
	root, _ := clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=17")
	if out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--to", "16"); code == 0 || !strings.Contains(out, "later major version") {
		t.Errorf("going down (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "db", "upgrade", "immich-database"); code == 0 || !strings.Contains(out, "ghostfolio-db") {
		t.Errorf("a database it does not know (exit %d):\n%s", code, out)
	}
	out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	log := clitest.ReadCalls(t, calls)
	for _, want := range []string{"pull --quiet docker.io/library/postgres:18", "pg_dumpall", "tar czf -", "stop ghostfolio-db", "rm -rf /v/*", "up --detach --no-deps ghostfolio-db", "pg_isready", "exec -i homelab_ghostfolio-ghostfolio-db-1"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	if v, _ := env.Get("GHOSTFOLIO_DB_VERSION"); v != "18" {
		t.Errorf("GHOSTFOLIO_DB_VERSION = %q", v)
	}
}

func TestDBUpgradeGoesBackWhenTheRestoreIsEmpty(t *testing.T) {
	calls := clitest.FakeDocker(t, ghostfolioDB())
	t.Setenv("FAKE_PG_DATABASES", "0")
	root, _ := clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=17")
	out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply")
	if code == 0 || !strings.Contains(out, "back on PostgreSQL 17") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	// Put back by loadScript, which reads the archive whole before the volume's files go.
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, `tar xzf - -C "$new"`) || !strings.Contains(log, ".homelab-loading") {
		t.Errorf("the volume was not restored:\n%s", log)
	}
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	if v, _ := env.Get("GHOSTFOLIO_DB_VERSION"); v != "17" {
		t.Errorf("GHOSTFOLIO_DB_VERSION = %q after going back", v)
	}
}

func TestDBUpgradeLeavesTheVolumeWhenTheDatabaseDoesNotStop(t *testing.T) {
	calls := clitest.FakeDocker(t, ghostfolioDB())
	t.Setenv("FAKE_PG_DATABASES", "0")
	t.Setenv("FAKE_STOPS_FAIL_AFTER", "1") // the upgrade's stop works, going back's does not
	root, _ := clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=17")
	out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply")
	if code == 0 || !strings.Contains(out, "could not stop ghostfolio-db") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "tar xzf - -C /v") {
		t.Errorf("the volume was replaced under a database that did not stop:\n%s", log)
	}
}

// Without a whole dump there is nothing to load again, so the database isn't
// touched: neither when the dump fails, nor when it's cut short with no error.
func TestDBUpgradeWithoutAWholeDumpChangesNothing(t *testing.T) {
	for _, dump := range []string{"fails", "cut"} {
		t.Run(dump, func(t *testing.T) {
			calls := clitest.FakeDocker(t, ghostfolioDB())
			t.Setenv("FAKE_DUMP", dump)
			root, _ := clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=17")
			out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply")
			if code == 0 || !strings.Contains(out, "nothing was changed") {
				t.Fatalf("exit %d:\n%s", code, out)
			}
			log := clitest.ReadCalls(t, calls)
			for _, never := range []string{" stop ", "rm -rf /v", " up --detach"} {
				if strings.Contains(log, never) {
					t.Errorf("%q ran with no dump to go back to:\n%s", never, log)
				}
			}
			env, _ := envfile.Load(filepath.Join(root, ".env"))
			if v, _ := env.Get("GHOSTFOLIO_DB_VERSION"); v != "17" {
				t.Errorf("GHOSTFOLIO_DB_VERSION = %q", v)
			}
		})
	}
}

// A database, or the app that uses it, that won't stop leaves neither down.
func TestDBUpgradeThatCannotStopThemStartsThemAgain(t *testing.T) {
	calls := clitest.FakeDocker(t, ghostfolioDB())
	t.Setenv("FAKE_FAILS", " stop ")
	root, _ := clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=17")
	out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply")
	if code == 0 || !strings.Contains(out, "nothing was changed, and they run again") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	log := clitest.ReadCalls(t, calls)
	if !strings.Contains(log, " start ghostfolio-db") || strings.Contains(log, "rm -rf /v") {
		t.Errorf("left down, or its data touched:\n%s", log)
	}
}
