package appscmd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// trayAutostartID is how the desktop app's menu bar item starts at login
// (app/autostart.go): a LaunchAgent, an autostart entry, or a Run value.
const trayAutostartID = "io.github.snooper42.HomelabWizard.tray"

// Uninstall takes the homelab off this machine: every container and its
// images, the scheduled jobs, the menu bar item at login, and the shared
// network. The homelab folder, its data, and the backups stay unless asked:
//
//	--data             the apps' data folders and volumes (and signs this
//	                   machine's homelab out of the tailnet, whose state goes)
//	--folder           the whole homelab folder, .env included (implies --data)
//	--backups          the backup folders, never one in a cloud drive
//	--app              Homelab Wizard itself, its settings, and its caches
//	--everything-else  every other container, image, volume, and network in
//	                   the container runtime, the homelab's or not
//
// The media drive is never touched.
func (h *Cmd) Uninstall(ctx context.Context, args []string) error {
	r, err := h.newUninstall(args)
	if err != nil {
		return err
	}
	r.plan()
	if err := r.confirm(); err != nil {
		return err
	}
	r.removeContainers(ctx)
	r.removeJobs()
	if err := r.removeFolders(ctx); err != nil {
		return err
	}
	return r.finish()
}

// uninstallRun is one uninstall: what was asked, the folders it deletes or
// keeps, and what it found and did on the way.
type uninstallRun struct {
	h *Cmd
	u *ui.UI

	apply, data, folder, backups, app, everythingElse bool

	env                 map[string]string
	dataDirs            []string
	backupDirs          []string
	cloudDirs, heldDirs map[string]string
	folderKeeps         []string
	installed           selfupdate.Installed

	tray     string
	resolver bool // the domain's resolver rule is here, to take back
	client   *docker.Client
	failed   bool // something could not be removed
}

// newUninstall reads the flags and finds the folders: the data, the
// backups (and those in a cloud drive or held), and what --folder keeps.
func (h *Cmd) newUninstall(args []string) (*uninstallRun, error) {
	fs := cli.NewFlags("uninstall")
	apply := cli.ApplyFlag(fs)
	data := fs.Bool("data", false, "")
	folder := fs.Bool("folder", false, "")
	backups := fs.Bool("backups", false, "")
	app := fs.Bool("app", false, "")
	everythingElse := fs.Bool("everything-else", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return nil, err
	}
	if *folder {
		*data = true
	}
	r := &uninstallRun{
		h: h, u: h.UI,
		apply: *apply, data: *data, folder: *folder, backups: *backups, app: *app, everythingElse: *everythingElse,
		env:      h.EnvMap(),
		dataDirs: []string{"data", "appdata", "recovery-staging"},
	}
	if r.folder {
		if err := HomelabFolderSafe(h.Root); err != nil {
			return nil, err
		}
	}
	r.backupDirs, r.cloudDirs, r.heldDirs = h.backupFolders(r.env)
	if r.folder {
		r.folderKeeps = h.folderKeeps(r.env, r.backupDirs, r.cloudDirs, r.heldDirs, r.backups)
	}
	r.installed = InstalledApp()
	return r, nil
}

