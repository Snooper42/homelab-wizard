# Kapowarr

Follows comic series and fetches new issues.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `kapowarr` in `compose/media-automation.yaml` (project `homelab_media_automation`) |
| Image | `mrcas/kapowarr:latest` |
| Category | Media Automation |
| Starts with `./homelab up` | No: optional, `./homelab install kapowarr` |
| Address | https://kapowarr.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:5656 (`KAPOWARR_PORT`) |
| Data | `data/appdata/kapowarr` → `/app/db`<br>`/Volumes/Media/downloads` → `/downloads` |
| Database dump | Daily by `./homelab backup` into `recovery-staging/databases/kapowarr` |
| Updates | Nightly at 4 AM, with a copy of its data first |
| Needs in .env | `COMICVINE_API_KEY` |
<!-- END homelab:generated -->

## Purpose

What Sonarr is for shows, for comics: pick a series and it downloads the issues, then new ones as they come out. [Komga](<../media/Komga.md>) or [Kavita](<../media/Kavita.md>) reads them.

It can't write to Comics. A finished issue goes in `kapowarr` in `${DOWNLOADS_ROOT}`, and [Library](<../../docs/Tidy Up.md>) files it in its series' folder in Comics.

## Setup

`./homelab install kapowarr`, then **Connect apps**. It asks for a free Comic Vine key, the same one Library's Comics page uses. Connect apps gives it that key, its sign-in and its folder, and FlareSolverr when that's installed. While searching goes through the VPN (`SEARCH_THROUGH_VPN`), it also has Kapowarr leave through Gluetun's proxy (`gluetun:8888`), unless you gave it a proxy of your own; Gluetun then stays up while Kapowarr runs.

To follow a series, open it, press **Add Volume**, search, and add.

## How it works

- It reads the site it searches, and downloads from it directly: no torrents, and nothing to add in Prowlarr.
- An issue Library has filed counts as had: it isn't downloaded again. Where other issues of its volume still wait, Kapowarr shows it as no longer followed.
- Files keep Kapowarr's names. Library's Comics page then matches them to Comic Vine.

## Where things live

| What | Where |
|---|---|
| Settings and the series you follow | `data/appdata/kapowarr/Kapowarr.db` |
| Issues it fetched, until Library files them | `${DOWNLOADS_ROOT}/kapowarr` |

## Backup

Its database is dumped each night (`homelab backup`); `data/appdata/kapowarr` is in the Homelab AppData job.

## Troubleshooting

| Symptom | Fix |
|---|---|
| Connect apps: *Comic Vine didn't take the key* | Check the key on Library's Comics page. Comic Vine also turns keys away for an hour after many lookups: connect again later |
| Connect apps: *its sign-in isn't the one in Settings* | Put the password you chose in Settings, or change it back in Kapowarr |
| A download fails with a browser check | Install [FlareSolverr](<FlareSolverr.md>), then Connect apps |
| Finished issues stay in Downloads | Turn on Auto-file on Library's front page |

## Learn more

- [Kapowarr on GitHub](https://github.com/Casvt/Kapowarr)
- [Its documentation](https://casvt.github.io/Kapowarr/)
