<p align="center">
  <img src="assets/logo.svg" alt="Homelab Wizard" width="120" height="120">
</p>

<h1 align="center">Homelab Wizard</h1>

<p align="center">
  <strong>Your household's photos, passwords, documents, money, music, and books, on a computer you own.</strong><br>
  A desktop app and a small CLI that install, connect, back up, update, and watch over 80+ self-hosted apps.
</p>

<p align="center">
  <a href="https://github.com/Snooper42/homelab-wizard/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/Snooper42/homelab-wizard?include_prereleases&sort=semver&style=flat-square&color=orange"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue?style=flat-square"></a>
  <img alt="macOS" src="https://img.shields.io/badge/macOS-Apple%20Silicon%20%C2%B7%20Intel-000000?style=flat-square&logo=apple&logoColor=white">
  <img alt="Windows" src="https://img.shields.io/badge/Windows-x64%20%C2%B7%20ARM64-0078D4?style=flat-square&logo=windows&logoColor=white">
  <img alt="Linux" src="https://img.shields.io/badge/Linux-deb%20%C2%B7%20rpm%20%C2%B7%20AppImage-FCC624?style=flat-square&logo=linux&logoColor=black">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat-square&logo=go&logoColor=white">
</p>

<p align="center">
  <a href="#what-it-is">What it is</a> ·
  <a href="#your-data">Your data</a> ·
  <a href="#what-it-looks-like">What it looks like</a> ·
  <a href="#install">Install</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#where-things-stand">Where things stand</a> ·
  <a href="#questions">Questions</a> ·
  <a href="#what-runs">Apps</a> ·
  <a href="#documentation">Docs</a> ·
  <a href="CHANGELOG.md">What's new</a>
</p>

<p align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/tour-dark.gif">
  <img alt="Homelab Wizard: Home with every app running, asking for films, albums, books and games, an app's page, Backups, Subscriptions, Library, Net worth, the same on a phone, and the logos of all the apps" src="docs/images/tour.gif" width="960">
</picture>
</p>

