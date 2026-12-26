package backupcmd

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// DuplicatiCmd is homelab duplicati setup|jobs|run.
func (h *Cmd) DuplicatiCmd(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: homelab duplicati destination [folder] | setup [--apply] [--no-run] | jobs | run <job>")
	}
	switch args[0] {
	case "destination":
		return h.duplicatiDestination(args[1:])
	case "setup":
		return h.DuplicatiSetup(ctx, args[1:])
	case "run":
		return h.duplicatiRun(ctx, strings.Join(args[1:], " "))
	case "jobs":
		c, err := h.DuplicatiLogin(ctx)
		if err != nil {
			return err
		}
		jobs, err := c.Jobs(ctx, time.Now())
		if err != nil {
			return err
		}
		if h.UI.JSON {
			cli.Emit(h.UI, "jobs", jobs)
			return nil
		}
		rows := make([][]string, 0, len(jobs))
		for _, j := range jobs {
			last := "never"
			if !j.LastFinished.IsZero() {
				last = cli.Ago(j.LastFinished)
			}
			next := "-"
			if !j.NextRun.IsZero() {
				next = cli.Until(j.NextRun)
			}
			rows = append(rows, []string{j.Name, j.State, last, next, j.Size, j.ErrorMessage})
		}
		h.UI.Table([]string{"JOB", "STATE", "LAST RUN", "NEXT RUN", "SIZE", "ERROR"}, rows)
		return nil
	}
	return fmt.Errorf("unknown duplicati command %q (destination, setup, jobs, or run)", args[0])
}

// runWait is how long a run is waited for: a first copy of many photos takes hours, and goes on without this.
var runWait = 3 * time.Hour

// duplicatiRun runs a backup job now, or several one after another (homelab duplicati run "Homelab Photos, Homelab
// Databases"): Home's Back up now, beside those that failed. One that fails keeps no other from running, and the first
// that did is the error. All of them wait here, not on the page that asked: it may be closed.
func (h *Cmd) duplicatiRun(ctx context.Context, name string) error {
	c, err := h.DuplicatiLogin(ctx)
	if err != nil {
		return err
	}
	if c, err = h.unstick(ctx, c); err != nil {
		return err
	}
	jobs, err := c.Jobs(ctx, time.Now())
	if err != nil {
		return err
	}
	checks := duplicati.LoadChecks(duplicati.CheckPath(h.Root))
	jobs = duplicati.WithChecks(jobs, checks)
	find := func(name string) int {
		return slices.IndexFunc(jobs, func(j duplicati.Job) bool { return strings.EqualFold(j.Name, strings.TrimSpace(name)) })
	}
	names := []string{name}
	if find(name) < 0 {
		names = strings.Split(name, ",")
	}
	var chosen []duplicati.Job
	for _, n := range names {
		i := find(n)
		if i < 0 {
			return fmt.Errorf("Duplicati has no backup job called %q (homelab duplicati jobs lists them)", strings.TrimSpace(n))
		}
		chosen = append(chosen, jobs[i])
	}
	nameOf := func(id string) string {
		i := slices.IndexFunc(jobs, func(j duplicati.Job) bool { return j.ID == id })
		if i < 0 {
			return "another backup"
		}
		return jobs[i].Name
	}
	var first error
	// The wait is for all of them: past it, the rest are still handed to Duplicati, which goes on by itself.
	until := time.Now().Add(runWait)
	h.onlyAdds(ctx, c)
	again := false // Duplicati was started again for its folder: once a run
	for _, j := range chosen {
		if !h.folderAnswers(ctx, j) {
			// It sees the folder as it was when it started: a cloud drive's app that opened again since leaves it with one
			// that no longer answers. Never while it runs another backup.
			if !again && c.Still(ctx) == "" {
				again = true
				h.UI.Info("starting Duplicati again: the backup folder doesn't answer")
				if c, err = h.recreateDuplicati(ctx); err != nil {
					return err
				}
			}
			if !h.folderAnswers(ctx, j) {
				return errors.New(strings.ReplaceAll(errFolder, "the backup folder's app", cmp.Or(h.cloudApp(), "the backup folder's app")))
			}
		}
		err := h.duplicatiRunJob(ctx, c, j, checks, nameOf, max(time.Until(until), time.Second))
		if errors.Is(err, duplicati.ErrStuck) {
			// The others would only wait behind it.
			_ = os.WriteFile(h.stuckPath(), []byte(sum(c.Still(ctx))), 0o600)
			err = errors.New(strings.ReplaceAll(err.Error(), "the backup folder's app", cmp.Or(h.cloudApp(), "the backup folder's app")))
			return err
		}
		if err != nil && first == nil {
			first = err
		} else if err != nil {
			h.UI.Warn("%v", err)
		}
	}
	return first
}

