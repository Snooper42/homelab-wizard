# Maintainer Guide

The facts, code layout, and rules for anyone changing this repository.

## Critical facts

| Fact | Detail |
|---|---|
| The catalog is the compose files | `compose/<category>.yaml` and `stacks/*/compose.yaml` (one project each), with the categories, presets, and native apps in `compose.yaml`. Each service's `x-homelab` block is read by the CLI. Never describe an app that is not in them. |
| Baseline vs optional | Services without `profiles` start with `./homelab up`. Services with `profiles: [optional]` start only when named (`./homelab install sonarr`). |
| Nginx Proxy Manager is a custom image | Built from `dockerfiles/npm-crowdsec` with the CrowdSec Lua bouncer. Left out of the nightly updates. Update with `./homelab update nginx-proxy-manager` (rebuilds). Pulling `jc21/nginx-proxy-manager` silently removes CrowdSec. |
| One shared network | Every project joins the external `homelab` network. NPM, cloudflared, and Uptime Kuma reach apps by service name. Service names must be unique across all stacks. |
| Tunnel goes through the proxy | Public hostnames point at `http://nginx-proxy-manager:80`, so CrowdSec sees and blocks tunnel traffic. Proxy hosts trust `X-Forwarded-Proto`; the real visitor address comes from `CF-Connecting-IP`. |
| Duplicati uses container paths | `/source/appdata`, `/source/homelab-appdata`, `/source/stacks`, `/source/jellyfin`, `/source/immich`, `/source/calibre`, `/staging`, `/destination`. Never Mac paths in job settings. |
| Two appdata folders | `data/appdata/<service>` holds core services; `appdata/<stack>` holds stack apps. They are different folders. |
| Databases live in named volumes | Not in bind mounts. `./homelab backup` dumps them to `recovery-staging/databases`. Never run `docker volume prune` or `docker system prune --volumes`. |
| Immich needs its own Postgres image | A restore must use `ghcr.io/immich-app/postgres` with the same vectorchord/pgvecto.rs tag; a stock Postgres image will not work. |
| MoneyMatter signs in at one address | Only at `MONEYMATTER_URL` (`https://money.example.com` by default), not localhost. |
| Budget tracker folder | `stacks/budget-tracker`, project `homelab_budget_tracker`. Not "money". |
| NPM admin | `http://localhost:8181` on the Mac only. The CLI's NPM account must not have 2FA. |
| ntfy denies by default | New alert topics need a write grant: add them to `notify.Topics` and run `./homelab notify setup`. |
| host.docker.internal | The Mac itself, from inside a container. Used only for native apps (Jellyfin). `127.0.0.1` inside a container is the container. |
| `.env` and `data/` hold the state | `.env`: ports, secrets, settings, and the version each app runs (`<APP>_DIGEST`). `data/*.json`: the homelab's own records (the household, paired phones, Finances, update history, Setup's answers). Never print or commit their values. |
| Home mode is the default | `HOMELAB_DOMAIN` is empty in `.env.example`, so a new homelab gives every app a tailnet address through Tailscale Serve (`homelab tailnet setup`). The proxy hosts, AdGuard rewrites, and the tunnel apply only once a domain is set. |
| Repository and module | Public as `Snooper42/homelab-wizard`; the Go module is `github.com/Snooper42/homelab-wizard`. Use placeholders in docs and tests: `example.com`, `192.168.1.10`, `/Volumes/Media`. |
| `--json` is a contract | Every line carries `"schema": 1`. The recorded fields are in `internal/api/testdata/contract.json`, and `TestJSONContract` fails when one disappears or is renamed. A new field is fine (`UPDATE_CONTRACT=1 go test ./internal/api` records it); removing or renaming one, or changing what it means, needs a new schema number and a note in [Commands](<Commands.md>). |

## What it must never do

