# Commands

Everything runs from a terminal in the homelab folder: `./homelab` on macOS and Linux, `homelab.cmd` on Windows. It builds itself the first time when Go and Node are installed (`brew install go node` on the Mac, `winget install GoLang.Go OpenJS.NodeJS.LTS` on Windows); without Go it runs the copy the desktop app carries, so the app's buttons and the terminal both work without it. `./homelab help` prints the full list.

## The main loop

```bash
./homelab               # an interactive menu (in a terminal)
./homelab status        # what runs, its health, and its addresses (--all: the helpers too)
./homelab status --timing   # how long each part of Status takes on this machine
./homelab doctor        # anything wrong with this machine, the runtime, disk space, drive health, or .env
./homelab doctor --live # the real engine, a backup and a blind restore, the scheduled agent, and the apps, in a throwaway workspace: a PASS/FAIL table to paste back (scripts/verify-mac-live.sh); --cloud also backs up into BACKUP_DESTINATION (a folder of its own there, removed after) and restores from it, --keep keeps what it made to look at
./homelab mac-check     # what docs/Known Issues.md waits to see on a real Mac: ok, no or can't tell, a line each, to paste back; it only reads, and says no names, titles or addresses
./homelab ollama install --apply    # Mac: Ollama with Homebrew, for Open WebUI and Paperless-AI
./homelab ollama model --apply      # a model for the Ollama on this machine: llama3.2 unless you name another
./homelab runtime install --apply   # Linux and SteamOS: Docker in your home folder, run as you, kept across system updates
./homelab kit           # a folder the app made: which build of the homelab files it is
./homelab kit update homelab-kit.tar.gz   # bring such a folder up to a newer kit (never .env, data, or your own apps)
./homelab fix           # repair what usually goes wrong (the plan first): runtime, apps down or unwell, settings not yet applied, CrowdSec's bouncer, a full disk, jobs
./homelab migrate       # move apps from homelab_core into their category's project (backup first)
./homelab report        # a file to share when asking for help: secrets, tokens, your account name, and email addresses removed (--stdout: print it)
./homelab media empty-trash Hobbies  # delete Library's trash on a drive for good, by the drive's name (asks first)
./homelab media         # Library: each library, and the engines (music, books, movies, tv, audiobooks)
./homelab upgrade       # the newest homelab files from GitHub (fast-forward only), then up (the app's Update now)
./homelab homepage      # Homepage's list of apps, from what runs (also after each install)
./homelab version       # this CLI's version
```

## Picking apps

Every command that takes apps (`install`, `plan`, `start`, `stop`, `restart`, `update`, `remove`) takes any mix of these:

