---
version: 0.68.0
---

# Bank sync: the choices

Researched Dec 4, 2026. SimpleFIN Bridge was chosen first, with Plaid's free Trial beside it for a bank SimpleFIN can't read (*Plaid*, below). **Built:** Finances › Accounts › **Bank Sync** (or Transactions › **From the bank**), off until a bank is connected; a setup code and Plaid's keys are typed in on the computer only (`Decisions.md`), then read by itself once a day (*The daily read*, below).

Every choice below means an outside service reads the bank. None of them can be self-hosted for US banks: the banks only hand data to registered aggregators, so the homelab can at most hold the read-only key and do the rest at home.

## Side by side

| | SimpleFIN Bridge | Teller | Plaid (Trial) | Lunch Flow |
|---|---|---|---|---|
| **Cost** | $15 a year (or $1.50 a month), plus tax | Free for up to 100 bank connections | Free for up to 10 bank connections; after that, priced per account per month, shown only once approved | $34.99 a year for 2 banks, $10 each more |
| **Who signs up** | The person, at simplefin.org, with a card | The person, as a developer, with a certificate file to keep | The person, as a developer team, with an application Plaid approves | The person, at lunchflow.app |
| **Banks** | US and Canada, through MX | US only, big banks well, small credit unions less | US and Canada, the widest | US, Europe and more (it says 25,000) |
| **What it sees** | Accounts, balances, transactions | The same, and can see account numbers | The same, and more products (investments, loans) if asked | Accounts, balances, transactions |
| **Who else sees it** | MX, which logs in to the bank | Teller only | Plaid only | Its own aggregators |
| **Read-only** | Yes, by its protocol | Yes for what we'd ask | Yes for what we'd ask | Yes |
| **How fresh** | Once a day, the last 90 days | On request | Several times a day | Not stated |
| **How it reaches the homelab** | A one-time setup code the homelab swaps for an access link, kept as a secret | A certificate and an access token per bank, kept as secrets | Keys, a sign-in widget to host, and a token per bank | An API key (or a SimpleFIN-style code) |
| **Work to build** | Least: one plain web call | More: client certificate, a bank sign-in page | Most: a hosted sign-in widget, Plaid's review | Little, but it's a paid middleman for the others |

## What each one means for the household

- **SimpleFIN Bridge:** the cheapest and simplest, and made for apps like this one (Actual Budget and others use it). The bank password goes to SimpleFIN's partner MX, never to the homelab. The homelab keeps only a read-only access link. Data is a day behind. Each person turns on their own; one person's link never sees another's banks.
- **Teller:** free for a household, and no MX in the middle, but it's a developer service: the person signs up as a developer, keeps a certificate file safe, and the homelab hosts the bank sign-in. Fewer small banks.
- **Plaid:** the widest coverage and the freshest data. Its Trial plan (new teams since Apr 15, 2026, US and Canada) is free with no end date found, for **10 bank logins ever**: removing one doesn't free its slot, so re-adding or switching banks uses one up. It includes Transactions and Balance. The sign-in is on Plaid's own page (its *Hosted Link*), so the homelab hosts none and needs no public address. Leaving the Trial for a paid plan can't be undone.
- **Lunch Flow:** wraps the others, costs twice what SimpleFIN does, and adds one more company that sees the money. Worth it only for a bank SimpleFIN can't reach.

## Decided

- **Both, SimpleFIN first**: SimpleFIN is built now; Plaid's Trial is there for a bank SimpleFIN can't read.
- **SimpleFIN Bridge, off by default.** Paste a setup code once in Finances › Transactions › **From the bank**, on the computer. Each read brings transactions and balances in through the same path a bank file takes (duplicates skipped, rules applied, matched to planned bills). *Turn off* forgets the link.
- **No watched folder.** Bank files stay imported by hand from Transactions, with the duplicate check the import already has (`importData.ts`).
- `Decisions.md` and `Security.md` describe the bank connection and its new host.

## The daily read

