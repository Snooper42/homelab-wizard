# Lane B: Library: its tabs, its engines, Tdarr; then Finances

**Kickoff prompt** (for `create_session`, or for the owner to paste into a new session on the second account):

> You are Lane B of the homelab-wizard repository. Read `CLAUDE.md`, then `.claude/prompts/handoffs/how-to-work.md`, then `.claude/prompts/handoffs/lane-b.md`, and do the first task in its queue exactly as written: prove each cause before fixing it, ask the owner only by pop-up, finish to merged, hand off, and start the next.

## Heads-up from the other lane

- Dec 2, from Lane A: `CLAUDE.md` has a new rule, *Say little, as System Settings does* (the owner, Dec 2): few words on every screen, details on hover or a click away, warnings where the thing is shown rather than banners. Library's screens are held to it from your next task.

## Queue

### 1. Library's media tabs

**The owner's ask (Dec 2):** "fix the individual media tabs": Music, Movies, TV, Books, Audiobooks. Library's log: `.claude/prompts/sections/library.md` (read its Vision and *Approved*).

**Known (Dec 2, merged in #1025):** Tdarr held finished videos in its Staging (`autoAcceptTranscodes` off by default; Library now turns it on); Library cleared staged videos' work folders (fixed: nothing cleared while `StagedJSONDB` holds a row whose copy is still there); apps in Gluetun's network read as changed forever (fixed in `internal/docker`). The owner's check of those: `owner.md`, *Check The Library Fixes On Your Mac*.

**Approved for Movies and TV (`library.md`, *Approved*, *Tdarr without its page*):**

1. **Done (Dec 3, see the log).** **Library accepts what Tdarr has staged, itself:** one at a time, a *Copy failed* retried later, never all at once (191 at once failed on the owner's drive; one at a time, retried, worked). Staged files: `StagedJSONDB` (`Tdarr.staged`). **How Tdarr's page acts on one is now known** (Dec 3, read from Tdarr 3.11's page and proven on real staged rows): `POST /api/v2/transcode-user-verdict` with `{"data": {"obj": <the whole StagedJSONDB row>, "verdict": V}}`, V one of `accept` (Accept, and Retry copy on a *Copy failed*), `reset` (Requeue), `skip`, `fail`, `retry`, `reviewed`. `Tdarr.requeue_staged` sends `reset`. A row's `status`: `processing`, `transcodeSuccess`, `copyFailed`, `transcodeError`, `transcodeCancelled`, `requireReview`, `conditionsMet`; its copy is `lastCompletedCacheFile.file` (`/temp/tdarr-workDir2-<job>/…`), found on the Mac with `mc.staged_copy_there`. While a video is staged its `FileJSONDB` record says `Queued`, whatever its row says. Tdarr's page offers Retry copy only when `lastCompletedCacheFile.file` is set. Accepting a row whose copy is gone turns it `copyFailed` within seconds. A *Copy failed* whose copy is still there is left alone by Collect today, for this item to retry.
2. **Done (Dec 3, see the log).** **A shrinking card in plain words:** how many are left, the video Tdarr is on, roughly when it'll be done.
3. **Done (Dec 3, see the log).** **Gentle or fast** in place of Tdarr's worker numbers: `TIDY_TDARR_PACE` (gentle one, fast two), on the Shrinking card (`.tidypace`) and in Settings › Library; `mc.pace_tdarr` sets each node in Shrink, Collect (not on battery) and Set up Tdarr.

**A real Tdarr in the cloud container:** `sudo dockerd &`; `docker run -d --name tdtest -p 8265:8265 -e internalNode=true -e nodeName=homelab -e serverIP=0.0.0.0 -v <dir>/media:/media -v <dir>/temp:/temp docker.io/haveagitgat/tdarr:latest`; sign up at `/api/v2/public/auth/register`, sign in at `/api/v2/public/auth/login` (send the token as `x-access-token`). Library's own `tdarr_setup.setup(True)` runs against it with `music_organizer.CFG` set and `TDARR_USER`/`TDARR_PASSWORD` in the environment (done Dec 2). It can't download its community plugins there (no route to GitHub from inside Docker), so a real staged file needs a transcode that uses no community plugin. What worked (Dec 3): a local classic plugin in `/app/server/Tdarr/Plugins/Local/` that remuxes to mkv (`preset: ',-map 0 -c copy'`, `container: '.mkv'`, `processFile` when the file isn't mkv), a library like `tdarr_setup.library_doc` with it as `source: 'Local'`, and short test videos made with the container's `ffmpeg` (`-f lavfi -i testsrc=duration=8`). Its node also hangs on `pnpm add import-fresh@3.3.1` (no network): `npm install import-fresh@3.3.1` on the host, `docker cp` its four packages (`callsites`, `import-fresh`, `parent-module`, `resolve-from`) into `/app/Tdarr_Node/assets/app/plugins/node_modules/`, add it to that folder's `package.json` dependencies, and kill the stuck `pnpm`. With `autoAcceptTranscodes` off, each finished video then waits in Staging as `transcodeSuccess`. The media folder must be writable by Tdarr's user (uid 1000: `chmod -R 777` it), or every accepted copy fails (*Permission denied* in its log); a read-only `.tdarr-output` makes a real *Copy failed* whose copy stays. (Dec 3, item 3:) sign-up takes `{"username", "password"}` with no `data` wrapper, and the token goes as `Authorization: Bearer …`; a slow local plugin (`-c:v libx264 -preset veryslow -threads 1` on a 40 s 720p `testsrc`) keeps a worker on a film for about a minute, long enough to watch. **The preview smokes here:** the repository's Playwright wants `chromium-1255`; make a folder with `chromium-1255` and `chromium_headless_shell-1255` linked to `/opt/pw-browsers/*-1243` and set `PLAYWRIGHT_BROWSERS_PATH` to it (`SMOKE_ONLY=… SMOKE_SHOTS=… node app/preview/shoot.mjs --smoke`).

**Next: the other tabs.** Audit each against the Vision as Home and Library were (screen by screen, light and dark, real states), log findings in `library.md`, fix them.

**Done means:**
- Each of the three: a test that fails without it; the accept step proven on a real Tdarr's staged file first.
- One at a time: a test that a second staged video waits while one copies, and that a *Copy failed* is retried later, not dropped.
- Every tab touched passes the UI Definition of Done (`CLAUDE.md`): `assertCleanLayout` light and dark at both sizes, pictures looked at.
- `docs/Tidy Up.md`, `CHANGELOG.md` (below `<!-- Lane B: … -->`), the Mac check in this file.
- Merged green; one pull request per approved item or per tab, never all at once.

## Mac checks

(Each merged task adds its check here: one-line commands, and what they should show.)

**Gentle or fast (Dec 3):** once the app has the update, with films or episodes with Tdarr and the Mac plugged in:
- Library › **Movies**: the **Shrinking** card has **Gentle** chosen; click **Fast**. Within about five minutes the card shows two films on, and *All done in* comes sooner.
- `echo "== Pace"; grep TIDY_TDARR_PACE .env` (in the homelab folder): says `TIDY_TDARR_PACE=fast`.
- `echo "== Collect"; ./homelab media movies collect`: once, *Tdarr's node homelab shrinks two videos at a time now (fast)*; run it again and it says nothing about the node.
- Click **Gentle**: the film being shrunk finishes (not stopped), then one at a time.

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
- Dec 3: Gentle or fast (task 1, item 3), #PR. Proven on a real Tdarr 3.11 first: with two films shrinking, lowering the limit to one let both finish (both staged *transcodeSuccess*), then it took one at a time; nothing is stopped. Old Collect with fast chosen left the node at one; new raises it to two, gentle brings it back to one, a node at the pace is left alone. `TIDY_TDARR_PACE` (gentle unless fast; `media.TdarrPace`, `mc.tdarr_pace`), `Tdarr.pace_workers` (raises the chosen kind, lowers the other first), the card's **Gentle** / **Fast** (`TidySetPace`), the old *raise it on Tdarr's page* gone. Assumptions (the safer side): fast is two, not more (a 16GB Mac's memory, the owner, Nov 9); gentle is the default and is enforced, so a number set on Tdarr's own page goes back to one at the next Collect; the choice takes effect at the next Collect (every few minutes while anything is with Tdarr), not at once. The phone can't change it (not added to `phoneEveryday`, Lane A's list).
