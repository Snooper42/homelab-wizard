package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/custom"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/move"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/progress"
	"github.com/Snooper42/homelab-wizard/internal/releases"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/stacks"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/sysmem"
	"github.com/Snooper42/homelab-wizard/internal/turn"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Catalog lists categories, apps, and presets.
func (a *App) Catalog() (api.Catalog, error) {
	c, err := a.catalog()
	if err != nil {
		return api.Catalog{}, err
	}
	return api.CatalogOf(c), nil
}

// Plan previews installing the selection (app IDs or preset tokens) with
// the settings entered in the form. Nothing changes.
func (a *App) Plan(tokens []string, settings map[string]string) (api.Plan, error) {
	_, _, p, err := a.plan(tokens, settings)
	if err != nil {
		return api.Plan{}, err
	}
	return api.PlanOf(p), nil
}

// Install applies the plan, sending "progress" events (install.Event) as
// each step begins and ends.
func (a *App) Install(tokens []string, settings map[string]string) ([]api.Started, error) {
	if a.turnBusy("install:log") != nil {
		return nil, errors.New("an install is already running")
	}
	defer a.install.Unlock()
	// Its turn behind any other change, from a phone or the nightly jobs
	// (internal/turn); the commands it runs after have it too.
	release, err := turn.Take(a.ctx, a.root, "installing apps", func(ahead turn.Ticket) {
		emitEvent(a.ctx, "install:log", "Waiting for “"+ahead.What+"” to finish first…")
	})
	if err != nil {
		return nil, err
	}
	defer release()
	c, client, p, err := a.plan(tokens, settings)
	if err != nil {
		return nil, err
	}
	if !p.Ready() {
		return nil, errors.New("the plan has problems; fix them first")
	}
	if len(p.Installs()) == 0 {
		return []api.Started{}, p.Env.Save()
	}
	sent := func(ev install.Event) { emitEvent(a.ctx, "progress", ev) }
	// Compose's own output (image pulls, container starts) goes to the
	// screen too; from Finder the app has no terminal to show it.
	w := &progress.Lines{Emit: func(line string) { emitEvent(a.ctx, "install:log", line) }}
	a.trackApps(w)
	client.Runner = docker.ExecRunner{Stdout: w, Stderr: w}
	if client.JSONProgress(a.ctx) {
		client.Progress = "json"
	}
	err = install.ApplyWithProgress(a.ctx, p, client, c, filepath.Join(a.root, ".env"), sent)
	w.Flush()
	if err != nil {
		if tail := w.Tail(); tail != "" {
			return nil, fmt.Errorf("%w\n%s", err, tail)
		}
		return nil, err
	}
	// Their https addresses, as Set up the domain would (once it has run).
	var ids []string
	for _, app := range p.Installs() {
		ids = append(ids, app.ID)
	}
	for _, step := range install.AddressSteps(ids) {
		emitEvent(a.ctx, "install:log", "$ homelab "+strings.Join(step, " "))
		if err := a.stream(core.CLI(a.root, step...), "install:log"); err != nil {
			emitEvent(a.ctx, "install:log", "could not give the new apps their addresses: "+err.Error()+" (the homelab tries again within minutes)")
		}
	}
	return api.StartedOf(p), nil
}

