---
version: 0.68.0
---

# Pinchflat

YouTube channels and playlists, saved for Jellyfin.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `pinchflat` in `compose/media-automation.yaml` (project `homelab_media_automation`) |
| Image | `ghcr.io/thebadfella/pinchflat-ngx:latest` |
| Category | Media Automation |
| Starts with `./homelab up` | No: optional, `./homelab install pinchflat` |
| Address | https://pinchflat.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:8945 (`PINCHFLAT_PORT`) |
| Data | `data/appdata/pinchflat` → `/config`<br>`/Volumes/Media/youtube` → `/downloads` |
| Database dump | Daily by `./homelab backup` into `recovery-staging/databases/pinchflat` |
| Updates | Nightly at 4 AM, with a copy of its data first |
<!-- END homelab:generated -->

## Purpose

Following YouTube channels and playlists without YouTube: each new video is saved to a folder of its own on the media drive (`${MEDIA_ROOT}/youtube`), and [Jellyfin](<../media/Jellyfin.md>) plays it there. Pinchflat looks for new videos by itself; there is nothing to press after a channel is added.

It sees no other folder of the drive, and [Library](<../../docs/Tidy Up.md>) leaves this one alone.

The image is a community fork, as the original's last release was in September 2025. It opens the original's data.

## Setup

1. `./homelab install pinchflat`. Install makes its sign-in (`PINCHFLAT_USER`, `PINCHFLAT_PASSWORD`) and the folder.
2. On its page, make a **Media Profile** with the preset *Media Center*: it names files as Jellyfin expects, with a picture and a description beside each.
3. **Add a Source**: paste a channel's or a playlist's address, choose that profile, and set how far back it goes (*Download Cutoff Date*), or it saves every video the channel ever made.
4. In Jellyfin: Dashboard › Libraries › Add, type **Shows**, folder `youtube` on the media drive.

## How much it saves

- A cutoff date and a *Retention Period* on each source keep the folder small: a video older than that is deleted from it by Pinchflat, and never from anywhere else.
- YouTube limits how fast it hands videos out. Ten channels are fine; add them a few at a time.

## Backup

Its list of channels and what it saved is a SQLite database, dumped each night (`homelab backup`); `data/appdata/pinchflat` is in the Homelab AppData job. The videos are not copied: they can be fetched again.

## Troubleshooting

| Symptom | Fix |
|---|---|
| *Sign in to confirm you're not a bot* | YouTube is limiting this address: wait a day, then set fewer channels to look at once |
| A video downloads, but Jellyfin shows no picture or date | The profile isn't the *Media Center* preset: change it, then *Force Download* on that source |

## Learn more

- [Pinchflat's wiki](https://github.com/kieraneglin/pinchflat/wiki), which covers this version too, and [the fork](https://github.com/TheBadFella/pinchflat-ngx)
