# A tour of Homelab Wizard

Homelab Wizard turns a computer you already own into your household's own private cloud. It installs free apps that do the jobs you would otherwise pay subscriptions for (photos, passwords, documents, films, music, books), connects them, and then looks after them: a copy of everything every night, updates while you sleep with a one-click undo, a restart for anything that hangs, and an alert on your phone when something needs you.

This page walks through the app screen by screen. The pictures are the real app on made-up data, in light or dark to match your GitHub theme. To try it yourself, see [Getting Started](<Getting Started.md>).

| Screen | What it answers |
|---|---|
| [Home](#home) | Is everything running? |
| [An app's page](#an-apps-page) | What is this app doing, and how do I fix it? |
| [Adding an app](#adding-an-app) | What can I add, and what does it replace? |
| [Setup](#setup) | What's left to finish, and can it do it for me? |
| [Backups](#backups) | Is everything copied, and does a restore really work? |
| [Finances](#finances) | What does each paycheck leave once the bills are paid? |
| [Library](#library) | Are the music, films, books, and games sorted, and where did the space go? |
| [Settings](#settings) | How do I change a setting, add a person, or pair a phone? |
| [Updates](#updates) | Is there a newer version, and what changed? |

## Home

The screen the app opens on. Three cards say how many apps run, how many were copied last night, and how much space is free. Under them, each kind of app (Network, Media, Household…) is one row with how many run; what needs a look comes first, in yellow or red. Home's menu in the sidebar opens each kind's page, **All apps**, **Analytics**, **Subscriptions**, and **Backups**.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-status-dark.png">
  <img alt="Home: 22 apps running, 12 of 12 copied last night, 412 GB free, and each category of apps with how many run" src="images/app-status.png">
</picture>

**Analytics** shows the processor, memory and drives, their use over the day, week or month, and what each app uses. **Subscriptions** adds up the paid services your apps stand in for.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-status-analytics-dark.png">
  <img alt="Analytics: the processor, memory and drives as three cards, processor and memory over time, and what each app uses, heaviest first" src="images/app-status-analytics.png">
</picture>

When something is wrong, **Fix it** shows a plan and puts it right. **More…** has **Add files…**, **Connect apps**, **Move apps in**, **Clean up old containers**, and **Pause updates**. More: [Monitoring](<Monitoring.md>), [Troubleshooting](<Troubleshooting.md>).

## An app's page

A click on any app on Home. Everything about one app: its state with **Restart**, **Stop**, and **Open** (Jellyfin, Navidrome and Decypharr also say how many are playing, and **Restart** asks first while anyone is); its address (with a QR code to open it on a phone); what it uses now and its week as the watchdog saw it; its last backup; its **Problems**, what its log says is wrong in plain words, with **Explain this** to ask the AI on this computer; its updates, with **Roll back**; who in the household uses it; and its own settings.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-page-dark.png">
  <img alt="Vikunja's page: running for 8 hours, its address, memory and processor use, up 99.5% of the week, its last backup, no problems today, its last update with Roll back, and the two people who use it" src="images/app-page.png">
</picture>

The log never leaves the house: **Explain this** uses Ollama on this computer, never a cloud service.

More: [Monitoring](<Monitoring.md>), [Automation](<Automation.md#nightly-updates-the-background-agent>).

## Adding an app

Where the homelab grows, on Home. Each kind of app in Home's menu (Media, Network, …) has a page: the apps you have as tiles, then every app of that kind you could add. **Find an app** at the top of Home opens **All apps**: what goes with the apps you run, the stacks most homes want first (Photos, Passwords, Movies and TV, Music, Files, Household…, and **New stack** for your own), and every app, found by name or by what it replaces (*spotify* finds Navidrome). An app you could add has a page of its own, as an installed app's: what it does, what it replaces, what it goes with, what to know, and beside them the plan, which says in one line what it will install, asks for any setting first, and warns if the apps wouldn't fit in this computer's memory. Then **Install**. **Your own apps** has *Add your own app* for any container image.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-choose-dark.png">
  <img alt="The Household stack's page: its apps, and the plan with Install beside them" src="images/app-choose.png">
</picture>

More: [Services](<Services.md>), every app's own page.

## Setup

On a new computer, Setup is where the app opens: it checks for the container engine, then **Set it up for me** makes the homelab folder, with a strong password for every app. A **Welcome** then asks what to start with (Photos, Passwords, Movies and TV, Music, Files), or brings a homelab back with **Restore it from a backup**.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-firstrun-dark.png">
  <img alt="Setup on a new Mac: Start OrbStack, then Start your homelab with Set it up for me" src="images/app-firstrun.png">
</picture>

After that, Setup is the first page of Settings: the checklist for finishing up, checked live: private addresses on your tailnet, the password manager's accounts, where backups go, alerts on the phone. Each step says first what it gives you. **Do the N I can do for you** runs every step that's ready; the rest say in one line what only you can do.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-setup-dark.png">
  <img alt="Setup: this machine, then the first-time checklist with progress" src="images/app-setup.png">
</picture>

More: [Getting Started](<Getting Started.md#2-work-down-the-setup-screen>).

## Backups

In Home's menu. Each app's newest copy, the encrypted off-site jobs, and the last restore test: once a month the app reminds you to run it, and it restores a sample and checks it against the live files, so a backup is proven, not assumed. **Back up now**, **Test a restore**, the printable **Recovery kit** (where the backups and passphrases are), and **Move out…** / **Move in…** for a new computer.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-backups-dark.png">
  <img alt="Backups: last backup, destination, restore test, and each app's newest copy" src="images/app-backups.png">
</picture>

More: [Backups](<Backups.md>), [Disaster Recovery](<Disaster Recovery.md>).

## Finances

A screen of the app itself, not a separate app: the household's money, typed in by hand, read from a bank's file, or from the bank itself, and kept on this computer. The bank connection (SimpleFIN, or Plaid with your own keys) is off until you turn it on, at the computer. Its pages are in the sidebar: Dashboard, Transactions, Budgets, Bills & paychecks, Goals, Accounts, Net worth, Investments, Collection and Reports. The Dashboard takes one paycheck at a time. It leads with what's safe to spend and what's left in checking after that paycheck's bills, against the paycheck before, with checking through the paycheck as a chart and, under it, checking now, after payday, and the bills left; beside it the latest transactions; then net worth, cash flow, where the money went, what's coming up, the budgets to watch, and the investments with this month's change. Each paycheck's accounts and bills are under Bills & paychecks.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-finances-dark.png">
  <img alt="Finances' Dashboard: Alex's paycheck from Nov 6 to Nov 19, what's left after its bills with checking through it, the latest transactions, net worth and cash flow" src="images/app-finances.png">
</picture>

**Net worth** draws it month by month, with a home's and a car's equity beside what's still owed on them.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-finances-worth-dark.png">
  <img alt="Net worth: the total, its change since July, what's owed, and a bar for each month" src="images/app-finances-worth.png">
</picture>

**Bills & paychecks** holds the payments that repeat and each person's paycheck: take-home, the deductions, and where it goes.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-finances-pay-dark.png">
  <img alt="Paychecks: this paycheck's accounts after its bills, what's left in checking, and each payment in the paycheck" src="images/app-finances-pay.png">
</picture>

**Transactions**, **Budgets** and **Reports** keep what actually happened: transactions with receipts, budgets, and reports by category, payee, and month, for any dates and account. A file from Monarch, Mint or YNAB brings every account in at once. Phones you allow can see or change Finances too, and the file goes off-site with the nightly backup, encrypted. More: [the phone companion](<../services/system/Phone companion.md>).

## Library

Also a screen of the app itself. It keeps the music, films, shows, books, audiobooks, comics, and games on the media drive sorted, tagged, and lean, with a page for podcasts. Drop a download into a folder it watches and it works out what it is, cleans it up, and files it in the right library, as things arrive, once a day, or when you click **Tidy up now**.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-tidy-dark.png">
  <img alt="Library: your libraries, what came in lately, and something for tonight" src="images/app-tidy.png">
</picture>

Its front page shows what came in the last month and finds a title in every library at once. Each library lists what it holds, narrowed by genre, by picture (4K, 1080p) or by what you type; a row opens its own page. **Requests** asks for a film or a show, says where each one stands, and lists what is coming up in the next two weeks.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-tidy-genres-dark.png">
  <img alt="Movies: the films of one genre, picked from the menu over the table" src="images/app-tidy-genres.png">
</picture>

Each library's tab has its own clean-up. Music is rebuilt with beets step by step (scanned, built, swapped in, checked, freed), with lyrics and playlists; films and shows are shrunk with Tdarr; books are tidied in Calibre; an audiobook in many files becomes one. Anything thrown away goes to the Trash first.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-tidy-music-dark.png">
  <img alt="The Music tab: the library's folder and figures, its clean-up step by step, and what could be tidier" src="images/app-tidy-music.png">
</picture>

More: [Library](<Tidy Up.md>).

## Settings

Every setting of the homelab as a form, searchable, laid out as a Mac's System Settings: the everyday pages first (**Setup**, **General**, **People**, **Devices**, **Connections**, **Automatic care**, **Alerts**, **Access**), then **This Mac** (the machine and its updates), **Storage** (what fills each drive, and what its trash holds), **Appearance**, and **Library**, then **Apps**, each app's own settings. Passwords and tokens are never shown back: **Test** checks one, **Copy** hands it to the password manager.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-settings-dark.png">
  <img alt="Settings › Access: the domain, and a Cloudflare token that tested well" src="images/app-settings.png">
</picture>

**Alerts** says which kinds of alert come, where, and with a sound, can pause them for a while, and lists the ones sent, with **Snooze…** beside a failing check. **People** gives each person their own sign-in and a welcome page; a guest's can end by itself on a day you pick. **Devices** pairs a phone with a QR code: any phone opens the homelab's page in its browser. A phone can only look until you let it make changes, and sees Finances only if you choose that for it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-phones-dark.png">
  <img alt="Settings › Devices: two paired phones, and a QR code to pair another" src="images/app-phones.png">
</picture>

More: [Environment](<Environment.md>) (every setting), [Pocket ID](<../services/security/Pocket ID.md>) (sign-in for the household), [What each device can do](<Parity.md>).

## Updates

The app looks for a new version every 15 minutes. When there is one, a line at the top of the window says so: **What's new** opens the notes, grouped as new, improved and fixed (Settings › This Mac opens the last update's again), and **Update now** puts it in place and opens it again, keeping your settings, data, and own apps. The apps themselves update overnight, each with its data copied first, and one that comes back unwell is rolled back by itself. Home › **More…** › **Update apps** does them sooner, and says which close a critical security hole, those first.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-update-dark.png">
  <img alt="Home with one line at the top: Homelab Wizard is ready, What's new, Later, and Update now" src="images/app-update.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/app-whatsnew-dark.png">
  <img alt="What's new: the app and its version, then what is new, improved and fixed, with Close and Update now" src="images/app-whatsnew.png">
</picture>

More: [Upgrading](<Upgrading.md>).

## And from a terminal

Everything the app does, `homelab` does from a terminal too, with a plan shown before anything changes: `./homelab status`, `./homelab install <app>`, `./homelab fix`, `./homelab backup`, `./homelab media`. Every command: [Commands](<Commands.md>).
