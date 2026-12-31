package backupcmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/kopia"
	"github.com/Snooper42/homelab-wizard/internal/notify"
)

// RestoreTest checks a Duplicati restore against the live files. With
// --auto it first asks Duplicati to restore a sample of settled files from
// the newest version of a job: --job, else the one tested longest ago
// (PickRestoreJob), so each job's backup takes its turn.
func (h *Cmd) RestoreTest(ctx context.Context, args []string) error {
	fs := cli.NewFlags("restore-test")
	sample := fs.Int("sample", 25, "")
	auto := fs.Bool("auto", false, "")
	job := fs.String("job", "", "")
	engine := fs.String("engine", "duplicati", "")
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if *auto && len(pos) == 0 {
		switch *engine {
		case "duplicati":
			before, _ := backup.LoadRestoreLog(h.RestoreLogPath()).Newest("")
			return h.recordUnfinished(*job, before, h.autoRestoreTest(ctx, *job))
		case "kopia":
			return h.kopiaRestoreTest(ctx)
		}
		return fmt.Errorf("--engine is duplicati or kopia, not %q", *engine)
	}
	if len(pos) != 2 {
		return fmt.Errorf("usage: homelab restore-test <restored-folder> <original-folder> [--sample 25]\n  e.g. homelab restore-test recovery-staging/restore-test data/appdata\n  or:  homelab restore-test --auto   (Duplicati restores a sample itself)")
	}
	for i, p := range pos {
		if !filepath.IsAbs(p) {
			pos[i] = filepath.Join(h.Root, p)
		}
	}
	return h.checkRestore(pos[0], pos[1], *sample, time.Time{}, backup.RestoreRun{}, asked{})
}

// RestoreSource is where job j's files are on this machine, for a restore
// test to compare its restore with: the folder, the path Duplicati reads it
// at (/source/appdata/), and the top-level folders the job leaves out. ok is
// false for a job whose files can't be compared: Homelab Databases' dumps
// are made again every night, and Homelab Secrets is not restored into a
// folder to be read (its own test is a rebuild).
func (h *Cmd) RestoreSource(j duplicati.HomelabJob, env map[string]string) (dir, prefix string, skip []string, ok bool) {
	if j.Secrets || j.Folder == "databases" || len(j.Sources) != 1 {
		return "", "", nil, false
	}
	prefix = j.Sources[0]
	switch {
	case prefix == "/source/appdata/":
		dir = appdata.Dir(h.Root)
	case prefix == "/source/homelab-appdata/":
		dir = filepath.Join(h.Root, "appdata")
	case prefix == "/source/stacks/":
		dir = filepath.Join(h.Root, "stacks")
	case j.Host != nil:
		home, _ := os.UserHomeDir()
		dir = h.hostPath(j.Host(env, home))
	default:
		return "", "", nil, false
	}
	for _, e := range j.Exclude {
		if rest, found := strings.CutPrefix(e, prefix); found && rest != "" {
			skip = append(skip, strings.SplitN(rest, "/", 2)[0])
		}
	}
	return dir, prefix, skip, true
}

// PickRestoreJob is the job a restore test without --job restores from:
// the first of RestoreJobs.
func (h *Cmd) PickRestoreJob(jobs []duplicati.Job, env map[string]string) (duplicati.HomelabJob, error) {
	order, err := h.RestoreJobs(jobs, env)
	if err != nil {
		return duplicati.HomelabJob{}, err
	}
	return order[0], nil
}

// RestoreJobs is the order a restore test without --job tries jobs in: of
// the jobs Duplicati has run whose files can be compared, the one whose
// last restore test is the oldest first (never first, then in the night's
// order), so Photos, Files and the rest are each tested in turn, not only
// Homelab AppData (SRE audit M4). A job with too few settled files yet
// gives its turn to the next.
func (h *Cmd) RestoreJobs(jobs []duplicati.Job, env map[string]string) ([]duplicati.HomelabJob, error) {
	ran := map[string]bool{}
	for _, j := range jobs {
		if !j.LastFinished.IsZero() {
			ran[strings.ToLower(j.Name)] = true
		}
	}
	last := map[string]time.Time{}
	for _, r := range backup.LoadRestoreLog(h.RestoreLogPath()).History {
		if r.Engine == "" && r.When.After(last[strings.ToLower(r.Job)]) {
			last[strings.ToLower(r.Job)] = r.When
		}
	}
	var order []duplicati.HomelabJob
	for _, j := range duplicati.HomelabJobs {
		if _, _, _, ok := h.RestoreSource(j, env); ok && ran[strings.ToLower(j.Name)] {
			order = append(order, j)
		}
	}
	if len(order) == 0 {
		return nil, errors.New("no backup job has finished a run yet to test a restore from (Backups › Off-site jobs)")
	}
	slices.SortStableFunc(order, func(a, b duplicati.HomelabJob) int {
		return last[strings.ToLower(a.Name)].Compare(last[strings.ToLower(b.Name)])
	})
	return order, nil
}

