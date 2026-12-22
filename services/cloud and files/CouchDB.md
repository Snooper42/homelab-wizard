---
version: 0.68.0
---

# CouchDB

Syncs Obsidian notes to the iPhone and iPad (Self-hosted LiveSync).

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `couchdb` in `compose/cloud.yaml` (project `homelab_cloud`) |
| Image | `couchdb:3` |
| Category | Cloud & Files |
| Starts with `./homelab up` | No: optional, `./homelab install couchdb` |
| Address | https://homelab.<tailnet>.ts.net:5984 (tailnet only: no domain address, never public) |
| On this machine | http://localhost:5984 (`COUCHDB_PORT`) |
| Data | `data/appdata/couchdb/data` → `/opt/couchdb/data`<br>`data/appdata/couchdb/etc` → `/opt/couchdb/etc/local.d`<br>`config/couchdb/livesync.ini, read-only` → `/homelab/livesync.ini` |
| Updates | Nightly at 4 AM, with a copy of its data first |
| Also known as | obsidian, livesync |
<!-- END homelab:generated -->

## Purpose

The server for Obsidian's Self-hosted LiveSync plugin: notes edited on the iPhone or iPad show up on the other devices within seconds, through this Mac, with no cloud in between. Desktops and Android can use [Syncthing](<../cloud and files/Syncthing.md>) instead, as plain files.

## Setup

1. `./homelab install couchdb`. Its administrator (`COUCHDB_USER`, `COUCHDB_PASSWORD`) is made on the first start, from `.env`.
2. `./homelab tailnet setup` gives it `https://homelab.<tailnet>.ts.net:5984`. Obsidian on the iPhone and iPad only connects over HTTPS, which the tailnet provides; the device needs Tailscale on.
3. `./homelab notes add "My Vault" --via livesync --apply` makes the vault's database (`obsidian-my-vault`) and its end-to-end passphrase, kept in `.env` (`LIVESYNC_MY_VAULT_PASSPHRASE`, with `LIVESYNC_MY_VAULT_ID_KEY`). Or, in the app, CouchDB's page › **Notes** › **New vault** › **Add…**: it runs the same, then shows the Terminal command for the next step, to copy.
4. `./homelab notes setup-uri "My Vault"`, in the Mac's Terminal (it refuses anywhere else), prints LiveSync's encrypted Setup URI and the passphrase that opens it. In Obsidian on the iPad, install the community plugin Self-hosted LiveSync, then *Use the copied setup URI*. The URI is made by LiveSync's own generator (`config/couchdb/setup-uri`, from LiveSync 1.0.54, MIT), run in a `denoland/deno` container with the secrets passed by name, never on a command line; it works for a few days.
5. On a Mac, a Steam Deck (Desktop Mode) or any Linux with Flatpak, `scripts/obsidian-device.sh "My Vault"` installs Obsidian if it's missing, makes the vault, installs and turns on Self-hosted LiveSync in it, and hands Obsidian the Setup URI from step 4 (copied, in a file, or pasted); on Windows, `scripts/obsidian-device.ps1`. On the first device, `--from proton` (or `--from <folder>`) copies the notes in, never moving them and never overwriting a note already there. Keep the vault outside a cloud drive's folder: two sync engines on one folder fight.

## How it works

- Apache CouchDB 3, a document database that speaks HTTP and replicates. LiveSync keeps each vault in a database of its own, in chunks, encrypted on the device before it leaves.
- `config/couchdb/livesync.ini` holds what LiveSync needs, as its own setup script sets it: a sign-in on every request but the health check (`/_up`), documents up to 50 MB and requests up to 4 GB, and CORS for the Obsidian apps (`app://obsidian.md`, `capacitor://localhost`, `http://localhost`).
- It runs as a single node. The image writes the administrator, hashed, and the server's ID to `data/appdata/couchdb/etc`.
- Tailnet only: Tailscale Serve proxies `:5984` on the tailnet to the container. It gets no domain address and is never put on the internet.
- Fauxton, its admin page, is at `/_utils/`.

## Where things live

| What | Where |
|---|---|
| Databases (one per vault) | `data/appdata/couchdb/data` (`/opt/couchdb/data`) |
| Administrator and server ID | `data/appdata/couchdb/etc/docker.ini` |
| LiveSync settings | `config/couchdb/livesync.ini` (read-only in the container) |
| Administrator's login | `.env`: `COUCHDB_USER`, `COUCHDB_PASSWORD` |

## Everyday use

- Obsidian's LiveSync status shows in the vault's status bar; nothing to do on the Mac.
- `./homelab notes status` lists each vault: *Up to date*, *Syncing*, *2 conflicts*, or *Not running* (`--json` for scripts). CouchDB's page in the app shows the same as a **Notes** card; the tailnet address is the page's own, at the top.
- Fauxton (`http://localhost:5984/_utils/`) lists the databases, their size, and the replications running.
- Apps: Obsidian on macOS, Windows, Linux, iPhone, iPad and Android, with the Self-hosted LiveSync plugin.

## Connects to

- [Tailscale](<../network/Tailscale.md>) gives it its HTTPS address on the tailnet.
- [Syncthing](<../cloud and files/Syncthing.md>) is the other way to sync a vault; use one per vault, not both.
- `.env`: `COUCHDB_PORT`, `COUCHDB_USER`, `COUCHDB_PASSWORD`.

## Tinkering ideas

- Compact a big vault's database from Fauxton (Database › Compact) after many deletions.
- Keep the end-to-end passphrase in Vaultwarden: without it a new device cannot read the vault.

## Useful commands

Its health (no sign-in needed for this one), the logs, and a restart. For the databases, open Fauxton: the password stays in `.env`, never on a command line.

```zsh
curl -s http://localhost:5984/_up
./homelab logs couchdb -f
./homelab compose couchdb restart couchdb
```

## API

- Basic auth with the administrator from `.env`; every request needs it (`require_valid_user`).
- Base URL on this Mac: `http://localhost:5984`.
- Reference: https://docs.couchdb.org/en/stable/api/

## Learn more

- Docs: https://docs.couchdb.org/
- LiveSync: https://github.com/vrtmrz/obsidian-livesync
- Source: https://github.com/apache/couchdb

## Backup

`data/appdata/couchdb` is covered by the AppData job. CouchDB only ever appends to its files, so a copy made while it runs opens as it was at that moment; the nightly rebuild test restores a vault database from Duplicati's copy and reads it back. The notes are also on every synced device.

## Troubleshooting

- **The iPhone or iPad cannot connect:** Tailscale must be on there, and the address must be the `https://…ts.net:5984` one; a plain `http://` address is refused by Obsidian on iOS.
- **401 Unauthorized:** the user or password in LiveSync differs from `.env`'s.
- **"Request entity too large":** `config/couchdb/livesync.ini` was changed; put back `max_http_request_size` and `max_document_size`.