| Write | Selects |
|---|---|
| `sonarr radarr` | Apps by name (`./homelab apps` lists them) |
| `overseerr`, `money` | An alias (Seerr, MoneyMatter) |
| `'*-arr'`, `'son*'` | The whole *arr set (the bundle's alias), or a pattern over app names; quote it so the shell leaves the `*` alone |
| `@arr`, `arr`, `@household`, `@adblock` | A bundle (`./homelab bundles` lists them; the `@` is optional, as PowerShell needs) |
| `stack:immich` | Everything in one stack folder |
| `cat:media` | A whole category (`cat:network`, `cat:household`, …) |
| `--exclude x` | Leave an app out of the rest |

## Start, add, remove

```bash
./homelab up                     # start the baseline (preview, then confirm)
./homelab install sonarr radarr  # slot in optional apps
./homelab install '*-arr'        # the whole *arr set
./homelab plan qbittorrent       # what an install would do, nothing changed
./homelab stop|start|restart <app>
./homelab stop <app> --until 21:00  # stopped for a while (21:00, 1h, or a date and time); it starts again by itself then
./homelab pin|unpin <app>        # an app at the top of Status and the menu bar's Open an app, or back in its group
./homelab sleep on|off <app>      # it sleeps while nobody uses it, and wakes when opened; with no app, lists the ones that may
./homelab update <app>           # dump its databases, pull or rebuild, then recreate
./homelab update <app> --check   # whether it has an update, and nothing else
./homelab update --all           # every app the nightly update would, now
./homelab db upgrade paperless-db  # a database to its next PostgreSQL major version (--to N), back by itself on failure
./homelab upgrade --back         # the homelab files as they were before the last upgrade, then up
./homelab rollback <app>         # back to the image before its last update (kept a week), with its data from just before; holds its updates
./homelab rollback <app> --image-only  # the earlier image on today's data
./homelab rollback <app> --data  # after a rollback that kept today's data: put back the copy from before the update
./homelab rollback <app> --undo  # after a rollback cut short halfway (the power, a crash): today's data goes back in, and the app starts. After a rollback that worked, or `homelab restore app`: what the app held before it goes back in, with the version it ran then, and what it holds now is set aside
./homelab start <app> --as-it-is  # after a rollback cut short, only if you want it on that mix of two days; what it held before stays in recovery-staging
./homelab rollback <app> --delete 20261230-053100  # delete what one rollback set aside (Backups › Set aside lists them): nothing else ever does
./homelab remove <app>           # remove it and the helpers only it needs; data stays, and it stays removed
./homelab logs <app> -f
./homelab problems               # errors that keep coming back, in every app's log, and saved keys that no longer work
./homelab problems <app>         # what went wrong in its log today (--copy: the text for whoever helps, without passwords or your domain)
./homelab logs <app> --explain   # what its log says, from the Ollama on this machine
./homelab apps                   # the catalog (--category ID)
./homelab bundles                # the bundles, such as @arr and @adblock (the @ is optional: install adblock, as PowerShell needs)
./homelab detect                 # containers already running on this machine
./homelab adopt vaultwarden      # move an app from an older setup into the homelab
./homelab adopt --all            # every app already running here: what can move in, what stays (--apply moves them)
```

```bash
./homelab cleanup                # remove old containers whose apps now run in the homelab
./homelab cleanup --volumes      # ...and their volumes, when nothing else uses them
./homelab signups open           # Vaultwarden sign-ups for 10 minutes (--for 30m), then closed
./homelab signups close
./homelab updates                # whether the nightly updates run, and when
./homelab updates pause          # stop them until resumed (kept across up)
./homelab updates resume
./homelab updates hold <app>     # leave one app out of nightly updates
./homelab updates release <app>  # put it back (after a rollback too)
./homelab updates days immich sun  # update Immich on Sundays only (sat+sun, weekend; every: each night)
./homelab updates notes <app>    # what updating it brings: its newer releases' notes
./homelab wire                   # connect running apps: Prowlarr, FlareSolverr, qBittorrent, root folders, Library, Bazarr, Seerr
./homelab links unstick --apply    # nothing requested arrives: tests the search sites, checks TorBox's key, then restarts Decypharr (not while something plays)
./homelab drives reconnect --apply # apps can't read a drive the Mac can: restarts OrbStack, every app with it (not while something plays or runs)
./homelab links space                      # TV on the drive that could be TorBox links, by show
./homelab links space --start 12,40        # swap those shows' episodes, each once a link as good plays (--start all; --stop)
./homelab links space empty --apply        # delete what Sonarr's recycle bin holds, for good
./homelab links play "part of a title"     # play one of the library's links without Decypharr, to try a player with
                                           #   (--on this computer's Tailscale address, for a phone)
./homelab links stream                     # whether the homelab plays TorBox's files itself, without Decypharr (off)
./homelab links stream --move "part of a title"   # once that is on: that one title plays without Decypharr (--apply)
./homelab links stream --back "part of a title"   # and gives it back to Decypharr (--apply)
./homelab links stream --find "words"      # the films of that name, and which player has each (no words: the ones the homelab plays itself)
./homelab links stream --move-all          # after one title by hand: the rest too, ten the first day, then ten at a time while nothing plays (--apply)
./homelab links stream --stop              # no more go; those that went stay
./homelab links stream --back-all          # every link back to Decypharr (--apply)
./homelab move out --to /Volumes/Drive/homelab.tar   # moving machines: back up, stop, pack it into one file
./homelab move in /Volumes/Drive/homelab.tar         # on the new machine: unpack, load the databases, start what ran
./homelab rebuild ~/ProtonDrive/Homelab\ Backups      # the machine is lost: restore .env and the data from Duplicati's backups, start what ran
                                                     #   (--force: into a folder that already has apps' data)
./homelab uninstall              # take the homelab off this machine; the folder, data, and backups stay
./homelab uninstall --data       # ...and delete the apps' data too, and sign out of the tailnet (never the backups or the media drive)
./homelab uninstall --folder     # ...and the whole homelab folder, .env included (implies --data)
./homelab uninstall --backups    # ...and the backup folders on this machine (BACKUP_DESTINATION, KOPIA_REPOSITORY), never one in a cloud drive
./homelab uninstall --app        # ...and Homelab Wizard, its settings, and its downloads
./homelab uninstall --everything-else  # ...and every other container, image, volume, and network in the runtime, and the build cache
```

`uninstall` refuses `--folder` for a folder without `compose.yaml` and `.env.example`, a home folder, or a drive. A backup folder in a cloud drive's folder (or one named after a cloud drive: Proton Drive, Google Drive, My Drive, OneDrive, Dropbox, iCloud Drive, pCloud, MEGA, Nextcloud, Sync) is kept and named in the plan, as is one that holds the home folder, the homelab folder, or the media drive. `--backups` deletes only what the backups wrote: Duplicati's job folders (`secrets`, `databases`, …) and `duplicati-` files, and a Kopia repository (its folder, marked by `kopia.repository.f`, unless it is the top of a drive); anything else in a backup folder, such as the household's own files on a backup drive, stays and is named. `--folder` without `--backups` keeps the backups inside the homelab folder (`./backups`, `./backups-kopia` by default) and any media folder there, and deletes the rest. In a terminal, `--everything-else` asks for `delete everything` typed out, and `--folder` or `--backups` for `delete`; `--apply` (scripts, and the app, which asks for its own) goes ahead without.

```bash
./homelab custom add wiki --image ghcr.io/requarks/wiki:2 --port 3000 --volume /wiki/data
./homelab custom                 # your own apps
./homelab custom remove wiki     # take one out; its data stays
```

`custom add` writes the app into `stacks/custom/compose.yaml` (optional, on the shared network, on a free port, its folders under `data/appdata/<id>`) and validates the catalog, putting everything back on any problem. The custom stack is yours alone, like `.env`: git ignores it and the generated docs leave it out, so `git pull` keeps working. `--install` starts it straight away; `--env KEY=value` passes settings. A setting whose name says it's a password, key or token (`DB_PASSWORD`, `API_KEY`) is kept in `.env` as `OWN_<APP>_<SETTING>`, and the compose file only names it.

Stacks you make (All apps › *New stack*) are kept in `stacks/custom/stacks.yaml`, yours alone like the custom stack; `homelab bundles` lists them and `homelab install @<id>` installs one.

`adopt` is for apps that `status` lists as **elsewhere**. It stops the old container (and, by name, its helpers such as `moneymatter-db`), copies each folder or volume the old container used to where the homelab keeps it (matched by the path inside the container; shared folders like the media drive stay put), carries the generated secrets the copied data depends on (a database password) into `.env` without printing them, and starts the app. It refuses to overwrite a folder that has files or a volume that exists, and to copy PostgreSQL data across major versions. The old container is only stopped; the last line says how to go back.

`adopt --all` looks at every app of the Store already running on the machine, whatever its containers are called, and lists the ones that can move in whole. One that would leave something behind (a folder the homelab doesn't have, media kept elsewhere) stays, with the reason. `--apply` moves them one at a time and waits for each to start; one that doesn't is put back as it was. PostgreSQL 13 and later keeps its version. Containers that aren't in the Store are listed and left alone. In the app: Home › More… › **Move apps in**, or **Move in** on the Welcome screen.

## Compose, without changing folders

```bash
./homelab compose immich ps
./homelab compose paperless exec paperless document_exporter ../export
./homelab compose media down      # a whole category's project (homelab_media)
```

The first argument is an app, a category (`network`, `media`, `media-automation`, …), or a stack folder (`immich`, `paperless`, `budget-tracker`, `cloudflare`).

## Domain

```bash
./homelab domain setup --dry-run   # preview
./homelab domain setup             # proxy hosts, AdGuard rewrite, tunnel hostnames; removes the addresses it made for apps no longer installed
./homelab domain setup --ssl       # also the wildcard certificate (first time)
./homelab domain renew             # the certificate alone, once it is due; not due, it says so
./homelab domain repair --apply    # opens every running app's https address, and mends those that don't open
./homelab domain status            # also names addresses left from apps no longer installed
./homelab away on|off <app>        # a public app reached away from home through the tunnel, or (off) home only, nothing of it on the internet
./homelab domain resolver          # this machine finds every app by name, also with a VPN on (asks for the administrator's password once)
./homelab domain resolver --undo   # takes that back, and homelab's lines in the hosts file
```

`domain resolver` writes `/etc/resolver/<domain>` on macOS, a systemd-resolved drop-in (`/etc/systemd/resolved.conf.d/homelab-<domain>.conf`) on Linux, or a Name Resolution Policy Table rule on Windows, pointing at AdGuard Home on this machine's home-network address (`--ip` to name it). Outside a terminal it previews; `--apply` writes it. `--undo` removes it again (only what homelab wrote: a file it did not write, or a rule without its `homelab` comment, stays), and homelab's lines in the hosts file from `domain setup --dns hosts`; name the domain (`--undo old.example.org`) to take back one the homelab had before. `uninstall` leaves them, and says so.

Home mode (no domain), every app on the tailnet:

```bash
./homelab tailnet login            # sign Tailscale in through its page in the browser; no auth key needed
./homelab tailnet setup            # https://<TAILSCALE_HOST>:<port> for the running apps (signs in first when needed)
```

With `TAILNET_ADMIN_APPS=false`, the admin apps (the proxy, AdGuard Home, Duplicati, Dozzle) stay off the tailnet and open on this machine only.

Ad blocking (AdGuard Home), in either mode:

```bash
./homelab install @adblock         # AdGuard Home, and DNS on the tailnet address
./homelab adguard setup            # first-run wizard with a generated login; the tailnet DNS setting
./homelab adguard check            # where the devices find its DNS: addresses, its settings, a live lookup (read-only)
./homelab adguard accept           # after a move: the devices ask this machine's new address now
./homelab adguard restore          # the copy of its DNS settings from before a change (--apply puts it back)
./homelab adguard relay on         # this machine answers the house's DNS itself, for AdGuard Home on 127.0.0.1 (off: back); not on a Mac
./homelab adguard names tailnet    # with a domain: the apps' names lead to this machine's own Tailscale address (home: back)
```

The watchdog asks AdGuard Home at the address the household's devices use (this machine's home-network address), not only at `127.0.0.1`, and records that address in `data/adguard-dns.json` the first time it answers there. When the router hands this machine another address, Home and the phones say *Your Mac's network address changed from X to Y, so devices using AdGuard lost DNS*, and how to fix it for good: a DHCP reservation for the old address. It also keeps a copy of `AdGuardHome.yaml` (in its `conf/homelab-copies` folder, the last 10) whenever its DNS settings change, and alerts with what changed.

The household (Pocket ID accounts):

```bash
./homelab person add "Anna Smith" --email anna@example.com   # account, first sign-in link, welcome page
./homelab person add "Sam Lee" --email sam@example.com --apps jellyfin --until 7d   # a guest: their access ends by itself (12h, 2w, or a day: 2027-01-09)
./homelab person until sam 2w      # longer, sooner, or never (they stay)
./homelab person                   # who is in the household
./homelab person welcome anna      # a new sign-in link and welcome page
./homelab person password anna     # a new password in Jellyfin and Navidrome, on a fresh welcome page
./homelab person apps anna immich-server paperless mealie   # only these on their page and Homepage tab (--all: every app)
./homelab person share anna bills,budgets                    # what of the household's money Anna's phone shows, to look at (bills, subscriptions, budgets; none)
./homelab person remove anna       # sign-in off; their data stays in every app
```

Single sign-on with Pocket ID (needs a domain):

```bash
./homelab sso                      # which apps sign in with Pocket ID
./homelab sso setup                # connect the rest: their clients in Pocket ID, their settings
./homelab sso signin               # no passkey: where to make the first account, or a link that works once
```

## Phones

```bash
./homelab phone pair --name "My iPhone"   # a one-time code and the links to open on the phone (--can-change: it may make changes;
                                          #   --finances view|edit: it sees Finances, or changes them too)
./homelab phone pair --person anna        # Anna's own phone: Anna's apps, the Library to browse, and Finances only Anna can open
./homelab phone list                      # paired phones, what they may do, when last seen
./homelab phone allow <id>                # may start, stop, restart, and back up
./homelab phone read-only <id>
./homelab phone finances <id> view        # it sees Finances (edit: it may change them too; card: a wall screen's money card only; off: hidden again)
./homelab phone person <id> anna          # Anna's phone: only Anna's apps (homelab person apps) and Finances, apart from the household's; none: yours again
./homelab phone until <id> 7d             # its changes and Finances end in a week (12h, 2w); then it only looks. never: no end
./homelab phone remove <id>               # its token stops working
./homelab serve                           # the companion itself (the serve job runs it)
```

A household member's phone (`phone person`) sees only the apps they use, and starts or stops none. Its Finances are their own, in `data/members/<username>/` beside the household's, and of the household's money it shows only what `person share` names: bills in the next five weeks, subscriptions, budgets, with names, amounts and days, never an account, a balance or a transaction. Nothing else of the homelab answers it.

Finances go only to a phone paired with the https link (Tailscale, or `https://homelab.example.com` with a domain), never to one paired over plain home Wi-Fi, nor to a TV or wall screen in kiosk mode, whatever is picked for it.

`POST /finances/add` takes a purchase from an iPhone's Apple Pay Shortcut, by its own key (`FINANCES_TAP_SECRET` in `.env`, made in Finances › Transactions › Manage › Apple Pay), over https only; the key can only add one.

The companion also serves Finances' calendar feed, `/finances.ics?key=…`: the paydays and bills ahead for a phone's calendar to subscribe to, made in Finances › Pay › Paydays and money, with amounts or without. Like Finances on a phone it goes only over the https link, and only for the plan's key: a new link, or Turn it off, stops the old one at once.

## Finances

```bash
./homelab finances bank          # what your bank has that Finances doesn't, in counts; saves nothing
./homelab finances bank --apply  # brings it in, to review (by itself once a day, once From the bank is connected)
./homelab finances plaid         # the banks connected through Plaid, and how many of its 10 places are used
./homelab finances plaid connect # connect one, on Plaid's own page (PLAID_CLIENT_ID and PLAID_SECRET in .env first)
./homelab finances plaid reconnect "Example Bank"           # sign in again to one that asks for it (or Finances › Transactions › Reconnect your bank)
./homelab finances plaid disconnect "Example Bank" --apply  # stop reading it; its place doesn't come back
```

## Jobs

```bash
./homelab backup                   # preview; --apply to run
./homelab watchdog                 # the checks the watchdog job runs every 15 minutes
./homelab watchdog --now           # the same checks now (Home's Check now): clears what passes again; no new alert, no restart
./homelab outside                  # the stacks and containers run outside the homelab that it watches, checked now (docs/Monitoring.md)
./homelab outside watch "My router" 192.168.1.1   # alert when an address stops answering: a site, a port (nas.local:445) or a device
./homelab outside watch my-bot     # alert when that container stops; unwatch ends it
./homelab agent                    # the background agent itself, which runs the parts below (schedule install sets it up)
./homelab awake                    # hold off sleep while plugged in (the awake job runs it)
./homelab awake allow              # Linux: let the awake job hold off sleep (once, with the administrator's password); --undo takes it back
./homelab notify setup             # write grants for the alert topics
./homelab notify person Anna       # Anna's own Finances reminders, on a topic only Anna's phone reads (--apply)
./homelab notify test duplicati-alerts
./homelab notify off vikunja        # checked, but no alerts about it (on: alerts again)
./homelab notify snooze "crowdsec bouncer" 1h  # one check not alerted about for an hour (1d: a day; off: now); alerted then if it still fails
./homelab digest                   # the weekly summary; --send sends it now
./homelab schedule install         # the startup, backup, watchdog, awake, and serve jobs
./homelab schedule status
./homelab schedule remove          # take the jobs out again
./homelab quit                     # stop the homelab until the next login: the agent (still installed), the tray item, every app
./homelab resume                   # start what quit stopped; opening the app or the next login does it too
./homelab duplicati destination    # BACKUP_DESTINATION: "Homelab Backups" in Proton Drive, or a folder you name
./homelab duplicati setup          # create the Duplicati backup jobs (preview, then confirm)
./homelab duplicati run "Homelab Photos"   # one backup job, now; its files are checked again if they had failed a check
./homelab duplicati jobs           # each job's last and next run
./homelab kopia repository <folder>  # KOPIA_REPOSITORY: Kopia's second copy, never in Duplicati's folder; Kopia starts again there
./homelab second-copy              # the library's copy on another drive: how it is, or the drives and folders it could have
./homelab second-copy on Spare music tv   # copy those folders to that drive every night (off turns it off and leaves the copy)
./homelab second-copy run          # make it now; --let-go follows when many files are gone at once; stop ends one being made
./homelab backup-check             # Duplicati's own check of each backup (the agent runs it weekly, on Sundays)
./homelab restore                  # the nights each off-site backup can go back to; a night when nothing changed has none of its own; on a new computer it knows only its own backups: `homelab rebuild` brings back an older one's
./homelab restore check memos --night 2026-12-30   # can that app go back to that night? Its data, the copy of its database and its version are brought back to one side, checked, and removed; the app isn't touched. For Sonarr and the like, the library and downloads aren't part of a night
./homelab restore app memos --night 2026-12-30     # take it back to that night, its version too; asks first. The night is checked before the app is stopped, what it holds now is set aside (Backups › Each app › Set aside), and its updates are held. If it doesn't answer on that night's data, today's goes back. The wrong night: `homelab rollback memos --undo`. At this computer only; `homelab restore` names the apps it can't do yet. Not tried on a Mac yet
./homelab restore-test --auto      # Duplicati restores a sample of the job tested longest ago (--job "Homelab Photos" picks one); checked against the live files
./homelab restore-test --auto --engine kopia   # the same from Kopia's newest snapshot, when it is installed
./homelab restore-test recovery-staging/restore-test data/appdata
./homelab recovery-kit             # recovery-kit.html to print: where the backups and passphrases are, how to restore
./homelab export                   # the apps' data in open formats in export-<date>: tables as CSV, documents, albums; no passwords, tokens or keys
./homelab export --photos --to /Volumes/Drive/Export   # ...with the original photos, onto a drive with room
```

## Docs and checks

```bash
./homelab docs        # refresh the generated tables in docs/ and services/
./homelab docs --check   # fail if a generated table is out of date
./homelab validate    # compose metadata and docs (links, versions, lines left from a merge); CI runs this
make check            # gofmt, vet, tests, validate
```

## Global flags

| Flag | Does |
|---|---|
| `--apply` (or `-y`) | Go ahead without asking; needed outside a terminal (scheduled jobs, scripts) |
| `--json` | One JSON object per line (below) |
| `--root DIR` | The homelab folder, when not run from it (`HOMELAB_ROOT` does the same) |
| `--no-color` | Plain output |
| `--set KEY=value`, `--set-stdin` | For `install`, `plan`, and `up`: write a setting to `.env` first, never echoed |

## Driving the CLI from an app

The desktop app (and scripts) use `--json`: every line of output is one object, `{"schema": 1, "type": ..., "data": ...}`. `schema` changes only when a field a client may read is removed or changes meaning; new fields can appear at any time, so ignore the ones you do not know. The fields are the JSON types in `internal/api` (plus `setup.Step` and `install.Event`), and `internal/api/testdata/contract.json` is the list a test holds them to.

| Command | Lines |
| --- | --- |
| `homelab --json apps` | `catalog`: categories, apps (kind, dependencies, the `.env` inputs each needs), and presets (bundles like `@arr`, whole stacks like `stack:immich`) |
| `homelab --json plan <apps>` | `plan`: what would start, what was added as a dependency, skips, port and `.env` changes, problems |
| `homelab --json install <apps> --apply` | `plan`, then a `progress` pair (start, done) per step, then `done` with each started app's address; without `--apply`, `plan` then `preview` |
| `homelab --json status` | `status`: state, health, and address of every app |
| `homelab --json updates [pause\|resume] --apply` | `updates`: whether nightly updates are paused, and their schedule |
| `homelab --json setup` | `setup`: each first-time step with its state, detail, and the settings it needs |
| `homelab --json upgrade` | `upgrade`: the check only: changes waiting on GitHub, and whether the app or the settings changed |
| `homelab --json digest` | `digest`: the weekly summary's title, body, and what needs a look (`problems`) |
| `homelab --json duplicati jobs` | `jobs`: each backup job's last and next run |
| `homelab --json notes status` | `notes`: this Mac's Syncthing `device_id`, `pending_devices`, and each vault's `name`, `via` (`syncthing`, `livesync`), `state` (`up_to_date`, `syncing`, `device_offline`, `conflicts`, `not_running`), `devices`, `conflicts`, `address` and `two_syncs` |
| `homelab --json links` | `links`: `installed` (the homelab runs Decypharr), and its `links`: `reached` (with `problem` when not), `playing`, `broken`, `refetching`, `fetching`, `failed`, `checkOn`, `checkedAt`, `nextCheck`, `held`, `words` and `warn` |
| `homelab --json links file` | `links-file`: one round of filing Decypharr's grabs: `Asked`, `Filed`, `Waiting`, `GaveUp` |
| `homelab --json links best [--on \| --off \| --again \| --status]` | `links-best`: one round of looking for the best version of what's missing: `on`, `wanted`, `looked`, `sent`, `later`, `bettered` (the library's titles looked at for something better); `--again` has the next round look for all that is missing; `--on`, `--off`, `--again` and `--status` run no round and add `status`: `key` (Sign-in details has the TorBox key), `waiting` (`app`, `name`, `season`, `coming`, `next`, `why` it isn't there yet: `none`, `not-ready`, `refused`, `resting` or `no-answer`), `unreleased` (what nobody can have yet: `app`, `name`, `out`) and `done`, the last 20 that arrived (`app`, `name`, `season`, `quality`, `better`, `at`) |
| `homelab --json links space [--start all\|<ids> \| --stop]`, `links space empty --apply` | `links-best`, as `--status` says it: `status.space` has `shows` (`id`, `name`, `episodes`, `size`), `size`, `running`, `episodes`, `swapped`, `freed`, `stay` (no copy as good), `ended`, `stopped`, `why` it waits (`no-bin`, `no-drive` or `off`) and `bin` (`path`, `size`, `days`); absent until the drive was read |
| `homelab --json links check [--apply] [--max N]` | `links-check`: the check's `checkedAt`, `links`, `playing`, `broken`, `refetched`, `held` (why none was fetched again), and `gone` (their paths, when `links best` is on and renews them) |
| `homelab --json wire --apply` | `wiring` (the planned links), then a `link` line as each connection is made: `done`, `already`, `manual` (with what to do), or `failed` |

Longer jobs (`update`, `start`, `stop`, `restart`, `remove` across several projects, `fix`, `backup`, and `restore-test --auto`) report their steps as `step` lines, `{"n": 2, "total": 5, "text": "Updating vikunja"}`; in a terminal they read `[2/5] Updating vikunja`, and `HOMELAB_PROGRESS=json` writes them as JSON lines without the rest of `--json` (the desktop app sets it to show a progress bar). Any failure ends with an `error` line and exit code 1; a command that only previewed (no `--apply`) ends with a `preview` line. Form values go in with `--set KEY=value`, or `--set-stdin` (`KEY=value` lines) to keep secrets out of the process list; plans mark them secret and never print them. Go code can call the same engine directly: `internal/api` holds the JSON types and `install.ApplyWithProgress` reports the steps.

## First-time setup

```bash
./homelab setup                  # the bring-up as a checklist, each step checked live
```

`./homelab doctor` also checks the network: the home-network address (a VPN's tunnel or a container bridge is never taken for it), whether a VPN carries all traffic (other devices may then not reach the homelab), whether this machine uses the home DNS, how much of the runtime's memory the containers use, the free space on each disk the homelab writes to (with what the runtime keeps in images, volumes, and build cache), and, with `smartctl` installed, each drive's own health report. With CrowdSec and the proxy running, it also says when the proxy's bouncer last pulled CrowdSec's decisions (bans are only enforced while it does).

Each step says what is missing, which `.env` settings it needs, and the command that does it. The app's Setup screen shows the same checklist with buttons, and its Settings screen edits `.env`.

## Rules of thumb

- Without `--apply`, a command only previews. In a terminal it asks first.
- If an output looks wrong, stop and read it before applying anything.
- Never `docker volume prune` or `docker system prune --volumes`: databases live in volumes.
