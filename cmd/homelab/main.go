// Command homelab runs the homelab on macOS (OrbStack) or Linux (Docker
// Engine): it starts the
// baseline, slots in optional apps, wires up the domain, and runs the
// scheduled jobs (backups, watchdog). compose.yaml and stacks/*/compose.yaml
// are the catalog.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/progress"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `homelab: run the homelab on this machine (macOS with OrbStack, Linux with Docker Engine or Docker in your home folder, or Windows with Docker Desktop)

Apps:
  homelab                              interactive menu
  homelab up                           start the baseline (every always-on app)
  homelab install [apps...]            slot in optional apps (no args: pick from a list)
  homelab plan [apps...]               what up/install would do; changes nothing
  homelab status [--all]               state, health, and address of every app
  homelab apps [--category ID]         browse the catalog
  homelab detect                       containers already running on this machine
  homelab cleanup [--volumes]          remove old containers whose apps now run in the homelab
  homelab signups open|close           Vaultwarden sign-ups, open for 10 minutes (--for 30m)
  homelab custom add <id> --image X    add your own app (--port, --volume, --env, --env-stdin, --install)
  homelab custom [remove <id>]         list or remove your own apps
  homelab adopt <apps>                 move apps running outside the homelab into it:
                                       stop the old containers, copy their data, start
  homelab start|stop|restart <apps>
  homelab update <apps>                dump their databases, pull (or rebuild), and recreate
  homelab update --all                 every app the nightly update would, now
  homelab db upgrade <db> [--to N]     a PostgreSQL database to a new major version: dump,
                                       start the new version, restore, check (back if not)
  homelab rollback <app>               back to the image it ran before its last update
                                       (kept a week), and hold its updates
  homelab remove <apps>                remove containers; data stays
  homelab logs <app> [-f]
  homelab logs <app> --explain         what its log says, in plain words, from the Ollama on
                                       this machine (the log stays here)
  homelab compose <app|stack> <args>   docker compose for that app's project
  homelab updates [pause|resume]       the nightly updates the agent runs
  homelab updates hold|release <app>   leave one app out of them, or put it back
  homelab updates days <app> sun       update one app on its own days only (every: each night)
  homelab updates notes <app>          what updating it brings: its newer releases' notes
  homelab wire                         connect running apps: Prowlarr, FlareSolverr,
                                       qBittorrent (QBITTORRENT_PASSWORD), the libraries'
                                       root folders, Bazarr, and Seerr; --jellyfin-user NAME
                                       makes Seerr's first sign-in (asks the password once)

Domain:
  homelab domain setup [domain]        proxy hosts, LAN DNS, certificate, public hostnames
  homelab domain status
  homelab away on|off <app>            a public app reached away from home through the tunnel, or
                                       home only (off: nothing of it on the internet)
  homelab domain resolver              this machine finds every app by name, also with a VPN on
  homelab domain resolver --undo       takes that back, and homelab's lines in the hosts file
  homelab person add "<name>" --email A  someone in the household: a Pocket ID account, a first
                                       sign-in link, and a welcome page with their apps
  homelab person [list]|welcome|remove the household; remove turns sign-in off, data stays
  homelab person apps <name> [<app>…]  the apps they use: their welcome page and Homepage tab
  homelab sso [setup]                  the apps that sign in with Pocket ID; setup connects the
                                       rest (their clients in Pocket ID, their settings)
  homelab tailnet login                sign Tailscale in through its page in the browser (no auth key)
  homelab tailnet setup                without a domain (Home mode): every app at
                                       https://homelab.<tailnet>.ts.net:<port> through Tailscale
  homelab adguard setup                AdGuard Home's first run with a generated login, and the
                                       tailnet DNS setting for ad blocking on every device
  homelab adguard check                where the devices find AdGuard Home's DNS: this machine's
                                       addresses, AdGuard's settings, a fresh lookup (changes nothing)
  homelab adguard accept               the devices ask this machine's address now (after a move)
  homelab adguard restore [--apply]    put back AdGuard Home's DNS settings from the copy before

