---
version: 0.68.0
---

# ReadMeABook

Audiobook requests.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `readmeabook` in `stacks/readmeabook/compose.yaml` (project `homelab_readmeabook`) |
| Image | `ghcr.io/kikootwo/readmeabook:latest` |
| Category | Media Automation |
| Starts with `./homelab up` | No: optional, `./homelab install readmeabook` |
| Address | https://readmeabook.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:3035 (`READMEABOOK_PORT`) |
| Depends on | `readmeabook-db` |
| Helpers | `readmeabook-db` `docker.io/library/postgres:18`, dumped daily by `./homelab backup` |
| Data | `appdata/readmeabook/config` → `/app/config`<br>`readmeabook-cache (volume)` → `/app/cache`<br>`readmeabook-redis (volume)` → `/var/lib/redis`<br>`/Volumes/Media/downloads` → `/downloads` |
| Updates | Nightly at 4 AM, with a copy of its data first |
<!-- END homelab:generated -->

## Purpose

Asking for an audiobook, from a phone or a computer: search for a title, press **Request**, and it turns up in [Audiobookshelf](<../media/Audiobookshelf.md>). ReadMeABook searches the sites you added in [Prowlarr](<Prowlarr.md>), downloads with [qBittorrent](<qBittorrent.md>), and [Tidy Up](<../../docs/Tidy Up.md>) files the finished book into Audiobooks, with Undo, like any download. A book nobody shares yet is searched for again each night.

It never writes to Audiobooks: it has no way to reach the folder.

## Setup

1. Audiobookshelf, Prowlarr (with at least one site added) and qBittorrent come first, and Audiobookshelf's key in Settings (`AUDIOBOOKSHELF_API_KEY`, the one Tidy Up uses).
2. `./homelab install readmeabook`. Install makes its admin login (`READMEABOOK_USER`, `READMEABOOK_PASSWORD`).
3. **Connect apps** (`./homelab wire`) does the rest:
   - makes its first account with that login (⚙ Sign-in details shows it) and skips its setup guide;
   - connects Audiobookshelf, so a book you have says so, and qBittorrent, under a category of its own (`readmeabook`);
   - has it search the torrent sites that are on in Prowlarr; a site you add there later joins at the next **Connect apps**;
   - keeps its two folders in downloads, one folder a book.
4. Each person makes their own account on its page, and an admin lets them in under Admin › Users.

## How it works

- qBittorrent downloads into `${DOWNLOADS_ROOT}/readmeabook-downloads`, which Tidy Up's inbox leaves alone while ReadMeABook is installed. ReadMeABook copies the finished book, tagged with its title, author and Audible number, into `${DOWNLOADS_ROOT}/readmeabook-audiobooks`; Tidy Up files that one into Audiobooks, after 5 minutes without changes.
- Once Audiobookshelf has the book, ReadMeABook removes the download it came from.
- Titles, covers and lists come from Audible's catalog and audnex.us: what you search for goes to them, and to the sites in Prowlarr.
- It wants whole files: a book streamed from TorBox through [Decypharr](<Decypharr.md>) is not something it can copy.

## Where things live

| What | Where |
|---|---|
| Accounts, settings, requests | Its PostgreSQL, in the Docker volume `homelab_readmeabook_readmeabook-pgdata` |
| The key its saved passwords are locked with | `appdata/readmeabook/config` |
| Books it fetched, until Tidy Up files them | `${DOWNLOADS_ROOT}/readmeabook-audiobooks` |

## Backup

Its database is dumped each night with the others (`homelab backup`); `appdata/readmeabook` is in the Homelab AppData job. The books are in Audiobooks once Tidy Up files them.

## Troubleshooting

| Symptom | Fix |
|---|---|
| Connect apps: *Prowlarr has no site to search yet* | Add one in Prowlarr, then connect again |
| Connect apps: *its first account was made by hand* | Put that account's password in Settings (`READMEABOOK_PASSWORD`), then connect again |
| A request says it's waiting for a release | None of your sites has the book; it looks again each night |
| A book is in Audiobookshelf but still says *Downloaded* | It checks Audiobookshelf every few minutes; give it five |

## Learn more

- [ReadMeABook on GitHub](https://github.com/kikootwo/ReadMeABook) and its [documentation](https://github.com/kikootwo/ReadMeABook/tree/main/documentation)
