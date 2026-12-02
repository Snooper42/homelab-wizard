# Lane A: the system side: storage, Home, Settings, the watchdog, backups

**Kickoff prompt** (for `create_session`, or for the owner to paste into a new session on this account):

> You are Lane A of the homelab-wizard repository. Read `CLAUDE.md`, then `.claude/prompts/handoffs/how-to-work.md`, then `.claude/prompts/handoffs/lane-a.md`, and do the first task in its queue exactly as written: prove each cause before fixing it, ask the owner only by pop-up, finish to merged, hand off, and start the next.

## Heads-up from the other lane

(Nothing yet.)

## Queue

### 1. Storage protections, each with its own switch

**Owner notice to aim for:** *Home warns in yellow when the Mac or the media drive gets to 15% free, the homelab clears its own leftovers every week, downloads stop before the media drive fills, and the Sunday summary says what grew; each can be switched off in Settings.*

**The owner's ask (Dec 2):** keep the Mac's own disk and the media drive from creeping up. They picked all four below, and: *"make all this stuff toggleable as well."*

**Why (measured on the owner's Mac, Dec 2):**

| Disk | Free | Biggest |
|---|---|---|
| The Mac, 460 GB | 48 GB (10%) | Docker images 52 GB (13.8 GB used by no container: older versions, and images of apps since removed: Mealie, File Browser, FreshRSS, Pocket ID, Syncthing, Vikunja); the homelab's `data` 10 GB (Lidarr 6.2 GB, Navidrome 3.4 GB); build cache 1.9 GB; `scripts/logs` 61 MB |
| The media drive, 931 GB | 97 GB (10%) | TV 484 GB, audiobooks 108 GB, music 99 GB, comics 49 GB, movies 45 GB, a Windows `$RECYCLE.BIN` 40 GB |

Both at 10%, and `doctor` says ✓: a disk is *low* only under 5% (`internal/diskspace/diskspace.go` `Threshold`: 5%, at least 10 GB, at most 50 GB), and the runway (`runway.go`, samples in `data/disk-history.json`, 60 days) warns only when the trend says weeks.

**Build each behind a setting in `.env.example`, shown in Settings, on by default.** Name the settings as the other keys are named (look at `.env.example` and `docs/Environment.md`); a phone can't change them (`cmd/homelab/serve.go` `phoneConnects`).

1. **Earlier heads-up.** A yellow *getting full* at 15% free (a setting: the percent), on Home and as one alert to the phone, saying which disk and what grew most; the red at 5% unchanged. Where: `internal/diskspace`, the watchdog's disk checks (`cmd/homelab/jobs.go`), `doctor`, Home (`web/src/screens/status.ts`). Said once until it changes, not every 15 minutes.
2. **Weekly self-cleaning, the homelab's own leftovers only.** Docker's build cache and images no tag points to (as **Fix** does when low: `cmd/homelab/fix.go`, *Freeing space*); the images of apps no longer installed, only when no container, no backup pin (`cmd/homelab/images.go` `pinImages`) and no rollback tag (`:before`, `cmd/homelab/rollback.go`) refers to them; Library's job logs older than a week when they changed nothing (`internal/media/run.go` `LogKeep`, 30 days today: 12,883 files on the owner's Mac, 11,184 of them collects that found nothing). Tdarr's leftovers are already handled (`clear_tdarr_leftovers`). Said in Recent activity with what it freed. **Never:** the owner's files, `$RECYCLE.BIN` or any Trash, a backup, a volume, a running app's image, an image within the rollback week.
3. **Downloads stop before the drive fills.** Connect apps (`homelab wire`, `internal/wiring`) sets Sonarr's, Radarr's and Lidarr's *minimum free space when importing* (Media Management), 50 GB by default (a setting in GB; 0 leaves the apps' own). Read the field from the real apps first (`test/realdocker/wire_test.go` starts them); extend that test to read it back.
4. **What grew this week** in the Sunday summary (`cmd/homelab/digest.go`): the two or three folders that grew most, e.g. *TV +12 GB*, from sizes the homelab already measures (the nightly backup measures each app's folder; Library knows each library's size). Nothing new is sampled every minute.

**Done means:**
- For each of the four: a test that fails without it, and a test that it stays off when switched off.
- For 2: a test that a pinned, a rollback-tagged and a running app's image survive, and that `$RECYCLE.BIN` is never named.
- The Settings switches pass the UI Definition of Done (`CLAUDE.md`): `assertCleanLayout` light and dark at both sizes, pictures looked at.
- `docs/Environment.md`, the screen's docs, `CHANGELOG.md` (below `<!-- Lane A: … -->`), and the Mac check in this file with one-line commands.
- Merged green.

### 2. Check now: one button that brings Home up to date

**Owner notice to aim for:** *Home has a* Check now *button that runs every check at once and refreshes the page, so a warning that's already fixed goes away in seconds, not 15 minutes.*

**The owner's ask (Dec 2, after updating to 0.50.4 and still seeing a warning the update fixed):** *"why isn't there like a global refresh button to help sync the app."*

**Known:** Home reloads the apps' states every minute (`web/src/screens/status.ts`, `refreshStatus`), but its warnings across the top (the watchdog's failing checks, such as *home dns*) come from the watchdog's last run, every 15 minutes in the background (`cmd/homelab/jobs.go`, saved in the watchdog's state). Nothing runs it on demand from the app.

**Build:** a **Check now** on Home (beside its other buttons, or under *More…*, by the UI Definition of Done's one-main-button rule) that runs the watchdog's checks now, without its alerts to the phone for what is unchanged, then refreshes Home; and **Check again** on each warning across the top. It says it's checking while it runs, and never runs twice at once (the job lock). The watchdog's own schedule and alerts stay as they are.

**Done means:** a test that a warning fixed since the last run is gone after Check now; a test that no alert repeats; the UI Definition of Done on Home; the Mac check in this file; merged green.

## Mac checks

(Each merged task adds its check here: one-line commands, and what they should show.)

## Log

- Dec 2: the lane opened (the owner: two accounts, two lanes).
