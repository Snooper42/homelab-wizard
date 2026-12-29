//go:build realdocker

package realdocker

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/duplicati"
)

// TestRebuildFromDuplicati is Disaster Recovery's full rebuild against real
// Docker, on a homelab of its own: apps with data in them, the nightly
// backup, and every Duplicati job run into a backup folder beside the
// homelab, as a backup drive would be; then the homelab wiped, and `homelab
// rebuild <that folder>` with DUPLICATI_SECRETS_PASSPHRASE brings back .env,
// the apps' data, and the databases from those backups alone (1.0: "A
// restore brings back the versions that wrote the data"), each app
// answering with its data again. The rebuild's time goes on the run's
// summary page, held to the last good run's (rebuildTiming). REALDOCKER_REBUILD=1 runs it (the nightly workflow's
// rebuild job).
func TestRebuildFromDuplicati(t *testing.T) {
	if os.Getenv("REALDOCKER_REBUILD") == "" {
		t.Skip("REALDOCKER_REBUILD is not set")
	}
	l := newLab(t)
	t.Cleanup(func() {
		if t.Failed() {
			l.keepReport()
		}
		_, _ = l.try("uninstall", "--data", "--apply")
	})
	var as []realApp
	for _, a := range apps {
		// CouchDB is copied while it runs: its files are append-only, so
		// the copy must open as it was (no dump of its own).
		if slices.Contains([]string{"duplicati", "vaultwarden", "paperless", "actual-budget", "firefly-iii", "couchdb", "droppedneedle"}, a.id) {
			as = append(as, a)
		}
	}
	var ids []string
	for _, a := range as {
		ids = append(ids, a.id)
	}
	l.run(append([]string{"install"}, append(ids, "--apply")...)...)
	l.setEnv("HOMELAB_BASELINE", "small")
	for _, key := range []string{"MEDIA_ROOT", "DOWNLOADS_ROOT", "IMMICH_UPLOAD_LOCATION"} {
		if dir := l.env(key); dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	l.run("up", "--apply")
	l.up(as)
	// Duplicati's seed gives it the backup folder beside the homelab and
	// makes its jobs; the others put their data in.
	for _, a := range as {
		if a.seed != nil {
			if err := a.seed(l); err != nil {
				t.Fatalf("%s: %v", a.id, err)
			}
		}
	}

	// A key only its app may read, as an app that runs as root writes it: this
	// account and Duplicati can't open it, and it has to come back too.
	const key = "vaultwarden/made-up-key"
	docker(t, "run", "--rm", "--network", "none", "-v", filepath.Join(l.root, "data", "appdata")+":/apps", "alpine:3",
		"sh", "-c", "umask 077; echo only-the-app >/apps/"+key)
	if _, err := os.ReadFile(filepath.Join(l.root, "data", "appdata", key)); err == nil {
		t.Fatal("this account reads root's files: run it as an ordinary one")
	}

	// A link to a place inside an app's container leads out of the folder here:
	// it comes back as it was, and stops nothing.
	const link, inside = "vaultwarden/made-up-link", "/data/attachments"
	docker(t, "run", "--rm", "--network", "none", "-v", filepath.Join(l.root, "data", "appdata")+":/apps", "alpine:3", "ln", "-s", inside, "/apps/"+link)

	// The night: the backup's copies, then every Duplicati job.
	l.run("backup", "--apply")
	tornVault(t, l)
	runDuplicatiJobs(t, l)
	dest, secret := l.env("BACKUP_DESTINATION"), l.env(duplicati.SecretsPassphraseKey)
	if dest == "" || secret == "" {
		t.Fatalf("BACKUP_DESTINATION %q, a Secrets passphrase set: %v", dest, secret != "")
	}

	// .env keeps the version each app runs (<APP>_DIGEST), and goes off
	// site with Homelab Secrets.
	pins := map[string]string{}
	for _, a := range as {
		kept := l.env(strings.ToUpper(strings.ReplaceAll(a.id, "-", "_")) + "_DIGEST")
		if i := strings.LastIndex(kept, "@sha256:"); i >= 0 {
			pins[a.id] = kept[i+1:]
		}
	}
	if pins["vaultwarden"] == "" || pins["paperless"] == "" {
		t.Fatalf(".env keeps no version for Vaultwarden or Paperless: %v", pins)
	}

	// The machine is lost: nothing of the homelab is left but its files.
	l.run("uninstall", "--data", "--apply")
	if entries, _ := os.ReadDir(filepath.Join(l.root, "data", "appdata")); len(entries) > 0 {
		t.Fatalf("data/appdata still holds %d entries after uninstall --data", len(entries))
	}

	t.Setenv(duplicati.SecretsPassphraseKey, secret)
	start := time.Now()
	said := l.run("rebuild", dest, "--apply")
	for _, want := range []string{"vaultwarden: its database came back damaged", "droppedneedle loaded from "} {
		if !strings.Contains(said, want) {
			t.Errorf("the rebuild did not say %q", want)
		}
	}
	if got, err := os.ReadFile(filepath.Join(l.root, "data", "appdata", key)); err != nil || string(got) != "only-the-app\n" {
		t.Errorf("the key only its app may read did not come back whole: %d bytes, %v", len(got), err)
	}
	if to, err := os.Readlink(filepath.Join(l.root, "data", "appdata", link)); err != nil || to != inside {
		t.Errorf("the link came back as %q (%v)", to, err)
	}
	l.up(as)
	for _, a := range as {
		if a.check != nil {
			if err := a.check(l); err != nil {
				t.Errorf("%s after the rebuild: %v", a.id, err)
			}
		}
	}
	// Each runs the version that wrote its data: uninstall took the
	// images too, so each came back by the digest .env kept.
	for id, sum := range pins {
		image := docker(t, "inspect", "--format", "{{.Image}}", l.container(id))
		if digests := docker(t, "image", "inspect", "--format", "{{json .RepoDigests}}", image); !strings.Contains(digests, "@"+sum) {
			t.Errorf("%s runs %s, not the version .env kept (%s)", id, digests, sum)
		}
	}
	if !t.Failed() {
		l.rebuildTiming(t, len(as), time.Since(start))
	}
}

// tornVault leaves Vaultwarden's database cut in half for Duplicati to copy,
// as a copy made while the app writes can be. Only the night's checked copy
// has it whole, so the account read back after the rebuild came from there.
// (DroppedNeedle's database is in a volume, in no folder Duplicati copies.)
func tornVault(t *testing.T, l *lab) {
	t.Helper()
	name := l.container("vaultwarden")
	docker(t, "stop", name)
	docker(t, "run", "--rm", "--volumes-from", name, "alpine:3", "sh", "-c",
		`set -e; f=/data/db.sqlite3; rm -f "$f-wal" "$f-shm"; n=$(stat -c %s "$f"); [ "$n" -gt 8192 ]; truncate -s $((n / 2)) "$f"`)
}

// runDuplicatiJobs runs each of Duplicati's jobs now, as the night would,
// one after another, and waits for each to finish without an error.
func runDuplicatiJobs(t *testing.T, l *lab) {
	t.Helper()
	port := l.env("DUPLICATI_PORT")
	if port == "" {
		port = "8200"
	}
	base := "http://127.0.0.1:" + port
	ctx := context.Background()
	c, err := duplicati.Login(ctx, base, l.env("DUPLICATI_PASSWORD"))
	if err != nil {
		t.Fatal(err)
	}
	var login struct{ AccessToken string }
	if err := request("POST", base+"/api/v1/auth/login", map[string]any{"Password": l.env("DUPLICATI_PASSWORD"), "RememberMe": false}, &login); err != nil {
		t.Fatal(err)
	}
	if err := duplicatiIdle(base, login.AccessToken, 10*time.Minute); err != nil {
		t.Fatal(err)
	}
	jobs, err := c.Jobs(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range jobs {
		// Duplicati keeps the second a run finished, so a run in the same
		// second as since counts.
		since := time.Now().Truncate(time.Second)
		if err := c.Run(ctx, j.ID); err != nil {
			t.Fatalf("running %s: %v", j.Name, err)
		}
		// The run is queued first: idle alone may be the moment before it
		// starts, so wait for its finish to be recorded.
		deadline := time.Now().Add(10 * time.Minute)
		for {
			done, err := c.Jobs(ctx, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(done, func(d duplicati.Job) bool { return d.ID == j.ID })
			if i < 0 {
				t.Fatalf("%s is gone from Duplicati's jobs", j.Name)
			}
			if d := done[i]; !d.LastError.Before(since) {
				t.Fatalf("%s did not back up: %q", j.Name, d.ErrorMessage)
			} else if !d.LastFinished.Before(since) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s did not finish within 10 minutes of being started", j.Name)
			}
			time.Sleep(3 * time.Second)
		}
		if err := duplicatiIdle(base, login.AccessToken, 10*time.Minute); err != nil {
			t.Fatalf("%s: %v", j.Name, err)
		}
		t.Logf("%s backed up", j.Name)
	}
}
