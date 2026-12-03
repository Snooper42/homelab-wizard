# Lane A: the system side: storage, Home, Settings, the watchdog, backups

**Kickoff prompt** (for `create_session`, or for the owner to paste into a new session on this account):

> You are Lane A of the homelab-wizard repository. Read `CLAUDE.md`, then `.claude/prompts/handoffs/how-to-work.md`, then `.claude/prompts/handoffs/lane-a.md`, and do the first task in its queue exactly as written: prove each cause before fixing it, ask the owner only by pop-up, finish to merged, hand off, and start the next.

## Heads-up from the other lane

(Nothing yet.)

## Queue

### 1. The web page on a phone or iPad, rough around the edges

**The owner's ask (Dec 3):** they paired their iPad's browser (Settings › Phones › Pair a phone, or `./homelab phone pair` in the homelab folder) and said: *"The web component is a bit rough around the edges. But we can get to that later."*

**First:** ask the owner by pop-up what looked off (which screens, what they tapped), with the likely candidates as options, before changing anything. The preview runs the phone page with `phone: ['companion']` on a smoke (`app/preview/shoot.mjs`).

**From Settings says little (Dec 3):** the ⓘ beside a setting now opens on a tap (`parts/Hover`), so the iPad has the help the hover gave; worth asking whether the iPad's Settings reads right too.

**From Check now (Dec 3):** Check now is hidden on the phone page (`html.companion #checkNow`, `web/dist/style.css`): the companion has no `CheckNow` method (`cmd/homelab/serve.go` `phoneMethods`). If the owner wants it on the iPad, it is a phone method that runs `homelab watchdog --now` (a change, so `Change: true`), and the button shown again.

## Mac checks

(Each merged task adds its check here: one-line commands, and what they should show.)

**Every session reads this:** the owner will not install the Claude desktop app or use Remote Control, and said *"Don't suggest it."* Never offer it. Mac checks stay one-line commands the owner runs in Termius and pastes back (or something to look at in the app).

### Settings says little (merged Dec 3): READY FOR MAC VERIFICATION

After updating, in the app. Nothing to run and nothing changes.

1. Settings › Storage: each row is a name and its control, no grey sentence under any. *Low space warning* has *% free* after a short field, *Keep free for downloads* has *GB*. Hover (or click) the ⓘ beside *Weekly cleanup*: a small card says how it works.
2. Settings › General: no grey line under *Update apps every night*, *Restart an app…*, *Undo an update…*, *On This Mac's screen*, *Home only*; each has an ⓘ.
3. Settings › This Mac: *Take the homelab off this Mac* is its heading and five ticks, no paragraph; hover a tick for what it takes.
4. On the iPad's page (Settings): tap an ⓘ; the card opens.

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

### Check now (merged Dec 3): READY FOR MAC VERIFICATION

After updating, in the homelab folder. Read-only: the checks run, nothing is restarted and nothing new is alerted.

1. `echo "== check now"; ./homelab watchdog --now --quiet; echo "exit $?"`
   Should print only the checks that fail now (none: `exit 0`), within a minute. Run it right after the 15-minute run and the phone gets nothing.
2. On Home, the small reload icon beside *Find an app* is Check now (hover says so). Click it: it turns for a few seconds, then Home is read again. A warning that's already fixed (the DNS warning across the top) goes; one still failing stays. Nothing pops up either way.
3. `echo "== last check"; grep -o '"checked": "[^"]*"' scripts/logs/watchdog-state.json`
   Should show the time of the click (in UTC).

## Log