// Homelab runs one of the commands the Status, Setup, and Backups screens
// offer, sending its output as "cli:log" events. Without apply it only
// shows the plan: moving an app in (adopt), removing old containers
// (cleanup, with their volumes when target is "volumes"). Closing
// Vaultwarden sign-ups, writing a diagnostics report, backing up now, a
// restore test, and getting the newest homelab files run straight away.
func (a *App) Homelab(action, target string, apply bool) error {
	var args []string
	lock, locked := false, false
	switch action {
	case "adopt":
		c, err := a.catalog()
		if err != nil {
			return err
		}
		if _, ok := c.Get(target); !ok {
			return fmt.Errorf("unknown app %q", target)
		}
		args = []string{"adopt", target}
	case "movein":
		// Move apps in: the ones ticked, by id, each put back if it doesn't start (homelab adopt --all).
		c, err := a.catalog()
		if err != nil {
			return err
		}
		ids, err := api.MoveInIDs(c, target)
		if err != nil {
			return err
		}
		args = append([]string{"adopt", "--all"}, ids...)
	case "sso":
		// Settings › People › One sign-in: the apps named sign in with Pocket ID, each backed up first (homelab sso setup).
		c, err := a.catalog()
		if err != nil {
			return err
		}
		ids, err := api.MoveInIDs(c, target)
		if err != nil {
			return err
		}
		args = append([]string{"sso", "setup"}, ids...)
	case "cleanup":
		args = []string{"cleanup"}
		if target == "volumes" {
			args = append(args, "--volumes")
		}
	case "signups-close":
		// Closing never waits: an open sign-up window holds the install lock.
		args, apply = []string{"signups", "close"}, false
	case "jobs-remove":
		// Turn the scheduled jobs off (Setup › Runs in the background);
		// Setup's own step installs them again.
		args = []string{"schedule", "remove"}
	case "report":
		// A diagnostics file with every secret removed, to share for help.
		args, apply = []string{"report"}, false
	case "backup":
		// Back up now: dumps, archives, and the .env copy, as the nightly job.
		args, apply = []string{"backup"}, true
	case "remove":
		// Remove an app from its page: its container goes, its data stays
		// on disk. On apply, a backup of its data comes first.
		if err := a.container(target); err != nil {
			return err
		}
		args = []string{"remove", target}
		if apply {
			if !a.install.TryLock() {
				return errBusy
			}
			defer a.install.Unlock()
			locked = true
			emitEvent(a.ctx, "cli:log", "$ homelab backup --apps "+target+" --apply")
			if err := a.stream(core.CLI(a.root, "backup", "--apps", target, "--apply"), "cli:log"); err != nil {
				return fmt.Errorf("the backup before removing it failed, so it was not removed: %w", err)
			}
			emitEvent(a.ctx, "cli:log", "")
		}
	case "dns-relay-on", "dns-relay-off":
		// AdGuard Home's page: the house's DNS answered by this machine
		// itself (homelab adguard relay on|off). It starts AdGuard Home again
		// on its new address, so one at a time with an install.
		args, apply, lock = []string{"adguard", "relay", strings.TrimPrefix(action, "dns-relay-")}, false, true
	case "dns-names-tailnet":
		// AdGuard Home's page on a Mac, where the relay can't answer the
		// house: the apps' names lead to the Mac's own Tailscale (ISSUE-0030).
		args, apply = []string{"adguard", "names", "tailnet"}, false
	case "domain-renew":
		// The domain's certificate, renewed (Home's Needs you).
		args, apply = []string{"domain", "renew"}, true
	case "domain-repair":
		// Every running app its own https address again (Home's Needs you).
		args, apply = []string{"domain", "repair"}, true
	case "links-unstick":
		// Nothing requested arrives: Decypharr restarted (Home's Needs you).
		args, apply, lock = []string{"links", "unstick"}, true, true
	case "player-off":
		// The homelab's own player (Decypharr's page, Links): only at this computer.
		args, apply, lock = []string{"links", "stream", "--off"}, true, true
	case "player-move", "player-back":
		// One link to the homelab's own player, or back to Decypharr (Try one film): each is undone by the other.
		if target == "" {
			return errors.New("choose a film first")
		}
		args, apply, lock = []string{"links", "stream", map[string]string{"player-move": "--move=", "player-back": "--back="}[action] + target}, true, true
	case "drives-reconnect":
		// The runtime lost a drive: restarted, every app with it (Home's Needs you).
		args, apply, lock = []string{"drives", "reconnect"}, true, true
	case "links-check":
		// Decypharr's links looked at again now, and what TorBox dropped fetched again (its page's Links card).
		args, apply, lock = []string{"links", "check"}, true, true
	case "duplicati-run":
		// One off-site backup job, now. It may take hours, so nothing waits
		// for it: Duplicati does the copying.
		args, apply = []string{"duplicati", "run", target}, false
	case "duplicati-setup":
		// Create the Duplicati backup jobs (Backups › Off-site jobs).
		args, apply = []string{"duplicati", "setup"}, true
	case "upgrade-back":
		// Back to the version before the last upgrade, then up.
		args, apply = []string{"upgrade", "--back"}, true
		defer func() {
			a.upgradeMu.Lock()
			a.lastUpgrade = nil
			a.upgradeMu.Unlock()
		}()
	case "upgrade":
		// Get the newest homelab files (fast-forward only), then up.
		args, apply = []string{"upgrade"}, true
		defer func() {
			a.upgradeMu.Lock()
			a.lastUpgrade = nil
			a.upgradeMu.Unlock()
		}()
	case "fix":
		// Repair what usually goes wrong (homelab fix): the plan first,
		// then, on apply, one at a time with installs and backups.
		args, lock = []string{"fix"}, apply
	case "update-all":
		// Update every app the nightly update would, now (homelab update
		// --all): the list first, then, on apply, one at a time with installs.
		args, lock = []string{"update", "--all"}, apply
	case "restore-test":
		// Duplicati restores a sample of files, which are checked against the
		// live ones. One at a time with a backup or an install.
		args, apply, lock = []string{"restore-test", "--auto"}, false, true
	case "restore-test-kopia":
		// The same, from Kopia's newest snapshot (the second engine).
		args, apply, lock = []string{"restore-test", "--auto", "--engine", "kopia"}, false, true
	default:
		return fmt.Errorf("unknown action %q", action)
	}
	if (apply || lock) && !locked {
		if !a.install.TryLock() {
			return errBusy
		}
		defer a.install.Unlock()
	}
	if action == "upgrade" {
		a.updating.Store(true)
		defer a.updating.Store(false)
	}
	if apply {
		args = append(args, "--apply")
	}
	emitEvent(a.ctx, "cli:log", "$ homelab "+strings.Join(args, " "))
	return a.stream(core.CLI(a.root, args...), "cli:log")
}

