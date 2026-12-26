---
version: 0.68.0
---

# ROMarrNG

Finds the games [SeerrNG](<SeerrNG.md>) is asked for.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `romarrng` in `compose/media-automation.yaml` (project `homelab_media_automation`) |
| Image | `ghcr.io/snapetech-org/romarrng:latest` |
| Category | Media Automation |
| Starts with `./homelab up` | No: optional, `./homelab install romarrng` |
| Address | https://romarrng.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:6868 (`ROMARRNG_PORT`) |
| Data | `data/appdata/romarrng` → `/config`<br>`/Volumes/Media/downloads` → `/downloads` |
| Database dump | Daily by `./homelab backup` into `recovery-staging/databases/romarrng` |
| Updates | Nightly at 4 AM, with a copy of its data first |
<!-- END homelab:generated -->

## Purpose

What Radarr is for films, for games: it searches the sites in [Prowlarr](<Prowlarr.md>), hands the download to [qBittorrent](<qBittorrent.md>), and takes the finished game. People don't need its page; they ask in SeerrNG, under Games.

It can't write to Games. A finished game goes in `romarrng` in `${DOWNLOADS_ROOT}`, in a folder for its console, and [Library](<../../docs/Tidy Up.md>) files it where [RomM](<../media/RomM.md>) reads it.

## Setup

`./homelab install romarrng`, then **Connect apps**. It asks for nothing. Connect apps fetches the lists of games, connects Prowlarr and qBittorrent, and turns on Games in SeerrNG. Prowlarr needs at least one site that has games: which ones, and what you download, is up to you.

## How it works

- The lists of games are No-Intro's and Redump's, as the [libretro project](https://github.com/libretro/libretro-database) publishes them (CC BY-SA 4.0). One English release of each game is kept, and they are fetched again every three months.
- 27 consoles, the ones Library files: Nintendo from the NES to the Wii and 3DS, Sega, PlayStation 1 and 2, PSP, Atari and more. Not Switch.
- It never fetches BIOS files, and never touches saves.
- A game stays filed once Library has moved it: it isn't downloaded again.
- Its sign-in, its key and SeerrNG's own key to it are made at install.
- It sleeps and wakes with SeerrNG.

## Where things live

| What | Where |
|---|---|
| Settings and its keys | `data/appdata/romarrng/romarr.json` |
| Lists of games | `data/appdata/romarrng/dats` |
| Games it fetched, until Library files them | `${DOWNLOADS_ROOT}/romarrng` |

## Backup

Its database is dumped each night (`homelab backup`); `data/appdata/romarrng` is in the Homelab AppData job.

## Troubleshooting

| Symptom | Fix |
|---|---|
| Connect apps: *the lists of games couldn't be fetched* | No internet, or GitHub is down: connect again later |
| SeerrNG has no Games | Connect apps once SeerrNG is signed in to Jellyfin |
| SeerrNG says a game failed | No site has it yet. It is looked for again after six hours, then daily for a month |
| Nothing is ever found | No site in Prowlarr has games: add one |

## Learn more

- [ROMarrNG on GitHub](https://github.com/snapetech-org/ROMarrNG)