- Dec 2: the lane opened (the owner: two accounts, two lanes).
- Dec 2: **Storage protections** merged (four parts, each switched in Settings › Storage, on by default: `DISK_WARN_PERCENT`, `DISK_CLEANUP`, `IMPORT_MIN_FREE_GB`, `DIGEST_GROWTH`). Proven first: Sonarr, Radarr and Lidarr (real containers, Dec 2) keep the minimum as `minimumFreeSpaceWhenImporting` in MB (100 out of the box) under `config/mediamanagement`, saved whole with `PUT …/1`; the new wiring step ran against them, read back 51200 each, and found them `already` the second time. The weekly clean ran against the real engine: an image under a `homelab-rollback/` name and one a stopped container used stayed, the leftover went. What grew comes from a new daily reading (`data/growth.json`) of sizes already measured (`data/storage.json`, Library's `sizes.json`; a library measured again at night when Library's own is over six days old). The getting-full alert is not a watchdog check (it doesn't fail the heartbeat or the run); `data/disk-filling.json` keeps it to once per disk until there's room again. Assumptions (the conservative choice each time): the clean runs from the nightly backup, so its first run is the first night after updating; an image removal is never forced (the engine refuses one a container uses); a Library log of a run the clean doesn't know is kept. Left: the owner's Mac check above; the real-Docker wire test (`test/realdocker/wire_test.go`, nightly, by hand) now reads the minimum back, and couldn't run here (lscr.io is blocked in the cloud container).
- Dec 3: **Settings says little** merged (#1034). Found first, in pictures of every page (light, dark, 1280 and 1024): the `.env.example` help was already hidden under each row (shown only while searching) and its ⓘ was a `title` tooltip, which a tap on the iPad never opens; the words were elsewhere: brackets in names that wrapped them to two lines (*Domain (empty: addresses on your tailnet)*, *Usenet server port (SSL; empty: 563)*), Setup's sentence in orange under a row (*Backups leave this machine: Install a cloud drive's app…*), a grey line under every row of General and of This Mac's Updates, the paragraph and five notes of *Take the homelab off*, and the lines atop Phones, People, Alerts sent and the tailnet devices. Also found: a rarely changed setting (class `more`) took `.more { margin-top:16px }`, a folded section's style, so those rows sat 16px apart (proven by measuring the rows: 76px tall, 92px apart). Built: the ⓘ is `parts/Hover` (hover, focus or a tap); the help line is gone from the form (search still finds by it); a Setup step still to do is *To do* in yellow on the row, its why on hover; names lost their brackets, with a unit after a number's field (`settingUnits`) and pop-ups for a few known values (`settingChoices`: Film quality, Search through the VPN, the update channel); General, Updates, Uninstall and Phones keep their words behind ⓘ or on hover. Every Settings page is in `layoutScreens` now (`settingsPage(page, name)` opens one, an app's in its fold). The smoke *Settings says little* names, page by page, the sentences gone and those kept behind ⓘ, and fails on main. Assumptions (the conservative choice): `HOMELAB_BASELINE` stays a field (its empty and `full` mean the same, which a pop-up would show twice); the diagnostics button keeps its name, since the docs use it; the pairing panel keeps its steps (scan, Pair, Add to Home Screen) and the Wi-Fi link behind its click, which the owner's usability tasks asked for.
- Dec 3: **Check now** merged. Proven first: Home's warnings across the top come from the watchdog's state (`internal/health` `State.Failing`), written only by the scheduled run; nothing ran it on demand. Built: `homelab watchdog --now` runs the same checks and `State.Recheck` only clears (a check passing again recovers, with the phone's *recovered* and its alert marked cleared; a failing one's words are brought up to date); it never confirms or counts a new failure, adds to the days' runs, or does the schedule's changes (restarts, rollbacks, battery saver, restart-loop stops, names following a move, getting-full alert, heartbeat, snooze wake-ups). The app's `CheckNow` runs it (one at a time) and Home reads again (apps, disks, agent). On Home it is a small reload icon beside Find an app (the owner, Dec 3, by pop-up: *"can't it be a bit more subtle?"*, then *Small icon, no words*), with no Check again on the warnings. The owner then chose, by pop-up: nothing pops up; a new failure Check now finds shows on Home at once (`State.Found`, never alerted until the schedule confirms it); checks that couldn't run turn the icon yellow with why on hover; all well says nothing. Two runs never overlap: `data/watchdog.lock` (a dead run's, or one older than 10 minutes, is taken over). Also: the Apps card's *Start* is plain while a warning across the top has its own blue button (the layout check's one-main-button rule caught it on main). Assumptions (the conservative choice): Check now is on the computer only, not the phone page; the schedule's runs, not Check now's, count toward the week's *% up* and confirm a failure. In the cloud container `go test -race ./cmd/homelab` runs past 60 minutes, and `TestAChangeWaitsForAnotherProcesssTurn` and `TestUpWaitsForTheDriveBeforeItsTurn` (turn_test.go) fail there identically on `main`: environmental, not a regression; CI (no -race) is the gate. The repo's Playwright wants browser build 1255; point `PLAYWRIGHT_BROWSERS_PATH` at a folder of links to `/opt/pw-browsers` with `-1255` names linking the `-1243` builds.
