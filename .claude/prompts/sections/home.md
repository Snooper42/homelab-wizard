# Home: the section's log

The current section (`CLAUDE.md`, *Section focus*). Screens, in the order they are audited: Overview, Analytics, Subscriptions, Backups, each category page, All apps, an app's page, an app to add.

## Vision

Home answers one question the moment the app opens: **is everything all right, and if not, what do I do about it?** A household member should see at a glance that their photos, passwords and media are running and backed up, and when something isn't, the one thing to click. Everything else on Home (how much space is left, what each app costs to replace, what changed since you last looked) earns its place by helping answer that question or by getting you to the app you wanted, in one click. Great looks like a calm, quiet page on a good day, and a clear, specific one on a bad day.

*(Drafted Nov 28; the owner corrects it here.)*

## Findings

| # | Screen | Severity | What | Status |
|---|---|---|---|---|
| F2 | Overview | UX | With the runtime not running, the note said only *The container runtime is not running* and gave the Terminal command, though the app can open OrbStack or Docker Desktop itself (`StartRuntime`). | Done |
| F3 | Overview | UX | The owner's picture (Nov 28): *Backups and checks stopped*, the worst news on the page, was small red words in This Mac's card with a misaligned *Start it*, while Backups said *17 of 17 copied*. | Done |
| F4 | Overview | UX | Backups' squares stretched to fill the card (three nights were three wide bars) beside the Apps card's fourteen days; neither strip said what it spans. | Done |
| F5 | Overview | UX | *Fix it* didn't say what it fixes; This Mac's *Pause* didn't say it pauses the updates. | Done |
| F6 | Overview | UX | With no reading yet (a first run), the page under the heading is blank while the apps are read: no *Reading the apps…*. A Mac with the agent shows its last reading, so it's rare. | Done |
| F7 | Overview | Look | *Show every app* floats alone between the cards and the categories; the cards' middles are empty on a good day. | Done |
| A1 | Analytics | UX | *What each app uses* had a *Recent* column of nothing until three readings came (its first half minute, and on a phone that only reads now and then). | Done |
| A2 | Analytics | Look | The Processor and Memory cards are half empty before three readings; Memory says *in use*, not of how much. | Won't do: they fill within half a minute, and words for that moment would be clutter (the agent's call, the owner's go-ahead) |
| A3 | Analytics | Bug | An app using no memory drew a sliver of a bar beside *0 MB*. | Done |
| S1 | Subscriptions | UX | The pills *Direct*, *Equivalent* and *Your own media* aren't explained anywhere on the page. | Done |
| B1 | Backups | Bug | *Each app*'s week of dots ran past the card's right edge (its column narrower than seven dots): two of every row's dots cut off. | Done |
| B2 | Backups | UX | *11 of 12 copied · Mealie skipped* above *Skipped 3*: the apps waiting for a drive aren't in the count, and nothing said so. | Done |
| P1 | An app's page | Look | Six actions across its header (Restart, Stop, Stop for a while, Open on a phone, Open, its settings). | Done |
| F1 | Settings (first run) | UX | The last session saw app pages (*Nginx Proxy Manager and CrowdSec*, *AdGuard Home*) listed under *This Mac*, above Advanced. Not reproduced in the preview with the catalog and status slowed to 1.5 s, sampled from 100 ms to 4 s: they stay under Advanced. Needs the owner's screenshot (`owner.md`). | Can't reproduce |

## Where it stands (Nov 29)

**Audited:** Overview, Analytics, Subscriptions, Backups, a category, All apps, an app's page, an app to add. All apps and an app to add had nothing to fix. **Waiting on the owner's Mac check** (`owner.md`, *Check Home On Your Mac*) before Library starts. F1 waits on a screenshot.

## Feature ideas

*(None yet: the audit starts with the Overview.)*

## Look suggestions

*(None yet.)*

## Approved

- **Every look suggestion in this log (the owner, Nov 28: "yeah just do them. make the call").** The agent decides each, writing here what it did and why.

## Rejected

## Done

| Item | Pull request |
|---|---|
| The sidebar's one box (Home, Library, Finances), Setup in Settings, no badges, *Home ›* breadcrumbs (#989) | this section's first PR |
| The interface says Home and Library everywhere; Backups' Skipped count; Settings' Library page | the same |
| Alerts, buttons and the CLI say Home; Jellyfin's tile says how long it's been up | the same |
| F2: with the runtime down, Home says which, and Start opens it | #991 |
| F3 to F5: stopped backups lead the page; one size of square with what it spans; *Fix N apps*; *Pause updates* | #991 |
| A1, A3: Analytics' Recent once there's a line; no bar for no memory | the same (#991) |
| B1, B2: Backups' dots inside the card; who waits for a drive under last night's count | #992 |
| F6, F7: *Reading the apps…*; *Your apps* heads the list with *Show every app* | #992 |
| P1: an app's page's Stop for a while and Open on a phone as icons | #992 |
| S1: Subscriptions' pills say what they mean | #992 |
| Library's icon is an open book (the owner, Nov 29) | Library's icon PR |
