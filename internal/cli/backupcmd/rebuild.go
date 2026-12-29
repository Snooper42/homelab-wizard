package backupcmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	moving "github.com/Snooper42/homelab-wizard/internal/move"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/rebuild"
)

// Rebuild is Disaster Recovery's full rebuild in one command, for a machine
// that lost its homelab: from the backup folder Duplicati wrote to (the
// cloud drive's folder, or the backup drive), it restores the Secrets job
// with DUPLICATI_SECRETS_PASSPHRASE (.env and the household's records),
// then with the passphrase that .env holds the database copies, the apps'
// data, the stacks' data, and your own apps, each with Duplicati's own
// command line in a throwaway container; then it brings the homelab back
// as a move in does (the backup's app versions, the volumes and databases,
// the apps that ran, the jobs) and makes Duplicati's jobs again from their
// backups. The photos, the Jellyfin library, and the books, which live on
// their own drives, are left for a restore of their own.
func (h *Cmd) Rebuild(ctx context.Context, args []string) error {
	fs := cli.NewFlags("rebuild")
	apply := cli.ApplyFlag(fs)
	force := fs.Bool("force", false, "")
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: homelab rebuild <backup folder> [--apply] (the folder BACKUP_DESTINATION named: it holds secrets, appdata, databases, …)")
	}
	folder, err := filepath.Abs(pos[0])
	if err != nil {
		return err
	}
	if !duplicati.HasBackup(filepath.Join(folder, "secrets")) {
		return fmt.Errorf("%s has no Homelab Secrets backup (a secrets folder with Duplicati's files): name the folder the backups went to", folder)
	}
	u := h.UI
	mark := rebuild.Mark(h.Root)
	started, settings, restored := false, false, false
	if data, err := os.ReadFile(mark); err == nil {
		var st rebuild.State
		started = json.Unmarshal(data, &st) == nil && st.From == folder
		settings = started && st.Settings && !*force && isFile(h.EnvFile)
		restored = started && !st.Restored.IsZero()
	}
	// What a rebuild cut short put here is its own, to replace, until an app
	// has started on it.
	if started && !restored && !*force {
		if err := h.stillHalfHere(ctx, "rebuild"); err != nil {
			return err
		}
	}
	if !started && !*force && hasFiles(appdata.Dir(h.Root)) {
		return errors.New("this homelab folder already has apps' data (data/appdata); rebuild into a new one, or add --force to replace it")
	}

	jobs := rebuildJobs(folder)
	u.Title("Rebuild from the backups")
	u.Info("from %s", folder)
	if restored {
		u.Info("the files were restored from it already: carry on")
	} else {
		u.Info("restore .env and the household's records (Homelab Secrets, with %s)", duplicati.SecretsPassphraseKey)
		for _, j := range jobs {
			u.Info("restore %s into %s", j.job.Name, j.into)
		}
	}
	u.Info("start each app on the version that wrote its data, load the volumes and databases, and start the apps that ran")
	u.Info("make Duplicati's jobs again from their backups")
	if err := h.GoAhead(*apply, "\nRebuild?"); err != nil {
		return err
	}

	n, steps := 0, 4
	if !restored {
		steps += 1 + len(jobs)
	}
	step := func(text string) { n++; u.Step(n, steps, "%s", text) }
	if !restored {
		secret := ""
		if !settings {
			if secret, err = h.secretsPassphrase(); err != nil {
				return err
			}
		}
		client, err := h.Docker(ctx)
		if err != nil {
			return err
		}
		image := h.duplicatiImage()
		// From here on the folder holds what this restores: noted first, so
		// one that fails halfway is run again as it was, without --force.
		note := func(st rebuild.State) error {
			st.From = folder
			data, _ := json.Marshal(st)
			return os.WriteFile(mark, data, 0o600)
		}
		if err := os.MkdirAll(filepath.Dir(mark), 0o755); err != nil {
			return err
		}
		step(rebuildWords["secrets"])
		if settings {
			u.OK("your settings are back already, and stay as they are now")
		} else if err := h.restoreSettings(ctx, client, image, folder, secret, note); err != nil {
			return err
		}
		// Before anything is restored into it: made here, the old computer's
		// folder would be filled and the drive it names missed.
		if err := h.stopFor(moving.AppsAway(h.Root, h.EnvMap())); err != nil {
			return err
		}
		pass := h.EnvMap()[duplicati.PassphraseKey]
		if pass == "" {
			return fmt.Errorf("the restored .env has no %s, which the other jobs need", duplicati.PassphraseKey)
		}
		for _, j := range jobs {
			step(rebuildWords[j.job.Folder])
			if err := h.hydrateBackup(ctx, filepath.Join(folder, j.job.Folder)); err != nil {
				return fmt.Errorf("%s: %w", j.job.Name, err)
			}
			warned, err := restoreJob(ctx, client, image, folder, j.job.Folder, j.dir(h), pass, j.apps)
			if err != nil {
				return fmt.Errorf("%s: %w", j.job.Name, err)
			}
			h.sayWarned(j.job.Name, warned)
			if j.job.Folder == "infrastructure" {
				if err := h.takeCustomApps(j.dir(h)); err != nil {
					return err
				}
			}
			u.OK("%s restored", j.job.Name)
		}
		// What Duplicati couldn't read in the apps' folders came with Secrets.
		if n, err := backup.PutAppKeysBack(h.StagingDir("secrets", backup.AppKeysFolder), h.appsFolders()); err != nil {
			return fmt.Errorf("putting the apps' own keys back: %w", err)
		} else if n > 0 {
			u.OK("%d files only the apps may read put back", n)
		}
		// Your own apps came back with the infrastructure.
		if cat, err := catalog.Load(h.Root); err == nil {
			h.Catalog = cat
		}
		if err := note(rebuild.State{Settings: true, Restored: time.Now()}); err != nil {
			return err
		}
	}

	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	if err := h.otherProcessor(ctx, client, append(h.BaselineIDs(), h.backupApps()...), h.EnvMap()); err != nil {
		return err
	}
	pinned, err := h.bringBack(ctx, h.backupApps(), "homelab rebuild "+folder, step)
	if err != nil {
		return err
	}
	step("Turning the nightly backups on again")
	if err := h.DuplicatiSetup(ctx, []string{"--apply", "--no-run"}); err != nil {
		u.Warn("Duplicati's jobs: %v (Setup › Create the backup jobs tries again)", err)
	}
	if err := os.Rename(mark, filepath.Join(h.Root, "data", "homelab-rebuild-done.json")); err != nil {
		u.Warn("%v", err)
	}
	u.OK("rebuilt from %s", folder)
	var more []string
	for _, j := range duplicati.HomelabJobs {
		if j.Large && duplicati.HasBackup(filepath.Join(folder, j.Folder)) && j.Host != nil {
			home, _ := os.UserHomeDir()
			more = append(more, fmt.Sprintf("%s is not restored by this (it is large, and lives on its own drive): if %s is empty, restore it there from Duplicati (Restore › Homelab… › %s).", j.Name, j.Host(h.EnvMap(), home), j.Name))
		}
	}
	h.leftToDo(pinned, more...)
	return nil
}

