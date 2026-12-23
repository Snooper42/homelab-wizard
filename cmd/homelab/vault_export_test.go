package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The nightly backup says each night that a readable export of the password
// vault is in what it sends off-site, by name only, and asks for an encrypted
// one once a month, not every night. Without the password manager it says
// nothing.
func TestBackupLooksAfterTheVaultExport(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	secrets := filepath.Join(root, "recovery-staging", "secrets")
	if err := os.MkdirAll(secrets, 0o700); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(secrets, "bitwarden_export_20261201.json")
	if err := os.WriteFile(plain, []byte(`{"password":"a-made-up-vault-password"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	night := func() (deletes, exports int) {
		t.Helper()
		out, code := homelabCmd(t, root, "", "backup", "--apply")
		if code != 0 {
			t.Fatalf("backup: exit %d:\n%s", code, out)
		}
		list, err := history.AlertsIn(root, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list {
			if strings.Contains(a.Title+a.Body+out, "a-made-up-vault-password") {
				t.Fatal("what the export holds is in an alert or the log")
			}
			switch a.Title {
			case "Homelab: delete the plain vault export":
				deletes++
				if !strings.Contains(a.Body, "bitwarden_export_20261201.json") {
					t.Errorf("which file: %s", a.Body)
				}
			case "Homelab: time to export the password vault":
				exports++
			}
		}
		return deletes, exports
	}

	if d, e := night(); d != 0 || e != 0 {
		t.Fatalf("no password manager here: %d, %d alerts", d, e)
	}
	if err := os.MkdirAll(filepath.Join(root, "data", "appdata", "vaultwarden"), 0o755); err != nil {
		t.Fatal(err)
	}
	if d, e := night(); d != 1 || e != 1 {
		t.Fatalf("the first night: %d to delete, %d to export; want 1, 1", d, e)
	}
	if d, e := night(); d != 2 || e != 1 {
		t.Fatalf("the second night: %d to delete, %d to export; want 2, 1", d, e)
	}

	// Encrypted, and made this month: neither, even when the reminder is due.
	if err := os.Rename(plain, filepath.Join(secrets, "bitwarden_encrypted_export_20261201.json")); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(root, "scripts", "logs", "restore-test.json")
	l := backup.LoadRestoreLog(log)
	if l.LastVaultReminder.IsZero() {
		t.Fatal("when it last reminded isn't kept")
	}
	l.LastVaultReminder = time.Now().Add(-40 * 24 * time.Hour)
	if err := l.Save(log); err != nil {
		t.Fatal(err)
	}
	if d, e := night(); d != 2 || e != 1 {
		t.Fatalf("with an encrypted one: %d to delete, %d to export; want 2, 1", d, e)
	}
}

// One database that fails every night doesn't take the week's summary, or the
// word on a readable vault export, with it: they were skipped whenever any
// step failed.
func TestAFailedBackupStillSendsTheRest(t *testing.T) {
	clitest.FakeDocker(t, ghostfolioDB())
	t.Setenv("FAKE_DUMP", "fails")
	root, _ := clitest.RepoCopy(t)
	for _, d := range []string{"recovery-staging/secrets", "data/appdata/vaultwarden"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "recovery-staging/secrets/bitwarden_export_1.csv"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	b, weekly := h.backupCmd(), 0
	b.SendWeekly = func(context.Context) { weekly++ }
	if err := b.Backup(context.Background(), []string{"--apply"}); err == nil || !strings.Contains(err.Error(), "failed") {
		t.Fatalf("a dump that fails reads as fine: %v", err)
	}
	list, err := history.AlertsIn(root, 0)
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]int{}
	for _, a := range list {
		said[a.Title]++
	}
	if weekly != 1 || said["Homelab: delete the plain vault export"] != 1 {
		t.Errorf("the summary %d times, alerts %v", weekly, said)
	}
}