// duplicatiRunJob runs one job. A backup whose files failed their check has them checked again after it: that is what the
// failure was.
func (h *Cmd) duplicatiRunJob(ctx context.Context, c *duplicati.Client, j duplicati.Job, checks duplicati.Checks, nameOf func(string) string, wait time.Duration) error {
	h.UI.Info("%s: backing up…", j.Name)
	far := func(words string) { h.UI.Info("%s: %s", j.Name, words) }
	failed, ended, err := c.RunNow(ctx, j.ID, wait, nameOf, far)
	// One more try for a file it found it couldn't read, once that file is here.
	if unread := duplicati.Unread(failed); err == nil && len(unread) > 0 && h.fetchIndex(ctx, j.Name, unread) > 0 {
		h.UI.Info("%s: backing up again…", j.Name)
		failed, ended, err = c.RunNow(ctx, j.ID, wait, nameOf, far)
	}
	switch {
	case err != nil:
		return err
	case failed != "":
		// In the words Backups and Home use, not Duplicati's own.
		j.Why, _ = duplicati.Why(failed)
		return fmt.Errorf("%s: %s", j.Name, j.Why)
	case !ended:
		h.UI.Info("%s is still being backed up: Duplicati goes on by itself", j.Name)
		return nil
	}
	if j.CheckProblem != "" {
		problem, away := "", h.keptOnline(j.Name)
		if !away {
			h.UI.Info("%s: checking its files…", j.Name)
			if problem, err = c.Verify(ctx, j.ID, verifyWait); err != nil {
				return err
			}
		} else if len(duplicati.Unread(j.CheckProblem)) == 0 {
			h.UI.OK("%s backed up", j.Name) // what the check found still stands
			return nil
		}
		problem = duplicati.ShortProblem(problem)
		k := duplicati.Check{When: time.Now(), Problem: problem}
		if problem == "" {
			k.Cleared = checks.Jobs[j.Name].Problem
		}
		checks.Jobs[j.Name] = k
		if err := checks.Save(duplicati.CheckPath(h.Root)); err != nil {
			return err
		}
		if problem != "" {
			return fmt.Errorf("%s was backed up, but its files failed their check again: %s", j.Name, problem)
		}
	}
	h.UI.OK("%s backed up", j.Name)
	return nil
}

// errFolder is a backup folder that doesn't answer Duplicati, seen before a backup would wait half an hour on it.
const errFolder = "Docker can't use the backup folder. Open the backup folder's app on the Mac and let it finish syncing, then try again"

// keptOnline reports whether the cloud drive keeps any of a job's backup online only. Duplicati's own check opens a
// sample of it, so there it fails on a sound backup; the restore test, which fetches the files first, checks it instead.
func (h *Cmd) keptOnline(job string) bool {
	i := slices.IndexFunc(duplicati.HomelabJobs, func(k duplicati.HomelabJob) bool { return strings.EqualFold(k.Name, job) })
	dest := h.EnvMap()["BACKUP_DESTINATION"]
	return i >= 0 && dest != "" && OnlineOnly(filepath.Join(h.hostPath(dest), duplicati.HomelabJobs[i].Folder)) > 0
}

// folderWait is how long Duplicati's own look at the backup folder may take.
var folderWait = 40 * time.Second

