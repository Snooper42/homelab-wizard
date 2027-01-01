# Decypharr

Films, shows, and music from TorBox.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `decypharr` in `compose/media-automation.yaml` (project `homelab_media_automation`) |
| Image | `cy01/blackhole:latest` |
| Category | Media Automation |
| Starts with `./homelab up` | No: optional, `./homelab install decypharr` |
| Address | https://decypharr.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:8283 (`DECYPHARR_PORT`) |
| Data | `data/appdata/decypharr` → `/app`<br>`/Volumes/Media/downloads` → `/downloads` |
| Updates | Nightly at 4 AM, with a copy of its data first |
| Needs in .env | `TORBOX_API_KEY` |
<!-- END homelab:generated -->

## Purpose

Films, shows, and music from TorBox. Films and shows come as links, which take no room: Sonarr and Radarr send a grab to Decypharr as if it were qBittorrent; TorBox fetches it, and Decypharr leaves a small `.strm` link file where the download would have been. Sonarr and Radarr file the link into the library, and [Jellyfin](<../media/Jellyfin.md>) plays it straight from TorBox.

Music arrives as real songs, in `${DOWNLOADS_ROOT}/music`: [Lidarr](<Lidarr.md>) sends Decypharr its albums, and Library files them into Music, with Undo, like any download. [Navidrome](<../media/Navidrome.md>) can't play a link.

It needs a paid TorBox plan.

## Setup

1. Make an API key at torbox.app (Settings › API Key). Install asks for it (`TORBOX_API_KEY`), or set it in `.env` and run `./homelab install decypharr`.
2. Install writes Decypharr's first settings file: link files on, written to `/downloads/strm`, nothing copied to the drive, and TorBox allowed to fetch releases it doesn't have ready yet.
3. Sign in at its page with `DECYPHARR_API_TOKEN` as the password (⚙ Sign-in details shows it).
4. Connect apps (`./homelab wire`) does the rest:
   - Sonarr, Radarr, and Lidarr get Decypharr as their first download client, ahead of qBittorrent, which takes a torrent only when Decypharr can't, as a whole file; films and shows, only while the drive has room (*Whole files when there's no link* in Settings).
   - Decypharr learns each app's address and key, which it signs them in with.
   - Lidarr's client has *Sequential Order* on, which Decypharr takes, for Lidarr's grabs alone, to mean download the songs instead of writing links. Leave it on.
   - Sonarr and Radarr file the links themselves, and never remove a finished grab from Decypharr.
   - Bazarr leaves link files unopened.
   - Sonarr and Radarr keep wanting a link that is fetched again (they don't unmonitor what's deleted).
   - The address in the link files follows the household's, a domain or tailnet set up later included.

## How it works

- Decypharr is a Go service that speaks the qBittorrent API. Sonarr and Radarr hand it a magnet; it adds the magnet to TorBox and waits until TorBox has the files.
- For each video it writes `<release>/<name>.strm` under `/downloads/strm`. The file holds one address on Decypharr itself, which asks TorBox for a fresh download link each time it is played, so the link in the file never expires on its own.
- Every 5 minutes the homelab has Sonarr or Radarr file each finished grab (`./homelab links file`: their DownloadedEpisodesScan or DownloadedMoviesScan, on its link folder, by its download ID). That's needed while Library files the household's downloads, which turns their own import off. Without Library, they also file links by themselves: Decypharr names each link folder after the release, and Connect apps tells each app that Decypharr's `/downloads/sonarr/` (or `/radarr/`) is `/downloads/strm/`. The library holds kilobytes, not gigabytes.
- A filed link plays through Decypharr's entry for that release, so Sonarr and Radarr are set never to remove a finished grab from Decypharr.
- The address in each link file is Decypharr's household address (`https://decypharr.<domain>`, or the tailnet address in Home mode), so it plays on every device that can reach the homelab.
- The TorBox key and the sign-in token come from `.env` at every start. The settings file the install writes holds neither; Decypharr then keeps its own copy of the TorBox key in `config.json`, readable only by you.

## Its music

- Decypharr writes a song under its final name while it is still downloading, so before each sweep of the inbox the homelab asks it which albums aren't finished. Those wait where they are, as does the whole `music` folder while Decypharr is stopped or doesn't answer.
- An album of several discs whose discs use the same file names (`CD1/01.flac`, `CD2/01.flac`) arrives with only one of each: Decypharr keeps one file per name. Pick a release with different names, or send that one to qBittorrent.
- [DroppedNeedle](<DroppedNeedle.md>)'s requests don't come this way: it only knows slskd and Usenet. For TorBox, add the artist or album in Lidarr.

