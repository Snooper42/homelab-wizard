---
version: 0.68.0
---

# Private Finances

If you live in a household with a homelab, you can keep your own Finances private: only you can open them, on your own phone. Not even the person who runs the homelab can. This page says what that means, for you and for them.

## What it is

Everyone in Settings › People whose phone is theirs (Settings › Devices) already has Finances of their own on that phone: their accounts, bills, budgets, transactions and receipts, apart from the household's. Until they're private, the computer keeps them as ordinary files, and whoever runs it could open those files.

**Make them private…** (in Finances on your phone, in the Homelab app or on the phone's page) locks them on your phone before they reach the computer. From then on:

- The computer keeps one locked file for you, `finance.sealed`, and your receipts locked beside it. It can't open them. Neither can anyone at the computer, nor anything it runs.
- Your phone opens them, reads them forward with the computer's own Finances code built into the phone, and saves them locked again.
- What the household shares with you (`homelab person share`: bills, subscriptions, budgets) still shows, as before. It's the household's money, not yours alone, so it isn't locked.

## Private or not

Pair your phone with your own code from Settings › People (or `homelab phone pair --person`), and Finances are locked from the first day: the phone asks you to make them private before anything is saved. If you lose your Face ID and your recovery code, nobody can open them again.

A phone paired before that starts out *not* private: the homelab can read your Finances, so it can remind you of a bill (`homelab notify person <name>`, to a topic only your phone reads). Nobody else's phone or page can open them either way. Once they're private, only your phone can read them, and what the homelab does for you stops (below).

## How you open them

- **Your recovery code:** 16 words, shown once when you turn privacy on. Write them down; you type two of them back. The code opens your Finances anywhere, a new phone included.
- **Face ID:**
  - On the phone's page, a passkey made for them. It works at the address it was made on; another address (the homelab reached a different way) asks for the code instead.
  - In the Homelab app, Face ID opens them on any device where you opened them once with your passphrase or code. The key is then kept in that device's Keychain behind Face ID: never synced, never backed up, gone when the phone is unpaired. (The app can't use the page's passkey: that needs Apple's servers to reach the homelab's own address, and a homelab at home isn't on the internet.)
- **A passphrase** (12 characters or more), where Face ID's passkey can't lock them, and always when you turn privacy on in the app.

They lock again when you leave Finances, after 5 minutes untouched, and when the page is hidden or the app goes to the background.

## Away from home

Your phone keeps the locked copy it last read (only ever locked, never your key). With no signal, Face ID, your passphrase or your code still opens them. A change you make then waits on your phone, locked, and goes to the homelab by itself once it answers. If another of your devices changed them meanwhile, the phone says so plainly and shows the newest; the change made away isn't kept, and you make it again.

## If you lose them

- **Your phone:** remove it on the computer (Settings › Devices) as usual. Your Finances stay locked. Pair your new phone and open them with your recovery code (or, in the app, your passphrase).
- **Your recovery code, your passphrase and your passkey, all of them:** no one can open your private Finances, ever. The app and the page say so before you turn privacy on.

## What the person who runs the homelab can and can't do

- **Can't:** open them, read them, or see any amount, account, payee or receipt of yours, on the computer, in a backup, a log or the record of who changed what.
- **Can see:** that you keep them private, and when they were last saved (Settings › People, and `homelab person list`).
- **Can delete them:** removing you from the household (`homelab person remove`) asks whether to keep your Finances, and keeps them unless told otherwise (`--delete-finances`). Deleting them can't be undone.
- **No longer does for you:** the nightly Finances reminders, the Finances calendar feed, and the money card on a wall screen. The computer can't read your Finances to make them. The Homelab app on your phone gives you the same reminders itself (a bill due tomorrow, a paycheck that leaves checking under your cushion, a yearly renewal, balances not updated for weeks), worked out on your phone with the computer's own code each time you open your Finances, and planned two weeks ahead.

## The phone's page has one limit

The phone's page is served by the homelab computer. Someone who changed the homelab's own code could make the page send them your key the next time you open your Finances there. The Homelab app is installed on your phone once, not sent by the computer each time, so a change to the homelab can't reach into it: it's the stronger home for private Finances. It isn't in the App Store yet, so there you trust whoever built it and put it on your phone. The page says this where you turn privacy on.

## Turning it off

**Turn privacy off…** (on your phone, once you confirm) keeps your Finances plain on the homelab again, receipts included. The locked file and your recovery code stop mattering; whoever runs the computer could read your Finances again.

## Backups

Your locked file is in the nightly backup of the homelab's records (the encrypted Homelab Secrets job), as the rest of `data/members/` is. The copies of your plain Finances from before you turned privacy on stay in the older off-site backups until they age out, up to 12 months. Those backups are encrypted, but whoever runs the homelab has their passphrase. The surest way is to turn privacy on before you type anything in.

## For the curious

How it's built: a random key locks your Finances with AES-256-GCM on your phone; that key is itself locked by your recovery code (stretched with scrypt) and by your passkey or passphrase. The computer stores only what's locked (`internal/finance/sealed.go`) and checks its shape and size, never what's in it. The security review is in [Security](<Security.md>).
