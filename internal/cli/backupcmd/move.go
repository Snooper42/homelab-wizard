package backupcmd

import (
	"context"
	"errors"
	"fmt"
	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	moving "github.com/Snooper42/homelab-wizard/internal/move"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/rebuild"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// MoveCmd moves the homelab to another machine: move out packs it on the
// old one (a fresh backup first, then the apps stopped), move in unpacks it
// on the new one, loads the databases, and starts what ran before.
func (h *Cmd) MoveCmd(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: homelab move out [--to <file>] | homelab move in [<file>]")
	}
	switch args[0] {
	case "out":
		return h.moveOut(ctx, args[1:])
	case "in":
		return h.moveIn(ctx, args[1:])
	}
	return fmt.Errorf("unknown move command %q (out, in)", args[0])
}

func (h *Cmd) moveOut(ctx context.Context, args []string) error {
	fs := cli.NewFlags("move out")
	apply := cli.ApplyFlag(fs)
	to := fs.String("to", "", "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	// A bundle packs the homelab folder; the apps' data kept elsewhere (APPDATA_ROOT) would be left behind.
	if dir := appdata.Dir(h.Root); filepath.Clean(dir) != filepath.Join(h.Root, appdata.Default) {
		return fmt.Errorf("the apps' data is in %s (APPDATA_ROOT), outside the homelab folder, so a move would leave it behind: copy it to the new machine yourself, or empty APPDATA_ROOT and move the folder back to data/appdata first", dir)
	}
	u := h.UI
	out := *to
	if out == "" {
		home, _ := os.UserHomeDir()
		out = filepath.Join(home, "homelab-move-"+time.Now().Format("2006-01-02")+".tar")
	}
	out, _ = filepath.Abs(out)
	if rel, err := filepath.Rel(h.Root, out); err == nil && filepath.IsLocal(rel) {
		return fmt.Errorf("put the move file outside the homelab folder (--to), or it would pack itself")
	}
	// Every password in it can be read by whoever opens it: a cloud drive's
	// folder would send them off the moment it is written.
	home, _ := os.UserHomeDir()
	if app := backup.SyncedBy(runtime.GOOS, home, out); app != "" {
		return fmt.Errorf("%s keeps that folder in the cloud, and the move file holds every password unencrypted: save it on a drive or in your home folder instead (--to)", app)
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	var running []string
	for _, a := range h.Catalog.Apps {
		if st, _ := report.State(a.ID); st == detect.Running && !a.Internal() && a.Native() == nil {
			running = append(running, a.ID)
		}
	}
	u.Title("Move out")
	u.Info("back up now (fresh database dumps, as the nightly job)")
	u.Info("stop every app, so nothing changes while it is packed")
	u.Info("pack .env, the apps' data, and the newest dumps into %s", out)
	u.Info("read what only the apps may (their keys) with a temporary container, which can't write and has no network")
	u.Info("remove the scheduled jobs, so this machine stays stopped")
	u.Info("%s", u.Dim(fmt.Sprintf("the photos and media stay on their drive (%s); %d apps start again on the new machine", h.EnvMap()["MEDIA_ROOT"], len(running))))
	if err := h.GoAhead(*apply, "\nMove out?"); err != nil {
		return err
	}
	u.Step(1, 3, "Backing up")
	h.within = func(n, total int) {
		if u.JSON || u.Progress { // in a terminal, drawn over the backup's own lines
			u.StepPercent(1, 3, 100*(n-1)/max(total, 1), "Backing up")
		}
	}
	err = h.Backup(ctx, []string{"--apply"})
	h.within = nil
	if err != nil {
		return fmt.Errorf("the backup before moving failed, so nothing was stopped: %w", err)
	}
	u.Step(2, 3, "Stopping your apps")
	ran := ranIn(containers)
	// Noted first: this machine going down while it packs doesn't leave every
	// app off, or the next try a file that knows of none.
	var on []string
	for _, services := range ran {
		on = append(on, services...)
	}
	if err := stopped.NoteForAJob(stopped.Path(h.Root), time.Now(), on...); err != nil {
		return err
	}
	if on := h.stopAll(ctx, client); len(on) > 0 {
		h.startAgain(ctx, client, ran)
		return fmt.Errorf("%s did not stop, so nothing was packed and what ran is started again; stop it, then move out again", strings.Join(on, ", "))
	}
	u.OK("stopped the apps")
	u.Step(3, 3, "Packing your apps' data")
	m := moving.Manifest{Made: time.Now(), From: h.Host.Name, Version: h.RepoVersion(), Apps: running}
	tmp := out + ".partial"
	_ = os.Remove(tmp) // one a move cut short left
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		h.startAgain(ctx, client, ran)
		return err
	}
	r, err := moving.PackWith(h.Root, m, f, func(names []string, w io.Writer) error { return ReadAsRoot(ctx, client, h.Root, names, w) })
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		os.Remove(tmp)
		h.startAgain(ctx, client, ran)
		return fmt.Errorf("packing (the apps are started again): %w", err)
	}
	h.jobDone() // this machine stays stopped
	u.OK("packed %d files (%s) into %s", r.Files, cli.Size(r.Size), out)
	if r.AsRoot > 0 {
		u.Info("%d of them, which only the apps may read, were read by a temporary container", r.AsRoot)
	}
	u.Warn("it holds every password and key, unencrypted: keep it to yourself, and delete it once you've moved in")
	if err := h.Schedule(ctx, []string{"remove", "--apply"}); err != nil {
		u.Warn("removing the scheduled jobs: %v", err)
	}
	u.Printf("\n  %s\n", u.Bold("On the new machine"))
	for i, step := range []string{
		"Install the container runtime (OrbStack on a Mac) and Homelab Wizard; on Setup choose Set it up for me (or git clone the homelab).",
		"Move the drive with the photos and media over, and copy " + filepath.Base(out) + " there (a drive or AirDrop).",
		"./homelab move in " + filepath.Base(out) + "   (from the new homelab folder, with the file's path)",
	} {
		u.Printf("  %d. %s\n", i+1, step)
	}
	u.Printf("  %s\n", u.Dim("Until then this machine stays stopped. To go back instead: ./homelab up, then ./homelab schedule install."))
	return nil
}

