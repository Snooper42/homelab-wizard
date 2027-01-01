// Package homelabcmd is the homelab program's commands put together: each of internal/cli's packages on one homelab, with
// what they call in each other. The program (cmd/homelab) is a thin start around it, and the Mac app runs its background
// part through it, in its own process.
package homelabcmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/carecmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/notescmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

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
  homelab adopt --all                  what can move in, and what stays (--apply moves it;
                                       one that doesn't start is put back as it was)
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
  homelab problems [app]               what keeps going wrong in the apps' logs, and the saved
                                       keys that no longer work; with an app, its last day
  homelab problems <app> --copy        that and its last 250 lines, with passwords, tokens and
                                       your addresses taken out, to paste where you ask for help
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
  homelab domain renew                 a new certificate, once the one there is due
  homelab domain repair                every running app opens at its https address; --apply mends those that don't
  homelab domain status
  homelab away on|off <app>            a public app reached away from home through the tunnel, or
                                       home only (off: nothing of it on the internet)
  homelab domain resolver              this machine finds every app by name, also with a VPN on
  homelab domain resolver --undo       takes that back, and homelab's lines in the hosts file
  homelab person add "<name>" --email A  someone in the household: a Pocket ID account, a first
                                       sign-in link, and a welcome page with their apps
  homelab person until <name> 7d|<day>|never  a guest's access, ending by itself (add takes
                                       --until too)
  homelab person [list]|welcome|remove the household; remove turns sign-in off, data stays
  homelab person apps <name> [<app>…]  the apps they use: their welcome page and Homepage tab
  homelab sso [setup [<app>...]]       the apps that sign in with Pocket ID; setup connects the
                                       rest (their clients in Pocket ID, their settings)
  homelab sso signin [<username>]      into Pocket ID without a passkey: where to make the first
                                       account, or a link that works once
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
  homelab outside                      check the stacks and containers run outside the homelab that it watches
  homelab outside watch|unwatch <container>
                                       have the watchdog alert when it stops, or no longer
  homelab outside watch <name> <address>
                                       the same for a site, a port (nas.local:445) or a device; unwatch <name>
  homelab restore                      the nights each off-site backup can go back to
  homelab restore check <app> --night 2026-12-30
                                       can the app go back to that night? Tries it to one side
  homelab restore app <app> --night 2026-12-30 [--keep] [--apply]
                                       take the app back to that night, its version too; what it
                                       holds now is set aside (--keep: beside one set aside before)
  homelab restore-test --auto [--engine duplicati|kopia] | <restored> <original>
  homelab backup-check                 Duplicati's own check of each backup (weekly, on Sundays)
  homelab duplicati setup|jobs|run     create the backup jobs (passphrases in .env) / list / run one
  homelab kopia repository <folder>    where Kopia keeps its second copy (KOPIA_REPOSITORY)
  homelab second-copy [on <drive> <folder>... | run | stop | off]
                                       a nightly copy of the library's folders on another drive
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
                                       view|edit: it sees Finances, or changes them too;
                                       --person N alone: that person's own phone)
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

Notes (Obsidian on the iPhone and iPad):
  homelab notes add <Vault> --via syncthing|livesync [--apply]
                                       a vault synced by Syncthing or by LiveSync (CouchDB)
  homelab notes status [--json]        each vault: up to date, syncing, offline, conflicts
  homelab notes setup-uri <Vault>      LiveSync's Setup URI, in a terminal on this computer only

