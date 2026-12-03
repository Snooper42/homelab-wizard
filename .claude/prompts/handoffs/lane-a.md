# Lane A: the system side: storage, Home, Settings, the watchdog, backups

**Kickoff prompt** (for `create_session`, or for the owner to paste into a new session on this account):

> You are Lane A of the homelab-wizard repository. Read `CLAUDE.md`, then `.claude/prompts/handoffs/how-to-work.md`, then `.claude/prompts/handoffs/lane-a.md`, and do the first task in its queue exactly as written: prove each cause before fixing it, ask the owner only by pop-up, finish to merged, hand off, and start the next.

## Heads-up from the other lane

- Dec 3, from Lane B, for your queue (the owner, Dec 3: "stress test if the automations across the suite actually work well"): Lane B will stress Library's automations (inbox, Tdarr, podcasts, trash, scrubber) for real, at volume, over hours (`lane-b.md`, queue task 4). The suite's others are yours: the watchdog's heal and alerts, backups and their restore test, the nightly update and its rollback, the disk warnings. Same way: run for real in the cloud container, schedules run fast, count what failed or stalled, prove each, fix with a test, one-line `~/Homelab` checks for the owner.
- Dec 3, from Lane B: `go test -race ./cmd/homelab` fails two of yours on main itself (`f15760c`), alone and on a quiet machine in the cloud container: `TestAChangeWaitsForAnotherProcesssTurn` (*a preview waited (exit 0, 7.36s)*) and `TestUpWaitsForTheDriveBeforeItsTurn` (*up did not go on once the drive was there*, after 21.5s). Both pass without `-race`, as CI runs them. They look like timing limits too tight for the race detector's slowdown; rule 9 asks for `-race`, so they're yours to fix (never loosen what they assert). The whole package also needs over 30 minutes under `-race` here (~83 min with two runs at once): `TestNotifySetupUsesAToken` alone waits 57 s on 2.6 s of CPU.
- Dec 3, from Lane B, for you to do (the owner, Dec 3: "the disk runway shouldn't count Library's trash as the drive filling"): on the owner's media drive, shrinking put 72 GB of originals in Library's `.tidy-trash` in two days, which the runway read as the drive filling. Library now keeps that trash a week and empties it, oldest day first, while the drive is getting full or the runway says full within 14 days (Lane B's PR, `make_room` in `tools/media/media_common.py`). The runway is yours (`internal/diskspace`): `media.TidyTrashBytes(drive)` (`internal/media/tidytrash.go`, tested) is what Library's trash holds at the top of a drive (`diskspace.ExternalDrive`); adding it back to a sample's `Free` in `diskspace.Record` (or before `Runway`) would stop the trash reading as filling. Careful of the loop: `mediaRoom` (`cmd/homelab/media.go`) reads the runway to decide when Library empties its trash, so with the trash added back the runway only fires for real growth, which is what's wanted.
- Dec 3, from Lane B: `.github/workflows/release.yml` now also builds a release when only `tools/media/**` (Library's engines) changes (the owner, Dec 3): `upgrade` and the app's Update move only to a release, so an engine-only fix used to wait for the next app change.

## Queue

### 1. Mirror: the Mac app on another computer

**Owner notice to aim for:** *Homelab Wizard on another computer opens the Mac's homelab, 1:1, over Wi-Fi or Tailscale, running no homelab of its own.*

**Ask (Dec 3):** *"I want it to be a 1:1 mirror of the Mac app running."* Mockups: https://claude.ai/artifact/Ko78rgGCbjiWvzGx3FGur5

**Known:**
- `homelab serve` (`internal/companion`) serves the frontend and methods to paired devices, home network or tailnet only; pairing, devices, flags (`Change`, `Private`, `Member`, `Finances`, `Stream`) exist.
- Served: `phoneMethods` (`cmd/homelab/serve.go`) + `serve_web*.go`, about 40 of about 148 `App` methods.
- `web/dist/companion.js` swaps `window.go.main.App` for a network `Proxy`. `EventsOn` (`web/src/app.ts`) has no network side.
- Windows and Linux builds exist (`app/build`).

**Build:**
1. Serve every `App` method, or list it as host-only. A test fails on any exported method that is neither.
2. Stream the desktop's events to the mirror (`Stream`).
3. Connect mode: first launch offers the Mac (Bonjour on Wi-Fi, tailnet name) or *This computer*; pair by code; calls and events go to the Mac; no Docker locally; the foot reads *Mac mini · connected*. Where the device token lives: ask the owner (default: a file only that account reads).
4. Host-only actions show *Only on the Mac*, never a failing call.

- From *The web page, rough around the edges* (Dec 3): the web page now draws Settings as the app does (its list in the sidebar, General first, the page's name in the bar); what stays the Mac window's own is hidden by `onPhone()` or `html.companion` (This Mac's Updates and Help boxes, `Host`'s `remote`). The web page's layout is checked at 390, 768, 820 and 1180 (`webLayoutScreens` in `app/preview/shoot.mjs`): add the mirror's new screens there. An iPad upright gives a page narrower (555–607px) than the app's window ever does (860px minimum, `app/window.go`): rules scoped `html:not(.companion)` inside `@container (max-width: 760px)` have a companion copy for 701px and up.

**Rules:** rule 6 holds (no wipe or backup deletion remotely). Finances only over https. **Needs Q's review: yes.**

**Done means:** a mirrored call reaches the same method; host-only refused by the server (negative test); Finances refused over http; UI Definition of Done on the new screens; Mac check from a second computer; merged green.

### 2. Make your own stack

**Owner notice to aim for:** *All apps has* New stack*: name a group of apps (picked, or from a pasted compose file), and it shows and installs like Household or Media automation.*

**Ask (Dec 3):** a way to add stacks again, *"like a media stack or a cloud stack. Certain apps that jell together."* Mockups (screens 1 to 3 of Idea 1): https://claude.ai/artifact/Ko78rgGCbjiWvzGx3FGur5

**Known:**
- Stacks exist as **Sets** on All apps: `x-homelab-bundles` in `compose.yaml` → `api.Catalog.Presets` (`internal/api/api.go`). `web/src/screens/choose.ts` hides presets whose id starts `stack:` (one per stack folder). *Choose stacks* was renamed *Choose apps* (CHANGELOG).
- Your own apps: `internal/custom`, `homelab custom add`, `App.AddCustom`, one image per app, written to `stacks/custom/compose.yaml` (git-ignored). Paste a compose file was designed (Nov 21, `arr-loop.md` round 25: `custom.Read`, secrets to `.env`, `privileged`/`cap_add`/devices/host network/Docker socket left out, N30) but never built; its branch is gone.
- The scope freeze covers new **catalog** apps. A stack the owner makes is theirs, like `stacks/custom`: git-ignored, never in the catalog.

**Build:**
1. Own stacks kept in a git-ignored file (e.g. `stacks/custom/stacks.yaml`, locked writes as `custom` does), read into `Presets` beside the built-in ones; *Sets* says **Stacks**; a **New stack** card first.
2. New stack sheet: name, tick apps from the catalog and your own apps. Edit and Remove on the stack's page (removing a stack never removes its apps or data).
3. *Or paste a compose file*: finish the Nov 21 design (`custom.Read`), several services in one paste, each turned into a `Spec`, never copied as written.

**Rules:** nothing pasted gets more than `homelab custom add` allows (N30). Secrets to `.env` only. Never written into `compose.yaml`.

**Done means:** a test that an own stack shows and installs like a built-in one; that a pasted `privileged`, Docker socket or host network is left out and said; that a typed password lands in `.env`, not the compose file; removing a stack keeps its apps; UI Definition of Done on All apps, the sheet and the stack's page; merged green.

## Mac checks

(Each merged task adds its check here: one-line commands, and what they should show.)

**Every session reads this:** the owner will not install the Claude desktop app or use Remote Control, and said *"Don't suggest it."* Never offer it. Mac checks stay one-line commands the owner runs in Termius and pastes back (or something to look at in the app).

### The web page on an iPad, an iPhone and a browser (merged Dec 3): READY FOR MAC VERIFICATION

After updating, on the iPad paired to make changes (and on an iPhone, and a computer's browser, if at hand). Nothing to run; nothing changes unless you press Check now.

1. iPad, upright and on its side: Settings opens on *General*; the list on the left has the coloured squares and *Search settings* at its top; the bar says *General* (then the page you pick). *This Mac* has no *Updates* box, no *Change…* by the homelab folder, no *Runs in the background*.
2. iPad upright: on Home, each app in *Your apps* is its name, then its state, then its address, each on one line; Backups › *Each app* is one line per app; Subscriptions' *Replaced now* is one card across. At the top of the sidebar, *Home* has its name under the icon in a rounded box.
3. iPad: the reload icon beside *Find an app* is Check now; tap it, it turns, then Home is read again.
4. iPhone: Settings has *Page* with *General* picked and the search across the page; the bar on Home is empty, elsewhere ‹ and where it goes. On Home, *Pause updates* sits inside *This machine*.

### A swipe goes back every time (merged Dec 3): READY FOR MAC VERIFICATION

After updating, in the app, with the trackpad. Nothing to run and nothing changes.

1. Open Settings › Storage, then Library, then Home. Swipe two fingers to the right, and again at once, before the page stops: Library, then Settings on *Storage*. A small ‹ shows at the left edge each time.
2. Swipe two fingers to the left: forward again, a › at the right edge.
3. Swipe right a little on a slant (as a hand swings), and right just after scrolling a page down: each goes back. Scrolling up and down alone never does.

### Settings looks like System Settings (merged Dec 3, #1036): READY FOR MAC VERIFICATION

After updating, in the app. Nothing to run and nothing changes.

1. Settings: the list on the left has a small coloured square for each page (General grey, Alerts red, Appearance indigo) and *Search settings* at its top. The bar beside ‹ › says the page's name (*Storage*); no big *Settings* title over the page.
2. Settings › Storage: two rounded boxes, *Folders* and *Space* in small grey over them; each row is a name on the left and its field, switch or button at the right. With an app stopped, the yellow line lines up with the boxes.
3. Settings › This Mac: *Take the homelab off this Mac* is one row; **Take off…** opens a sheet with the five ticks, and **Close** puts it away. Nothing is taken off unless you go on to type the word, as before.
4. Go to Home, then back to Settings: the page you left shows, never an empty page.

### Settings says little (merged Dec 3): READY FOR MAC VERIFICATION

After updating, in the app. Nothing to run and nothing changes.

1. Settings › Storage: each row is a name and its control, no grey sentence under any. *Low space warning* has *% free* after a short field, *Keep free for downloads* has *GB*. Hover (or click) the ⓘ beside *Weekly cleanup*: a small card says how it works.
2. Settings › General: no grey line under *Update apps every night*, *Restart an app…*, *Undo an update…*, *On This Mac's screen*, *Home only*; each has an ⓘ.
3. Settings › This Mac: *Take the homelab off this Mac* is its heading and five ticks, no paragraph; hover a tick for what it takes.
4. On the iPad's page (Settings): tap an ⓘ; the card opens.

### Storage protections (merged Dec 2): parts 1 and 3 VERIFIED Dec 3; 2 and 4 READY FOR MAC VERIFICATION

The owner's output, Dec 3 (0.51.4): part 1 showed both lines (this Mac's disk 11%, the media drive 7%); part 3 showed *Cleared the homelab's leftovers: 2.0 GB freed (8 images of apps no longer installed, Docker's build cache and untagged images), and 5,642 of Library's logs of runs that changed nothing*, and the recycle bin still there; part 4 showed nothing yet (the first week). Part 2 not run (it changes the *arr apps).

After updating, in the homelab folder. Read-only unless said.

1. `echo "== getting full"; cd ~/Homelab && ./homelab doctor 2>&1 | grep -i "getting full"`
   Should show two lines, one for this Mac's disk and one for the media drive, each *is getting full: … free of … (10%)* (yellow `!`). On Home, This Mac's card says *Getting full · Media getting full* in yellow (hover for the numbers), and its free space is yellow. Within 15 minutes the phone gets one alert per disk, and no more after that.
2. `echo "== downloads stop"; cd ~/Homelab && ./homelab wire --apply 2>&1 | grep -i "stops importing"`
   **Changes** Sonarr's, Radarr's and Lidarr's *Minimum Free Space* to 51200 MB. Should show three lines, *… stops importing with under 50 GB free on the drive*, each `done` (`already` a second time). *Did not answer* means Library has them resting; run it again after a download wakes them.
3. The morning after the next nightly backup: `echo "== weekly clean"; cd ~/Homelab && grep -i "weekly clean\|leftovers" scripts/logs/backup.log | tail -3`
   Should show *Cleared the homelab's leftovers: … GB freed (… images of apps no longer installed, …)*, the same line as in Recent activity. Then `echo "== recycle bin still there"; cd ~/Homelab && ls -d '/Volumes/Media/$RECYCLE.BIN'` should still list it.
4. A week after updating: `echo "== what grew"; cd ~/Homelab && ./homelab digest --no-money | grep -i grew`
   Should show *Grew most this week: TV +… GB, …*. In the first week it shows nothing (there is no reading a week old yet).

### Check now (merged Dec 3): parts 1 and 3 VERIFIED Dec 3; 2 READY FOR MAC VERIFICATION

The owner's output, Dec 3 (0.51.4): part 1 printed the one check failing then (*disk runway (photos)*, a real one) and `exit 1`; part 3 showed that run's time.

After updating, in the homelab folder. Read-only: the checks run, nothing is restarted and nothing new is alerted.

1. `echo "== check now"; cd ~/Homelab && ./homelab watchdog --now --quiet; echo "exit $?"`
   Should print only the checks that fail now (none: `exit 0`), within a minute. Run it right after the 15-minute run and the phone gets nothing.
2. On Home, the small reload icon beside *Find an app* is Check now (hover says so). Click it: it turns for a few seconds, then Home is read again. A warning that's already fixed (the DNS warning across the top) goes; one still failing stays. Nothing pops up either way.
3. `echo "== last check"; cd ~/Homelab && grep -o '"checked": "[^"]*"' scripts/logs/watchdog-state.json`
   Should show the time of the click (the Mac's local time, with its offset).

## Log

- Dec 2: the lane opened (the owner: two accounts, two lanes).
- Dec 2: **Storage protections** merged (four parts, each switched in Settings › Storage, on by default: `DISK_WARN_PERCENT`, `DISK_CLEANUP`, `IMPORT_MIN_FREE_GB`, `DIGEST_GROWTH`). Proven first: Sonarr, Radarr and Lidarr (real containers, Dec 2) keep the minimum as `minimumFreeSpaceWhenImporting` in MB (100 out of the box) under `config/mediamanagement`, saved whole with `PUT …/1`; the new wiring step ran against them, read back 51200 each, and found them `already` the second time. The weekly clean ran against the real engine: an image under a `homelab-rollback/` name and one a stopped container used stayed, the leftover went. What grew comes from a new daily reading (`data/growth.json`) of sizes already measured (`data/storage.json`, Library's `sizes.json`; a library measured again at night when Library's own is over six days old). The getting-full alert is not a watchdog check (it doesn't fail the heartbeat or the run); `data/disk-filling.json` keeps it to once per disk until there's room again. Assumptions (the conservative choice each time): the clean runs from the nightly backup, so its first run is the first night after updating; an image removal is never forced (the engine refuses one a container uses); a Library log of a run the clean doesn't know is kept. Left: the owner's Mac check above; the real-Docker wire test (`test/realdocker/wire_test.go`, nightly, by hand) now reads the minimum back, and couldn't run here (lscr.io is blocked in the cloud container).
- Dec 3: **Settings says little** merged (#1034). Found first, in pictures of every page (light, dark, 1280 and 1024): the `.env.example` help was already hidden under each row (shown only while searching) and its ⓘ was a `title` tooltip, which a tap on the iPad never opens; the words were elsewhere: brackets in names that wrapped them to two lines (*Domain (empty: addresses on your tailnet)*, *Usenet server port (SSL; empty: 563)*), Setup's sentence in orange under a row (*Backups leave this machine: Install a cloud drive's app…*), a grey line under every row of General and of This Mac's Updates, the paragraph and five notes of *Take the homelab off*, and the lines atop Phones, People, Alerts sent and the tailnet devices. Also found: a rarely changed setting (class `more`) took `.more { margin-top:16px }`, a folded section's style, so those rows sat 16px apart (proven by measuring the rows: 76px tall, 92px apart). Built: the ⓘ is `parts/Hover` (hover, focus or a tap); the help line is gone from the form (search still finds by it); a Setup step still to do is *To do* in yellow on the row, its why on hover; names lost their brackets, with a unit after a number's field (`settingUnits`) and pop-ups for a few known values (`settingChoices`: Film quality, Search through the VPN, the update channel); General, Updates, Uninstall and Phones keep their words behind ⓘ or on hover. Every Settings page is in `layoutScreens` now (`settingsPage(page, name)` opens one, an app's in its fold). The smoke *Settings says little* names, page by page, the sentences gone and those kept behind ⓘ, and fails on main. Assumptions (the conservative choice): `HOMELAB_BASELINE` stays a field (its empty and `full` mean the same, which a pop-up would show twice); the diagnostics button keeps its name, since the docs use it; the pairing panel keeps its steps (scan, Pair, Add to Home Screen) and the Wi-Fi link behind its click, which the owner's usability tasks asked for.
- Dec 3: **Check now** merged. Proven first: Home's warnings across the top come from the watchdog's state (`internal/health` `State.Failing`), written only by the scheduled run; nothing ran it on demand. Built: `homelab watchdog --now` runs the same checks and `State.Recheck` only clears (a check passing again recovers, with the phone's *recovered* and its alert marked cleared; a failing one's words are brought up to date); it never confirms or counts a new failure, adds to the days' runs, or does the schedule's changes (restarts, rollbacks, battery saver, restart-loop stops, names following a move, getting-full alert, heartbeat, snooze wake-ups). The app's `CheckNow` runs it (one at a time) and Home reads again (apps, disks, agent). On Home it is a small reload icon beside Find an app (the owner, Dec 3, by pop-up: *"can't it be a bit more subtle?"*, then *Small icon, no words*), with no Check again on the warnings. The owner then chose, by pop-up: nothing pops up; a new failure Check now finds shows on Home at once (`State.Found`, never alerted until the schedule confirms it); checks that couldn't run turn the icon yellow with why on hover; all well says nothing. Two runs never overlap: `data/watchdog.lock` (a dead run's, or one older than 10 minutes, is taken over). Also: the Apps card's *Start* is plain while a warning across the top has its own blue button (the layout check's one-main-button rule caught it on main). Assumptions (the conservative choice): Check now is on the computer only, not the phone page; the schedule's runs, not Check now's, count toward the week's *% up* and confirm a failure. In the cloud container `go test -race ./cmd/homelab` runs past 60 minutes, and `TestAChangeWaitsForAnotherProcesssTurn` and `TestUpWaitsForTheDriveBeforeItsTurn` (turn_test.go) fail there identically on `main`: environmental, not a regression; CI (no -race) is the gate. The repo's Playwright wants browser build 1255; point `PLAYWRIGHT_BROWSERS_PATH` at a folder of links to `/opt/pw-browsers` with `-1255` names linking the `-1243` builds.
- Dec 3: **Settings looks like System Settings** merged (#1036). Mockups of three directions first (https://claude.ai/artifact/D3uV2S56vVMv3PjYjf3mRD); the owner picked **A** by pop-up, and the uninstall ticks in a sheet. Built: coloured squares in the list (`Nav.tsx` `pageTints`), the search at the list's top (`placeSearch`, back over the page when the list folds away), the page's name in the shell's bar, the `.env` form in boxes with small headings (`Form.tsx` `boxes`, `settings.ts` `settingBoxes`), General and This Mac as boxes of rows (`settings/Box.tsx`), the other pages' titles over their box (`CardBody`), *Take off…* opening a sheet (`Uninstall.tsx`). Then the owner asked, by pop-up, to fix every quirk found in the pictures: the stopped-app line lined up with the boxes, titles over the boxes, *Show all settings* at the boxes' right, a fold's name on one line and *Other apps* lined up, a phone's pop-ups alike; the smoke *Settings looks like System Settings* checks each (it failed on the commit before). Found on the way, on main too: coming back to Settings before it was ever read put back an empty page (`keepsTabs` now ignores an empty one; *Health in one line* asserts a page shows); and `test (windows-latest)` failed on main in `internal/dnsrelay` (the tests' port helper hit Hyper-V's reserved TCP ranges; it now starts half its tries from a free TCP port). Assumptions (the conservative choice): the diagnostics button keeps its name (the docs use it) in a row named *Help*; Library's settings (Lane B's engines) get a box but no headings.
- Dec 3: **The media drive filling (the owner's Mac).** Check now's *disk runway* said the media drive would be full around Dec 11 (8.5 GB a day). Measured with the owner: nothing new had arrived; Library's `.tidy-trash` held 72 GB of originals it replaced while shrinking (Dec 2 and 3; kept 30 days), and the drive's old Windows `$RECYCLE.BIN` 40 GB (Oct 19). The owner emptied both by hand (71 → 184 GB free) and gave Lane B, by pop-up: a week's keep, Library emptying its trash oldest first when a drive is getting full, and the runway not counting Library's trash. If that last part lands in `internal/diskspace`, it's ours: Lane B will say so under *Heads-up*.
- Dec 3: **The web page, rough around the edges** merged. Asked first, by pop-up: the owner picked all four (Settings, lists, sidebar and bar, taps), and said *"i meant ipad, web browser, iphone. it's all pretty rough all around"*; and yes to Check now on the iPad. Found, in pictures at 390, 768, 820, 1180 and 1280 and with the layout check: the web page kept Settings' older look on purpose (`!onPhone()` in `screens/settings.ts`, every list rule scoped `html:not(.companion)`), opened on This Mac with an empty Updates box and the Mac window's own Change… and background jobs, and its bar was the phone's ‹ Home at every width; the sidebar strip had two columns for Home alone and no names; an iPad upright leaves the page 555–607px, narrower than the app's window ever is (860), where the app's stacked rows were scoped out of the web page and Backups' phone rows applied at every width (cells wrapped, the table's lines left in pieces); Subscriptions' two cards cut names (*Paperless- / ngx*); Pause updates spilled out of This machine on an iPhone (the card's foot was 52px tall); two main buttons on Home and Backups (Continue, Skipped's Start, now plain); taps were finger-sized only under 700px. Built: Settings as the app's (list in the sidebar above 700px, the pop-up in `#settingsPick` below, General first, Appearance left out), the bar the computer's above 700px, the strip boxed and named with one column per section, the stacked rows and one card across for 701px+ pages under 760px, `pointer: coarse` sizes for an iPad, and `CheckNow` a phone method (Change). Every new check fails on main (48 failures); the layout check now runs over 12 of the web page's screens at four sizes (`webLayoutScreens`). Assumptions (the conservative choice): the Mac is still *This Mac* on the web page (the iPad's Safari reports itself as a Mac, so a name from the browser would be wrong anyway; naming it after the host is the mirror task's); Library stays off the web page (its calls aren't served; the mirror task).
- Dec 3: **A swipe goes back every time** merged. Reproduced in the preview with wheel events shaped as a Mac trackpad sends them (growing deltas every 16ms, then momentum decaying for about a second after the fingers lift), checked under Node in `app/preview/swipe.mjs`, which fails on main's logic in five cases. Proven causes: (1) a second swipe while the first's momentum still came did nothing: the 300ms pause that ends a swipe never came, so it stayed *swiped*; a swipe's deltas growing again after falling to a few pixels now start a new one; (2) an uneven swipe at about 35° was dropped, each event steeper than 45° thrown away: the direction is now decided from a swipe's first 8 pixels, and a scroll up or down never goes back; (3) with natural scrolling off, WebKit flips the deltas, so fingers to the right went Forward (usually nothing there): `webkitDirectionInvertedFromDevice` now says which way the fingers went (the owner didn't know their setting, by pop-up; it's right either way now). Ruled out: Wails' WKWebView doesn't take the gesture (v2.17.1 never sets `allowsBackForwardNavigationGestures`, off by default); no element scrolls sideways on Home, Library or Settings at 1280 or 1024 (a scroller that takes a swipe's start now keeps the rest of it, as Safari does). The logic moved to `web/src/swipe.ts`; the smoke *Two swipes back in a row go back twice, to the page each left* fails on main and checks the bar, ⌘] and the mouse's back button agree, and that Settings comes back on Storage. The owner chose, by pop-up, to keep the ‹ arrow rather than a slide that follows the fingers. Assumption (the conservative choice): the distance stays 150 pixels, momentum counting toward it; nothing measured on the Mac says otherwise. Left: the Mac check above, since no real trackpad's events can be replayed here.
