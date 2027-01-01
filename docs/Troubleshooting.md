# Troubleshooting

Symptoms and their usual fixes, grouped by where you notice them. When none of these fits, make a diagnostics report (Settings › This Mac › **Make a diagnostics report**, or `./homelab report`): it collects doctor, status, the setup checklist, the jobs, and the logs of anything unwell, with every password and token removed and your home folder, account name, and email addresses replaced, ready to share. Read it through before you send it.

**Test everything** (Home › More…) runs the homelab's own checks, says what passed and what needs you, and changes nothing.

Many problems are fixed by **Fix it** on Home (`./homelab fix`): it shows what it will do first.

An app's page has **Problems**: what went wrong in its log over the last day, in plain words, with a button to what puts it right. Its copy button takes them and the end of the log, without passwords, email addresses or your domain, to paste to whoever helps (`./homelab problems <app> --copy`).

No screen shows the log itself; in a terminal, `./homelab logs <app>` does. With [Ollama](<../services/documents/Open WebUI.md>) and a model on this machine (`ollama pull llama3.2`), **Explain this** on that card (or `./homelab logs <app> --explain`) has the model read the last 200 lines and say what is wrong, the likely cause, and what to try. The log stays on this machine, and what looks like a password or token is removed before the model reads it. A small model can be wrong: the line it quotes can be checked with that command.

## The desktop app

