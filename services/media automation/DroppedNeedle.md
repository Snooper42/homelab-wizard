---
version: 0.68.0
---

# DroppedNeedle

Music requests and discovery.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `droppedneedle` in `compose/media-automation.yaml` (project `homelab_media_automation`) |
| Image | `droppedneedle/droppedneedle:latest` |
| Category | Media Automation |
| Starts with `./homelab up` | No: optional, `./homelab install droppedneedle` |
| Address | https://droppedneedle.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:8688 (`DROPPEDNEEDLE_PORT`) |
| Data | `data/appdata/droppedneedle/config` → `/app/config`<br>`droppedneedle-cache (volume)` → `/app/cache`<br>`data/appdata/droppedneedle/plugins` → `/app/plugins`<br>`data/appdata/droppedneedle/imports` → `/app/imports`<br>`/Volumes/Media/downloads` → `/data`<br>`/Volumes/Media/music, read-only` → `/music` |
| Database dump | Daily by `./homelab backup` into `recovery-staging/databases/droppedneedle` |
| Updates | Nightly at 4 AM, with a copy of its data first |
<!-- END homelab:generated -->

## Purpose

Music requests and discovery: search for an album or a single, follow artists, and get a weekly list of new music, from a phone or a computer. DroppedNeedle fetches what's asked from [slskd](<slskd.md>), or from Usenet through [SABnzbd](<SABnzbd.md>) and [Prowlarr](<Prowlarr.md>), and [Library](<../../docs/Tidy Up.md>) files it into Music, with Undo, like any download. Navidrome then plays it.

It never writes to Music: Music is mounted read only, so it knows what you own and nothing more.

## Setup

1. `./homelab install droppedneedle` (with slskd: `./homelab install droppedneedle slskd`). Install makes its admin login (`DROPPEDNEEDLE_USER`, `DROPPEDNEEDLE_PASSWORD`).
2. **Connect apps** (`./homelab wire`) does the rest:
   - makes its first account with that login (⚙ Sign-in details shows it);
   - gives it two library folders: `${DOWNLOADS_ROOT}/droppedneedle`, where it files what it fetches, first, and Music, read only;
   - keeps upgrades off, and fetches what Library keeps: MP3 at 256k or more first, lossless last, as Library stores new lossless music as 256k AAC (`TIDY_SHRINK_LOSSLESS`); with lossless kept, lossless first;
   - turns its own tag writing on import off: Library tags what it files;
   - connects slskd (`gluetun:5030`, with `SLSKD_API_KEY`); with SABnzbd and Prowlarr, Usenet search through Prowlarr and downloads in SABnzbd under its own category (`droppedneedle`, in `${DOWNLOADS_ROOT}/droppedneedle-usenet`);
   - with Navidrome's admin in `.env` (`NAVIDROME_ADMIN_USER`, `NAVIDROME_ADMIN_PASSWORD`), plays through Navidrome, its playlist export off (it would write into Music).
3. Each person makes their own account on its page, or an admin adds them under Settings › Users.

## How it works

- A request goes to slskd first, then Usenet. The finished song lands in slskd's folder (`${DOWNLOADS_ROOT}/soulseek`) or SABnzbd's (`droppedneedle-usenet`); Library's inbox leaves both alone while DroppedNeedle is installed, stopped or running, and DroppedNeedle moves each song into `${DOWNLOADS_ROOT}/droppedneedle`, named by its naming script. Library's inbox files that folder into Music, after 5 minutes without changes.
- It goes on looking for an album nobody shares, but gives up on a single song after a few tries. Homelab Wizard has it try those again once a day; one you cancel or clear stays that way.
- Downloads and its folder are one mount (`/data`), so its move is a rename, not a copy.
- Your ripped music is never renamed, retagged, replaced or deleted by it: it has no way to write there.
- Downloads you start yourself on slskd's page also wait for DroppedNeedle while it's installed.

## Where things live

| What | Where |
|---|---|
| Accounts, settings, library index | `/app/cache/library.db`, in the Docker volume `droppedneedle-cache`: its database refuses a folder shared from the Mac |
| Its encryption key | `data/appdata/droppedneedle/config` |
| What it has fetched, until Library files it | `${DOWNLOADS_ROOT}/droppedneedle` |

## Backup

Its database is dumped each night with the others (`homelab backup`); `data/appdata/droppedneedle` is in the Homelab AppData job. The music it fetched is in Music once Library files it.

## Troubleshooting

| Symptom | Fix |
|---|---|
| Connect apps: *its first account was made by hand* | Put that account's password in Settings (`DROPPEDNEEDLE_PASSWORD`), then connect again |
| Connect apps: *it asks for the code in its log* | It found a backup from version 2: open its page and make the first account with the login in Sign-in details |
| A request waits on Downloads | slskd or SABnzbd isn't running; start it, or connect apps again |
| An album shows twice in DroppedNeedle | Once from its folder in downloads, once from Music after Library filed it. Its scan marks the first missing; if it holds that back because most of the folder went at once, confirm it under Library Management › Scanning |

## Learn more

- [DroppedNeedle on GitHub](https://github.com/HabiRabbu/DroppedNeedle) and its [docs](https://github.com/HabiRabbu/DroppedNeedle/tree/main/docs)
