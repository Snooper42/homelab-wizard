# Lane B: Library: its tabs, its engines, Tdarr; then Finances

**Kickoff prompt** (for `create_session`, or for the owner to paste into a new session on the second account):

> You are Lane B of the homelab-wizard repository. Read `CLAUDE.md`, then `.claude/prompts/handoffs/how-to-work.md`, then `.claude/prompts/handoffs/lane-b.md`, and do the first task in its queue exactly as written: prove each cause before fixing it, ask the owner only by pop-up, finish to merged, hand off, and start the next.

## Heads-up from the other lane

- Dec 2, from Lane A: `CLAUDE.md` has a new rule, *Say little, as System Settings does* (the owner, Dec 2): few words on every screen, details on hover or a click away, warnings where the thing is shown rather than banners. Library's screens are held to it from your next task.

## Queue

### 1. Tdarr's dead Staged rows, and the videos Library waits on forever

**Owner notice to aim for:** *Tdarr's Staged list empties by itself, and every video whose shrinking was lost is shrunk again, with nothing to do on Tdarr's page.*

**Known (Dec 2):**
- About 180 rows in Tdarr's Staged list say *Copy failed*: their finished copies were deleted by Library's old leftover clearing (fixed in #1025), so accepting them found nothing. They stay in the list (`StagedJSONDB`) until something removes them.
- `collect` (`tools/media/video_engine.py`) hands a video to Tdarr again only when Tdarr has **no** record of it (`verdict is None`, then `REHAND_AFTER`, `HAND_TRIES`). For these, Tdarr's record likely says the transcode succeeded (check the verdict on a real one: `Tdarr.status`, `FileJSONDB` `TranscodeDecisionMaker`), so `output_for` finds no copy and the video counts as *still with Tdarr* forever: a log every 5 minutes, and Library never says so.
- `clear_tdarr_leftovers` (`tools/media/media_common.py`) now clears nothing while `StagedJSONDB` holds anything, so these dead rows would block it for good.
- The owner told on Dec 2 that Library would re-hand these by itself: that was wrong, and this task makes it true.

**Build:**
1. **Find how Tdarr's page removes or requeues a staged row,** on a real Tdarr (its page's calls, or `/app/Tdarr_Server`), and prove it on a real staged row before building on it.
2. **Collect re-hands a video whose transcode is done but whose copy never came** (after a wait, with the same tries and the same *said once* as a video Tdarr never took), and removes its dead Staged row.
3. **The leftover rule counts only live Staged rows:** a row whose copy is gone, or that says *Copy failed*, doesn't block clearing.

**Done means:** a test for each that fails on the old code (2: a *done* verdict with no copy is re-handed, not waited on; 3: a *Copy failed* row doesn't block clearing, a live one does); the removal proven on a real Tdarr; `docs/Tidy Up.md`; `CHANGELOG.md` below `<!-- Lane B: … -->`; the Mac check in this file (Tdarr's Staged list empty within a day, `./homelab media tv status` showing `queued` going down); merged green.

### 2. Library's media tabs

**The owner's ask (Dec 2):** "fix the individual media tabs": Music, Movies, TV, Books, Audiobooks. Library's log: `.claude/prompts/sections/library.md` (read its Vision and *Approved*).

**Known (Dec 2, merged in #1025):** Tdarr held finished videos in its Staging (`autoAcceptTranscodes` off by default; Library now turns it on); Library cleared staged videos' work folders (fixed: nothing cleared while `StagedJSONDB` holds anything); apps in Gluetun's network read as changed forever (fixed in `internal/docker`). The owner's check of those: `owner.md`, *Check The Library Fixes On Your Mac*.

**Approved for Movies and TV (`library.md`, *Approved*, *Tdarr without its page*):**

1. **Library accepts what Tdarr has staged, itself:** one at a time, a *Copy failed* retried later, never all at once (191 at once failed on the owner's drive; one at a time, retried, worked). Staged files: `StagedJSONDB` (`Tdarr.staged`). How Tdarr's page accepts one is **not known yet**: find it in the running Tdarr (its page's network calls, or `/app/Tdarr_Server`) and prove it on a real staged file before building on it.
2. **A shrinking card in plain words:** how many are left, the video Tdarr is on, roughly when it'll be done (the owner's Tdarr: 431 queued, one CPU worker at 5 fps, *next finishes in 3h 54m*).
3. **Gentle or fast** in place of Tdarr's worker numbers (`Tdarr.give_workers`; on battery the saver holds workers at nought, and that stays).

**A real Tdarr in the cloud container:** `sudo dockerd &`; `docker run -d --name tdtest -p 8265:8265 -e internalNode=true -e nodeName=homelab -e serverIP=0.0.0.0 -v <dir>/media:/media -v <dir>/temp:/temp docker.io/haveagitgat/tdarr:latest`; sign up at `/api/v2/public/auth/register`, sign in at `/api/v2/public/auth/login` (send the token as `x-access-token`). Library's own `tdarr_setup.setup(True)` runs against it with `music_organizer.CFG` set and `TDARR_USER`/`TDARR_PASSWORD` in the environment (done Dec 2). It can't download its community plugins there (no route to GitHub from inside Docker), so a real staged file needs a transcode that uses no community plugin.

**Then the other tabs:** audit each against the Vision as Home and Library were (screen by screen, light and dark, real states), log findings in `library.md`, fix them.

**Done means:**
- Each of the three: a test that fails without it; the accept step proven on a real Tdarr's staged file first.
- One at a time: a test that a second staged video waits while one copies, and that a *Copy failed* is retried later, not dropped.
- Every tab touched passes the UI Definition of Done (`CLAUDE.md`): `assertCleanLayout` light and dark at both sizes, pictures looked at.
- `docs/Tidy Up.md`, `CHANGELOG.md` (below `<!-- Lane B: … -->`), the Mac check in this file.
- Merged green; one pull request per approved item or per tab, never all at once.

## Mac checks

(Each merged task adds its check here: one-line commands, and what they should show.)

## Log

- Dec 2: the lane opened (the owner: two accounts, two lanes).