// plan says what will go and what stays.
func (r *uninstallRun) plan() {
	r.u.Title("Uninstall the homelab")
	r.u.Info("stop and remove every app's containers, and the images they use")
	r.u.Info("remove the images the homelab made itself: the copies kept to undo an update (homelab-rollback/…) and the backup's helper (%s)", backup.SQLiteImage)
	r.u.Info("remove the scheduled jobs (%s)", r.h.Host.Scheduler)
	r.tray = cli.TrayName()
	r.u.Info("stop %s starting at login", r.tray)
	r.u.Info("remove the homelab network")
	switch {
	case r.folder:
		r.u.Warn("DELETE the homelab folder %s, with .env: its passwords, and the passphrase that opens the backups (keep the recovery kit if you may restore them)", r.h.Root)
		for _, k := range r.folderKeeps {
			r.u.Info("keep %s, inside it: only the rest of the folder goes", k)
		}
		r.u.Warn("DELETE the apps' data: their volumes too")
	case r.data:
		r.u.Warn("DELETE the apps' data: their volumes, and %s in %s", joinQuoted(r.dataDirs), r.h.Root)
	default:
		r.u.Info("keep the homelab folder, .env, and every app's data (--data deletes the data, --folder the folder too)")
	}
	if r.data {
		r.u.Info("sign this machine's homelab out of the tailnet, so it leaves the Tailscale admin console")
	}
	if r.backups {
		for _, d := range r.backupDirs {
			r.u.Warn("DELETE the backups in %s", d)
		}
		if len(r.backupDirs) == 0 {
			r.u.Info("no backup folder on this machine to delete")
		}
	} else {
		r.u.Info("keep the backups (--backups deletes the ones on this machine)")
	}
	for d, drive := range r.cloudDirs {
		r.u.Info("keep %s: it is in %s, so deleting it here would delete it on every machine signed in to it", d, drive)
	}
	for d, why := range r.heldDirs {
		r.u.Info("keep %s: %s", d, why)
	}
	if r.app {
		r.u.Warn("remove Homelab Wizard: %s, its settings, and its caches", appDescription(r.installed, r.h.Host))
	}
	if r.everythingElse {
		r.u.Warn("DELETE EVERYTHING ELSE in %s: every other container, image, volume (with its data), and network, the homelab's or not, and the build cache", r.h.Host.Runtime)
	}
	r.u.Info("keep the media drive")
	// Left behind, the rule that sends the domain's names to AdGuard Home
	// here breaks them on this machine once the homelab is gone (the
	// owner's PC, Nov 28).
	r.resolver = r.env["HOMELAB_DOMAIN"] != "" && domain.ResolverPresent(r.env["HOMELAB_DOMAIN"])
	if r.resolver {
		r.u.Info("take back %s, so %s names are looked up as before the homelab", domain.ResolverWhere(r.env["HOMELAB_DOMAIN"]), r.env["HOMELAB_DOMAIN"])
	}
}

// confirm asks before anything goes; the dangerous parts are typed out.
func (r *uninstallRun) confirm() error {
	if err := r.h.GoAhead(r.apply, "\nUninstall?"); err != nil {
		return err
	}
	// The dangerous ones are typed out in a terminal; the app asks for its
	// own confirmation, and a script passes --apply.
	if !r.apply && r.h.UI.Interactive {
		if r.everythingElse && !typed(r.u, "delete everything", "Type delete everything to remove every other container, image, and volume in "+r.h.Host.Runtime+" too") {
			return cli.ErrCancelled
		}
		if (r.folder || (r.backups && len(r.backupDirs) > 0)) && !typed(r.u, "delete", "Type delete to delete the folders listed above") {
			return cli.ErrCancelled
		}
	}
	return nil
}

// removeContainers takes down every project, the leftovers, and the networks.
func (r *uninstallRun) removeContainers(ctx context.Context) {
	client, cerr := r.h.Docker(ctx)
	r.client = client
	if cerr != nil {
		r.u.Warn("the container runtime is not running, so containers stay: %v", cerr)
	} else {
		if r.data {
			r.h.leaveTailnet(ctx, r.client)
		}
		for _, f := range r.h.Catalog.Files {
			profiles := []string{"optional"}
			down := []string{"down", "--remove-orphans", "--rmi", "all"}
			if r.data {
				down = append(down, "--volumes")
			}
			if err := r.client.Compose(ctx, r.h.Project(f), profiles, down...); err != nil {
				r.u.Warn("%s: %v", f.Name, err)
				r.failed = true // its containers may still run: never "all gone"
				continue
			}
			r.u.OK("removed %s", f.Name)
		}
		others := r.h.removeLeftovers(ctx, r.client, r.data)
		if r.everythingElse {
			r.h.removeEverythingElse(ctx, r.client)
		} else if len(others) > 0 {
			r.u.Info("not the homelab's, so left as they are: %s", strings.Join(others, ", "))
			r.u.Printf("  %s\n", r.u.Dim("They share "+r.h.Host.Runtime+" with it. If you do not need them, remove them there, with docker compose -p <name> down --rmi all, or with homelab uninstall --everything-else."))
		}
		if _, err := r.client.Runner.Output(ctx, r.client.Bin, "network", "rm", "homelab"); err == nil {
			r.u.OK("removed the homelab network")
		}
		if _, err := r.client.Runner.Output(ctx, r.client.Bin, "network", "rm", docker.TunnelNetwork); err == nil {
			r.u.OK("removed the tunnel's network")
		}
		if _, err := r.client.Runner.Output(ctx, r.client.Bin, "network", "rm", docker.FrontNetwork); err == nil {
			r.u.OK("removed the front network")
		}
	}
}

