---
version: 0.68.0
---

# What each device can do

One page that says what works on each device, and why something doesn't. It was read from the code on Nov 11, 2026: the computer's screens (`web/src/screens`), what a phone may call (`phoneMethods` in `cmd/homelab/serve.go`), what the phone's page hides (`html.companion` and `.can-change` in `web/dist/style.css`), and the Apple app's views (`apple-client/Shared/Views`). Where a description elsewhere disagreed with the code, the code won, and the row says so.

**Keep it true:** a pull request that adds or changes a feature changes its row here. `TestParityNamesEveryPhoneCall` (`cmd/homelab/contract_test.go`) fails until every call a phone may make is named on this page, in backticks, in the row of the feature it serves.

## The devices

- **Computer:** Homelab Wizard, the desktop app on the machine that runs the homelab. It is the same on a Mac, Windows and Linux except where [Host › The same on every system](<Host.md#the-same-on-every-system>) says otherwise; that table has every difference by system, so this page only points to it.
- **Phone's page:** the phone companion (`homelab serve`) in a phone's browser. It is the computer's own screens (the same bundle, drawn under `html.companion`), with only the calls in `phoneMethods`. Any phone works: Android, a partner's, a visitor's.
- **iPhone:** the Homelab app (`apple-client`), on an iPhone. Part of 1.0 again since Dec 21, 2026 (on hold from Nov 29); its columns below can lag the computer's until it's level.
- **iPad:** the same app on an iPad, in a split view with a sidebar.
- **Another computer (the mirror):** Homelab Wizard on a second computer, paired with the Mac's code as a phone is (`app/mirror.go`). It draws the computer's own screens, 1:1, and every call goes to the Mac: the phone's and the web page's calls, and `AppGuide`, `HomeDNS`, `Weekly`, `MarkSetupDone` and `StartAgent` beside them (`cmd/homelab/serve_mirror.go`), and Library's (`cmd/homelab/serve_library.go`, from `internal/library`, which the desktop app answers from too). What acts on the second computer itself stays there (`companion.OnTheMirror`); what needs someone at the Mac says *Only on the Mac* and the Mac refuses it (`companion.OnlyOnHost`: taking the homelab off or moving it, its folder pickers, Library's Show in Finder and what was dropped on the Mac's window; and `companion.OnlyOnHostJobs`: Library's jobs that remove media or change many files at once, and every Undo). `TestEveryAppMethodIsServedOrHostOnly` fails on a computer method that is none of the three.

