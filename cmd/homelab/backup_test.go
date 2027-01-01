package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/storage"
)

func TestBackupWritesVerifiedFiles(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_paperless-paperless-db-1", Image: "postgres:18", Running: true, Project: "homelab_paperless", Service: "paperless-db"},
		{Name: "homelab_budget_tracker-moneymatter-backend-1", Image: "letehaha/budget-tracker-be:sha-f862f3d", Running: true, Project: "homelab_budget_tracker", Service: "moneymatter-backend"},
	})
	root, _ := clitest.RepoCopy(t)
	// The homelab's own records, outside every Duplicati source.
	for rel, content := range map[string]string{"phones.json": `{"phones":[]}`, "sso/karakeep.env": "OAUTH_CLIENT_SECRET=s"} {
		p := filepath.Join(root, "data", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, code := homelabCmd(t, root, "", "backup", "--apply")
	if code != 0 {
		t.Fatalf("backup exit %d:\n%s", code, out)
	}
	for _, rel := range []string{"phones.json", "sso/karakeep.env"} {
		if _, err := os.Stat(filepath.Join(root, "recovery-staging", "secrets", "data", filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s should be copied into recovery-staging/secrets/data: %v\n%s", rel, err, out)
		}
	}
	dumps, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "databases", "paperless-db", "paperless-db-*.sql.gz"))
	if len(dumps) != 1 || !strings.Contains(out, "immich-database (not installed, skipped)") {
		t.Fatalf("dumps %v\n%s", dumps, out)
	}
	if _, err := os.Stat(filepath.Join(root, "recovery-staging", "secrets", "homelab.env")); err != nil {
		t.Fatal(".env should be copied into recovery-staging/secrets")
	}
	archives, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "volumes", "moneymatter-attachments", "moneymatter-attachments-*.tar.gz"))
	if len(archives) != 1 || !strings.Contains(clitest.ReadCalls(t, calls), "run --rm --cpu-shares 256 -v homelab_budget_tracker_moneymatter-attachments:/data:ro alpine:3 tar czf - -C /data .") {
		t.Fatalf("attachments archive: %v\n%s", archives, out)
	}
	// Tonight, for Backups' fourteen nights (quality-loop Q4 (a)): each app copied says so; one not installed isn't there.
	nights := backup.LoadNights(backup.NightsPath(root))
	if len(nights) != 1 || nights[0].Apps["paperless-db"] != backup.NightCopied || nights[0].Apps["moneymatter-attachments"] != "" {
		t.Errorf("tonight's results: %+v", nights)
	}
	if _, ok := nights[0].Apps["immich-database"]; ok {
		t.Errorf("an app not installed has a result: %+v", nights[0].Apps)
	}
	// MoneyMatter's database lives in a named volume, not data/appdata: the night measures it for Analytics.
	if vols := storage.Load(storage.Path(root)).Volumes; len(vols) != 1 || vols[0].App != "moneymatter-db" || vols[0].Bytes != 212400000 {
		t.Errorf("the volumes measured: %+v", vols)
	}
}

func TestBackupFailsWhenADatabaseIsStopped(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_paperless-paperless-db-1", Image: "postgres:18", Running: false, Project: "homelab_paperless", Service: "paperless-db"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "backup", "--apply")
	if code == 0 || !strings.Contains(out, "paperless-db is not running: not backed up") {
		t.Fatalf("a stopped database must fail the backup, exit %d:\n%s", code, out)
	}
	if nights := backup.LoadNights(backup.NightsPath(root)); len(nights) != 1 || nights[0].Apps["paperless-db"] != backup.NightStopped {
		t.Errorf("a stopped database's night: %+v", nights)
	}
	if _, code := homelabCmd(t, root, "", "backup", "--apply", "--keep", "0"); code == 0 {
		t.Fatal("--keep 0 would delete the dump just made")
	}
}