// folderLook lists a job's folder from inside Duplicati, and writes there.
const folderLook = `cd "/destination/$1" && ls >/dev/null && : > .homelab-look && rm .homelab-look && echo answers || echo "no answer"`

// folderAnswers reports whether Duplicati can list and write a job's backup folder, in under a minute: one that doesn't
// answer keeps a backup at "Checking" until it is given up on. What can't be asked (no such container) is left to the
// backup to say.
func (h *Cmd) folderAnswers(ctx context.Context, j duplicati.Job) bool {
	i := slices.IndexFunc(duplicati.HomelabJobs, func(k duplicati.HomelabJob) bool { return k.Name == j.Name })
	if i < 0 {
		return true
	}
	folder := duplicati.HomelabJobs[i].Folder
	if _, err := os.Stat(filepath.Join(h.hostPath(h.EnvMap()["BACKUP_DESTINATION"]), folder)); err != nil {
		return true // nothing backed up there yet
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return true
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return true
	}
	ctr, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), "duplicati")
	if !ok {
		return true
	}
	h.UI.Info("%s: checking the folder", j.Name)
	look, stop := context.WithTimeout(ctx, folderWait)
	defer stop()
	out, _ := client.Exec(look, ctr.Name, "sh", "-c", folderLook, "sh", folder)
	return look.Err() == nil && !strings.Contains(string(out), "no answer")
}

// onlyAdds has Duplicati only add and delete files in a cloud drive's folder, never open an old one: the drive's app
// keeps those online only, and from inside Docker they can't be opened (duplicati.CloudOptions). It is every job's, so
// the ones that run by themselves too. Best effort, said when it can't.
func (h *Cmd) onlyAdds(ctx context.Context, c *duplicati.Client) {
	if h.cloudApp() == "" {
		return
	}
	if err := c.SetOptions(ctx, duplicati.CloudOptions); err != nil {
		h.UI.Warn("Duplicati still opens old backup files, which the cloud drive may keep online only: %v", err)
	}
}

// stuckPath notes, by its sum, what Duplicati was stuck on when a run gave
// up waiting for it.
func (h *Cmd) stuckPath() string { return filepath.Join(h.Root, "data", "backup-stuck") }

func sum(s string) string {
	if s == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))
}

// unstick starts Duplicati again when it still stands exactly where the last
// run gave up on it: nothing has moved since, its own Stop does nothing then,
// and every backup waits behind it. Any other Duplicati is left alone.
func (h *Cmd) unstick(ctx context.Context, c *duplicati.Client) (*duplicati.Client, error) {
	was, err := os.ReadFile(h.stuckPath())
	if err != nil {
		return c, nil
	}
	_ = os.Remove(h.stuckPath())
	if now := sum(c.Still(ctx)); now == "" || now != string(was) {
		return c, nil
	}
	h.UI.Info("starting Duplicati again: its last backup never moved on")
	return h.recreateDuplicati(ctx)
}

// cloudApp is the app that keeps the backup folder in sync, "" when it isn't known.
func (h *Cmd) cloudApp() string {
	home, _ := os.UserHomeDir()
	return backup.CloudApp(h.Host.OS, home, h.EnvMap()["BACKUP_DESTINATION"])
}

// fetchEach is how long the cloud drive is given for one list or index, a
// few MB at most: past it the drive isn't answering, and the backup goes on.
const fetchEach = time.Minute

// fetchWait is how long the cloud drive is given to hand its files over before the backup goes on without.
var fetchWait = 15 * time.Minute

