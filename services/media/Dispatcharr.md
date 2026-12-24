---
version: 0.68.0
---

# Dispatcharr

Live TV channels and their guide, for Jellyfin.

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `dispatcharr` in `stacks/dispatcharr/compose.yaml` (project `homelab_dispatcharr`) |
| Image | `ghcr.io/dispatcharr/dispatcharr:latest` |
| Category | Media |
| Starts with `./homelab up` | No: optional, `./homelab install dispatcharr` |
| Address | https://livetv.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:9191 (`DISPATCHARR_PORT`) |
| Depends on | `dispatcharr-db`, `dispatcharr-redis` |
| Helpers | `dispatcharr-db` `docker.io/library/postgres:17`, dumped daily by `./homelab backup`<br>`dispatcharr-redis` `docker.io/valkey/valkey:9-alpine` |
| Data | `appdata/dispatcharr` → `/data` |
| Updates | Nightly at 4 AM, with a copy of its data first |
<!-- END homelab:generated -->

## Purpose

One tidy list of live TV channels with a guide, made from what you already have (an M3U or Xtream account from a TV service, or a tuner on the network), for [Jellyfin](<Jellyfin.md>) to play. Without Jellyfin, or without such a service, there is nothing for it to do: the homelab names none and brings no channels.

## Setup

1. `./homelab install dispatcharr`. Install makes its database's password.
2. Open its page straight away and make the first account: until then, anyone on your network could.
3. **M3U & EPG Manager**: add your channel list, and the guide's address if your service gives one.
4. **Channels**: pick the ones you watch and add them. A short list is quicker everywhere after this.
5. In Jellyfin: Dashboard › Live TV
   - *Tuner Devices* › Add › **HDHomeRun**, address `http://dispatcharr:9191/hdhr`.
   - *TV Guide Data Providers* › Add › **XMLTV**, address `http://dispatcharr:9191/output/epg`.

If Jellyfin runs as the Mac's own app and not in a container, use `http://localhost:9191` in both.

## How it works

The page hands out the streams; the worker reads the channel lists and guides and makes recordings. PostgreSQL holds the channels, and a small queue passes work between the two.

## Backup

The database is dumped each night (`homelab backup`). `appdata/dispatcharr` (logos, the lists it read, and recordings) is in the Homelab AppData job; recordings are the part that grows.

## Troubleshooting

| Symptom | Fix |
|---|---|
| A channel plays, then stops when a second one starts | The service allows one stream at a time: set *Max Streams* on its account to the number you pay for |
| Jellyfin's guide is empty | In Jellyfin, Dashboard › Scheduled Tasks › *Refresh Guide*, after Dispatcharr has read its own |
| The page opens but channel lists never finish reading | `./homelab logs dispatcharr-worker` |

## Learn more

- [Dispatcharr's documentation](https://dispatcharr.github.io/Dispatcharr-Docs/)
