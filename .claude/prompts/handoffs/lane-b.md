# Lane B: Library: its tabs, its engines, Tdarr; then Finances

**Kickoff prompt** (for `create_session`, or for the owner to paste into a new session on the second account):

> You are Lane B of the homelab-wizard repository. Read `CLAUDE.md`, then `.claude/prompts/handoffs/how-to-work.md`, then `.claude/prompts/handoffs/lane-b.md`, and do the first task in its queue exactly as written: prove each cause before fixing it, ask the owner only by pop-up, finish to merged, hand off, and start the next.

## Heads-up from the other lane

- Dec 3, from Lane A: every command for the owner's Mac now starts `cd ~/Homelab && …` (the owner: *"always point the commands to my homelab folder"*; `how-to-work.md`).
- Dec 2, from Lane A: `CLAUDE.md` has a new rule, *Say little, as System Settings does* (the owner, Dec 2): few words on every screen, details on hover or a click away, warnings where the thing is shown rather than banners. Library's screens are held to it from your next task.

## Queue

### 0. Library's trash never fills a drive (the owner, Dec 3): merged, #1046

**The owner's ask:** (1) keep what Library replaces in `.tidy-trash` a week, not 30 days; (2) while a drive is getting full (the watchdog's getting-full or runway level), empty Library's trash there oldest day first until there's room, before and during shrinking; (3) the runway shouldn't count Library's trash as filling (Lane A's: `internal/diskspace`). Why: shrinking put 72 GB of originals in `.tidy-trash` in two days (Dec 2, 3) with 71 GB free left; they emptied it by hand.

**Found:** a day's folder was kept while any trash-log line pointed into it, and the log kept every line 30 days (`TrashKeep`), Tdarr's replaced originals included, which Undo never offers: shortening the keep alone wouldn't have emptied a shrinking day.

**Done in its PR:** `TrashKeepDays = 7` (Go) carried to the engines (`trash.keep_days`); only runs Undo can put back hold a day (`undoable_run`); `make_room` (getting full: free under `DISK_WARN_PERCENT`; filling: runway within 14 days, `mediaRoom`) after each thing put in `.tidy-trash`, at Shrink's start and each Collect; (3) handed to Lane A with `media.TidyTrashBytes`.

### 1. Podcasts in Audiobookshelf (the owner, Dec 3): merged, #1044

**The owner's ask:** "can you automate and fix my podcast setup within audio bookshelf? every time i configure these podcasts they always start to drift and will eventually stall to pull the new podcasts." What they see, all four: new episodes hours or days after Apple Podcasts has them; a podcast that stops until fixed by hand; episodes that never show; settings that change by themselves (auto-download, the schedule or the folder).

**Known (Dec 3, read from Audiobookshelf 2.38's own code, `PodcastManager.js` and `CronManager.js`, and proven on a running copy with a local test feed):**
- A check looks only for episodes dated after the newest held (`getLatestEpisodePublishedAt`, or `lastEpisodeCheck` when it holds none) and takes at most `maxNewEpisodesToDownload` (3 by default): of 5 out between checks, the newest 3 came and the other 2 never did. Back-dated, undated, and failed-then-overtaken episodes never came either; nor those out while the feed failed on a podcast holding none.
- 24 failed checks in a row (`MAX_FAILED_EPISODE_CHECKS`, counted in memory) set the podcast's `autoDownloadEpisodes` off and take it out of its schedule for good: the "stops until fixed by hand", and auto-download "changing by itself".
- Not the cause, tested: a podcast's folder missing at a library scan and back keeps every setting; config lives in `/config` (the database), so the nightly update doesn't touch it. The schedule or folder changing by itself was not reproduced: the owner's Mac check shows each podcast's settings.
- Audiobookshelf refuses feeds on private addresses (its SSRF filter); a test feed needs `SSRF_REQUEST_FILTER_WHITELIST` (test container only).
- API used (read from the running server): `/api/libraries`, `/api/libraries/:id/items?limit&page` (page from 0), `/api/items/:id?expanded=1` (`addedAt`, `media.episodes` with `guid`, `enclosure.url`), `POST /api/podcasts/feed {rssFeed}` (its own parser: `podcast.episodes`, `publishedAt` in ms), `GET /api/podcasts/:id/downloads`, `POST /api/podcasts/:id/download-episodes [episodes]` (asking for the missing ones by hand brought every one in), `PATCH /api/items/:id/media {autoDownloadEpisodes}` (also puts it back on its schedule).

**Built:** `tools/media/podcasts.py` (`homelab media podcasts status|tend`), tended every half hour from the agent's minute where `AUDIOBOOKSHELF_API_KEY` is set; the **Podcasts** card on Library › Audiobooks.

### 2. Finances: effortless to add to, deeper, polished (the owner, Dec 3: now, ahead of the Audiobooks pilot)

**The owner's words:** "I want it to feel less cumbersome adding new transactions. and i want the app to feel more and more deep with true and native feeling finance app features. Like from Monarch Money and MoneyMatter." Then: "Pretend you're a software developer tasked with building a sticky feeling finance app ... plug in features that are useful and clean up and polish the UI ... finance first. Build out each section. A proper accounts page." Those apps are the bar, not something to copy (no names, look or wording of theirs). Finances is already the current section (`lanes.md`), so its freeze is lifted. After Finances, the same pass over the rest of the app.

**Audited (Dec 3, every screen, light):** `sections/finances.md` F9 to F14. Finances already has depth (paycheck-by-paycheck planning, set-asides for yearly bills, money flow, goals, loans, investments through Ghostfolio, reminders by ntfy, a calendar feed, rules, receipts, imports); what it lacks is lightness and a few cornerstones.

**Order, decided by pop-up (Dec 3), one PR each:**
1. **Quick add** (F9): done in its PR.
2. **Accounts** (F10): an Accounts screen grouped as the sidebar (balance, updated when, said when too long ago, a trend line), opened from the sidebar; each account's page with a register and running balance, what's coming up from it, a card's due date and statement balance, Update balance; its crumb Accounts.
3. **Review** (F11): new and imported transactions wait as *To review* (Dashboard, Transactions); one click takes or fixes the category; *Always for this payee* makes a Rule (`RulesForm` exists).
4. **Tidy the structure** (F12): Investments and Goals their own screens; Net worth about net worth; each chart in one place; *Say little*.
5. **Budgets** (F13): rollover, *Everything else* for what no budget covers, a budget made from what was spent.
6. **Bank sync, researched only:** the owner said yes to looking into it (Dec 3), knowing it means an outside service reading the bank (SimpleFIN, Plaid and the like). Compare them (cost, which banks, what they see, self-hostable or not), write it up, and ask by pop-up before anything connects. Nothing leaves the house until the owner says so.
Along the way: F14's breakages.

### 3. Drop-and-fix, piloted on Audiobooks (the owner, Dec 3; after Finances)

**The owner's vision:** Library is the one place to run a large, messy library (15,000 items from many sources: inconsistent names, ugly tags, codec and release-group clutter). Drop files on a tab (an audiobook in *Part 1*, *Part 2*, *Part 3*; a book) and Library works out what they are, organizes, tags and fixes them, and says so in a plain sentence (*Tidying up* Dune *by Frank Herbert in Books*): the work in the background, never a black box. Pilot one tab, then roll the pattern across Library.

**Decided (Dec 3, by pop-up):** pilot on **Audiobooks**, Books next. A drop **shows the plan, then one confirm** (what each file will become, one button), not start-at-once. Unsure items go to Needs a look, never guessed.

**Shape agreed in talk (to prove before building):** one pipeline for drops and whole-library runs: identify (with a confidence), plan, apply, report; each stage emits an event per item (library, title, author, stage), and the page words it in one sentence, details a click away (*Say little*). Today's pieces it builds on: a drop already stages files with a guessed library and **Organize N files** (`homelab media inbox organize`), the job card, What I did today and Undo, Needs a look.

**First step, before any build:** a messy test collection (real-world naming: release groups, codec tags, *Part N*, *CD1*, *(2 of 3)*, bad tags, parts in different folders) and a measured audit of Audiobooks against it: what `audiobook_organizer.py` and the inbox group, name and tag right today, and what not. Then the plan-and-confirm drop, the per-item events, and the sentence. Open: whether loose parts dropped from different folders are grouped today (not yet checked).

### 4. Stress-test the automations, then the Library Mac test (the owner, Dec 3: later, after Finances and the pilot)

**The owner's words:** "queue the library tests for later as i'd like to also work to stress test if the automations across the suite actually work well." The Library Mac checks (*Mac checks* below) wait for this, and are run with it.

**What to prove (Library's, this lane):** the inbox filing downloads as they land; Tdarr's shrink, accept and collect; the podcasts tended; the trash kept a week and making room; the nightly scrubber. Run for real in the cloud container (a real Tdarr and Audiobookshelf, a messy downloads folder at volume, a drive near full, apps stopped and back), with the schedules run fast, over hours, counting what failed, stalled or was left behind. Each failure proved, fixed with a test, then a one-line `~/Homelab` run for the owner's Mac with what it should show.

**The suite's other automations** (the watchdog, backups, the nightly update, the disk warnings) are Lane A's: ask it, in its file, to stress them the same way.

### 5. Library's media tabs (done)

**The owner's ask (Dec 2):** "fix the individual media tabs": Music, Movies, TV, Books, Audiobooks. Library's log: `.claude/prompts/sections/library.md` (read its Vision and *Approved*).

**Known (Dec 2, merged in #1025):** Tdarr held finished videos in its Staging (`autoAcceptTranscodes` off by default; Library now turns it on); Library cleared staged videos' work folders (fixed: nothing cleared while `StagedJSONDB` holds a row whose copy is still there); apps in Gluetun's network read as changed forever (fixed in `internal/docker`). The owner's check of those: `owner.md`, *Check The Library Fixes On Your Mac*.

**Approved for Movies and TV (`library.md`, *Approved*, *Tdarr without its page*):**

1. **Done (Dec 3, see the log).** **Library accepts what Tdarr has staged, itself:** one at a time, a *Copy failed* retried later, never all at once (191 at once failed on the owner's drive; one at a time, retried, worked). Staged files: `StagedJSONDB` (`Tdarr.staged`). **How Tdarr's page acts on one is now known** (Dec 3, read from Tdarr 3.11's page and proven on real staged rows): `POST /api/v2/transcode-user-verdict` with `{"data": {"obj": <the whole StagedJSONDB row>, "verdict": V}}`, V one of `accept` (Accept, and Retry copy on a *Copy failed*), `reset` (Requeue), `skip`, `fail`, `retry`, `reviewed`. `Tdarr.requeue_staged` sends `reset`. A row's `status`: `processing`, `transcodeSuccess`, `copyFailed`, `transcodeError`, `transcodeCancelled`, `requireReview`, `conditionsMet`; its copy is `lastCompletedCacheFile.file` (`/temp/tdarr-workDir2-<job>/…`), found on the Mac with `mc.staged_copy_there`. While a video is staged its `FileJSONDB` record says `Queued`, whatever its row says. Tdarr's page offers Retry copy only when `lastCompletedCacheFile.file` is set. Accepting a row whose copy is gone turns it `copyFailed` within seconds. A *Copy failed* whose copy is still there is left alone by Collect today, for this item to retry.
2. **Done (Dec 3, see the log).** **A shrinking card in plain words:** how many are left, the video Tdarr is on, roughly when it'll be done.
3. **Done (Dec 3, see the log).** **Gentle or fast** in place of Tdarr's worker numbers: `TIDY_TDARR_PACE` (gentle one, fast two, fast by default), on the Shrinking card (`.tidypace`) and in Settings › Library; `mc.pace_tdarr` sets each node in Shrink, Collect (not on battery) and Set up Tdarr.

**A real Tdarr in the cloud container:** `sudo dockerd &`; `docker run -d --name tdtest -p 8265:8265 -e internalNode=true -e nodeName=homelab -e serverIP=0.0.0.0 -v <dir>/media:/media -v <dir>/temp:/temp docker.io/haveagitgat/tdarr:latest`; sign up at `/api/v2/public/auth/register`, sign in at `/api/v2/public/auth/login` (send the token as `x-access-token`). Library's own `tdarr_setup.setup(True)` runs against it with `music_organizer.CFG` set and `TDARR_USER`/`TDARR_PASSWORD` in the environment (done Dec 2). It can't download its community plugins there (no route to GitHub from inside Docker), so a real staged file needs a transcode that uses no community plugin. What worked (Dec 3): a local classic plugin in `/app/server/Tdarr/Plugins/Local/` that remuxes to mkv (`preset: ',-map 0 -c copy'`, `container: '.mkv'`, `processFile` when the file isn't mkv), a library like `tdarr_setup.library_doc` with it as `source: 'Local'`, and short test videos made with the container's `ffmpeg` (`-f lavfi -i testsrc=duration=8`). Its node also hangs on `pnpm add import-fresh@3.3.1` (no network): `npm install import-fresh@3.3.1` on the host, `docker cp` its four packages (`callsites`, `import-fresh`, `parent-module`, `resolve-from`) into `/app/Tdarr_Node/assets/app/plugins/node_modules/`, add it to that folder's `package.json` dependencies, and kill the stuck `pnpm`. With `autoAcceptTranscodes` off, each finished video then waits in Staging as `transcodeSuccess`. The media folder must be writable by Tdarr's user (uid 1000: `chmod -R 777` it), or every accepted copy fails (*Permission denied* in its log); a read-only `.tdarr-output` makes a real *Copy failed* whose copy stays. (Dec 3, item 3:) sign-up takes `{"username", "password"}` with no `data` wrapper, and the token goes as `Authorization: Bearer …`; a slow local plugin (`-c:v libx264 -preset veryslow -threads 1` on a 40 s 720p `testsrc`) keeps a worker on a film for about a minute, long enough to watch. **The preview smokes here:** the repository's Playwright wants `chromium-1255`; make a folder with `chromium-1255` and `chromium_headless_shell-1255` linked to `/opt/pw-browsers/*-1243` and set `PLAYWRIGHT_BROWSERS_PATH` to it (`SMOKE_ONLY=… SMOKE_SHOTS=… node app/preview/shoot.mjs --smoke`).

**Done (Dec 3): the other tabs.** Music (#1040), Books (#1041) and Audiobooks with Overview (L14, L15) audited against *Say little* and fixed; `library.md` L11 to L15. A row's how is its `Todo.hint`, shown as ⓘ beside the name (`.helptip.tidyhint`, the "i" drawn by CSS so a row's name stays its title).

**The queue is empty:** Library waits on the owner's Mac test (`owner.md`, *Waiting on you*), then Finances becomes the section (`CLAUDE.md`, *Section focus*; Finances is frozen until then). A new Lane B session starts only when the owner says so.

**Done means:**
- Each of the three: a test that fails without it; the accept step proven on a real Tdarr's staged file first.
- One at a time: a test that a second staged video waits while one copies, and that a *Copy failed* is retried later, not dropped.
- Every tab touched passes the UI Definition of Done (`CLAUDE.md`): `assertCleanLayout` light and dark at both sizes, pictures looked at.
- `docs/Tidy Up.md`, `CHANGELOG.md` (below `<!-- Lane B: … -->`), the Mac check in this file.
- Merged green; one pull request per approved item or per tab, never all at once.

## Mac checks

(Each merged task adds its check here: one-line commands, and what they should show.)

**Library's trash never fills a drive (Dec 3):** once the app has the update (read-only):
- `cd ~/Homelab && echo "== Trash settings" && python3 -c "import json; print(json.load(open('data/homelab_media.json'))['trash'])"`: `keep_days` 7, `room_percent` your getting-full percent (15 unless set), `filling` True only while the runway says full within two weeks (written before each Library job).
- `cd ~/Homelab && echo "== Trash days" && ls /Volumes/Media/.tidy-trash && du -sh /Volumes/Media/.tidy-trash`: no day older than a week after the next night's sweep (your drive's name in place of Media).
- `cd ~/Homelab && echo "== Room" && df -h /Volumes/Media`: while the drive is under your getting-full percent free, the trash there is empty or nearly.
- `cd ~/Homelab && echo "== Made room" && grep -h "to make room" scripts/logs/media/movies-collect-*.jsonl scripts/logs/media/tv-collect-*.jsonl | tail -3`: a line each time Library emptied days of its trash to make room (none while there's room).

**Podcasts (Dec 3):** which of Audiobookshelf's own causes is yours, before the update (read-only, from the homelab folder):
- `echo "== Turned off"; docker logs homelab_media-audiobookshelf-1 2>&1 | grep -E "disabling auto download|failed attempts" | tail -5`: a line *disabling auto download* names a podcast Audiobookshelf stopped after a day of its feed failing (the log starts at the last restart).
- `echo "== Per check"; docker logs homelab_media-audiobookshelf-1 2>&1 | grep -E "Found [0-9]+ new episodes" | tail -10`: *Found 3 new episodes* for a podcast with more out means the rest were skipped.
- `echo "== Failed downloads"; docker logs homelab_media-audiobookshelf-1 2>&1 | grep -c "Podcast Episode download failed"`: above 0, those episodes were never tried again.
- `echo "== Settings"; sqlite3 -readonly -header -column data/appdata/audiobookshelf/config/absdatabase.sqlite "select title, autoDownloadEpisodes as auto, autoDownloadSchedule as schedule, maxNewEpisodesToDownload as per_check, lastEpisodeCheck as last_check from podcasts order by title"`: each podcast as Audiobookshelf has it now; *auto* 0 is one it stopped, *last_check* hours old is one whose schedule isn't running.

Once the app has the update: Library › **Audiobooks** has a **Podcasts** card: *All keeping up*, or each that can't in a few words; within the hour **Recently done** says *Podcast episodes caught up* if any were missing. `echo "== Podcasts"; ./homelab media podcasts status`: what it would still ask for (nothing, once caught up).

**Library says little (Dec 3):** once the app has the update, nothing to run; look:
- Library › **Music**: each row under *Can be tidier* is a name and a button, with a small ⓘ beside the name; hover it for how that works. **Lyrics** says *Checked … ago*; its ⓘ has the counts.
- Library › **Books**: if genres aren't counted, *Genres* says *Not counted yet* with an ⓘ; there's no *Recently done* card until something was done to the books.
- With a library's folder moved (or its drive unplugged): its tab says *Audiobooks: folder not found* (or *drive not plugged in*), the folder under it, and **Choose another…**; its tile on Overview says the same two or three words.

**Gentle or fast (Dec 3):** once the app has the update, with films or episodes with Tdarr and the Mac plugged in:
- Library › **TV**: the **Shrinking** card has **Fast** chosen, and two episodes are on.
- Click **Gentle**, then `echo "== Collect"; ./homelab media tv collect`: *Tdarr's node homelab shrinks one video at a time now (gentle)*; both episodes on finish (not stopped), then one at a time. Run it again: nothing about the node.
- Click **Fast**, then `echo "== Pace"; grep TIDY_TDARR_PACE .env` (in the homelab folder): `TIDY_TDARR_PACE=fast`; the next collect says *shrinks two videos at a time now (fast)*.

**Videos whose shrunk copy was lost (Dec 3):** once the app has the update, over the next day:
- `echo "== TV"; ./homelab media tv status` then `echo "== Movies"; ./homelab media movies status`: **queued** goes down from one day to the next.
- Tdarr's page › **Staged Files**: the *Copy failed* rows are gone within a day (each goes back to Tdarr's queue; Tdarr shrinks it again, one at a time).
- `echo "== Collect"; ./homelab media tv collect`: says *Shrinking N again: Tdarr lost its copy* once, then *Replaced …* as each comes back.

**The Shrinking card (Dec 3):** once the app has the update, with films or episodes with Tdarr and Tdarr running:
- Library › **Movies** (or **TV**): a **Shrinking** card says *N left*, the film Tdarr's own page shows as working with how far, and *All done in about …*; hover that for how long each takes.
- `echo "== Movies"; python3 -c "import json,os; print(json.load(open(os.path.expanduser('~/.homelab-media/movies.json'))).get('shrinking'))"`: the same, as Library keeps it (`left`, `on`, `done_at`); run it again a few minutes later and `at` has moved on.

**Tdarr's staged videos taken one at a time (Dec 3):** once the app has the update, with Tdarr running:
- Tdarr's page › **Staged Files**: the list gets shorter by one every few minutes, never all at once, and none waits as *Copy failed* for long.
- `echo "== Movies"; ./homelab media movies collect`: says *Replaced …* as each one lands; run it twice a few minutes apart and the second says fewer *still with Tdarr*.

## Log

- Dec 2: the lane opened (the owner: two accounts, two lanes).
- Dec 3: Tdarr's dead Staged rows. Proven on a real Tdarr 3.11 in the cloud container: a *Copy failed* row's file record says `Queued` (not *Transcode success*, as guessed), so Collect counted it *still with Tdarr* forever; Tdarr's page acts on a row through `/api/v2/transcode-user-verdict`, and its Requeue (`reset`) takes the row out of Staging and shrinks the video again (with the original gone, Tdarr records an error and the row goes too). Collect now requeues a *Copy failed* whose copy is gone (the same wait, three tries and once-said warning as a video Tdarr never took; a download in the staging folder is filed as it is after three); the leftover clearing ignores rows whose copy is gone. Proven end to end with Library's own `collect` against the real Tdarr: the old code said *1 still with Tdarr* and the row stayed; the new one emptied Staging, Tdarr shrank it again, and the next collect replaced the original. Assumption (the safer side): a *Copy failed* whose copy is still in the cache is not requeued and still holds the clearing, so its copy isn't thrown away; task 1's accept step retries it.
- Dec 3: Library accepts what Tdarr staged (task 1, item 1). Proven on a real Tdarr 3.11 first: an accepted row goes `accepted`/`awaitingCopy`, then `accepted`/`copying`, then leaves Staging with the video's record at *Transcode success* (or turns `copyFailed`, `handling: "false"`); `accept` on a *Copy failed* whose copy is still there puts it in place (Tdarr's Retry copy); turning on `autoAcceptTranscodes` leaves the rows staged before untouched, so the owner's pile never moved by itself. A row names its library in `originalLibraryFile.DB`. Collect now accepts one of its own library's rows per run (`VideoEngine.accept_staged`), none while any row is `accepted` (up to two hours, then a stuck one holds no longer), the least tried first; a *Copy failed* with its copy there is tried again 20 minutes after the last try, for good, said once after three. Old code against the real Tdarr: *4 still with Tdarr* and nothing moved; new: one accepted each run, each replaced, the real *Copy failed* retried and put in place, Staging empty. For item 2: the copying row's `handling` (`awaitingCopy`, `copying`) and `state["accepting"]` / `state["copying"]` in the movies and tv state files say what is being put in place.
- Dec 3: the Shrinking card (task 1, item 2), #1035. Read from a real Tdarr 3.11 mid-transcode first: each node worker in `/api/v2/get-nodes` carries `file`, `percentage`, `ETA` (`"0:01:48"`, `"Calc..."` at first) and `startTime`. Collect now keeps `shrinking` in the movies and tv records (`VideoEngine.shrinking`: left, the ones on with percent and when each ends, the pace each takes from the last 20 measured once 5% in, and when all are done); the app reads it (`engineShrinking`, none when older than half an hour) and Movies and TV show a **Shrinking** card (*4 left*, *All done in about 3 hours*, the film on with *40% · 30 min left*, *Apply smaller files*); the *Making N smaller* row left the tab's *Can be tidier* (Overview keeps it, saying the one on and when). Old code against the real Tdarr recorded nothing; new: three test films, the first look said all done by 04:17:17, and the last finished between 04:16:40 and 04:17:11.
- Dec 3: Gentle or fast (task 1, item 3), #1038. Proven on a real Tdarr 3.11 first: with two films shrinking, lowering the limit to one let both finish (both staged *transcodeSuccess*), then it took one at a time; nothing is stopped. Old Collect with fast chosen left the node at one; new raises it to two, gentle brings it back to one, a node at the pace is left alone. `TIDY_TDARR_PACE` (gentle unless fast; `media.TdarrPace`, `mc.tdarr_pace`), `Tdarr.pace_workers` (raises the chosen kind, lowers the other first), the card's **Gentle** / **Fast** (`TidySetPace`), the old *raise it on Tdarr's page* gone. The owner (Dec 3, through the Shrinking card's session, by pop-up): "make it faster, give tdarr more workers", two; so fast is two and the default, and it is enforced: a number set on Tdarr's own page goes back to the pace at the next Collect. Their baseline then (v0.50.10, the Shrinking card's Mac check, matched): one CPU worker, about 1h40m per TV episode, 544 TV episodes left (about 40 days), 3 films waiting; *all done* swung 954 to 1238 hours across three looks while the pace rested on one episode; Movies' pace *not known yet* while the one worker was on TV (a library's pace is measured only from its own videos). Two workers should be about 1.5× (one HEVC transcode already uses several cores), each about 1 to 2 GB more. Assumptions: the choice takes effect at the next Collect (every few minutes while anything is with Tdarr), not at once. The phone can't change it (not added to `phoneEveryday`, Lane A's list).
- Dec 3: Library's other tabs (task 1, the rest), #1040, #1041 and the Audiobooks PR. Audited Music, Books and Audiobooks (and Overview's rows they share) against *Say little*, light and dark at both sizes: rows' how-it-works sentences moved behind ⓘ (`Todo.hint`), Lyrics says when it was checked, genres not counted say *Not counted yet*, *Recently done* only with something in it, a library that's away says *folder not found* / *drive not plugged in* with the folder; and Overview's empty *What I did today* touched *Needs your OK* (0 px; now the boards' gap). Each has a smoke that failed on the old code. Left: none in Library's tabs; the owner's Mac test, then Finances. Learned: a worktree with a symlinked `node_modules` builds a `web/dist/app.js` whose comments name the other folder, and CI's `frontend-check` fails it; run `npm ci` in each worktree.
- Dec 3: Podcasts (the owner's new task 1). Proven on a running Audiobookshelf 2.38 with a local test feed (see the task's *Known*), every cause in Audiobookshelf's own check; none in the nightly update or a drive away (no heads-up for Lane A). Library now asks Audiobookshelf for each missing episode and puts back auto-download a failing feed turned off; the Podcasts card says one that can't keep up. Against the real server: one `tend` brought in every episode the experiments had lost. Assumptions: an episode is caught up only if out since the podcast was added and since Library's first look, or in the two weeks before it (one removed before then isn't brought back); one Library ever saw held is never asked again (removed by someone, or by Keep the newest).
- Dec 3: Library's trash never fills a drive (the owner, ahead of podcasts). Kept a week; a shrunk film's original (Undo never offers it) no longer holds a day back; while the media drive is getting full or its runway says full within two weeks, Library empties its `.tidy-trash` oldest day first (Undo's days last, today's last of all) until it's five points above getting full, after each thing it adds and at Shrink and each Collect. A test for each, failing on the old code. The runway part is Lane A's (`lane-a.md`, *Heads-up*), with `media.TidyTrashBytes` ready. Assumption: when there's still no room, even days Undo reaches and today's go (the trash must never fill the drive).