// fetchIndex brings back the files of a job's backup that the cloud drive keeps online only, which Duplicati can't read
// from inside Docker (ISSUE-0003), and says how many: its lists and indexes, which each run reads, and the ones named.
// Not the backup's volumes: all of them would fill the disk. It only reads, and what goes wrong is said by the backup
// itself, which runs either way.
func (h *Cmd) fetchIndex(ctx context.Context, job string, named []string) int {
	i := slices.IndexFunc(duplicati.HomelabJobs, func(j duplicati.HomelabJob) bool { return j.Name == job })
	file, err := envfile.Load(filepath.Join(h.Root, ".env"))
	if i < 0 || err != nil {
		return 0
	}
	dest := file.Map()["BACKUP_DESTINATION"]
	if dest == "" {
		return 0
	}
	ctx, stop := context.WithTimeout(ctx, fetchWait)
	defer stop()
	said := ""
	n, err := backup.Hydrate(ctx, filepath.Join(h.hostPath(dest), duplicati.HomelabJobs[i].Folder), func(f fs.FileInfo) bool {
		return (strings.Contains(f.Name(), ".dindex.") || strings.Contains(f.Name(), ".dlist.") || slices.Contains(named, f.Name())) && DatalessFile(f)
	}, fetchEach, func(done, of int) {
		// In fives, as the backup itself.
		if words := fmt.Sprintf("fetching %d%%", 100*done/of/5*5); words != said {
			said = words
			h.UI.Info("%s: %s", job, words)
		}
	})
	if err != nil {
		h.UI.Warn("%s: not everything came from the cloud drive: %v", job, err)
	}
	if n > 0 {
		h.UI.OK("%s: %d file(s) fetched from the cloud drive", job, n)
	}
	return n
}

// duplicatiDestination sets BACKUP_DESTINATION: the folder given, or a
// "Homelab Backups" folder in the Proton Drive this Mac keeps in sync.
func (h *Cmd) duplicatiDestination(args []string) error {
	fs := cli.NewFlags("duplicati destination")
	apply := cli.ApplyFlag(fs)
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	var dest string
	switch {
	case len(pos) == 1:
		dest = h.hostPath(pos[0])
	case len(pos) > 1:
		return fmt.Errorf("usage: homelab duplicati destination [folder]")
	default:
		home, _ := os.UserHomeDir()
		drives := backup.ProtonDrive(home)
		switch len(drives) {
		case 0:
			if h.Host.OS != "darwin" {
				return fmt.Errorf("no Proton Drive folder here: name the folder backups go to, homelab duplicati destination <folder> (a backup drive, or a folder a cloud drive syncs)")
			}
			return fmt.Errorf("no Proton Drive folder on this Mac (~/Library/CloudStorage/ProtonDrive-…): install Proton Drive and sign in, or name a folder")
		case 1:
			dest = filepath.Join(drives[0], backup.FolderName)
		default:
			return fmt.Errorf("more than one Proton Drive folder; name the one to use:\n  %s", strings.Join(drives, "\n  "))
		}
	}
	u := h.UI
	u.Title("Backup destination")
	u.Info("BACKUP_DESTINATION → %s", dest)
	if _, err := os.Stat(dest); err != nil {
		u.Info("the folder is made now")
	}
	u.Info("then Create the backup jobs (homelab duplicati setup) mounts it in Duplicati")
	if err := h.GoAhead(*apply, "\nUse this folder?"); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	h.giveToPUID(dest)
	f, err := envfile.Load(h.EnvFile)
	if err != nil {
		return err
	}
	f.Set("BACKUP_DESTINATION", dest)
	if err := f.Save(); err != nil {
		return err
	}
	u.OK("BACKUP_DESTINATION is %s", dest)
	return nil
}

