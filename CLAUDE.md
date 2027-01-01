# CLAUDE.md: the rules for every agent session in this repository

Read this first, every session. The owner gives the task. A session hands off to the next by starting it (`create_session`) with the whole hand-off in its prompt, never in the repository.

**People work here too.** Collaborators (Javi, jferrer-go on GitHub, and others the owner invites) may work on anything. Before a session starts, it lists the open pull requests from people and doesn't edit the files they change.

At most five sessions work at once (the owner, Dec 26, 2026; the fifth, Bugs, Jan 1, 2027), each in its own part: **Lead**, the app itself, which also orders the merges and releases; **Requests**, from asking for something to playing it; **Mac checks**, what still needs proving on the owner's Mac; **Bugs**, the bugs the owner and the other sessions report; and **Repository**, the docs and the repository's own upkeep ("Who owns what", below). A session reads everywhere and edits only its own part: a fault in another's files goes to that session, with the file, the line and a suggested fix, and is edited only once it says yes. No session creates a scheduled task that starts new sessions. If another session is working in your part, stop and tell the owner.

## Pull requests

**Owner notice.** Before you branch, write one sentence that says what the owner can click, run, or observe on their Mac that was broken or missing before. It is the first line of the pull request description, under **Owner notice:**. A visible fix or a new feature passes when the sentence says what the owner will see or can do; spacing or wording polish alone never passes. If you cannot write the sentence, do not open the pull request. The one exception: a pull request that changes only CI or the repository's own rules, and nothing that runs on the Mac, opens with **No change on the Mac:** and what it guards, in one sentence.

**A pull request that changes a screen** is done only when all four hold:

1. **Geometry check.** `assertCleanLayout(page, opts)` (`app/preview/fixtures/layout.mjs`) passes on every touched screen, in light and dark, at 1280×800 and 1024×720. Add the screen to `layoutScreens` if it isn't there. An opt-out (`layoutAllow`) only where a screen breaks a rule on purpose, with why.
2. **Negative assertions.** A button, banner or label that moves or goes gets a check that it is gone from its old place, not only that it shows in the new one.
3. **Picture review.** Light and dark pictures of every touched screen and state (default, empty, loading, error, narrow), looked at as a hostile reviewer would: a clipped border, a unit wrapped alone, an empty grid column, tool jargon, a label not in sentence case, a screen that explains more than it must. Each found is fixed before the push.
4. **Requirement Receipt.** The description maps each item asked, one to one, to the file changed and the test that proves it.

## Say little, as System Settings does

Every screen, banner, label, alert and empty state:

- **A few words, not sentences.** A label names the thing (*Weekly cleanup*); a status is two or three words (*Getting full*).
- **Details on demand.** Numbers, reasons and what grew open on a press of the ⓘ, or a click away, never by pointing at something and never as a paragraph under it.
- **No logs.** No screen shows a command's or an app's log. What went wrong is said in a sentence.
- **Quiet by default.** A warning sits where the thing is shown (a word in its card, in yellow or red), not a banner across the top, unless the whole homelab is stopped or something needs a decision now.
- **No commentary.** No history of why, no restating what the control already says. Code comments keep the why; the page doesn't.

## Asking the owner

Every question for the owner goes through the pop-up question tool (`AskUserQuestion`), with options and the recommended one first, never as a list of questions in a message.

## Two-stage Done

| Status | Means | Who sets it |
|---|---|---|
| `MERGED` | On main, with CI green against fakes (fake `docker`, fake `launchctl`, temp folders). It proves the logic, not the machine. | The agent, when the pull request merges |
| `READY FOR MAC VERIFICATION` | `MERGED`, and the owner has the exact commands and expected output to check it on the real Mac. | The agent |
| `VERIFIED` | The owner ran it on real hardware and pasted the output back, and it matched. | Only the owner's pasted output |

`docs/Known Issues.md` uses these words in its Status column for every real-hardware item.

## Rules that never bend