| Symptom | Fix |
|---|---|
| macOS says the app is damaged or from an unidentified developer | The app is not signed with an Apple Developer ID, and macOS blocks unsigned apps downloaded in a browser: run `xattr -dr com.apple.quarantine "/Applications/Homelab Wizard.app"` once, then open it again. Installing with `install.sh` (README › Get started) avoids this |
| The app opens again on the same version after **Update now**, or the line says *… did not install* | Something stopped the new build going in place, and the line says what: most often Windows' SmartScreen or Smart App Control blocking a new unsigned build, or the administrator's prompt (Windows) or password (a Linux package) not given. **Try again**, or **Download it** and install the new version by hand (on Windows, SmartScreen's **More info › Run anyway**). Each attempt's steps are in `update.log`: `%LOCALAPPDATA%\Homelab Wizard\update.log` on Windows, `~/Library/Caches/Homelab Wizard/update.log` on a Mac, `~/.cache/Homelab Wizard/update.log` on Linux |
| Homelab Wizard is gone from Applications, and **Homelab Wizard.app.old** is there | The Mac lost power in the middle of an app update. Rename it to **Homelab Wizard.app** and open it: it is the version you had. Your homelab and its data are not touched |
| "Unknown app" on an app's page, or only some apps listed in Find an app | The app is older than the homelab files: **Update now** on the line at the top (it downloads the newest build, checks it, replaces the app, and opens it again, on every system). Newer builds say *this homelab folder is newer than this copy* instead. `./homelab` in Terminal keeps working meanwhile |
| Home is slow to load | `./homelab status --timing` says which part takes the time (the runtime, the containers, the apps' pages, the settings check, or `docker stats`); Settings › This Mac › **Make a diagnostics report** includes the same. Each `docker` command costs more with Docker Desktop on Windows than with OrbStack on a Mac |
| "Choose the homelab folder in Setup first" | Settings › This Mac › Homelab folder › **Choose…** (or **Change…**) and pick `~/Homelab` (the folder with `compose.yaml`) |
| Home says an app is **Restarting**, or shows *restarted N×* | It stops on its own and Docker starts it again. **Problems** on its page, or its log (`./homelab logs <app>`), says why: often a setting it needs, a full disk, or a database it cannot reach. The badge clears when the container is next recreated, for example by an update |
| Apps lost what is on a drive after it dropped out: every album grey in Navidrome, or *Drive, Apps lost it* in Home's **Needs you** | Within 15 minutes the homelab restarts an app that can't read a drive the Mac can. If Home still says so, OrbStack itself lost the drive: press **Restart OrbStack** there (`./homelab drives reconnect --apply`). Every app stops for a minute or two, and it won't start while something plays or a job runs |
| Home says the container runtime is not running | Open OrbStack (`open -a OrbStack`) and turn on Settings › General › Start at login. Every app is paused until it runs |
| A button says another install or setup step is running | One change runs at a time. Wait for the panel to finish; quitting asks first while something runs |
| No menu bar icon | Open the app once; the icon starts with it and stays after the window closes. On Linux it needs a status-notifier tray |
| Recent alerts says the alert token is not set up | Setup › Alerts on the phone › **Set up the alert token** (run it again if you did it before October 2026) |

## At home

| Symptom | Fix |
|---|---|
| Tailscale keeps restarting, or its sign-in link stops working | An older homelab folder: Tailscale gave up on the sign-in after a minute and restarted with a new link. Update (**Update now** on the line at the top), then `./homelab tailnet login` (or Setup › **Addresses on your tailnet**): it now waits up to 30 minutes |
| An app's tailnet address does not open (Home mode) | The phone or computer needs the Tailscale app, on and signed in to the same account, the homelab's own machine too: its Tailscale runs inside the homelab, apart from the machine (Setup › *Install Tailscale on this Mac*, or *this PC*; until then its `localhost` addresses work there). On this machine, Setup › **Addresses on your tailnet** must be done: if Tailscale waits for a sign-in, the step (or `./homelab tailnet login`) opens its sign-in page; no auth key is needed. HTTPS Certificates must be on in the Tailscale admin console › DNS |
| *With a domain:* `photos.example.com` (or any app name) does not open on a phone or laptop | The device must use the Mac for DNS: Wi-Fi settings › DNS › `192.168.1.10`. On iPhone also turn off iCloud Private Relay and *Limit IP address tracking* for the home Wi-Fi; on Android set Private DNS to Off. Each sends names past AdGuard |
| *With a domain:* app names do not open on the Mac with a VPN on (or at all on the Mac) | Setup › **This Mac finds its apps by name** (`./homelab domain resolver --apply`) writes `/etc/resolver/<domain>`, so the Mac asks AdGuard Home for every name under the domain whatever DNS the VPN sets. It asks for the Mac's password once. A VPN with a kill switch can still block the home network: turn on *Allow LAN connections* and turn off the kill switch |
| *With a domain:* on a phone at home with a VPN on, only the public apps open (photos, passwords, music), and the others say the server cannot be found | The VPN's DNS knows only the public names. Run **Set up the domain** again with a Cloudflare token: it adds the home record (`*.your-domain` → this machine's address at home), which any DNS server answers. Then turn on *Allow LAN connections* in the VPN app (on an iPhone, Proton VPN may need its kill switch off first), so the phone reaches the address over Wi-Fi rather than through the VPN |
| A password saved for one app does not work, or the password manager fills in another app's | One login can serve two names (Navidrome's at `navidrome.` is also Feishin's at `music.`), and a password manager keeps a password per name; find the entry under the other name. A Subsonic music app (Arpeggi, Amperfy, play:Sub) signs in at `navidrome.`, never at `music.`, which is Feishin's web page. Without a domain, every app is `localhost` or one tailnet name with a different port, and most password managers ignore the port: in Bitwarden set each entry's URI match detection to **Host**, which includes the port |
| *With a domain:* **Find the apps on this Mac** stops with *making /etc/resolver with sudo: exit status 1* | An older build ran `sudo` where no password could be typed. **Update now**: the step now asks for the Mac's password in a window (on Linux too, as do Set up Docker and keeping the computer awake). Or run `./homelab domain resolver --apply` in Terminal |
| *With a domain:* the browser warns about the certificate, or shows no padlock | Run **Set up the domain** (`./homelab domain setup --ssl`); the first certificate takes a few minutes. If it fails, the Cloudflare token lacks a permission: Settings › `CLOUDFLARE_API_TOKEN` › **Test** names it |
| *With a domain:* an app works at `localhost` but not at its name | `./homelab domain setup` adds the proxy host for apps installed since it last ran |
| Everything stopped after a restart | FileVault keeps everything off until someone logs in; log in and the startup job brings the baseline back within a few minutes |
| The Mac's address changed | Reserve it again in the router; phones (and, with a domain, the app names) point at `192.168.1.10` |

## Away from home

| Symptom | Fix |
|---|---|
| An app does not open away from home (Home mode) | Turn Tailscale on in the phone; the apps open at their tailnet addresses anywhere. Nothing is published to the internet |
| *With a domain:* a public app does not open on mobile data | Check the tunnel: Home shows Cloudflare Tunnel running, Settings › `TUNNEL_TOKEN` › **Test** passes, and `./homelab domain setup` has run since the token was added. Only apps marked public are published |
| *With a domain:* a private app does not open away from home | That is by design. Turn on Tailscale to reach it privately |
| Alerts reach the phone only at home | Home mode: turn Tailscale on in the phone. *With a domain:* run `./homelab domain setup` after **Set up the alert token**: it publishes ntfy once the publishers use the token |
| CrowdSec's page says bans are not enforced (or doctor or an alert says the proxy's bouncer is not pulling) | Click **Fix** there (or **Fix it**, or `./homelab fix`): it removes the old bouncer, restarts CrowdSec, and restarts the proxy. If it comes back, `./homelab logs nginx-proxy-manager` shows why ([CrowdSec](<../services/security/CrowdSec.md>)) |
| CrowdSec blocked you | `./homelab compose crowdsec exec crowdsec cscli decisions list`, then `cscli decisions delete --ip <address>` ([Runbooks](<Runbooks.md>)) |

