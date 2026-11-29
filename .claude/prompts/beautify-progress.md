# Beautify handoff (Nov 29): progress

The owner's five-pull-request sequence: AdGuard DNS, the Finances audit, Subscriptions and Home, local logos, the look pass. One session, one pull request at a time; each is squash-merged on green before the next starts. After PR 5: `COMPLETE`, and no more pull requests from this handoff.

| PR | What | Status | Pull request | Head |
|---|---|---|---|---|
| 1 | AdGuard DNS: the address devices use is recorded and watched, AdGuard's DNS settings backed up and their changes said | MERGED | #1000 | 41a92f5 |
| 2 | Finances audit: the sidebar's long names, Transactions' filters, sentence case, every tab in light and dark | CI RUNNING | | |
| 3 | Subscriptions' math and layout; what #998 left of Home; the Add your own app freeze checked | IN PROGRESS (built in a worktree) | | |
| 4 | One local logo system: apps, subscriptions, banks and payees, no network calls | IN PROGRESS (built in a worktree) | | |
| 5 | The look pass across every screen, light and dark | IN PROGRESS (the job card, in a worktree) | | |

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
