---
version: 0.68.0
---

# slskd

Music from Soulseek; it has no network except the ProtonVPN tunnel.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `slskd` in `compose/media-automation.yaml` (project `homelab_media_automation`) |
| Image | `slskd/slskd:latest` |
| Category | Media Automation |
| Starts with `./homelab up` | No: optional, `./homelab install slskd` |
| Address | https://slskd.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:5030 (`SLSKD_PORT`) |
| Depends on | `gluetun` |
| Data | `data/appdata/slskd` → `/app`<br>`data/appdata/slskd-shared` → `/shared`<br>`/Volumes/Media/downloads/soulseek` → `/downloads` |
| Updates | Nightly at 4 AM, with a copy of its data first |
| Needs in .env | `SOULSEEK_USER, SOULSEEK_PASSWORD` |
<!-- END homelab:generated -->

## Purpose

Songs and albums from Soulseek, the music-sharing network, for the household to search and download on its page. It only ever reaches Soulseek through the VPN, and it only downloads: [Library](<../../docs/Tidy Up.md>) files each finished song into the music library, as it does any download. With [DroppedNeedle](<DroppedNeedle.md>) installed, its folder is DroppedNeedle's: DroppedNeedle takes each song, and Library files it from there.

## Setup

1. Set `PROTONVPN_WIREGUARD_PRIVATE_KEY` ([Gluetun](<Gluetun.md>)).
2. `./homelab install slskd`. Install asks for a Soulseek user name and password (`SOULSEEK_USER`, `SOULSEEK_PASSWORD`): pick any, as Soulseek makes the account the first time slskd signs in with them.
3. Sign in at its page with the login on slskd's page (**Sign-in details**). The install makes it (`SLSKD_USER`, `SLSKD_PASSWORD`), so slskd's own default login never works.

## How it works

- slskd is a Soulseek client with a web page, written in C#. It runs inside [Gluetun](<Gluetun.md>)'s network (`network_mode: service:gluetun`), so Soulseek peers see ProtonVPN's address, and nothing leaves if the VPN is down. Its page is published on Gluetun (`SLSKD_PORT`); other apps reach it at `gluetun:5030`.
- Gluetun's forwarded port goes to qBittorrent, so slskd takes no incoming connections. It still downloads; a peer that can't take connections either can't be reached.
- A download is written in `data/appdata/slskd/incomplete` and moved to `${DOWNLOADS_ROOT}/soulseek` only once whole, so Library never files half a song.
- It shares only `data/appdata/slskd-shared`, empty at first; never the music library.
- It reads its logins from `.env` at every start, and runs as you, never as root. Its own settings can't be changed from its page (`SLSKD_REMOTE_CONFIGURATION=false`).
- On battery, the battery saver pauses it with Gluetun. Library's rest leaves Gluetun up while slskd runs.

## Where things live

| What | Where |
|---|---|
| Settings, search history, logs | `data/appdata/slskd` (`/app`) |
| Partial downloads | `data/appdata/slskd/incomplete` |
| Finished downloads, until Library files them | `${DOWNLOADS_ROOT}/soulseek` → `/downloads` |
| What it shares | `data/appdata/slskd-shared` → `/shared` |

## Useful commands

Follow the log, and check by hand that slskd's traffic leaves through ProtonVPN (this asks an outside service).

```zsh
./homelab logs slskd -f
./homelab compose slskd exec slskd wget -qO- https://ipinfo.io/ip
```

## Learn more

- [slskd on GitHub](https://github.com/slskd/slskd) and its [configuration](https://github.com/slskd/slskd/blob/master/docs/config.md)

## Backup

`data/appdata/slskd` (settings, history) is in the Homelab AppData job. Downloads are not backed up; Library files them into the music library.

## Troubleshooting

| Symptom | Fix |
|---|---|
| Page unreachable | Gluetun is down or was recreated. `./homelab restart gluetun slskd` |
| Not connected to Soulseek | `SOULSEEK_USER` is taken by someone else, or its password is wrong: pick another name in Settings and start slskd again |
| Few results download | Peers that take no connections can't be reached without an incoming port. Pick another result |