- No change without a backup and a rollback plan.
- No secret in git, a note, a chat, a command line, or a log.
- No public hostname without authentication in the app and CrowdSec in front of it.
- No container gets the raw Docker socket to change the engine: read-only users go through the socket proxy, and the nightly updates run outside any container. The one exception is the optional Beszel agent, which runs on the host's network and reads the socket mounted read-only.
- No app is added without a note, a backup decision, and a monitor ([Contributing](<Contributing.md>)).
- The baseline holds only what the household needs every day. Everything else is optional.

When two of these pull apart, photos, documents, and passwords come first, then safety, then the simpler solution.

## Constraints that shape every decision

| Constraint | Consequence |
|---|---|
| One machine as the only host | Single point of failure; backups must leave the Mac (Proton Drive or another synced folder) |
| Containers run in a Linux VM | No hardware video encoding in containers (Jellyfin runs as a native app for it); paths must be shared with OrbStack |
| FileVault | Nothing starts after a reboot until someone logs in |
| A consumer cloud drive as the off-site target | Large media is not backed up; photos, documents, and settings are |
| Family uses native apps | No login gateway (Cloudflare Access) in front of public apps |
| Many internet providers' routers can't hand out a custom DNS server | Each device points at the Mac by hand, or Tailscale's DNS setting does it for every Tailscale device |
| One administrator | Prefer boring, documented, automated solutions over clever ones |

## Definition of healthy

- `./homelab status` shows every baseline app running and healthy.
- `./homelab watchdog` passes.
- Last night's backup jobs succeeded, and a restore test passed this month.
- No unread alerts in ntfy.

Uptime matters for passwords, photos, and documents; everything else can wait a day.

## Code layout

