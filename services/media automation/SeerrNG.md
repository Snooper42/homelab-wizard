---
version: 0.68.0
---

# SeerrNG

Book and audiobook requests on one page.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `seerrng` in `compose/media-automation.yaml` (project `homelab_media_automation`) |
| Image | `ghcr.io/snapetech-org/seerrng:latest` |
| Category | Media Automation |
| Starts with `./homelab up` | No: optional, `./homelab install seerrng` |
| Address | https://seerrng.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:5056 (`SEERRNG_PORT`) |
| Depends on | `chaptarrng` |
| Data | `data/appdata/seerrng` → `/app/config` |
| Database dump | Daily by `./homelab backup` into `recovery-staging/databases/seerrng` |
| Updates | Nightly at 4 AM, with a copy of its data first |
<!-- END homelab:generated -->

## Purpose

Asking for a book, an audiobook or both, from a phone or a computer: search for a title, press **Request**, and it turns up in Books and Audiobooks. [ChaptarrNG](<ChaptarrNG.md>) finds and downloads it, and [Library](<../../docs/Tidy Up.md>) files it.

It is a fork of [Seerr](<Seerr.md>), which keeps films and shows: Connect apps turns on only books here, and games when [ROMarrNG](<ROMarrNG.md>) is installed.

## Setup

1. Make a free account at [hardcover.app](https://hardcover.app) and copy its key (Account settings, Hardcover API).
2. `./homelab install seerrng`. It asks for that key, and installs ChaptarrNG with it.
3. **Connect apps** (`./homelab wire --apply --jellyfin-user NAME`) signs it in with your Jellyfin administrator, turns on books and audiobooks, and connects ChaptarrNG, Prowlarr and qBittorrent. Prowlarr needs at least one site that has books.
4. People sign in with their Jellyfin name and password. What they ask for needs no approval.

## How it works

- A finished book goes in a folder of ChaptarrNG's in downloads. Library files it within minutes, and the request then says *Available*.
- When only the book or only the audiobook has been found, the request stays *Processing* until the other is.
- It asks ChaptarrNG with a key of its own (`CHAPTARRNG_SEERR_KEY`), which can't delete or change settings.
- It can sleep when nobody uses it, with ChaptarrNG (Home › Analytics › Memory). It stays awake for a week after a request that is still on its way.

## Where things live

| What | Where |
|---|---|
| Settings, with its keys | `data/appdata/seerrng/settings.json` |
| People and requests | `data/appdata/seerrng/db/db.sqlite3` |

## Backup

Its database is dumped each night (`homelab backup`); `data/appdata/seerrng` is in the Homelab AppData job.

## Troubleshooting

| Symptom | Fix |
|---|---|
| A search finds nothing | ChaptarrNG isn't running, or Hardcover refused the key: Settings, *Hardcover API key*, **Test** |
| A request stays *Processing* | No site has it yet; it is looked for again as new books come in. Add a site with books in Prowlarr |

## Learn more

- [SeerrNG on GitHub](https://github.com/snapetech-org/seerrng)
