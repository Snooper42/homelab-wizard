package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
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

// halfUpgraded is a homelab whose machine stopped in the middle of Ghostfolio's database upgrade: 18 in .env, its apps
// stopped, the volume as it was in recovery-staging. Whether the app was started on it since is the caller's to say.
func halfUpgraded(t *testing.T, appRuns bool) (calls, root, note string) {
	t.Helper()
	quietDesktop(t)
	db := ghostfolioDB()
	db[0].Running = false
	calls = clitest.FakeDocker(t, append(db, docker.FakeContainer{Name: "ghostfolio", Image: "docker.io/ghostfolio/ghostfolio:latest", Running: appRuns, Project: "homelab_ghostfolio", Service: "ghostfolio"}))
	root, _ = clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=18")
	archive := filepath.Join(root, "recovery-staging", "volumes", "ghostfolio-db-before-pg18", "ghostfolio-pgdata-20261223-010000.tar.gz")
	note = filepath.Join(root, "data", "db-upgrade-unfinished.json")
	data, _ := json.Marshal(map[string]any{"app": "ghostfolio-db", "from": 17, "to": 18, "archive": archive, "others": []string{"ghostfolio"}})
	for path, body := range map[string][]byte{archive: []byte("the volume"), note: data} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return calls, root, note
}

func dbVersion(t *testing.T, root string) string {
	t.Helper()
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	v, _ := env.Get("GHOSTFOLIO_DB_VERSION")
	return v
}

// An upgrade the machine stopped in the middle of is undone by the watchdog: the old version, the volume as it was, and
// the app started on it, in that order; once.
func TestAHalfDoneDBUpgradeIsUndoneByItself(t *testing.T) {
	calls, root, note := halfUpgraded(t, false)
	homelabCmd(t, root, "", "watchdog")
	if v := dbVersion(t, root); v != "17" {
		t.Errorf("GHOSTFOLIO_DB_VERSION = %q", v)
	}
	log, from := clitest.ReadCalls(t, calls), 0
	for _, want := range []string{"stop ghostfolio-db", `tar xzf - -C "$new"`, "up --detach --no-deps ghostfolio-db", "up --detach ghostfolio"} {
		i := strings.Index(log[from:], want)
		if i < 0 {
			t.Fatalf("no %q, or out of order, in:\n%s", want, log)
		}
		from += i + len(want)
	}
	if _, err := os.Stat(note); !os.IsNotExist(err) {
		t.Errorf("still noted: %v", err)
	}
	homelabCmd(t, root, "", "watchdog")
	if again := clitest.ReadCalls(t, calls)[len(log):]; strings.Contains(again, "tar xzf") {
		t.Errorf("put back twice:\n%s", again)
	}
}

// With an app running on it, what was written since is nobody's to throw away: said, not touched. Asked for, it is
// archived first. And what can't be put back leaves the volume alone.
func TestAHalfDoneDBUpgradeInUseWaitsToBeAsked(t *testing.T) {
	calls, root, note := halfUpgraded(t, true)
	for range 2 { // confirmed on its second failing run
		homelabCmd(t, root, "", "watchdog")
	}
	if got := failingNow(root); !slices.Contains(got, "ghostfolio-db upgrade") {
		t.Errorf("failing: %v", got)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, "tar xzf") || strings.Contains(log, "stop ghostfolio") || dbVersion(t, root) != "18" {
		t.Fatalf("touched while the app runs on it:\n%s", log)
	}
	if out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db"); code == 0 && strings.Contains(clitest.ReadCalls(t, calls), "tar xzf") {
		t.Fatalf("put back without --apply:\n%s", out)
	}
	out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply")
	log := clitest.ReadCalls(t, calls)
	aside, back := strings.Index(log, "tar czf -"), strings.Index(log, "tar xzf -")
	if aside < 0 || back < aside || !strings.Contains(out, "ghostfolio-db-half-upgraded") || !strings.Contains(out, "back on PostgreSQL 17") {
		t.Errorf("exit %d, set aside at %d, put back at %d:\n%s", code, aside, back, out)
	}
	if _, err := os.Stat(note); !os.IsNotExist(err) || dbVersion(t, root) != "17" || strings.Contains(log, "pull --quiet") {
		t.Errorf("not put back, or upgraded again unasked: %v, %s\n%s", err, dbVersion(t, root), log)
	}
}

func TestAHalfDoneDBUpgradeWithoutItsCopyTouchesNothing(t *testing.T) {
	calls, root, note := halfUpgraded(t, false)
	if err := os.RemoveAll(filepath.Join(root, "recovery-staging")); err != nil {
		t.Fatal(err)
	}
	homelabCmd(t, root, "", "watchdog")
	log := clitest.ReadCalls(t, calls)
	if _, err := os.Stat(note); err != nil || strings.Contains(log, "tar xzf") || dbVersion(t, root) != "18" {
		t.Errorf("note %v; calls:\n%s", err, log)
	}
}