> [!NOTE]
> **Beta.** It runs a real household on a Mac every day. Windows, Linux, and SteamOS are built and tested in CI every night but not yet proven on real machines. The builds have no Apple or Microsoft certificate yet, so each system asks once whether to trust them. [Where things stand](#where-things-stand) has the detail.

## What it is

Homelab Wizard turns a computer you already own (a Mac mini, a desktop PC, a Steam Machine) into your household's own private cloud. It installs free, open-source apps that do the jobs you pay subscriptions for, such as photo backup, a password manager, and streaming for the films and music you own. It connects them to each other, and then it looks after them:

- **A copy of everything, every night,** encrypted before it leaves the house, and a monthly reminder to test that a restore works, one click in the app.
- **Updates while you sleep,** each app's data copied first, with a one-click undo. An app that comes back unwell is put back by itself.
- **A watchdog every 15 minutes** that restarts what hangs, and an alert on your phone when something needs you.
- **Nothing published to the internet.** Your phones and computers reach the apps over Tailscale's private network, at home and away.

Two parts are its own: **Finances**, the household's money paycheck by paycheck, and **Library**, which keeps the music, films, shows, books, comics, and games you download sorted. Leave either off if you don't want it. No command line is needed: install the app, click **Set it up for me**, pick what you want, and it does the rest.

## Your data

- **It stays on your computer.** Your files, photos, passwords and money are never sent to the maker: there is no server, no account, no analytics and no crash report.
- **Backups leave the house only encrypted,** to the cloud drive or external drive you pick.
- **By itself it asks GitHub** whether there is an update, and each app's own registry for its newest version. Anything else, such as a bank connection or an outside alert if the computer goes down, starts only once you set it up.
- **You can take it all with you:** `./homelab export` writes the apps' data in open formats, without passwords or keys (each person exports their own password vault), and uninstalling leaves your data in place unless you ask otherwise.

Every address it contacts, when, and what that address learns: [Privacy](docs/Privacy.md#the-computer).

## What it looks like

The pictures are the real app on made-up data, in light or dark to match your GitHub theme.

<table>
<tr>
<td width="50%" valign="top"><a href="docs/Tour.md#home"><strong>Home</strong></a><br>Every app on the computer, live, with last night's backups and the free space beside them.<br><br><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/app-status-dark.png">
  <img alt="Home: 22 apps running, 12 of 12 copied last night, 412 GB free, and each category of apps with how many run" src="docs/images/app-status.png">
</picture></td>
<td width="50%" valign="top"><a href="docs/Tour.md#an-apps-page"><strong>An app's page</strong></a><br>Restart it, read its log in plain words (explained by the AI on this computer), and undo an update.<br><br><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/app-page-dark.png">
  <img alt="Vikunja's page: its address, its week up, its last backup, no problems today, and its last update with Roll back" src="docs/images/app-page.png">
</picture></td>
</tr>
<tr>
<td valign="top"><a href="docs/Tour.md#library"><strong>Library</strong></a><br>Drop in a download and it's filed in the right place: music, films, shows, books, audiobooks, comics, games. Undo for every change.<br><br><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/app-tidy-dark.png">
  <img alt="Library: your libraries, what came in lately, and something for tonight" src="docs/images/app-tidy.png">
</picture></td>
<td valign="top"><a href="docs/Tour.md#finances"><strong>Finances</strong></a><br>What each paycheck leaves once the bills are paid, and net worth month by month. Typed in by you, or read from your bank if you connect one; kept at home.<br><br><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/app-finances-dark.png">
  <img alt="Finances: what's left after this paycheck's bills, checking through the paycheck, and the latest transactions" src="docs/images/app-finances.png">
</picture></td>
</tr>
<tr>
<td valign="top"><a href="docs/Tour.md#backups"><strong>Backups</strong></a><br>Each app's newest copy, the encrypted off-site job, the last restore test, and a printable recovery kit.<br><br><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/app-backups-dark.png">
  <img alt="Backups: last night's copy, the restore test, the off-site job, and each app's newest copy" src="docs/images/app-backups.png">
</picture></td>
<td valign="top"><a href="docs/Tour.md#settings"><strong>Settings</strong></a><br>Every setting as a form, the everyday ones first. Passwords and tokens are tested, never shown.<br><br><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/app-settings-dark.png">
  <img alt="Settings › Access: the domain, and a Cloudflare token that tested well" src="docs/images/app-settings.png">
</picture></td>
</tr>
</table>

Every screen, with what each button does: **[the tour](docs/Tour.md)**.

## Install

You need a computer that stays on (a Mac, a Windows 10 or 11 PC, a Linux machine, or a Steam Machine; 8 GB of memory runs the *Start here* apps, 16 GB is comfortable), its container runtime ([OrbStack](https://orbstack.dev) on a Mac, Docker Desktop on Windows, Docker Engine on Linux), and a free [Tailscale](https://tailscale.com) account. Within the first week, add somewhere for backups: a cloud drive's synced folder or an external drive. No domain and no router changes. [Getting Started](docs/Getting%20Started.md) walks through every step with pictures.

1. **Install the app** with one pasted line. On a Mac or Linux, in Terminal:

   ```sh
   curl -fsSL https://raw.githubusercontent.com/Snooper42/homelab-wizard/main/install.sh | sh
   ```

   On Windows, in PowerShell:

   ```powershell
   irm https://raw.githubusercontent.com/Snooper42/homelab-wizard/main/install.ps1 | iex
   ```

   Both download the newest build from [Releases](https://github.com/Snooper42/homelab-wizard/releases/latest), check it against GitHub's SHA-256 checksum, install it, and open it. The line is there because the builds don't have an Apple or Microsoft certificate yet: a browser download gets blocked, a download from Terminal or PowerShell doesn't. Both scripts are short enough to read first ([install.sh](install.sh), [install.ps1](install.ps1)).
2. **Open it and choose Set it up for me.** It makes the homelab folder (`~/Homelab`), with a strong password for every app, and starts the essentials (updates, backups, alerts).
3. **Pick what to start with** on the Welcome (Photos, Passwords, Movies and TV, Music, Files) and click **Start**. Anything else, any time: **Find an app** on Home, then **Install** on its page.
4. **Finish in Settings › Setup.** **Do the N I can do for you** runs every step that is ready; the rest say in one line what they give you. Signing in to Tailscale and installing it on your phones is the part only you can do.

You are done when every step of Setup is ticked and every app on **Home** is running. Then put Tailscale and the apps' own phone apps on each phone ([Getting Started › Set up each person's phone](docs/Getting%20Started.md#4-set-up-each-persons-phone)).

<details>
<summary><strong>Every download, and the command line</strong></summary>

| Platform | Download | Install |
|---|---|---|
| macOS (Apple Silicon and Intel) | [Releases › Latest](https://github.com/Snooper42/homelab-wizard/releases/latest) › `Homelab-Wizard-macOS-Apple-Silicon.dmg` or `Homelab-Wizard-macOS-Intel.dmg` | `install.sh` (above) picks the right one. Or open the download, drag the app to Applications, and clear the download flag once: `xattr -dr com.apple.quarantine "/Applications/Homelab Wizard.app"`. Later updates install themselves |
| Windows 10 and 11, x64 or ARM | [Releases › Latest](https://github.com/Snooper42/homelab-wizard/releases/latest) › `Homelab-Wizard-Windows-Setup.exe` | `install.ps1` (above). Or run the download (SmartScreen: More info › Run anyway, while it has no Microsoft certificate), or unzip the portable build. Later updates install themselves |
| Ubuntu, Debian, Fedora, Arch | Releases › Latest › `.deb`, `.rpm`, or `.pkg.tar.zst` | `curl -fsSL https://raw.githubusercontent.com/Snooper42/homelab-wizard/main/install.sh \| sh` picks the package and installs it; or `sudo apt install ./homelab-wizard_*.deb` (or `dnf install`, `pacman -U`). Later updates install themselves |
| SteamOS, or Linux without WebKitGTK | Releases › Latest › `Homelab-Wizard-x86_64.AppImage` | The same `install.sh` line (on SteamOS it puts the AppImage in `~/Applications`), or `chmod +x` and open it; Settings › This machine › **Add to the app menu** |

Every build carries the `homelab` CLI, so nothing else is needed. What each contains: [Releasing](docs/Releasing.md#each-platforms-build). Building it yourself: [app/README.md](app/README.md).

Prefer the command line? The same homelab from git, shown here on a Mac (on Linux, install Docker, Go and Node from your package manager; on Windows, use `homelab.cmd`):

```bash
brew install --cask orbstack     # then OrbStack › Settings › Start at login
brew install go node             # ./homelab builds itself on first run
git clone https://github.com/Snooper42/homelab-wizard.git ~/Homelab
cd ~/Homelab
./homelab doctor                 # checks the machine, the runtime, and the settings
./homelab up                     # makes .env with generated passwords, starts the essentials
./homelab setup                  # the same checklist as the app's Setup page
```

The [runbook](docs/Runbooks.md#first-time-bring-up) has every setup step as commands.

</details>

## How it works

```mermaid
flowchart TB
  you(["<b>Your phones and computers</b><br/>at home and away"])
  subgraph home["The computer at home"]
    direction LR
    wizard["<b>Homelab Wizard</b><br/>the app, and its agent<br/>in the background"]
    apps["<b>Your apps</b><br/>Photos · Passwords · Documents<br/>Films · Music · Books · …<br/>each in its own container"]
    wizard -- "installs, connects,<br/>updates, restarts" --> apps
  end
  backup[("<b>Your backups</b><br/>a cloud drive's folder,<br/>or an external drive")]
  you -- "Tailscale: private,<br/>nothing on the internet" --> apps
  wizard -- "every night,<br/>an encrypted copy" --> backup
```

The apps are free, open-source projects (Immich, Vaultwarden, Paperless-ngx, Jellyfin, Navidrome, and nearly 80 more), each running in its own container through Docker, or OrbStack on a Mac. Homelab Wizard is the part that picks them, sets them up with a strong password each, connects them to each other, and keeps them running. The traffic paths, the engine, and a night of jobs, drawn out: [Architecture](docs/Architecture.md).

The code, in three parts:

| Part | Where | What it is |
|---|---|---|
| The `homelab` CLI | [`cmd/homelab`](cmd/homelab), [`internal/`](internal) | One Go binary that does the work: install, back up, update, the watchdog, and the scheduled jobs the background agent runs |
| The desktop app | [`app/`](app) (Go, [Wails](https://wails.io)), [`web/src`](web/src) (TypeScript, Preact) | The window and the menu bar icon; it calls the same Go code as the CLI |
| The catalog | [`compose/`](compose), [`stacks/`](stacks), [`services/`](services) | Each app's container definition, its defaults, and its own page |

Each change is tested in CI on macOS, Windows, and Linux against stand-ins for Docker and the system's scheduler, with the race detector on, and the app's screens are clicked through in a browser against a fake backend, in light and dark. Every night a separate job runs the homelab on a real Docker. [CONTRIBUTING](CONTRIBUTING.md) says what to run for each kind of change.

## Where things stand

- **Proven on a Mac.** It runs a real household every day. 13 of the 18 steps of the Mac's checklist passed on Nov 3, 2026, and the nightly jobs, the off-site backups, and a restore were checked on the Mac on Dec 11 and 12. Most of what is newer has passed its tests but not yet its check there ([Known Issues](docs/Known%20Issues.md)).
- **Built and tested, not yet tried on real machines:** Windows, Linux, and SteamOS. [Host › The same on every system](docs/Host.md#the-same-on-every-system) shows what each system has shown so far.
- **On its way to 1.0:** the native iPhone and iPad app ([`apple-client/`](apple-client)), built with Xcode on your own Mac. Any phone or tablet can use the homelab's own web page instead, with alerts and a Face ID lock: Settings › **Devices** › **Pair a phone**.
- **Releases** come out with each change to the app on main, and the app updates itself from GitHub's Latest release ([Releasing](docs/Releasing.md)).

What works today, in detail: [Where things stand](docs/Where%20Things%20Stand.md). Open problems: [Known Issues](docs/Known%20Issues.md). What changed in each version: [CHANGELOG](CHANGELOG.md).

## What it replaces

A small private cloud on a computer at home. It does the jobs you would otherwise pay monthly subscriptions for, but the apps run at home and the files stay yours.

| When you want to… | Open | Instead of paying for |
|---|---|---|
| Back up phone photos and find them by face, place, or thing | Immich | iCloud+ 2 TB |
| Keep everyone's passwords | Vaultwarden (with the Bitwarden apps) | 1Password Families |
| Scan and search receipts, letters, and paperwork | Paperless-ngx | Evernote |
| See what each paycheck leaves after the bills, and your net worth | Finances, in Homelab Wizard itself | a spreadsheet, or a budgeting app |
| Sort and tag the music, films, shows, books, and audiobooks you download, and free the space they waste | Library, in Homelab Wizard itself | a music tagger, a file-renaming app |
| Plan the budget, and track investments | MoneyMatter or Actual Budget, Ghostfolio | YNAB, a portfolio tracker |
| Watch your movies and shows | Jellyfin | Netflix and others, for what you own |
| Listen to your music, audiobooks, and podcasts | Navidrome, Audiobookshelf | Spotify Family, Audible |
| Ask for a film, a show, a book, or a game, and have it turn up | Seerr, SeerrNG | |
| Keep your notes on every device | CouchDB or Syncthing, with Obsidian | Obsidian Sync |
| Recipes, groceries, chores, and to-dos | Mealie, Grocy, Vikunja | Plan to Eat, a list app, Todoist |
| Run the lights, locks, sensors, and cameras | Home Assistant, Frigate | each device's own cloud app |
| Reach everything while away, with ads blocked | Tailscale, AdGuard Home | a VPN, NextDNS |

…and [60-odd more](#what-runs). Used to the full, it can replace about **$5,029 a year** in subscriptions ([what it saves](docs/Savings.md)). Adding an app, fixing what's down, undoing an update, testing a restore, adding a person, moving to a new computer: each in the app and from a terminal, in [Everyday tasks](docs/Everyday%20Tasks.md).

## Questions

<details>
<summary><strong>Is it safe?</strong></summary>

Nothing on the computer is opened to the internet. By default the apps answer only your own devices over Tailscale's private network. With an optional domain, the apps that work away from home go through a Cloudflare tunnel and past CrowdSec, which blocks known attackers. The passwords your household keeps are encrypted in Vaultwarden; the apps' own, which Homelab Wizard makes, sit in one file only your account can read. Backups are encrypted before they leave the house. The full review: [Security](docs/Security.md). Found a hole? Please report it privately: [SECURITY.md](SECURITY.md).

</details>

<details>
<summary><strong>What if the computer breaks?</strong></summary>

The nightly backup holds the settings, passwords, documents, databases, and photos, so everything can be rebuilt elsewhere: on a new machine, the Welcome's **Restore it from a backup** (or `./homelab rebuild <backup folder>`) brings the homelab back from the backups alone, each app on the version that wrote its data. If the photos, books, Jellyfin's library or synced files were lost too, it names each one to restore from its own backup. Backups › **Recovery kit** prints where the backups and passphrases are. Movies and music on the media drive are not backed up (too large) and can be obtained again. [Disaster Recovery](docs/Disaster%20Recovery.md) has each case.

</details>

<details>
<summary><strong>Do I need a domain?</strong></summary>

No. Every new homelab starts in Home mode: each app gets an `https://` address on your tailnet, at home and away. A domain adds short names (`photos.example.com`) and lets chosen apps open without Tailscale; add one any time ([Getting Started](docs/Getting%20Started.md#later-a-domain-of-your-own)).

</details>

<details>
<summary><strong>Will it fit on my computer?</strong></summary>

The install plan adds up the memory the apps you picked need and warns before they would not fit beside the system and everyday apps. On 8 GB, the *Start here* picks fit; Immich's face and smart search is the one to add with care.

</details>

<details>
<summary><strong>How does it stay up to date?</strong></summary>

The app looks for updates every 15 minutes and when its window comes forward. A line at the top of the window then says *Homelab Wizard … is ready*: **What's new** shows the patch notes, **Update now** puts the homelab files and the new app in place and opens it again, keeping your settings, data, and own apps (`./homelab upgrade` in a terminal). The apps themselves update overnight, each with a fresh database dump first; an update that leaves an app unwell is rolled back by itself. [Upgrading](docs/Upgrading.md) says what each version asks of you, if anything.

</details>

<details>
<summary><strong>I already run some of these apps in Docker.</strong></summary>

`./homelab detect` finds them, and `./homelab adopt <app>` moves each into the homelab with its data (all at once: Home › More… › **Move apps in**); `./homelab cleanup` (Home › More… › **Clean up old containers**) removes the old containers once all is well ([Commands](docs/Commands.md)).

</details>

## What runs

Over 80 apps in nine categories: the baseline ones start with the homelab, the rest are an **Install** on their page (Home › **Find an app**, or `./homelab install <app>`) away. Each name links to the app's own page: ports, data folders, everyday use, useful commands, its API, and how it is backed up and fixed.

<details>
<summary><strong>Every app, by category: what it does, how it starts, its address, and what it replaces</strong></summary>

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
### Network

| App | What it does | Runs | Address | Replaces |
|---|---|---|---|---|
| [Nginx Proxy Manager](<services/network/Nginx Proxy Manager.md>) | Reverse proxy and TLS for every hostname, with CrowdSec blocking built in | Baseline | https://npm.example.com | ngrok Hobbyist |
| [AdGuard Home](<services/network/AdGuard Home.md>) | LAN DNS with ad blocking; answers *.domain with this Mac's address | Baseline | https://ads.example.com | NextDNS Pro |
| [Ad blocking on the tailnet](<services/network/Ad blocking on the tailnet.md>) | Sends DNS from your Tailscale devices to AdGuard Home, so ads are blocked at home and away | Optional: `./homelab install tailnet-dns` |  |  |
| [Tailscale](<services/network/Tailscale.md>) | Reach the home network from anywhere, privately, without opening router ports | Optional: `./homelab install tailscale` |  |  |
| [Speedtest Tracker](<services/network/Speedtest Tracker.md>) | Measures the internet connection on a schedule and keeps the history | Optional: `./homelab install speedtest-tracker` | https://speedtest.example.com |  |
| [Cloudflare Tunnel](<services/network/Cloudflare Tunnel.md>) | Publishes the public apps through Cloudflare without opening router ports | Baseline |  | ngrok Hobbyist |

### Security

| App | What it does | Runs | Address | Replaces |
|---|---|---|---|---|
| [CrowdSec](<services/security/CrowdSec.md>) | Reads the proxy's logs, bans attackers, and pulls the community blocklist | Baseline |  | Cloudflare Pro (WAF) |
| [Vaultwarden](<services/security/Vaultwarden.md>) | Password manager for the Bitwarden apps | Baseline | https://passwords.example.com | 1Password Families |
| [Uptime Kuma](<services/security/Uptime Kuma.md>) | Watches every app and alerts through ntfy when one goes down | Baseline | https://uptime.example.com | UptimeRobot Solo |
| [ntfy](<services/security/ntfy.md>) | Push notifications for alerts from every other service | Baseline | https://ntfy.example.com | Pushbullet Pro |
| [Pocket ID](<services/security/Pocket ID.md>) | One sign-in with passkeys for the household's apps (OpenID Connect) | Optional: `./homelab install pocket-id` | https://id.example.com |  |
| [Frigate](<services/security/Frigate.md>) | Cameras recorded on this machine, with person, car, and animal detection | Optional: `./homelab install frigate` | https://cameras.example.com | Google Home Premium Standard (formerly Nest Aware) |

### System

| App | What it does | Runs | Address | Replaces |
|---|---|---|---|---|
| [Duplicati](<services/system/Duplicati.md>) | Encrypted, versioned backups to Proton Drive | Baseline | https://backups.example.com | Backblaze Personal Backup |
| [Kopia](<services/system/Kopia.md>) | A second, independent backup beside Duplicati, to another drive | Optional: `./homelab install kopia` | https://kopia.example.com |  |
| [Homarr](<services/system/Homarr.md>) | Dashboard with live container status | Optional: `./homelab install homarr` | https://homarr.example.com |  |
| [Homepage](<services/system/Homepage.md>) | Simple dashboard of links and widgets | Optional: `./homelab install homepage` | https://homepage.example.com |  |
| [Dozzle](<services/system/Dozzle.md>) | Live logs of every container, in the browser | Optional: `./homelab install dozzle` | this computer only | Papertrail (paid plan) |
| [Beszel](<services/system/Beszel.md>) | How this machine and its apps are doing over time, with alerts | Optional: `./homelab install beszel` | https://monitor.example.com |  |
| [Beszel agent](<services/system/Beszel agent.md>) | Reads this machine and its containers for Beszel | Optional: `./homelab install beszel-agent` |  |  |
| [Phone companion](<services/system/Phone companion.md>) | Status, alerts, backups, and Finances on your phones, each paired with a code; home network and tailnet only | Native app | https://homelab.example.com |  |

### Cloud & Files

| App | What it does | Runs | Address | Replaces |
|---|---|---|---|---|
| [File Browser](<services/cloud and files/File Browser.md>) | Browse and share files on the media drive | Optional: `./homelab install filebrowser` | https://files.example.com | Dropbox Plus |
| [Syncthing](<services/cloud and files/Syncthing.md>) | Keeps folders in sync between your devices, with no cloud in between | Optional: `./homelab install syncthing` | https://sync.example.com |  |
| [CouchDB](<services/cloud and files/CouchDB.md>) | Syncs Obsidian notes to the iPhone and iPad (Self-hosted LiveSync) | Optional: `./homelab install couchdb` | tailnet only | Obsidian Sync |
| [Baikal](<services/cloud and files/Baikal.md>) | Calendars and contacts for every phone and computer (CalDAV and CardDAV) | Optional: `./homelab install baikal` | https://dav.example.com |  |
| [PairDrop](<services/cloud and files/PairDrop.md>) | AirDrop between any devices on the home network, from the browser | Optional: `./homelab install pairdrop` | https://drop.example.com |  |
| [PsiTransfer](<services/cloud and files/PsiTransfer.md>) | Send large files to anyone with a link that expires | Optional: `./homelab install psitransfer` | https://send.example.com | WeTransfer Starter |
| [Dawarich](<services/cloud and files/Dawarich.md>) | Where you have been, from the phone's location history, on a map with trips and stats | Optional: `./homelab install dawarich` | https://location.example.com |  |
| [Immich](<services/cloud and files/Immich.md>) | Photo and video backup with face and object search | Baseline | https://photos.example.com | iCloud+ 2 TB |
| [Nextcloud](<services/cloud and files/Nextcloud.md>) | The family's shared files, synced to every phone and computer | Optional: `./homelab install nextcloud` | https://cloud.example.com | Dropbox Plus |

### Documents

| App | What it does | Runs | Address | Replaces |
|---|---|---|---|---|
| [FreshRSS](<services/documents/FreshRSS.md>) | RSS reader | Optional: `./homelab install freshrss` | https://freshrss.example.com | Feedly Pro |
| [Stirling PDF](<services/documents/Stirling PDF.md>) | Merge, split, convert, and sign PDFs | Optional: `./homelab install stirling-pdf` | https://pdf.example.com | Adobe Acrobat Pro |
| [Open WebUI](<services/documents/Open WebUI.md>) | Private AI chat with models that run on this machine (Ollama) | Optional: `./homelab install open-webui` | https://ai.example.com | ChatGPT Plus |
| [Changedetection.io](<services/documents/Changedetection.io.md>) | Watches web pages for price drops, restocks, and changes, and tells you through ntfy | Optional: `./homelab install changedetection` | https://watch.example.com | changedetection.io (hosted) |
| [Memos](<services/documents/Memos.md>) | Quick notes from any device, with tags and search | Optional: `./homelab install memos` | https://notes.example.com |  |
| [Kiwix](<services/documents/Kiwix.md>) | Wikipedia and other reference libraries, readable offline | Optional: `./homelab install kiwix` | https://kiwix.example.com |  |
| [Docmost](<services/documents/Docmost.md>) | The household wiki, with pages, spaces, comments, and diagrams | Optional: `./homelab install docmost` | https://wiki.example.com | Notion Plus |
| [Karakeep](<services/documents/Karakeep.md>) | Saved links and read-later, with full-page archives and search | Optional: `./homelab install karakeep` | https://links.example.com | Raindrop.io Pro |
| [Linkwarden](<services/documents/Linkwarden.md>) | Bookmarks for the household, each page kept as a screenshot, a PDF, and text | Optional: `./homelab install linkwarden` | https://bookmarks.example.com | Raindrop.io Pro |
| [Paperless-ngx](<services/documents/Paperless-ngx.md>) | Scanned documents with OCR and full-text search | Baseline | https://docs.example.com | Evernote Advanced |
| [Paperless-AI](<services/documents/Paperless-AI.md>) | Titles, tags, and correspondents for Paperless-ngx's documents, from an AI model | Optional: `./homelab install paperless-ai` | https://docs-ai.example.com |  |

### Finance

| App | What it does | Runs | Address | Replaces |
|---|---|---|---|---|
| [Wallos](<services/finance/Wallos.md>) | Every subscription you still pay for, with renewal dates and the yearly total | Optional: `./homelab install wallos` | https://subscriptions.example.com | Rocket Money Premium |
| [Actual Budget](<services/finance/Actual Budget.md>) | An envelope budget, lighter than MoneyMatter, with the same budget on every device | Optional: `./homelab install actual-budget` | https://actual.example.com | YNAB |
| [MoneyMatter](<services/finance/MoneyMatter.md>) | Budget tracker | Baseline | https://money.example.com | YNAB |
| [Firefly III](<services/finance/Firefly III.md>) | A full household ledger, with budgets, bills, rules, and reports | Optional: `./homelab install firefly-iii` | https://firefly.example.com | Monarch Money Core |
| [Firefly III importer](<services/finance/Firefly III importer.md>) | Brings bank files (CSV, CAMT) into Firefly III | Optional: `./homelab install firefly-iii-importer` | https://firefly-import.example.com |  |
| [Ghostfolio](<services/finance/Ghostfolio.md>) | Investments and net worth across every account, with performance and dividends | Optional: `./homelab install ghostfolio` | https://invest.example.com | Ghostfolio Premium |

### Media

| App | What it does | Runs | Address | Replaces |
|---|---|---|---|---|
| [Navidrome](<services/media/Navidrome.md>) | Music server for the Subsonic apps and Feishin | Baseline | https://navidrome.example.com | Spotify Premium Family |
| [Feishin](<services/media/Feishin.md>) | Web music player for Navidrome | Baseline | https://music.example.com | Spotify Premium Family |
| [beets](<services/media/beets.md>) | Tags, renames, and organizes music into the library Navidrome plays | Optional: `./homelab install beets` | this computer only |  |
| [Audiobookshelf](<services/media/Audiobookshelf.md>) | Audiobooks and podcasts | Baseline | https://audiobooks.example.com | Audible Premium Plus, Pocket Casts Plus |
| [Calibre-Web Automated](<services/media/Calibre-Web Automated.md>) | E-book library and reader that adds, converts and sends books | Baseline | https://books.example.com | Kindle Unlimited |
| [Komga](<services/media/Komga.md>) | Comics and manga reader | Baseline | https://comics.example.com | Marvel Unlimited, DC Universe Infinite |
| [Kavita](<services/media/Kavita.md>) | Books, comics, and manga reader | Optional: `./homelab install kavita` | https://kavita.example.com |  |
| [Jellyfin in a container](<services/media/Jellyfin in a container.md>) | Movies and TV in a container, the Jellyfin for SteamOS; elsewhere the native Jellyfin can use the graphics for transcoding | Optional: `./homelab install jellyfin-container` | https://jellyfin.example.com |  |
| [Dispatcharr](<services/media/Dispatcharr.md>) | Live TV channels and their guide, for Jellyfin | Optional: `./homelab install dispatcharr` | https://livetv.example.com |  |
| [RomM](<services/media/RomM.md>) | The game library, with artwork, saves, and play in the browser | Optional: `./homelab install romm` | https://games.example.com | Nintendo Switch Online + Expansion Pack |
| [Jellyfin](<services/media/Jellyfin.md>) | Movies and TV, installed natively (not in a container) so it can use hardware transcoding | Native app | https://jellyfin.example.com | Plex Pass, Netflix Standard, Hulu (No Ads), Disney+ Premium, HBO Max Standard, Peacock Premium Plus, Paramount+ Premium, Apple TV |

### Media Automation

| App | What it does | Runs | Address | Replaces |
|---|---|---|---|---|
| [Prowlarr](<services/media automation/Prowlarr.md>) | Indexer manager for the *arr apps | Optional: `./homelab install prowlarr` | https://prowlarr.example.com |  |
| [Sonarr](<services/media automation/Sonarr.md>) | TV show automation | Optional: `./homelab install sonarr` | https://sonarr.example.com | Trakt VIP |
| [Radarr](<services/media automation/Radarr.md>) | Movie automation | Optional: `./homelab install radarr` | https://radarr.example.com | Trakt VIP |
| [Lidarr](<services/media automation/Lidarr.md>) | Music automation | Optional: `./homelab install lidarr` | https://lidarr.example.com |  |
| [Bazarr](<services/media automation/Bazarr.md>) | Subtitles for Sonarr and Radarr | Optional: `./homelab install bazarr` | https://bazarr.example.com |  |
| [Tdarr](<services/media automation/Tdarr.md>) | Shrinks the media library by converting films and shows to a smaller format | Optional: `./homelab install tdarr` | https://tdarr.example.com |  |
| [FlareSolverr](<services/media automation/FlareSolverr.md>) | Solves Cloudflare challenges for Prowlarr's indexers (http://flaresolverr:8191) | Optional: `./homelab install flaresolverr` |  |  |
| [Seerr](<services/media automation/Seerr.md>) | Media requests for Jellyfin (successor to Overseerr and Jellyseerr) | Optional: `./homelab install seerr` | https://seerr.example.com | Trakt VIP |
| [LazyLibrarian](<services/media automation/LazyLibrarian.md>) | E-book and audiobook automation | Optional: `./homelab install lazylibrarian` | https://lazylibrarian.example.com |  |
| [qBittorrent](<services/media automation/qBittorrent.md>) | Torrent client; it has no network except the ProtonVPN tunnel | Optional: `./homelab install qbittorrent` | https://qbittorrent.example.com |  |
| [SABnzbd](<services/media automation/SABnzbd.md>) | Usenet downloader, preferred over torrents; it has no network except the ProtonVPN tunnel | Optional: `./homelab install sabnzbd` | https://sabnzbd.example.com |  |
| [DroppedNeedle](<services/media automation/DroppedNeedle.md>) | Music requests and discovery | Optional: `./homelab install droppedneedle` | https://droppedneedle.example.com |  |
| [slskd](<services/media automation/slskd.md>) | Music from Soulseek; it has no network except the ProtonVPN tunnel | Optional: `./homelab install slskd` | https://slskd.example.com |  |
| [SeerrNG](<services/media automation/SeerrNG.md>) | Book and audiobook requests on one page | Optional: `./homelab install seerrng` | https://seerrng.example.com |  |
| [ChaptarrNG](<services/media automation/ChaptarrNG.md>) | Finds the books and audiobooks SeerrNG is asked for | Optional: `./homelab install chaptarrng` | https://chaptarrng.example.com |  |
| [ROMarrNG](<services/media automation/ROMarrNG.md>) | Finds the games SeerrNG is asked for | Optional: `./homelab install romarrng` | https://romarrng.example.com |  |
| [Kapowarr](<services/media automation/Kapowarr.md>) | Follows comic series and fetches new issues | Optional: `./homelab install kapowarr` | https://kapowarr.example.com |  |
| [Pinchflat](<services/media automation/Pinchflat.md>) | YouTube channels and playlists, saved for Jellyfin | Optional: `./homelab install pinchflat` | https://pinchflat.example.com |  |
| [Decypharr](<services/media automation/Decypharr.md>) | Films, shows, and music from TorBox | Optional: `./homelab install decypharr` | https://decypharr.example.com |  |
| [Gluetun](<services/media automation/Gluetun.md>) | ProtonVPN tunnel that qBittorrent's, SABnzbd's and slskd's traffic is forced through | Optional: `./homelab install gluetun` |  |  |
| [ReadMeABook](<services/media automation/ReadMeABook.md>) | Audiobook requests | Optional: `./homelab install readmeabook` | https://readmeabook.example.com |  |

### Household

| App | What it does | Runs | Address | Replaces |
|---|---|---|---|---|
| [Mealie](<services/household/Mealie.md>) | Recipes and meal planning | Optional: `./homelab install mealie` | https://mealie.example.com | Plan to Eat |
| [Vikunja](<services/household/Vikunja.md>) | To-do lists and projects, shared with the household | Optional: `./homelab install vikunja` | https://todo.example.com | Todoist Pro |
| [Home Assistant](<services/household/Home Assistant.md>) | Smart-home hub for lights, locks, sensors, and automations | Optional: `./homelab install home-assistant` | https://home.example.com | Homey Premium |
| [Grocy](<services/household/Grocy.md>) | Groceries and household stock, chores, and shared to-dos | Optional: `./homelab install grocy` | https://grocy.example.com | AnyList Complete (household) |
| [Homebox](<services/household/Homebox.md>) | What you own, where it is, and its receipts, serial numbers, and warranties | Optional: `./homelab install homebox` | https://inventory.example.com |  |
| [Tandoor](<services/household/Tandoor.md>) | Recipes with meal planning, shopping lists, and nutrition | Optional: `./homelab install tandoor` | https://recipes.example.com | Plan to Eat |

84 apps: 16 baseline (started by `./homelab up`), 66 optional, 2 native. Databases and caches that apps need start with them and are not listed.
<!-- END homelab:generated -->

</details>

## Getting help

**Fix it** on Home (or `./homelab fix`) puts right what usually goes wrong. Otherwise see [Troubleshooting](docs/Troubleshooting.md) and [Known Issues](docs/Known%20Issues.md), then make a diagnostics report (Settings › This Mac › **Make a diagnostics report**, or `./homelab report`; passwords and tokens are removed), read it, and attach it to a [bug report](https://github.com/Snooper42/homelab-wizard/issues/new/choose). Never paste `.env`, a token, or a password. A security problem goes privately instead ([SECURITY.md](SECURITY.md)).

## Documentation

| If you want to… | Read |
|---|---|
| Set it up, step by step, without code | [Getting Started](docs/Getting%20Started.md) |
| See what works today, and what has been tried on a real machine | [Where things stand](docs/Where%20Things%20Stand.md) |
| Fix something | [Troubleshooting](docs/Troubleshooting.md), [Known Issues](docs/Known%20Issues.md) |
| Run it day to day | [Everyday tasks](docs/Everyday%20Tasks.md), [Runbooks](docs/Runbooks.md), [Backups](docs/Backups.md), [Monitoring](docs/Monitoring.md), [Automation](docs/Automation.md), [Library](docs/Tidy%20Up.md) |
| Recover from a lost machine, or move to a new one | [Disaster Recovery](docs/Disaster%20Recovery.md) |
| Look up an app, an address, or a setting | [Services](docs/Services.md), [Inventory](docs/Inventory.md), [Environment](docs/Environment.md), [Commands](docs/Commands.md) |
| See what leaves your computer, and how it is kept safe | [Privacy](docs/Privacy.md), [Security](docs/Security.md) |
| Understand how it works | [Architecture](docs/Architecture.md), [Networking](docs/Networking.md), [Storage](docs/Storage.md), [Host](docs/Host.md) |
| See what works on a phone | [What each device can do](docs/Parity.md) |
| Try a new build on a real machine | [Testing](docs/Testing.md), [Upgrading](docs/Upgrading.md) |
| Change the code or add an app | [CONTRIBUTING](CONTRIBUTING.md), [Contributing (services)](docs/Contributing.md), [Maintainer Guide](docs/Maintainer%20Guide.md), [Decisions](docs/Decisions.md) |

Everything else is in the [knowledge base index](docs/README.md).

## Development

`make check` before every commit (`make help` lists the rest); [CONTRIBUTING](CONTRIBUTING.md) says what to run for each kind of change. Patch notes: [CHANGELOG](CHANGELOG.md). What comes next: [Roadmap](docs/Roadmap.md).

## License

[MIT](LICENSE). Each app the homelab runs keeps its own license.
