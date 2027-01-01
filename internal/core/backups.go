package core

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
)

// Backups is the state of the nightly backups: each installed app's newest
// database dump or volume archive, the .env copy, the destination folder,
// and the last restore test.
func Backups(ctx context.Context, root string) (backup.Overview, error) {
	c, err := Catalog(root)
	if err != nil {
		return backup.Overview{}, err
	}
	// Installed means a container exists, running or stopped. With the
	// runtime down, the baseline is listed.
	installed := func(app *catalog.App) bool { return !app.Optional() }
	var waiting func(*catalog.App) string
	if _, containers, err := Containers(ctx); err == nil {
		report := detect.Analyze(c, containers)
		installed = func(app *catalog.App) bool {
			st, _ := report.State(app.ID)
			return st == detect.Running || st == detect.Stopped
		}
		waiting = func(app *catalog.App) string { return WaitingFor(report, app) }
	}
	env, now := Env(root), time.Now()
	o := backup.Read(root, backup.SourcesFor(c, installed, waiting), env, now)
	if k, ok := c.Get("kopia"); ok && installed(k) {
		o.Kopia = backup.KopiaLine(o.RestoreTest, env, now)
	}
	o.Asides = backup.Asides(root, func(id string) string {
		if a, ok := c.Get(id); ok {
			return a.Name()
		}
		return id
	})
	return o, nil
}

// WaitingFor is the drive a stopped app waits for, its folders being on a
// drive that is not plugged in; "" when it runs or waits for nothing.
func WaitingFor(report *detect.Report, app *catalog.App) string {
	if st, m := report.State(app.ID); st == detect.Stopped {
		return diskspace.MissingDrive(m.Container.Binds)
	}
	return ""
}

// DuplicatiJobs is each Duplicati backup job's last run, read with
// DUPLICATI_PASSWORD from Duplicati's API, with its last weekly check.
func DuplicatiJobs(ctx context.Context, root string) ([]duplicati.Job, error) {
	env := Env(root)
	port := env["DUPLICATI_PORT"]
	if port == "" {
		port = "8200"
	}
	jobs, err := duplicati.Jobs(ctx, "http://127.0.0.1:"+port, env["DUPLICATI_PASSWORD"], time.Now())
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	jobs = duplicati.At(jobs, backup.CloudApp(runtime.GOOS, home, env["BACKUP_DESTINATION"]), runtime.GOOS)
	return duplicati.WithChecks(jobs, duplicati.LoadChecks(duplicati.CheckPath(root))), nil
}

// BackupGaps is what no backup job copies (Backups' Not in any backup): read against Duplicati's jobs, so none while
// Duplicati can't be asked (its card says why).
func BackupGaps(ctx context.Context, root string) ([]duplicati.Gap, error) {
	jobs, err := DuplicatiJobs(ctx, root)
	if err != nil {
		return nil, err
	}
	env := Env(root)
	home, _ := os.UserHomeDir()
	// The synced Files' folder as Compose resolves it: a relative SYNC_ROOT is under the homelab folder.
	sync := env["SYNC_ROOT"]
	if sync == "" {
		sync = "./data/sync"
	}
	switch {
	case strings.HasPrefix(sync, "~/"):
		sync = filepath.Join(home, sync[2:])
	case !filepath.IsAbs(sync):
		sync = filepath.Join(root, sync)
	}
	env["SYNC_ROOT"] = sync
	return duplicati.Gaps(env, home, jobs), nil
}
