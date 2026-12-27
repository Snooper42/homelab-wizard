---
version: 0.68.0
---

# Homelab Context

What this project is for, the rules it keeps, and the facts it is designed around. Read this before suggesting a change. Addresses and names are examples: `example.com` for the domain, `192.168.1.10` for the Mac.

## Mission

Run the household's private services on hardware we own, securely and reliably, with as little upkeep as possible.

## Values

1. **Data first.** Photos, documents, and passwords are irreplaceable. Nothing else matters if they are lost.
2. **Secure by default.** No open ports, no default passwords, least privilege everywhere.
3. **Boring is good.** Prefer the simple, well-trodden solution to the clever one.
4. **One source of truth.** The compose files describe the apps; the notes are generated from them; nothing is described twice.
5. **Reversible changes.** Preview, back up, change, verify.
6. **Written down.** If it is not in the docs, it does not exist.

## Rules

- No change without a backup and a rollback plan.
- No secret in git, a note, a chat, a command line, or a log.
- No public hostname without authentication in the app and CrowdSec in front of it.
- No container gets the raw Docker socket to change the engine: read-only users go through the socket proxy, and the nightly updates run outside any container. The one exception is the optional Beszel agent, which runs on the host's network and reads the socket mounted read-only.
- No app is added without a note, a backup decision, and a monitor ([Contributing](<Contributing.md>)).
- The baseline holds only what the household needs every day. Everything else is optional.

## Definition of healthy

- `./homelab status` shows every baseline app running and healthy.
- `./homelab watchdog` passes.
- Last night's backup jobs succeeded, and a restore test passed this month.
- No unread alerts in ntfy.

## Who and what

- A private homelab for one household. One person administers it; family members use a handful of apps from their phones.
- The goal is to own photos, documents, passwords, music, and books, with little maintenance.
- Uptime matters for passwords, photos, and documents; everything else can wait a day.

## The host

- One Mac with Apple Silicon (a Mac mini, or a MacBook kept plugged in), kept awake by the homelab's awake job. See [Host](<Host.md>). Linux and Windows profiles exist too.
- OrbStack runs the containers. Jellyfin runs as a native app for hardware transcoding.
- Media is on an external drive (`MEDIA_ROOT`, `/Volumes/Media` by default).
- The homelab folder lives at `~/Homelab`, outside folders that macOS syncs or protects.

## The network

- A home router with the Mac's address reserved (`192.168.1.10` in these docs).
- Many ISP routers cannot hand out a custom DNS server, so either each device points at the Mac by hand, or Tailscale's DNS setting does it for every Tailscale device.
- No ports are open on the router.
- Home mode is the default for a new homelab: with no domain (`HOMELAB_DOMAIN` empty), every app gets a private https address on the tailnet through Tailscale Serve.
- With a domain on Cloudflare, apps get `https://<name>.example.com` through Nginx Proxy Manager, and public apps go through a Cloudflare Tunnel.

## Constraints that shape every decision

| Constraint | Consequence |
|---|---|
| One machine as the only host | Single point of failure; backups must leave the Mac (Proton Drive or another synced folder) |
| Containers run in a Linux VM | No hardware video encoding in containers; paths must be shared with OrbStack |
| FileVault | Nothing starts after a reboot until someone logs in |
| A consumer cloud drive as the off-site target | Large media is not backed up; photos, documents, and settings are |
| Family uses native apps | No login gateway (Cloudflare Access) in front of public apps |
| One administrator | Prefer boring, documented, automated solutions over clever ones |

## What runs by default

In a git checkout, `./homelab up` starts the full baseline: the proxy, DNS, security, backups, monitoring, passwords, photos, documents, budget, music, audiobooks, books, and comics. A folder the desktop app makes starts the small baseline instead (updates, backups, and alerts; `HOMELAB_BASELINE=small`), and the household picks the rest with **Find an app** on Home. Everything else is defined, documented, and one command away (`./homelab install <app>`). See [Service Organization](<Service Organization.md>).

## The project

- Public on GitHub as `Snooper42/homelab-wizard`; the Go module is `github.com/Snooper42/homelab-wizard`.
- One engine with three ways in: the `homelab` CLI (`cmd/homelab`), the Wails desktop app (`app/`, with its frontend in `web/src`, built into `web/dist`), and the phone companion (`homelab serve`), all on the packages in `internal/`. The phone companion is reached from a phone's browser or from the native iPhone and iPad app (`apple-client/`). Library's engines are Python scripts in `tools/media`. The [Maintainer Guide](<Maintainer Guide.md#code-layout>) lists each package.
- The catalog is the compose files: `compose.yaml`, `compose/<category>.yaml`, and `stacks/<name>/compose.yaml`.
- Every push to main that changes the app or the engine publishes a numbered release with builds for macOS, Windows, and Linux as the latest build (Releases › Latest), which the app updates itself from ([Releasing](<Releasing.md>)).