// notReady is a job with too few settled files to test a restore with
// yet: a reason to try another job, not a failed restore.
type notReady struct{ dir string }

func (e notReady) Error() string {
	return e.dir + " has too few settled files to test a restore with yet"
}

// IsNotReady says err is a restore test that had nothing to test yet.
func IsNotReady(err error) bool { var n notReady; return errors.As(err, &n) }

// restoreDownloadLimit is how much of a job's backup a restore test
// downloads from the cloud drive first. A larger one (a photo library kept
// online only) is tested through a rebuild instead, or once it is kept on
// this Mac: a monthly test must not pull down the whole library.
const restoreDownloadLimit = 2 << 30

// OnlineOnly is how many bytes under dir the cloud drive keeps online only
// (DatalessFile), what hydrateBackup would download.
func OnlineOnly(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil && DatalessFile(fi) {
			n += fi.Size()
		}
		return nil
	})
	return n
}

// autoRestoreTest has Duplicati restore a dozen settled files from a job
// (spread across its folders) into recovery-staging/restore-test, checks
// them against the live files, and removes the restore when it passes.
// job "" is PickRestoreJob's.
func (h *Cmd) autoRestoreTest(ctx context.Context, job string) error {
	env := h.EnvMap()
	port := env["DUPLICATI_PORT"]
	if port == "" {
		port = "8200"
	}
	c, err := duplicati.Login(ctx, "http://127.0.0.1:"+port, env["DUPLICATI_PASSWORD"])
	if err != nil {
		return err
	}
	if job == "" {
		jobs, err := c.Jobs(ctx, time.Now())
		if err != nil {
			return err
		}
		order, err := h.RestoreJobs(jobs, env)
		if err != nil {
			return err
		}
		var waiting []string
		for _, j := range order {
			h.UI.Info("testing %s: its restore was tested longest ago (--job picks another)", j.Name)
			err := h.restoreJob(ctx, c, env, j)
			if !IsNotReady(err) {
				return err
			}
			h.UI.Info("%v; trying the next job", err)
			waiting = append(waiting, j.Name)
		}
		return h.skipRestore(fmt.Sprintf("%s: too few settled files yet", strings.Join(waiting, ", ")))
	}
	var j duplicati.HomelabJob
	var names []string
	for _, hj := range duplicati.HomelabJobs {
		if strings.EqualFold(hj.Name, job) {
			j = hj
		}
		if _, _, _, ok := h.RestoreSource(hj, env); ok {
			names = append(names, hj.Name)
		}
	}
	if _, _, _, ok := h.RestoreSource(j, env); !ok {
		return fmt.Errorf("--job is one of: %s", strings.Join(names, ", "))
	}
	if err := h.restoreJob(ctx, c, env, j); IsNotReady(err) {
		return h.skipRestore(err.Error())
	} else {
		return err
	}
}

// recordUnfinished records a restore test that stopped before it could
// record itself (Duplicati unreachable, its backup online only) as failed,
// so the Backups card says Failed beside the log, never Passed above it.
// before is the newest test on record when it started.
func (h *Cmd) recordUnfinished(job string, before backup.RestoreRun, err error) error {
	if err == nil {
		return nil
	}
	if r, _ := backup.LoadRestoreLog(h.RestoreLogPath()).Newest(""); !r.When.Equal(before.When) {
		return err // checkRestore or the restore itself recorded it
	}
	h.recordRestore(backup.RestoreRun{When: time.Now(), Summary: "The test stopped: " + err.Error(), Job: job})
	return err
}

// skipRestore notes a restore test with nothing to test yet: said, kept for
// the Backups screen, and not an error, so it never reads as a failure.
func (h *Cmd) skipRestore(reason string) error {
	h.UI.Warn("Not ready yet: %s. Nothing failed; the test runs once there are settled files.", reason)
	l := backup.LoadRestoreLog(h.RestoreLogPath())
	l.Skip(time.Now(), reason)
	if err := l.Save(h.RestoreLogPath()); err != nil {
		h.UI.Warn("could not record the test: %v", err)
	}
	return nil
}