// restoreSettings brings .env and the household's records back, with this
// machine's own settings put in, and notes how far it got.
func (h *Cmd) restoreSettings(ctx context.Context, client *docker.Client, image, folder, secret string, note func(rebuild.State) error) error {
	if err := note(rebuild.State{}); err != nil {
		return err
	}
	staging := h.StagingDir("secrets")
	if err := h.hydrateBackup(ctx, filepath.Join(folder, "secrets")); err != nil {
		return fmt.Errorf("Homelab Secrets: %w", err)
	}
	warned, err := restoreJob(ctx, client, image, folder, "secrets", staging, secret, false)
	if err != nil {
		return fmt.Errorf("Homelab Secrets: %w", err)
	}
	h.sayWarned("Homelab Secrets", warned)
	if err := h.TakeSecrets(staging); err != nil {
		return err
	}
	h.UI.OK(".env and the household's records restored")
	changes, err := envfile.Rehome(h.EnvFile, domain.HostIdentity())
	if err != nil {
		return fmt.Errorf("the settings for this machine: %w", err)
	}
	for _, c := range changes {
		h.UI.OK("%s %s %s", c.Key, c.Reason, c.Value)
	}
	if err := h.SetEnv("BACKUP_DESTINATION", folder); err != nil {
		return err
	}
	return note(rebuild.State{Settings: true})
}