What a phone may do also depends on how it was paired, on every phone (the phone's page and the app alike):

- **Allowed changes** (`Change: true` calls): start, stop, back up, settings and the like. The iPhone and iPad app ask Face ID first, except a fold, which only changes what shows open.
- **Look only:** sees everything a phone may see, changes nothing.
- **Wall screen** (`#kiosk`): Status only, look-only for good, and never names which phone did something.
- **A household member's phone** (`homelab phone person`): only their apps, their own Finances, and what the owner shares with them; no Backups, Setup or homelab settings.
- **Away from home** (through the Cloudflare tunnel, ADR-0023): looks only, on the iPhone app; changes wait until home.
- **Offline** (the iPhone and iPad app, Nov 13): with the Homelab not answering (no signal, or away without the tunnel), Finances shows the last Finances read on this device, "As of" when, to look at only; they're kept sealed with this device's own key, only at the view or edit level, and go when Finances is taken away or the phone is unpaired. Once it answers, the newest are read by themselves.

## What the cells say

- **yes:** it's there and does the same job.
- **partly:** it's there, and the cell says what's missing.
- **on purpose:** it's left out, and the cell says why. Most are one of three: a phone can't remove apps or move files on the computer; a wall screen only looks; away from home only looks.
- **gap:** it could be there and isn't yet. Each gap is a candidate to close (*Gaps*, at the bottom).

## Status

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| Status's headline: how many apps need you over how many run ("1 app needs you", "21 of 22 running"), the first one's fix beside it | yes | yes | yes | yes | `Status` |
| A category's pill: "✓ 4 running", or "1 of 2 running" when one is down | yes | yes | yes | yes | `Status` |
| The categories as one card, a row each: the first apps' logos, the name over its apps' names, the pill, a tap to open | yes | yes | yes | yes | `Status` |
| Backups and This Machine beside the headline: last night's copies ("11 of 12", what was skipped), the free space, the power and the nightly updates | yes | yes | yes | yes | `StatusBoard` (`machine`) |
| The list of apps, live, grouped as Needs a look, Pinned, then each category | yes | yes | yes | yes | `Status`, `StatusBoard`, `LastStatus`, `Catalog`, `Screen` |
| Each app's logo | yes | yes | yes | yes | `AppIcon` |
| Type to find an app | yes | yes | yes (search) | yes | |
| Folds kept by the computer, the same everywhere | yes | yes; a look-only phone keeps its own | yes; a look-only phone keeps its own | yes | `StatusFolds`, `SetStatusFolds` |
| What changed since you looked (the dots), why an app restarted, its week up | yes | yes | yes, on the app's page | yes | |
| Start, Stop (with Undo), Restart, Stop for a while, Roll back | yes | yes, held on a row (allowed changes) | yes, Face ID (allowed changes) | yes, plus a right-click menu and shortcuts | `AppAction`, `StopUntil` |
| A stopped app's **Start** on its row | yes | yes; a look-only phone says *Start it from the computer* | yes; the same | yes | |
| Open an app; Alt-click to copy its address; Shift-click for its address on this computer | yes | partly: Open only | yes: Open and Copy Address in its row's menu (`AppActionControls`); its address on the computer itself is the computer's, on purpose | yes, as the iPhone | |
| Open on a phone (a QR code) | yes | on purpose: it's already on the phone | on purpose: the same | on purpose | |
| Send to my phone: an app's page (its row's menu) or the page you're on (⌘K), to a paired phone picked each time; never a wall screen, Finances only to a phone that sees them, a member's phone only Status and their own apps | yes, sends | yes, shows it at the bottom with Open | yes, a banner with Open | yes, as the iPhone | |
| Open on the Computer: the computer's window goes to the page the phone is on (an app's page, Status, Backups, Finances) | yes, follows it | on purpose: the computer's own page is a click away there | yes, a phone allowed to change things (no Face ID: it changes no data) | yes, as the iPhone | `OpenOnComputer` |
| A native app (Jellyfin) started from Status | yes ([Host](<Host.md#running>)) | on purpose: it runs on the computer | on purpose | on purpose | |
| Pin to the top | yes | yes, from the app's page | yes, from the app's page | yes | `SetAppSetting` |
| Update all, and an update's notes | yes | yes, from a device that may make changes: **Update apps**, as the computer's | yes: **Update…** in an app's Actions shows what it brings first, as the computer's (one line, the newest five releases with the start of each one's notes and Full Notes, then Update after Face ID, through `AppAction`'s `update`); and **Update Apps** (Setup, beside Look for Problems): only the apps with an update, each with its own **Update**, and **Update All** for more than one, after Face ID, one at a time, running to the end on the computer even if the phone goes; on a phone that can make changes, never a wall screen or a member's phone | yes, as the iPhone | `AppUpdatePlan`, `ReleaseNotes`, `AppAction`, `Homelab`, `UpdatePlan` (Update apps' rows: what each app's update brings, read before it runs) |
| Updates held, and holding them | yes | yes, from the app's page | yes, from the app's page | yes | `SetUpdatesPaused` |
| Check again, Fix it (Look for problems) | yes | yes (allowed changes) | yes, in Setup (allowed changes) | yes | `Homelab`, `FixPlan` (its rows: what Fix it would do, read before and after) |
| Remove old containers (Home's More…): a row per old container whose app the homelab now runs, then Removed ✓ | yes | yes (the containers only; their volumes are deleted only on the computer) | yes: Setup's **Remove Old Containers**, the same rows | yes, as the iPhone | `Homelab`, `CleanupPlan` (its rows, read before and after) |
| Health in one line atop each screen | yes | yes | yes | yes | |
| What happened overnight | yes | yes | yes | yes | |
| The money card | yes | yes, where the phone may see Finances (a wall screen if allowed) | yes | yes | `FinancesWall` |
| The watchdog card, with what's failing; memory nearly full with **Stop** on the biggest | yes | yes; **Stop** only with allowed changes | yes; the same | yes | `Watchdog` |
| **Snooze…** a failing check | yes | yes (allowed changes) | yes, Face ID (allowed changes) | yes | `SnoozeCheck` |
| **Check now** (the small reload icon beside Find an app on Home): the watchdog's checks at once, a fixed warning gone | yes | yes (allowed changes) | yes (allowed changes): **Check Now** on Status's Watchdog card | yes, as the iPhone | `CheckNow` |
| Protection (what CrowdSec stopped today) | yes | yes | yes | yes | `Protection` |
| Savings, and what the apps have saved month by month | yes | yes | yes | yes | `SavingsHistory` |
| Home › Your own apps › Other containers: what runs here that isn't the homelab's, and an *Alerts* switch for when one stops | yes | yes (allowed changes) | no: it alerts as the others do | no, as the iPhone | `Status`, `WatchContainer` |
| Home › Subscriptions › Free software: paid programs a free one replaces, ticked when used, each with its source | yes | yes | yes | as the iPhone | `FreeSoftware`, `SetFreeSoftware` |
| Home › Subscriptions: each paid service once, its price a month and a year, the apps that replace it | yes | yes | yes | as the iPhone | `SavingsRows`, `SubscriptionLogos` |
| Home › Analytics: the processor, memory and drives, the apps' use over a day, a week or a month | yes | yes | yes: **Analytics** on Status | yes, as the iPhone | `StatusBoard`, `UsageHistory` |
| Recent alerts | yes | yes | yes | yes | `Alerts` |
| **Every alert…**: the 90 days the computer kept | yes | yes | yes | yes: **Every Alert** on Recent Alerts opens beside the list, in the app's place | `AlertLog` |
| **Snooze…** on an open alert of Every alert (its watchdog check still fails) | yes | yes (allowed changes) | yes, Face ID | yes | `SnoozeCheck` |
| Storage card (the disk and each app's share) | yes | on purpose for now: not a phone card | yes: Settings' **What the apps keep** row (the total) opens it: the six largest folders, the rest counted, when the nightly backup measured them (`StorageCard`, `StoragePage`; Status on the iPhone stays as trimmed on Nov 9, with no cards under the apps); whose photos take what stays on the computer, on purpose (`phoneStorage`) | yes: **Storage** under Status's list, between Protection and Recent Alerts, and Settings' row | `StatusBoard` |
| Downloads card (what the media apps have on the way, and the media drive's room) | no: Home has no such card any more | no | no | no | `Downloads`, `StatusBoard` still answer it for older apps; the drive's 85% and 95% warnings come through ntfy |
| Memory and processor per app | yes | yes: Status' Analytics and its lines, read every 10 seconds (`Usage`, the `usage` card's reading; the owner's phones and wall screens, not a member's) | yes: on an app's page while it runs, Memory and Processor (`AppResources`, the `usage` card) | yes, as the iPhone | `StatusBoard`, `Usage` |
| An app that keeps crashing; and when Homelab Wizard itself stopped unexpectedly (its crash note) | yes | partly: the row says so, no crash card | yes: the row says so, and a note at the top of Status when Homelab Wizard stopped unexpectedly (which part, when), with Share the Report and Hide, once per crash (`CrashNote`; Hide kept on this device; not on a wall screen) | yes, as the iPhone | `LastCrash` |
| The last Status while the computer can't be reached | on purpose: it's the computer | yes, over HTTPS | on purpose: the app keeps nothing on the device | on purpose | |
| Away mode (the apps on the internet, when nothing answers) | on purpose | on purpose | yes | yes | |
| Settings › Storage: each disk, what is free and what takes it | yes, with Measure now | yes, without Measure now | the largest folders, in Storage | as the iPhone | `Disks` |
| A diagnostics report to share with a helper | yes | yes | yes, in Settings | yes | `Report`, `ReportLive` |
| How many need a look, on the icon | yes (Dock, taskbar) | yes, where the page was added to the Home Screen or the Dock | yes, the tab's badge | yes, the sidebar's | |
| The menu bar item (Open an app, Needs a look) | yes (menu bar or tray) | on purpose | on purpose: a phone has none | on purpose | |

## An app's page

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| What's wrong, its actions, about it, another app that does the same job | yes | yes | yes | yes | |
| Its week (uptime and outages) | yes | yes | yes | yes | |
| Its backup (last run, the copy, restore test, Back up now) | yes | yes; Back up now with allowed changes | yes | yes | |
| Its logs (filter, errors in colour, Follow) | yes | yes | yes | yes, with ⌥⌘L | `Logs` |
| What goes wrong in an app's log, by name, with the way to the fix, and Copy for help | yes | yes | gap: the log screen has neither yet | gap: as the iPhone | `LogProblems` |
| Explain these logs (the local AI) | yes | yes: the same button, under an app's logs | yes: the log's **⋯ › Explain This Log**, the last 200 lines redacted on the computer and read by its own Ollama; not on a wall screen or a member's phone | yes, as the iPhone | `ExplainLogs` |
| **Ask** about your money (beside the calculator; ⌘K **Ask about your money**): one paste adds a Claude, OpenAI or Google key, or this machine's Ollama answers without one; the page adds up the answer itself | yes | yes, where Finances shows; adding a key, its limit and removing it from a device that may make changes, over https; a member's phone asks about their own money and sees neither the key's cost nor its limit; not on a wall screen | not yet | not yet | `AskState` `Ask` `SetAsk` |
| Memory and disk it uses; who in the household uses it | yes | yes (adding someone, from a device that may make changes) | yes: Memory and Disk on its page (the `usage` and `storage` cards; a phone's storage card carries each app's folder, never whose photos take what: `phoneStorage`), and Who Uses It, by name only (never an email or a sign-in; the owner's phones over https, never a member's or a wall screen) | yes, as the iPhone | `StatusBoard`, `AppPeople` |
| Dozzle's live logs | yes | on purpose: kept to the computer (docs/Security.md, L1) | on purpose | on purpose | |
| **Notes** on Syncthing's and CouchDB's pages: each Obsidian vault's word (*Up to date*, *iPad offline*, *2 conflicts*), this computer's Syncthing ID as a QR code, **Add…** a vault (Syncthing's page a folder, CouchDB's a LiveSync database), **Accept** for a device that asked | yes | on purpose: vaults are made and devices join at the computer (`companion.OnlyOnHost`; the mirror says *Only on the Mac*) | on purpose (frozen; `homelab notes status --json` holds what it would need) | on purpose, as the iPhone | |
| **Links** on Decypharr's page: how many play, how many TorBox dropped, what's on its way, and when Decypharr last checked | yes | on purpose: read from the computer's own Decypharr, beside its page (`companion.OnlyOnHost`) | on purpose (frozen; `homelab links --json` holds what it would need) | on purpose, as the iPhone | |
| Its settings: nightly updates (and Only on Sundays), alerts, pin | yes | yes (allowed changes) | yes, Face ID | yes | `SetAppSetting` |
| **Reach it away from home** (a public app) | yes | yes (allowed changes) | yes, Face ID | yes | `SetAppSetting` |
| **Recently done**, and **Everything that was done** (90 days) | yes | yes | yes, on More About | yes, on More About: an app's page beside Status's list has a navigation stack of its own | `History` |
| Its own menu and shortcuts (⌥⌘S, R, ., L) | yes | on purpose: no keyboard | on purpose | yes | |

## Backups

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| Each app's copy, grouped; the night before's size; one that shrank by half in red | yes | yes | yes | yes | `Backups` |
| Duplicati's jobs, their last run, the weekly integrity check, a job's contents | yes | yes | yes | yes | `DuplicatiJobs` |
| Back up now, Test a restore | yes | yes (allowed changes) | yes, Face ID | yes | `Homelab` |
| Last night (how many copied, when, where to, what was skipped) and Needs you in one list, Start beside a stopped app's copy | yes | yes | yes | yes | `Backups`, `AppAction` |
| The restore test and off-site as two cards: the result in big, when and what it checked; where to, encrypted, the second copy | yes | yes | yes | yes | `Backups` |
| **Excluded folders**: what no backup copies, why, and **Add** for one the homelab can | yes | yes | yes: Backups › More, with **Add the Backup Jobs** after Face ID | as the iPhone | `BackupGaps`, `Homelab` |
| Browse the backups (Duplicati's own page) | yes | on purpose: kept to the computer | on purpose | on purpose | |
| Move the homelab to another drive; the recovery kit | yes | on purpose: they move or write files on the computer | on purpose | on purpose | |
| Backups on a household member's phone | — | on purpose: the owner's only | on purpose | on purpose | |

## Finances

Each phone sees Finances at the level it was paired with: none, the money card, to look at, or to change (`companion.Finances*`). A member's phone sees its own.

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| The plan: Dashboard, Spending, Plan, Net worth | yes, four tabs | yes, the same four | yes: its own home with a page for each of the computer's tabs (Transactions, Budgets, Bills, Investments, Accounts, Goals, Loans, Spending, Cash Flow, Month in Review, Calendar, Recurring, **Paychecks**, Collection, To Review); Paychecks as the computer's Plan › Paychecks: each person's take-home a paycheck and about a year, how often and into what, the gross and what's taken out as a bar, and the next paychecks month by month (`Paychecks`); typing someone's pay in is the computer's for now | yes, as the iPhone | `Finances` |
| A Dashboard card opens what it sums up (its title, or the ↗ or See all beside it): Spent this month its month's transactions, Cash flow and Where it goes Recurring, Renewing soon the subscriptions, Budgets to watch and Latest transactions Transactions, Checking ahead the calendar, This paycheck Paychecks, Net worth its tab | yes | yes, a phone allowed only to look too (it opens, never changes) | on purpose: its own home, a page per card already | on purpose | |
| The Dashboard looks back: an account at each day's end over 30 or 90 days or a year (checking first, another picked), a day opening on the calendar, the title the account's page | yes | yes | on purpose: an account's own page has its chart (#633) | on purpose | |
| Transactions sorted by the date, payee, category, account or amount; kept on each device; long lists 200 at a time with Show more | yes, in columns on a wide window (the list under about 760px of card) | on purpose: the list (a phone is narrow) | yes: **Sort** beside Filter on Transactions, the same five and which way (Newest or Oldest First, A to Z, Most Out or Most In First), kept on this device; by the date in months as before, by anything else one list with each row's day (its year when not this year's) and **Newest First** to go back; 200 rows, then **Show 200 More** (a new search, filter or account starts again at 200) (`TransactionSort`) | yes, as the iPhone | `FinancesLedger` |
| A member's private Finances ([Private Finances](<Private Finances.md>)): sealed on her own phone so only she can read them, the owner included; the computer keeps one envelope it can't open, for her phone only, and once it's there her plain Finances calls are refused | — (never opened on the computer; Settings › People will say only that she keeps them private, and when last saved: `PrivateFinances`) | yes: Make them private… (her recovery code once, two words typed back, Face ID's passkey or a passphrase), Lock (leaving Finances, 5 minutes, the page hidden), opened by Face ID, the passphrase or the code, read forward on the phone (`finance.wasm`), offline, Turn privacy off…; the page says its one limit (the computer serves it) | partly: opened (Face ID once she opened them on this device, the key kept here behind Face ID only; her passphrase; her recovery code), read forward on the phone (`HomelabFinance.xcframework`), changed and saved locked, Lock (leaving Finances, 5 minutes, the app in the background), **Make Them Private…** (her recovery code once, two words typed back, a passphrase) and **Turn Privacy Off…**; offline (her copy kept locked on the device, opened with no connection, changes waiting there and sent once the Homelab answers, one another device made meanwhile said plainly); her reminders (the computer's own, worked out on the device each time she opens them, today's at once and two weeks ahead at 9 AM) | partly: as the iPhone | `FinancesSealed`, `SaveFinancesSealed`, `UnsealFinances`, `FinancesSealedReceipt`, `SaveFinancesSealedReceipt` |
| Finances offline: the last Finances read, "As of" when, worked out from today on the device with the computer's own code (`HomelabFinance.xcframework`), and changed there: the plan's changes (balances, the cushion, budgets, goal targets, what a payment costs, waiting marks, a new account, payment or goal) wait sealed on the device with Undo, and go once it answers, replayed on its newest plan (`FinanceChange`, `FinanceReplay`, `AwayChanges`), asking only when another device changed the same thing; and transactions (add, change, a category, delete: `LedgerChange`, the same queue, replayed on the newest ledger; one added away is changed once home); loan links, Investments and Hide amounts stay home-only | — (the computer is where they are) | only a transaction added away waits, saved once home (ISSUE-0232); the rest isn't kept, as a browser would keep it readable | yes | yes | `Finances`, `FinancesLedger`, `FinancesShared` |
| The Collection (Net worth › Collection): cards kept in their own account, what they're worth and the gain on what was paid, each card's own page; Add a card, Edit; a card's own photo | yes | yes, by its Finances level (a look-only phone sees it, changes nothing) | yes: the cards, their pictures and prices over time, Update Prices, Add a Card, Edit and Remove (Face ID); a photo of their own from the camera or Photos | yes, as the iPhone | `Finances`, `FinancesCardPicture`, `SaveFinancesCardPicture`, `FinancesUpdatePrices`, `FinancesCardPrices` |
| Arrange the Dashboard: drag a card from anywhere on it, pull a side to resize it (a third, half, two thirds, the whole row; each in its ••• menu too), Hide, Undo, Reset; kept on each device | yes | on purpose: a phone's cards stack in one column | on purpose: its own home | on purpose | |
| An account's own page: its balance and chart (30 or 90 days, a year), this month's in and out, its latest transactions, Update balance and Edit | yes | yes; a look-only phone has no Update balance or Edit | yes: the Accounts page opens it; Update Balance at its top (Face ID) | yes | `Finances`, `FinancesLedger` |
| A loan's page: its payment, rate, months left and payoff; the payments linked to it (one over the plan's asked about), the same payee's next ones offered, Link a payment… | yes | yes; a look-only phone only sees them | yes: its account's page; Link a Payment, Not This One, Count It (Face ID) | yes | `Finances`, `FinancesLedger`, `SaveFinancesLedger` |
| Checking now and after the next paycheck, how it adds up | yes | yes | yes | yes | |
| What's left after the next paycheck's bills, first (*Left after this paycheck's bills*, its chart and Now, Payday and Bills under it), with the cushion's warning | as This paycheck's *Checking on …, after its bills* (in words first: task 15 item 2) | the same | yes, Finances' first card, opening Bills | yes | |
| The accounts as a row of small cards under the first card (checking first, each with its bank's logo, balance and name), each opening its page | the sidebar's accounts, each opening its page | not yet: each account's page from Net worth | yes: under the first card, a swipe for the rest (`AccountStrip`) | yes | |
| Net worth and Cash flow side by side under the accounts: net worth short with its change and line; this month's in less out, against last month by the same day, and how much was kept | Net worth and Cash flow cards (Cash flow a typical month, from the plan) | as the computer's | yes: full-width cards, net worth's line with a scale and its biggest moves, cash flow with Income · Expenses · Saved and six months with the savings rate (`CashFlowGlance`, `CashFlowHistory`, `NetWorthJumps`) | yes | |
| Spending this month against last month as a line, with the difference by the same day | no | no | yes: a card on Finances' home (`SpendingPace`), opening Spending | yes | |
| Coming up, Latest transactions and Budgets as the redesign's cards on Finances' home (Budgets: those worth a look first) | yes: the Dashboard's Coming up, Latest transactions and Budgets to watch | as the computer's | yes: three bills opening Calendar, the latest four, three budgets (`BudgetsGlance`) opening Budgets | yes | |
| This paycheck's bills: what's still to come with what's left to pay, and what's been paid since the last payday | the Dashboard's Coming up | as the computer's | yes: Upcoming and Paid on Finances' home (`PaycheckBills`), in place of Coming up | yes | |
| Transactions a day at a time with each day's total; how many, In and Out over them; each row's category colour and account | yes: the table's day bands and the line over it | as the computer's | yes (`TransactionDays`); This month on Budgets | yes | |
| Transactions' filters as chips over the list (the month, the account, the category) and the new ones to review as a strip | the filters in one row over the table | as the computer's | yes: three chips, each a menu; *N new to review* opening the review inbox | yes | |
| Review new transactions one at a time: the category as chips (its own, its payee's, the most used), Skip or Reviewed | the Review inbox's rows | as the computer's | yes: a stack of cards, a swipe right for Reviewed and left for Skip (`ReviewChoices`) | yes | |
| Budgets: each one's bar with the line of an even pace, its period's end, what rolled over and what's left a day; open its transactions; add one (a category or group, a month or each pay period, rolls over) and remove one | yes: the Dashboard's Budgets card and Edit budgets | yes (Finances to change) | yes: Budgets' rows as the computer's (`BudgetRow`, `FinanceBudget.perDay`, `paceShare`), a tap to Transactions with its category and month (`transactionsFilter`), **+** Add a Budget and a swipe to Change or Remove, Face ID first and kept while away (`FinancePlanEdit.addingBudget`/`removingBudget`, `FinanceChange.addBudget`/`removeBudget`) | yes, as the iPhone | `Finances`, `SaveFinances` |
| Change balances, budgets, goals, a payment's amount, Hide amounts | yes | yes (Finances to change) | yes, Face ID | yes, ⇧⌘H hides amounts | `SaveFinances` |
| A pay period with its paycheck, checking on payday once its own payments are out, every account after it with what changed, and how each bill is paid (its kind, on a card, from another account, from someone else) | yes: the Dashboard's This paycheck and Paychecks' Forecast | yes | yes: Bills (`BillsPeriod`: `payWords`, `onPayday` from `View.Days`, `via`, `tiles` from `Period.Accounts`; `AccountsAfter`) | yes, as the iPhone | `Finances` |
| Edit a whole payment (its name, kind, cost and whether it's about, how often and its day, when it ends, the account it comes out of) or delete it | yes: a payment's form | yes (Finances to change) | yes: a tap on a bill in Bills or Recurring opens **Edit Payment** (`EditPaymentView`), what it doesn't show kept as it was (where it goes, who sends it, the card it pays, its logo); Delete asks first; Face ID, kept while away (`FinancePlanEdit.updatingPayment`/`removingPayment`, `FinanceChange.editPayment`/`removePayment`) | yes, as the iPhone | `SaveFinances` |
| Add a payment, an account, a goal; money that comes in from someone; a payment that ends | yes | yes (Finances to change) | yes: an account, and a payment (**+** on Bills and Recurring: money out (name, kind, amount and about this much, the account it comes out of) or money in from someone outside the household (who sends it, the account it goes into); how often, twice a month on two days, or with each paycheck, anyone's or one person's, and **It Ends** for one that stops, `Schedule.Until`), and a goal (**+** on Goals: name, what it needs, by a day or whenever, a share of each of one or several accounts) | yes, as the iPhone | `SaveFinances` |
| A card paid off with each paycheck: each payoff after the first counts what goes on it between paychecks, read from the last 3 months of its transactions (its planned payments and payments into it left out) unless an amount is typed in | yes: Bills and the reading ahead (`cardSpend`, `View.CardSpend`); the card's form says what it worked out | yes | yes: Bills shows the computer's payoffs, and offline reads them the same way (`HomelabFinance`) | yes, as the iPhone | `Finances` |
| Transactions: list, search, filters | yes | yes | yes: the search as the computer's: each word typed somewhere in the payee, its categories, the note, a tag, its accounts, the amount as typed or shown (86.10, 1,240.55) or its day (Oct 28) (`TransactionSearch`); Filter as the computer's: money in or out (moves between your own accounts left out), **Between My Accounts**, a category, a **Month**, a **Tag**, $100 or more; a search or filter says how many and what they come to **together** (a move counted only with one account picked: `TransactionFilter`) | yes | `FinancesLedger` |
| Transactions' *This month*: money in, money out, what's kept and how many (every account, moves between them left out), and money out against last month's by the same day | yes | yes | yes: **This Month** at the top of Budgets, as the computer's (`ThisMonth`, `ThisMonthCard`) | yes, as the iPhone | `FinancesLedger` |
| Add, change, delete a transaction | yes | yes | yes, Face ID | yes, ⌥⌘N adds one | `SaveFinancesLedger` |
| Select transactions together (delete, one category, Move to…) | yes | yes | yes: **Select** on Transactions, then Category…, Move To… or Delete for each that can take it (a transfer or split one is changed on the computer), offline too | yes, as the iPhone | `SaveFinancesLedger` |
| Sort what looks like a planned payment (**Link**, **Not it**, Link all) or a transfer (**Join**, **Not one transfer**, Join all), at the top of Transactions | yes | yes | yes: the same two at the top of Transactions while there's something to sort, each with Undo, kept while away (`TransactionReview`, `LedgerChange.link`/`join`/`apart`); not on a phone that only looks | yes, as the iPhone | `FinancesLedger`, `SaveFinancesLedger` |
| A running balance for one account | yes | yes | yes: Transactions with one account picked, what it held (a card or loan: owed) after each day, under the day's latest (`AccountBalance.daily`, the computer's `balanceAfter`) | yes, as the iPhone | `FinancesLedger` |
| Apple Pay: an iPhone Shortcut adds each tap; turned on, given a new key, or off | yes | yes, on one that may change Finances | no | yes | `FinancesTap` |
| Receipts: open one, add one, fill in a transaction from its photo | yes | yes; a look-only phone opens them | yes; a photo is stripped of its location (filled in by hand) | yes | `FinancesReceipt`, `SaveFinancesReceipt`, `ReadFinancesReceipt` |
| Import a bank file, or one from Monarch, Mint or YNAB with every account in it, with its categories; Rules (**Do this every time**) | yes | yes | yes: **⋯ › Import a File** on Transactions reads a CSV (its columns guessed and changeable) or an OFX/QFX on the device, as the computer's (`BankFile`, `BankImport`), each payee cleaned with its last category or its rule's, the ones already in skipped, offline too; a row that plainly pays a planned payment linked to it (changeable on the row), and a category guessed from the company, its words or the file's own Category column, or a move to or from the household's own account (`BankGuess`). rows brought in before fixed (CREDIT or DEBIT ones given their payee, the bank's own words a clearer name, no category the one guessed). **⋯ › Rules** lists them to change or remove, and **Always do this for…** on a changed transaction makes one, changing the ones already in too (`PayeeRules`; saved while the Homelab answers, as they change the plan for every device) | yes, as the iPhone | `SaveFinancesLedger` |
| From the bank: your own banks through SimpleFIN Bridge (a setup code; each account matched once, brought in as a bank's file is, its balance the bank's) | yes | on purpose: the access link stays on the computer | on purpose (and on hold) | on purpose | `FinancesConnectBank` (host only) |
| **Connect a bank**: sign in on Plaid's own page, then say which account is which (ISSUE-0275) | yes, with Plaid's keys, a SimpleFIN code and Disconnect | yes, for one that may change Finances; it gets the page's address, never a key or a token | on purpose | on purpose | `FinancesBank`, `FinancesPlaidSignIn`, `FinancesPlaidCheck`, `FinancesReadBank` |
| **Sync now**: the homelab reads its connected banks at once, as its daily read does, and says how many came in | in From the bank | yes, on Transactions and on Accounts' **Bank Sync** line, for one that may change Finances; it gets counts, never a link or a key | on purpose | on purpose | `FinancesSync` |
| Budgets' Everything else (this month's spending no budget covers, its categories a click away), budgets made from what was spent (**From what was spent**: each spending group's average month lately), rollover adding up from the month it was turned on | yes: on Budgets, and Budgets' form | yes, on Budgets | yes: **Everything Else** under the budgets, its categories a tap away and each category's transactions another; *Add a Budget* lists **From what was spent** a group at a time, and rolls over from the month it's added | as the iPhone | `Finances`, `SaveFinances` |
| To review: what a bank's file brings in waits to be looked over; **OK** takes its category, another picked fixes it, **Always for this payee** makes a Rule, **All look right** | yes: on Transactions, and a few on the Dashboard | yes, on Transactions | yes: they have the new ones' dot on Transactions and wait in **Review**; **Reviewed**, **Mark All Reviewed** or another category takes them off everyone's list, with Undo (Face ID), also away from home; **Always do this for "…"** in the form | yes, as the iPhone | `SaveFinancesLedger`, `SaveFinances` |
| Import from Firefly III, Ghostfolio or Wallos | yes | on purpose: the computer asks those apps | on purpose | on purpose | |
| Real logos from each company's website | yes | on purpose: the computer asks the website, a phone has nothing to ask with | on purpose | on purpose | |
| The household's own pictures for a logo (picked, or got from a website), drawn first | yes | yes | yes (before Nov 12 a letter or an icon: the app never read them) | yes | `Finances` (the plan's `logos`) |
| Investments: the card, Sync now, Add a holding | yes | yes (Finances to change) | yes, Face ID | yes | `FinancesReadInvestments`, `FinancesFindSymbol`, `FinancesAddInvestment` |
| Investments: a holding's buys and sales, Change, Delete | yes | yes (Finances to change) | yes: **Buys and Sales** on a holding's page, each opening Change (shares, what was paid, the day) and Delete (asked first), Face ID first, Ghostfolio read again after | yes, as the iPhone | `FinancesInvestmentTrades`, `FinancesChangeInvestment`, `FinancesDeleteInvestment` |
| Investments' Watchlist: tickers followed without owning them, priced at each read, never in the worth; Follow a ticker, Unfollow | yes | yes (Finances to change); a look-only phone sees the list | yes: Follow a Ticker, Face ID; Unfollow from its menu | yes | `FinancesFollow`, `FinancesFindSymbol`, `SaveFinances` |
| Track from: one day the charts, totals and net worth start (transactions before it kept and listed, never counted); net worth before the first balance worked back through the transactions, dashed, each account's way back said, checking under nothing warned | yes: Net worth › Track from, `Ledger.from`, `worthBack` (`View.WorthEstimated`, `WorthBack`) | yes: the charts count from it; the setting is the computer's | yes: Spending, Cash Flow, Month in Review and Money Flow count from it (`FinanceLedger.counted`, `tracked`), and the net worth line is dashed before the first balance (`worthEstimated`); **Track From** on Accounts sets it (Face ID, offline too: `FinanceChange.trackFrom`), and Transactions marks the months before it *Not counted* | yes, as the iPhone | `Finances`, `FinancesLedger` |
| The money flow (Sankey), the Dashboard's prompts (a subscription's new price, a bill's average, a bill not seen: on the web, *Recurring*, each one's **Add** and **Skip**) | yes | yes | yes: **Money Flow** on Cash Flow, a month from the ledger or a typical month from the plan (`FinanceFlow`, flowData.ts's), its last column listed under each box; **Worth a Look** on Finances' home with Update the Plan, Use the average, Keep (kept on this phone as HMACs only, `PromptsKept`) and Find It in Transactions (`FinancePrompts`); tapping a box shows what's behind it under the chart, as the computer's (its transactions, each opening its page, or the planned payments and pay; on an iPhone the boxes it leads on to, to pick: `FinanceFlow.behind`, `next`) | yes, the flow's four columns drawn | `Finances`, `FinancesLedger` |
| The calendar (the days ahead and behind, a month in all, add on a day) | yes | yes | yes: Finances › **Calendar** (`FinanceCalendar`, Calendar.tsx's `daysOf` and month in all): each day's paydays and payments as logos and checking at its end, outlined under the cushion, a year back of what was recorded and a year ahead of what's planned, the day picked and the month in all; on a day, **Add a Transaction** on today or a day before it and **Add a Payment** after it, as the computer's day card (`FinanceCalendar.adding`), and a recorded transaction opens its page, as on Transactions | yes, the day and the month in all beside the month | `Finances`, `FinancesLedger` |
| The calendar feed for a phone's calendar | yes | on purpose: it's made on the computer | on purpose | on purpose | |
| Export (the plan, the year as a spreadsheet, a month to print) | yes | yes, shared or downloaded, even look-only | yes: **⋯ › Export**, the year ahead as a spreadsheet, the plan as JSON, and this month or the next to print (a PDF of the computer's page), to the share sheet, even look-only and offline (`FinanceExport`, as exportData.ts; `PrintedPage`) | yes, as the iPhone | `Finances` |
| Finances' **demo** (a made-up household to try things on or show; held by the page, never saved) | yes | yes, for one that may change Finances | no | no | `FinancesDemo` |
| Pay's **Try a change** (a changed plan read forward against the year ahead, not saved) | yes | yes, for one that may change Finances; private Finances are read forward on the phone itself | on purpose (frozen) | on purpose (frozen) | `TryFinances` |
| Paychecks' **Forecast** (every account after each paycheck or at each month's end, with changes tried on it) | yes | yes, a paycheck's heading opening it | no | no | `Finances` (`Period.Accounts`, `MonthAhead.Accounts`), `TryFinances` |
| A loan read from its papers | yes | yes | yes: a loan on Loans opens its page: what's owed, its rate and each month, and where its papers are typed in the ring of payments made, what's paid down, the next payment split, who pays it each month, half paid and paid off, and **Every Payment** (`LoanPapers`, Loans.tsx's Papers); **Type In Its Papers…** there and on its account's page (what was borrowed, the rate, the first payment's day, each payment or the plan's into it, and the number of payments and finance charge if the papers say), what it owes today read from them as they're typed, as the computer's form (`LoanPapersEditor`, `LoanPapers.reading`), Face ID, offline too (`FinanceChange.loanPapers`) | yes, as the iPhone | `Finances` |
| The household's shared bills on a member's phone | — | yes | yes | yes | `FinancesShared` |

## Tidy Up

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| The Inbox: watched folders, Tidy up now, What I did today, Undo | yes | yes, on a device that may make changes, not a wall screen (the owner, Dec 10); Choose files…, Show in Finder, throwing a download away and every Undo say *Only on the Mac* (`companion.OnlyOnHost`, `companion.OnlyOnHostJobs`), and the Mac refuses them | on purpose for now | on purpose for now | `TidyUp`, `TidyRun`, `TidyStop` (`serve_library.go`) |
| Needs a look: It's a film…, It's an episode…, Look it up, Name these songs… | yes | yes, as the Inbox | on purpose for now | on purpose for now | |
| Music, Books, Films and Shows; where the libraries live; a Calibre library | yes | yes, as the Inbox: freeing the space, removing duplicates and deleting the backup are *Only on the Mac* | on purpose | on purpose | `TidyReview`, `TidyDrives` |
| Comics: Add a Comic Vine key, Check against Comic Vine, File, Undo | yes | yes, as the Inbox: Check runs from there; File and its Undo are *Only on the Mac* (`companion.OnlyOnHostJobs`) | on purpose | on purpose | `TidyUp`, `TidyRun` |
| Library to look at: the libraries, what came lately, the drive, each library's items (found, sorted, by genre), an item's page and the app that opens it | yes | yes | yes, not on a member's phone (its own, below) | yes, as the iPhone | `TidyUp`, `TidyNewest`, `TidyItems`, `TidyItem`, `TidyItemCovers` |
| A household member's own Homelab: their apps in their order, their colour, look and first page, kept on the homelab for each of their phones; a restart for an app of theirs that isn't working; the Library to browse | — (Settings › People adds them and shows the code for their phone) | yes | gap | gap | `MyHome`, `SaveMyHome`, `RestartMine`, `MyLibrary`, `MyNewest`, `MyItems`, `MyItem`, `MyCovers` |
| `homelab media` from a terminal | yes, on every system ([Host](<Host.md>)) | — | — | — | |

## Setup

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| What the machine runs (system, runtime, version) | yes | yes, on Settings' This machine card | yes | yes | `Host` |
| The checklist, **Do the N I can do for you** | yes ([Host](<Host.md#setting-up>)) | on purpose: setup is the computer's | partly: Look for problems → Fix these, and the checklist (the owner's yes, Nov 19): how many are done, what's left and what can wait, each step's why, and **Do the N I Can Do for You** for the steps the homelab does by itself (starting it, the scheduled jobs, Duplicati's jobs, AdGuard), after Face ID; a step that needs typing, a sign-in, a drive, a password or opens something to the outside says *On the computer* | partly, as the iPhone | `Homelab`, `Setup`, `RunSetupStep` |
| The runtime, Ollama, Kopia's drive | yes | on purpose: the computer's | on purpose | on purpose | |

## Settings

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| The homelab's settings (`.env`), by section, searchable | yes | yes: the everyday ones a phone may change (its clock, quiet hours, alerts, updates, Tidy Up's choices; never a secret, an app's folders, image or sign-in, or what it connects through: N52), saved with allowed changes; none on a wall screen | yes; the everyday ones change with allowed changes, behind Face ID | yes | `Settings`, `SaveSettings` |
| Secrets and the settings a phone connects through | yes | on purpose: changed on the computer only | on purpose | on purpose | |
| An app's Sign-in details (the ⚙): copy a password or key into the password manager, and its **Saved** tick | yes: the ⚙ on Status and each app's page | yes, from a device that may make changes, over https: the ⚙ on an app's page | yes: **Sign-in Details** on each app's page, with a dot while one isn't ticked Saved; the rows by label, never a value; Copy and the tick on a phone that can make changes, over https, Face ID before each copy, onto this device's clipboard only (not Universal Clipboard) for 90 seconds, never shown; each copy in the app's history on the computer; none on a member's phone or a wall screen | yes, as the iPhone | `SignInDetails`, `CopySignIn`, `MarkSignInSaved` |
| Pocket ID with no passkey: Open goes where the first account is made while nobody has one; **No passkey?** on its page signs its admin in once | yes | Open: yes. **No passkey?**: no, on purpose, it's a way in | Open: yes. **No passkey?**: no, on purpose | yes, as the iPhone | `Status` (`start`); `WayIntoPocketID` is on the computer only |
| Phones: pair, look only or changes, Finances level, For a day/week/month, remove | yes | yes, from a device that may make changes: Settings › Devices | partly: This Device (how it paired, Unpair here), and Settings › Devices (the owner's yes, Nov 19): every other paired phone and iPad, whose, what it may do now and when it was last seen, and only less from there (Looks Only from Now, less of Finances, Remove This Phone, each after Face ID; on a phone that can make changes, not a member's or a wall screen); pairing a phone or giving one more stays on the computer's, on purpose | partly, as the iPhone | `Phones`, `LowerPhone` |
| People in the household, and what's shared with them | yes | yes, from a device that may make changes: Settings › People | on purpose | on purpose | |
| Devices on your tailnet | yes | yes, in Settings › Devices | on purpose | on purpose | |
| Quiet hours | yes | yes, as a setting | yes, as a setting | yes | |
| Settings in the redesign's order: Household (phones), then Automatic Care (nightly updates, restart, undo, quiet hours, alerts) | yes: Settings › General | yes: Settings › General, the app's list beside it (a pop-up of pages on a phone) | yes | yes | `SaveSettings`, `SetUpdatesPaused` |
| The lock (Face ID), the widget's switch, **Alerts From** | — | — | yes | yes | |
| **Lock After**: how long the app may be away before Face ID again (Right Away, 1, 5 or 15 minutes) | — | — | yes, 5 minutes unless changed (a change still asks; the screen locking locks it) | yes | |
| Appearance, start at login, the menu bar or tray | yes ([Host](<Host.md>)) | on purpose: the phone's own | on purpose | on purpose | |
| Update Homelab Wizard | yes | on purpose: no release notes for a phone yet | on purpose | on purpose | |
| Uninstall | yes | on purpose | on purpose | on purpose | |

## Choose apps

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| Choose stacks, suggestions from what you use, two apps that do the same job, install | yes ([Host](<Host.md#setting-up>)) | yes, from a device that may make changes: Home's categories and All apps, each with Install | partly: a category's **Add to** apps each open a page with what comes with it, the settings it needs, its warning and **Install** (Face ID, allowed changes), followed step by step and run to its end on the computer even if the phone goes; one app at a time, no stacks | yes, as the iPhone | `Plan`, `Install` |
| A sheet for the fridge (each person's apps, printed) | yes | yes, from a device that may make changes: it opens in the browser, to print there | on purpose | on purpose | |
| Connect apps: each link as it is made, Seerr signed in once, a link's fix | yes | yes (allowed changes) | yes: Setup's **Connect Apps** (Face ID, allowed changes) | yes, as the iPhone | `Wire`, `WireSeerr`, `FixQbitPassword`, `SaveSettings` |

## Alerts

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| Alerts on the phone (ntfy) | — | the ntfy app, on any phone | the ntfy app, or this app while it's open (**Alerts From**) | the same | `AlertLog` |
| Alerts on the computer's screen | yes (`DESKTOP_ALERTS`) | — | — | — | |
| Buttons on alerts (Restart, Show Logs, Start) | — | on purpose: they open the iPhone app | yes: the app's page with the action waiting for a tap and Face ID | yes: the same, in the split view | |
| Quiet hours, the memory alert, the weekly integrity check | yes, set on the computer, for every phone | yes | yes | yes | |
| Alerts while the phone is locked | — | yes, on each device that turns them on in Settings › Alerts (an iPhone or iPad from its Home Screen icon); the ntfy app too | the ntfy app (push from this app needs the paid Apple program) | the same | `Push`, `SetPush` |

## Links, widgets and Siri

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| Links into the app (`homelab://app/<id>`, `homelab://finances/<page>`, `?do=restart`) | — | on purpose: a web page has its own address | yes; a link never changes anything by itself | yes: the split view follows them as the iPhone's tabs do (`IntentInbox.outcome`, `landing`) | |
| A widget | the menu bar or tray | on purpose: add it to the Home Screen as a web app | yes, the Home Screen and the Lock Screen (with `HOMELAB_WIDGET`): health, and a money widget in words only (*On track until Nov 19*, *Next bill tomorrow*, never an amount: `MoneyLine`), each off until turned on, and the two side by side in a medium one | yes | |
| Siri and Shortcuts (is everything running, am I on track, start, stop, restart, open an app) | — | on purpose | yes (*Am I on track?* says the money widget's words, never an amount, `CheckMoneyIntent`) | yes | |

## Keyboard and moving around

| Feature | Computer | Phone's page | iPhone | iPad | Phone calls |
|---|---|---|---|---|---|
| A screen's key (⌘2 to ⌘6, Ctrl on Windows and Linux) | yes | yes, on an iPad or in a browser, for the screens it has | on purpose: tabs | yes | |
| Finances' pages and Import from the keyboard | no: its tabs and Import button, with no keys of their own | on purpose: no keyboard | on purpose | yes: the Finances menu, ⌥⌘1 to ⌥⌘9 for its pages (as a link opens them), ⇧⌘I for Import a File on Transactions | |
| Type a command (⌘K) and the sheet of shortcuts (?) | yes | yes, on an iPad or in a browser; what changes something only from a device that may make changes | on purpose | partly: ⌘K opens the palette (`CommandPaletteView`, `Palette.commands` as commands.ts), with screens, Finances' pages, each app's Open, Restart, Start, Stop (asked twice) and Logs, each group's, Back Up Now, Show or Hide Amounts, Import a File and Add a Transaction; no sheet of shortcuts (holding ⌘ shows the menus' own) | |
| Pointer hover on rows and cards | yes | yes, with a pointer | on purpose | yes: a list's rows, and every card and round action (`PressableButtonStyle`) | |
| A window of any size (resized, beside another) | yes | yes | — | yes: Stage Manager and Split View; three columns only where they fit (`startsWithSidebar`), the iPhone's tabs when narrow, keeping the screen and the app open across (`placeKey`, `phoneStatusPath`) | |
| Back and Forward between screens and their tabs (⌘[ ⌘], mouse buttons, a swipe; Finances' and Tidy Up's tabs are steps too) | yes | yes, with the browser's own Back and Forward | yes, the system's Back | yes | |
| A lock of its own: Face ID as it opens, after it was left, and before a change | on purpose: the computer's own lock | yes: Settings › Devices, over https | yes | yes | `/api/lock` |
| The sidebar's rows in your own order, some hidden, on the left or the right; the calculator (=) | yes | yes, on an iPad or in a browser, kept on that device | on purpose: tabs | the system's sidebar | |
| Right-click the sidebar for a screen's own menu | yes ([Host](<Host.md>): the Mac's menus differ) | yes, on an iPad or in a browser | on purpose | partly: a right-click menu on an app's row | |
| Remember where you were on each screen | yes | yes | yes | yes | |

## Gaps

The cells marked *gap*, gathered, each with what closing it takes (S a few hours, M a day or two, L more):

1. ~~**iPad and Mac app: links into the app** (and with them, buttons on alerts).~~ **Closed (#604):** the split view reads `IntentInbox` as the iPhone's tabs do, through the same `IntentInbox.outcome` and `landing`.
2. ~~**iPad and Mac app: What was done.**~~ **Closed (#606):** an app's page beside Status's list has its own navigation stack, so More About, Recently Done and Everything That Was Done open in it.
3. ~~**Every alert: Snooze… on an open alert**~~ **Closed:** on every device, for an alert whose watchdog check still fails (`snoozable`), with the Watchdog card's own Snooze….
4. ~~**iPad and Mac app: Every alert from the split view's list.**~~ **Closed (#606):** **Every Alert** opens in the detail column, in the app's place (`DashboardViewModel.openAlertLog`), until an app or another screen is picked.
5. ~~**iPhone Finances: what the computer's Finances does that the app didn't.**~~ **Closed, Nov 15:** a payment, a goal, Select together, a running balance, Change or Delete a buy, Export (with a month to print), importing a bank's file (links, guesses, fixes) and Rules.
6. ~~**The phone's page: Settings and Setup's facts**~~ **Closed:** Settings on the phone's page lists the settings a phone may change (`phoneSettings`), saved where it may make changes, with This machine's facts; none on a wall screen.
7. ~~**Memory and processor, disk per app, Explain these logs** on every phone.~~ **Closed in the app, Nov 15:** the `usage` and `storage` cards come to the phone through `StatusBoard` (the storage card without whose photos take what), and `ExplainLogs` is a phone call. The phone's page has them too.
8. ~~**The Mac app's Dock badge and menu bar item.**~~ **Dropped:** the Mac version of the Homelab app was removed (Nov 12, 2026); on a Mac, Homelab Wizard is the way in, with its own menu bar item.
9. ~~**A command palette on the iPad.**~~ **Closed, Nov 15:** ⌘K, as the computer's. (With it, the iPad's wide layout: pages open on the right beside a screen's list, and Backups across the whole width in two columns.)

Choose apps stays on the computer for now, on purpose. Tidy Up is on the web page where a device may make changes (the owner, Dec 10), with what removes media and every Undo left to someone at the Mac.
