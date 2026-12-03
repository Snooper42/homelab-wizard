# How to work: every lane, every task

The owner, Dec 2, 2026: *"only build the app in this manner."* Each session does the first task in its lane's queue, takes it to merged, hands off, and starts the next (`CLAUDE.md`, *How work is handed off*).

## Before you start (every task)

1. **Read only:** `CLAUDE.md`, this file, your lane's file, and the files your task names. Search (`grep`, `git grep`) before you open a file, and open only the part you need. Don't read `owner.md`, `reset-progress.md` or the loop files unless your task points to a section of them: what they hold that you need is copied here.
2. **Don't re-derive what is written here.** The facts under *Why* were measured on the owner's Mac; the causes under *Known* were proven. Build on them.
3. **One session per lane.** If another session is working in your lane, stop and tell the owner (`CLAUDE.md`).

## How to work (every task)

These are the habits that worked, and the mistakes that cost time, on Dec 2.

- **Prove the cause before you fix it.** Reproduce it where it lives: real Docker (`sudo dockerd &` works in the cloud container), the real app in a container, or the owner's own output. Then write the test that fails on the old code, show it failing, and only then fix. A fix whose test passes on the old code proves nothing.
- **Never guess an outside app's API.** Field names, endpoints and defaults (Tdarr, Sonarr, Radarr, Lidarr, Compose) are read from the running app or its own files first. On Dec 2 that found `autoAcceptTranscodes` (off by default) and Compose hashing `container:<id>`; both would have been wrong as guesses.
- **Commands for the owner's Mac:** each line starts `cd ~/Homelab && …`, the owner's homelab folder (the owner, Dec 3: *"always point the commands to my homelab folder"*), so any line works on its own from wherever Termius opens; one line each, read-only unless you say plainly what changes, safe in zsh (no `!` anywhere: history expansion stops the whole line), and runnable from the phone through Termius. `pbpaste` over SSH reads the Mac's clipboard, not the phone's. Print a heading before each part (`echo "== …"`), so a pasted result can be read back. One step at a time: the owner's patience for multi-step instructions is short, and they are right.
- **Questions to the owner:** only through the pop-up tool, options with the recommended one first (`CLAUDE.md`, *Asking the owner*). Never ask them to paste a key, token or password; a public key is fine but they may rightly refuse, so offer a way that needs none.
- **Plain words to the owner:** what they'll see or do, not file names or code. Say what was proven and what wasn't.
- **CI:** an image pull that ends in `EOF` (`ghcr.io`) gets one re-run of that job; a job *cancelled* with no log (`BlobNotFound`) lost its runner and gets one re-run; anything else is found and fixed. Nightly jobs that run only by hand (the catalog shares) aren't this pull request's to pass. Merge when every check on the head is green, with the owner's yes (ask once, by pop-up, when the pull request opens).
- **The public repository:** no domain, home or Tailscale addresses, drive names or people's names in anything committed. Use the stand-ins: `example.com`, `192.168.1.10` (the Mac at home), `100.64.0.9` (its own Tailscale), `100.64.0.7` (the homelab's Tailscale container), *the media drive* (`/Volumes/Media`).
- **The checks:** `CLAUDE.md` rule 9. In the cloud container `make coverage` reads `internal/ports` at 82.7% (it runs as root); that package's floor is met in CI, and no floor is ever lowered. `make security`'s `govulncheck` can't reach its database from here; CI runs it.

## Two lanes, no collisions

Two sessions may work at once, one per lane, each from its own account (the owner, Dec 2): **Lane A** (`lane-a.md`): the system side, storage, Home, Settings, the watchdog, backups, the command line around them. **Lane B** (`lane-b.md`): Library (its tabs, its engines in `tools/media`, Tdarr), then Finances when it comes up.

- **Edit only your lane's code and your lane's file.** Code the other lane owns, or that both need (`CLAUDE.md`, this file, a shared package), changes in a small pull request of its own, and you say so in the other lane's file under *Heads-up from the other lane*.
- **Notes stay in your lane's file:** its queue, its log, its Mac checks. Not in `owner.md` or `reset-progress.md`, which both lanes would edit.
- **`CHANGELOG.md`:** add your lines below your lane's marker (`<!-- Lane A: … -->`, `<!-- Lane B: … -->`), never the other's.
- **`web/dist` is built, never merged by hand.** After taking `main` into your branch, rebuild it (`make frontend`) and commit the result.
- **Whoever is green first merges first.** The other takes `main` into its branch (merge, not rebase), rebuilds `web/dist` if a screen changed, runs the checks again, and merges after.

## When your task is merged

1. In your lane's file: take the task off the queue, add a line to its log (the pull request, what was found and changed, what is left), and put the owner's Mac check under *Mac checks* (one-line commands, what they should show).
2. If the next task needs something you learned, add it to that task's entry.
3. **Start the next task in your lane:** a new session on this same account (`create_session`, this repository, the prompt at the top of your lane's file), then stop. Don't start one if your lane's queue is empty, or if all that's left waits on the owner or is polish: then write it in `owner.md` under *Waiting on you* (one line, the question, by pop-up when they're here) and stop (`CLAUDE.md` rule 2).