// ranIn is the services that run now, by their Compose project.
func ranIn(containers []docker.Container) map[string][]string {
	ran := map[string][]string{}
	for _, c := range containers {
		if c.Running && c.Service() != "" && !slices.Contains(ran[c.Project()], c.Service()) {
			ran[c.Project()] = append(ran[c.Project()], c.Service())
		}
	}
	return ran
}

// stopAll stops every app and returns those that still run. A project Compose
// can't read (a setting of an app not installed is empty) says an error too,
// so only one with an app still running counts.
func (h *Cmd) stopAll(ctx context.Context, client *docker.Client) []string {
	var on []string
	for _, f := range h.Catalog.Files {
		p := h.Project(f)
		err := client.Compose(ctx, p, []string{"optional"}, "stop")
		if err == nil {
			continue
		}
		now, cerr := client.Containers(ctx)
		if cerr != nil {
			return append(on, p.Name) // can't tell, so not taken as stopped
		}
		on = append(on, ranIn(now)[p.Name]...)
	}
	return on
}

// startAgain starts what ran before a move that wasn't finished, and nothing
// that was stopped already. It runs even when the move was interrupted.
func (h *Cmd) startAgain(ctx context.Context, client *docker.Client, ran map[string][]string) {
	ctx = context.WithoutCancel(ctx)
	for _, f := range h.Catalog.Files {
		p := h.Project(f)
		if len(ran[p.Name]) == 0 {
			continue
		}
		if err := client.Compose(ctx, p, []string{"optional"}, append([]string{"start"}, ran[p.Name]...)...); err != nil {
			h.UI.Warn("%s did not start again: homelab start %s", strings.Join(ran[p.Name], ", "), strings.Join(ran[p.Name], " "))
			continue
		}
		h.jobDone(ran[p.Name]...)
	}
}