// removeJobs removes the scheduled jobs and the menu bar item at login.
func (r *uninstallRun) removeJobs() {
	if l, err := schedule.For(r.h.Host); err == nil {
		failed := 0
		for _, j := range schedule.Every() {
			if err := l.Remove(j.Label); err != nil {
				r.u.Warn("%s: %v", j.Label, err)
				failed++
			}
		}
		if failed == 0 {
			r.u.OK("removed the scheduled jobs")
		}
	}
	if err := removeTrayAutostart(); err != nil {
		r.u.Warn("%s at login: %v", r.tray, err)
	} else {
		r.u.OK("%s no longer starts at login", r.tray)
	}
	if runtime.GOOS == "windows" {
		_ = notify.UnregisterToastApp()
	}
}

// removeFolders deletes the data, the backups, the folder and the app, as asked.
func (r *uninstallRun) removeFolders(ctx context.Context) error {
	if r.data && !r.folder {
		for _, d := range r.dataDirs {
			if err := r.h.removeTree(ctx, r.client, filepath.Join(r.h.Root, d)); err != nil {
				return err
			}
		}
		r.u.OK("deleted the apps' data")
	}
	if r.backups {
		for _, d := range r.backupDirs {
			others, err := r.h.removeBackups(ctx, r.client, d)
			if err != nil {
				r.u.Warn("%s: %v", d, err)
				r.failed = true
				continue
			}
			r.u.OK("deleted the backups in %s", d)
			if len(others) > 0 {
				r.u.Info("kept the folder %s: it also holds %s, which the homelab's backups did not write", d, strings.Join(others, ", "))
			}
		}
	}
	if r.folder {
		home, _ := os.UserHomeDir()
		_ = os.Chdir(home) // a folder Windows is standing in cannot go
		if kept, err := r.h.removeKeeping(ctx, r.client, r.h.Root, r.folderKeeps); err != nil {
			r.u.Warn("the homelab folder %s: %v", r.h.Root, err)
			r.failed = true
		} else if len(kept) > 0 {
			r.u.OK("deleted the homelab folder %s but %s", r.h.Root, strings.Join(kept, ", "))
		} else {
			r.u.OK("deleted the homelab folder %s", r.h.Root)
		}
	}
	if r.app {
		if !r.h.removeHomelabWizard(r.installed) {
			r.failed = true
		}
	}
	return nil
}

// finish takes back the resolver and says what is left.
func (r *uninstallRun) finish() error {
	if r.resolver {
		if err := domain.RemoveResolver(r.env["HOMELAB_DOMAIN"]); err != nil {
			r.u.Warn("%s still sends %s names to AdGuard Home (%v): homelab domain resolver --undo takes that back", r.h.Host.Machine, r.env["HOMELAB_DOMAIN"], err)
		} else {
			r.u.OK("took back %s", domain.ResolverWhere(r.env["HOMELAB_DOMAIN"]))
		}
	} else if r.h.Domain().FindsByName() {
		r.u.Info("%s still finds its apps by name: homelab domain resolver --undo takes that back (it asks for the administrator's password)", r.h.Host.Machine)
	}
	var left []string
	if !r.folder {
		left = append(left, "the homelab folder ("+r.h.Root+")")
	}
	if !r.backups && len(r.backupDirs) > 0 {
		left = append(left, "the backups")
	}
	if len(r.cloudDirs) > 0 {
		left = append(left, "the backups in the cloud drive (delete them there once no machine uses them)")
	}
	if !r.app {
		left = append(left, "Homelab Wizard ("+RemoveApp(r.h.Host)+", or homelab uninstall --app)")
	}
	left = append(left, r.h.Host.Runtime+" itself ("+RemoveRuntime(r.h.Host)+")")
	r.u.Printf("\n  %s\n", r.u.Dim("Left for you: "+strings.Join(left, ", ")+","))
	r.u.Printf("  %s\n", r.u.Dim("and anything outside this machine: Cloudflare's tunnel and DNS records, the apps your phones point at this machine."))
	if r.failed {
		return errors.New("some of it could not be removed: the lines above say which")
	}
	return nil
}