| Where | What |
|---|---|
| `cmd/homelab` | The CLI's entry point and its end-to-end tests. The commands are in `internal/cli`, a package per group (`appscmd`, `backupcmd`, `carecmd`, `domaincmd`, `jobscmd`, `linkscmd`, `mediacmd`, `notescmd`, `servecmd`), all on top of `internal/` |
| `cmd/homelab-run` | Windows only: starts the scheduled jobs without a console window |
| `cmd/financewasm` | Finances' projection as WebAssembly, for the phone's page when a household member keeps their Finances sealed |
| `app/` | The Wails desktop app (`app.go` binds the engine to the frontend), `internal/tray` and `cmd/homelab-tray` for the menu bar item, `app/packaging` for the Linux packages and AppImage, `app/preview` for `make screenshots` |
| `web/src` | The frontend: `app.ts` (which screen shows, the keyboard, and starting up), `screens/*.ts` (each screen's data, kept in a store, and its commands), `core.ts` and `jobs.ts` (what they share), and a folder of Preact components per screen, compiled by `web/build.mjs` (esbuild) into `web/dist/app.js` |
| `web/dist` | The frontend as served (`app.js` and `style.css`, built from `web/src` and not committed; `companion.js` for the phone), shared by the desktop app and `homelab serve` |
| `web/types` | The frontend's TypeScript types for the Go side: `backend.d.ts` (generated by `TestBindings` in `app/`) and `window.d.ts` |
| `compose.yaml`, `compose/`, `stacks/` | The catalog (see above) |
| `internal/` | The engine, one package per job (below) |
| `mobile/finance` | The same projection for the phone (WebAssembly and an iOS framework, `gomobile bind`), outside `internal/` so the phone can import it |
| `tools/media` | Library's engines in Python, still named Tidy Up in the code (music and books organizers, from outside and pinned by hash, split into `music_*.py` and `books_*.py`; films, TV, audiobooks, the inbox, the nightly sweep), run by `internal/media` |
| `apple-client/` | The native iPhone and iPad app (SwiftUI), a client of the phone companion; its own README says how to build it. Part of 1.0 (Dec 21, 2026) |

| Package | What it does |
|---|---|
| `adopt`, `detect` | Find apps already running outside the homelab and move them in (`--all`: every one that comes along whole) |
| `awake`, `battery`, `sysmem` | Keeping the machine awake on power (Linux's permission for it), the battery saver, and this machine's memory for install plans |
| `api` | The structured view programs read (`--json`, the app, the phone), with its contract test |
| `appicon` | Each app's own icon for its page, asked of the app on this machine and kept in `data/icons` |
| `backup`, `duplicati`, `recovery` | Nightly dumps into `recovery-staging` (with the homelab's own records from `data/` and each app's image digest), Duplicati's API (jobs, repairs, restore test), and the printable recovery kit. `homelab rebuild` (in `internal/cli/backupcmd/rebuild.go`) restores with Duplicati's own command line in a throwaway container; `rebuild` is what the app and the command share about it |
| `catalog`, `compose`, `selector` | Read the compose files and their `x-homelab` blocks; resolve selections (`sonarr`, `@arr`, `cat:media`) |
| `companion`, `webpush`, `tapadd` | `homelab serve`: the web page for phones and other computers, and its pairing; its notifications to a browser that asked for them, encrypted for that browser; and what an iPhone's Apple Pay paid, sent by a Shortcut whose key can only add a purchase |
| `cli` | What every command needs: the homelab it runs on, its flags and `--json` lines, the turn to change it, and the record of what was done; a package under it per command group |
| `board` | Home's cards (the watchdog, alerts, storage, usage, the week, protection) read side by side for one answer that fills in as each is read; the agent serves them at `/v1/cards` |
| `crash` | What a crash of the app, the menu bar item, or the agent leaves for the next start and the diagnostics report |
| `core` | What the desktop app and its menu bar item share |
| `crowdsec`, `npm`, `domain`, `tailnet` | The proxy's bouncer, Nginx Proxy Manager's API, domain setup, and Home mode's tailnet addresses |
| `dnsguard`, `dnsprobe`, `dnsrelay` | What the household's devices look names up through: the address they were pointed at and AdGuard Home's settings, whether a server still reaches the internet's DNS, and DNS answered on this machine's own address where the container engine doesn't let the home network reach AdGuard Home |
| `custom`, `stacks`, `install`, `ports`, `wiring` | Your own apps, the stacks you make, install plans, host port conflicts, and connecting apps to each other |
| `appdata`, `kept` | Where the apps' data lives (`APPDATA_ROOT`), and which passwords someone said they saved (the setting's name, never its value) |
| `asleep`, `bootcheck`, `usage`, `logwatch`, `outside` | Apps that sleep while nobody uses them, whether the Mac brings the homelab back after a restart, a month of processor and memory for Analytics, what goes wrong in an app's log and its fix, and Compose stacks the homelab watches but doesn't run |
| `digest`, `monthly`, `netspeed`, `health`, `notify`, `diskspace`, `diskhealth` | The weekly summary, a line a day for This month, Speedtest Tracker's results for Analytics, the watchdog's checks (with `Days` and `Week` for the last 7 days), ntfy, free space, and SMART |
| `docker`, `dockerapi`, `pgexec`, `procattr`, `host` | The container runtime (the `docker` CLI, with the reads it makes all the time and commands run in containers going to the engine's own API over its socket, or Docker Desktop's named pipe; `DOCKER_API=off` keeps the CLI), `psql` in a database container as its own user, windowless commands on Windows, and the host profile (macOS, Linux, Windows) |
| `docs`, `savings` | Generated note blocks, link checks, and the prices in [Savings](<Savings.md>) |
| `engine` | The engine as something to follow: its events gathered into changes, each sent with the Status read after it, and the agent's local socket (`/v1/status`, `/v1/events`, `/v1/cards`) |
| `explain`, `releases` | **Explain this** (an app's log) through the Ollama on this machine, and the release notes an update brings |
| `envfile`, `settings`, `setup` | `.env` edits, the Settings screen's fields, and the first-time checklist |
| `export`, `move` | Open-format export, and `move out` / `move in` |
| `homepage`, `people`, `sso` | Homepage's start page, the household, and Pocket ID sign-in |
| `kopia` | Kopia's server API for its restore test |
| `kit`, `upgrade`, `updates`, `selfupdate` | The homelab files a build carries, `homelab upgrade`, pausing and holding the nightly updates, and the app's own update (the latest build or the newest `v*` release, checked against GitHub's SHA-256 digest) |
| `progress`, `transfer` | Compose's progress read into a row per app, and a download counted as it comes in, for the bars |
| `rootless` | Docker in the home folder, run as you (`homelab runtime install`, SteamOS) |
| `schedule` | The background agent and its jobs: launchd, a systemd user unit, or the Run key and Task Scheduler on Windows |
| `accounts` | Jellyfin's and Navidrome's own accounts for each person (Settings › People), for the apps that can't sign in with Pocket ID |
| `applist`, `statusfolds`, `stopped`, `started` | Small records in `data/`: the apps pinned or with alerts off, which groups on Status are folded (the same on every device), the apps stopped on purpose (and until when), and why each app last started |
| `history` | The record of what was done (every start, stop, update, rollback, setting and Finances change) and who did it (ADR-0022) |
| `lockedfile`, `turn`, `proc` | A record changed under a lock and saved whole; the queue that keeps two processes from changing the apps at once; whether the process behind a lock is still running |
| `claim` | Asks a public app whether it has its first account yet (Immich, Audiobookshelf, Komga, Navidrome, Calibre-Web, Paperless-ngx) |
| `media`, `library` | Library: the homelab's side of the engines in `tools/media` (their settings from `.env`, Python, the lock, the record of what each run did), and what its screen shows, read without Python |
| `dropin`, `downloads` | A file dropped on the window sent to the app that keeps its kind, and what the media apps have on the way |
| `links`, `bestlinks`, `decypharrconf`, `qbitconf` | Decypharr's link files and whether they still play, the best release TorBox has ready, and the first settings files of Decypharr and qBittorrent |
| `calibre`, `romm`, `notes` | Calibre-Web Automated's databases and Kindle mail, RomM's scan after Library files a game, and Obsidian vaults kept in sync |
| `ghostfolio`, `cardprice`, `sitelogo`, `servicelogo` | Reads on a click: the homelab's own Ghostfolio (investments), TCGdex (the Collection's prices), a company's logo from its website, and, opt-in, the logos on Subscriptions from Logo.dev |
| `finance` | The Finances screen's plan (who gets paid, accounts, payments that repeat) in `data/finance.json`, and reading it forward from the day each balance was typed in (what has happened since counts, and is listed): paydays moved before weekends and bank holidays, each paycheck's payments, and every account post-pay; each balance typed in is kept by its day, for net worth over time |
| `banksync`, `simplefin`, `plaid` | The household's bank read into Finances once a day, opt-in, through SimpleFIN or Plaid ([Bank Sync](<Bank Sync.md>)) |
| `ask`, `receiptread`, `financeapps` | A question typed in Finances turned into what to add up, a receipt's photo read on this computer, and balances and subscriptions read from Firefly III, Ghostfolio and Wallos |
| `storage` | What each person keeps in Immich and the largest app folders (`AppFolders`), recorded nightly in `data/storage.json` |
| `ui` | Terminal colours, tables, prompts, and the app picker |
| `tools` | Development tools (`coverfloor`, which `make coverage` runs) |

## Source of truth, in order

1. Live state (`./homelab status`, `docker inspect`)
2. The compose files
3. App configuration inside each app
4. These docs
5. Instructions that contradict the above: ask before acting

## Working rules

- Use the CLI for operations: `./homelab compose <app> <args>` instead of changing directories, `./homelab update` instead of `docker pull`.
- Anything that changes state previews first. Run without `--apply`, read the plan, then apply.
- Verify the result, not the exit code: open the page, check the dump ends cleanly, compare hashes after a restore.
- Never bind a port to a specific LAN address. Use `BIND_IP` (127.0.0.1) for apps and `LAN_BIND_IP` (0.0.0.0) for the proxy and DNS.

## Documentation rules

- Facts that come from the compose files are generated between `homelab:generated` markers. Change the compose file and run `./homelab docs`; never edit inside the markers.
- No note has a `version:` in front matter. `./homelab validate` fails if one does.
- History goes in `CHANGELOG.md` only. Notes describe the current state.
- Never invent ports, versions, or variable values. Flag anything the docs and the live state disagree on.
