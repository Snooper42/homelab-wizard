package backupcmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/monthly"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/savings"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/storage"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/updates"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// DaysFailing says an app's newest copy is two nights old or more: the
// backup has been failing for days, not only tonight. A copy paused while
// its app waits for a drive is not failing.
func DaysFailing(o backup.Overview, now time.Time) bool {
	return slices.ContainsFunc(o.Copies, func(c backup.Copy) bool {
		return c.State == "stale" && now.Sub(c.Newest) >= 48*time.Hour
	})
}

// Backup dumps every running database marked `dump: postgres`, archives the
// named volumes listed under `archive`, and copies .env into
// recovery-staging, where Duplicati picks them up.
func (h *Cmd) Backup(ctx context.Context, args []string) error {
	fs := cli.NewFlags("backup")
	apply := cli.ApplyFlag(fs)
	keep := fs.Int("keep", 7, "")
	// --apps: only these apps' dumps and archives (before an update).
	only := fs.String("apps", "", "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	b := &backupRun{h: h, u: h.UI, keep: *keep, selected: map[string]bool{}, night: backup.NightResults{}}
	for _, id := range cli.SplitList(*only) {
		b.selected[id] = true
	}
	var err error
	if b.client, err = h.Docker(ctx); err != nil {
		return err
	}
	if b.containers, err = b.client.Containers(ctx); err != nil {
		return err
	}
	if b.keep < 1 {
		return fmt.Errorf("--keep must be at least 1")
	}
	b.report = detect.Analyze(h.Catalog, b.containers)
	b.plan()
	if err := h.GoAhead(*apply, "\nBack up now?"); err != nil {
		return err
	}
	b.now = time.Now()
	if b.whole() {
		b.preflight()
	}
	// The steps of a whole backup; the dump before an update (--apps)
	// is a part of that update's step, so it reports none.
	b.steps = len(b.jobs) + len(b.volumes) + 4
	b.dumps(ctx)
	b.archives(ctx)
	b.copies(ctx)
	if !b.whole() {
		if len(b.failures) > 0 {
			return fmt.Errorf("%s", strings.Join(b.failures, "; "))
		}
		return nil // the nightly extras below are for the nightly run
	}
	b.nightly(ctx)
	if len(b.failures) > 0 {
		b.alertFailed(ctx)
		// A step that fails every night takes neither of these with it.
		h.remindVaultExport(ctx)
		h.SendWeekly(ctx)
		return fmt.Errorf("%d backup step(s) failed", len(b.failures))
	}
	h.remindRestoreTest(ctx)
	h.RemindKopiaRestoreTest(ctx)
	h.remindVaultExport(ctx)
	h.SendWeekly(ctx)
	return nil
}

// backupRun is one homelab backup: its plan, then each step, counting
// what failed and each app's result tonight.
type backupRun struct {
	h          *Cmd
	u          *ui.UI
	keep       int             // the newest dumps kept of each database
	selected   map[string]bool // --apps: only these; empty for a whole backup
	client     *docker.Client
	containers []docker.Container
	report     *detect.Report
	jobs       []dumpJob
	volumes    []volumeJob
	failures   []string
	// Each app's result tonight, for Backups' fourteen nights (a whole run only).
	night    backup.NightResults
	now      time.Time
	steps, n int
}

// dumpJob is a database dumped from its app's running container.
type dumpJob struct {
	app       *catalog.App
	container string
	wake      bool // stopped with its app: started for the copy, and stopped again
}

// volumeJob is a named volume archived: its compose name, its Docker name
// (<project>_<name>), and its app.
type volumeJob struct{ name, full, app string }

// whole says this is the nightly backup of everything, not the dump before
// an update (--apps).
func (b *backupRun) whole() bool { return len(b.selected) == 0 }

// fail notes a step that failed.
func (b *backupRun) fail(err error) {
	b.failures = append(b.failures, err.Error())
	b.u.Fail("%v", err)
}

// step numbers a whole backup's steps as they go.
func (b *backupRun) step(format string, args ...any) {
	if b.n++; b.whole() {
		if b.h.within != nil {
			b.h.within(b.n, b.steps)
			return
		}
		b.u.Step(b.n, b.steps, format, args...)
	}
}

// plan finds what is dumped and archived, from the apps that run, and says
// it, with the apps not running (not backed up) and what is copied besides.
func (b *backupRun) plan() {
	h, u, report := b.h, b.u, b.report
	u.Title("Backup")
	resting := stopped.Load(stopped.Path(h.Root))
	for _, a := range h.Catalog.Apps {
		if a.Meta.Dump == "" && len(a.Meta.Archive) == 0 || !b.whole() && !b.selected[a.ID] {
			continue
		}
		ctr, ok := cli.RunningContainer(report, a.ID)
		// Stopped on purpose, asleep, or resting for Library: its files are still, and copied as they are. So are an SQLite
		// app's that stopped by itself: its copy is checked as any other, and that it is down is said, but fails no backup. A
		// PostgreSQL is only read up: one stopped with its app runs for its copy.
		wake := false
		if st, m := report.State(a.ID); !ok && st == detect.Stopped && m != nil && (resting.Has(a.ID) || strings.HasPrefix(a.Meta.Dump, "sqlite:")) {
			why := resting[a.ID].Why
			if wake = a.Meta.Dump == "postgres"; !wake && why != stopped.KeptRestarting && why != stopped.HalfPutBack || wake && why == stopped.WithApp {
				ctr, ok = m.Container, true
				if !resting.Has(a.ID) {
					u.Warn("%s is not running: its database is copied as it is", a.ID)
				}
			}
		}
		if !ok {
			// Not installed is a choice; installed but not running means
			// last night's dump silently stays the newest.
			switch st, _ := report.State(a.ID); st {
			case detect.NotInstalled:
				u.Info("%s %s", a.ID, u.Dim("(not installed, skipped)"))
			case detect.External:
				b.failures = append(b.failures, core.OutsideLine(a.ID))
				b.night.Set(a.ID, backup.NightOutside)
				u.Warn("%s runs outside the homelab: not backed up (homelab adopt %s)", a.ID, a.ID)
			default:
				b.failures = append(b.failures, core.NotRunningLine(a.ID))
				b.night.Set(a.ID, backup.NightStopped)
				u.Warn("%s is not running: not backed up", a.ID)
			}
			continue
		}
		if a.Meta.Dump != "" {
			b.jobs = append(b.jobs, dumpJob{a, ctr.Name, wake})
			u.Info("dump %s → %s", a.ID, h.Rel(h.StagingDir("databases", a.ID)))
		}
		for _, v := range a.Meta.Archive {
			b.volumes = append(b.volumes, volumeJob{v, a.Project() + "_" + v, a.ID})
			u.Info("archive volume %s → %s", v, h.Rel(h.StagingDir("volumes", v)))
		}
	}
	if b.whole() {
		u.Info("note each app's image → %s", h.Rel(h.StagingDir("databases", backup.ImagesFolder)))
	}
	u.Info("copy .env → %s", h.Rel(h.StagingDir("secrets", "homelab.env")))
	if b.whole() {
		u.Info("copy the homelab's own records (data/*.json, people, sso, finance receipts and card pictures, members' Finances) → %s", h.Rel(h.StagingDir("secrets", backup.RecordsFolder)))
		u.Info("copy what only the apps may read (their keys), if any, with a temporary container that can't write and has no network → %s", h.Rel(h.StagingDir("secrets", backup.AppKeysFolder)))
	}
	u.Info("keep the newest %d dumps of each database", b.keep)
}

// preflight: what would make tonight's off-site backups wrong without
// Duplicati failing: its folder gone, or a drive's folder empty in place of
// the photos it backed up before (duplicati.Preflight).
func (b *backupRun) preflight() {
	h := b.h
	if st, _ := b.report.State("duplicati"); st == detect.NotInstalled {
		return
	}
	env := h.EnvMap()
	env["SYNC_ROOT"] = h.hostPath(cmp.Or(env["SYNC_ROOT"], "./data/sync"))
	home, _ := os.UserHomeDir()
	for _, line := range duplicati.Preflight(env, home, h.hostPath(cmp.Or(env["BACKUP_DESTINATION"], "./backups"))) {
		b.failures = append(b.failures, line)
		b.u.Fail("%s", line)
	}
}

// dumps copies each database, keeping the newest of each.
func (b *backupRun) dumps(ctx context.Context) {
	h, u, jobs := b.h, b.u, b.jobs
	for i, j := range jobs {
		b.step("Copying %s's database", j.app.Name())
		if strings.HasPrefix(j.app.Meta.Dump, "sqlite:") && !slices.ContainsFunc(jobs[:i], func(p dumpJob) bool { return strings.HasPrefix(p.app.Meta.Dump, "sqlite:") }) {
			if err := h.ensureSQLiteImage(ctx, b.client); err != nil {
				b.fail(err)
			}
		}
		dir := h.StagingDir("databases", j.app.ID)
		// A dump that hangs (a lock it waits on forever) must not hold up
		// every later night.
		dctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
		var path string
		var err error
		if db, ok := strings.CutPrefix(j.app.Meta.Dump, "sqlite:"); ok {
			path, err = backup.SQLiteDump(dctx, b.client, j.container, db, dir, j.app.ID, b.now)
		} else {
			path, err = b.postgres(dctx, j, dir)
		}
		cancel()
		if errors.Is(err, backup.ErrNoDatabase) {
			b.night.Set(j.app.ID, backup.NightNone)
			u.Info("%s %s", j.app.ID, u.Dim("(no SQLite database yet, skipped)"))
			continue
		}
		if err != nil {
			b.night.Set(j.app.ID, backup.NightFailed)
			b.fail(err)
			continue
		}
		b.night.Set(j.app.ID, backup.NightCopied)
		info, _ := os.Stat(path)
		removed, _ := backup.Rotate(dir, j.app.ID, b.keep)
		u.OK("%s: %s (%s)%s", j.app.ID, filepath.Base(path), cli.Size(info.Size()), map[bool]string{true: fmt.Sprintf(", removed %d old", len(removed)), false: ""}[len(removed) > 0])
	}
}

// postgres dumps one PostgreSQL; one stopped with its app runs just for that.
func (b *backupRun) postgres(ctx context.Context, j dumpJob, dir string) (string, error) {
	if j.wake {
		p, on := b.h.Project(j.app.File), j.app.Profiles
		defer func() {
			// Ended early too: it goes back to being stopped, as its app is.
			if err := b.client.Compose(context.WithoutCancel(ctx), p, on, "stop", j.app.ID); err != nil {
				b.u.Warn("%s was started for its copy, and couldn't be stopped again: %v", j.app.ID, err)
			}
		}()
		if err := b.client.Compose(ctx, p, on, "start", j.app.ID); err != nil {
			return "", fmt.Errorf("starting %s for its copy: %w", j.app.ID, err)
		}
		if err := pgReady(ctx, b.client, j.container, 2*time.Minute); err != nil {
			return "", err
		}
	}
	return backup.PostgresDump(ctx, b.client, j.container, dir, j.app.ID, b.now)
}

// archives copies each named volume, keeping the newest of each.
func (b *backupRun) archives(ctx context.Context) {
	for _, vol := range b.volumes {
		name := vol.name
		b.step("Copying the %s volume", name)
		dir := b.h.StagingDir("volumes", name)
		vctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
		path, entries, err := backup.VolumeArchive(vctx, b.client, vol.full, dir, name, b.now)
		cancel()
		if err != nil {
			b.night.Set(vol.app, backup.NightFailed)
			b.fail(err)
			continue
		}
		b.night.Set(vol.app, backup.NightCopied)
		info, _ := os.Stat(path)
		_, _ = backup.Rotate(dir, name, b.keep)
		b.u.OK("%s: %s (%d files, %s)", name, filepath.Base(path), entries, cli.Size(info.Size()))
	}
}

// copies: each app's image, .env, and the homelab's own records; and the
// copies made before updates, once their rollback window closed, go.
func (b *backupRun) copies(ctx context.Context) {
	h, u := b.h, b.u
	if b.whole() {
		// The versions that wrote these dumps, for a restore to start first.
		b.step("Noting each app's image")
		if path, count, err := h.RecordImages(ctx, b.client, b.report, b.now, b.keep); err != nil {
			b.fail(err)
		} else {
			u.OK("%d apps' images: %s", count, filepath.Base(path))
		}
	}
	b.step("Copying the settings (.env)")
	if _, err := os.Stat(h.EnvFile); err == nil {
		if _, err := backup.CopyVerified(h.EnvFile, h.StagingDir("secrets", "homelab.env")); err != nil {
			b.fail(err)
		} else {
			u.OK(".env copied and verified")
		}
	} else if err = fmt.Errorf("the settings (.env) were not copied, and the last copy is kept: %w", err); b.whole() {
		b.fail(err)
	} else {
		u.Warn("%v", err) // an update's dump, which is good without them
	}
	if !b.whole() {
		return
	}
	// The household, the paired phones, and the apps' sign-in settings
	// live beside data/appdata, outside every Duplicati source; the
	// Secrets job takes this copy off-site with .env.
	b.step("Copying the homelab's own records")
	if count, err := backup.CopyRecords(filepath.Join(h.Root, "data"), h.StagingDir("secrets", backup.RecordsFolder)); err != nil {
		b.failures = append(b.failures, err.Error())
		u.Fail("copying the homelab's records: %v", err)
	} else {
		u.OK("%d of the homelab's own records copied", count)
	}
	b.step("Copying what only the apps may read")
	b.appKeys(ctx)
	// The copies made before updates, once their rollback window closed.
	if gone := backup.ExpireCopies(h.StagingDir(), b.now, updates.Keep); len(gone) > 0 {
		u.Info("removed %d copies made before updates, past the week a rollback can use them", len(gone))
	}
}

// appKeys copies the files only an app may read, which Duplicati, running as
// this account, can't: on Linux, those an app wrote as root for itself.
func (b *backupRun) appKeys(ctx context.Context) {
	h, u := b.h, b.u
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	count, left, err := backup.CopyAppKeys(h.appsFolders(), h.StagingDir("secrets", backup.AppKeysFolder), func(dir string, names []string, w io.Writer) error {
		return ReadAsRoot(ctx, b.client, dir, names, w)
	})
	if len(left) > 0 {
		u.Info("not in the backups, as only the app may read them: %s", strings.Join(left, ", "))
	}
	if err != nil {
		b.failures = append(b.failures, "copying what only the apps may read: "+err.Error())
		u.Fail("copying what only the apps may read: %v", err)
		return
	}
	if count > 0 {
		u.OK("%d files only the apps may read copied, by a temporary container", count)
	}
}

// appsFolders are the folders the apps keep their data in, as Duplicati's
// sources name them.
func (h *Cmd) appsFolders() []backup.AppsFolder {
	return []backup.AppsFolder{{Name: "appdata", Dir: appdata.Dir(h.Root)}, {Name: "homelab-appdata", Dir: filepath.Join(h.Root, "appdata")}}
}

// nightly: what the nightly run keeps and does besides the copies: tonight's
// results, the savings, the storage and what grew, the weekly clean, a look
// for updates, Finances' reminders, and a backup job added since Setup.
func (b *backupRun) nightly(ctx context.Context) {
	h, u, client, report := b.h, b.u, b.client, b.report
	if err := backup.RecordNight(backup.NightsPath(h.Root), b.now, b.night); err != nil {
		u.Warn("recording tonight's results: %v", err)
	}
	// The day's yearly saving, as Status shows it, for the app's trend.
	st := api.StatusOf(ctx, h.Catalog, b.containers, h.EnvMap(), false)
	if err := savings.Record(savings.HistoryPath(h.Root), time.Now(), st.Savings, st.SavingsLibrary); err != nil {
		u.Warn("recording the savings: %v", err)
	}
	// How the days since went, before the records they come from let go of them.
	if err := monthly.Record(monthly.Path(h.Root), time.Now(), core.MonthSources(h.Root, time.Now())); err != nil {
		u.Warn("recording the day: %v", err)
	}
	// What each person's photos and each app's folder take, for Status.
	rec := storage.Record{When: time.Now(), Photos: []storage.Person{}, Apps: storage.AppFolders(appdata.Dir(h.Root), filepath.Join(h.Root, "appdata"))}
	if ctr, ok := cli.RunningContainer(report, "immich-database"); ok {
		if photos, err := storage.ImmichPhotos(ctx, client, ctr.Name); err != nil {
			u.Warn("%v", err)
		} else {
			rec.Photos = photos
		}
	}
	// The apps' named volumes (MoneyMatter's and Immich's databases), which
	// data/appdata doesn't hold.
	if vols, err := client.Volumes(ctx); err != nil {
		u.Warn("reading the volumes' sizes: %v", err)
	} else {
		names, sizes := make([]string, len(vols)), make([]float64, len(vols))
		for i, v := range vols {
			names[i], sizes[i] = v.ComposeName(), cli.ParseSize(v.Size)
		}
		rec.Volumes = storage.NamedVolumes(names, sizes)
	}
	if err := rec.Save(storage.Path(h.Root)); err != nil {
		u.Warn("recording the storage: %v", err)
	}
	// The same sizes, and Library's, kept a day at a time: what grew this week.
	h.RecordGrowth(rec, time.Now())
	// Once a week, the homelab's own leftovers (DISK_CLEANUP).
	h.WeeklyClean(ctx, client, report, b.containers, time.Now())
	// Ask GitHub once a day, so the app and the menu bar know of updates.
	if c, err := upgrade.Inspect(ctx, h.Root, true); err == nil && c.Behind > 0 {
		u.Info("%d change(s) waiting on GitHub: homelab upgrade (or Setup › Update) gets them", c.Behind)
	}
	// Finances' reminders go whatever became of the backup.
	h.FinanceReminders(ctx, time.Now())
	// A backup job added since Setup made the others (the synced Files).
	h.AddMissingBackupJobs(ctx)
}

// alertFailed tells the household what failed. Failing for days (a copy two
// nights old) is serious: it sounds in the quiet hours too.
func (b *backupRun) alertFailed(ctx context.Context) {
	h, report := b.h, b.report
	priority := 4
	installed := func(a *catalog.App) bool {
		st, _ := report.State(a.ID)
		return st == detect.Running || st == detect.Stopped
	}
	waiting := func(a *catalog.App) string { return core.WaitingFor(report, a) }
	if DaysFailing(backup.Read(h.Root, backup.SourcesFor(h.Catalog, installed, waiting), h.EnvMap(), time.Now()), time.Now()) {
		priority = notify.Serious
	}
	h.Alert(ctx, "duplicati-alerts", notify.Message{Kind: notify.KindBackups, Title: core.BackupFailedTitle, Body: strings.Join(b.failures, "\n"), Priority: priority, Tags: []string{"warning"}})
}

// ensureSQLiteImage builds the helper image for SQLite dumps once.
func (h *Cmd) ensureSQLiteImage(ctx context.Context, client *docker.Client) error {
	if _, err := client.Runner.Output(ctx, client.Bin, "image", "inspect", backup.SQLiteImage); err == nil {
		return nil
	}
	h.UI.Info("building %s for SQLite dumps (once)", backup.SQLiteImage)
	if _, err := client.Runner.Output(ctx, client.Bin, "build", "-t", backup.SQLiteImage, filepath.Join(h.Root, "dockerfiles", "sqlite")); err != nil {
		return fmt.Errorf("building the SQLite helper image: %w", err)
	}
	return nil
}

// remindVaultExport keeps an encrypted Bitwarden export next to the other
// secrets: a monthly reminder to make one, and an alert every night while a
// plain (readable) export sits in the backup. Only when Vaultwarden is set up.
func (h *Cmd) remindVaultExport(ctx context.Context) {
	if _, err := os.Stat(appdata.Path(h.Root, "vaultwarden")); err != nil {
		return
	}
	newest, plain := backup.VaultExports(h.StagingDir("secrets"))
	if len(plain) > 0 {
		h.UI.Warn("a plain vault export is in recovery-staging/secrets: %s", strings.Join(plain, ", "))
		h.Alert(ctx, "duplicati-alerts", notify.Message{
			Kind:     notify.KindBackups,
			Title:    "Homelab: delete the plain vault export",
			Body:     strings.Join(plain, ", ") + " in recovery-staging/secrets holds every password readable. Delete it and export again as an encrypted .json.",
			Priority: 4,
			Tags:     []string{"warning"},
		})
	}
	l := backup.LoadRestoreLog(h.RestoreLogPath())
	if !l.VaultReminderDue(newest, time.Now()) {
		return
	}
	last := "never"
	if !newest.IsZero() {
		last = newest.Format("2 January")
	}
	h.UI.Info("the monthly vault export is due (last: %s); sending a reminder", last)
	h.Alert(ctx, "duplicati-alerts", notify.Message{
		Kind:  notify.KindBackups,
		Title: "Homelab: time to export the password vault",
		Body: "Last export: " + last + ". In the Bitwarden web vault: Tools > Export vault > .json (Encrypted) > Password protected " +
			"(keep that password outside the vault), then save it in recovery-staging/secrets in the homelab folder; the nightly Secrets job takes it off-site.",
		Tags: []string{"key"},
	})
	l.LastVaultReminder = time.Now()
	_ = l.Save(h.RestoreLogPath())
}
