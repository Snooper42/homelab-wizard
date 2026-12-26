---
version: 0.68.0
---

# ChaptarrNG

Finds the books and audiobooks [SeerrNG](<SeerrNG.md>) is asked for.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `chaptarrng` in `compose/media-automation.yaml` (project `homelab_media_automation`) |
| Image | `ghcr.io/snapetech-org/chaptarrng:latest` |
| Category | Media Automation |
| Starts with `./homelab up` | No: optional, `./homelab install chaptarrng` |
| Address | https://chaptarrng.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:8789 (`CHAPTARRNG_PORT`) |
| Data | `data/appdata/chaptarrng` → `/config`<br>`/Volumes/Media/downloads` → `/downloads` |
| Database dump | Daily by `./homelab backup` into `recovery-staging/databases/chaptarrng` |
| Updates | Nightly at 4 AM, with a copy of its data first |
| Needs in .env | `HARDCOVER_API_KEY` |
<!-- END homelab:generated -->

## Purpose

What Radarr is for films, for books: it searches the sites in [Prowlarr](<Prowlarr.md>), hands the download to [qBittorrent](<qBittorrent.md>), and takes the finished book. People don't need its page; they ask in SeerrNG.

It can't write to Books or Audiobooks. A finished book goes in `chaptarrng-books` and an audiobook in `chaptarrng-audiobooks`, both in `${DOWNLOADS_ROOT}`, and [Library](<../../docs/Tidy Up.md>) files them.

## Setup

It comes with SeerrNG, and **Connect apps** sets it up: Hardcover as where it looks books up, its two folders, Prowlarr, and qBittorrent. Its sign-in is the other *arr apps' (`ARR_USER`, `ARR_PASSWORD`).

## How it works

- Only what was asked for is looked for, never the rest of an author's books.
- A book it has taken is no longer looked for, so it isn't fetched twice once Library has moved it.
- A download it can't take, because its file says it is another book, is left for Library after an hour.

## Where things live

| What | Where |
|---|---|
| Settings and its key | `data/appdata/chaptarrng/config.xml` |
| Books, authors, history | `data/appdata/chaptarrng/chaptarr.db` |
| Books it fetched, until Library files them | `${DOWNLOADS_ROOT}/chaptarrng-books`, `${DOWNLOADS_ROOT}/chaptarrng-audiobooks` |

## Backup

Its database is dumped each night (`homelab backup`); `data/appdata/chaptarrng` is in the Homelab AppData job.

## Troubleshooting

| Symptom | Fix |
|---|---|
| Connect apps: *it needs your free Hardcover key* | Save it in Settings, *Hardcover API key*, then connect again |
| Nothing is ever found | No site in Prowlarr has books: add one, then connect again |

## Learn more

- [ChaptarrNG on GitHub](https://github.com/snapetech-org/chaptarrng)
