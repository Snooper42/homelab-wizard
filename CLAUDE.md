# CLAUDE.md: how every agent session works in this repository

**Read this first, every session.** Then `.claude/prompts/handoffs/how-to-work.md`, then your lane's file (`.claude/prompts/handoffs/lane-a.md` or `lane-b.md`: your kickoff prompt names it). Nothing else in `.claude/prompts/` is read unless one of those points at it; `lanes.md`, `owner.md` and `reset-progress.md` hold what came before Dec 2, 2026, and the owner's own page (`owner.md`) is still where the owner looks.

## Section focus (the owner, Nov 28, 2026)

The reliability reset's work is done; what's left of it is the owner's Mac run (`owner.md`). We now improve **one section of the app at a time**: bugs, UX, a cleaner look, and features that make it deeper. The order is **Home**, then a Mac test, then **Library**, then a Mac test, then **Finances**, then **Settings**. The current section is named at the top of `.claude/prompts/lanes.md`, and its log is `.claude/prompts/sections/<section>.md`.

**One session per lane, at most two at once** (the owner, Dec 2): **Lane A**, the system side (storage, Home, Settings, the watchdog, backups), and **Lane B**, Library and then Finances, each from its own account. Each lane edits only its own code and its own file; anything both need goes in a small pull request of its own (`how-to-work.md`, *Two lanes, no collisions*). No session creates a scheduled task that starts new sessions. If another session is working in your lane, stop and tell the owner.

## The Owner Notice Test (no pull request starts without it)

Before you branch, write one sentence that says **what the owner can click, run, or observe on their Mac that was broken or missing before**. It goes in the first line of the pull request description, under **Owner notice:**. A visible UX fix or a new feature passes when the sentence says what the owner will see or can do that they couldn't before. Spacing or wording polish alone never passes. If you cannot write the sentence, do not open the pull request.

## UI Definition of Done (Mandatory for Any UI PR)

The owner, Nov 29. A pull request that changes a screen is done only when all four hold:

1. **Automated geometry check.** `assertCleanLayout(page, opts)` (`app/preview/fixtures.mjs`) passes on every touched screen, in light and dark, at 1280×800 and 1024×720. It fails, naming selectors and boxes, when a visible child overflows its card or panel, two controls side by side overlap, the page scrolls sideways or a button's label is cut without an ellipsis meant, or more than one main button is in view. Add the screen to `layoutScreens` if it isn't there. An opt-out (`layoutAllow`) only where a screen breaks a rule on purpose (a table meant to scroll sideways), with why.
2. **Negative assertions for moves and removals.** A button, banner or label that moves or goes gets a check that it is gone from its old place (`count === 0` there), not only that it shows in the new one.
3. **Adversarial picture review.** Light and dark pictures of every touched screen and state (default, empty, loading, error, narrow), looked at as a hostile reviewer would: a clipped border, a unit wrapped alone (`GB` on a line of its own), an empty orphan grid column, CLI or tool jargon, a label not in sentence case. Each found is fixed before the push.
4. **Requirement Receipt.** The pull request's description maps each item asked, one to one, to the file changed and the test that proves it, so no sub-item is skipped silently.

## Say little, as System Settings does

The owner, Dec 2: *"more like Apple's Mac System Settings, where not much is said and not overly commented over."* Every screen, banner, label, alert and empty state:

- **A few words, not sentences.** A label names the thing (*Weekly cleanup*, *Low space warning*); a status is two or three words (*Getting full*). No explanation of how it works on the page.
- **Details on demand.** Numbers, reasons and what grew go on hover, in the ⓘ help, or a click away, never as a paragraph under the thing.
- **Quiet by default.** A warning sits where the thing is shown (a word in its card, in yellow or red), not a banner across the top, unless the whole homelab is stopped or something needs a decision now.
- **No commentary.** No *(the owner asked…)*, no history of why, no restating what the control already says. Code comments keep the why; the page doesn't.

The adversarial picture review (UI Definition of Done, 3) fails a screen that explains more than it must.

## Asking the owner

The owner, Dec 2: "Always do the pop up questions." Every question for the owner goes through the pop-up question tool (`AskUserQuestion`), with options and the recommended one first, never as a list of questions in a message.

## How work is handed off

