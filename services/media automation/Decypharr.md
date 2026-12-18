---
version: 0.54.0
---

# Decypharr

Films and shows from TorBox, without filling the drive.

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

Films and shows from TorBox without filling the drive. Sonarr and Radarr send a grab to Decypharr as if it were qBittorrent; TorBox fetches it, and Decypharr leaves a small `.strm` link file where the download would have been. Sonarr and Radarr file the link into the library, and [Jellyfin](<../media/Jellyfin.md>) plays it straight from TorBox.

It needs a paid TorBox plan.

## Setup

1. Make an API key at torbox.app (Settings › API Key). Install asks for it (`TORBOX_API_KEY`), or set it in `.env` and run `./homelab install decypharr`.
2. Install writes Decypharr's first settings file: link files on, written to `/downloads/strm`, nothing copied to the drive, and TorBox allowed to fetch releases it doesn't have ready yet.
3. Sign in at its page with `DECYPHARR_API_TOKEN` as the password (⚙ Sign-in details shows it).
4. Connect apps (`./homelab wire`) does the rest:
   - Sonarr and Radarr get Decypharr as their first download client, ahead of qBittorrent, which only takes a torrent Decypharr can't.
   - Decypharr learns each app's address and key, which it signs them in with.
   - Each app files the links itself, and never removes a finished grab from Decypharr.
   - Bazarr leaves link files unopened.
   - Sonarr and Radarr keep wanting a link that is fetched again (they don't unmonitor what's deleted).
   - The address in the link files follows the household's, a domain or tailnet set up later included.

## How it works

- Decypharr is a Go service that speaks the qBittorrent API. Sonarr and Radarr hand it a magnet; it adds the magnet to TorBox and waits until TorBox has the files.
- For each video it writes `<release>/<name>.strm` under `/downloads/strm`. The file holds one address on Decypharr itself, which asks TorBox for a fresh download link each time it is played, so the link in the file never expires on its own.
- Every 5 minutes the homelab has Sonarr or Radarr file each finished grab (`./homelab links file`: their DownloadedEpisodesScan or DownloadedMoviesScan, on its link folder, by its download ID). That's needed while Tidy Up files the household's downloads, which turns their own import off. Without Tidy Up, they also file links by themselves: Decypharr names each link folder after the release, and Connect apps tells each app that Decypharr's `/downloads/sonarr/` (or `/radarr/`) is `/downloads/strm/`. The library holds kilobytes, not gigabytes.
- A filed link plays through Decypharr's entry for that release, so Sonarr and Radarr are set never to remove a finished grab from Decypharr.
- The address in each link file is Decypharr's household address (`https://decypharr.<domain>`, or the tailnet address in Home mode), so it plays on every device that can reach the homelab.
- The TorBox key and the sign-in token come from `.env` at every start. The settings file the install writes holds neither; Decypharr then keeps its own copy of the TorBox key in `config.json`, readable only by you.

## Its links

Each Sunday at 05:00 the homelab reads every link file in Sonarr's and Radarr's library folders and asks TorBox which of their releases it still has (`./homelab links check`, run by the agent). For up to five releases it no longer has, the app that filed the link deletes it, keeps the episode or film wanted and searches again. The folders are read in a throwaway container, read-only and offline, so the scheduled job needn't be allowed onto the drive. If TorBox lists nothing, or more look gone at once than an outage would explain (a tenth, at least five), it fetches none and sends an alert instead.

Decypharr's own repair isn't used: v2.7 reads TorBox's list once per start, so it would count every release added since as gone.

Decypharr's page in the app has a **Links** card: how many play, how many TorBox dropped, what's on its way, and when they were last checked. `./homelab links` says the same in Terminal (`--json` for scripts); `./homelab links check` previews a check, and `--apply` runs one; `--max 30` fetches up to 30 again in that run, the guard still holding.

## Where things live

| What | Where |
|---|---|
| Settings | `data/appdata/decypharr/config.json` (`/app/config.json`) |
| Link files waiting to be filed | `${DOWNLOADS_ROOT}/strm` → `/downloads/strm` |
| Logs | `data/appdata/decypharr/logs/` |

## Backup

Its settings are in the nightly backup with the rest of `data/appdata`. The link files are rebuilt from TorBox: lose them and Sonarr and Radarr can search again.

## Troubleshooting

- **A title plays in another language.** TorBox only has what was grabbed; block that release in Sonarr or Radarr (Activity › History › ✕ and blocklist) and search again.
- **Playback stops after a month.** TorBox drops a file nobody has played for 30 days. The Sunday check finds it and has Sonarr or Radarr fetch it again; to do it sooner, search the episode or film in Sonarr or Radarr.
- **Sonarr or Radarr says the download folder doesn't exist.** Plug in the media drive and connect apps again: it makes `${DOWNLOADS_ROOT}/sonarr` and `${DOWNLOADS_ROOT}/radarr`.
- **Connect apps says Decypharr turned down the sign-in token.** Connect apps signs in with the token in Decypharr's own `data/appdata/decypharr/auth.json` (Decypharr 2.7 ignores `DECYPHARR_API_TOKEN` itself), so this means that file has none: make one on Decypharr's settings page and connect again. A Decypharr installed by the homelab starts with the token from ⚙ Sign-in details in that file.
- **A new domain or tailnet.** Connecting apps rewrites every link file to the new address, once. Sonarr and Radarr keep them filed.
- **Already running Decypharr outside the homelab.** Install holds until that one is stopped. Don't pass `--include-existing`: two would share `/downloads/strm`, and each removes link files it doesn't know.
