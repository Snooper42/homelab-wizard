# Home: the section's log

The current section (`CLAUDE.md`, *Section focus*). Screens, in the order they are audited: Overview, Analytics, Subscriptions, Backups, each category page, All apps, an app's page, an app to add.

## Vision

Home answers one question the moment the app opens: **is everything all right, and if not, what do I do about it?** A household member should see at a glance that their photos, passwords and media are running and backed up, and when something isn't, the one thing to click. Everything else on Home (how much space is left, what each app costs to replace, what changed since you last looked) earns its place by helping answer that question or by getting you to the app you wanted, in one click. Great looks like a calm, quiet page on a good day, and a clear, specific one on a bad day.

*(Drafted Nov 28; the owner corrects it here.)*

## Findings

| # | Screen | Severity | What | Status |
|---|---|---|---|---|
| F1 | Settings (first run) | UX | The last session saw app pages (*Nginx Proxy Manager and CrowdSec*, *AdGuard Home*) listed under *This Mac*, above Advanced. Not reproduced in the preview with the catalog and status slowed to 1.5 s, sampled from 100 ms to 4 s: they stay under Advanced. Needs the owner's screenshot (`owner.md`). | Can't reproduce |

## Feature ideas

*(None yet: the audit starts with the Overview.)*

## Look suggestions

*(None yet.)*

## Approved

## Rejected

## Done

| Item | Pull request |
|---|---|
| The sidebar's one box (Home, Library, Finances), Setup in Settings, no badges, *Home ›* breadcrumbs (#989) | this section's first PR |
| The interface says Home and Library everywhere; Backups' Skipped count; Settings' Library page | the same |
| Alerts, buttons and the CLI say Home; Jellyfin's tile says how long it's been up | the same |