The owner, Dec 2: *"only build the app in this manner."* A session takes the first task in its lane's queue, takes it to merged, writes what the next task needs into its lane's file, and starts the next session in its lane on the same account (`create_session`, the kickoff prompt at the top of the lane's file). It stops without starting one when its queue is empty, or when all that's left waits on the owner or is polish: then it says so in `owner.md` under *Waiting on you* (rule 2).

## Two-stage Done

| Status | Means | Who sets it |
|---|---|---|
| `MERGED` | The change is on main, with CI green against fakes (fake `docker`, fake `launchctl`, temp folders). It proves the logic, not the machine. | The agent, when the pull request merges |
| `READY FOR MAC VERIFICATION` | `MERGED`, and the owner has the exact commands and expected output to check it on the real Mac (`.claude/prompts/owner.md`, *Run This On Your Mac Tonight*). | The agent |
| `VERIFIED` | The owner ran it on real hardware and pasted the output back, and it matched. | **Only the owner's pasted output.** An agent never writes `VERIFIED` on its own say-so. |

`docs/Known Issues.md` uses these words in its Status column for every real-hardware item.

## Rules that never bend

1. **Never weaken a quality gate.** Never lower a floor in `coverage-floors.txt`, never skip, delete or `t.Skip` a test to get green, never loosen an assertion, never disable a linter, `go vet`, `govulncheck` or `gosec` rule (beyond `GOSEC_EXCLUDE` as it stands, which `docs/Security.md` explains), never mark a CI job `continue-on-error`. Change an expected value only after proving the new one is right.
2. **No busywork.** No pull request for wording tweaks or spacing polish on their own, new catalog apps, or speculative refactors. Bugs, UX fixes, approved look changes, and features inside the current section are the work. **When the only items left in the section's log are polish or proposals waiting on the owner, stop and escalate** in `owner.md` under *Waiting on you*. Do not invent work to stay busy. Do not pad coverage with shallow tests: a test asserts a real behaviour, an error path, or an edge case.
3. **Merged is not Verified.** CI passing against a fake `docker` proves unit logic only. Never mark a real-hardware item `VERIFIED`.
4. **Preserve contracts.** Every versioned `--json` output (`cmd/homelab/contract_test.go`) keeps its fields and meaning. Add fields only; never rename or drop one.
5. **Secrets stay secret.** Keys, tokens and passwords live in `.env` (0600) only: never in a log, an error, a page, an alert, `homelab report`, an export, an Ollama prompt, a test fixture, or a pull request.
6. **Destructive actions need the machine itself.** No phone, web page or remote caller can wipe the homelab, delete app data, or delete backups. Those need someone at the host and an explicit CLI confirmation (`--apply`, and the command's own prompt).
7. **Track state.** After every phase or pull request, update `.claude/prompts/reset-progress.md`: completed pull requests, open risks, the exact files touched, and the next concrete step.
8. **Decide the small things.** For a minor engineering choice, take the safest, most conservative option, write the assumption in `owner.md` under *Assumptions the agents made*, and keep going. Stop and ask only when an action could risk real household data or needs a secret or credential.
9. **The checks every pull request passes:** `go test -race -timeout 30m ./...` and `cd app && go test -race -timeout 30m ./...` (`cmd/homelab` alone takes over 10 minutes under `-race`, past Go's default timeout), `go vet ./...` (and `-tags forreal`), `make coverage` against `coverage-floors.txt`, `make security` (govulncheck and gosec), `go run ./cmd/homelab --root . validate`, and every CI job on the pull request.
10. **Never commit to main directly.** No model name in a commit, a pull request, or a file.

## Scope freeze

Frozen until the owner lifts it here. Fix only a critical security or data-loss bug in them:

- The Swift iOS and iPadOS app (`apple-client/`): **on hold** (the owner, Nov 29, 2026). No work on it, and no pictures of it retaken, until the desktop app's four sections are done and the platforms are tested.
- Finances (`internal/finance`, `app/finance*.go`, `web/src/finances`, `mobile/finance`), until it is the current section.
- Ollama log explanations (`internal/explain`).
- New catalog apps (`compose/`, `stacks/`, `services/`).

## Locked-in owner decisions (Nov 27, 2026)

- **Phone web wipe:** never. A phone or web page cannot wipe the homelab, app data, or backups.
- **30-day CPU and memory history for Analytics:** not built. Health monitoring answers "is something broken?" and gives plain-English disk-full runway warnings.
- **"Move the apps' data…" button:** deferred. No live volume migration now.

## Where things are

- CLI: `cmd/homelab` (one `homelab` binary); packages under `internal/`; the desktop app is its own module in `app/`.
- Checks: `make check`, `make coverage`, `make security`; `CONTRIBUTING.md` has the table of what to run for what you changed.
- Known real-hardware gaps: `docs/Known Issues.md`.