Links (Decypharr, films and shows from TorBox):
  homelab links [--json]               how its links stand: playing, broken, on their way
  homelab links check [--apply] [--max N]
                                       ask TorBox which it still has; fetch up to N (5) dropped ones again
  homelab links file                   have Sonarr and Radarr file Decypharr's finished grabs (every 5 minutes)
  homelab links best [--on | --off | --again | --status]
                                       the best version TorBox has ready for what's requested (every minute, once on)
  homelab links space [--start all|<show>,<show> | --stop]
                                       TV on the drive that could be TorBox links; --start swaps those shows'
                                       episodes as each has a link as good that plays (old files to Sonarr's recycle bin)
  homelab links space empty [--apply]  what Sonarr's recycle bin holds; --apply deletes it for good
  homelab links unstick [--apply]      when nothing requested arrives: test the search sites, check TorBox's key and restart Decypharr
  homelab links stream [--on | --off | --move <title> | --back <title> | --find <words>] [--apply]
                                       play TorBox's films and shows without Decypharr; --move gives it one title's link, --back returns it
  homelab links stream [--move-all [--apply] | --stop | --back-all [--apply]]
                                       the rest: ten, and after a day a few at a time while nothing plays; --back-all returns every one now
  homelab links play <title> [--on <address>]
                                       play one title without Decypharr, to try a player with
  homelab drives reconnect [--apply]   when apps can't read a drive the Mac can: restart OrbStack, every app with it

Finances:
  homelab finances bank [--apply]      what your bank has that Finances doesn't; --apply brings it in
                                       (by itself once a day, once From the bank is connected)
  homelab finances plaid               the banks connected through Plaid (PLAID_CLIENT_ID and PLAID_SECRET in .env)
  homelab finances plaid connect       connect one, on Plaid's own page in your browser
  homelab finances plaid reconnect <bank>
                                       sign in again to one that asks for it
  homelab finances plaid disconnect <bank> --apply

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
  homelab mac-check                    what docs/Known Issues.md waits to see on a real Mac, a line
                                       each to paste back; it only reads, and says no names
  homelab runtime install              Linux (SteamOS too): set up Docker in your home folder, run
                                       as you, kept across system updates
  homelab ollama install               Mac: Ollama with Homebrew, for the AI apps, started with it
  homelab ollama model [name]          get a model for the Ollama on this machine (llama3.2)
  homelab fix                          repair what usually goes wrong: the runtime stopped,
                                       apps down or unwell, a full disk, jobs missing
  homelab report [--stdout]            a diagnostics file to share, with every secret removed
  homelab docs                         refresh the generated facts in docs/ and services/
  homelab validate                     compose metadata and docs (CI runs this)
  homelab export [--photos] [--to <folder>]
                                       the apps' data in open formats in one folder: tables as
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

// Homelab is what every command runs on (internal/cli), with the commands as its methods.
type Homelab struct {
	*cli.Homelab
}

// New is the homelab at root, or the one found from here when root is empty.
func New(u *ui.UI, root string) (*Homelab, error) {
	c, err := cli.New(u, root)
	if err != nil {
		return nil, err
	}
	return &Homelab{Homelab: c}, nil
}

// MediaCmd is the media commands (internal/cli/mediacmd) on this homelab.
func (h *Homelab) MediaCmd() *mediacmd.Cmd { return &mediacmd.Cmd{Homelab: h.Homelab} }

// AppsCmd is the app commands (internal/cli/appscmd) on this homelab,
// with what they call in the other commands.
func (h *Homelab) AppsCmd() *appscmd.Cmd {
	return &appscmd.Cmd{
		Homelab:     h.Homelab,
		Backup:      h.BackupCmd,
		Domain:      h.DomainCmd,
		Jobs:        h.JobsCmd,
		Media:       h.MediaCmd,
		Serve:       h.ServeCmd,
		ExplainLogs: h.explainLogs,
		WhatsNew:    h.WhatsNew,
		Previews:    h.previews,
	}
}

// CareCmd is the care commands (internal/cli/carecmd) on this homelab,
// with what they call in the other commands.
func (h *Homelab) CareCmd() *carecmd.Cmd {
	return &carecmd.Cmd{
		Homelab:  h.Homelab,
		Backup:   h.BackupCmd,
		Domain:   h.DomainCmd,
		Jobs:     h.JobsCmd,
		Serve:    h.ServeCmd,
		Install:  h.AppsCmd().Install,
		Up:       h.AppsCmd().Up,
		Status:   h.AppsCmd().Status,
		StatusOf: h.AppsCmd().StatusOf,
		// homelab updates notes, from notes.go (with the Ollama explanations).
		ReleaseNotes: h.releaseNotes,
	}
}

// JobsCmd is the background jobs (internal/cli/jobscmd) on this homelab,
// with what they call in the other commands.
func (h *Homelab) JobsCmd() *jobscmd.Cmd {
	return &jobscmd.Cmd{
		Homelab:      h.Homelab,
		Backup:       h.BackupCmd,
		Domain:       h.DomainCmd,
		Links:        h.LinksCmd,
		Serve:        h.ServeCmd,
		AlertFilling: h.CareCmd().AlertFilling,
		StartApps:    h.AppsCmd().StartApps,
		Rejoin:       h.AppsCmd().Rejoin,
		Here: func(ctx context.Context, u *ui.UI, args ...string) error {
			if code := Run(ctx, u, append([]string{"--root", h.Root, "--no-color"}, args...)); code != 0 {
				return fmt.Errorf("homelab %s ended with %d", args[0], code)
			}
			return nil
		},
	}
}

// LinksCmd is homelab links (internal/cli/linkscmd) on this homelab, with what its player needs of the other commands.
func (h *Homelab) LinksCmd() *linkscmd.Cmd {
	return &linkscmd.Cmd{
		Homelab: h.Homelab,
		Jobs:    func() error { return h.JobsCmd().Optional() },
		Addresses: func(ctx context.Context) error {
			return h.DomainCmd().DomainSetup(ctx, []string{"--auto", "--apps", "decypharr"})
		},
	}
}

// BackupCmd is the data commands (internal/cli/backupcmd) on this
// homelab, with what they call in the others.
func (h *Homelab) BackupCmd() *backupcmd.Cmd {
	return &backupcmd.Cmd{
		Homelab:          h.Homelab,
		RecordGrowth:     h.CareCmd().RecordGrowth,
		WeeklyClean:      h.CareCmd().WeeklyClean,
		FinanceReminders: h.ServeCmd().SendFinanceReminders,
		SendWeekly:       h.JobsCmd().SendWeekly,
		Schedule:         h.JobsCmd().Schedule,
		InstallApply: func(ctx context.Context, ids []string, title string) error {
			return h.AppsCmd().RunInstall(ctx, ids, appscmd.InstallOptions{Apply: true}, title)
		},
	}
}

// DomainCmd is the network commands (internal/cli/domaincmd) on this
// homelab, with the database dump they take before recreating apps.
func (h *Homelab) DomainCmd() *domaincmd.Cmd {
	return &domaincmd.Cmd{Homelab: h.Homelab, DumpBefore: h.BackupCmd().DumpBefore}
}

// ServeCmd is the serve commands (internal/cli/servecmd) on this homelab,
// with the weekly summary they read.
func (h *Homelab) ServeCmd() *servecmd.Cmd {
	return &servecmd.Cmd{Homelab: h.Homelab, Weekly: h.JobsCmd().WeeklyWith}
}

// Run runs one command as the homelab program does, and returns its exit code.
func Run(ctx context.Context, u *ui.UI, args []string) int {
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
			fmt.Fprintln(u.Out, "homelab", cli.Version)
			return 0
		case "runtime":
			// Before there is a homelab folder: Docker comes first.
			return exit(u, carecmd.RuntimeCmd(ctx, u, rest[1:]))
		}
	}
	h, err := New(u, root)
	if err != nil {
		return exit(u, err)
	}
	if len(rest) == 0 {
		if !u.Interactive {
			fmt.Fprint(u.Out, usage)
			return 2
		}
		return exit(u, h.CareCmd().Menu(ctx))
	}
	cmd, cmdArgs := rest[0], rest[1:]
	commands := map[string]func(context.Context, []string) error{
		"menu":         func(ctx context.Context, _ []string) error { return h.CareCmd().Menu(ctx) },
		"up":           h.AppsCmd().Up,
		"install":      h.AppsCmd().Install,
		"plan":         h.AppsCmd().Plan,
		"status":       h.AppsCmd().Status,
		"apps":         h.AppsCmd().Apps,
		"bundles":      h.AppsCmd().Bundles,
		"detect":       h.AppsCmd().Detect,
		"adopt":        h.AppsCmd().Adopt,
		"custom":       h.AppsCmd().Custom,
		"signups":      h.AppsCmd().Signups,
		"cleanup":      h.CareCmd().Cleanup,
		"start":        h.AppsCmd().Lifecycle("start"),
		"stop":         h.AppsCmd().Lifecycle("stop"),
		"restart":      h.AppsCmd().Lifecycle("restart"),
		"update":       h.AppsCmd().Lifecycle("update"),
		"remove":       h.AppsCmd().Lifecycle("remove"),
		"logs":         h.AppsCmd().Logs,
		"problems":     h.CareCmd().Problems,
		"compose":      h.AppsCmd().Compose,
		"wire":         h.AppsCmd().Wire,
		"updates":      h.CareCmd().Updates,
		"domain":       h.DomainCmd().Domain,
		"backup":       h.BackupCmd().Backup,
		"restore":      h.BackupCmd().Restore,
		"restore-test": h.BackupCmd().RestoreTest,
		"backup-check": h.BackupCmd().BackupCheck,
		"duplicati":    h.BackupCmd().DuplicatiCmd,
		"kopia":        h.BackupCmd().KopiaCmd,
		"second-copy":  h.BackupCmd().SecondCopy,
		"homepage":     h.MediaCmd().HomepageCmd,
		"digest":       h.JobsCmd().DigestCmd,
		"watchdog":     h.JobsCmd().Watchdog,
		"drives":       h.JobsCmd().DrivesCmd,
		"outside":      h.JobsCmd().OutsideCmd,
		"notify":       h.JobsCmd().Notify,
		"away":         h.DomainCmd().Away,
		"pin":          h.AppsCmd().Pin(true),
		"unpin":        h.AppsCmd().Pin(false),
		"sleep":        h.AppsCmd().Sleep,
		"schedule":     h.JobsCmd().Schedule,
		"doctor":       h.CareCmd().Doctor,
		"verify-live":  h.BackupCmd().VerifyLive,
		"mac-check":    h.macCheck,
		"report":       h.CareCmd().Report,
		"setup":        h.CareCmd().SetupChecklist,
		"docs":         h.CareCmd().Docs,
		"validate":     h.CareCmd().Validate,
		"upgrade":      h.CareCmd().UpgradeCmd,
		"kit":          h.CareCmd().KitCmd,
		"awake":        h.JobsCmd().Awake,
		"ollama":       h.CareCmd().Ollama,
		"agent":        h.JobsCmd().Agent,
		"quit":         h.JobsCmd().Quit,
		"resume":       h.JobsCmd().Resume,
		"serve":        h.ServeCmd().Serve,
		"rollback":     h.BackupCmd().Rollback,
		"db":           h.BackupCmd().DbCmd,
		"sso":          h.AppsCmd().SsoCmd,
		"person":       h.AppsCmd().PersonCmd,
		"uninstall":    h.AppsCmd().Uninstall,
		"recovery-kit": h.BackupCmd().RecoveryKit,
		"export":       h.BackupCmd().ExportCmd,
		"move":         h.BackupCmd().MoveCmd,
		"rebuild":      h.BackupCmd().Rebuild,
		"phone":        h.ServeCmd().PhoneCmd,
		"fix":          h.CareCmd().Fix,
		"migrate":      h.AppsCmd().Migrate,
		"tailnet":      h.DomainCmd().TailnetCmd,
		"adguard":      h.DomainCmd().AdguardCmd,
		"media":        h.MediaCmd().Media,
		"notes":        (&notescmd.Cmd{Homelab: h.Homelab}).Notes,
		"links":        h.LinksCmd().Links,
		"history":      h.AppsCmd().History,
		"finances":     h.ServeCmd().Finances,
	}
	fn, ok := commands[cmd]
	if !ok {
		u.Fail("unknown command %q (see: homelab help)", cmd)
		return 2
	}
	// A command that changes the homelab waits its turn behind any other
	// changing it (turn.go); a plan answered yes in a terminal takes it then.
	h.TurnAs, h.TurnCtx = h.AppsCmd().TurnWhat(cmd, cmdArgs), ctx
	defer h.ReleaseTurn()
	if appscmd.Changes(cmd, cmdArgs) {
		if err := h.TakeTurn(ctx); err != nil {
			return exit(u, err)
		}
	}
	return exit(u, fn(ctx, cmdArgs))
}

func exit(u *ui.UI, err error) int {
	switch {
	case err == nil:
		return 0
	case u.JSON && errors.Is(err, cli.ErrPreview):
		cli.Emit(u, "preview", nil)
		return 0
	case u.JSON:
		cli.Emit(u, "error", map[string]string{"message": err.Error()})
		return 1
	case errors.Is(err, cli.ErrPreview):
		u.Printf("\n%s\n", u.Dim("Preview only: nothing was changed. Run again with --apply to go ahead."))
		return 0
	case errors.Is(err, cli.ErrCancelled):
		u.Println("Cancelled.")
		return 1
	case errors.Is(err, flag.ErrHelp):
		return 2
	}
	u.Fail("%v", err)
	return 1
}