## Apps

| Symptom | Fix |
|---|---|
| AdGuard Home does not start on Linux: *bind 0.0.0.0:53: address already in use*, or on Windows: *listen udp4 0.0.0.0:53: bind: Only one usage of each socket address* | Something already holds port 53. On Linux, systemd-resolved (`127.0.0.53:53`): installing again fixes it, since the homelab sets `ADGUARD_DNS_BIND_IP` (Settings › AdGuard Home DNS listens on) to this machine's home-network address, where port 53 is free (by hand: the address `homelab doctor` names, then `homelab install adguard-home`). On Windows, Internet Connection Sharing (`SharedAccess`, the Mobile hotspot service) holds `0.0.0.0:53`, and Docker Desktop binds DNS there even with `ADGUARD_DNS_BIND_IP` set (seen on a Windows 11 PC): in PowerShell as administrator, `Set-Service SharedAccess -StartupType Disabled`, restart the PC, then `homelab install adguard-home`. Mobile hotspot stops working until you set it back to `Manual` |
| On Fedora (or another Linux with SELinux), apps stop with *Permission denied* on their folders | Fedora's Docker (`moby-engine`) gives containers SELinux labels, which keep them out of folders in your home folder; `./homelab doctor` warns about it. Turn Docker's SELinux option off (`--selinux-enabled` in `/etc/sysconfig/docker`, or `"selinux-enabled"` in `/etc/docker/daemon.json`) and restart Docker, or use Docker CE from docker.com, which runs without it |
| *This account may not use Docker Engine yet* (*Docker Desktop* on Windows) | Docker runs, but your account is not allowed to use it. On Linux: `sudo usermod -aG docker $USER`, then log out and back in. On Windows, as an administrator: `net localgroup docker-users %USERNAME% /add`, then sign out and back in |
| Installing stops with *Docker Hub's download limit … was reached* (Docker's own words: *429 Too Many Requests* or *toomanyrequests*) | Docker Hub limits how many images one internet connection downloads without an account. Wait an hour and press **Install** again (or `./homelab up` again): what already downloaded is kept. To lift the limit, make a free account at hub.docker.com and run `docker login` once |
| An app is unhealthy or stopped | Click it on Home: its page shows the last 200 log lines, and **Restart** often clears it. Home lists what needs a look first, and **Fix it** offers the usual repairs |
| An app broke after the nightly update | **Roll back** on its page puts the previous version back (kept a week). Pause the rest with Home › More… › **Pause updates**, read its log, and check the app's release notes; the [update table](<Automation.md#who-updates-what>) says which images update and which are pinned |
| An alert says some apps *weren't updated* | They still run, on their old version. The alert says why for each: put that right, then Home › More… › **Update apps**. Where it says nightly updates are off for an app, its new version didn't start: turn them on again from its page once a newer one is out |
| An alert says *Sam Lee's access* fails | A guest's time has run out, but not all of their access could be turned off. Their phone is refused already, and the rest is tried again every 15 minutes. If it keeps failing, check that Pocket ID, Jellyfin and Navidrome run, or **Remove** them in Settings › People |
| A setting you changed makes no difference | An app reads its settings when its container is made. **Restart** on its page (or `./homelab restart <app>`) makes it again with the new ones, and **Fix it** does so for every app that shows *settings changed*. `./homelab up` leaves a running app as it is |
| A line you added to a compose file is gone after an update | The update brought a newer copy of that file and kept yours beside it as `.local`: see [Your own change to an app](<Docker.md#your-own-change-to-an-app>) |
| Vaultwarden says it needs a secure connection | Open it at its https address from Home (its tailnet address in Home mode, `https://passwords.example.com` with a domain), not by IP |
| Vaultwarden's web vault shows a black screen | Seen in LibreWolf ([ISSUE-0020](<Known Issues.md#issue-0020-vaultwarden-web-vault-shows-a-black-screen-in-librewolf>)): use Safari or another browser |
| MoneyMatter signs in, then loops | Open it at exactly `MONEYMATTER_URL` |
| The installer moved an app's port | Something else held the port; the plan (or `./homelab plan <app>`) says which setting changed and why. On macOS, AirPlay Receiver holds 5000 and 7000; `./homelab doctor` warns about it |
| Prowlarr, Sonarr, Radarr, Bazarr, Seerr, or qBittorrent are not connected | Home › More… › **Connect apps** (or `./homelab wire --apply`); qBittorrent needs a permanent Web UI password in `QBITTORRENT_PASSWORD` |

## Finances

| Symptom | Fix |
|---|---|
| *Finances were changed on another device after this was read* | Someone saved on a phone (or the computer) after this screen read the plan. The latest is shown: check your change and save it again. Neither save undoes the other |
| The heading says *Balances from …: N days ago* | The balances in checking and the cards were typed in a week or more ago, and Finances reads forward from that day. **Update balances** on the dashboard types today's in, each box starting at what is expected |
| A paycheck or bill shows under **Since you typed your balances** but has not happened yet | It is dated between the day the balances were typed in and today, so it is taken as in them. Click **Not yet** beside it: it then comes today |
| Checking is too low, by the cards and bills due the day you typed your balances | The bank had paid them already, and Finances takes them out once more. On the Dashboard, under **Since you typed your balances**, click **All paid**, or **Paid** beside each one. *Update balances* asks this itself now |
| A loan or card owes more or less than its statement | Give it its interest rate (the account's form): interest is charged a day at a time and each payment pays it first. A card paid in full each time is charged none |
| Finances do not show on a phone, or show no Edit | Settings › Devices: **Sees Finances** or **Changes Finances** beside it. A phone paired with the `http:` link never gets them ([Phone companion](<../services/system/Phone companion.md#troubleshooting>)) |

## Library

| Symptom | Fix |
|---|---|
| A download stays in Downloads and shows under **Needs a look** | Library couldn't tell what it is (a video whose name says nothing, songs with no artist or album). **It's a film…**, **It's an episode…**, or **Choose album…** says what it is, and Library files it; **Leave it** keeps it where it is for good ([Library › Needs a look](<Tidy Up.md#needs-a-look>)) |
| *It's packed in a .rar file…* | Library doesn't open `.rar` or `.7z` files. Double-click it to unpack it, and what's inside is filed on the next sweep. A `.zip` is unpacked for you |
| A library or watched folder says *Not there now* | Its drive isn't plugged in. Plug it in, or **Choose another…** beside it |
| A step waits for a tool (ffmpeg, Python, Calibre) | **Library** › **Needs you** (or `homelab media preflight`) lists what is missing with its fix. Without ffmpeg, **Install** gets it with no Terminal (`homelab media install ffmpeg --yes`) |
| The music check finds songs missing, and the space can't be freed | It says how many and whose. **Put the old library back…** returns the library as it was; **Check again** once they are found. Nothing is freed until every song is there |
| Films or shows wait in Tdarr and never shrink | **Set up Tdarr** (or a library's **Shrink**) gives Tdarr's node the worker it needs, and its sign-in if it asks for one ([Library › Settings](<Tidy Up.md#settings>)) |
| Something went that shouldn't have | **Undo** beside it in Library's **History** (the clock beside the title) puts it back from the Trash (the Recycle Bin on Windows: restore it from there) |

## Backups and jobs

| Symptom | Fix |
|---|---|
| Backups shows a stale copy | The row says why from its app's state. Stopped by itself: the nightly copy skips it; start it, and tonight's copy catches up (one you stopped in Homelab Wizard is still copied). Running: the nightly job did not run or the dump failed: `./homelab schedule status`, then **Back up now** and read its output |
| Backups shows a copy as *Paused* | Its app is stopped because the drive its folders are on is unplugged (the Hobbies drive): plug the drive in, the app starts, and the next nightly backup copies it again. Its last copies are kept meanwhile |
| An off-site job failed or has not run for a week | Backups › Off-site jobs shows Duplicati's error. Most often the backup folder is missing or offline: the cloud drive's app is not running, or the drive is unplugged ([ISSUE-0003](<Known Issues.md#issue-0003-duplicati-writing-into-the-proton-drive-folder>)) |
| Off-site jobs fail after months of working | The cloud drive may be full: its quota cannot be read from this machine ([ISSUE-0019](<Known Issues.md#issue-0019-a-cloud-drives-own-quota-cannot-be-read>)), so check the space left in the drive's own app |
| **Create the backup jobs** says Duplicati does not see the folder | It recreates Duplicati for a changed `BACKUP_DESTINATION` by itself, so this means the folder is not reachable from containers: check that the cloud drive's app is running (or the drive plugged in) and the path in Settings is right, then `./homelab restart duplicati` and the step again |
| Off-site jobs says to set `DUPLICATI_PASSWORD` | It is the Duplicati web UI password from `.env`; Settings › **Test** checks it |
| `schedule status` shows a job not loaded | `./homelab schedule install` again, then log out and back in ([ISSUE-0005](<Known Issues.md#issue-0005-scheduled-jobs-not-yet-run-under-launchd>)) |
| An alert says a disk is low on space | Settings › Storage and `./homelab doctor` show each disk and what is on it. Under a drive, Settings › Storage also says what its trash holds: **Empty…** deletes Library's for good, on the homelab's computer only; the drive's own Trash is emptied in Finder (File Explorer on Windows). `doctor` also says how much the runtime keeps in images, volumes, and build cache, and the alert how much pruning images would free. On the homelab folder's disk, `docker image prune -a` removes images no container uses (often many GB after updates) and Home › More… › **Clean up old containers** removes leftovers; on the media disk, finished downloads and Immich's trash (Administration › Trash) are the usual culprits. The check clears on the next watchdog run once the disk has room |
| healthchecks.io says the Mac is down, but it is up | The watchdog is not running: `./homelab schedule status`, and check `HEARTBEAT_URL` with **Test** |
| An alert says to delete a plain vault export | A readable Bitwarden export is in `recovery-staging/secrets`: delete it and export again as a password-protected `.json` ([Backups](<Backups.md#password-vault-export>)) |
| Backups has no **Test a restore** button | It appears once Off-site jobs lists the Homelab AppData job with a run (named exactly that, as in [Automation](<Automation.md#duplicati-off-site-backups>)) |
| **Test a restore** fails | The log names the step. The jobs must keep the names in [Automation](<Automation.md#duplicati-off-site-backups>): a renamed one is never tested, so rename it back. On a difference, the restored files stay in `recovery-staging/restore-test` for a look; run the job the log names again in Duplicati and test again (`--job "<name>"` picks the same one), and read Duplicati's log if it repeats |

## "homelab can run in the background" notices

macOS announces each login item when it is added or changes. The homelab has one: its background agent (starting the apps at login, the nightly backup, the watchdog, the phone companion, keeping awake, and the menu bar item). Until the builds are signed with a Developer ID, an app update can make macOS announce it once more.

- **Where it is:** System Settings › General › Login Items & Extensions, as Homelab Wizard (macOS 13 and later). Settings › This Mac › Background jobs › **Show** says what each job does.
- **Turning it off:** **Turn the scheduled jobs off** there. The apps keep running, but nothing starts them after a restart, backs them up, or watches them; Setup offers to put the jobs back.
- **macOS wants it switched on first, or refuses it:** the ordinary launchd job (`~/Library/LaunchAgents/com.homelab.agent.plist`) does the work meanwhile. Settings › General › Login Items › **Turn on…** opens the list to switch Homelab Wizard on, or says why macOS refused; the launchd job goes once it is on. What it last did is in `~/Library/Application Support/Homelab Wizard/login-item.json`.
- **Six items from an older version:** the app replaces them with the one the first time it opens.

## Apps on an external drive are stopped after a restart

Home says *Waiting for the Hobbies drive* (with your drive's name) for these. Docker starts the apps before macOS has mounted the drive, so the ones whose folders are on it cannot start. The startup job waits up to 15 minutes for every drive the apps use, then starts them, and the watchdog starts any left over within 15 minutes of the drive appearing. If they stay stopped, check the drive is mounted under `/Volumes`, run `./homelab schedule install`, and read `scripts/logs/startup.log`.

## The laptop's battery runs down

Most of the homelab's apps run all the time (a few sleep while nobody uses them, and the download apps rest by day). On battery, the battery saver pauses the ones that work hard (Home says *Paused on battery*) and starts them again on power; the rest keep running. The keep-awake job (`caffeinate -s`) only holds sleep off while plugged in. For the longest battery life, quit OrbStack while away from power; everything starts again when it opens. Home › **Analytics** names the apps working hardest right now; one that stays busy for hours (beyond a photo import or a library scan) is worth stopping if you don't use it. `pmset -g assertions` shows what holds sleep off.