// Move moves the homelab to another machine, as homelab move does: "out"
// asks where to save the move file and packs it (a backup first, then
// every app stopped); "in" asks for the file and unpacks it here; "on"
// carries on a move in that stopped (MoveLeft), with no file. It returns ""
// when the dialog was cancelled, else the file, or where it came from.
func (a *App) Move(direction string) (string, error) {
	home, _ := os.UserHomeDir()
	var file string
	var err error
	switch direction {
	case "out":
		file, err = saveDialog(a.ctx, runtime.SaveDialogOptions{Title: "Save the move file (outside the homelab folder)", DefaultDirectory: home,
			DefaultFilename: "homelab-move-" + time.Now().Format("2006-01-02") + ".tar", CanCreateDirectories: true})
	case "in":
		file, err = fileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose the move file from the old machine", DefaultDirectory: home,
			Filters: []runtime.FileFilter{{DisplayName: "Homelab move file (*.tar)", Pattern: "*.tar"}}})
	case "on":
		if file = move.Left(a.root); file == "" {
			return "", errors.New("no move in to carry on")
		}
	default:
		return "", fmt.Errorf("unknown direction %q", direction)
	}
	if err != nil || file == "" {
		return "", err
	}
	args := []string{"move", direction, file, "--apply"}
	if direction == "out" {
		args = []string{"move", "out", "--to", file, "--apply"}
	} else if direction == "on" {
		args = []string{"move", "in", "--apply"}
	}
	if !a.install.TryLock() {
		return "", errBusy
	}
	defer a.install.Unlock()
	emitEvent(a.ctx, "cli:log", "$ homelab "+strings.Join(args, " "))
	return file, a.stream(core.CLI(a.root, args...), "cli:log")
}

// Weekly is the week's summary (homelab digest): what was updated, backed
// up, and caught, in the words the Sunday alert uses.
type Weekly struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Problems int    `json:"problems"`
}

