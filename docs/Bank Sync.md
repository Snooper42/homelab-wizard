---
version: 0.17.0
---

# Bank sync: the choices

Researched Dec 4, 2026, for Finances (Lane B, queue task 2, part 6). **Nothing is connected yet.** The owner picked SimpleFIN Bridge first, for the owner only, with Plaid's free Trial later for a bank SimpleFIN can't read (*Decided*, below); until it is built, Finances takes transactions typed in or a bank's file, and nothing about the household's money leaves the Mac (`Decisions.md`).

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
| **Work to build** | Least: one plain web call, already planned (`handoff.md`, 2I) | More: client certificate, a bank sign-in page | Most: a hosted sign-in widget, Plaid's review | Little, but it's a paid middleman for the others |

## What each one means for the household

- **SimpleFIN Bridge:** the cheapest and simplest, and made for apps like this one (Actual Budget and others use it). The bank password goes to SimpleFIN's partner MX, never to the homelab. The homelab keeps only a read-only access link. Data is a day behind. Each person turns on their own; one person's link never sees another's banks.
- **Teller:** free for a household, and no MX in the middle, but it's a developer service: the person signs up as a developer, keeps a certificate file safe, and the homelab hosts the bank sign-in. Fewer small banks.
- **Plaid:** the widest coverage and the freshest data. Its Trial plan (new teams since Apr 15, 2026, US and Canada) is free with no end date found, for **10 bank logins ever**: removing one doesn't free its slot, so re-adding or switching banks uses one up. It includes Transactions and Balance. Banks that sign in through their own site (Chase and the like) need an HTTPS page on the homelab's domain registered with Plaid. Leaving the Trial for a paid plan can't be undone.
- **Lunch Flow:** wraps the others, costs twice what SimpleFIN does, and adds one more company that sees the money. Worth it only for a bank SimpleFIN can't reach.

## Decided (the owner, Dec 4, by pop-up)

- **Both, SimpleFIN first** (asked again Dec 4, once Plaid's Trial was read): SimpleFIN is built now; Plaid's Trial is added later only for a bank SimpleFIN can't read.
- **SimpleFIN Bridge, for the owner only, off by default.** The design already planned (`handoff.md`, 2I, part 2; `money-loop.md`, M1): paste a setup code once in Settings, transactions and balances come in each morning through the same path a bank file takes (duplicates skipped, rules applied, matched to planned bills), *Turn off* forgets the link.
- **No watched folder.** Bank files stay imported by hand from Transactions, with the duplicate check the import already has (`importData.ts`).
- When it's built: `Decisions.md`'s *no bank connection* is rewritten, and the new host is reviewed for security (`Security.md`).

## Sources

- SimpleFIN Bridge: [bridge site](https://beta-bridge.simplefin.org/), [protocol](https://www.simplefin.org/protocol.html); 90 days and once a day through MX from [Actual Budget's docs](https://actualbudget.org/docs/experimental/simplefin-sync).
- Teller: [teller.io](https://teller.io/), [API docs](https://teller.io/docs/api), [Rutter's Teller guide](https://docs.rutter.com/platforms/banking/teller).
- Plaid: [Pricing and billing](https://plaid.com/docs/account/billing/) (the Trial plan), [OAuth](https://plaid.com/docs/link/oauth/), [Sandbox](https://plaid.com/docs/sandbox/).
- Lunch Flow: [lunchflow.app](https://www.lunchflow.app/), [Firefly III's page](https://docs.firefly-iii.org/tutorials/data-importer/lunchflow/).