// rebuildWords are the steps as the app's bar says them, by backup job.
var rebuildWords = map[string]string{
	"secrets":        "Opening your settings",
	"databases":      "Bringing back the databases",
	"appdata":        "Bringing back your apps' data",
	"stack-data":     "Bringing back your apps' other files",
	"infrastructure": "Bringing back your own apps",
}

// stillHalfHere refuses to replace what a rebuild or a move cut short left
// here once apps have started on it: from then on it is a homelab of its
// own, with data newer than the backup's. No app starts before every file is
// back, so an app's container (running or not) says one was started since.
func (h *Cmd) stillHalfHere(ctx context.Context, what string) error {
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	if n := len(detect.Analyze(h.Catalog, containers).Summary()); n > 0 && hasFiles(appdata.Dir(h.Root)) {
		return fmt.Errorf("the last %s stopped halfway, and apps have started here since: add --force to replace their data (data/appdata)", what)
	}
	return nil
}

// rebuildJob is one backup job a rebuild restores, and where to.
type rebuildJob struct {
	job  duplicati.HomelabJob
	into string // as said to the person
	path []string
	apps bool // the apps' own folders, with whatever links they made
}

func (j rebuildJob) dir(h *Cmd) string {
	// The apps' data goes where the restored .env says (APPDATA_ROOT), as the apps will look for it.
	if j.job.Folder == "appdata" {
		return appdata.Dir(h.Root)
	}
	return filepath.Join(append([]string{h.Root}, j.path...)...)
}

// rebuildJobs are the jobs restored after the Secrets job, each into the
// folder it backs up (the Databases job's two sources share
// recovery-staging), those with a backup in folder.
func rebuildJobs(folder string) []rebuildJob {
	where := map[string]rebuildJob{
		"databases":      {into: "recovery-staging (the database copies, the volumes, the apps' versions)", path: []string{"recovery-staging"}},
		"appdata":        {into: "the apps' data folder (APPDATA_ROOT, else data/appdata)", path: []string{"data", "appdata"}, apps: true},
		"stack-data":     {into: "appdata", path: []string{"appdata"}, apps: true},
		"infrastructure": {into: "stacks/custom (your own apps)", path: []string{"recovery-staging", "rebuild", "stacks"}},
	}
	var out []rebuildJob
	for _, j := range duplicati.HomelabJobs {
		w, ok := where[j.Folder]
		if !ok || !duplicati.HasBackup(filepath.Join(folder, j.Folder)) {
			continue
		}
		w.job = j
		out = append(out, w)
	}
	return out
}

// DatalessFile says which files a cloud drive keeps online only
// (backup.Dataless); a test stands in for macOS's flag.
var DatalessFile = backup.Dataless

// hydrateBackup makes a backup job's folder whole on this machine before
// Duplicati reads it from inside Docker: on a new Mac, Proton Drive (or any
// cloud drive) has synced it as placeholders, which a restore from inside
// Docker's Linux machine cannot be relied on to fetch (ISSUE-0003).
func (h *Cmd) hydrateBackup(ctx context.Context, dir string) error {
	n, err := backup.Hydrate(ctx, dir, DatalessFile, backup.HydrateEach)
	if n > 0 {
		h.UI.OK("downloaded %d file(s) of %s the cloud drive kept online only", n, h.Rel(dir))
	}
	if err != nil {
		return fmt.Errorf("its backup is not all on this machine yet: %w", err)
	}
	return nil
}