1. **Never weaken a quality gate.** Never lower a floor in `coverage-floors.txt`, never skip, delete or `t.Skip` a test to get green, never loosen an assertion, never disable a linter, `go vet`, `govulncheck` or `gosec` rule (beyond `GOSEC_EXCLUDE` as it stands, which `docs/Security.md` explains), never mark a CI job `continue-on-error`. Change an expected value only after proving the new one is right.
2. **No busywork.** No pull request for wording tweaks or spacing polish on their own, new catalog apps, or speculative refactors. When all that's left is polish or waits on the owner, stop and say so. Do not pad coverage with shallow tests: a test asserts a real behaviour, an error path, or an edge case.
3. **Merged is not Verified.** CI passing against a fake `docker` proves unit logic only. Never mark a real-hardware item `VERIFIED`.
4. **Preserve contracts.** Every versioned `--json` output (`cmd/homelab/contract_test.go`) keeps its fields and meaning. Add fields only; never rename or drop one.
5. **Secrets stay secret.** Keys, tokens and passwords live in `.env` (0600) only: never in a log, an error, a page, an alert, `homelab report`, an export, an Ollama prompt, a test fixture, or a pull request.
6. **Destructive actions need the machine itself.** No phone, web page or remote caller can wipe the homelab, delete app data, or delete backups. Those need someone at the host and an explicit CLI confirmation (`--apply`, and the command's own prompt).
7. **No handoff files.** Handoffs, progress notes and conversation notes are given by the owner and never committed.
8. **Decide the small things.** For a minor engineering choice, take the safest, most conservative option, say so in the pull request, and keep going. Stop and ask only when an action could risk real household data or needs a secret or credential.
9. **The checks every pull request passes:** `go test -race -timeout 30m ./...` and `cd app && go test -race -timeout 30m ./...`, `go vet ./...` (and `-tags forreal`), `make coverage` against `coverage-floors.txt`, `make security` (govulncheck and gosec), `go run ./cmd/homelab --root . validate`, and every CI job on the pull request.
10. **Never commit to main directly.** No model name in a commit, a pull request, or a file.

## Who owns what

| Session | Its files | Known Issues numbers |
|---|---|---|
| **Lead** | Everything not named below: `internal/`, `cmd/`, `app/`, `web/src`, `tools/media`, `apple-client/`, the catalog (`compose/`, `stacks/`, `services/`), `install.sh`, `ci.yml` and `release.yml` | 0314 |
| **Requests** | `internal/bestlinks`, `internal/links`, `internal/cli/linkscmd`, `best*.go` and `decypharr*.go` in `internal/wiring`, `requests.go` and `media_stalled.go` in `internal/cli/mediacmd`, `web/src/tidy/BestSheet.tsx`, `internal/logwatch/known.go` | From 0315 |
| **Mac checks** | `docs/Testing.md`, `scripts/verify-mac-live.sh`, and the Status column of `docs/Known Issues.md` | |
| **Bugs** | None of its own: a bug's fix in another's files, once that session says yes | |
| **Repository** | `README.md`, the rest of `docs/`, `CONTRIBUTING.md`, `SECURITY.md`, `CLAUDE.md`, the issue and pull request templates, Dependabot's settings, the repo hygiene scripts and workflow, the docs website (`tools/site`), the image check (`tools/imagecheck`, `image-check.yml`), the docs' pictures | 0330 to 0339 |

- **Branches:** each session has one branch on GitHub, reused for its next pull request after each merge. Nothing else is pushed: no hand-off, helper or spare branches. A branch whose work is on main goes, with the owner's yes.
- **Merging:** one small pull request at a time from each session, squash-merged once every check is green. Tell Lead its number first, and whether it makes a release (a push to main that changes `app/`, `web/`, `cmd/`, `internal/`, `tools/media`, `go.mod`, `go.sum`, `package-lock.json`, `VERSION` or `release.yml` does, unless it changes only Go tests or `testdata`). Start again from main after each merge.
- **Shared ground:** `web/src/parts`, `web/src/app.ts` and `*-shared.css`. A change there is a small pull request of its own, merged before the screen work that needs it.
- **Known Issues and CHANGELOG:** any session adds its own lines, just below a marker, and leaves the others' lines alone. The markers still say Lane A (the system side) and Lane B (Library, Finances): use the one that fits the change.
- **`coverage-floors.txt`:** your own packages, and only upward. **`layoutScreens`:** add your own lines, never reorder.
- **`web/dist/app.js` and `style.css`** are built, never committed. A new rule goes in its area's last part of `web/src/styles`.

## Scope freeze

Frozen until the owner lifts it here. Fix only a critical security or data-loss bug in them:

- Ollama log explanations (`internal/explain`).
- New catalog apps (`compose/`, `stacks/`, `services/`), except CouchDB for Obsidian LiveSync, Decypharr for TorBox streaming, slskd and DroppedNeedle for music requests, ReadMeABook for audiobook requests, SeerrNG with ChaptarrNG for book and audiobook requests, ROMarrNG for game requests, Kapowarr for comics, Pinchflat for YouTube channels, Dispatcharr for live TV, and Calibre-Web Automated in place of Calibre-Web.

## Decided

- A phone or web page can never wipe the homelab, app data, or backups.
- No 30-day CPU and memory history for Analytics: health monitoring answers "is something broken?" and gives plain-English disk-full runway warnings.
- No live volume migration ("Move the apps' data…") for now.

## Where things are

- CLI: `cmd/homelab` (one `homelab` binary); packages under `internal/`; the desktop app is its own module in `app/`, its screens in `web/src`.
- Checks: `make check`, `make coverage`, `make security`; `CONTRIBUTING.md` has the table of what to run for what you changed.
- Known real-hardware gaps: `docs/Known Issues.md`.