// restoreJob is one job's restore test (autoRestoreTest's): its backup on
// this machine, a dozen settled files restored, and compared.
func (h *Cmd) restoreJob(ctx context.Context, c *duplicati.Client, env map[string]string, j duplicati.HomelabJob) error {
	job := j.Name
	original, prefix, skip, _ := h.RestoreSource(j, env)
	started := time.Now()
	// The job's backup whole on this machine first, as a rebuild has it
	// (hydrateBackup): a cloud drive's placeholders are not a restore test
	// of the backup, only of the drive's sync.
	folder := filepath.Join(h.hostPath(cmp.Or(env["BACKUP_DESTINATION"], "./backups")), j.Folder)
	if online := OnlineOnly(folder); online > restoreDownloadLimit {
		return fmt.Errorf("%s: %s of its backup is kept online only, more than a restore test downloads; set the cloud drive to keep %s on this computer, or test another job (--job)", job, diskspace.Size(uint64(online)), folder)
	}
	if err := h.hydrateBackup(ctx, folder); err != nil {
		return fmt.Errorf("%s: %w", job, err)
	}
	last, err := lastRun(ctx, c, job)
	if err != nil {
		return err
	}
	h.UI.Step(1, 3, "Picking files to test")
	files, err := backup.SampleFiles(original, 12, time.Now(), rand.New(rand.NewSource(time.Now().UnixNano())), skip...) // #nosec G404 -- picks which backed-up files to test, nothing secret
	if err != nil {
		return err
	}
	if len(files) < 2 {
		return notReady{h.Rel(original)}
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = prefix + f // the folder as Duplicati sees it
	}
	staging := h.StagingDir("restore-test")
	if err := ClearRestore(staging); err != nil {
		return err
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return err
	}
	h.giveToPUID(staging)
	h.UI.Step(2, 3, "Duplicati restores %d files", len(files))
	h.UI.Info("asking Duplicati to restore %d file(s) from %q into %s", len(files), job, h.Rel(staging))
	if err := c.Restore(ctx, job, paths, "/staging/restore-test", 15*time.Minute); err != nil {
		h.recordRestore(backup.RestoreRun{When: started, Seconds: secondsSince(started), Summary: "Duplicati's restore failed: " + err.Error(), Job: job})
		return err
	}
	h.UI.Step(3, 3, "Comparing them with the originals")
	if err := h.checkRestore(staging, original, 0, started, backup.RestoreRun{Job: job}, asked{files, last}); err != nil {
		h.UI.Info("the restored files stay in %s for a look", h.Rel(staging))
		return err
	}
	return ClearRestore(staging)
}

// lastRun is when job's last backup began.
func lastRun(ctx context.Context, c *duplicati.Client, job string) (time.Time, error) {
	jobs, err := c.Jobs(ctx, time.Now())
	if err != nil {
		return time.Time{}, err
	}
	for _, j := range jobs {
		if strings.EqualFold(j.Name, job) && !j.LastFinished.IsZero() {
			return j.LastFinished.Add(-time.Duration(j.Took) * time.Second), nil
		}
	}
	return time.Time{}, nil // not run yet: Restore says so
}

// asked is what a restore test asked for: the files, and when the backup
// they should be in began. Duplicati says Completed for a restore that left
// some out, and one file of twelve read as a pass.
type asked struct {
	files  []string
	backup time.Time
}

// lacking is the files asked for that did not come back and should have, and
// newer those let off. One
// that may have come here since the backup (a weekly job's, or a file moved
// in, which keeps its own time: its folder's says so) is let off, but not
// when most are gone: a folder changes for many reasons.
func (a asked) lacking(restored, original, prefix string) (lacking, newer []string) {
	var gone, should []string
	older := 0
	for _, f := range a.files {
		since := changedAfter(original, f, a.backup)
		if !since.file {
			older++
		}
		rel := strings.TrimPrefix(f, filepath.ToSlash(prefix)+"/")
		if isFile(filepath.Join(restored, filepath.FromSlash(rel))) || isFile(filepath.Join(restored, filepath.FromSlash(f))) {
			continue
		}
		if !since.file {
			gone = append(gone, f)
		}
		if since.file || since.folder {
			newer = append(newer, f)
		} else {
			should = append(should, f)
		}
	}
	if 2*len(gone) > older {
		return gone, nil
	}
	return should, newer
}

// changes is what changed of a file since a moment: itself (or it can't be
// read), or a folder it is in.
type changes struct{ file, folder bool }

