# Beautify handoff (Nov 29): progress

**COMPLETE (Nov 30, 2026).** All five pull requests merged on green CI: #1000, #1002, #1003, #1004, #1005. Nothing here is `VERIFIED`: the owner's checks are at the top of `owner.md`, *What's Ready To See On Your Mac*. No loop, watcher or scheduled task is left running.

The owner's five-pull-request sequence: AdGuard DNS, the Finances audit, Subscriptions and Home, local logos, the look pass. One session, one pull request at a time; each is squash-merged on green before the next starts. After PR 5: `COMPLETE`, and no more pull requests from this handoff.

| PR | What | Status | Pull request | Head |
|---|---|---|---|---|
| 1 | AdGuard DNS: the address devices use is recorded and watched, AdGuard's DNS settings backed up and their changes said | MERGED | #1000 | 41a92f5 |
| 2 | Finances audit: the sidebar's long names, Transactions' filters, sentence case, every tab in light and dark | MERGED | #1002 | d397f8d |
| 3 | Subscriptions' math and layout; what #998 left of Home; the Add your own app freeze checked | MERGED | #1003 | fc5a873 |
| 4 | One local logo system: apps, subscriptions, banks and payees, no network calls | MERGED | #1004 | cadfbad |
| 5 | The look pass across every screen, light and dark, with the addendum, the locked spec, the four additions and Logo.dev | MERGED (squash-merged only on green) | #1005 | the squash commit |

## Notes