// Weekly reads this week's summary.
func (a *App) Weekly() (Weekly, error) {
	var w Weekly
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "digest").Output()
	if err != nil {
		return w, fmt.Errorf("the weekly summary: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string `json:"type"`
			Data Weekly `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "digest" {
			return l.Data, nil
		}
	}
	return w, errors.New("the weekly summary was empty")
}

// RecoveryKit writes the printable recovery kit (homelab recovery-kit)
// and opens it in the browser to print.
func (a *App) RecoveryKit() error {
	if err := a.stream(core.CLI(a.root, "recovery-kit"), "cli:log"); err != nil {
		return err
	}
	return core.OpenFile(filepath.Join(a.root, "recovery-kit.html"))
}

// AppAction starts, stops, restarts, updates, or rolls back one app
// (homelab start|stop|restart|update|rollback), or undoes a rollback that was
// cut short (homelab rollback --undo), sending its output as "cli:log" events.
// A phone has no undo: it replaces the app's data.
func (a *App) AppAction(id, action string) error {
	args := []string{action, id}
	switch action {
	case "start", "stop", "restart", "update":
	case "wake": // one asleep, about to be opened
		args = []string{"start", "--ready", id}
	case "rollback":
		args = append(args, "--apply")
	case "undo":
		args = []string{"rollback", id, "--undo", "--apply"}
	default:
		return fmt.Errorf("unknown action %q", action)
	}
	if err := a.container(id); err != nil {
		return err
	}
	if err := a.turnBusy("cli:log"); err != nil {
		return err
	}
	defer a.install.Unlock()
	emitEvent(a.ctx, "cli:log", "$ homelab "+strings.Join(args, " "))
	return a.stream(core.CLI(a.root, args...), "cli:log")
}

// SetSecondCopy picks the drive and the library's folders its second copy is
// of (homelab second-copy on). It, and the three below, only at the computer
// (companion.OnlyOnHost).
func (a *App) SetSecondCopy(drive string, folders []string) error {
	return a.secondCopy(append([]string{"on", "--apply", "--", drive}, folders...)...)
}

// SecondCopyOff turns it off; what was copied stays on its drive.
func (a *App) SecondCopyOff() error { return a.secondCopy("off", "--apply") }

// StopSecondCopy stops the one being made; the next carries on from there.
func (a *App) StopSecondCopy() error { return a.secondCopy("stop") }

// MakeSecondCopy makes it now, and returns when it is made. letGo lets it
// follow when many files are gone from the library at once.
func (a *App) MakeSecondCopy(letGo bool) error {
	args := []string{"run"}
	if letGo {
		args = append(args, "--let-go")
	}
	return a.secondCopy(args...)
}

func (a *App) secondCopy(args ...string) error {
	return a.stream(core.CLI(a.root, append([]string{"second-copy"}, args...)...), "second-copy")
}

// DeleteAside deletes one copy of what an app held before a roll back
// (homelab rollback <app> --delete <copy>), which the page asked about first.
// Only at the computer (companion.OnlyOnHost).
func (a *App) DeleteAside(app, id string) error {
	if app == "" || id == "" {
		return errors.New("say which copy")
	}
	if err := a.turnBusy("cli:log"); err != nil {
		return err
	}
	defer a.install.Unlock()
	return a.stream(core.CLI(a.root, "rollback", "--delete="+id, "--apply", "--", app), "cli:log")
}

// EmptyTrash deletes Library's trash on a drive for good (homelab media
// empty-trash), which the page asked about first. Only at the computer
// (companion.OnlyOnHost).
func (a *App) EmptyTrash(drive string) error {
	if drive == "" {
		return errors.New("say which drive")
	}
	if err := a.turnBusy("cli:log"); err != nil {
		return err
	}
	defer a.install.Unlock()
	return a.stream(core.CLI(a.root, "media", "empty-trash", "--apply", "--", drive), "cli:log")
}

// StopUntil stops one app for a while (homelab stop id --until until):
// until is a time the window picked (an hour from now, 9 PM tonight), and
// the awake job starts it again then. Sends its output as "cli:log".
func (a *App) StopUntil(id, until string) error {
	if until == "" {
		return errors.New("say until when")
	}
	if err := a.container(id); err != nil {
		return err
	}
	if !a.install.TryLock() {
		return errBusy
	}
	defer a.install.Unlock()
	args := []string{"stop", id, "--until", until}
	emitEvent(a.ctx, "cli:log", "$ homelab "+strings.Join(args, " "))
	return a.stream(core.CLI(a.root, args...), "cli:log")
}

// SetAppSetting turns one of an app's own settings on or off, from its
// page: "updates" (the nightly update; off holds it, homelab updates
// hold|release), "sundays" (its update window: Sundays only, or every
// night, homelab updates days), "alerts" (the watchdog's alerts about it, homelab
// notify on|off), "pinned" (at the top of Status and the menu bar's
// Open an app, homelab pin|unpin), "sleep" (stopped while nobody uses
// it, homelab sleep on|off), or "away" (a public app reached away
// from home through the tunnel, or home only, homelab away on|off).
// Status says the new state.
func (a *App) SetAppSetting(id, setting string, on bool) error {
	c, err := a.catalog()
	if err != nil {
		return err
	}
	if _, ok := c.Get(id); !ok {
		return fmt.Errorf("unknown app %q", id)
	}
	var args []string
	switch setting {
	case "updates":
		if err := a.container(id); err != nil {
			return err
		}
		args = []string{"updates", "hold", id}
		if on {
			args[1] = "release"
		}
	case "sundays":
		// Its update window: the nightly update takes it on Sundays only, or every night.
		if err := a.container(id); err != nil {
			return err
		}
		args = []string{"updates", "days", id, "every"}
		if on {
			args[3] = "sun"
		}
	case "alerts":
		args = []string{"notify", "off", id}
		if on {
			args[1] = "on"
		}
	case "pinned":
		args = []string{"unpin", id}
		if on {
			args[0] = "pin"
		}
	case "sleep":
		args = []string{"sleep", "off", id}
		if on {
			args[1] = "on"
		}
	case "away":
		args = []string{"away", "off", id}
		if on {
			args[1] = "on"
		}
	default:
		return fmt.Errorf("unknown setting %q", setting)
	}
	if !a.install.TryLock() {
		return errBusy
	}
	defer a.install.Unlock()
	ctx, cancel := a.timed()
	defer cancel()
	if out, err := core.CLIContext(ctx, a.root, args...).CombinedOutput(); err != nil {
		if tail := lastLine(string(out)); tail != "" {
			return errors.New(tail)
		}
		return err
	}
	return nil
}

// lastLine is the last line of a command's output that says something.
func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return strings.TrimSpace(strings.TrimLeft(lines[len(lines)-1], "✗! "))
}

// ReleaseNotes is what updating an app brings: its project's releases
// newer than the version it runs, shown before Update goes ahead.
func (a *App) ReleaseNotes(id string) (releases.Preview, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return core.ReleaseNotes(ctx, a.root, id)
}

// container checks that id is an app the homelab runs in a container.
func (a *App) container(id string) error {
	c, err := a.catalog()
	if err != nil {
		return err
	}
	app, ok := c.Get(id)
	if !ok {
		return fmt.Errorf("unknown app %q", id)
	}
	if app.Native() != nil {
		return fmt.Errorf("%s runs natively; manage it in its own app", app.Name())
	}
	return nil
}

// AddCustom adds your own app (homelab custom add), sending its output as
// "cli:log" events, and returns the refreshed catalog. The ID comes from the
// name when it is empty.
func (a *App) AddCustom(spec custom.Spec) (api.Catalog, error) {
	c, err := a.catalog()
	if err != nil {
		return api.Catalog{}, err
	}
	if spec.ID == "" {
		spec.ID = custom.Slug(spec.Name)
	}
	if err := spec.Check(c); err != nil {
		return api.Catalog{}, err
	}
	// Its settings go on the command's input, never its command line, where
	// anyone on the machine could read them in the process list.
	args, stdin, err := spec.AddArgs()
	if err != nil {
		return api.Catalog{}, err
	}
	if !a.install.TryLock() {
		return api.Catalog{}, errors.New("an install or setup step is running")
	}
	defer a.install.Unlock()
	emitEvent(a.ctx, "cli:log", "$ homelab custom add "+spec.ID)
	cmd := core.CLI(a.root, args...)
	cmd.Stdin = strings.NewReader(stdin)
	if err := a.stream(cmd, "cli:log"); err != nil {
		return api.Catalog{}, err
	}
	return a.Catalog()
}

// SaveStack keeps a stack you made (All apps › New stack, or its page's
// Edit): was is its ID before, empty for a new one. It returns the catalog
// with it.
func (a *App) SaveStack(s stacks.Stack, was string) (api.Catalog, error) {
	return api.SaveStack(a.root, s, was)
}

// ReadCompose reads a pasted compose file as your own apps (New stack's
// Or paste a compose file), adding nothing yet: AddCustom adds each.
func (a *App) ReadCompose(text, category string) (api.Pasted, error) {
	return api.ReadCompose(a.root, text, category)
}

// RemoveStack takes a stack you made away. Its apps, and their data, stay.
func (a *App) RemoveStack(id string) (api.Catalog, error) {
	return api.RemoveStack(a.root, id)
}

// Wire connects the running apps to each other, sending a "link" event
// (wiring.Link) as each connection finishes.
func (a *App) Wire() ([]wiring.Link, error) {
	c, err := a.catalog()
	if err != nil {
		return nil, err
	}
	client, containers, err := core.Containers(a.ctx)
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	w := wiring.New(c, containers, core.Env(a.root), home)
	w.Docker, w.Stopped = client, stopped.Path(a.root)
	return w.Apply(a.ctx, func(l wiring.Link) { emitEvent(a.ctx, "link", l) }), nil
}

// FixQbitPassword gives a qBittorrent made before the homelab made its
// login the one in Settings (Connect apps' "Give qBittorrent the password
// in Settings", homelab wire --qbit-password): it stops for a moment. Sends
// its output as "cli:log"; the screen connects again afterwards.
func (a *App) FixQbitPassword() error {
	if !a.install.TryLock() {
		return errBusy
	}
	defer a.install.Unlock()
	emitEvent(a.ctx, "cli:log", "$ homelab wire --qbit-password")
	return a.stream(core.CLI(a.root, "wire", "--qbit-password"), "cli:log")
}

// WireSeerr connects the apps as Wire does, making Seerr's first sign-in
// with a Jellyfin administrator's name and password (Connect apps' Sign
// Seerr in). They go to Seerr on this computer for that one run and are
// kept nowhere: not in .env, a log or a link.
func (a *App) WireSeerr(user, password string) ([]wiring.Link, error) {
	c, err := a.catalog()
	if err != nil {
		return nil, err
	}
	client, containers, err := core.Containers(a.ctx)
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	w := wiring.New(c, containers, core.Env(a.root), home)
	w.Docker, w.Stopped = client, stopped.Path(a.root)
	if user = strings.TrimSpace(user); user != "" {
		w.JellyfinAdmin = &wiring.JellyfinAdmin{User: user, Password: password}
	}
	return w.Apply(a.ctx, func(l wiring.Link) { emitEvent(a.ctx, "link", l) }), nil
}

func (a *App) catalog() (*catalog.Catalog, error) { return core.Catalog(a.root) }

func (a *App) plan(tokens []string, settings map[string]string) (*catalog.Catalog, *docker.Client, *install.Plan, error) {
	c, err := a.catalog()
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := a.timed()
	defer cancel()
	client, containers, err := core.Containers(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	sel, err := selector.Resolve(c, tokens, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	home, _ := os.UserHomeDir()
	p, err := install.Build(install.Inputs{
		Catalog:    c,
		EnvFile:    filepath.Join(a.root, ".env"),
		EnvExample: filepath.Join(a.root, ".env.example"),
		Containers: containers,
		Prober:     ports.NewHostProber(),
		Identity:   domain.HostIdentity(),
		Home:       home,
		Set:        settings,
		MemoryMB:   sysmem.TotalMB(),
		Brew:       host.BrewHere(),
	}, sel)
	return c, client, p, err
}