func (h *Cmd) moveIn(ctx context.Context, args []string) error {
	fs := cli.NewFlags("move in")
	apply := cli.ApplyFlag(fs)
	force := fs.Bool("force", false, "")
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	u := h.UI
	kept := filepath.Join(h.Root, "data", moving.ManifestName)
	var m moving.Manifest
	bundle, certs := "", false
	if len(pos) > 0 {
		bundle, _ = filepath.Abs(pos[0])
		if m, err = moving.ReadManifest(bundle); err != nil {
			return err
		}
		// The same file again, all of it here already: a folder was missing.
		// Carried on, not unpacked over what is here.
		if have, err := moving.LoadKept(kept); err == nil && !*force && have.From == m.From && have.Made.Equal(m.Made) {
			if _, half := moving.Started(h.Root); !half {
				bundle = ""
			}
		}
	}
	if bundle != "" {
		// What this same file's move left here, cut short, is its to replace,
		// until an app has started on it.
		half, ok := moving.Started(h.Root)
		again := ok && half.From == m.From && half.Made.Equal(m.Made)
		if again && !*force {
			if err := h.stillHalfHere(ctx, "move in"); err != nil {
				return err
			}
		}
		if !again && !*force && hasFiles(appdata.Dir(h.Root)) {
			return fmt.Errorf("this homelab folder already has apps' data (data/appdata); move into a new one, or add --force to replace it")
		}
	} else if half, ok := moving.Started(h.Root); ok {
		return fmt.Errorf("the move from %s stopped before all its files were here: run homelab move in <its file> again", half.From)
	} else if m, err = moving.LoadKept(kept); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("usage: homelab move in <file from homelab move out>")
		}
		return err
	}
	u.Title("Move in")
	u.Info("from %s, packed %s", m.From, m.Made.Local().Format("2 January 15:04"))
	if bundle != "" {
		u.Info("unpack .env and the apps' data into %s", h.Root)
	}
	u.Info("check this machine's folders: the media drive, the photos, downloads")
	u.Info("start each app on the version that wrote its data, from the backup's record")
	u.Info("load each database from its dump")
	u.Info("start the homelab and the %d apps that ran there, and install the scheduled jobs", len(m.Apps))
	// What keeps its reach here once moved in: from your own old machine
	// that is the point, from a file someone else made it lets them in.
	platforms := h.EnvMap()
	if bundle != "" {
		r, err := moving.Brings(bundle)
		if platforms = r.Platforms; err == nil && r.Any() {
			u.Info("it brings, and keeps working here:")
			if len(r.Phones) > 0 {
				u.Info("  the paired phones: %s (Settings › Devices removes one)", strings.Join(r.Phones, ", "))
			}
			if r.Tunnel {
				u.Info("  its Cloudflare tunnel, which puts the apps on the internet through its account")
			}
			if r.Domain != "" {
				u.Info("  its domain, %s", r.Domain)
			}
			if len(r.Custom) > 0 {
				u.Info("  its own apps, run as they are written: %s", strings.Join(r.Custom, ", "))
			}
			u.Warn("move in only a file you made yourself, with homelab move out on your old machine")
		}
	}
	// Before anything is unpacked. Docker not there yet is said later, by
	// what needs it.
	if client, err := h.Docker(ctx); err == nil {
		if err := h.otherProcessor(ctx, client, append(h.BaselineIDs(), m.Apps...), platforms); err != nil {
			return err
		}
	}
	if err := h.GoAhead(*apply, "\nMove in?"); err != nil {
		return err
	}
	n, steps := 0, 3
	if bundle != "" {
		steps++
	}
	step := func(text string) { n++; u.Step(n, steps, "%s", text) }
	if bundle != "" {
		step("Unpacking your apps' data")
		_, files, copied, err := moving.Unpack(bundle, h.Root)
		if err != nil {
			return fmt.Errorf("unpacking: %w", err)
		}
		h.jobDone() // the old machine's: they start here once their data is in
		u.OK("unpacked %d files", files)
		for _, name := range copied {
			// Certbot renews only a certificate whose files here are links.
			certs = certs || strings.Contains(name, "/letsencrypt/live/")
		}
		changes, err := envfile.Rehome(h.EnvFile, domain.HostIdentity())
		if err != nil {
			return fmt.Errorf("the settings for this machine: %w", err)
		}
		for _, c := range changes {
			u.OK("%s %s %s", c.Key, c.Reason, c.Value)
		}
		// Your own apps came in with stacks/custom.
		if cat, err := catalog.Load(h.Root); err == nil {
			h.Catalog = cat
		}
	}

	if certs {
		u.Warn("Nginx Proxy Manager's certificates work here until they run out, but can't renew: Windows holds no links. Ask for them again in it")
	}
	pinned, err := h.bringBack(ctx, m.Apps, "homelab move in", step)
	if err != nil {
		return err
	}
	if err := os.Rename(kept, filepath.Join(h.Root, "data", "homelab-move-done.json")); err != nil {
		u.Warn("%v", err)
	}
	u.OK("moved in from %s", m.From)
	var more []string
	env := h.EnvMap()
	for _, name := range rebuild.NotBack(env["BACKUP_DESTINATION"], h.Root, env) {
		more = append(more, name+" did not come in the file: plug in the drive with it, or restore it in Duplicati.")
	}
	h.leftToDo(pinned, append(more, "Setup › Create the backup jobs, to check Duplicati sees the backup folder here.",
		"On the old machine, once all is well here: ./homelab uninstall.")...)
	return nil
}

