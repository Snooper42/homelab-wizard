# Lane A: the system side: storage, Home, Settings, the watchdog, backups

**Kickoff prompt** (for `create_session`, or for the owner to paste into a new session on this account):

> You are Lane A of the homelab-wizard repository. Read `CLAUDE.md`, then `.claude/prompts/handoffs/how-to-work.md`, then `.claude/prompts/handoffs/lane-a.md`, and do the first task in its queue exactly as written: prove each cause before fixing it, ask the owner only by pop-up, finish to merged, hand off, and start the next.

## Heads-up from the other lane

- Dec 3, from Lane B, for your queue (the owner, Dec 3: "stress test if the automations across the suite actually work well"): Lane B will stress Library's automations (inbox, Tdarr, podcasts, trash, scrubber) for real, at volume, over hours (`lane-b.md`, queue task 4). The suite's others are yours: the watchdog's heal and alerts, backups and their restore test, the nightly update and its rollback, the disk warnings. Same way: run for real in the cloud container, schedules run fast, count what failed or stalled, prove each, fix with a test, one-line `~/Homelab` checks for the owner.
- Dec 3, from Lane B: `go test -race ./cmd/homelab` fails two of yours on main itself (`f15760c`), alone and on a quiet machine in the cloud container: `TestAChangeWaitsForAnotherProcesssTurn` (*a preview waited (exit 0, 7.36s)*) and `TestUpWaitsForTheDriveBeforeItsTurn` (*up did not go on once the drive was there*, after 21.5s). Both pass without `-race`, as CI runs them. They look like timing limits too tight for the race detector's slowdown; rule 9 asks for `-race`, so they're yours to fix (never loosen what they assert). The whole package also needs over 30 minutes under `-race` here (~83 min with two runs at once): `TestNotifySetupUsesAToken` alone waits 57 s on 2.6 s of CPU.
- Dec 3, from Lane B, for you to do (the owner, Dec 3: "the disk runway shouldn't count Library's trash as the drive filling"): on the owner's media drive, shrinking put 72 GB of originals in Library's `.tidy-trash` in two days, which the runway read as the drive filling. Library now keeps that trash a week and empties it, oldest day first, while the drive is getting full or the runway says full within 14 days (Lane B's PR, `make_room` in `tools/media/media_common.py`). The runway is yours (`internal/diskspace`): `media.TidyTrashBytes(drive)` (`internal/media/tidytrash.go`, tested) is what Library's trash holds at the top of a drive (`diskspace.ExternalDrive`); adding it back to a sample's `Free` in `diskspace.Record` (or before `Runway`) would stop the trash reading as filling. Careful of the loop: `mediaRoom` (`cmd/homelab/media.go`) reads the runway to decide when Library empties its trash, so with the trash added back the runway only fires for real growth, which is what's wanted.
- Dec 3, from Lane B: `.github/workflows/release.yml` now also builds a release when only `tools/media/**` (Library's engines) changes (the owner, Dec 3): `upgrade` and the app's Update move only to a release, so an engine-only fix used to wait for the next app change.

## Queue

### 1. Rich logos on Home and Settings, from Logo.dev

**Owner notice to aim for:** *With a Logo.dev key in `.env`, Home's apps, an app's page, Subscriptions and Settings show each app's and service's real logo, kept on the Mac.*

**Ask (the owner, Dec 3, by pop-up in Lane B's session):** logos *"pushed to the next level across the whole app, using Logo.dev so every logo is rich."* Lane B does Finances first, then Library; this lane does **Home's apps, an app's page, Subscriptions, and Settings**.

**Rules (the owner's):**
- Each name is looked up on Logo.dev **once** and the logo kept; never fetched live each time.
- Nothing is looked up unless `LOGO_DEV_TOKEN` is in `.env`. Never ask the owner to paste the key.
- **Wait until Lane B's Finances logos are merged**, then reuse its lookup-and-keep code; don't build a second one. If it lives in Lane B's code, moving it to a shared place is a small pull request of its own (`how-to-work.md`, *Two lanes*).

**Known (what's there):** `app/financelogo.go` with `sitelogo.FromLogoDev` (`internal/sitelogo/sitelogo.go`); `internal/appicon` for each app's own icon; the plan in `docs/Redesign.md` (*A logo service, off until turned on*: key kept like the other secrets, asked for by the computer, never a page or the phone).

**First:** pictures of what each of the four screens shows today (light and dark, 1280 and 1024), before building anything.

### 2. Stress the system side's automations

**Owner notice to aim for:** *Each automation on the system side (the watchdog's restarts and alerts, backups and their restore test, the nightly update and its rollback, the disk warnings) was run for real at volume; what failed or stalled is fixed, and the owner has a one-line check for each.*

**Ask (the owner, Dec 3, via Lane B):** *"stress test if the automations across the suite actually work well."* Lane B does Library's (its task 4); these are ours.

**How:** run each for real in the cloud container (`sudo dockerd &`), schedules made fast, over hours; count what failed or stalled; prove each cause, fix with a test that fails first; one-line `cd ~/Homelab && …` checks for the owner. Also here: `TestAChangeWaitsForAnotherProcesssTurn` and `TestUpWaitsForTheDriveBeforeItsTurn` fail under `-race` in the cloud container, on main too (Lane B's heads-up): timing limits too tight for the race detector; widen the time, never loosen what they assert.

### 3. The weekly clean leaves the old versions of apps still installed

**Owner notice to aim for:** *After an app updates, its old image goes by itself a week later; `docker system df` no longer shows gigabytes of reclaimable images.*

**Ask (the owner, Dec 4, by pop-up):** the internal disk crept up; `docker system df` showed 63 images for 42 running containers, 8.5 GB reclaimable, freed by hand with `docker image prune -a`. OrbStack also listed as *Unused* `homelab/nginx-proxy-manager-crowdsec:2.16.0` (1.91 GB, 3 weeks old) and `qmcgaw/gluetun:latest` (83 MB, 3 days old).

**Known (code):** `selfClean` (`cmd/homelab/selfclean.go`) runs `builder prune` and `image prune` (untagged only), and `unusedAppImages` removes only the images of catalog apps **not installed** (`gone[repo] && !inUse[repo]`). An installed app's older tagged image (a version bump such as `NPM_VERSION`, the locally built `homelab/*` images, a pinned tag moved on) is never cleared.

**Build:** also clear, for apps still installed, a tagged image no container uses, once past `updates.Keep` (the undo window), keeping what `unusedAppImages` keeps now (any container's image, the newest backup's images, `homelab-rollback/*`). Prove first why `gluetun:latest` was pulled 3 days ago with no container (the nightly update pulling a service that isn't run, e.g. VPN off?) and fix that if so. Tests: an installed app's old tag goes after the window and stays inside it; a stopped container's image stays. **Careful (the owner's Mac, Dec 4):** the running proxy's container lists its image as `a29fb260eef3`, and `docker image inspect a29fb260eef3` says *No such image*, while `docker image ls` lists `homelab/nginx-proxy-manager-crowdsec:2.16.0` as `1492c95b1302` with `U` (in use), and OrbStack calls it *Unused*. Matching by ID alone could clear the image the proxy needs to start again: also keep any image named by a container's `Config.Image`, and never clear a locally built `homelab/*` image an installed app names.

**Mac check:** `docker system df` a week after an update: images' *Reclaimable* near 0.

### 4. Settings' storage counts the way macOS does

**Owner notice to aim for:** *Settings' Internal disk shows the same total and free as macOS's Storage, with what macOS can purge on hover.*

**Ask (the owner, Dec 4, by pop-up):** Settings said *53 GB free of 460 GB*; macOS said *99.22 GB* free of *494.38 GB*. They didn't match.

**Known (code):** `internal/diskspace` counts with `1 << 30` and labels it *GB* (494.38 GB ÷ 1.0737 = 460). Free comes from `statfs` `Bavail` (`diskspace_unix.go`), which leaves out APFS purgeable space (about 40 GB here; no Time Machine snapshots on the Mac, so likely iCloud and caches).

**Build:** decimal GB for what's shown, as Finder and System Settings do; free stays `Bavail` (what the homelab can write now), with *about N GB more macOS can purge* on hover, from `NSURLVolumeAvailableCapacityForImportantUsageKey` (the app is cgo on macOS) or `diskutil info -plist /`'s `APFSContainerFree`, whichever is proven against the real numbers. The warnings, the runway and the `--json` outputs keep their bytes (rule 4); only the words change.

**Mac check:** Settings and macOS's Storage show the same total, and the same free once the purgeable part is added.

## Mac checks

(Each merged task adds its check here: one-line commands, and what they should show.)

**Every session reads this:** the owner will not install the Claude desktop app or use Remote Control, and said *"Don't suggest it."* Never offer it. Mac checks stay one-line commands the owner runs in Termius and pastes back (or something to look at in the app).

**The homelab's Mac (Dec 3):** a MacBook Pro; its containers are named `homelab_<stack>-<service>-1` (`homelab_network-nginx-proxy-manager-1`, `homelab_security-crowdsec-1`), so `docker exec` takes those names.

### Immich uploads over 10 MB (merged Dec 4, #1060): READY FOR MAC VERIFICATION

After updating (CrowdSec restarts with its new config; `./homelab up` if it hasn't).

1. From the Immich phone app, upload a video over 10 MB: it uploads, no *CrowdSec Ban* in its list.
2. `echo "== crowdsec"; cd ~/Homelab && docker exec homelab_security-crowdsec-1 cscli alerts list -l 8` shows no new *request body exceeded*.

### Library's trash is not the drive filling (merged Dec 4, #1061): READY FOR MAC VERIFICATION

A few days after updating, while Library shrinks films: `echo "== runway"; cd ~/Homelab && ./homelab watchdog --now --quiet; echo "exit $?"` shows no *disk runway (media)* from the trash alone. Read-only.

### Make your own stack (merged Dec 4): READY FOR MAC VERIFICATION

After updating, in the app. Nothing changes unless you press Make stack, Save or Remove stack.

1. Home › Find an app (All apps): the heading says *Stacks*, and *New stack* is its first card.
2. *New*: name it *Cloud*, tick two apps, *Make stack*. Its page opens, with *Edit* by its name and the plan beside it; back on All apps, *Cloud* is among the stacks.
3. *Edit* › *Remove stack*: it goes from All apps; its apps are still there, installed or not, as before.
4. `echo "== your stacks"; cd ~/Homelab && cat stacks/custom/stacks.yaml` after step 2 shows *cloud:* with its apps (after step 3, *No such file* when it was the only one).

### The owner's five web page items (merged Dec 3, #1048 to #1056): READY FOR MAC VERIFICATION

After updating (0.51.8 and later). Nothing changes unless you press something.

1. The web page in the browser, on any page: scroll down. The bar with ‹ › and the page's name stays at the very top, solid, nothing showing above or through it (light and dark).
2. Home: Cloudflare Tunnel is nowhere in red; Home › Network shows it as one to add, with Install.
3. Nginx Proxy Manager's page: *What CrowdSec stopped today* is at most five rows, each with *N today*; *N more* opens them all; Clear empties it here and in the app alike.
4. In the browser away from home with Tailscale on: the web page answers. Stop and Start an app there.
5. Home › Network › an app not installed: its page says *What it does*.
6. Settings: the page is *Devices*; its buttons still say *Pair a phone* and *Pair a wall screen*.
7. `echo "== hello"; cd ~/Homelab && curl -s http://localhost:8099/api/hello` shows `{"app":"homelab-wizard","name":…}` (the mirror finds the Mac by it).

### The Mac's app on another computer (merged Dec 3, #1048): READY FOR MAC VERIFICATION (ISSUE-0032)

On a second computer with Homelab Wizard: *Open a homelab* lists the Mac when one is found (else *On another computer…* beside *Choose it*); on the Mac, Settings › Devices, tick *Can make changes*, *Pair a phone*; type the code there. It opens on Home with *… · connected* at the foot; Stop and Start an app there change it on the Mac; *Take the homelab off* and Library say *Only on the Mac*; Settings › General › *Disconnect* opens the computer's own again.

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
- Dec 3: **The Mac's app on another computer** merged (#1048). Asked by pop-up: the mirror's key in a private file; Library left to Lane B (*Only on the Mac* until served). Proven first: 5 desktop methods in no list, and the server answered Uninstall and the rest with 404. Built: every desktop method served, on the mirror (`companion.OnTheMirror`) or only on the host (`companion.OnlyOnHost`, refused as *Only on the Mac*), `TestEveryAppMethodIsServedOrHostOnly` keeping it so; `/api/hello`; the Mac's `dns-sd` registering `_homelab-wizard._tcp`; `app/mirror.go` (pairing, `MirrorCall`, `/api/events`); *Open a homelab* (opens by itself only when one is found), the code step, the foot, *Disconnect*. CI caught: the sheet over a first homelab's *Set it up for me*; Windows keeps no mode bits.
- Dec 3: **The owner's five web page items** (asked ahead of the queue). The bar (#1049): above 700px the web page used the phone's 16px offset and margins while keeping the app's 26/30px padding, so it floated 18px low and 16px short each side; and it was 88% opaque. The tunnel (#1050): a baseline app whose `requires` setting is empty is held back by `up` but was counted missing; `api.NotSetUp`, the watchdog too. CrowdSec (#1051): groups over all of today, five rows, a sheet, Clear in `data/crowdsec-cleared.json` (Clear everywhere and same kind and place: the owner's picks). Tailscale (#1052): the owner picked *everything, away too* after being shown the trade-off; the gate also refused devices at home through a relay. Windows `.env` (#1055): found on #1052's Windows run, a save refused while the relay reads `.env`. Notes for apps not installed (#1053) and Phones → Devices (#1056): open at handoff. Left: the Stop failure (task 0), the owner's Mac checks.
- Dec 3: **The owner's five web page items** done. #1053, #1056 and #1057 merged (#1056 after taking main in: both sides of `shoot.mjs` kept). The Stop failure from the browser at home on Tailscale: the owner, by pop-up, *Works now* (after #1052, on 0.51.8+); its cause was never proven, closed on the owner's word.
- Dec 4: **Make your own stack** merged. Built as the owner's mockups (Idea 1, screens 1 to 3): `internal/stacks` keeps your stacks in `stacks/custom/stacks.yaml` (git-ignored, locked writes); `catalog.Load` reads them in after the catalog's sets as `Own` bundles, so `@<id>` installs one through the same selector (`TestOwnStackShowsAndInstallsLikeABuiltInOne`); an app a stack names that's gone is dropped, a stack named as an app or a set is left out and said by validate. `SaveStack`, `RemoveStack`, `ReadCompose` on the app and the web page (changes; `ReadCompose` https only). All apps: *Stacks*, *New stack* first; the sheet (name, ticked apps with Find, *Or paste a compose file* with a category and Read); *Edit* on a stack you made, *Remove stack* in its sheet. Paste: `custom.Read` turns each service into what `custom add` gives any app and says what it left out (privileged, capabilities, devices, host network, pid/ipc, security options, Docker's socket, other ports, host folders, settings naming a variable); a name that's taken gets the next (`paperless-db-2`), said. Found on the way (N80): `custom add` wrote passwords into the 0644 compose file; a password, key or token setting now goes to `.env` as `OWN_<APP>_<SETTING>`. Proven first: the new smokes and tests fail on main (no New stack card; both secrets in the compose file). Assumptions (the conservative choice): own apps added before keep their compose file as it is (no migration of settings already written; a password there stays until the app is added again); a stack's Remove is immediate (it removes a list, never an app or data); a pasted app's category is picked once for the paste (Cloud & Files first); Edit doesn't offer a paste.
- Dec 4: **Immich uploads over 10 MB** merged (#1060). Proven first against CrowdSec v1.8.2 offline (the hub and docs are blocked here; a local test rule in virtual-patching's place, requests as the bouncer sends them): an 11 MB body 403 with *request body exceeded maximum allowed size*, as on the owner's Mac. The hook names read from the binary; a config-level `body_size_exceeded_action:` is refused at load. Built: `config/crowdsec/appsec-big-uploads.yaml` (`homelab/big-uploads`, `on_load: SetBodySizeExceededAction("partial")`), listed after `crowdsecurity/virtual-patching` under `appsec_configs:`, mounted into `/etc/crowdsec/appsec-configs/`. With it: 11 MB 200, a rule match 403 at any size. `test/realdocker/proxy_test.go`: an 11 MB upload through the real proxy is never the ban page, no *body exceeded* alert. Trade-off (the owner's pick): past 10 MB the rest of a body isn't inspected.
- Dec 4: **Library's trash is not the drive filling** merged (#1061), Lane B's heads-up. `diskspace.Reclaimable` counts each external drive's `.tidy-trash` (`media.TidyTrashBytes`) as free in the runway's daily samples only; getting full and low read the drive as it is. `TestLibrarysTrashIsNotTheDriveFilling` fails on main's reading (*15 days at 9.0 GB a day* from a trash growing 9 GB a day) and keeps real growth. Lane B's `mediaRoom` now empties the trash sooner only for real growth.
- Dec 4: this session couldn't start the next one (the platform's limit on a chain of sessions); the owner starts the next Lane A session by hand with the kickoff prompt above.