func changedAfter(root, rel string, when time.Time) changes {
	after := func(p string) bool {
		fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(p)))
		return err != nil || fi.ModTime().After(when)
	}
	c := changes{file: after(rel)}
	// One this account can't read, Duplicati, which runs as it, can't either.
	if f, err := os.Open(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		c.file = true
	} else {
		_ = f.Close()
	}
	for d := path.Dir(rel); !c.folder; d = path.Dir(d) {
		c.folder = after(d)
		if d == "." {
			break
		}
	}
	return c
}

// ClearRestore removes an earlier restore. A folder Kopia restored by
// itself (from its page, or the run's folder restore) comes back
// read-only, which its owner cannot empty until it is writable again.
func ClearRestore(dir string) error {
	// Inside the folder only, so a link in it cannot point the chmod
	// elsewhere.
	if root, err := os.OpenRoot(dir); err == nil {
		_ = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = root.Chmod(p, 0o755)
			}
			return nil
		})
		_ = root.Close()
	}
	return os.RemoveAll(dir)
}

// checkRestore compares a restored folder with the original, reports, and
// records the test, timed from started when the engine's restore was part
// of it (zero for a restore made by hand); run names the job and engine,
// and want is what was asked for, where the engine may leave some out.
func (h *Cmd) checkRestore(restored, original string, sample int, started time.Time, run backup.RestoreRun, want asked) error {
	run.When = started
	if started.IsZero() {
		run.When = time.Now()
	}
	r, err := backup.VerifyRestore(restored, original, sample)
	if err != nil {
		run.Summary = err.Error()
		h.recordRestore(run)
		return err
	}
	u := h.UI
	u.Title("Restore test")
	u.Info("%d file(s) restored; checked %d", r.Restored, r.Checked)
	for _, f := range r.Different {
		u.Fail("different: %s", f)
	}
	if r.Prefix != "" {
		u.Info("the restore lines up with %s", filepath.Join(original, r.Prefix))
	}
	for _, f := range r.Changed {
		u.Info("changed since the backup (expected for live files): %s", f)
	}
	for _, f := range r.Missing {
		u.Warn("not at the original path: %s", f)
	}
	run.Summary = r.Summary()
	if !started.IsZero() {
		run.Seconds = secondsSince(started)
	}
	if len(r.Different) > 0 || r.Matched == 0 {
		h.recordRestore(run)
		return fmt.Errorf("%s", r.Summary())
	}
	lacking, newer := want.lacking(restored, original, r.Prefix)
	if len(lacking) > 0 {
		for _, f := range lacking {
			u.Fail("not in the restore: %s", f)
		}
		run.Summary = fmt.Sprintf("only %d of %d files came back, %s", r.Restored, len(want.files), r.Summary())
		h.recordRestore(run)
		return errors.New(run.Summary)
	}
	for _, f := range newer {
		u.Info("not in the restore, and changed since the backup: %s", f)
	}
	if len(newer) > 0 { // let off, but said: a pass never hides them
		run.Summary += fmt.Sprintf(", %d newer than the backup not restored", len(newer))
	}
	run.Passed = true
	if run.Seconds > 0 {
		u.OK("%s, in %s", run.Summary, took(time.Duration(run.Seconds)*time.Second))
	} else {
		u.OK("%s", run.Summary)
	}
	h.recordRestore(run)
	return nil
}

// recordRestore adds a restore test to the log the Backups screen, the
// reminder, and the weekly summary read.
func (h *Cmd) recordRestore(run backup.RestoreRun) {
	l := backup.LoadRestoreLog(h.RestoreLogPath())
	l.Record(run)
	if err := l.Save(h.RestoreLogPath()); err != nil {
		h.UI.Warn("could not record the test: %v", err)
	}
}

func secondsSince(t time.Time) int { return max(1, int(time.Since(t).Seconds())) }

// took is a duration for people: "45 seconds", "3 minutes".
func took(d time.Duration) string {
	if d < 2*time.Minute {
		return fmt.Sprintf("%d seconds", int(d.Seconds()))
	}
	return fmt.Sprintf("%d minutes", int(d.Round(time.Minute).Minutes()))
}

func (h *Cmd) RestoreLogPath() string { return filepath.Join(h.LogsDir(), "restore-test.json") }