Once a bank is connected, and at least one account was brought in by hand (which matches it to the bank's), the computer reads it by itself every day (`internal/banksync`):

- **When:** a random minute between 5 and 8 in the morning, or as soon as the computer is awake after it. One that fails is tried again every 2 hours, 4 times, then the next day. Never more than 20 reads in 24 hours, by hand ones included: SimpleFIN turns a link off past 24.
- **What comes in:** each matched account's transactions from 5 days before its newest one, waiting under *To review*, with your rules, names and categories. One in already (by the bank's ID, or typed in or from a file) isn't brought in twice, and one you deleted stays deleted.
- **Balances** are set to the bank's when the bank's is of a later day than yours.
- **Left alone:** accounts not matched, in another currency than the bank says, loans read from their papers, the balance of accounts with holdings, and private Finances a phone encrypted.
- **Alerts:** one when SimpleFIN stops letting the homelab in (it asks nothing more until you connect again), and one when a bank has wanted a sign-in at simplefin.org two days running. No amounts, payees or accounts in either, nor in the log.

By hand: `homelab finances bank` says how many would come in, and `--apply` brings them in. `data/finance-bank.json` (0600) keeps when it read and the bank's transaction IDs, never an amount or the link. From a phone or another computer allowed to change Finances, **Sync now** in Transactions does this read at once: the homelab asks the bank, and the phone gets only how many came in.

**Pending charges** show at the top of Transactions and are never in the ledger: each read replaces them whole, and one that posts comes in then by itself, whatever ID or amount the bank gives it by then. A card's pending count in what it owes; one typed in already isn't shown twice.

## Plaid

Through `internal/plaid`. In the app: Finances › Accounts › **Connect a bank**. The keys are typed in once, on the computer; after that a bank is connected, or signed in to again, from there or from any device allowed to change Finances. Plaid's page opens in its own window, never inside the app, and the app is given only its address, good for one sign-in and half an hour. Then each of the bank's accounts is matched to one here, or added. Or from Terminal:

1. Make a Trial plan at dashboard.plaid.com and put its **production** keys in `.env`: `PLAID_CLIENT_ID` and `PLAID_SECRET`.
2. `./homelab finances plaid connect` prints the address of Plaid's sign-in page: open it and sign in to the bank there. The command waits up to 30 minutes; if it was stopped, run it again and it picks the sign-in up.
3. In Finances › Transactions › **From the bank**, bring each account in once. After that the daily read has it too.

- **Ten places, ever.** `./homelab finances plaid` says how many are used. A bank connected already isn't connected twice, and `reconnect` signs in to the same connection again, so neither takes another place. Each token is kept the moment it's given.
- **One account, one way in.** An account in Finances is matched to SimpleFIN's or Plaid's, never both: bringing it in from the other moves it there.
- **One that fails doesn't hold up the other.** What the others gave comes in, and the one that failed is tried again as above. Plaid's reads don't count toward SimpleFIN's 20.
- **Secrets:** the keys and tokens are in `.env` (0600) only. `data/finance-bank.json` keeps the banks' names.

*Not yet:* connecting from the app's window, and what loans and investments say.

## Sources

- SimpleFIN Bridge: [bridge site](https://beta-bridge.simplefin.org/), [protocol](https://www.simplefin.org/protocol.html); 90 days and once a day through MX from [Actual Budget's docs](https://actualbudget.org/docs/experimental/simplefin-sync).
- Teller: [teller.io](https://teller.io/), [API docs](https://teller.io/docs/api), [Rutter's Teller guide](https://docs.rutter.com/platforms/banking/teller).
- Plaid: [Hosted Link](https://plaid.com/docs/link/hosted-link/), [Transactions](https://plaid.com/docs/api/products/transactions/), [update mode](https://plaid.com/docs/link/update-mode/), [Pricing and billing](https://plaid.com/docs/account/billing/) (the Trial plan), [OAuth](https://plaid.com/docs/link/oauth/), [Sandbox](https://plaid.com/docs/sandbox/).
- Lunch Flow: [lunchflow.app](https://www.lunchflow.app/), [Firefly III's page](https://docs.firefly-iii.org/tutorials/data-importer/lunchflow/).
