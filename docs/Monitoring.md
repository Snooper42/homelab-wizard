# Monitoring

Three layers: the watchdog checks every app every 15 minutes (and an outside heartbeat notices if the watchdog itself stops), Uptime Kuma adds history and a dashboard, and CrowdSec watches who is knocking. All alerts arrive through ntfy, and on this machine's screen.

## In the app

The **Home** screen is the everyday view; nothing below needs Terminal.

| Where | What it tells you |
|---|---|
| Home's apps, and an app's page | Each app's state, as it changes. A running app whose page on this machine does not answer shows *Not answering* with why (*HTTP 502*, *nothing answers on its port*, *no answer in time*): Home asks each running app's address whenever it loads, as the watchdog does every 15 minutes, past an app's first 90 seconds. An app whose settings (`.env`, or its compose file after an upgrade) changed since its container was made shows *settings changed*: it still runs the old ones until **Fix it**, or **Restart** on its page, recreates it; Compose's own configuration hash says so. An app's page has its week: the share of the watchdog's checks it passed, day by day |
| Home's cards | How many apps run and what needs a look, last night's copies, and the room on this computer. **Needs a look** opens to what failed and its fix; the small reload icon beside **Find an app** runs the watchdog's checks at once |
| Home › **Analytics** | Processor, memory, and drives, and what each app uses, with each one's own screen for the day, week, and month. While memory is nearly full, the biggest apps each have **Stop** |
| An app's page › **Problems** | What its log says is wrong, in plain words, with the way to fix it ([Problems in the logs](#problems-in-the-logs)). CrowdSec's and the proxy's pages say whether bans are enforced |
| Settings › **Alerts** | Which alerts come, where and when ([Choose what you hear](#choose-what-you-hear)); the last alerts, whether the watchdog's check behind each still fails, **Snooze…**, and every alert of the last 90 days |

The background agent reads the cards once for the window and every phone together, so a slow one holds up none of the rest.

**Fix it** (`./homelab fix`) shows its plan first, then starts the runtime if it is stopped, starts or restarts apps that are down or unwell, recreates apps whose settings changed since they started, frees disk space when a disk is low, installs missing scheduled jobs, and reconnects the proxy to CrowdSec when bans are not enforced.

## Uptime Kuma

Uptime Kuma runs with the baseline, but setting up its monitors is optional: the watchdog already alerts on every app, so Uptime Kuma is for history graphs and a status page. Its monitors are set up by hand (it has no API for creating them).

Add monitors only for the apps you have installed. Uptime Kuma is on the `homelab` network, so monitors use service names and container ports, not localhost addresses.

| Monitor | Type | Target |
|---|---|---|
| Nginx Proxy Manager | HTTP | `http://nginx-proxy-manager:81` |
| AdGuard Home | HTTP | `http://adguard-home:80` |
| AdGuard DNS | DNS | `npm.example.com`, resolver `192.168.1.10`, port 53 |
| CrowdSec | TCP port | `crowdsec`, port 8080 |
| Duplicati | HTTP | `http://duplicati:8200` |
| Vaultwarden | HTTP | `http://vaultwarden:80/alive` |
| ntfy | HTTP | `http://ntfy:80/v1/health` |
| Navidrome | HTTP | `http://navidrome:4533/ping` |
| Feishin | HTTP | `http://feishin:9180` |
| Audiobookshelf | HTTP | `http://audiobookshelf:80/healthcheck` |
| Calibre-Web Automated | HTTP | `http://calibre-web:8083` |
| Komga | HTTP | `http://komga:25600` |
| Immich | HTTP | `http://immich-server:2283/api/server/ping` |
| Paperless-ngx | HTTP | `http://paperless:8000` |
| MoneyMatter | HTTP | `http://moneymatter-frontend:80` |
| Jellyfin | HTTP | `http://host.docker.internal:8096/health` |

Add one for each optional app you install (`http://<service>:<container port>`; the port is the `web` value in its note's table).

**Notifications:** Settings › Notifications › Setup Notification › ntfy. Server URL `http://ntfy:80`, topic `uptime-kuma`, priority 4, authentication method *Access token* with `NTFY_PUBLISH_TOKEN` from `.env` (after `./homelab notify setup`). Apply it to every monitor.

An app that sleeps while nobody uses it (Komga, for one) shows as down here while it sleeps: leave its monitor out, or keep it running (its page › *Sleep when not used*, off).

These monitors check that each app answers on the Docker network. They do not prove the public path works; that is the watchdog's job.

## Watchdog

`./homelab watchdog` runs every 15 minutes (a part of the background agent; [Automation](<Automation.md#scheduled-jobs>)) and checks:

- that the container runtime (OrbStack on a Mac) is running and answers. One that is open but gives no answer within a minute counts as down, so nothing waits on it, and a nightly job it holds for over two hours has the watchdog run beside it. Down on two runs in a row, it alerts as a serious one, unless `homelab quit` stopped it;
- every app the homelab runs: a container that is unhealthy or keeps restarting (Docker counts one waiting to be restarted as running, so this is checked apart), a baseline app that is not running, and, for apps without a health check, whether the web page answers on this Mac. Optional apps that are stopped and the tunnel before it has a token are left alone;
- *with a domain*, every public hostname, resolved through public DNS (Cloudflare 1.1.1.1), so the request takes the same path as a visitor's;
- each running app's newest database dump, which fails when it is over 26 hours old (backups that quietly stopped);
- each Duplicati job, with `DUPLICATI_PASSWORD` set: one whose last run failed, or with no successful run for over a week (jobs never run yet are left alone), and one whose last weekly check (`homelab backup-check`) found a damaged file, until a check passes again;
- the proxy's CrowdSec bouncer, while CrowdSec and the proxy run: missing, revoked, or without a pull for over 5 minutes means bans are not enforced (it pulls every 10 seconds). It reads every entry CrowdSec keeps for the proxy, `nginx_proxy_manager` and the `nginx_proxy_manager@<address>` it adds when the proxy comes back with a new address;
- *with a domain*, how long it is still yours: from 30 days before it runs out the check fails, with the date. Its registry is asked once a week (daily near the end) and the answer kept in `data/domain-end.json`. An ending whose registry has no lookup (`.de`), or no answer, is no check rather than a failure;
- each guest whose time has run out (*Access ends* in Settings › People): their access is turned off in this run, and the check fails while part of it couldn't be;
- free space on each disk the homelab writes to: the homelab folder's, and those under `IMMICH_UPLOAD_LOCATION`, `MEDIA_ROOT`, `DOWNLOADS_ROOT`, `BACKUP_DESTINATION`, `JELLYFIN_DATA_DIR`, and `SYNC_ROOT` that are connected. A disk fails under 5% free, at least 10 GB and at most 50 GB (a full disk stops databases, downloads, and the container runtime, whose disk image lives on the Mac's own disk). This check runs even while the runtime is down. `homelab doctor` and Settings › This Mac › Storage show the same. Well before that, at 15% free (`DISK_WARN_PERCENT`; `0` turns it off), This Mac's card on Home says *Getting full* in yellow (the free space and what grew most this week on hover), `homelab doctor` warns, and the phone hears it once: not every run, and again only after the disk had room in between. It is a heads-up, not a failing check, so it doesn't fail the heartbeat. It has no ×: it goes by itself once the disk has more than that free (Home reads the disks again every 5 minutes);
- each drive's own health report (SMART), when `smartctl` is installed (`brew install smartmontools`): a drive that says it is failing fails the check. Containers cannot read a Mac's disks, which is why this runs on the host rather than as an app like Scrutiny. Many USB enclosures do not pass the report through; those drives are listed by `homelab doctor` as having no report and are left alone. `doctor` also warns about early signs on a passing drive: reallocated or pending sectors, media errors, or an SSD past 90% of its rated wear.
- the apps' memory, against what Docker has (the whole machine on Linux; Docker Desktop's or OrbStack's share on a Mac or Windows): above 90% on two runs in a row at least 10 minutes apart, it alerts once, *Homelab: memory nearly full*, with the three biggest apps and how much each uses, and Home › **Analytics** lists them, each with **Stop**, until it comes down (then *memory is back to normal*, once). A moment's peak, such as an import, says nothing.

A failing check you already know of can be snoozed: Settings › Alerts › **Snooze…** beside it (for an hour or a day), or `./homelab notify snooze <check> 1h|1d`. The watchdog still checks it and shows it, but sends no alert about it until the snooze ends; if it still fails then, it alerts once. **Alert again now** in the same menu, or `off`, ends it early.

At night (`QUIET_HOURS`, 22:00 to 07:00 by default) every alert still reaches the phone, but at ntfy's low priority, without a sound or a vibration, except the serious ones: the vault (Vaultwarden) not answering, and a backup that has failed two nights running. Those sound at any hour, unless Settings › Alerts says otherwise for their kind. `QUIET_HOURS=off` sounds every alert; `13-15` picks other hours.

An app whose container runs but is unhealthy, or whose page does not answer, on two runs in a row (15 to 30 minutes) is restarted: Docker restarts a container that stops, but not one that hangs. Each app is restarted once in 6 hours at most, so one a restart does not help is left for a person, and an app updated in the last 6 hours is left to the rollback. An alert on `tunnel-watchdog` says which app was restarted and why; `AUTO_HEAL=false` in Settings makes the watchdog only alert. An app whose container is gone (removed outside the homelab, or by a prune) is made again on the same terms, if the watchdog saw it running in the last week. When it last restarted each app is kept in `data/healed.json`.

An app that stopped by itself and stays stopped (one whose restart policy is off, or that Docker couldn't start) is not stopped on purpose: its tile on Home and its page say when it stopped and, when Docker knows, why: *Stopped at 3:12 AM: it ran out of memory*, *it quit with an error*, *another program is using its port 9925*, or *Docker couldn't start it*, with a red dot, and *Needs a look* and the menu bar count it. One stopped cleanly (by `docker stop`, or a shutdown) says only when, with a yellow dot. The watchdog still alerts about one stopped cleanly for 10 minutes by nothing the homelab did: not `homelab stop` or the app's **Stop**, not Library resting the media apps, not the battery saver, `homelab quit`, a missing drive, or a job such as an update (*mealie: stopped at 7:26 AM, not by the homelab*). AdGuard Home's says every device using it has no DNS. It doesn't restart it; `homelab stop <app>` keeps an app stopped quietly. `homelab status` puts the why in its HEALTH column. The watchdog counts one that stopped by itself as a failing check (*mealie: stopped: it ran out of memory*), so the phone hears of it; it alerts, and doesn't restart it. Any other stopped app it doesn't check, and Settings › Alerts names it (*Not checked while stopped: Mealie*). Its page says under its name what to do: Start, or what to put right first; on a phone that can only look, to start it from the computer.

An app that keeps stopping on its own is restarted by Docker, forever. When Docker restarted one 3 times within an hour and it is still not settled (between restarts, unhealthy, or up less than a minute), the watchdog stops it instead and alerts `tunnel-watchdog` with its last 10 log lines, secrets taken out. It is kept as stopped by the watchdog in `data/stopped.json`, so nothing starts it by itself: its tile on Home says *Stopped: it restarted 5 times in an hour* with a red dot, *Needs a look* counts it, and the menu bar lists it. Starting it again (its row's **Start**, or `homelab start`) forgets that. One that restarted a few times while its database started and has run since is left, and so is one updated in the last 6 hours (the rollback decides). The counts it compares are kept in `data/restarts.json`; `AUTO_HEAL=false` leaves it to Docker.

It alerts the `tunnel-watchdog` topic when a check starts failing and again when it recovers, not on every run. State is kept in `scripts/logs/watchdog-state.json`, with the last run's time, how many checks ran, what each failing check said, and a count of passed and failed runs per check for each of the last 14 days (`days`; the *% up this week* badges count the last 7 of them) and each check's outages over the same 14 days: Settings › **Alerts** shows it, and `homelab report` includes it. An app's page says its week under **This week**: the share of checks passed and, from the outages kept beside it, the last time it was down, for how long, and why (*Last down Tue at 3:10 AM for 45 minutes: HTTP 502 · 2 outages*), or *Down since …* while it is. Checks it missed that passed the next time say so; an older agent with no outages says how many checks it didn't answer, and on which days.

### Problems in the logs

Every six hours, and every hour while something is wrong, the watchdog reads the last day of each running app's log. An error that came back at least five times over four hours or more, the last of them within three hours, is a problem. The ones the homelab can name (a refused token, a certificate that isn't renewed, a full disk, a database it can't reach) alert and count on Home as **log (app)**; any other shows on the app's row and page only. At the same times it signs in with the keys saved in Settings (Cloudflare, Nginx Proxy Manager, AdGuard Home, Jellyfin, Navidrome, Duplicati), and says **saved key (name)** when one is turned away. What it found is in `data/problems.json` (0600, passwords and tokens left out); `./homelab problems` prints it.

A new error worth a name goes in `internal/logwatch/known.go`, with a line of the real log in its test.

### Weekly summary

On Sundays (or the next night, if the machine was off) the nightly backup also sends *Homelab this week* to the `tunnel-watchdog` topic: the apps (all healthy, or which need a look), the watchdog (still running every 15 minutes, and any other check it alerted about, such as a public address or the CrowdSec bouncer), the database copies, the off-site jobs, the last restore test, a due or readable vault export, the free space on each disk (or which is low), the two or three folders that grew most this week (`DIGEST_GROWTH`; from the sizes the nightly backup and Library already measure, kept a day at a time in `data/growth.json`), each drive's health (passing, wearing, or failing), homelab updates waiting on GitHub, how many attacks CrowdSec caught, the yearly savings, and, once Finances has a plan, what the next paycheck leaves, the biggest bills before it, net worth with its change since last week, and, from the transactions, what went out in the last seven days and where most of it went. A good week arrives quietly (low priority) as *all well*; otherwise the title counts the things that need a look. `./homelab digest` prints the same summary at any time, and `--send` sends it now. Sending waits until **Set up the alert token** has run.

The nightly backup also sends Finances' reminders to the same topic, each on its one day: a bill or card due tomorrow, three days before a paycheck that will leave checking under the cushion, a week before a payment made yearly or every 2 years renews, and each week the balances go without an update. Finances › Pay › Paydays and money turns each off.

### Internet speed

With [Speedtest Tracker](<../services/network/Speedtest Tracker.md>) installed, Home › **Analytics** has an **Internet** card: the last test's download, upload and delay, what is usual, and each day's usual download for the last 30 days. The figure turns orange when the last test was under half the usual speed, and a test that failed is said.

### This month

Home › Analytics › **This month** adds a month up: the share of the watchdog's checks that passed, what was down and for how long, the nights backed up, the restore tests, the apps updated or put back, and what the apps saved instead of subscriptions. Pick an earlier month at the top. On the homelab's computer, **Print** opens it in the browser, where it can be saved as a PDF.

The nightly backup writes one line a day, in counts alone, to `data/days.json` and keeps it for a year and a month. The first month starts from the last two weeks, which is as far back as the other records go.

### External heartbeat

When OrbStack is down, ntfy is down too: the alert shows on this Mac's screen and goes to the web page's devices with notifications on, and to ntfy once it is back. When the whole Mac is down, nothing on it can say so. With `HEARTBEAT_URL` set, every watchdog run also pings an outside monitor: the URL when all checks pass, `<URL>/fail` with the failures otherwise. Create a free check at healthchecks.io with a 15-minute period and a 15-minute grace, give it your phone's or email alerts, and put its ping URL in `HEARTBEAT_URL` (the app's Settings screen, or `.env`). If the pings stop, because the Mac is off, asleep, or offline, or launchd stopped running the watchdog, healthchecks.io alerts you.

### Containers run outside the homelab

Home links to the containers that aren't the homelab's (*2 other containers ›*). **Your own apps** lists each one, and its *Alerts* switch has every watchdog run check it: it alerts when the container stops, keeps restarting, turns unhealthy or is gone. Off ends that. The homelab only looks: it never starts, stops, updates, backs up or removes one. The same from a terminal: `./homelab outside watch <container>`.

### Every minute

Between the watchdog's runs, the background job looks each minute at every app's container and at the addresses you watch, and alerts on the third look in a row that finds one stopped, unhealthy or silent: about three minutes, not up to half an hour. It says an app is back after two good looks. An app with no health check of its own, whose page has to be opened, waits for the watchdog, as do the drives, backups and certificates. Restarting an app that hangs, and undoing an update, stay the watchdog's, on its second run, so a slow start is never cut short. While an update or another job runs, it doesn't look.

### Addresses of your own

**Home › Your own apps › Add a link or address** has it asked every minute, and alerts when it misses three in a row, as for an app. Type a site (`https://example.com`), a device and port (`nas.local:445`), or a device alone (`192.168.1.1`), which is pinged. It is asked once when you add it.

A site that answers with an error of its own (HTTP 500 and up) or whose certificate isn't valid counts as down. On your home network a certificate the device signed itself is fine. The address shows on your devices, so one with a password, or anything after a `?`, is refused.

A site also opens from Home. Turn off *Alert me when it stops* and it is only a link, never asked; *On everyone’s Home* puts it on the household members’ Home too. **Bring over from Homepage** lists the bookmarks in its `bookmarks.yaml` to add as links.

**Bring over from Uptime Kuma** lists what it watches beside your apps, from its last nightly copy, for you to tick and add. Uptime Kuma isn't changed. What stays behind is named: push and DNS monitors, ones that should be down, another container's name, and an address with a password or a `?`. A keyword monitor comes over as a plain address: whether it answers, not what it says.

### Stacks run outside the homelab

A Compose stack started from its own folder on the same machine (a media stack, say) can be watched too, without the homelab running it. List it in `data/outside.json`, and every watchdog run checks it and alerts as for the homelab's own apps, naming it (*Rusty: radarr: running but unhealthy*). The homelab never starts, stops, restarts or updates any of its containers, and never takes them for its own apps.

```json
{"stacks": [{
  "name": "Rusty",
  "project": "rusty",
  "services": ["plex", "radarr"],
  "stopped": ["kometa"],
  "mounts": [{"name": "media drive", "path": "~/media"}],
  "jobs": [{"name": "request checker", "status": "~/rusty/status/checker.json", "max_age": "45m"}],
  "checks": [{"name": "Plex answers", "url": "http://127.0.0.1:32400/identity"}]
}]}
```

- `project` is its Compose project (`com.docker.compose.project`). Each of its containers must run and not be unhealthy, except the `stopped` ones; each of `services` must have a container (optional, so one removed altogether is said).
- `mounts`: each path must be a mounted file system, and answer within 5 seconds.
- `jobs`: a task the stack runs by itself writes `{"finished": "<RFC 3339 time>", "ok": true, "detail": "…"}` when it finishes. It fails when the file is missing, says `ok: false` (with its `detail`), or is older than `max_age` (`45m`, `26h`, `8d`).
- `checks`: an address must answer below 500, or with `expect` exactly (`302` for a page behind a sign-in), without following redirects.

A misspelt field is an error, said by `./homelab outside` (the same checks, now) and as a failing watchdog check. A job's own words and an address go into alerts with `.env`'s secrets and anything shaped like a password or token hidden; keep passwords out of the file's addresses all the same.

## Choose what you hear

Settings › **Alerts**, in the window or on the web page, has each kind of alert on a row of its own: *Something stops*, *Back to normal*, *Updates*, *Backups*, *Drives and memory*, *Library*, *Ready to watch*, *Finances* and *Weekly summary*. Each opens its choices, kept as they are changed:

- whether it comes at all, on this machine's screen, and on phones and browsers;
- with a sound or without;
- right away, or in the **daily summary**: one alert at 6 PM (or another hour) with everything that waited. What can't wait (*Something stops*) and what may name an amount (*Finances*) always comes at once;
- whether serious ones sound in the quiet hours and come while alerts are paused;
- under *Something stops*, which apps.

**Pause alerts** holds them for an hour, 4 hours, until morning or a day; serious ones still come. An alert turned off, or sent while paused, is still listed under *Alerts sent*. Uptime Kuma and Duplicati send theirs to ntfy themselves, so none of this changes those: turn them off in the app that sends them, or stop the phone's ntfy app following their topic.

Each device also chooses for itself, a device that may only look included: which kinds it hears, whether an alert says what happened or only its kind, and whether the page's icon counts them. A device that may make changes, and the computer, can set this for the others.

The choices are in `data/alerts-choices.json`, and what waits for the daily summary is in `data/alerts-summary.json`, never with an amount of money.

## On this machine's screen

Every alert the homelab's own jobs send (the watchdog, backups, the weekly summary) also shows as a notification on the machine running the homelab: Notification Center on a Mac, the desktop's notifications on Linux, a toast on Windows. So alerts reach someone before the phone is set up, and while ntfy itself is down. Settings › Alerts › **On this Mac** (*This PC*, *This machine*) › *Notifications* off (`DESKTOP_ALERTS=false`) sends them to the phone only, and *Sound* there, off at first, gives them one. Until **Set up the alert token** has run, the screen is the only place they go.

*Ready to watch* says when a film or show asked for is in Jellyfin; what *Add a list* brought is told of together, once a day at most (`READY_ALERTS`).

## On an iPad, a phone or a browser

The web page can receive the alerts itself: open the homelab there, then Settings › Alerts › *Notifications*. They come with the page closed and the device locked, in the browser's own way, encrypted so only that device can read them, and `homelab notify test` reaches it. An iPhone or iPad takes them once the page is on its Home Screen (Share › *Add to Home Screen*). They need the `https` address.

Each device turns them on for itself. A household member's device, a wall screen and one paired without encryption get none; an amount of money shows only where Finances may be seen. One that can't be reached gets the alert once it can. ntfy goes on beside them, or not at all if you never set it up.

## ntfy

ntfy denies everything by default. `./homelab notify setup` creates the `homelab` user that every alert source publishes as, gives it write-only access to the topics below, saves its access token in `.env` (`NTFY_PUBLISH_TOKEN`, and the same as an `?auth=` parameter in `NTFY_PUBLISH_AUTH`), and removes anonymous write access. The watchdog uses it automatically; Duplicati gets it as a default option for every job (by `notify setup` itself, and by `duplicati setup`), and Uptime Kuma as described above. In Home mode the phone reaches ntfy over Tailscale, at home and away. *With a domain*, once the token exists, `./homelab domain setup` publishes ntfy through the tunnel, so the phone gets alerts away from home too.

It also creates `homelab-reader`, with read-only access to the same topics, and keeps its token in `NTFY_READ_TOKEN`. The desktop app uses it to show the last 12 hours of alerts in Settings › Alerts (ntfy keeps 12 hours), and the menu bar shows the newest one. Re-running `notify setup` on an existing homelab adds the reader and keeps the publisher's token.

And it creates `phone`, the account the phone subscribes with: read-only on the same topics, with a generated password kept in `.env` as `NTFY_PHONE_PASSWORD`. The password reaches ntfy through docker's environment, never a command line; an account named `phone` made by hand before gets the generated password. In the ntfy app on the phone: Settings › Users › add ntfy's address as the server (its tailnet address from Home in Home mode; *with a domain*, `https://ntfy.example.com`), user `phone`, and the password from the desktop app's Settings › `NTFY_PHONE_PASSWORD` › **Copy** (Universal Clipboard pastes it on an iPhone signed in to the same Apple ID). Then subscribe to the topics below on that server.

| Topic | Expect |
|---|---|
| `watchtower` | A summary after each night's updates, and each rollback (the agent sends it; the name is from Watchtower) |
| `duplicati-alerts` | Only failures |
| `uptime-kuma` | Down and up messages |
| `tunnel-watchdog` | Down and recovered messages |
| `reminders` | From the apps you set up for it: Wallos renewals, Changedetection.io changes |

`./homelab notify test <topic>` sends a test message.

## CrowdSec

```bash
./homelab compose crowdsec exec crowdsec cscli metrics            # what is parsed, per source
./homelab compose crowdsec exec crowdsec cscli alerts list        # recent detections
./homelab compose crowdsec exec crowdsec cscli decisions list     # active bans
./homelab compose crowdsec exec crowdsec cscli bouncers list      # the proxy's bouncer and its last pull
```

`./homelab doctor` and the watchdog read the bouncer list themselves: doctor says how long ago the proxy pulled decisions, and the watchdog alerts when it stops. CrowdSec's page in the app shows **What CrowdSec stopped today**: bans enforced or not, the attacks caught this week (`cscli alerts list --since 168h`, the community blocklist left out), how many addresses are banned now, and the latest three. The weekly summary counts the week's attacks too.

When bans are not enforced (the bouncer is missing, revoked, or stale, often after CrowdSec restarted), Protection's **Fix** button, **Fix it**, or `./homelab fix` removes the proxy's old bouncer entries (the `@<address>` ones too), restarts CrowdSec (which registers it again), and restarts the proxy.

The proxy's bouncer also asks CrowdSec's AppSec component about each request. It loads only the virtual-patching rules (exploits of known vulnerabilities in common apps; `config/crowdsec/appsec.yaml`), and lets requests through when AppSec is down. A proxy built before the homelab had AppSec needs one rebuild to use it: `./homelab update nginx-proxy-manager`.

`cscli metrics` should show lines read from `/var/log/npm/*.log` and parsed by the nginx-proxy-manager parser. If it reads nothing, check the `npm-logs` volume and `config/crowdsec/acquis.yaml`.

Optionally enroll the engine in the CrowdSec console (`CROWDSEC_ENROLL_KEY`) for a web view of alerts.

## Daily and weekly checks

| When | Check |
|---|---|
| Daily, glance | No unread alerts in ntfy |
| Weekly | The Sunday alert, or `./homelab digest`; Backups › Off-site jobs |
| Monthly | Backups › **Test a restore** ([Backups](<Backups.md>)); `./homelab doctor`; disk space on the media drive and in the cloud drive's own app |
