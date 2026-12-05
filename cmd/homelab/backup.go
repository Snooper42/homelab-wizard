package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/savings"
	"github.com/Snooper42/homelab-wizard/internal/storage"
	"github.com/Snooper42/homelab-wizard/internal/updates"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// daysFailing says an app's newest copy is two nights old or more: the
// backup has been failing for days, not only tonight. A copy paused while
// its app waits for a drive is not failing.
func daysFailing(o backup.Overview, now time.Time) bool {
	return slices.ContainsFunc(o.Copies, func(c backup.Copy) bool {
		return c.State == "stale" && now.Sub(c.Newest) >= 48*time.Hour
	})
}

// backup dumps every running database marked `dump: postgres`, archives the
// named volumes listed under `archive`, and copies .env into
// recovery-staging, where Duplicati picks them up.
func (h *homelab) backup(ctx context.Context, args []string) error {
	fs := newFlags("backup")
	apply := applyFlag(fs)
	keep := fs.Int("keep", 7, "")
	// --apps: only these apps' dumps and archives (before an update).
	only := fs.String("apps", "", "")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	selected := map[string]bool{}
	for _, id := range splitList(*only) {
		selected[id] = true
	}
	client, err := h.docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	if *keep < 1 {
		return fmt.Errorf("--keep must be at least 1")
	}
	report := detect.Analyze(h.catalog, containers)
	u := h.ui
	u.Title("Backup")
	type job struct {
		app       *catalog.App
		container string
	}
	var jobs []job
	type volume struct{ name, full, app string } // compose name, Docker name (<project>_<name>), its app
	var volumes []volume
	var failures []string
	// Each app's result tonight, for Backups' fourteen nights (a whole run only).
	night := backup.NightResults{}
	for _, a := range h.catalog.Apps {
		if a.Meta.Dump == "" && len(a.Meta.Archive) == 0 || len(selected) > 0 && !selected[a.ID] {
			continue
		}
		ctr, ok := runningContainer(report, a.ID)
		if !ok {
			// Not installed is a choice; installed but not running means
			// last night's dump silently stays the newest.
			switch st, _ := report.State(a.ID); st {
			case detect.NotInstalled:
				u.Info("%s %s", a.ID, u.Dim("(not installed, skipped)"))
			case detect.External:
				failures = append(failures, core.OutsideLine(a.ID))
				night.Set(a.ID, backup.NightOutside)
				u.Warn("%s runs outside the homelab: not backed up (homelab adopt %s)", a.ID, a.ID)
			default:
				failures = append(failures, core.NotRunningLine(a.ID))
				night.Set(a.ID, backup.NightStopped)
				u.Warn("%s is not running: not backed up", a.ID)
			}
			continue
		}
		if a.Meta.Dump != "" {
			jobs = append(jobs, job{a, ctr.Name})
			u.Info("dump %s → %s", a.ID, h.rel(h.stagingDir("databases", a.ID)))
		}
		for _, v := range a.Meta.Archive {
			volumes = append(volumes, volume{v, a.Project() + "_" + v, a.ID})
			u.Info("archive volume %s → %s", v, h.rel(h.stagingDir("volumes", v)))
		}
	}
	if len(selected) == 0 {
		u.Info("note each app's image → %s", h.rel(h.stagingDir("databases", backup.ImagesFolder)))
	}
	u.Info("copy .env → %s", h.rel(h.stagingDir("secrets", "homelab.env")))
	if len(selected) == 0 {
		u.Info("copy the homelab's own records (data/*.json, people, sso, finance receipts and card pictures, members' Finances) → %s", h.rel(h.stagingDir("secrets", backup.RecordsFolder)))
	}
	u.Info("keep the newest %d dumps of each database", *keep)
	if err := h.goAhead(*apply, "\nBack up now?"); err != nil {
		return err
	}
	now := time.Now()
	if len(selected) == 0 {
		// What would make tonight's off-site backups wrong without Duplicati
		// failing: its folder gone, or a drive's folder empty in place of
		// the photos it backed up before (duplicati.Preflight).
		if st, _ := report.State("duplicati"); st != detect.NotInstalled {
			env := h.envMap()
			env["SYNC_ROOT"] = h.hostPath(cmp.Or(env["SYNC_ROOT"], "./data/sync"))
			home, _ := os.UserHomeDir()
			for _, line := range duplicati.Preflight(env, home, h.hostPath(cmp.Or(env["BACKUP_DESTINATION"], "./backups"))) {
				failures = append(failures, line)
				u.Fail("%s", line)
			}
		}
	}
	// The steps of a whole backup; the dump before an update (--apps)
	// is a part of that update's step, so it reports none.
	steps, n := len(jobs)+len(volumes)+3, 0
	step := func(format string, args ...any) {
		if n++; len(selected) == 0 {
			u.Step(n, steps, format, args...)
		}
	}
	for i, j := range jobs {
		step("Copying %s's database", j.app.Name())
		if strings.HasPrefix(j.app.Meta.Dump, "sqlite:") && !slices.ContainsFunc(jobs[:i], func(p job) bool { return strings.HasPrefix(p.app.Meta.Dump, "sqlite:") }) {
			if err := h.ensureSQLiteImage(ctx, client); err != nil {
				failures = append(failures, err.Error())
				u.Fail("%v", err)
			}
		}
		dir := h.stagingDir("databases", j.app.ID)
		// A dump that hangs (a lock it waits on forever) must not hold up
		// every later night.
		dctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
		var path string
		var err error
		if db, ok := strings.CutPrefix(j.app.Meta.Dump, "sqlite:"); ok {
			path, err = backup.SQLiteDump(dctx, client, j.container, db, dir, j.app.ID, now)
		} else {
			path, err = backup.PostgresDump(dctx, client, j.container, dir, j.app.ID, now)
		}
		cancel()
		if errors.Is(err, backup.ErrNoDatabase) {
			night.Set(j.app.ID, backup.NightNone)
			u.Info("%s %s", j.app.ID, u.Dim("(no SQLite database yet, skipped)"))
			continue
		}
		if err != nil {
			night.Set(j.app.ID, backup.NightFailed)
			failures = append(failures, err.Error())
			u.Fail("%v", err)
			continue
		}
		night.Set(j.app.ID, backup.NightCopied)
		info, _ := os.Stat(path)
		removed, _ := backup.Rotate(dir, j.app.ID, *keep)
		u.OK("%s: %s (%s)%s", j.app.ID, filepath.Base(path), size(info.Size()), map[bool]string{true: fmt.Sprintf(", removed %d old", len(removed)), false: ""}[len(removed) > 0])
	}
	for _, vol := range volumes {
		name := vol.name
		step("Copying the %s volume", name)
		dir := h.stagingDir("volumes", name)
		vctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
		path, entries, err := backup.VolumeArchive(vctx, client, vol.full, dir, name, now)
		cancel()
		if err != nil {
			night.Set(vol.app, backup.NightFailed)
			failures = append(failures, err.Error())
			u.Fail("%v", err)
			continue
		}
		night.Set(vol.app, backup.NightCopied)
		info, _ := os.Stat(path)
		_, _ = backup.Rotate(dir, name, *keep)
		u.OK("%s: %s (%d files, %s)", name, filepath.Base(path), entries, size(info.Size()))
	}
	if len(selected) == 0 {
		// The versions that wrote these dumps, for a restore to start first.
		step("Noting each app's image")
		if path, count, err := h.recordImages(ctx, client, report, now, *keep); err != nil {
			failures = append(failures, err.Error())
			u.Fail("%v", err)
		} else {
			u.OK("%d apps' images: %s", count, filepath.Base(path))
		}
	}
	step("Copying the settings (.env)")
	if _, err := os.Stat(h.envFile); err == nil {
		if _, err := backup.CopyVerified(h.envFile, h.stagingDir("secrets", "homelab.env")); err != nil {
			failures = append(failures, err.Error())
			u.Fail("%v", err)
		} else {
			u.OK(".env copied and verified")
		}
	}
	if len(selected) == 0 {
		// The household, the paired phones, and the apps' sign-in settings
		// live beside data/appdata, outside every Duplicati source; the
		// Secrets job takes this copy off-site with .env.
		step("Copying the homelab's own records")
		if count, err := backup.CopyRecords(filepath.Join(h.root, "data"), h.stagingDir("secrets", backup.RecordsFolder)); err != nil {
			failures = append(failures, err.Error())
			u.Fail("copying the homelab's records: %v", err)
		} else {
			u.OK("%d of the homelab's own records copied", count)
		}
	}
	if len(selected) == 0 {
		// The copies made before updates, once their rollback window closed.
		if gone := backup.ExpireCopies(h.stagingDir(), now, updates.Keep); len(gone) > 0 {
			u.Info("removed %d copies made before updates, past the week a rollback can use them", len(gone))
		}
	}
	if len(selected) > 0 {
		if len(failures) > 0 {
			return fmt.Errorf("%s", strings.Join(failures, "; "))
		}
		return nil // the nightly extras below are for the nightly run
	}
	if err := backup.RecordNight(backup.NightsPath(h.root), now, night); err != nil {
		u.Warn("recording tonight's results: %v", err)
	}
	// The day's yearly saving, as Status shows it, for the app's trend.
	if err := savings.Record(savings.HistoryPath(h.root), time.Now(), api.StatusOf(ctx, h.catalog, containers, h.envMap(), false).Savings); err != nil {
		u.Warn("recording the savings: %v", err)
	}
	// What each person's photos and each app's folder take, for Status.
	rec := storage.Record{When: time.Now(), Photos: []storage.Person{}, Apps: storage.AppFolders(appdata.Dir(h.root), filepath.Join(h.root, "appdata"))}
	if ctr, ok := runningContainer(report, "immich-database"); ok {
		if photos, err := storage.ImmichPhotos(ctx, client, ctr.Name); err != nil {
			u.Warn("%v", err)
		} else {
			rec.Photos = photos
		}
	}
	if err := rec.Save(storage.Path(h.root)); err != nil {
		u.Warn("recording the storage: %v", err)
	}
	// The same sizes, and Library's, kept a day at a time: what grew this week.
	h.recordGrowth(rec, time.Now())
	// Once a week, the homelab's own leftovers (DISK_CLEANUP).
	h.weeklyClean(ctx, client, report, containers, time.Now())
	// Ask GitHub once a day, so the app and the menu bar know of updates.
	if c, err := upgrade.Inspect(ctx, h.root, true); err == nil && c.Behind > 0 {
		u.Info("%d change(s) waiting on GitHub: homelab upgrade (or Setup › Update) gets them", c.Behind)
	}
	// Finances' reminders go whatever became of the backup.
	h.sendFinanceReminders(ctx, time.Now())
	// A backup job added since Setup made the others (the synced Files).
	h.addMissingBackupJobs(ctx)
	if len(failures) > 0 {
		// Failing for days (a copy two nights old) is serious: it sounds
		// in the quiet hours too.
		priority := 4
		installed := func(a *catalog.App) bool {
			st, _ := report.State(a.ID)
			return st == detect.Running || st == detect.Stopped
		}
		waiting := func(a *catalog.App) string { return core.WaitingFor(report, a) }
		if daysFailing(backup.Read(h.root, backup.SourcesFor(h.catalog, installed, waiting), h.envMap(), time.Now()), time.Now()) {
			priority = notify.Serious
		}
		h.alert(ctx, "duplicati-alerts", notify.Message{Title: core.BackupFailedTitle, Body: strings.Join(failures, "\n"), Priority: priority, Tags: []string{"warning"}})
		return fmt.Errorf("%d backup step(s) failed", len(failures))
	}
	h.remindRestoreTest(ctx)
	h.remindKopiaRestoreTest(ctx)
	h.remindVaultExport(ctx)
	h.sendWeekly(ctx)
	return nil
}