// remindRestoreTest sends the monthly restore-test reminder when one is due.
func (h *Cmd) remindRestoreTest(ctx context.Context) {
	l := backup.LoadRestoreLog(h.RestoreLogPath())
	if !l.ReminderDue(time.Now()) {
		return
	}
	last := "never"
	if !l.LastTest.IsZero() {
		last = l.LastTest.Format("2 January")
	}
	h.UI.Info("the monthly restore test is due (last: %s); sending a reminder", last)
	h.Alert(ctx, "duplicati-alerts", notify.Message{
		Title: "Homelab: time for the monthly restore test",
		Body:  "Last test: " + last + ". In the app: Backups › Test a restore. Or run: homelab restore-test --auto",
		Tags:  []string{"floppy_disk"},
	})
	l.LastReminder = time.Now()
	_ = l.Save(h.RestoreLogPath())
}

// RemindKopiaRestoreTest is the same for Kopia, once it is set up (its
// settings hold the repository it connected to).
func (h *Cmd) RemindKopiaRestoreTest(ctx context.Context) {
	if _, err := os.Stat(appdata.Path(h.Root, "kopia", "config", "repository.config")); err != nil {
		return
	}
	l := backup.LoadRestoreLog(h.RestoreLogPath())
	if !l.KopiaReminderDue(time.Now()) {
		return
	}
	last := "never"
	if !l.LastKopiaTest.IsZero() {
		last = l.LastKopiaTest.Format("2 January")
	}
	h.UI.Info("Kopia's monthly restore test is due (last: %s); sending a reminder", last)
	h.Alert(ctx, "duplicati-alerts", notify.Message{
		Title: "Homelab: time for Kopia's monthly restore test",
		Body:  "Last test: " + last + ". Run: homelab restore-test --auto --engine kopia",
		Tags:  []string{"floppy_disk"},
	})
	l.LastKopiaReminder = time.Now()
	_ = l.Save(h.RestoreLogPath())
}

// kopiaRestoreTest is autoRestoreTest for Kopia, the second engine: the
// same kind of sample from data/appdata, each file found in Kopia's newest
// snapshot of it and restored into recovery-staging/restore-test, then
// checked against the live files and recorded as Kopia's.
func (h *Cmd) kopiaRestoreTest(ctx context.Context) error {
	env := h.EnvMap()
	port := env["KOPIA_PORT"]
	if port == "" {
		port = "51515"
	}
	c := kopia.New("http://127.0.0.1:"+port, env["KOPIA_SERVER_PASSWORD"])
	started := time.Now()
	run := backup.RestoreRun{When: started, Engine: "kopia", Job: "Kopia"}
	failed := func(err error) error {
		run.Seconds, run.Summary = secondsSince(started), "Kopia's restore failed: "+err.Error()
		h.recordRestore(run)
		return err
	}
	h.UI.Step(1, 3, "Picking files to test")
	original := appdata.Dir(h.Root)
	files, err := backup.SampleFiles(original, 12, time.Now(), rand.New(rand.NewSource(time.Now().UnixNano())), "duplicati", "kopia") // #nosec G404 -- picks which backed-up files to test, nothing secret
	if err != nil {
		return err
	}
	if len(files) < 2 {
		h.UI.Warn("Not ready yet: %v. Nothing failed; the test runs once there are settled files.", notReady{"data/appdata"})
		return nil
	}
	snap, err := c.Latest(ctx, "/source/appdata")
	if err != nil {
		return failed(err)
	}
	staging := h.StagingDir("restore-test")
	if err := ClearRestore(staging); err != nil {
		return err
	}
	h.UI.Step(2, 3, "Kopia restores %d files", len(files))
	h.UI.Info("restoring %d file(s) from Kopia's snapshot of %s into %s", len(files), snap.StartTime.Local().Format("2 January 15:04"), h.Rel(staging))
	for _, f := range files {
		obj, err := c.Find(ctx, snap.RootID, f)
		if err != nil {
			return failed(err)
		}
		// Kopia writes the file; the folders it goes in are made here, and
		// are Kopia's account's when this runs as root.
		dir := filepath.Dir(filepath.Join(staging, filepath.FromSlash(f)))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if os.Geteuid() == 0 {
			uid, _ := strconv.Atoi(env["PUID"])
			gid, _ := strconv.Atoi(env["PGID"])
			for d := dir; strings.HasPrefix(d, staging); d = filepath.Dir(d) {
				_ = os.Lchown(d, uid, gid)
			}
		}
		if err := c.Restore(ctx, obj, "/staging/restore-test/"+f, 5*time.Minute); err != nil {
			return failed(err)
		}
	}
	h.UI.Step(3, 3, "Comparing them with the originals")
	if err := h.checkRestore(staging, original, 0, started, run, asked{}); err != nil {
		h.UI.Info("the restored files stay in %s for a look", h.Rel(staging))
		return err
	}
	return ClearRestore(staging)
}
