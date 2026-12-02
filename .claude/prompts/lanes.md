# Lanes: who does what, and how every loop works

**Since Dec 2, 2026: two lanes,** each with its own queue in `.claude/prompts/handoffs/` (`lane-a.md`: the system side; `lane-b.md`: Library, then Finances). This file is the record before then.

**Current section: Finances** (since Nov 29, the owner's beautify handoff; Home and Library done, their Mac checks still owed in `owner.md`). Read `CLAUDE.md` first (*Section focus*). This section overrides everything below it and every loop file's backlog.

## One lane: Section focus

One session works on one section of the app at a time, with `.claude/prompts/sections/<section>.md` as its log: Vision, Findings, Feature ideas, Look suggestions, Approved, Rejected, Done. Every other loop file is history and says **Paused: yes**.

**Scope freeze** (`CLAUDE.md`): the Swift iOS app, Ollama log explanations, and new catalog apps. Finances is the current section, so its freeze is lifted.

**Owner decisions locked in on Nov 27, 2026** (never re-ask):
- A phone or web page can never wipe the homelab, app data, or backups. Destructive wipes need the host and an explicit CLI confirmation.
- No 30-day CPU and memory samples for Analytics. Health answers "is something broken?" and gives disk-full runway warnings in plain English.
- "Move the apps' data…" is deferred: no live volume migration.

## Every session, step by step

1. **One at a time.** `list_sessions` (`mine: true`): if another session is `working` on this repository, stop and tell the owner. Never create a scheduled task that starts sessions.
2. **Catch up.** `git fetch origin main`. Read `CLAUDE.md`, then `owner.md` (an answer, or a line under **Doesn't work or bugs me**, comes first), then the current section's log.
3. **Your open pull request first.** At most one. Green: merge it. Red: fix it first.
4. **Review the section,** one screen at a time, in the order its log gives. Render it with the preview (`app/preview`: `make screenshots`, `SMOKE_ONLY=… node app/preview/shoot.mjs --smoke light`): every state (empty, loading, error, long text, a narrow window, light and dark), every flow on it. Log what you find before you fix anything, checking the log for repeats.
5. **Build one item,** in this order: bugs, UX problems, what the owner Approved, features marked *build*, then polish. A feature is *build* when it uses data and actions the app already has and fits a pull request the owner can review in one sitting. It is *propose* (wait for the owner) when it needs new stored data, a new background job, a new host or port, secrets, pairing, a phone permission, a destructive action, or touches a locked-in decision, or is large. Look suggestions are always *propose*.
6. **Every merge to main that touches `app/`, `web/`, `cmd/`, `internal/`, `go.mod` or `go.sum` publishes a release** (`release.yml`): say so in the pull request.
7. **When the section is done** (no bugs or UX items left, every *build* feature worth doing shipped), write the owner's Mac check in `owner.md` (*Run This On Your Mac Tonight*) and wait for their output before the next section.

## Rules that never bend

`CLAUDE.md`'s rules come first; these add to them. The rules about other lanes apply only if the owner runs more than one.

1. **Your branches only.** Never push to, merge, close or rebase another lane's branch or pull request. Lane Q may comment on another lane's pull request to review it (rule 6), and only that.
2. **A file belongs to whoever has an open pull request on it.** Before you branch and before each push, list the other open pull requests' files (`list_pull_requests`, then `pull_request_read` with its files). If yours would touch one, take your next item. Rule 3's files are the only exception.
3. **Shared files,** which two open pull requests may both change, each adding its own lines, both kept on a conflict:
   - `CHANGELOG.md`: one line per pull request, directly below the *Everything else (the other lanes)* marker in its `[Unreleased]` section (New, Improved or Fixed); an `apple-client/` change below *The iPhone and iPad app (lane 4)*. Never move or delete a marker.
   - `web/dist/app.js`: never merged by hand. After merging main in, `make frontend` and commit what it builds.
   - `coverage-floors.txt`, `docs/Testing.md`, `app/preview/shoot.mjs`, `app/preview/mock.js`: add only.
   - A line under **From the other lanes** in another lane's loop file, and a question in `owner.md`.
4. **Asking the owner, without stopping.** Only for a choice that's genuinely theirs: money or data leaving the house, a security choice, deleting anything, spending money, or a screen that departs from its picture in `docs/Redesign.md`. Write the question in `owner.md` under **Waiting on you** (the question, two to four options, the one you recommend, and what you're doing meanwhile), in your open pull request. Send it with `PushNotification` if you have it, in one or two lines. Then carry on with your next item. Read the answer in `owner.md` when it's there; never ask the same thing twice.
5. **Merging.** Squash-merge with `expectedHeadSha` pinned to the head CI passed on, when every check on that head is green and every commit main gained since then touches none of its files (a newer `CHANGELOG.md` line doesn't count if main merges in cleanly). Otherwise merge main in and let CI run again. **No daily cap.** Several green at once: Q's first, then M's, then R's. Never merge on red; never skip, weaken or delete a test or a check to get green; change an expected value only after proving the new one is right. A check that fails for a reason outside your change (a flaky Windows test): run that job once more, and if it fails again, say so in `owner.md` and in `quality-loop.md`'s **From the other lanes**.
6. **Q reviews the risky ones first.** A pull request that adds a host the homelab calls, stores a new secret, opens a port or a listener, changes what a phone may call (`cmd/homelab/serve.go`'s `phoneMethods`), touches pairing, sign-in or the private Finances' seal, or sends anything off the machine says so in the first line of its description: **Needs Q's review: yes**, and why. It doesn't merge until lane Q has commented **Q review: OK** on its current head. **When no account runs lane Q,** go through `quality-loop.md`'s *A review, step by step* yourself. Write what you found in the description, ask the owner in `owner.md` (rule 4), and merge only on their yes. Meanwhile its lane works on something else (step 7).
7. **The checks, for what you changed:** Go: `make check` and `make coverage` (keep `coverage-floors.txt`), and `cd app && go test ./...` when the app's bindings change. Frontend: `make frontend` (commit `web/dist`), `make frontend-check`, `make app-smoke`. Docs: `go run ./cmd/homelab --root . validate`. The iPhone app: its own CI on the pull request. While you work, run only the narrow tests; run the full set once before you push.
8. **A pull request.** One item. Its title is a plain sentence about what the household gets (see `git log`). Its description: what changed and why; **Try this tonight**, three to five clicks the owner can do on their own machine with what each should show; before and after pictures for a screen; the checks you ran; **Next**. In the same pull request: tick the item in your loop file, a line in `CHANGELOG.md` (rule 3), and the docs the change touches. End the description with the attribution lines the session gives you.
9. **Secrets stay secret.** Keys, tokens and passwords go in `.env` (0600, ADR-0011) and nowhere else: never in a log, a link, an alert, a page, a pull request, a test fixture or a loop file. A new one goes in `.env.example` with a comment saying where it comes from, and in the redaction phones, alerts and reports get.
10. **Old files keep loading.** A new field in `data/finance.json` or any record is optional, with a safe default and a test loading a file without it. Never rename or drop a field.
11. **MoneyMatter is AGPL-3.0; this repository is MIT.** Take its ideas and behaviour only. Never copy its code, words or images.
12. **Words.** The house style: short, plain English about what the household gets, no code names on a screen (`app/preview/words.mjs` checks some). Sentence case on both systems. Times for the owner in ET, never UTC. No model name in a commit, a pull request or a file.
13. **Never without the owner's yes** (rule 4): weaken a security choice, delete a branch or data, move files on the media drive, loosen CI, spend money, publish anything to the internet, or turn on by default anything that sends data off the machine.
14. **Spend usage on the work.** Read only the code you'll change and the sections you're pointed at; search with `rg` rather than reading whole files; keep command output short (`| tail`); don't redraw every picture until the item is done.

### Every session, step by step (history)

1. **Your lane, and your name.** Find your account's row in *Which account runs what* for the time now, and read that lane's loop file. `get_session` for your ID, then `set_session_title` to `Account <X>: <lane>` (for example `Account A: Redesign`). Outside every row of your account, end, saying so.
2. **One at a time.** `list_sessions` (`mine: true`): if another session of your account is `working` and was updated in the last 30 minutes, end now; it's still going. A session woken later by a pull request's event does this check first too, and ends without acting if a newer session of its account exists.
3. **Paused?** If your loop file says **Paused: yes**, end, saying so.
4. **The repository.** If it isn't in this session, `add_repo` (`Snooper42`, `homelab-wizard`, access `push`), clone it, and `register_repo_root`.
5. **Keep yourself running.** Withdrawn (the owner, Nov 28): no session creates scheduled tasks that start sessions.
6. **Catch up.** `git fetch origin main`. Read `owner.md`: an answer to one of your questions, or a line under **Doesn't work or bugs me** in your area, comes before your list.
7. **Your open pull request first.** You have at most one, and two only while one waits for Q's review (rule 6) and the second touches none of its files. Green: merge it (rule 5). Red: fix it before anything else. CI still running: `subscribe_pr_activity` and end your turn; its result wakes you.
8. **The next item.** The first unticked item in your loop file whose files no other lane's open pull request touches (rule 2). Too big for one pull request: split it, and write the split into the loop file.
9. **Build it.** Read the code you'll change (only that). A failing test first, then the change. Run the checks for what you changed (rule 7). For a screen, pictures in light and dark at 1280px and the phone's width.
10. **Open the pull request** (rule 8), then go straight on: step 7 again. Keep going until your usage runs out. Never stop to ask; rule 4 says how to ask without stopping.

Where you stopped needs no separate note: it's your open pull request (its branch and its description's **Next**), or, with none open, the loop file's ticks on main. **Never commit to main directly** and never make a commit that only records progress.
