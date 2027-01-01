# Storage

## Repository layout

```text
~/Homelab/
├── compose.yaml                 the catalog: categories, presets, native apps
├── compose/<category>.yaml      homelab_<category>: the single-container apps, one project each
├── stacks/
│   ├── cloudflare/compose.yaml  homelab_cloudflare
│   ├── immich/compose.yaml      homelab_immich
│   ├── paperless/compose.yaml   homelab_paperless
│   ├── budget-tracker/compose.yaml  homelab_budget_tracker (MoneyMatter)
│   ├── karakeep/, romm/, ghostfolio/, docmost/, dawarich/, beszel/,
│   │   firefly-iii/, frigate/, linkwarden/, nextcloud/, tandoor/   one project each
│   └── custom/compose.yaml      your own apps (homelab custom add; not in git)
├── dockerfiles/npm-crowdsec/    the custom proxy image
├── config/crowdsec/             CrowdSec log acquisition
├── cmd/, internal/              the CLI's Go source
├── homelab                      runs the CLI, building it when the source changed
├── docs/, services/             this knowledge base
│
├── .env                         settings and secrets (not in git)
├── bin/                         the built CLI (not in git)
├── data/appdata/<service>/      core service data (not in git; APPDATA_ROOT can put it elsewhere)
├── data/                        the homelab's own records (below; not in git)
├── appdata/<stack>/             stack data, e.g. Paperless documents (not in git)
├── recovery-staging/            dumps, archives, .env copy, restores (not in git)
├── backups/                     default Duplicati destination until set to Proton Drive (not in git)
├── recovery-kit.html            homelab recovery-kit: the printable page (no secrets)
├── export-<date>/               homelab export: the data in open formats
└── scripts/logs/                the jobs' logs and state files (not in git)
```

## The homelab's own records

