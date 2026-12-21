---
version: 0.68.0
---

# Calibre-Web Automated

The household's e-books: browse, read in the browser, add by dropping a file in a folder, and send to a Kindle or another e-reader. It is Calibre-Web with those jobs built in, and took its place here in December 2026.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `calibre-web` in `compose/media.yaml` (project `homelab_media`) |
| Image | `crocodilestick/calibre-web-automated:latest` |
| Category | Media |
| Starts with `./homelab up` | Yes (`./homelab up`) |
| Address | https://books.example.com (LAN and public, through the Cloudflare Tunnel) |
| On this machine | http://localhost:8083 (`CALIBRE_WEB_PORT`) |
| Data | `data/appdata/calibre-web` → `/config`<br>`data/appdata/calibre-web-ingest` → `/cwa-book-ingest`<br>`/Volumes/Media/Books` → `/calibre-library`<br>`/Volumes/Media/Books` → `/books` |
| Database dump | Daily by `./homelab backup` into `recovery-staging/databases/calibre-web` |
| Updates | Nightly at 4 AM, with a copy of its data first |
<!-- END homelab:generated -->

## Purpose

The e-books in the Calibre library in `/Volumes/Media/Books`, reachable from anywhere, with new ones converted to EPUB, repaired for Kindle, and added by themselves.

## Setup

1. Open `https://<TAILSCALE_HOST>:8083` in Home mode, or `https://books.example.com` with a domain, and sign in with the default `admin` / `admin123`. **Change the password immediately**: this app is public.
2. It finds the library by itself. A new one is made in an empty `Books` folder.
3. Create a user per person. Turn on uploads only if needed.
4. Send to Kindle: Settings › Library, *Send to Kindle* (the `KINDLE_SMTP_` settings), then **Connect apps**. Each person puts their Kindle's address in their profile, and allows the sender at Amazon (Manage Your Content and Devices › Preferences › Personal Document Settings).

## Coming from Calibre-Web

- `./homelab update calibre-web` (or Update apps) moves it. People, shelves, reading progress and settings carry over: it is the same data folder, port and address.
- Before its first start, `app.db`, its key and the library's `metadata.db` are copied to `recovery-staging/calibre-web-before-automated` and each copy is checked. If that fails, it isn't started, and says why.
- `./homelab rollback calibre-web` goes back to Calibre-Web with its data from just before, for a week.

To put the library's database back by hand (Calibre and this app closed): copy `recovery-staging/calibre-web-before-automated/metadata.db` over `/Volumes/Media/Books/metadata.db`. Books added since then are still in the folder, but no longer listed.

## Adding books

Drop a **copy** of a book in `data/appdata/calibre-web-ingest`. It is added to the library, converted to EPUB if it isn't one, and repaired for Kindle, then **taken out of that folder**. What came in is kept in `data/appdata/calibre-web/processed_books` (`imported`, `converted`, `failed`). Never put the only copy of a book there, and don't have an app download straight into it.

## How it works

- A Python (Flask) web app. Book records are in `metadata.db`, the files in `<Author>/<Title>/`.
- Its users, settings, shelves, and read status live in `/config/app.db`; its own additions in `/config/cwa.db`.
- It brings Calibre's tools for converting and adding books. Library uses the Calibre app on this computer, and pauses this one while it writes the library.
- `NETWORK_SHARE_MODE` is on: it gives nothing in the library another owner, keeps the database out of WAL (which a folder shared into a container can't use safely), and looks for new books every few seconds.

## Where things live

| What | Where |
|---|---|
| Calibre library | `/Volumes/Media/Books` → `/calibre-library`, and `/books` as Calibre-Web had it |
| Calibre's database | `/calibre-library/metadata.db` |
| Users, shelves, settings | `data/appdata/calibre-web/app.db` → `/config/app.db` |
| New books, to add | `data/appdata/calibre-web-ingest` → `/cwa-book-ingest` |
| Originals of what was added | `data/appdata/calibre-web/processed_books` |

## Everyday use

- Browse and search by author, series, tag, or language, and read EPUB, PDF, and comic files in the built-in reader.
- Shelves: make your own lists (private or shared) from a book's page.
- Send to eReader: the book page sends a file to the address in your profile.
- OPDS catalog at `https://books.example.com/opds`, with your login, for e-reader apps such as KOReader, Moon+ Reader, and Librera.

## Connects to

- Calibre, the desktop app on this Mac, edits the same library. Don't edit in both at once.
- [LazyLibrarian](<../media automation/LazyLibrarian.md>) adds books to `/Volumes/Media/Books`; with its calibredb import on, they land in `metadata.db` and show up here.
- [Kavita](<Kavita.md>) and [Komga](<Komga.md>) can read the same `Books` folder, read-only.
- [Duplicati](<../system/Duplicati.md>): the Calibre job copies the library, the AppData job copies `app.db`.
- [Cloudflare Tunnel](<../network/Cloudflare Tunnel.md>) publishes it.
- `.env`: `CALIBRE_WEB_PORT` (default 8083), `MEDIA_ROOT`, `KINDLE_SMTP_HOST` and its others, `PUID`, `PGID`, `TZ`.

## Useful commands

```zsh
./homelab logs calibre-web -f
./homelab compose calibre-web restart calibre-web
./homelab compose calibre-web exec calibre-web ls -la /calibre-library/metadata.db /config/app.db
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8083/login
```

## Learn more

- Source and wiki: https://github.com/crocodilestick/Calibre-Web-Automated
- Calibre: https://calibre-ebook.com

## Backup

`data/appdata/calibre-web` (users and settings) is in the Homelab AppData job. The library itself (`Books`, including `metadata.db`) is in the Homelab Calibre job.

## Troubleshooting

| Symptom | Fix |
|---|---|
| It won't start: the drive | The media drive isn't connected, or has no `Books` folder |
| It won't start: copying a database first | The copy before its first start failed; the message says which file. Open the library in Calibre to check it, then start it again |
| A dropped book never appears | It is in `processed_books/failed`; one still in the folder isn't a kind it takes |
| Changes in Calibre not shown | Restart it, or avoid editing in both at once |