// ensureSQLiteImage builds the helper image for SQLite dumps once.
func (h *homelab) ensureSQLiteImage(ctx context.Context, client *docker.Client) error {
	if _, err := client.Runner.Output(ctx, client.Bin, "image", "inspect", backup.SQLiteImage); err == nil {
		return nil
	}
	h.ui.Info("building %s for SQLite dumps (once)", backup.SQLiteImage)
	if _, err := client.Runner.Output(ctx, client.Bin, "build", "-t", backup.SQLiteImage, filepath.Join(h.root, "dockerfiles", "sqlite")); err != nil {
		return fmt.Errorf("building the SQLite helper image: %w", err)
	}
	return nil
}

// remindVaultExport keeps an encrypted Bitwarden export next to the other
// secrets: a monthly reminder to make one, and an alert every night while a
// plain (readable) export sits in the backup. Only when Vaultwarden is set up.
func (h *homelab) remindVaultExport(ctx context.Context) {
	if _, err := os.Stat(appdata.Path(h.root, "vaultwarden")); err != nil {
		return
	}
	newest, plain := backup.VaultExports(h.stagingDir("secrets"))
	if len(plain) > 0 {
		h.ui.Warn("a plain vault export is in recovery-staging/secrets: %s", strings.Join(plain, ", "))
		h.alert(ctx, "duplicati-alerts", notify.Message{
			Title:    "Homelab: delete the plain vault export",
			Body:     strings.Join(plain, ", ") + " in recovery-staging/secrets holds every password readable. Delete it and export again as an encrypted .json.",
			Priority: 4,
			Tags:     []string{"warning"},
		})
	}
	l := backup.LoadRestoreLog(h.restoreLogPath())
	if !l.VaultReminderDue(newest, time.Now()) {
		return
	}
	last := "never"
	if !newest.IsZero() {
		last = newest.Format("2 January")
	}
	h.ui.Info("the monthly vault export is due (last: %s); sending a reminder", last)
	h.alert(ctx, "duplicati-alerts", notify.Message{
		Title: "Homelab: time to export the password vault",
		Body: "Last export: " + last + ". In the Bitwarden web vault: Tools > Export vault > .json (Encrypted) > Password protected " +
			"(keep that password outside the vault), then save it in recovery-staging/secrets in the homelab folder; the nightly Secrets job takes it off-site.",
		Tags: []string{"key"},
	})
	l.LastVaultReminder = time.Now()
	_ = l.Save(h.restoreLogPath())
}
