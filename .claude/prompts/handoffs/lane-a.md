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

### 3. The Mac app, mirrored on another computer

**Owner notice to aim for:** *Homelab Wizard installed on another computer opens your Mac's homelab, the same screens and buttons as on the Mac, over home Wi-Fi or Tailscale, without running a homelab of its own.*

**The owner's ask (Dec 3):** *"a way to remotely (via Tailscale) or on the same WiFi to mimic the same instance but have the native feel of the desktop app … not run its own homelab but plug in some way into my Mac."* Then: *"I want it to be a 1:1 mirror of the Mac app running."* The owner chose to queue it after Settings. Mockups, drawn on the real app: https://claude.ai/artifact/Ko78rgGCbjiWvzGx3FGur5 (first launch: *Open a homelab* with the Mac found on Wi-Fi and on Tailscale, and *This computer*; a six-digit pairing code; then Home exactly as on the Mac, its foot reading *Mac mini · connected* instead of the free space).

**Known (read, not yet run):**
- `homelab serve` (`internal/companion`, `Server`) already serves the desktop app's frontend (`web.Files`) and its methods to paired devices on the home network or the tailnet only, with pairing (`homelab phone pair`), the device list, and per-method flags (`Change`, `Private`, `Member`, `Finances`; `Stream` for ndjson events).
- What it serves is the keys of `phoneMethods` (`cmd/homelab/serve.go`) and `serve_web*.go`'s maps: about 40, against about 148 exported `App` methods in `app/*.go`. That gap is why the phone page is a cut-down app.
- The phone page swaps the desktop's bindings for network calls in one place: `web/dist/companion.js` sets `window.go.main.App` to a `Proxy` that posts each call (a few, such as `OpenSheet`, are answered in the page). The desktop's events (`window.runtime.EventsOn`, `web/src/app.ts`) have no network side yet.
- Finances go only over the https link, never plain Wi-Fi (`docs/Commands.md`, *phone pair*). Wiping the homelab, deleting app data or backups stay at the Mac (`CLAUDE.md` rule 6). Both hold for the mirror.
- The app already builds for Windows and Linux (`app/build/windows`, `app/build/linux`).

**Build (likely three or four pull requests, each merged on its own):**
1. **Every method, or a reason.** Serve the rest of `App`'s methods through `homelab serve` with the right flags, and a test that fails when an exported `App` method is neither served nor on a short list kept at the Mac (rule 6's, and anything that opens Finder), so the mirror stays 1:1 as the app grows.
2. **Events over the wire.** What the desktop gets from `EventsOn` (job lines, navigate, status changes) comes to the mirror through the existing `Stream`.
3. **Connect mode in the desktop app.** On first launch, *Open a homelab*: the Mac by its Bonjour name on the same Wi-Fi or its tailnet name, or *This computer* (today's setup). Pair with the code, then the window loads the same frontend with calls and events going to the Mac, as `companion.js` does for the phone, and no Docker or homelab on this computer. The foot says which Mac and that it's connected. Where the device token is kept on the other computer is a decision for the owner (by pop-up): the safe default is a file only that account can read.
4. **Host-only actions** show on the mirror as unavailable with *Only on the Mac* on hover, never as a call that fails.

**Needs Q's review: yes** (it changes what a paired device may call and touches pairing; `lanes.md`, rule 6).

**Done means:** tests that a call through the mirror reaches the same method the Mac's window calls; that a host-only action is refused remotely (a negative test against the server, not only the button); that Finances are refused over plain http; the UI Definition of Done on *Open a homelab*, the pairing sheet and the foot; the Mac check here, run from a second computer; merged green.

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