// bringBack starts a homelab whose files are back on this machine (a move's
// bundle, or a rebuild from the backups): it checks this machine's folders,
// starts each app on the version that wrote its data, loads the volumes and
// the databases (a SQLite one only where its file is damaged or missing), starts the baseline and apps, and installs the jobs. It
// returns the apps on the backup's older versions. again is the command to
// run once a missing folder is fixed; step hears its three steps.
func (h *Cmd) bringBack(ctx context.Context, apps []string, again string, step func(string)) ([]string, error) {
	u := h.UI
	if err := h.foldersHere(); err != nil {
		return nil, err
	}
	u.OK("this machine's folders are there")

	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	step("Loading the databases")
	pinned := h.PinImages(ctx, client)
	if err := h.restoreVolumes(ctx, client); err != nil {
		return nil, err
	}
	if err := h.restoreDatabases(ctx, client); err != nil {
		return nil, err
	}
	ids := h.BaselineIDs()
	for _, id := range apps {
		if _, ok := h.Catalog.Get(id); ok && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if err := h.restoreSQLite(ctx, client, ids); err != nil {
		return nil, err
	}
	step("Starting your apps")
	if err := h.InstallApply(ctx, ids, "Start the homelab"); err != nil {
		return nil, fmt.Errorf("starting the apps: %w (%s again carries on)", err, again)
	}
	step("Turning the nightly jobs on")
	if err := h.Schedule(ctx, []string{"install", "--apply"}); err != nil {
		u.Warn("the scheduled jobs: %v", err)
	}
	return pinned, nil
}

// foldersHere stops for each folder the settings name that isn't on this
// machine.
func (h *Cmd) foldersHere() error { return h.stopFor(moving.Away(h.Root, h.EnvMap())) }

// stopFor says each folder that isn't here, and how to go on.
func (h *Cmd) stopFor(away []moving.Folder) error {
	if len(away) == 0 {
		return nil
	}
	var why []string
	for _, f := range away {
		h.UI.Fail("%s (%s) is %s, which is not on this machine", f.Key, f.What, f.Path)
		why = append(why, fmt.Sprintf("%s (%s) isn't on this machine", f.What, f.Path))
	}
	return fmt.Errorf("%s. Plug in the drive, or put its folder here in .env, then try again: it carries on from here", strings.Join(why, "; "))
}

// leftToDo lists what a person does after a move or a rebuild: checking
// Status, the address and Tailscale, the apps on older versions, and more.
func (h *Cmd) leftToDo(pinned []string, more ...string) {
	u, env := h.UI, h.EnvMap()
	u.Printf("\n  %s\n", u.Bold("Left to do"))
	steps := []string{"Check Status: every app green, and a photo, a password, and a document open."}
	if env["HOMELAB_DOMAIN"] != "" {
		steps = append(steps, "Move the router's address reservation to this machine, then ./homelab domain setup (Setup › Set up the domain).")
	}
	if env["TAILSCALE_HOST"] != "" || env["TS_AUTHKEY"] != "" {
		steps = append(steps, "Tailscale: remove the old machine in the admin console if this one shows up as a new device.")
	}
	if len(pinned) > 0 {
		steps = append(steps, "These apps run the versions the backup recorded, which may be older than the newest: "+strings.Join(pinned, ", ")+". Once all is well, homelab update "+strings.Join(pinned, " ")+" brings each to the newest, with a copy of its data first.")
	}
	steps = append(steps, more...)
	for i, s := range steps {
		u.Printf("  %d. %s\n", i+1, s)
	}
}

// restoreVolumes loads the named volumes the backup archives (each app's
// `archive` list) from their newest archive, before the apps first start.
func (h *Cmd) restoreVolumes(ctx context.Context, client *docker.Client) error {
	for _, a := range h.Catalog.Apps {
		for _, v := range a.Meta.Archive {
			archive := NewestIn(h.StagingDir("volumes", v))
			if archive == "" {
				continue
			}
			full, err := h.appVolume(ctx, client, a, v)
			if err != nil {
				return err
			}
			if err := loadVolume(ctx, client, full, archive); err != nil {
				return err
			}
			h.UI.OK("%s loaded from %s", v, filepath.Base(archive))
		}
	}
	return nil
}

// appVolume makes an app's named volume as Compose would, unless it is there
// already, and returns its whole name.
func (h *Cmd) appVolume(ctx context.Context, client *docker.Client, a *catalog.App, v string) (string, error) {
	full := a.Project() + "_" + v
	if _, err := client.Runner.Output(ctx, client.Bin, "volume", "create", "--label", "com.docker.compose.project="+a.Project(), "--label", "com.docker.compose.volume="+v, full); err != nil {
		return "", fmt.Errorf("making the volume %s: %w", full, err)
	}
	return full, nil
}

// LoadScript replaces the folder $1 with the gzipped tar on stdin, the
// archive read whole first: it goes into a folder beside the contents, and
// only once it has read to its end are the old contents removed and the new
// moved in (a rename, within the folder). Before, the folder was emptied
// first, so an archive cut short left it half full, the data from before
// gone (docs/SRE-Audit-2026-11.md, M2); now it is left as it was.
const LoadScript = `set -e
v="$1"; new="$v/.homelab-loading"
rm -rf "$new"; mkdir "$new"
if ! tar xzf - -C "$new"; then rm -rf "$new"; echo "the archive did not read whole, so $v was left as it was" >&2; exit 3; fi
find "$v" -mindepth 1 -maxdepth 1 ! -name .homelab-loading -exec rm -rf {} +
find "$new" -mindepth 1 -maxdepth 1 -exec mv {} "$v/" \;
rmdir "$new"`

// loadVolume replaces a volume's contents with a gzipped tar (LoadScript).
func loadVolume(ctx context.Context, client *docker.Client, volume, archive string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := procattr.Hide(exec.CommandContext(ctx, client.Bin, "run", "--rm", "-i", "-v", volume+":/v", "alpine:3", "sh", "-c", LoadScript, "sh", "/v"))
	cmd.Stdin = f
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("loading %s: %w\n%s", volume, err, lastLines(out, 3))
	}
	return nil
}

