# Library: the section's log

The current section (`CLAUDE.md`, *Section focus*), after Home (the owner, Nov 29: "continue onward. i can't hardware test rn": Home's Mac check stays owed in `owner.md`). Screens, in the order they are audited: Overview, Music, Movies, TV, Books, Audiobooks, then Folders and when…, Needs a look, and a job running.

## Vision

Library keeps the household's own media tidy without anyone having to think about it: downloads land in the right place with the right names, the libraries stay lean, and the apps that play them (Navidrome, Jellyfin, Calibre-Web, Audiobookshelf) always find them. Opening it answers **what needs my OK, and how is each library doing?** On a good day it says *everything's tidy* and shows what it did; on a bad day (a drive unplugged, a folder moved, a tool missing) it says exactly which, and the one thing to click. It never throws anything away without asking, and it never shouts about things that aren't the library's (an app's health is Home's).

*(Drafted Nov 29; the owner corrects it here.)*

## Findings

| # | Screen | Severity | What | Status |
|---|---|---|---|---|
| L1 | Every tab | UX | A red *Mealie: Stopped · Open Home* across Library's top: an app's health on the media screens, and red for a stopped app. Hidden on Library as on Finances; on the screens that keep it, stopped apps alone are amber. | Done |
| L2 | Overview | Look | *What I did today* was a full-width card of *Nothing yet today* above everything. On a quiet day it comes after *Needs your OK*. | Done |
| L3 | Overview, a library's tab, the shelf | Bug | A library whose folder was gone from a drive that was plugged in said *its drive isn't plugged in*, beside the drive's card saying it was, with nothing to click. It says *its folder isn't there … though its drive is plugged in* with **Choose another…**; one whose drive is unplugged says its drive. Neither counts among the things that need your OK. | Done |
| L4 | Every tab | UX | The screens still said *Tidy Up* (*Let Tidy Up file what Radarr downloads*, *Tidy Up couldn't place these*). Reworded without it. Alerts, the command line and the media tools too (Settings › Tidy Up was the old name of Settings › Library). Tdarr's own libraries keep their names (*Tidy Up · Movies*, *Tidy Up · TV*): they're on the owner's Tdarr, and renaming them would lose them. | Done |
| L5 | A library's tab, folder gone | Look | Below its notice, *Can be tidier* and *Recently done* are two cards of nothing (*Plug in its drive…*, *Nothing yet*). Shown only when they hold something. | Done |
| L6 | Folders and when… | — | Two watched folders named *Downloads* and *downloads*: the preview's own data; their paths tell them apart. | No change |
| L7 | Folders and when… | Look | *More in Settings…* was a bar across the whole card, the only button on the page drawn so. | Done |
| L8 | Overview | Look | With something to look at but nothing filed today, an empty *What I did today* took two thirds of the top beside *Needs a look*. *Needs a look* has the top to itself; the empty card waits below *Needs your OK*. | Done |
| L9 | A job running | — | Its card leads the tab with its step, a bar, what it's on, and Stop; every other button waits. Nothing to change. | Looked at |
| L10 | Books | Look | Two main buttons: *Next up · Look…* opened the review that was already open below, beside its *Apply to 2 books…*. With the review open, *Look…* is quiet. | Done |
| L11 | Music | UX | Against *Say little* (Dec 3): each row under *Can be tidier* had a sentence of how it works under its name (*A full scan, and the old paths it still lists removed*, *Navidrome fills them by itself as music is added*), and *Lyrics* a line of six counts that wrapped at 1024 and repeated *Next up* and *With lyrics*. A row is its name, a state in a word or two, its button; the how is behind ⓘ beside the name; *Lyrics* says *Checked 5 hours ago*, its counts behind ⓘ. | Done |
| L12 | Music | — | *Tidy Navidrome after the swap* beside *Navidrome tidied* in *Recently done*: the preview's own data (its record has no `navidrome-cleanup` run); the app offers it only until that run is recorded. | No change |
| L13 | Books | UX | *Genres* not yet counted was a sentence (*See how your books split by genre: each book's first tag in Calibre. Counting only reads Calibre's database.*) in a tall card; and an empty *Recently done* (*Nothing yet.*) took a card. | Done |
| L14 | Audiobooks | UX | Folder not found: one long sentence (*… could not be found, though its drive is plugged in: moved or renamed? Nothing here runs until it is found.*). The same notice on every tab, and on Overview's row. Now *Audiobooks: folder not found* (or *drive not plugged in*), the folder under it, the why behind ⓘ; the tiles say *Folder not found* / *Drive not plugged in*. | Done |
| L15 | Overview | Look | An empty *What I did today*, waiting below *Needs your OK* (L8), touched it: no gap between the two boards. | Done |

## Where it stands (Nov 29)

**Audited:** Overview, Music, Movies, TV, Books, Audiobooks, Folders and when…, Needs a look, a job running. **Owed:** the owner's Mac check (`owner.md`, *Check Library On Your Mac*), not blocking, as Home's.

## Feature ideas

## Look suggestions

## Approved

- **Every look suggestion in this log (the owner, Nov 28, for Home: "yeah just do them. make the call"; carried to Library).**
- **Tdarr without its page (the owner, Dec 2: "i actually just don't understand how to use tdarr"):** on Movies and TV, Library accepts what Tdarr has staged by itself (one at a time, a *Copy failed* retried later, never all at once: 191 at once failed on the owner's drive), a shrinking card in plain words (how many left, the one it's on, roughly when done), and a gentle or fast choice in place of Tdarr's worker numbers.

- **Drop-and-fix, Audiobooks first (the owner, Dec 3):** Library as the one place to run a large messy library; a drop shows its plan, then one confirm; progress in plain sentences per item. `lane-b.md`, queue task 2.

## Rejected

## Done

| Item | Pull request |
|---|---|
| L1 to L5 (L4 on screen) | #995 |
| L4: alerts, the command line, the media tools | #996 |
| L7, L8 | #996 |
| L10 | Library's last audit PR |
| Tdarr without its page: accepting what Tdarr staged | #1032 |
| Tdarr without its page: the Shrinking card | #1035 |
| Tdarr without its page: gentle or fast | #1038 |
| L11 (Music says little) | #1040 |
| L13 (Books says little) | #1041 |
| L14, L15 | Audiobooks' PR |