Jobs (launchd on macOS, systemd user units on Linux, Task Scheduler on Windows):
  homelab backup                       dump databases, archive volumes, copy .env
  homelab watchdog                     check the tunnel and public apps; alert via ntfy
                                       --now: the same checks at once, alerting nothing new
  homelab outside                      check the stacks run outside the homelab (data/outside.json)
  homelab restore-test --auto [--engine duplicati|kopia] | <restored> <original>
  homelab backup-check                 Duplicati's own check of each backup (weekly, on Sundays)
  homelab duplicati setup|jobs         create the backup jobs (passphrases in .env) / list them
  homelab kopia repository <folder>    where Kopia keeps its second copy (KOPIA_REPOSITORY)
  homelab notify setup|test|on|off     ntfy write grants for alert topics / test message / an app's alerts
  homelab notify snooze <check> 1h|1d  no alerts about one check for a while (off: alerts again)
  homelab pin|unpin <app>              an app at the top of Status and the menu bar's Open an app, or back in its group
  homelab digest [--send]              the weekly summary the nightly backup sends on Sundays
  homelab schedule install|status|remove
  homelab agent                        the background job: starts the apps at login, keeps awake,
                                       the phone companion, the watchdog, and the nightly backup
  homelab quit                         stop the homelab until the next login: the agent, the
                                       menu bar item (tray icon), and every app
  homelab resume                       start what quit stopped (opening the app does too)
  homelab awake                        keep this machine awake while plugged in (the awake job)
  homelab awake allow [--undo]         on Linux, let the awake job hold off sleep (asks for the
                                       administrator's password once)
  homelab serve                        the phone companion on port 8099, home network and
                                       tailnet only (the serve job)

Phones:
  homelab phone pair [--name N]        a one-time code for a phone (--can-change: it may
                                       start, stop, restart, and back up; --finances
                                       view|edit: it sees Finances, or changes them too)
  homelab phone [list]                 the paired phones
  homelab phone allow|read-only <id>   let a phone make changes, or only look
  homelab phone finances <id> off|card|view|edit
                                       hide Finances from a phone, show only the money
                                       card (a wall screen), show them, or let it change them
  homelab phone until <id> 7d|never    its changes and Finances end then; it only looks
  homelab phone remove <id>            unpair a phone; its token stops working

Tidy Up (homelab media help for more):
  homelab media [status]               your music, books, films, TV, and audiobooks: each library
  homelab media <library> <action>     music|books|movies|tv|audiobooks scan, run, file, ...
  homelab media inbox|scrub [--apply]  file finished downloads; sweep leftovers to the Trash
  homelab media arr [--apply]          the *arr apps stop renaming and importing: Tidy Up files

Maintenance:
  homelab setup                        the first-time setup checklist, with live checks
  homelab upgrade                      get the newest homelab files from GitHub (with what is new
                                       from the CHANGELOG), then up
  homelab upgrade --back               back to the version before the last upgrade, then up
  homelab migrate                      move apps from an old Compose project into their
                                       category's (a backup first; data stays)
  homelab kit [update FILE]            a folder the desktop app made: its kit, or update it
  homelab homepage                     write Homepage's list of apps (also after installs)
  homelab doctor                       check this machine, the container runtime, and settings
  homelab doctor --live                the real engine, backups, restores, jobs, and apps, in a
                                       throwaway workspace: a PASS/FAIL table (also verify-live)
  homelab runtime install              Linux (SteamOS too): set up Docker in your home folder, run
                                       as you, kept across system updates
  homelab fix                          repair what usually goes wrong: the runtime stopped,
                                       apps down or unwell, a full disk, jobs missing
  homelab report [--stdout]            a diagnostics file to share, with every secret removed
  homelab docs                         refresh the generated facts in docs/ and services/
  homelab validate                     compose metadata and docs (CI runs this)
  homelab export [--photos] [--to <folder>]
                                       every app's data in open formats in one folder: tables as
                                       CSV, documents with tags, albums, vault exports
  homelab move out [--to <file>]       move to another machine: back up, stop, and pack it in one file
  homelab move in <file>               on the new machine: unpack, load the databases, start what ran
  homelab rebuild <backup folder>      the machine is lost: restore .env and the apps' data from
                                       Duplicati's backups (DUPLICATI_SECRETS_PASSPHRASE), then start
                                       what ran, on the versions that wrote the data
  homelab recovery-kit                 a printable page: where the backups and passphrases are,
                                       and how to restore (no secrets in it)
  homelab uninstall [--data]           remove the containers, images, jobs, and tray icon;
                                       the data stays unless --data
          [--folder] [--backups]       ...the homelab folder; the backups here (never a cloud drive's)
          [--app] [--everything-else]  ...Homelab Wizard itself; every other container and volume
  homelab version

Selecting apps:
  sonarr radarr     by name             overseerr      aliases (-> seerr)
  '*-arr'           the *arr set        cat:media      a category
  @arr              a bundle            --exclude x    leave apps out

Commands that change something show a plan first. In a terminal they ask;
elsewhere (scheduled jobs, scripts) add --apply (or -y) to go ahead.

Global flags:
  --root DIR        repository directory (default: auto-detected)
  --no-color        plain output
  --json            one JSON object per line, {"schema": 1, "type": ..., "data": ...}, for
                    apps, plan, install, up, status, wire, updates, setup,
                    upgrade (the check);
                    install and up then need --apply and stream progress events

Settings for install, plan, and up:
  --set KEY=value   write a setting to .env (repeatable); plans never echo it
  --set-stdin       read KEY=value lines from stdin, keeping secrets off the
                    command line
`

func main() {
	// A closed terminal (SIGHUP) cancels like Ctrl-C, so cleanups such as
	// closing Vaultwarden sign-ups still run. Output to a reader that went
	// away (the app quit) is dropped instead of killing the command.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(run(ctx, ui.New(), os.Args[1:]))
}

func run(ctx context.Context, u *ui.UI, args []string) int {
	root := os.Getenv("HOMELAB_ROOT")
	var rest []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--no-color":
			u.Color = false
		case a == "--json":
			u.JSON, u.Color, u.Interactive = true, false, false
		case a == "--root" && i+1 < len(args):
			root = args[i+1]
			i++
		case strings.HasPrefix(a, "--root="):
			root = strings.TrimPrefix(a, "--root=")
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) > 0 {
		switch rest[0] {
		case "-h", "--help", "help":
			fmt.Fprint(u.Out, usage)
			return 0
		case "version", "--version":
			fmt.Fprintln(u.Out, "homelab", version)
			return 0
		case "runtime":
			// Before there is a homelab folder: Docker comes first.
			return exit(u, runtimeCmd(ctx, u, rest[1:]))
		}
	}
	h, err := newHomelab(u, root)
	if err != nil {
		return exit(u, err)
	}
	if len(rest) == 0 {
		if !u.Interactive {
			fmt.Fprint(u.Out, usage)
			return 2
		}
		return exit(u, h.menu(ctx))
	}
	cmd, cmdArgs := rest[0], rest[1:]
	commands := map[string]func(context.Context, []string) error{
		"menu":         func(ctx context.Context, _ []string) error { return h.menu(ctx) },
		"up":           h.up,
		"install":      h.install,
		"plan":         h.plan,
		"status":       h.status,
		"apps":         h.apps,
		"bundles":      h.bundles,
		"detect":       h.detect,
		"adopt":        h.adopt,
		"custom":       h.custom,
		"signups":      h.signups,
		"cleanup":      h.cleanup,
		"start":        h.lifecycle("start"),
		"stop":         h.lifecycle("stop"),
		"restart":      h.lifecycle("restart"),
		"update":       h.lifecycle("update"),
		"remove":       h.lifecycle("remove"),
		"logs":         h.logs,
		"compose":      h.compose,
		"wire":         h.wire,
		"updates":      h.updates,
		"domain":       h.domain,
		"backup":       h.backup,
		"restore-test": h.restoreTest,
		"backup-check": h.backupCheck,
		"duplicati":    h.duplicatiCmd,
		"kopia":        h.kopiaCmd,
		"homepage":     h.homepageCmd,
		"digest":       h.digestCmd,
		"watchdog":     h.watchdog,
		"outside":      h.outsideCmd,
		"notify":       h.notify,
		"away":         h.away,
		"pin":          h.pin(true),
		"unpin":        h.pin(false),
		"schedule":     h.schedule,
		"doctor":       h.doctor,
		"verify-live":  h.verifyLive,
		"report":       h.report,
		"setup":        h.setupChecklist,
		"docs":         h.docs,
		"validate":     h.validate,
		"upgrade":      h.upgradeCmd,
		"kit":          h.kitCmd,
		"awake":        h.awake,
		"agent":        h.agent,
		"quit":         h.quit,
		"resume":       h.resume,
		"serve":        h.serve,
		"rollback":     h.rollback,
		"db":           h.dbCmd,
		"sso":          h.ssoCmd,
		"person":       h.personCmd,
		"uninstall":    h.uninstall,
		"recovery-kit": h.recoveryKit,
		"export":       h.exportCmd,
		"move":         h.moveCmd,
		"rebuild":      h.rebuild,
		"phone":        h.phoneCmd,
		"fix":          h.fix,
		"migrate":      h.migrate,
		"tailnet":      h.tailnetCmd,
		"adguard":      h.adguardCmd,
		"media":        h.media,
		"history":      h.history,
	}
	fn, ok := commands[cmd]
	if !ok {
		u.Fail("unknown command %q (see: homelab help)", cmd)
		return 2
	}
	// A command that changes the homelab waits its turn behind any other
	// changing it (turn.go); a plan answered yes in a terminal takes it then.
	h.turnAs, h.turnCtx = h.turnWhat(cmd, cmdArgs), ctx
	defer h.releaseTurn()
	if changes(cmd, cmdArgs) {
		if err := h.takeTurn(ctx); err != nil {
			return exit(u, err)
		}
	}
	return exit(u, fn(ctx, cmdArgs))
}

func exit(u *ui.UI, err error) int {
	switch {
	case err == nil:
		return 0
	case u.JSON && errors.Is(err, errPreview):
		emit(u, "preview", nil)
		return 0
	case u.JSON:
		emit(u, "error", map[string]string{"message": err.Error()})
		return 1
	case errors.Is(err, errPreview):
		u.Printf("\n%s\n", u.Dim("Preview only: nothing was changed. Run again with --apply to go ahead."))
		return 0
	case errors.Is(err, errCancelled):
		u.Println("Cancelled.")
		return 1
	case errors.Is(err, flag.ErrHelp):
		return 2
	}
	u.Fail("%v", err)
	return 1
}

// jsonSchema is the --json contract's version, in every line. It goes up
// only when a field clients read is removed or changes meaning (new fields
// do not change it); internal/api's TestJSONContract guards it.
const jsonSchema = 1

// emit writes one line of JSON output: {"schema": 1, "type": typ, "data": data}.
func emit(u *ui.UI, typ string, data any) {
	line, err := json.Marshal(struct {
		Schema int    `json:"schema"`
		Type   string `json:"type"`
		Data   any    `json:"data,omitempty"`
	}{jsonSchema, typ, data})
	if err != nil {
		line, _ = json.Marshal(map[string]any{"schema": jsonSchema, "type": "error", "data": map[string]string{"message": err.Error()}})
	}
	fmt.Fprintf(u.Out, "%s\n", line)
}

var (
	errCancelled = errors.New("cancelled")
	errPreview   = errors.New("preview")
)

// homelab holds what every command needs.
type homelab struct {
	ui      *ui.UI
	root    string
	envFile string
	catalog *catalog.Catalog
	client  *docker.Client
	// rows shows Compose's lines as a line per app, in a terminal (rows.go).
	rows *appRows
	host host.Profile
	// The command's turn to change the homelab (turn.go): what it is as
	// others waiting see it, its context, and the turn while held.
	turnAs   string
	turnCtx  context.Context
	turnHeld func()
	// dumpsSince is when beforeUpdate began dumping the databases of the
	// apps this command updates: a copy kept before an update holds only
	// dumps made since, never an older one that a rollback would load in
	// place of today's data (docs/SRE-Audit-2026-11.md, H3).
	dumpsSince time.Time
}

func newHomelab(u *ui.UI, root string) (*homelab, error) {
	if root == "" {
		root = findRoot()
	}
	if root == "" {
		return nil, errors.New("could not find compose.yaml; run from the homelab folder or pass --root")
	}
	root, _ = filepath.Abs(root)
	cat, err := catalog.Load(root)
	if err != nil {
		return nil, err
	}
	return &homelab{ui: u, root: root, envFile: filepath.Join(root, ".env"), catalog: cat, host: host.Current()}, nil
}

// findRoot looks for compose.yaml from the working directory upward, then
// next to the executable (bin/homelab lives one level below the repo).
func findRoot() string {
	isRoot := func(dir string) bool {
		_, err := os.Stat(filepath.Join(dir, "compose.yaml"))
		_, err2 := os.Stat(filepath.Join(dir, ".env.example"))
		return err == nil && err2 == nil
	}
	if wd, err := os.Getwd(); err == nil {
		for dir := wd; ; dir = filepath.Dir(dir) {
			if isRoot(dir) {
				return dir
			}
			if dir == filepath.Dir(dir) {
				break
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		exe, _ = filepath.EvalSymlinks(exe)
		for _, dir := range []string{filepath.Dir(exe), filepath.Dir(filepath.Dir(exe))} {
			if isRoot(dir) {
				return dir
			}
		}
	}
	// The folder the app uses (its choice, HOMELAB_ROOT, or ~/Homelab):
	// the agent as the app's login item starts with no --root.
	return core.Root()
}

// docker returns a client, or a helpful error when no runtime is available.
func (h *homelab) docker(ctx context.Context) (*docker.Client, error) {
	if h.client != nil {
		return h.client, nil
	}
	c, err := docker.New()
	if err != nil {
		return nil, fmt.Errorf("%w (%s)", err, h.host.InstallRuntime)
	}
	if _, err := c.Info(ctx); err != nil {
		return nil, fmt.Errorf("%s, then retry.\n    %v", h.host.Unreachable(err), err)
	}
	// Run from the app (which reads the steps as JSON): Compose's progress
	// as JSON too, for the app's row per app. In a terminal, the same rows,
	// as lines (rows.go), instead of Docker's own.
	switch {
	case h.ui.Progress:
		if c.JSONProgress(ctx) {
			c.Progress = "json"
		}
	case h.ui.Live && !h.ui.JSON:
		if c.JSONProgress(ctx) {
			c.Progress = "json"
		}
		h.rows = newAppRows(h.ui, progress.New(h.catalog, h.envMap()))
		c.Runner = rowsRunner{ExecRunner: docker.ExecRunner{Stdout: h.rows, Stderr: h.rows}, rows: h.rows}
	}
	h.client = c
	return c, nil
}

// project is how Compose runs for one file.
func (h *homelab) project(f *compose.File) docker.Project { return install.ProjectFor(f, h.envFile) }

// repoVersion is the version in the VERSION file.
func (h *homelab) repoVersion() string {
	data, err := os.ReadFile(filepath.Join(h.root, "VERSION"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// parseFlags parses flags that may appear before, between, or after positional args.
func parseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprintf(fs.Output(), "see: homelab help\n") }
	return fs
}

// applyFlag registers --apply, --yes, and -y as one switch.
func applyFlag(fs *flag.FlagSet) *bool {
	v := fs.Bool("apply", false, "")
	fs.BoolVar(v, "yes", false, "")
	fs.BoolVar(v, "y", false, "")
	return v
}

// goAhead decides whether to apply a plan: --apply, or a yes in a terminal.
// Without a terminal and without --apply it is a preview.
func (h *homelab) goAhead(apply bool, question string) error {
	if apply {
		return nil
	}
	if !h.ui.Interactive {
		return errPreview
	}
	if !h.ui.Confirm(question, true) {
		return errCancelled
	}
	if h.turnCtx != nil {
		return h.takeTurn(h.turnCtx)
	}
	return nil
}