## Its links

Each Sunday at 05:00 the homelab reads every link file in Sonarr's and Radarr's library folders and asks TorBox which of their releases it still has (`./homelab links check`, run by the agent). For up to five releases it no longer has, the app that filed the link deletes it, keeps the episode or film wanted and searches again. The folders are read in a throwaway container, read-only and offline, so the scheduled job needn't be allowed onto the drive. If TorBox lists nothing, or more look gone at once than an outage would explain (a tenth, at least five), it fetches none and sends an alert instead.

With **Best versions** on (Library › Movies or TV), the check runs every day at 05:00 instead, and nothing is deleted: each title TorBox dropped is fetched again within the day, before anything is made better, a few an hour, and its old link goes only once the new one plays. So a library of links lasts, though TorBox keeps a file nobody plays for only 30 days.

Links are checked before they play. homelab turns that on by itself once every link in the library is ready, and keeps them ready (`homelab mac-check` says *protected: yes*).

**Free up space** (Library › TV, *Free up…*, only on the computer itself) turns shows on the drive into links, for the shows you leave ticked. Each episode goes only once a link at least as good has opened as whole video; one with no such copy, or whose quality can't be told, stays. Sonarr moves the old file to its recycle bin (`downloads/recycled`, made if it has none, or if another app keeps files in the same one), so the space comes back once you press *Empty…*, which never empties a folder Radarr, Lidarr or ChaptarrNG uses too. Films on the drive aren't touched. Links need the internet and TorBox.

Decypharr's own repair isn't used: v2.7 reads TorBox's list once per start, so it would count every release added since as gone.

Decypharr's page in the app has a **Links** card: how many play, how many TorBox dropped, what's on its way, and when they were last checked. `./homelab links` says the same in Terminal (`--json` for scripts); `./homelab links check` previews a check, and `--apply` runs one; `--max 30` fetches up to 30 again in that run, the guard still holding.

## Where things live

| What | Where |
|---|---|
| Settings | `data/appdata/decypharr/config.json` (`/app/config.json`) |
| Link files waiting to be filed | `${DOWNLOADS_ROOT}/strm` → `/downloads/strm` |
| Albums waiting to be filed | `${DOWNLOADS_ROOT}/music` → `/downloads/music` |
| Logs | `data/appdata/decypharr/logs/` |

## Backup

Its settings are in the nightly backup with the rest of `data/appdata`. The link files are rebuilt from TorBox: lose them and Sonarr and Radarr can search again.

## TorBox's own rules

Read on Dec 31, 2026.

- **How long files stay:** usually [30 days after the last download](https://support.torbox.app/en/articles/9961332-how-long-are-torbox-files-stored-for), longer when many people use one. TorBox can remove one sooner, and doesn't say whether playing counts.
- **Fair use:** its [terms](https://torbox.app/terms) allow it to slow down or suspend an account for heavy use, with no figure given.
- **Sharing:** the terms forbid sharing the account or its key.

## Troubleshooting

- **An album stays in downloads, *Decypharr couldn't finish it*.** Remove it on Decypharr's page and search again in Lidarr.
- **A title plays in another language.** TorBox only has what was grabbed; block that release in Sonarr or Radarr (Activity › History › ✕ and blocklist) and search again.
- **Playback stops after a month.** TorBox drops a file 30 days after it was last downloaded. The check finds it and has it fetched again, within a day with **Best versions** on, else on Sunday; to do it sooner, search the episode or film in Sonarr or Radarr.
- **Sonarr or Radarr says the download folder doesn't exist.** Plug in the media drive and connect apps again: it makes `${DOWNLOADS_ROOT}/sonarr` and `${DOWNLOADS_ROOT}/radarr`.
- **Connect apps says Decypharr turned down the sign-in token.** Connect apps signs in with the token in Decypharr's own `data/appdata/decypharr/auth.json` (Decypharr 2.7 ignores `DECYPHARR_API_TOKEN` itself), so this means that file has none: make one on Decypharr's settings page and connect again. A Decypharr installed by the homelab starts with the token from ⚙ Sign-in details in that file.
- **A new domain or tailnet.** Connect apps. Within minutes the homelab opens a film at the new address, then gives every link in the library that address; Activity says how many. Until a film opens there, links stay as they were, and it's tried again every few hours.
- **Already running Decypharr outside the homelab.** Install holds until that one is stopped. Don't pass `--include-existing`: two would share `/downloads/strm`, and each removes link files it doesn't know.
