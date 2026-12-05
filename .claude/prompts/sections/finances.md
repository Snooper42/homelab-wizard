# Finances: the section's log

The current section (`CLAUDE.md`, *Section focus*), after Library (the owner's beautify handoff, Nov 29: "Pick up & complete the Finances audit"). Its scope freeze lifts while it is current. Screens, in the order they are audited: the sidebar's accounts, Dashboard, Transactions, Budgets, Recurring, Paychecks, Calendar, Net worth, Collection, Reports, each in light and dark.

## Vision

Finances answers one question first: **what's left after this paycheck's bills, and is anything about to go wrong?** Everything else (where the money went, net worth, the accounts) is one click under it, never in the way. It reads like a calm bank statement written by someone who knows the household: whole names (*Everyday Checking*, never *Chase …*), figures that agree wherever they appear, plain sentence-case words, and nothing that leaves the house. On a good day it says so in a glance; on a bad day (a bill that will overdraw checking, an account a month out of date) it says which, and the one thing to do.

*(Drafted Nov 29; the owner corrects it here.)*

## Findings

| # | Screen | Severity | What | Status |
|---|---|---|---|---|
| F1 | The sidebar's accounts | UX | Long names were cut to *Chase …*, *BofA S…*, *Credit ca…*, with the accounts 22px in under their group. Names and groups take two lines at most, whole; the accounts sit 11px in. | Done |
| F2 | Transactions | UX | The filters wrapped into a ragged second row (*Every month* and *In and out* alone and wide at 1024px). The search has the top row, with *Show all* at its end; the pickers share the next row in equal widths at every window width (two to a row on a phone). | Done |
| F3 | Net worth | Look | *Track From Then* and *Count Everything* in Title Case. Sentence case. | Done |
| F4 | Reports, an account's page, Investments, Collection | Look | The balance charts' axes said *$4.00k*, *$3.00k* where Calendar's and Net worth's say *$4k*. One axis style. | Done |
| F5 | Recurring | Look | *Where it goes* headed *−$5,264.76* over *Spent in a typical month*, a double negative beside the donut's *$5,265 a month*. The headline is *$5,264.76*. | Done |
| F6 | Paychecks | — | The account tiles' balances line up even where a name takes two lines (each name keeps two lines). | Looked at |
| F7 | Collection, empty | — | Two *Add a card* buttons (the top bar's and the card's own). The card's is the only one on a phone, so it stays. | No change |
| F8 | Dashboard, Budgets, Calendar (light and dark) | — | Nothing cut off and no contrast problem in the pictures; the preview's accessibility pass (axe, in CI's app smoke) checks every Finances screen in both themes. | Looked at |
| F9 | Add a transaction | UX | Ten fields at once for one coffee (payee, amount, day, account, category, planned payment, note, tags, logo, split), and no way in from the keyboard. Quick add: who and how much, the rest guessed on one line (the payee's last category and now its last account, today), More details for the rest, Enter saves, N opens it. | Done |
| F10 | An account's page | Feature | Reached only from Net worth (its crumb says so): a balance chart and the last 8 transactions; no register with a running balance, nothing coming up from it, no card's due date or statement balance. An Accounts tab (grouped, updated when, a 90-day line), the page under it with a register and the balance after each, Coming up, and a card's Due. | Done |
| F11 | Transactions | Feature | Imported transactions land with nothing to look over; categories learn (the payee's last, Rules) but nothing asks. A *To review* inbox. | MERGED (To review on Transactions and the Dashboard) |
| F12 | Net worth, Recurring, Reports | UX | Repeats itself: Money flow on Recurring and Reports, a typical month three times; Net worth is ~4,600px (investments, owned and owed, loans, goals, independence, the paycheck table). | MERGED (part 4: Investments and Goals screens, Net worth 4,600 to 2,421px) |
| F13 | Budgets | Feature | Three budgets, nothing rolls over, no line for what no budget covers, none made from what was spent. Rollover adds up from the day it was turned on (it carried last time's only), **Everything else** under the budgets, **From what was spent** in Budgets' form. | MERGED (part 5) |
| F14 | The sidebar's accounts, Dashboard's Coming up | Look | *Mortgag / e* broken mid-word and *2022 Toyota…* cut (F1 back); Coming up's dates wrap (*In 2 days, Sun, Nov / 1*). | Done (Dec 4): the Mac's bigger menu buttons reached the balances (14px, more padding); now kept to their own size, words never broken inside; a day's spaces don't break |
| F15 | Every logo of one's own | Look | The owner, Dec 4: some logos show "a mini square that looks low res and ugly". A solid square tile (Logo.dev's, a site's phone icon) was drawn at 70% with square corners inside a white circle; a site's 16 px favicon was blown up to 96. | Done (Dec 4): a tile fills its circle (`logoShape.ts`, `.fmark.own.full`); one on clear or white stays inset; Get the real logo refuses an icon under 48 px |

## Where it stands (Nov 29)

**Audited:** every screen above, in light and dark. **Owed:** the owner's Mac check (`owner.md`), with Home's and Library's.

## Feature ideas

- **Effortless entry, and depth (the owner, Dec 3):** adding a transaction less cumbersome; native-feeling finance features of the depth of the best finance apps. Plan in `lane-b.md`, queue task 2; audit F9 to F14.

## Look suggestions

## Approved

## Rejected

## Done

- F1 to F5 (the beautify handoff's PR 2).
- F9, quick add (#1054).
- F10, Accounts (#1058).
- F14, the sidebar's whole names and Coming up's dates (Dec 4).
- F15, logos that are square tiles fill their circle (Dec 4).
- F11, To review (#1063).
- F12, the structure tidied: Investments and Goals screens of their own, Net worth about net worth, Money flow and a typical month each in one place.
