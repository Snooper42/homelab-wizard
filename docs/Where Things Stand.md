# Where things stand

What Homelab Wizard does today, what has been tried on a real machine, and what has only passed tests so far. Written Dec 29, 2026, at release v0.79.8. The detail behind each line is in [Testing](<Testing.md#waiting-for-real-hardware>), [Known Issues](<Known Issues.md>) and [What each device can do](<Parity.md>).

## In one paragraph

The homelab runs a real household on a Mac every day. The Mac's checklist was last run on **Nov 3, 2026: 13 of its 18 steps passed**, and the other five haven't been run yet. On **Dec 11 and 12** the owner checked the riskiest parts there: the nightly jobs under `launchd`, Duplicati's jobs and restores, backups into Proton Drive, and the apps' wiring all worked (v0.58.9 and v0.59.3). Every change to the app on main ships as a release, over 600 since the checklist, each tested against stand-ins for Docker and the Mac's scheduler, and every night CI runs the homelab against a real Docker Engine on Linux. Neither proves the Mac, so about 260 newer fixes still wait for their check there. The Windows PC and the Steam Machine haven't had a step run yet.

## What it does

| Part | What the household gets | Where it runs |
|---|---|---|
| **Home** | Every app, live: what runs, what needs a look, Start, its problems and its page | The desktop app, the web page on any phone or computer, the iPhone and iPad app |
| **Backups** | A copy every night, encrypted before it leaves the house, and a monthly reminder to test a restore | The same, plus `./homelab backup` |
| **Updates** | Each app's data copied first, then the update overnight, with a one-click undo; the app itself updates from GitHub's Latest release | The desktop app, the web page, the background agent |
| **Watchdog and alerts** | A check every 15 minutes that restarts what hangs, and a push to the phone when something needs you | The background agent, ntfy, the web page's own notifications |
| **Finances** | The household's money paycheck by paycheck: transactions, bills, budgets, net worth, with a bank connection if you turn one on | The desktop app; the iPhone and iPad app and the web page for the devices you allow |
| **Library** | The music, films, shows, books, comics and games you download, sorted and kept small | The desktop app, the web page, the iPhone and iPad app, the background agent |
| **Adding apps** | 84 apps in nine categories: 16 start with the homelab, 66 are an **Install** away, 2 are native | The desktop app, the web page, `./homelab install <app>` |
| **Problems, in plain words** | What an app's log says is wrong and how to fix it, and **Explain this** by Ollama on this computer; nothing leaves the house | An app's page |

## Tried on a real machine

| Machine | Steps passed | Last run | Not yet run |
|---|---|---|---|
| The Mac (where the homelab lives) | 13 of 18 | Nov 3, 2026; the parts below on Dec 11 and 12 | M5 alerts with the app closed, M7 the drives' health, M10 Paperless-AI without Ollama, M11 a camera in Frigate and Home Assistant, M18 Beszel |
| The Windows PC | 0 of 23 | — | All of them. The owner ran the homelab on Windows for a while this autumn, but not step by step |
| The Steam Machine | 0 of 17 | — | All of them |
| The iPhone and iPad | Not tracked step by step | — | Built with Xcode on the owner's Mac, not from the App Store; with a free Apple ID it needs a rebuild every 7 days |

Verified on the Mac in December, each with the owner's own output in [Known Issues](<Known Issues.md>): the scheduled jobs under `launchd` (ISSUE-0005), Duplicati's jobs, restores and repairs through its API (ISSUE-0016), Duplicati writing into the Proton Drive folder (ISSUE-0003), the disk space readings (ISSUE-0018), a home-only app kept off the internet (ISSUE-0025), the household's DNS when the Mac's address moves (ISSUE-0027, ISSUE-0028), and the apps' wiring, all but the Usenet server (ISSUE-0015).

## Tested only against stand-ins

These pass CI but haven't run on the real thing yet. Each is an open item in [Known Issues](<Known Issues.md>), beside the newer ones marked *READY FOR MAC VERIFICATION* there:

- **Updates started from the app on the Mac** (ISSUE-0017), and installing and updating on Windows and Linux (ISSUE-0021).
- **The menu bar item against real apps** (ISSUE-0015), and the domain set-up against the live services (ISSUE-0004): partly done.
- **The release builds opened** on a Mac, a Windows PC and SteamOS (ISSUE-0014): partly done.
- **The custom proxy image** (ISSUE-0001): built and run on Linux, not yet on the Mac.
- **Two fixes waiting on a check:** an alert when OrbStack itself is down (ISSUE-0006), and alerts reaching the phone away from home (ISSUE-0011).

Known and accepted: nothing starts after a restart until someone logs in (ISSUE-0007), each device's DNS is set by hand with a domain (ISSUE-0008), MoneyMatter's images run under Rosetta (ISSUE-0009), Immich's machine learning runs on the processor (ISSUE-0010), a cloud drive's own quota can't be read (ISSUE-0019), and Vaultwarden's web vault is blank in LibreWolf (ISSUE-0020).

## What's happening now

Work goes on in parts side by side: the app itself, asking for something and playing it, checks on the real Mac, and these docs. The iPhone and iPad app is part of 1.0 again since Dec 21, 2026. The Ollama log explanations and new catalog apps are frozen, but for the ones `CLAUDE.md` names; it has the rules.

## How to bring this page up to date

After a run of [Testing](<Testing.md#waiting-for-real-hardware>) on a machine, change its row in *Tried on a real machine*. When an item in [Known Issues](<Known Issues.md>) is resolved, take its line out of *Tested only against stand-ins*. Change the release and the date at the top at the same time.