// restoreJob restores the newest version of the job whose backup is in
// folder/job into dir, with Duplicati's own command line in a throwaway
// container of image: no Duplicati jobs or database are needed, as on a new
// machine. It runs as this account, so the files are its own; the
// passphrase goes in the container's environment, never on a command line.
//
// apps is for the apps' own folders: a link an app made to a place inside its
// container (/config/lib) leads out of dir, and Duplicati leaves such links
// out unless told to make them. The container can write only to dir, so
// nothing lands anywhere else either way.
//
// It returns what Duplicati warned of, in a restore that is otherwise whole.
func restoreJob(ctx context.Context, client *docker.Client, image, folder, job, dir, passphrase string, apps bool) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	// Pulled first, waiting out a busy registry: docker run would pull it
	// once and give up.
	if err := client.EnsureImage(ctx, image); err != nil {
		return nil, err
	}
	args := []string{"run", "--rm", "-e", "PASSPHRASE",
		// Duplicati keeps its own files in a folder of its own; the image's
		// (/config) is the server's, which a throwaway run must not use.
		"-e", "HOME=/tmp/duplicati", "-e", "DUPLICATI__SERVER_DATAFOLDER=/tmp/duplicati", "-e", "TMPDIR=/tmp",
		"-v", folder + ":/destination:ro", "-v", dir + ":/restore"}
	if runtime.GOOS != "windows" {
		args = append(args, "--user", strconv.Itoa(os.Getuid())+":"+strconv.Itoa(os.Getgid()))
	}
	args = append(args, "--entrypoint", "/app/duplicati/duplicati-cli", image,
		"restore", "file:///destination/"+job, "*", "--restore-path=/restore", "--no-local-db=true")
	if apps {
		args = append(args, "--allow-restore-outside-target-directory=true")
	}
	cmd := procattr.Hide(exec.CommandContext(ctx, client.Bin, args...))
	cmd.Env = append(os.Environ(), "PASSPHRASE="+passphrase)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil, nil
	}
	if bytes.Contains(out, []byte("invalid passphrase")) {
		return nil, errors.New("the passphrase does not open it")
	}
	if bytes.Contains(out, []byte("no files or folders were restored")) {
		return nil, errors.New("its newest backup holds no files (the nightly backup had not made its copies when it ran)")
	}
	// 2 is done, with warnings; a file that could not be restored is 3.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 2 {
		return warnings(out), nil
	}
	return nil, fmt.Errorf("%w\n%s", err, strings.ReplaceAll(lastLines(warningLines(out), 4), "/restore/", ""))
}

// warningLines are what Duplicati said besides how far it got.
func warningLines(out []byte) []byte {
	var keep [][]byte
	for _, l := range bytes.Split(withoutTrace(out), []byte("\n")) {
		if !progressRe.Match(l) {
			keep = append(keep, l)
		}
	}
	return bytes.Join(keep, []byte("\n"))
}

// progressRe is a line on how far a restore got: indented, or one of these.
var progressRe = regexp.MustCompile(`^(  |Restore started at |Verifying restored files|Completing restore on |Restored \d+ |Duration of restore)`)

var (
	leftOutLinkRe = regexp.MustCompile(`^Skipping creation of symlink /restore/(.+) -> .+ because it points outside the restore target`)
	metadataRe    = regexp.MustCompile(`^Failed to apply metadata to file: "/restore/([^"]*)"`)
)

// warnings are Duplicati's, in plain words where it is a known one.
func warnings(out []byte) []string {
	var said []string
	for _, l := range strings.Split(string(warningLines(out)), "\n") {
		l = strings.TrimSpace(l)
		if m := leftOutLinkRe.FindStringSubmatch(l); m != nil {
			l = m[1] + " is a link to a place outside its folder, so it was left out"
		} else if m := metadataRe.FindStringSubmatch(l); m != nil {
			l = m[1] + " came back, but not its date or who may open it"
		}
		if l != "" {
			said = append(said, strings.ReplaceAll(l, "/restore/", ""))
		}
	}
	return said
}

// sayWarned says what Duplicati warned of in a restore: the first few.
func (h *Cmd) sayWarned(job string, warned []string) {
	const most = 5
	for i, w := range warned {
		if i == most {
			h.UI.Warn("%s: and %d more like these", job, len(warned)-most)
			return
		}
		h.UI.Warn("%s: %s", job, w)
	}
}