// removeLeftovers removes what compose down does not reach: containers of a
// homelab_ project no compose file lists any more (an app taken out of the
// catalog), with --data their volumes, and the images the homelab made
// outside compose. It returns the containers that are not the homelab's,
// by compose project (or name), so uninstall can say they are left.
func (h *Cmd) removeLeftovers(ctx context.Context, client *docker.Client, data bool) (others []string) {
	u := h.UI
	ctrs, _ := client.Containers(ctx)
	seen := map[string]bool{}
	removed := 0
	for _, c := range ctrs {
		if isHomelabProject(c.Project()) {
			if err := client.RemoveContainer(ctx, c.ID); err != nil {
				u.Warn("%s: %v", c.Name, err)
				continue
			}
			removed++
			continue
		}
		name := c.Project()
		if name == "" {
			name = strings.TrimPrefix(c.Name, "/")
		}
		if name != "" && !seen[name] {
			seen[name] = true
			others = append(others, name)
		}
	}
	if removed > 0 {
		u.OK("removed %d leftover container(s) of the homelab", removed)
	}
	if data {
		out, _ := client.Runner.Output(ctx, client.Bin, "volume", "ls", "--format", `{{.Name}} {{.Label "com.docker.compose.project"}}`)
		n := 0
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			name, project, _ := strings.Cut(line, " ")
			if name == "" || !isHomelabProject(project) {
				continue
			}
			if _, err := client.Runner.Output(ctx, client.Bin, "volume", "rm", name); err != nil {
				u.Warn("volume %s: %v", name, err)
				continue
			}
			n++
		}
		if n > 0 {
			u.OK("removed %d leftover volume(s) of the homelab", n)
		}
	}
	out, _ := client.Runner.Output(ctx, client.Bin, "image", "ls", "--format", "{{.Repository}}:{{.Tag}}")
	n := 0
	for _, ref := range strings.Fields(string(out)) {
		if !homelabImage(ref) {
			continue
		}
		if err := client.RemoveImage(ctx, ref); err != nil {
			u.Warn("image %s: %v", ref, err)
			continue
		}
		n++
	}
	if n > 0 {
		u.OK("removed %d image(s) the homelab made itself", n)
	}
	sort.Strings(others)
	return others
}

// isHomelabProject is a compose project the homelab started: every one of
// its compose files is named homelab_<something>.
func isHomelabProject(project string) bool { return strings.HasPrefix(project, "homelab_") }

// homelabImage is an image the homelab made outside any compose file: the
// copy an update keeps for its undo (updates.RollbackRef), and the backup's
// SQLite helper.
func homelabImage(ref string) bool {
	return strings.HasPrefix(ref, "homelab-rollback/") || ref == backup.SQLiteImage
}

// removeTrayAutostart undoes the desktop app's Start at login.
func removeTrayAutostart() error {
	if err := removeIfThere(core.TrayAtLoginFile()); err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return removeIfThere(filepath.Join(home, "Library", "LaunchAgents", trayAutostartID+".plist"))
	case "windows":
		const run = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
		if procattr.Hide(exec.Command("reg", "query", run, "/v", trayAutostartID)).Run() != nil {
			return nil // not there
		}
		return procattr.Hide(exec.Command("reg", "delete", run, "/v", trayAutostartID, "/f")).Run()
	default:
		dir := os.Getenv("XDG_CONFIG_HOME")
		if dir == "" {
			dir = filepath.Join(home, ".config")
		}
		return removeIfThere(filepath.Join(dir, "autostart", trayAutostartID+".desktop"))
	}
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func joinQuoted(list []string) string {
	out := ""
	for i, s := range list {
		if i > 0 {
			out += ", "
		}
		out += s + "/"
	}
	return out
}

// RemoveAll deletes a folder and what is in it; tests replace it.
var RemoveAll = os.RemoveAll

// RemoveApp is how the desktop app itself is removed on each system: on
// Linux its package (apt, dnf, or pacman), or the AppImage SteamOS runs.
func RemoveApp(p host.Profile) string {
	switch {
	case p.OS == "darwin":
		return "drag it to the Trash"
	case p.OS == "windows":
		return "Settings › Apps › Installed apps"
	case p.SteamOS:
		return "delete its AppImage"
	}
	return "remove the homelab-wizard package, or delete its AppImage"
}