// An SQLite app that stopped by itself (or in Docker Desktop) is copied as it is, for its file is still: that is no failed
// backup. One the watchdog stopped because it kept restarting is not, so that what it may be damaging doesn't push out
// its good copies.
func TestBackupCopiesAnSQLiteAppThatStopped(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "bazarr", Image: "lscr.io/linuxserver/bazarr", Running: false, Project: "homelab_media_automation", Service: "bazarr"},
	})
	root, _ := clitest.RepoCopy(t)
	copies := func() int {
		made, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "databases", "bazarr", "bazarr-*.sqlite.gz"))
		return len(made)
	}
	out, code := homelabCmd(t, root, "", "backup", "--apply")
	if nights := backup.LoadNights(backup.NightsPath(root)); code != 0 || copies() != 1 || !strings.Contains(out, "bazarr is not running: its database is copied as it is") || len(nights) != 1 || nights[0].Apps["bazarr"] != backup.NightCopied {
		t.Fatalf("exit %d, %d copies, nights %+v:\n%s", code, copies(), nights, out)
	}
	if log := clitest.ReadCalls(t, calls); strings.Contains(log, " start bazarr") || strings.Contains(log, " up ") {
		t.Errorf("it was started for its copy:\n%s", log)
	}

	if err := stopped.Update(stopped.Path(root), func(r stopped.Record) bool {
		r["bazarr"] = stopped.Stop{Since: time.Now(), Why: stopped.KeptRestarting}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if out, code := homelabCmd(t, root, "", "backup", "--apply"); code == 0 || copies() != 1 || !strings.Contains(out, "bazarr is not running: not backed up") {
		t.Errorf("one that kept restarting: exit %d, %d copies:\n%s", code, copies(), out)
	}
}

// Sonarr and the like: a checked copy of each one's database, and one that has none yet (installed and never opened, or
// under an older file's name) is passed over, without failing the night or stopping the copies after it.
func TestAnAppWithoutItsDatabaseYetDoesNotFailTheNight(t *testing.T) {
	var apps []docker.FakeContainer
	for _, id := range []string{"prowlarr", "sonarr", "radarr", "lidarr", "bazarr", "lazylibrarian"} {
		apps = append(apps, docker.FakeContainer{Name: id, Image: "lscr.io/linuxserver/" + id, Running: true, Project: "homelab_media_automation", Service: id})
	}
	clitest.FakeDocker(t, apps)
	t.Setenv("FAKE_NO_DATABASE", "/config/sonarr.db")
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "backup", "--apply")
	if code != 0 || !strings.Contains(out, "sonarr (no SQLite database yet, skipped)") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	nights := backup.LoadNights(backup.NightsPath(root))
	if len(nights) != 1 {
		t.Fatalf("nights: %+v", nights)
	}
	for _, a := range apps {
		want, copies := backup.NightCopied, 1
		if a.Service == "sonarr" {
			want, copies = backup.NightNone, 0
		}
		made, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "databases", a.Service, a.Service+"-*.sqlite.gz"))
		if got := nights[0].Apps[a.Service]; got != want || len(made) != copies {
			t.Errorf("%s: %q with copies %v, want %q\n%s", a.Service, got, made, want, out)
		}
	}
}

// A night without .env has no settings to copy: said, and alerted about as any step that failed, and the copy before it
// stays. It was passed over in silence, so the backup said all was well with nothing to restore the passwords from.
func TestBackupSaysWhenTheSettingsAreMissing(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	clitest.FakeDocker(t, nil)
	if out, code := homelabCmd(t, root, "", "backup", "--apply"); code != 0 || !strings.Contains(out, ".env copied and verified") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	copied := filepath.Join(root, "recovery-staging", "secrets", "homelab.env")
	before, err := os.ReadFile(copied)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, ".env")); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "backup", "--apply")
	if code == 0 || !strings.Contains(out, "the settings (.env) were not copied") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if after, err := os.ReadFile(copied); err != nil || !bytes.Equal(after, before) {
		t.Errorf("the copy before it: %v", err)
	}
}