- Started from `origin/main` at `8755cf8` (#999). No open pull requests and no Finances work-in-progress branch on the remote: the two `master-handoff-hygiene-7on3sb-*` branches are Home's, already squash-merged.
- `CLAUDE.md` asks for `-timeout 30m` on the race tests (`cmd/homelab` takes over 10 minutes); that is used rather than 15m.

## PR 5 addendum (the owner, Nov 29): the shared job card, all four states

Built into PR 5, before or during its look pass. The card that runs Library's and the other jobs (`Adding lyrics`, `Checking Downloads`, `Checking nothing went missing`) in light and dark mode:

1. **Running:** about half today's height. The title, `334 of 13,933 · 2%` at the right and a slim `Stop` on one row, a full-width bar under it, and one muted, truncated line for the file in hand (`Now: 02 Divine (Meditation).m4a`). The technical log starts collapsed every run (never carried over from the last), its label switches between `Show technical log` and `Hide technical log`, and `$ homelab …` never shows by itself.
2. **Done:** one line, with an icon, the headline of what changed (`Lyrics updated — 2 songs upgraded to synced lyrics`) and a quiet `×` at the right in place of the boxy `Close`. Then one strip of figure chips in tabular-nums (`13,933 checked · 10,963 synced · 440 plain · 673 instrumental · 1,826 no online match`), not eight full-width rows, and no `LRCLIB` in the card's words. A soft amber or red panel appears only for a real problem, in plain words (no `a: b: c` chains), with real buttons: **`Retry 33`** for lookups that failed for now, **`Open Navidrome settings →`** to `Settings › Navidrome`. The line-by-line detail and `Copy log` live only in the collapsed technical log.
3. **Error:** the real cause, once (`There's no backup of your originals to compare with.`), never `music verify stopped with an error: the log says why`, and no `STEP 1 OF 1 · …` or the title repeated for a one-step job. The CLI's output stays in the technical log. **`music verify`:** it works only after `finalize` and before `delete-backup`. With no backup, Music's step 4 (`Every song checked`) is disabled or skipped; run anyway, it shows a calm notice without a `Try again` that is bound to fail.
4. **Stopped:** neutral, never an error: no red text, no red `×` rows, no amber rows. A pause icon and one line (`Paused adding lyrics · 334 of 13,933 checked — ready to pick up where you left off`), a real **`Resume`** beside the quiet `×`, the stop said once, and never *Run the same command again* in the desktop app.
5. **Verification:** light and dark Playwright pictures of all four states (Running, Done, Error, Stopped), with the whole app's look audit, before PR 5 merges.

## PR 5 spec, locked in (the owner, Nov 29, later): job cards and drag-and-drop staging

This replaces the addendum above where they differ. Build it into the real app; ignore image mockups.

1. **Each job on its own tab.** Every Library job carries a `mediaType` (`music`, `movies`, `tv`, `books`, `audiobooks`, `inbox`). Its full card shows only on that tab and on Library's Overview, never on an unrelated one (*Adding lyrics* never on TV). While a job runs and you're on another tab: at most one slim bar at the bottom (the job's name, its % or count, **Pause**, **Stop**, and a link to its tab). No finished, failed or stopped banner on an unrelated tab.
2. **One card design for every state:**
   - **Running:** one compact card. The title, then `count · %` at the right with **Pause** and **Stop**; a thin bar; one line for the file in hand and the time left. *Technical log* closed by default, its label switching between *Show technical log* and *Hide technical log*.
   - **Paused:** neutral, never red. A pause icon, `Paused <job> · <progress> — ready to resume`, **Resume** and a quiet `×`. Never *Run the same command again*.
   - **Done:** a status icon, one line of what came of it, a quiet `×`; one strip of figure pills in tabular-nums (no `LRCLIB`); a tinted box at the bottom only for a real problem, with its button inline (**Retry N**, **Open Navidrome settings →**). The raw output stays in the closed technical log.
   - **Needs a step first, or failed:** never a wrapper (*music verify stopped with an error: the log says why*), never `STEP 1 OF 1`. With no backup to compare with, Music's *Every song checked* step is disabled or skipped, and a run of it says so calmly in one line, without a *Try again* that is bound to fail.
3. **Drag and drop, then Organize (one main button at a time):**
   - Wails' own file drop (`--wails-drop-target: drop` and `runtime.OnFileDrop`) and a **Choose files…** button, so real paths and folders are staged, never uploaded through the page.
   - A compact staging card: each file's name and size, the library it goes to (a picker, with a one-click **Switch to <Type>** when dropped on another library's tab), `×` to take one off, and **Organize N files**.
   - **One main button:** while **Organize N files** shows on a page, **Tidy up now** is a secondary button.

## PR 5 additions (the owner, Nov 29, after the usage reset)

PR 1 is merged, so the AdGuard upstream fix goes into PR 5 with the rest, keeping to five pull requests.

1. **UI guardrails, built first in PR 5.**
   - `CLAUDE.md` gets `## UI Definition of Done (Mandatory for Any UI PR)`:
     - the shared geometry check on every touched screen, in light and dark, at 1280×800 and 1024×720;
     - a `count === 0` assertion in the old place whenever a button, banner or label moves or goes;
     - an adversarial look at light and dark pictures of each touched state (default, empty, loading, error, narrow), hunting clipped borders, a unit wrapped alone (`GB`), empty orphan grid columns, CLI or tool jargon, and labels not in sentence case;
     - a Requirement Receipt in every UI pull request: each item asked, the file changed, and the test that proves it.
   - `assertCleanLayout(page, opts)` in the preview runner fails with selectors and boxes (1 to 2px slack; opt-outs only where needed, such as a table meant to scroll) on:
     - a visible child overflowing its card or panel;
     - two visible controls overlapping;
     - a horizontal scrollbar, or a button label clipped without an intended ellipsis;
     - more than one primary button in view (unless that test opts out).
   - It runs in light and dark, at 1280×800 and 1024×720, on Home, Subscriptions, Library (Overview, the five library tabs, the job card's four states, drop-and-organize), Finances and Settings. Every failure it finds gets fixed.
2. **Pause updates out of This machine (seen on 0.49.2):** it still sits in the card, stretched and clipping its bottom edge. It moves to **More…** (or beside **Update apps**), so the card holds only the free space and the Storage and Memory bars. Proven by a `count === 0` check inside This machine, and `assertCleanLayout` on Home › Overview.
3. **One fixed navigation bar, and an app's page that tells the truth:**
   - `< >` and the breadcrumbs become one bar in the shell, at the same pixels on every route, the root tabs (Home, Library, Finances) included, replacing each page's own crumbs. It keeps full history, dimmed at either end, with ⌘[ and ⌘] (Alt+← and Alt+→ elsewhere), and crisp SVG chevrons centred in equal buttons, level with the trail.
   - A test walks Home → Security → Vaultwarden → Back → Back → Forward and checks that `<` and `>` keep the exact same x and y on every screen.
   - On Vaultwarden's page, *Address* said *At home, and on the internet through the Cloudflare Tunnel* while *Reach it away from home* was off (*Home only*). Both read one source of the real exposure, with a test of each state.
4. **AdGuard's upstream `unexpected EOF` drops (`dns10.quad9.net`):**
   - A fresh setup gets redundant DNS-over-TLS upstreams (`tls://1dot1dot1dot1.cloudflare-dns.com`, `tls://dns.quad9.net`), `parallel_requests`, and bootstrap `1.1.1.1` and `9.9.9.9`. Upstreams the household set themselves are kept.
   - `homelab doctor` warns when AdGuard has a single upstream, or keeps logging `unexpected EOF` from its upstreams. Deterministic Go tests cover both.

PR 5's description ends with a complete Requirement Receipt before it is merged. Then this file says `COMPLETE`, `owner.md` gets *What's Ready To See On Your Mac* at its top, every watcher is cancelled, and work stops on clean `main`.

## PR 5 addition: Logo.dev, opt-in (the owner, Nov 29, answering the logo question)

"I want everything in the app to be logo rich": as MoneyMatter does (its Logo.dev plug-in; its idea only, none of its AGPL code), an **opt-in** Logo.dev source. This replaces the earlier "never Logo.dev" for this one, opt-in use.
- **Off until set up:** `LOGO_DEV_TOKEN` (a Logo.dev publishable key, `pk_…`, in `.env` only, entered in Settings). The key is the switch: empty, nothing is ever asked of Logo.dev; removing it turns it off.
- **On:** **Get the real logo** and **Get them all** ask `img.logo.dev/<the company's website>` first, then the company's own site as now. Each logo is kept in the household's plan, on this computer, and shown wherever its brand is: Finances, Subscriptions, the palette. Only the company's website name goes out (with this computer's address), never an amount, an account or a payee's own words.
- **Get the real logo** stays.