| File | Written by | Holds |
|---|---|---|
| `data/backup-nights.json` | the nightly backup | Each of the last fourteen nights, each app's result: copied, failed, stopped, outside the homelab, or no database yet; Backups shows them |
| `data/storage.json` | the nightly backup | Photos per person (Immich, read from its database) and the size of each app folder in `data/appdata` and `appdata`, largest first; Settings › **Storage** and Home › **Analytics** show them |
| `data/second-copy.json` | Backups › **Second copy**, the agent | Which drive and folders the library's second copy has, how the last one went, and how far one being made is. Deleting it turns the copy off; what was copied stays on its drive |
| `data/growth.json` | the nightly backup | Each app folder's and each library's size, one reading a day for two weeks, for what grew this week (Home's *getting full*, the Sunday summary). Safe to delete: it starts again |
| `data/days.json` | the nightly backup | One line a day for a year and a month, in counts alone: checks passed, minutes each was down, apps copied, updated, put back and restarted. Home › Analytics › **This month** adds them up. Deleted, it starts again from the last two weeks |
| `data/disk-filling.json` | the watchdog | The disks already said to be getting full, so each is said once. Safe to delete: each is said once more |
| `data/updates.json` | the watchdog, `homelab rollback` | The image each app ran before its update, kept a week (`homelab-rollback/<app>:previous`); its data from just before is in `recovery-staging/before-update` |
| `data/image-check.json` | **Update apps**, once a day | The project's daily list of critical security holes in the catalog's images, as last fetched and proven, to say which an update closes. Safe to delete: it is fetched again |
| `data/people.json`, `data/people/<name>.html` | `homelab person` | The household, with when a guest's access ends and which accounts the homelab made for each person, and their welcome pages |
| `data/sso/<app>.env` | `homelab sso setup` | An app's Pocket ID sign-in settings |
| `data/phones.json` | `homelab phone` | Paired phones, with what each may do (make changes, see or change Finances) |
| `data/members/<username>/data/` | a household member's phone | Their own Finances, apart from the household's: `finance.json`, `finance-ledger.json` and `finance-receipts/` while plain; once they keep them private ([Private Finances](<Private Finances.md>)), only `finance.sealed` (one locked file the computer can't open, 0600) and their receipts locked as `finance-receipts/<hash>.sealed`. In the nightly backup of the homelab's records |
| `data/finance-tap.json` | the iPhone's Apple Pay Shortcut | When it last got through and last added a purchase, and why its last try failed: no shop, card or amount. Safe to delete |
| `data/finance-card-prices.json` | Finances › Collection's **Update prices** | Each card's price on each day it was read (TCGplayer's, from TCGdex), a year and a month at most, by the card's id: its page's chart. A card removed takes its prices with it |
| `data/finance-cards/` | Finances › Collection (a card's form, on the computer or a phone allowed to change Finances) | Each card's picture, by its content's name: a photo of your own made small on the device it was picked on. One no card uses goes a day after the plan is next saved |
| `data/phone-sent/` | Send to my phone (an app's row menu, ⌘K) | A page sent to one paired phone, a small file each, until the phone companion passes it on (within a second) and removes it; one left over two minutes is dropped. Safe to delete |
| `data/finance.json` | Finances (the app, and phones allowed to change them) | The household's money plan: who gets paid, the accounts with each balance typed in kept by its day (for net worth over time), the payments that repeat, the currency and bank holidays |
| `data/homelab-rebuild.json` | `homelab rebuild` | Which backup folder a rebuild restores from, and once every file is back, while it runs, so running it again carries on; `homelab-rebuild-done.json` once it is done |
| `data/icons/<app>` | the app's page | The app's own icon (its home screen icon or favicon, asked of the app on this machine once a week; empty when it has none) |
| `data/links-player.json` | `homelab links stream --move`, Decypharr's page › **Try one film** | How each link the homelab plays itself read at Decypharr, without its signature, so it can go back. In every nightly copy. Lost, the way back is asked of Decypharr's own link files instead, while it still has the release |
| `data/links-moving.json` | `homelab links stream --move-all` | Whether links are moving to the homelab's own player, how many went, and why it stopped. Safe to delete: no more go |
| `data/upcoming.json` | Library › Requests, **Coming up** | What comes out next, as last read: titles, days and poster addresses. Safe to delete: it is read again within the hour |
| `data/setup.json` | Setup | Steps marked done by hand |
| `data/alerts-off.json` | `homelab notify off\|on <app>` (an app's page › **Tell me if it stops**, or a phone) | The apps the watchdog still checks and shows on Home but does not alert about. It used to be `ALERTS_OFF` in `.env`: the first install or `homelab notify` after an upgrade moves it here and takes the key out |
| `data/home-only.json` | `homelab away off\|on <app>` (an app's page › **Reach it away from home**, or a phone); a new install of a public app adds it | The public apps kept off the internet: Set up the domain leaves them out of the tunnel and Cloudflare's DNS, and `homelab away off` removes the tunnel rule and DNS record the homelab made for one. Never a `.env` key |
| `data/removed.json` | `homelab remove <app>` (an app's page › **Remove**) | The standard apps taken out on purpose: nothing calls them missing or starts them again. Installing or starting one takes it off |
| `data/alerts-snoozed.json` | `homelab notify snooze <check> 1h\|1d\|off`, or Settings › Alerts › **Snooze…** beside a failing check | Each snoozed check and when it wakes: the watchdog still checks it but does not alert about it until then, and alerts then if it still fails. Safe to delete (every check alerts again) |
| `data/alerts-choices.json` | Settings › Alerts | What was chosen for each kind of alert, the daily summary's hour and a pause. Safe to delete (every alert comes, at once, everywhere) |
| `data/alerts-summary.json` | An alert whose kind waits for the daily summary | Its title and first line until the summary is sent, never an amount of money; the newest 100 |
| `data/alerts-unsent.json` | An alert ntfy couldn’t take; the watchdog sends it once ntfy answers, within 12 hours, and removes the file |
| `data/signups-open.json` | `homelab signups open`: until when Vaultwarden takes new accounts; removed once it runs with them closed |
| `data/media-health.json` | Library's pass | Which of the media apps' health problems were seen, since when, and which were said (arr item 4). Safe to delete: each problem still there is said once more |
| `data/pinned.json` | `homelab pin\|unpin <app>` (a row's right-click › **Pin to the top**, or a phone) | The apps under **Pinned** on Home and of the menu bar's Open an app, in the order pinned. It used to be `APPS_PINNED` in `.env`: the first install or `homelab pin` after an upgrade moves it here and takes the key out |
| `data/sleep.json`, `data/sleep-off.json` | `homelab sleep on\|off <app>`, an app's page | The apps let sleep, and those kept running (ISSUE-0151) |
| `data/watched.json` | `homelab outside watch\|unwatch <container>` (Home › Your own apps › *Alerts*, or a phone) | The containers that aren't the homelab's which the watchdog checks and alerts about |
| `data/addresses.json`, `data/addresses-seen.json` | `homelab outside watch <name> <address>` (Home › Your own apps › **Watch an address**, or a phone); each watchdog run | The addresses of your own it asks, and how each was at its last check |
| `data/savings-history.json` | the nightly backup | The yearly savings over time |
| `data/usage-history.json` | the agent, every 5 minutes | What the apps took from the processor and memory, in all and each app's own, and when the nightly jobs started, for the last 31 days (1 to 2 MB); Analytics draws its Day, Week and Month from it |
| `data/upgrade/` | `homelab upgrade` | Where the folder was before the last upgrade (`previous.json`; for a folder the app made, a copy of its files), for `upgrade --back`; `unfinished` until the apps have started on the new files, so the next `upgrade` carries on |
| `data/homelab-move.json` | `homelab move in` | Where the bundle came from and what ran there, until the move is done; `homelab-move-started.json` while its files are being unpacked |
| `data/appdata/tailscale/serve.json` | `homelab tailnet setup` | Home mode: the app addresses Tailscale Serve answers |
| `scripts/logs/watchdog-state.json` | the watchdog | Its last run, failing checks, and per-check pass and run counts and outages for each of the last 14 days (`days`, `outages`) |
| `scripts/logs/restore-test.json` | `homelab restore-test` | The last 24 restore tests |
| `scripts/logs/digest.json` | the nightly backup | When the weekly summary was last sent |
| `scripts/logs/<part>.log`, `<part>.1.log` | the background agent | Each part's output (the watchdog, the backup, startup, …); at 5 MB the older half moves to `<part>.1.log`, replacing the one before |
| `scripts/logs/crash-<date>.log` | the app, the menu bar item, the background agent | What a part was doing when it stopped unexpectedly, a file a day; kept 90 days |
| `scripts/logs/media/<kind>-<action>-<time>.jsonl`, `background.log` | Library | Each job's events, a file a job (kept 30 days); the jobs run in the background write `background.log`, which at 5 MB moves its older half to `background.1.log` |
| `data/media-trash.jsonl` | Library's jobs | What each run put in the Trash, for **Undo**. A line stays while Library still offers Undo for its run (Recent activity, or an action's last run), and at least a week |

The nightly backup copies the `.json` files here, `data/people`, and `data/sso` into `recovery-staging/secrets/data`, which the Homelab Secrets job takes off-site with `.env`; the rest of `data/` is in `data/appdata` (the AppData job) or rebuilt by itself.

Keep the repository at `~/Homelab`. Inside `~/Desktop`, `~/Documents`, `~/Downloads`, or a cloud-synced folder, macOS privacy controls and file syncing interfere with containers (`./homelab doctor` warns).

## Keeping the disks from filling

Each part has its own setting in Settings › Storage, on unless switched off ([Environment](<Environment.md#storage>)):

- **Getting full** (`DISK_WARN_PERCENT`, 15): Home's yellow, and one alert, when a disk is down to that percent free ([Monitoring](<Monitoring.md>)).
- **The weekly clean** (`DISK_CLEANUP`): with the nightly backup, once a week, Docker's build cache, images no tag points to, images of apps no longer installed and the older versions of apps still installed (only when no container uses them, by ID or by name, no app's compose file names them now, the newest backup didn't run them, no `homelab-rollback/` name keeps them for an undo, and the app wasn't removed, updated or rolled back this past week), and Library's logs (`scripts/logs/media`) older than a week of runs that changed nothing (a status or preview, or a collect, scan or dedupe that found nothing; one that warned or failed stays its 30 days). Recent activity says what it freed. It never touches anyone's files, a Trash or `$RECYCLE.BIN`, a backup, or a volume.
- **Downloads stop before the drive fills** (`IMPORT_MIN_FREE_GB`, 50): Connect apps sets Sonarr's, Radarr's and Lidarr's *Minimum Free Space* when importing (Settings › Media Management in each).
- **What grew** (`DIGEST_GROWTH`): the Sunday summary names the folders that grew most.

## recovery-staging

| Folder | Written by | Read by |
|---|---|---|
| `databases/<service>/` | `homelab backup` (gzipped `pg_dumpall`, newest 7) | Homelab Databases job (`/staging/databases`) |
| `volumes/<volume>/` | `homelab backup` (tar.gz, newest 7) | Homelab Databases job (`/staging/volumes`) |
| `secrets/homelab.env` | `homelab backup` (copy of `.env`, mode 0600) | Homelab Secrets job (`/staging/secrets`) |
| `secrets/data/` | `homelab backup` (the homelab's own records from `data/`, mode 0600) | Homelab Secrets job (`/staging/secrets`) |
| `restore/`, `restore-test/` | Duplicati restores | You, and `homelab restore-test` |
| `before-update/<app>/<time>/` | `homelab update`, just before an app moves to a newer image: a tar.gz of each folder in the homelab folder and named volume it writes to (up to `UPDATE_COPY_LIMIT` each), its databases' dumps, and `copy.json` saying what is in it. The newest per app, for a week | `homelab rollback` |
| `rolled-back/<app>/<time>/` | `homelab rollback`: the app's data as it was when its copy was put back, and its databases' dumps. Never deleted by the homelab | You |

## Named volumes

Databases and caches use named volumes inside the container runtime (OrbStack's VM on a Mac): faster than bind mounts on macOS, and safe from Finder and Spotlight. Their contents reach backups only through `homelab backup`.

`homelab validate` checks that every named volume is a database's (its service marked `dump`), listed under `archive`, or listed under `rebuilds` (the app makes it again by itself), so none is left out of the backup without anyone saying so.

| Volume | Holds | Backed up |
|---|---|---|
| `homelab_immich_immich-pgdata` | Immich database | Daily dump |
| `homelab_immich_immich-model-cache` | Machine-learning models | No (downloaded again) |
| `homelab_paperless_paperless-pgdata` | Paperless database | Daily dump |
| `homelab_paperless_paperless-redisdata` | Paperless task queue | No |
| `homelab_budget_tracker_moneymatter-db` | MoneyMatter database | Daily dump |
| `homelab_budget_tracker_moneymatter-attachments` | MoneyMatter attachments | Daily archive |
| `homelab_budget_tracker_moneymatter-redis`, `-rates` | Cache, exchange rates | No (rebuilt) |
| `homelab_karakeep_karakeep-meilisearch` | Karakeep's search index | No (rebuilds itself) |
| `homelab_linkwarden_linkwarden-meilisearch` | Linkwarden's search index | No (rebuilds itself) |
| `homelab_firefly_iii_firefly-iii-upload` | Firefly III's uploaded attachments | Daily archive |
| `homelab_tandoor_tandoor-static` | Tandoor's built static files | No (rebuilt at start) |
| `homelab_<stack>_<app>-pgdata` (RomM, Ghostfolio, Docmost, Dawarich, Firefly III, Linkwarden, Nextcloud, Tandoor) | Each optional stack's database | Daily dump |
| `homelab_romm_romm-redis`, `homelab_dawarich_dawarich-public` | Cache, generated files | No |
| `homelab_core_npm-logs` | Proxy logs, shared with CrowdSec (kept its `homelab_core` name after the category split) | No |
| `homelab_core_adguard-work` | AdGuard query log and statistics | No |

Never run `docker volume prune` or `docker system prune --volumes`.

## Media drive

`/Volumes/Media`, an external drive.

| Folder | Used by |
|---|---|
| `music` | Navidrome (read-only, same path inside the container), Lidarr, beets |
| `audiobooks`, `podcasts` | Audiobookshelf |
| `Books` | Calibre-Web (the Calibre library), Kavita, LazyLibrarian |
| `comics` | Komga, Kavita (read-only) |
| `movies`, `tv` | Jellyfin, Radarr, Sonarr, Bazarr |
| `photos` | Immich (`IMMICH_UPLOAD_LOCATION`) |
| `downloads` | qBittorrent and the *arr apps; beets imports music from it |

The startup job waits up to 15 minutes for the drive. Photos and the Calibre library are backed up by their own Duplicati jobs; other media is not (see [Backups](<Backups.md>)).

## Duplicati paths

Jobs always use container paths. The full mapping is in [Backups](<Backups.md>).

## Native app data

| App | Folder | Backed up |
|---|---|---|
| Jellyfin | `JELLYFIN_DATA_DIR` (default `~/.local/share/jellyfin`) | Homelab Jellyfin job |