// withoutTrace drops a .NET stack trace's lines from Duplicati's output.
func withoutTrace(out []byte) []byte {
	var keep [][]byte
	for _, l := range bytes.Split(out, []byte("\n")) {
		t := bytes.TrimSpace(l)
		if bytes.HasPrefix(t, []byte("at ")) || bytes.HasPrefix(t, []byte("---")) || len(t) == 0 {
			continue
		}
		keep = append(keep, l)
	}
	return bytes.Join(keep, []byte("\n"))
}

// duplicatiImage is the image the homelab's Duplicati runs.
func (h *Cmd) duplicatiImage() string {
	if a, ok := h.Catalog.Get("duplicati"); ok {
		if ref, err := compose.Interpolate(a.Image, compose.MapLookup(h.EnvMap())); err == nil && ref != "" {
			return ref
		}
	}
	return duplicatiPinned
}

// duplicatiPinned is compose/system.yaml's Duplicati with no .env, for a
// homelab folder whose catalog can't say.
const duplicatiPinned = "lscr.io/linuxserver/duplicati:v2.4.1.1_stable_2026-11-25-ls320"

// TakeSecrets puts what the Secrets job restored in place: homelab.env as
// .env (only this account may read it), and the household's records
// (the people, the paired phones, the sign-in settings) into data.
func (h *Cmd) TakeSecrets(staging string) error {
	env, err := lockedfile.ReadIn(staging, "homelab.env")
	if err != nil {
		return fmt.Errorf("the Secrets backup has no homelab.env: %w", err)
	}
	// Restored as Duplicati found it; only this account may read it, as
	// the nightly backup's copy.
	if err := lockedfile.WriteIn(staging, "homelab.env", env, 0o600); err != nil {
		return err
	}
	// Replaced whole, never rewritten in place: the agent and the app may
	// read .env at this moment. Through a link, the file it points at.
	path := h.EnvFile
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if err := lockedfile.Write(path, env, 0o600); err != nil {
		return err
	}
	// The records the app writes for this account alone, as it does.
	return cli.CopyTree(filepath.Join(staging, "data"), filepath.Join(h.Root, "data"), true)
}

// takeCustomApps puts your own apps (stacks/custom) from the restored
// infrastructure in place; the rest of stacks comes with the homelab files.
func (h *Cmd) takeCustomApps(restored string) error {
	return cli.CopyTree(filepath.Join(restored, "custom"), filepath.Join(h.Root, "stacks", "custom"), false)
}

// backupApps are the apps the newest backup found running (its record of
// their images), which a rebuild starts again.
func (h *Cmd) backupApps() []string {
	path := NewestIn(h.StagingDir("databases", backup.ImagesFolder))
	if path == "" {
		return nil
	}
	im, err := backup.LoadImages(path)
	if err != nil {
		return nil
	}
	var ids []string
	for id := range im.Apps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// secretsPassphrase is DUPLICATI_SECRETS_PASSPHRASE: from this process's
// environment (the app gives it so), else asked for in a terminal, the
// typing hidden where the terminal can hide it.
func (h *Cmd) secretsPassphrase() (string, error) {
	if p := os.Getenv(duplicati.SecretsPassphraseKey); p != "" {
		return p, nil
	}
	if !h.UI.Interactive {
		return "", fmt.Errorf("%s is needed to open Homelab Secrets: set it in the environment, or run this in a terminal to be asked", duplicati.SecretsPassphraseKey)
	}
	hidden := Echo(false)
	prompt := "The Secrets passphrase (" + duplicati.SecretsPassphraseKey + ", from Vaultwarden or the recovery kit):"
	if !hidden {
		prompt += " (it shows as you type)"
	}
	p, err := h.UI.Ask(prompt)
	if hidden {
		Echo(true)
		h.UI.Printf("\n")
	}
	if err != nil {
		return "", err
	}
	if p == "" {
		return "", errors.New("no passphrase given")
	}
	return p, nil
}

// Echo turns a Unix terminal's echo off or on (stty), saying whether it
// could.
func Echo(on bool) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	flag := "-echo"
	if on {
		flag = "echo"
	}
	cmd := exec.Command("stty", flag)
	cmd.Stdin = os.Stdin
	return cmd.Run() == nil
}
