# Lane A: the system side: storage, Home, Settings, the watchdog, backups

**Kickoff prompt** (for `create_session`, or for the owner to paste into a new session on this account):

> You are Lane A of the homelab-wizard repository. Read `CLAUDE.md`, then `.claude/prompts/handoffs/how-to-work.md`, then `.claude/prompts/handoffs/lane-a.md`, and do the first task in its queue exactly as written: prove each cause before fixing it, ask the owner only by pop-up, finish to merged, hand off, and start the next.

## Heads-up from the other lane

(Nothing yet.)

## Queue

### 1. Check now: one button that brings Home up to date

**Owner notice to aim for:** *Home has a* Check now *button that runs every check at once and refreshes the page, so a warning that's already fixed goes away in seconds, not 15 minutes.*

**The owner's ask (Dec 2, after updating to 0.50.4 and still seeing a warning the update fixed):** *"why isn't there like a global refresh button to help sync the app."*

**Known:** Home reloads the apps' states every minute (`web/src/screens/status.ts`, `refreshStatus`), but its warnings across the top (the watchdog's failing checks, such as *home dns*) come from the watchdog's last run, every 15 minutes in the background (`cmd/homelab/jobs.go`, saved in the watchdog's state). Nothing runs it on demand from the app.

**Build:** a **Check now** on Home (beside its other buttons, or under *More…*, by the UI Definition of Done's one-main-button rule) that runs the watchdog's checks now, without its alerts to the phone for what is unchanged, then refreshes Home; and **Check again** on each warning across the top. It says it's checking while it runs, and never runs twice at once (the job lock). The watchdog's own schedule and alerts stay as they are.

**From the storage task (Dec 2):** Home's yellow *Getting full* words in This Mac's card (`web/src/status/Tiles.tsx`, `.diskfull`) come from the app's disk read (`app/app.go` `disks`, through Setup's `machineNow()`), not the watchdog's state, so Check now refreshes that read too. The watchdog's getting-full alert (`cmd/homelab/storagecare.go` `alertFilling`) is said once per disk by `data/disk-filling.json`, so running the watchdog on demand repeats nothing.

**Done means:** a test that a warning fixed since the last run is gone after Check now; a test that no alert repeats; the UI Definition of Done on Home; the Mac check in this file; merged green.

### 2. Settings says little, as System Settings does

**Owner notice to aim for:** *Settings reads like a Mac's System Settings: each row a short name and its control, with the explanations behind ⓘ, not paragraphs under every setting.*

**The owner's ask (Dec 2):** *"we need to be more like apple mac system settings where not much is said and not overly commented over. there's just always this word vomit of explanations all throughout."* Now a rule in `CLAUDE.md` (*Say little, as System Settings does*); the owner chose this task right after Check now.

**Build:** a pass over every Settings page (General, Automatic care, Alerts, Reaching the apps, This Mac, Storage, Appearance, People, Phones, each app's page): labels a few words in sentence case (`web/src/screens/settings.ts` `settingLabels`), the `.env.example` comments that show under a row moved into its ⓘ help, lines that restate the control removed, warnings as a word on the row. Nothing a person needs to decide goes missing: it moves behind ⓘ or a click.

**Done means:** for each page, a negative check that the old sentences are gone from the page (and, where kept, are in its ⓘ); the UI Definition of Done on every Settings page (light, dark, both sizes, pictures looked at); merged green.

## Mac checks

(Each merged task adds its check here: one-line commands, and what they should show.)

### Storage protections (merged Dec 2): READY FOR MAC VERIFICATION

After updating, in the homelab folder. Read-only unless said.

1. `echo "== getting full"; ./homelab doctor 2>&1 | grep -i "getting full"`
   Should show two lines, one for this Mac's disk and one for the media drive, each *is getting full: … free of … (10%)* (yellow `!`). On Home, This Mac's card says *Getting full · Media getting full* in yellow (hover for the numbers), and its free space is yellow. Within 15 minutes the phone gets one alert per disk, and no more after that.
2. `echo "== downloads stop"; ./homelab wire --apply 2>&1 | grep -i "stops importing"`
   **Changes** Sonarr's, Radarr's and Lidarr's *Minimum Free Space* to 51200 MB. Should show three lines, *… stops importing with under 50 GB free on the drive*, each `done` (`already` a second time). *Did not answer* means Library has them resting; run it again after a download wakes them.
3. The morning after the next nightly backup: `echo "== weekly clean"; grep -i "weekly clean\|leftovers" scripts/logs/backup.log | tail -3`
   Should show *Cleared the homelab's leftovers: … GB freed (… images of apps no longer installed, …)*, the same line as in Recent activity. Then `echo "== recycle bin still there"; ls -d '/Volumes/Media/$RECYCLE.BIN'` should still list it.
4. A week after updating: `echo "== what grew"; ./homelab digest --no-money | grep -i grew`
   Should show *Grew most this week: TV +… GB, …*. In the first week it shows nothing (there is no reading a week old yet).

## Log

- Dec 2: the lane opened (the owner: two accounts, two lanes).
- Dec 2: **Storage protections** merged (four parts, each switched in Settings › Storage, on by default: `DISK_WARN_PERCENT`, `DISK_CLEANUP`, `IMPORT_MIN_FREE_GB`, `DIGEST_GROWTH`). Proven first: Sonarr, Radarr and Lidarr (real containers, Dec 2) keep the minimum as `minimumFreeSpaceWhenImporting` in MB (100 out of the box) under `config/mediamanagement`, saved whole with `PUT …/1`; the new wiring step ran against them, read back 51200 each, and found them `already` the second time. The weekly clean ran against the real engine: an image under a `homelab-rollback/` name and one a stopped container used stayed, the leftover went. What grew comes from a new daily reading (`data/growth.json`) of sizes already measured (`data/storage.json`, Library's `sizes.json`; a library measured again at night when Library's own is over six days old). The getting-full alert is not a watchdog check (it doesn't fail the heartbeat or the run); `data/disk-filling.json` keeps it to once per disk until there's room again. Assumptions (the conservative choice each time): the clean runs from the nightly backup, so its first run is the first night after updating; an image removal is never forced (the engine refuses one a container uses); a Library log of a run the clean doesn't know is kept. Left: the owner's Mac check above; the real-Docker wire test (`test/realdocker/wire_test.go`, nightly, by hand) now reads the minimum back, and couldn't run here (lscr.io is blocked in the cloud container).