// The note is there while the volume is being changed, and gone after, done or undone.
func TestDBUpgradeIsNotedWhileUnderWay(t *testing.T) {
	for _, databases := range []string{"1", "0"} { // done, and gone back
		clitest.FakeDocker(t, ghostfolioDB())
		t.Setenv("FAKE_PG_DATABASES", databases)
		root, _ := clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=17")
		homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply")
		if _, err := os.Stat(filepath.Join(root, "data", "db-upgrade-unfinished.json")); !os.IsNotExist(err) {
			t.Errorf("%s databases: still noted: %v", databases, err)
		}
	}
	calls := clitest.FakeDocker(t, ghostfolioDB())
	t.Setenv("FAKE_PG_DATABASES", "0")
	t.Setenv("FAKE_STOPS_FAIL_AFTER", "1") // going back fails too
	root, _ := clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=17")
	homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply")
	if _, err := os.Stat(filepath.Join(root, "data", "db-upgrade-unfinished.json")); err != nil {
		t.Errorf("neither done nor undone, and not noted: %v\n%s", err, clitest.ReadCalls(t, calls))
	}
}

// ghostfolioApp is Ghostfolio's database with the app that writes to it.
func ghostfolioApp() []docker.FakeContainer {
	return append(ghostfolioDB(), docker.FakeContainer{Name: "ghostfolio", Image: "docker.io/ghostfolio/ghostfolio:latest", Running: true, Project: "homelab_ghostfolio", Service: "ghostfolio"})
}

// What the app writes while its database is dumped would be in the old volume alone, and gone with it: the app stops
// before the dump, and the database before the archive that is the way back.
func TestDBUpgradeStopsTheAppBeforeItCopies(t *testing.T) {
	calls := clitest.FakeDocker(t, ghostfolioApp())
	root, _ := clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=17")
	if out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	log, from := clitest.ReadCalls(t, calls), 0
	for _, want := range []string{" stop ghostfolio\n", "pg_dumpall", " stop ghostfolio-db\n", "tar czf -", "rm -rf /v/*", "up --detach ghostfolio\n"} {
		i := strings.Index(log[from:], want)
		if i < 0 {
			t.Fatalf("no %q, or out of order, in:\n%s", want, log)
		}
		from += i + len(want)
	}
	if held := stopped.Load(stopped.Path(root)); len(held) != 0 {
		t.Errorf("still noted as stopped: %v", held)
	}
}

// Each step that fails before the volume is emptied leaves the data alone and everything running, as it was.
func TestDBUpgradeThatFailsBeforeTheVolumeStartsEverythingAgain(t *testing.T) {
	for _, c := range []struct{ name, env, value, start string }{
		{"the app won't stop", "FAKE_FAILS", " stop ghostfolio", " start ghostfolio\n"},
		{"the dump fails", "FAKE_DUMP", "fails", " start ghostfolio\n"},
		{"the dump is cut short", "FAKE_DUMP", "cut", " start ghostfolio\n"},
		{"the database won't stop", "FAKE_FAILS", " stop ghostfolio-db", " start ghostfolio-db ghostfolio\n"},
		{"the archive fails", "FAKE_FAILS", "tar czf -", " start ghostfolio-db ghostfolio\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			calls := clitest.FakeDocker(t, ghostfolioApp())
			t.Setenv(c.env, c.value)
			root, _ := clitest.RepoCopy(t, "GHOSTFOLIO_DB_VERSION=17")
			out, code := homelabCmd(t, root, "", "db", "upgrade", "ghostfolio-db", "--apply")
			if code == 0 || !strings.Contains(out, "nothing was changed") {
				t.Fatalf("exit %d:\n%s", code, out)
			}
			log := clitest.ReadCalls(t, calls)
			stop, start := strings.LastIndex(log, " stop ghostfolio"), strings.LastIndex(log, c.start)
			if start < 0 || start < stop {
				t.Errorf("not started again after the stop:\n%s", log)
			}
			if strings.Contains(log, "rm -rf /v") || dbVersion(t, root) != "17" {
				t.Errorf("its data or version changed (%s):\n%s", dbVersion(t, root), log)
			}
			if _, err := os.Stat(filepath.Join(root, "data", "db-upgrade-unfinished.json")); !os.IsNotExist(err) {
				t.Errorf("noted as half done: %v", err)
			}
			if held := stopped.Load(stopped.Path(root)); len(held) != 0 {
				t.Errorf("still noted as stopped: %v", held)
			}
		})
	}
}