// DuplicatiSetup creates the backup jobs docs/Automation.md lists, with
// generated passphrases kept in .env, alerts to ntfy, and a first run of
// the small ones.
func (h *Cmd) DuplicatiSetup(ctx context.Context, args []string) error {
	fs := cli.NewFlags("duplicati setup")
	apply := cli.ApplyFlag(fs)
	noRun := fs.Bool("no-run", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	d := &duplicatiRun{h: h, u: h.UI, apply: *apply, noRun: *noRun}
	if err := d.find(ctx); err != nil {
		return err
	}
	if d.review() == 0 {
		d.u.OK("nothing to create")
		if d.apply {
			h.ensureGuards(ctx, d.c, d.existing)
		}
		return h.DuplicatiAlerts(ctx, d.c, d.env, true)
	}
	d.explain()
	if err := h.GoAhead(d.apply, "\nCreate the jobs?"); err != nil {
		return err
	}
	for _, step := range []func(context.Context) error{d.savePassphrases, d.makeFolders, d.mountDestination, d.createJobs} {
		if err := step(ctx); err != nil {
			return err
		}
	}
	d.keepOutside()
	return nil
}

// duplicatiRun is one duplicati setup: what was asked, the backup folder,
// Duplicati and its jobs, and the plan.
type duplicatiRun struct {
	h            *Cmd
	u            *ui.UI
	apply, noRun bool

	env      map[string]string
	dest     string // BACKUP_DESTINATION on this machine
	c        *duplicati.Client
	existing []duplicati.Job
	plan     []duplicati.Planned
	newKeys  []string // the passphrases still to generate
}

// find checks the backup folder, signs in to Duplicati, and plans the jobs.
func (d *duplicatiRun) find(ctx context.Context) error {
	h := d.h
	d.env = h.EnvMap()
	d.dest = h.hostPath(d.env["BACKUP_DESTINATION"])
	if d.env["BACKUP_DESTINATION"] == "" || d.env["BACKUP_DESTINATION"] == "./backups" {
		return fmt.Errorf("put the Proton Drive folder in BACKUP_DESTINATION first (Setup › Backups leave this machine), then run homelab up")
	}
	if st, err := os.Stat(d.dest); err != nil || !st.IsDir() {
		return fmt.Errorf("BACKUP_DESTINATION %s does not exist (is Proton Drive running?)", d.dest)
	}
	c, err := h.DuplicatiLogin(ctx)
	if err != nil {
		return err
	}
	d.c = c
	if d.existing, err = c.Jobs(ctx, time.Now()); err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	// The synced Files' folder as Compose resolves it: a relative SYNC_ROOT
	// is the homelab folder's.
	d.env["SYNC_ROOT"] = h.hostPath(cmp.Or(d.env["SYNC_ROOT"], "./data/sync"))
	d.plan = duplicati.Plan(d.env, home, d.existing, time.Now())
	return nil
}

// review says what each job of the plan does, and how many it creates.
func (d *duplicatiRun) review() (creating int) {
	d.u.Title("Duplicati backup jobs")
	for _, p := range d.plan {
		switch p.Action {
		case "exists":
			d.u.OK("%s: already in Duplicati, left as it is", p.Job.Name)
		case "skip":
			d.u.Info("%s: not now, %s", p.Job.Name, p.Reason)
		default:
			creating++
			run := "runs once now"
			switch {
			case duplicati.HasBackup(filepath.Join(d.dest, p.Job.Folder)):
				run = "its folder already holds a backup: the job's database is rebuilt from it (repair), with the passphrase in .env"
			case p.Job.Large || d.noRun:
				run = "first run " + p.First.Format("Mon 2 Jan 15:04")
			}
			d.u.Printf("  %s %s: %s → %s, %s; %s\n", d.u.Green("+"), p.Job.Name, strings.Join(p.Job.Sources, ", "),
				filepath.Join(d.dest, p.Job.Folder), p.Job.When(), run)
		}
	}
	return creating
}

// explain says how the jobs are encrypted, kept, and alert.
func (d *duplicatiRun) explain() {
	d.newKeys = []string{}
	for _, k := range []string{duplicati.SecretsPassphraseKey, duplicati.PassphraseKey} {
		if v := d.env[k]; v == "" || envfile.Placeholder.MatchString(v) {
			d.newKeys = append(d.newKeys, k)
		}
	}
	d.u.Info("encrypted with AES; smart retention (a version a day for a week, a week for a month, a month for a year)")
	if len(d.newKeys) > 0 {
		d.u.Info("generate the passphrases into .env: %s", strings.Join(d.newKeys, ", "))
	} else {
		d.u.Info("passphrases from .env: %s for Homelab Secrets, %s for the rest", duplicati.SecretsPassphraseKey, duplicati.PassphraseKey)
	}
	if d.env["NTFY_PUBLISH_AUTH"] != "" {
		d.u.Info("every job reports warnings and errors to the duplicati-alerts topic")
	} else {
		d.u.Info("alerts come with Set up the alert token (homelab notify setup), which adds them to every job")
	}
}

// savePassphrases generates the passphrases .env lacks.
func (d *duplicatiRun) savePassphrases(ctx context.Context) error {
	if len(d.newKeys) > 0 {
		f, err := envfile.Load(d.h.EnvFile)
		if err != nil {
			return err
		}
		for _, k := range d.newKeys {
			v, err := envfile.NewSecret(k)
			if err != nil {
				return err
			}
			f.Set(k, v)
			d.env[k] = v
		}
		if err := f.Save(); err != nil {
			return err
		}
		d.u.OK("passphrases saved in .env (%s)", strings.Join(d.newKeys, ", "))
	}
	return nil
}

// makeFolders makes the folders the jobs read and write, and the large
// jobs' guards.
func (d *duplicatiRun) makeFolders(ctx context.Context) error {
	// The folders the jobs read and write, so a first run finds them, and
	// the large jobs' guards, which each runs before it backs up.
	for _, dir := range []string{"databases", "volumes", "secrets"} {
		if err := os.MkdirAll(d.h.StagingDir(dir), 0o755); err != nil {
			return err
		}
	}
	if err := duplicati.WriteGuards(d.h.StagingDir()); err != nil {
		return fmt.Errorf("writing the large jobs' guards: %w", err)
	}
	d.h.ensureGuards(ctx, d.c, d.existing)
	for _, p := range d.plan {
		if p.Action == "create" {
			if err := os.MkdirAll(filepath.Join(d.dest, p.Job.Folder), 0o755); err != nil {
				return err
			}
			d.h.giveToPUID(filepath.Join(d.dest, p.Job.Folder))
		}
	}
	return nil
}

// mountDestination makes sure Duplicati sees the backup folder.
func (d *duplicatiRun) mountDestination(ctx context.Context) error {
	// Duplicati must see the same folder at /destination. After a change to
	// BACKUP_DESTINATION it still has the old one until it is recreated.
	if ok, err := d.h.duplicatiSees(ctx, d.c, d.plan); err != nil {
		return err
	} else if !ok {
		d.u.Info("Duplicati still has the old backup folder; recreating it so it mounts %s", d.dest)
		c, err := d.h.recreateDuplicati(ctx)
		if err != nil {
			return fmt.Errorf("Duplicati does not see %s at /destination, and recreating it failed (%v): run homelab up, then this again", d.dest, err)
		}
		d.c = c
		if ok, err := d.h.duplicatiSees(ctx, d.c, d.plan); err != nil || !ok {
			return fmt.Errorf("Duplicati does not see %s at /destination even after recreating it: check that compose.yaml mounts BACKUP_DESTINATION", d.dest)
		}
		d.u.OK("Duplicati sees the backup folder")
	}
	return nil
}

// createJobs creates each job, then rebuilds its database from a backup
// already there, or starts a small one's first run.
func (d *duplicatiRun) createJobs(ctx context.Context) error {
	var started, repairing []string
	for _, p := range d.plan {
		if p.Action != "create" {
			continue
		}
		hasBackup := duplicati.HasBackup(filepath.Join(d.dest, p.Job.Folder))
		key := duplicati.PassphraseKey
		if p.Job.Secrets {
			key = duplicati.SecretsPassphraseKey
		}
		id, err := d.c.Create(ctx, duplicati.NewJob{
			Name: p.Job.Name, Description: "Made by homelab duplicati setup (docs/Automation.md)",
			Sources: p.Job.Sources, Exclude: p.Job.Exclude, Target: "file:///destination/" + p.Job.Folder,
			Passphrase: d.env[key], Every: p.Job.Every, First: p.First, Guard: duplicati.GuardPath(p.Job),
		})
		if err != nil {
			return fmt.Errorf("creating %s: %w", p.Job.Name, err)
		}
		d.u.OK("%s created (%s)", p.Job.Name, p.Job.When())
		if hasBackup {
			// A new machine: rebuild the job's database from the backup
			// before its next run, or Duplicati refuses to back up there.
			if err := d.c.Repair(ctx, id); err != nil {
				d.u.Warn("%s: could not start rebuilding its database: %v (Duplicati › the job › Database › Repair)", p.Job.Name, err)
			} else {
				repairing = append(repairing, p.Job.Name)
			}
		} else if !p.Job.Large && !d.noRun {
			if err := d.c.Run(ctx, id); err != nil {
				d.u.Warn("%s: could not start its first run: %v", p.Job.Name, err)
			} else {
				started = append(started, p.Job.Name)
			}
		}
	}
	if err := d.h.DuplicatiAlerts(ctx, d.c, d.env, false); err != nil {
		d.u.Warn("alerts: %v", err)
	}
	if len(repairing) > 0 {
		d.u.OK("rebuilding the databases of the jobs whose backup was already there: %s", strings.Join(repairing, ", "))
	}
	if len(started) > 0 {
		d.u.OK("first runs queued, one after another: %s (Backups › Off-site jobs shows them finish)", strings.Join(started, ", "))
	}
	return nil
}

// keepOutside says to keep the Secrets passphrase off this machine.
func (d *duplicatiRun) keepOutside() {
	d.u.Printf("\n  %s\n  %s\n", d.u.Bold("Keep "+duplicati.SecretsPassphraseKey+" outside this machine."),
		d.u.Dim("Open .env ("+EditEnv(d.h.Host.OS)+"), copy it into Vaultwarden, and write it on the recovery kit. It opens the Secrets backup, which holds .env with every other passphrase; without it nothing can be restored."))
}

// EditEnv is how to open .env on each system.
func EditEnv(goos string) string {
	switch goos {
	case "darwin":
		return "open -e .env"
	case "windows":
		return "notepad .env"
	}
	return "in a text editor, or nano .env"
}

// duplicatiSees says whether Duplicati sees each new job's folder in
// /destination.
func (h *Cmd) duplicatiSees(ctx context.Context, c *duplicati.Client, plan []duplicati.Planned) (bool, error) {
	seen, err := c.List(ctx, "/destination")
	if err != nil {
		return false, fmt.Errorf("asking Duplicati what is in /destination: %w", err)
	}
	for _, p := range plan {
		if p.Action == "create" && !slices.Contains(seen, p.Job.Folder) {
			return false, nil
		}
	}
	return true, nil
}

// recreateDuplicati recreates the Duplicati container from compose.yaml
// (picking up a new BACKUP_DESTINATION) and signs in again once it answers.
func (h *Cmd) recreateDuplicati(ctx context.Context) (*duplicati.Client, error) {
	a, ok := h.Catalog.Get("duplicati")
	if !ok {
		return nil, fmt.Errorf("duplicati is not in the catalog")
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "up", "--detach", "--force-recreate", a.ID); err != nil {
		return nil, err
	}
	var last error
	for deadline := time.Now().Add(duplicatiStartWait); time.Now().Before(deadline); time.Sleep(2 * time.Second) {
		c, err := h.DuplicatiLogin(ctx)
		if err == nil {
			return c, nil
		}
		last = err
	}
	return nil, fmt.Errorf("it did not answer within %s: %v", duplicatiStartWait, last)
}

// giveToPUID hands folders this made to the account the apps run as
// (PUID, PGID) when this runs as root, so Duplicati, running as that
// account, can write in them. As anyone else they are already theirs.
func (h *Cmd) giveToPUID(dirs ...string) {
	if os.Geteuid() != 0 {
		return
	}
	env := h.EnvMap()
	uid, err1 := strconv.Atoi(env["PUID"])
	gid, err2 := strconv.Atoi(env["PGID"])
	if err1 != nil || err2 != nil || uid == 0 {
		return
	}
	for _, d := range dirs {
		_ = os.Lchown(d, uid, gid)
	}
}

// duplicatiStartWait is how long a recreated Duplicati may take to answer.
var duplicatiStartWait = 90 * time.Second

// DuplicatiAlerts points every Duplicati job's warnings and errors at the
// duplicati-alerts topic, as a server-wide option. quiet skips the
// message when the alert token does not exist yet.
func (h *Cmd) DuplicatiAlerts(ctx context.Context, c *duplicati.Client, env map[string]string, quiet bool) error {
	auth := env["NTFY_PUBLISH_AUTH"]
	if auth == "" {
		if !quiet {
			h.UI.Info("alerts: after Set up the alert token, which adds them to every job")
		}
		return nil
	}
	if err := c.SetOptions(ctx, map[string]string{
		"send-http-url":   "http://ntfy:80/duplicati-alerts?auth=" + auth,
		"send-http-level": "Warning,Error,Fatal",
	}); err != nil {
		return err
	}
	h.UI.OK("every Duplicati job reports warnings and errors to duplicati-alerts")
	return nil
}

// hostPath resolves a path from .env on this machine: ~ is the home
// folder, and a relative path is under the homelab folder.
func (h *Cmd) hostPath(p string) string {
	switch {
	case p == "":
		return ""
	case strings.HasPrefix(p, "~/"):
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	case filepath.IsAbs(p):
		return p
	}
	return filepath.Join(h.Root, p)
}

// ensureGuards writes the large jobs' guards and puts each in its job in
// Duplicati, for jobs made before they had one: Duplicati then refuses to
// back up an unplugged drive's empty folder (internal/duplicati/guard.go).
// Best effort, said when it can't: the job runs as before.
func (h *Cmd) ensureGuards(ctx context.Context, c *duplicati.Client, existing []duplicati.Job) {
	h.onlyAdds(ctx, c)
	if err := duplicati.WriteGuards(h.StagingDir()); err != nil {
		h.UI.Warn("the large backup jobs' guards: %v", err)
		return
	}
	for _, e := range existing {
		for _, j := range duplicati.HomelabJobs {
			guard := duplicati.GuardPath(j)
			if guard == "" || !strings.EqualFold(e.Name, j.Name) {
				continue
			}
			changed, err := c.EnsureGuard(ctx, e.ID, guard)
			switch {
			case err != nil:
				h.UI.Warn("%s: its guard against an unplugged drive could not be added: %v", j.Name, err)
			case changed:
				h.UI.OK("%s: won't back up its folder while the folder is empty (an unplugged drive)", j.Name)
			}
		}
	}
}

// AddMissingBackupJobs makes the homelab's backup jobs added since Setup
// made the others (Homelab Files, N76), so a homelab set up before they
// existed gets them too: only once Setup has made jobs, and only those
// duplicati setup makes now (a large one once its folder has files, waiting
// for its schedule). Best effort: the night goes on whatever happens.
func (h *Cmd) AddMissingBackupJobs(ctx context.Context) {
	c, err := h.DuplicatiLogin(ctx)
	if err != nil {
		return
	}
	existing, err := c.Jobs(ctx, time.Now())
	if err != nil {
		return
	}
	setUp := false
	for _, e := range existing {
		for _, j := range duplicati.HomelabJobs {
			setUp = setUp || strings.EqualFold(e.Name, j.Name)
		}
	}
	if !setUp {
		return // Setup › Create the backup jobs makes them all
	}
	// The large jobs made before they had a guard get it (ensureGuards).
	h.ensureGuards(ctx, c, existing)
	env := h.EnvMap()
	env["SYNC_ROOT"] = h.hostPath(cmp.Or(env["SYNC_ROOT"], "./data/sync"))
	home, _ := os.UserHomeDir()
	for _, p := range duplicati.Plan(env, home, existing, time.Now()) {
		if p.Action == "create" {
			if err := h.DuplicatiSetup(ctx, []string{"--apply", "--no-run"}); err != nil {
				h.UI.Warn("adding the new backup jobs: %v", err)
			}
			return
		}
	}
}