// restoreDatabases starts each PostgreSQL database that has a dump on its
// own, before its app, and loads the dump.
func (h *Cmd) restoreDatabases(ctx context.Context, client *docker.Client) error {
	for _, a := range h.Catalog.Apps {
		if a.Meta.Dump != "postgres" {
			continue
		}
		dump := NewestIn(h.StagingDir("databases", a.ID))
		if dump == "" {
			continue
		}
		if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "up", "--detach", "--no-deps", a.ID); err != nil {
			return err
		}
		ctr, err := h.containerOf(ctx, client, a)
		if err != nil {
			return err
		}
		if err := pgReady(ctx, client, ctr, 3*time.Minute); err != nil {
			return err
		}
		if out, err := RestoreDump(ctx, client, ctr, dump); err != nil {
			return fmt.Errorf("%s: loading %s: %w\n%s", a.ID, filepath.Base(dump), err, lastLines(out, 5))
		}
		h.UI.OK("%s loaded from %s", a.ID, filepath.Base(dump))
	}
	return nil
}

// containerOf is the running container of an app just started.
func (h *Cmd) containerOf(ctx context.Context, client *docker.Client, a *catalog.App) (string, error) {
	containers, err := client.Containers(ctx)
	if err != nil {
		return "", err
	}
	if ctr, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), a.ID); ok {
		return ctr.Name, nil
	}
	return "", fmt.Errorf("%s did not start (homelab logs %s)", a.ID, a.ID)
}

// NewestIn is the newest file in dir, as the backup names them. Two
// written within the same tick share a time, so the later name (they are
// named by when they were made, and ReadDir sorts by name) wins a tie.
func NewestIn(dir string) string {
	entries, _ := os.ReadDir(dir)
	newest, when := "", time.Time{}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if !info.ModTime().Before(when) {
			newest, when = filepath.Join(dir, e.Name()), info.ModTime()
		}
	}
	return newest
}

func hasFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}
