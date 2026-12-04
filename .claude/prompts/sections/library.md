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
| L16 | Audiobooks, the inbox | Data | One loose audiobook part (an .mp3) dropped on Library, or swept from Downloads, merged **every audio file in its folder and below** into the book (a song, an album still downloading), sent them to the Trash, then sent **the folder itself** (Desktop, Downloads) to the Trash; the sweep then stopped. Found by the drop audit below; the owner, Dec 4: "Fix now!!!". A loose file is filed alone; a folder nobody dropped is never sent to the Trash. | Done |

## Audiobooks drop audit (Dec 4)

Lane A's 0b, the first step of Lane B's task 3. A messy collection (`tools/media/tests/test_audiobook_drops.py`), each case dropped on Audiobooks as `homelab media inbox organize audiobooks <paths> --apply` does, through the real inbox and `audiobook_organizer.py`, ffmpeg and ffprobe stood in for (each file's tags and length are the fixture's). Reproduce: `AUDIT=1 python3 -m unittest discover -s tools/media/tests -p 'test_audiobook_drops.py'`. Each wrong case asserts today's result as a known gap: when the pilot fixes one, its test fails until `today` is set to `want`.

**Drops: 6 of 16 right, 10 wrong** (5 of 16 before L16's fix, and 4 of those wrong ones sent what wasn't dropped to the Trash).

| Drop | Right | Library today |
|---|---|---|
| Tagged parts in an *Author - Title* folder | yes | Frank Herbert/Dune/Dune.m4b ← 01, 02, 03 |
| CD1 and CD2 folders | yes | one book, CD1's parts then CD2's |
| *(1 of 3)* parts, *[MP3 64kbps]* in the album tag, no genre | yes | J.R.R. Tolkien/The Hobbit, in order |
| *Part N* folders, no tags | yes | Neil Gaiman/American Gods, from the folder's *Author - Title* |
| *Part 10* after *Part 9* | yes | in order |
| One part dropped straight from the Desktop | yes (since L16) | Yuval Noah Harari/Sapiens ← that part alone |
| Release group and codec tags in the folder name (*Andy.Weir.-.Project.Hail.Mary.2021.Unabridged.MP3.64kbps-GRP*), no tags | no | author *Desktop* (the folder above), title *Andy.Weir.-.Project.Hail.Mary.2021...-GRP* |
| One .m4b named by a release group, no tags | no | author = the account's home folder name, title = the whole file name |
| Chapters numbered in words | no | One, Three, Two: sorted by letter |
| Narrator beside the author in the artist tag | no | author *Frank Herbert, Scott Brick* |
| Bad tags: *Unknown Artist*, album *Audiobook* | no | author *Unknown Artist*; the folder's *Author - Title* not used once a tag is there |
| Year and narrator in the album tag | no | title *The Pillars of the Earth (1989) [Narrated by John Lee]* |
| Loose parts from one folder, each dropped | no | three books, *Circe*, *Circe (2)*, *Circe (3)* |
| **Loose parts from different folders** | no | **not grouped:** three books, one a part |
| Two parts dropped from a folder that also holds a song | no | two books; the song untouched (since L16; before, it became a chapter and went to the Trash) |
| Short untagged parts, no hint they're a book | no | *left, no audiobook found*: a drop on Audiobooks is overruled by the guess it's music; Decided says Needs a look |

**The inbox's own sweep** of Downloads holding one loose part beside an album still arriving: right since L16 (the part alone becomes Michelle Obama/Becoming). Before: the album merged into the "book", both to the Trash, then Downloads itself, and the sweep stopped on the missing folder.

**A whole-library run** (`audiobook_organizer.py scan` and `run`, on a library already on the drive): **6 of 8 books found right.** *CD1*, *CD 01*, *Part 1* subfolders fold into their book; *Disc 1 of 2* and *Dune - CD1* don't, so each part reads as a whole book and is never merged. A book's *Bonus* subfolder is merged in as its last chapter.

**For the pilot, in order of harm:** grouping loose parts (one book, wherever they came from); names from release-group folders and file names; the folder's *Author - Title* over generic tags; narrator, year and clutter out of the author and title; chapters in words in order; *Disc N of M* and *Title - CDn* folded; unsure drops to Needs a look.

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
| L16 (a loose audiobook part touches nothing beside it), the drop audit | this pull request |
| L14, L15 | Audiobooks' PR |
