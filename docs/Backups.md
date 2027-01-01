# Backups

Every night the homelab copies its databases, then Duplicati encrypts and versions everything into the backup folder you picked in Setup (a cloud drive such as Proton Drive or iCloud Drive, or an external drive). Databases are dumped first, because copying a live database's files can produce a backup that will not restore.

In the app, **Backups** shows all of it: the last backup, each app's newest copy, the off-site jobs, and the last restore test, with **Back up now**, **Test a restore**, **Recovery kit**, and **Moving to a new machine**. With Navidrome or Jellyfin installed, the Off-site card says *Not backed up: music, films*: the media drive is never in the nightly backup (see the table below), so keep its own copy elsewhere.

## How it fits together

```text
03:30  homelab backup   → recovery-staging/databases/<db>/<db>-YYYYMMDD-HHMMSS.sql.gz
                        → recovery-staging/volumes/<volume>/<volume>-YYYYMMDD-HHMMSS.tar.gz
                        → recovery-staging/databases/images/images-YYYYMMDD-HHMMSS.json
                        → recovery-staging/secrets/homelab.env, and data/'s records in secrets/data
01:00–06:00 Duplicati → encrypted, deduplicated versions in BACKUP_DESTINATION
```

| Property | Value |
|---|---|
| Software | Duplicati (`duplicati`, http://localhost:8200) |
| Destination | `BACKUP_DESTINATION` in `.env`: a *Homelab Backups* folder Setup makes in a cloud drive's synced folder or on an external drive other than the media drive. Setup offers each one it finds: on a Mac Proton Drive, iCloud Drive, Google Drive, OneDrive, and Dropbox (in `~/Library/CloudStorage`) and the drives in `/Volumes`; on Windows OneDrive, iCloud Drive, and Dropbox in your user folder and every drive letter but the system's (not Google Drive's own drive, which Docker Desktop does not see); on Linux `~/Dropbox`, `~/OneDrive`, and the drives mounted in `/run/media/<you>` or `/media/<you>`. The watchdog checks the free space on its disk; a cloud drive's own quota cannot be read from this machine, so keep an eye on it in the drive's app |
| Encryption | Duplicati AES-256. `DUPLICATI_SECRETS_PASSPHRASE` opens Homelab Secrets: keep it in Vaultwarden and on the recovery kit (Backups › **Recovery kit**, or `./homelab recovery-kit`, prints a page with a line for it). `DUPLICATI_PASSPHRASE` opens the other jobs; it is in `.env`, which the Secrets job holds |
| Database dumps and volume archives | `./homelab backup`, daily at 03:30 (a scheduled job), newest 7 kept |
| A copy before anything risky | Before an update, each app's databases are dumped and its own data copied (`recovery-staging/before-update`, [Automation](<Automation.md#nightly-updates-the-background-agent>)); a rollback with `--data` sets today's aside before it puts the copy back. Before an app starts again on changed settings (a domain or tailnet address, signing in with Pocket ID, or Fix it applying settings changed by hand), its databases are dumped too, beside the nightly dumps and rotated out with them (the newest 7). A dump that fails stops the change |
| The versions that wrote them | The same run notes each running app's image and the digest that pulls it again (`recovery-staging/databases/images`, newest 7 kept, off-site with the dumps). `move in` and `rebuild` start those versions, not the newest, then name them so `homelab update` can move them on. `.env` keeps the same for each app the nightly update moves forward (`<APP>_DIGEST`), so starting the homelab also brings them back |
| Storage measured | The same nightly run measures each app's folder in `data/appdata` and each person's photos in Immich (`data/storage.json`): Home › **Analytics** shows each app's folder |

## Duplicati mount mappings

| Mac path | Container path | Mode |
|---|---|---|
| `~/Homelab/data/appdata` | `/source/appdata` | read-only |
| `~/Homelab/appdata` | `/source/homelab-appdata` | read-only |
| `~/Homelab/stacks` | `/source/stacks` | read-only |
| `JELLYFIN_DATA_DIR` | `/source/jellyfin` | read-only |
| `IMMICH_UPLOAD_LOCATION` | `/source/immich` | read-only |
| `MEDIA_ROOT/Books` | `/source/calibre` | read-only |
| `SYNC_ROOT` (default `~/Homelab/data/sync`) | `/source/sync` | read-only |
| `~/Homelab/recovery-staging` | `/staging` | read-write |
| `BACKUP_DESTINATION` | `/destination` | read-write |

Job settings always use the container paths on the right. Sources are read-only, so a restore goes into `/staging/...` and is copied back by hand. This makes it impossible to overwrite live data by accident.

## What is covered

| Data | How |
|---|---|
| Core service settings (proxy, CrowdSec, Vaultwarden, Uptime Kuma, ntfy, media apps) | Homelab AppData job (`/source/appdata`) |
| The stacks' files (`appdata/`: Paperless documents, Karakeep's and Linkwarden's saved pages, Nextcloud's files, and the rest) | Homelab Stack Data job (`/source/homelab-appdata`) |
| Every PostgreSQL database (Immich, Paperless, MoneyMatter, and each optional stack's), and consistent copies of the SQLite apps | `homelab backup` dumps → Homelab Databases job |
| `.env` (every secret) | `homelab backup` copy → Homelab Secrets job |
| Compose files and local edits | Git, plus the Homelab Infrastructure job |
| Photos and videos | Homelab Photos job (`/source/immich`) |
| Jellyfin settings and metadata | Homelab Jellyfin job (`/source/jellyfin`) |
| Calibre library (`metadata.db` and books) | Homelab Calibre job (`/source/calibre`) |
| The synced Files (Syncthing's folders, `SYNC_ROOT`) | Homelab Files job (`/source/sync`), made once the folder has something in it. Syncthing passes a deletion on to every device, so this is the copy a file deleted by mistake comes back from |
| MoneyMatter's attachments and Firefly III's uploads | `homelab backup` archives their volumes → Homelab Databases job (`/staging/volumes`) |
| Music, movies, TV, audiobooks, comics | Not in the nightly backup: too large for most cloud drives. A [second copy](<#a-second-copy-of-your-library>) on another drive holds them |
| The homelab's own records in `data/` (the household, paired phones, single sign-on settings, Finances with each balance's history, its receipts and the Collection's pictures, update history) | `homelab backup` copies them into `recovery-staging/secrets/data` → Homelab Secrets job |
| What only an app may read in its own folder (on Linux, a key or a setting it wrote as root, up to 1 MB each) | Duplicati and Kopia run as you and can't open these, so `homelab backup` copies them into `recovery-staging/secrets/app-keys` with a temporary container that can't write and has no network → Homelab Secrets job. A rebuild puts back each one that is missing. A bigger file, or a folder closed to you, is named in the backup's output and not copied |

Backups lists what no job copies under **Not in any backup**: a job's folder that has files but no job yet (the synced Files before their job is made, say), with **Add**, which makes the homelab's missing jobs; and the media library (until all of it has a second copy) and the downloads, left out on purpose, each with why. A named volume no backup covers fails `homelab validate` (see [Storage](<Storage.md>)).

## Database dumps

`homelab backup` runs `pg_dumpall --clean --if-exists` inside each database container, using the container's own `POSTGRES_USER` (so no password leaves the container). It gzips the output and keeps the file only if it ends with Postgres's completion marker. Databases are marked in the compose files with `dump: postgres`; a new database with that line is included automatically.

Most apps that keep their data in SQLite (Vaultwarden, Pocket ID, Nginx Proxy Manager, Mealie, Sonarr, Radarr, and about 40 in all) are marked `dump: sqlite:/path/in/the/container`; an app's note has a *Database dump* line when it is one. Duplicati copies their files too, but a copy of a database file taken while the app writes can be torn. So `homelab backup` also:

- takes a consistent copy with SQLite's online backup, through a small helper image it builds once (`dockerfiles/sqlite`), as the file's owner;
- checks it with `PRAGMA integrity_check`;
- keeps it gzipped as `<app>-<stamp>.sqlite.gz`.

A rebuild or a move in checks each of these databases before its app starts. Where the file came back damaged or missing, the newest good copy goes in its place, and the damaged file stays beside it as `<file>.damaged-<stamp>`. A good file is left alone: it is newer than the copy. DroppedNeedle's database is in a Docker volume, so only its copy has it.

An app with no database at that path yet (Uptime Kuma set up on MariaDB, or one installed but never opened, say) is skipped, and the rest of the night goes on.

Home Assistant gets no such copy: its history can grow to several GB, and seven would be kept. Only its live files are backed up, so its database can come back damaged. A backup made in Home Assistant itself (Settings › System › Backups) holds a sound one, once you turn those on.

An app you stopped in Homelab Wizard, or one asleep or resting, is copied as it is; so is one with SQLite that stopped by itself. A PostgreSQL that stopped by itself, an app the watchdog stopped because it kept restarting, or one that runs outside the homelab, makes the backup fail with an alert, rather than leaving last night's dump as the newest. Each dump has two hours to finish.

Named volumes that hold files rather than a database (MoneyMatter's attachments, Firefly III's uploads) are listed under `archive:` in the owning service. `homelab backup` tars each one through a throwaway Alpine container and keeps the archive only if it reads back completely.

Restore one into a fresh, empty database container:

```bash
gunzip -c recovery-staging/databases/paperless-db/paperless-db-<stamp>.sql.gz \
  | ./homelab compose paperless exec -T paperless-db psql -U paperless -d postgres
```

Restore a SQLite copy with the app stopped, in place of its database file (the old one is kept, renamed):

```bash
./homelab stop vaultwarden
cd data/appdata/vaultwarden
for f in db.sqlite3*; do mv "$f" "before-$f"; done
gunzip -c ../../../recovery-staging/databases/vaultwarden/vaultwarden-<stamp>.sqlite.gz > db.sqlite3
cd ../../..
./homelab start vaultwarden
```

Immich has extra rules (its own Postgres image, and a search-path fix). See [Disaster Recovery](<Disaster Recovery.md>).

## Restore testing

A backup counts only once a restore has been proven. Monthly, click **Test a restore** on the app's Backups screen, or:

```bash
./homelab restore-test --auto
```

It signs in to Duplicati with `DUPLICATI_PASSWORD`, takes the job whose restore was tested longest ago (AppData, Stack Data, Infrastructure, Photos, Jellyfin, Calibre, or Files), picks a dozen files from the folder it backs up (spread across its folders, unchanged for over a day so the last backup holds them as they are, leaving out caches, logs, and live database side files), and asks Duplicati to restore them from the job's newest version into `recovery-staging/restore-test`. So one test proves one job; the next takes another. When the restore finishes it hashes each file against the live one, and removes the restore when they match. On a difference it fails and leaves the files there for a look. `--job "Homelab Photos"` picks the job. Homelab Databases and Homelab Secrets are never tested this way: their files are made anew each night, so there is nothing to compare them with.

With [Kopia](<../services/system/Kopia.md>) installed as the second engine, `./homelab restore-test --auto --engine kopia` does the same from Kopia's newest snapshot of `/source/appdata`, signed in with `KOPIA_SERVER_PASSWORD`. Each engine's test is on record on its own, and each has its own monthly reminder. The Backups screen shows Kopia's line beside Duplicati's jobs (*Second copy (Kopia)*: where its repository is and its last test), with **Test Kopia's restore**.

The manual way, for any job or a whole-job restore:

1. In Duplicati, restore a job to `/staging/restore-test`, with restoring permissions turned off in the metadata step (the files only need their contents).
2. Read the error and warning counts, not just the icon.
3. Compare against the live files, then delete `recovery-staging/restore-test`:

   ```bash
   ./homelab restore-test recovery-staging/restore-test data/appdata
   ```

   It hashes a sample of the restored files against the originals and fails on any difference. Files changed since the backup are listed, not failed.

Either way the test goes on record in `scripts/logs/restore-test.json` (the last 24, passed or failed). `--auto` times each one from asking Duplicati to the last file checked. The Backups screen shows the last pass and how long it took, a failure since in red, and the record when you hover the tile; the weekly summary and `homelab report` include them too. When the last pass is more than 30 days old, the nightly backup job sends a reminder to the `duplicati-alerts` topic, at most once a week until the next test.

## A second copy of your library

Backups › **Second copy** keeps a copy of the library's folders (music, films, shows, books, whatever you pick) on another drive, for the day the first one fails. **Set up…** offers every connected drive except the library's own, and this computer's own disk when the library isn't on it. The drive needs room for the folders and 1 GB more. It is off until you pick one, and set up or changed only at the homelab's computer.

- **When:** every night from 5:00, after the backup and the updates. The first takes hours; later ones copy only what changed. One cut short carries on from there, and a drive that isn't connected is tried again each hour.
- **What it makes:** ordinary files in a folder named `Homelab second copy`, in the same folders as the library. To get something back, copy it back. Your own files are only read.
- **What you delete or replace:** the copy's old one is kept 30 days in `.replaced`, by day, then removed. A folder you rename or move is moved in the copy too, not copied again.
- **What it won't follow by itself:** a folder that is suddenly empty or missing, or more than 200 files and a quarter of a folder gone at once. The copy stays as it was and Backups asks.
- **Not encrypted:** whoever has the drive can open it. Encrypt the drive itself if that matters.
- **Left out:** the downloads, hidden files and links (streamed films are links, so they aren't copied).

An alert says when it hasn't been made for a week, when its drive is full, or when it waits for your answer. **Turn off** leaves what was copied on the drive. It is a copy at home: it doesn't help after a fire or a theft the way the off-site backup does.

## Password vault export

The Vaultwarden database dump restores the server, but it needs a working server to read. Once a month, also keep an export that opens anywhere:

1. In the Bitwarden web vault: **Tools › Export vault**, format **.json (Encrypted)**, type **Password protected**. Keep that password outside the vault (on paper, with the recovery kit). An *account restricted* export only opens in the same account, which is lost with the server.
2. Save the file in `recovery-staging/secrets` in the homelab folder. The nightly Homelab Secrets job takes it off-site with `.env`.

The nightly backup looks there: when the newest `bitwarden_encrypted_export_*.json` is over 30 days old it sends a reminder to `duplicati-alerts` (at most weekly), and when a plain export (`bitwarden_export_*`, readable) is there it alerts every night until it is deleted. The app's Backups screen shows the same.

## Moving to a new machine

When the old machine still works, nothing needs restoring from Duplicati: Backups › **Moving to a new machine** carries everything over. [Disaster Recovery](<Disaster Recovery.md#scenario-moving-to-a-new-machine>) has the same in Terminal, and the details.

1. On the old machine, **Move out…** asks where to save one file (not in a cloud drive's folder, nor the Desktop or Documents while iCloud Drive syncs them), takes a fresh backup, stops the apps, and packs the settings, the apps' data, and the newest database dumps into it (click twice to confirm). A file only an app may read is read by a temporary container, which can't write and has no network. If any still can't be read, it is named, no move file is made, and the apps start again.
2. On the new machine, install Homelab Wizard and choose **Set it up for me**.
3. Plug in the drive with the photos and media, and **Move in…** with that file.
4. Delete the file. It holds every password and key, and isn't encrypted; only your account can read it, but on a drive formatted exFAT or FAT anyone who plugs it in can.

Between kinds of computer:

- **Mac, Windows, Linux:** **Move in** sets this machine's account and network settings itself, and stops for any folder from the old machine (`/Volumes/…`, `D:\…`) until you choose its place here, under *Not on this computer*, then **Carry on moving in**. At the end it names what lives on its own drive, is in the backups and isn't here yet: photos, Jellyfin's library, books or synced files.
- **Intel and ARM** (Apple Silicon, a Raspberry Pi): every app comes too. MoneyMatter and Dawarich's database are made for Intel only, and run slower on ARM. On an ARM computer with Linux, **Move in** may stop first and give the one command that lets it run them. An image you built yourself (MoneyMatter's, for ARM) doesn't come: build it again, or empty its settings.

## Rebuilding a lost machine

When the machine is gone, install Homelab Wizard on a new one, choose **Set it up for me**, and on the Welcome press **Restore it from a backup**: choose the backup folder, type the Secrets passphrase (`DUPLICATI_SECRETS_PASSPHRASE`, on the recovery kit), and **Restore** (or `./homelab rebuild <backup folder>`). The photos, the Jellyfin library, the books, and the synced Files are not restored by it: its list of what is left names each one to restore from its own job in Duplicati. [Disaster Recovery](<Disaster Recovery.md#scenario-full-mac-rebuild>) has what it does step by step, and the same by hand.

## Recovery order

1. Vaultwarden (every other credential is in it)
2. `.env` from the Secrets job
3. Addresses: Tailscale in Home mode; with a domain, Nginx Proxy Manager and CrowdSec
4. Databases, then their apps
5. Everything else, then monitoring
