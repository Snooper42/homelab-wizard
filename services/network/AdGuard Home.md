# AdGuard Home

DNS for the house. It blocks ads and trackers and answers every `*.example.com` name with the Mac's address, so LAN traffic goes straight to the proxy. That is for a homelab with a domain; in Home mode (no domain, the default) it is optional and only blocks ads, through [Ad blocking on the tailnet](<Ad blocking on the tailnet.md>).

<!-- BEGIN homelab:generated (./homelab docs rewrites this block) -->
| | |
|---|---|
| Service | `adguard-home` in `compose/network.yaml` (project `homelab_network`) |
| Image | `adguard/adguardhome:latest` |
| Category | Network |
| Starts with `./homelab up` | Yes (`./homelab up`) |
| Address | https://ads.example.com (LAN, through Nginx Proxy Manager) |
| On this machine | http://localhost:3003 (`ADGUARD_PORT`) |
| Data | `data/appdata/adguard-home/conf` → `/opt/adguardhome/conf`<br>`adguard-work (volume)` → `/opt/adguardhome/work` |
| Updates | Nightly at 4 AM, with a copy of its data first |
<!-- END homelab:generated -->

## Purpose

- LAN DNS server on port 53 of the Mac (192.168.1.10).
- One rewrite, `*.example.com` → 192.168.1.10, so every hostname works at home without a trip through Cloudflare.
- Network-wide ad and tracker blocking.

## Setup

1. Setup › **Set up AdGuard** (or `./homelab adguard setup`) answers the first-run wizard: admin pages on port 80 and DNS on 53 (the container maps them to 3003 and 53 on the Mac), with a generated login saved as `ADGUARD_USER` and `ADGUARD_PASSWORD`. By hand instead: the wizard at http://localhost:3002 with those two ports, then put the login you made in Settings. Afterwards, **Sign-in details** on its page shows the user name and copies the password.
2. Settings › DNS settings: set the upstream servers and bootstrap servers ([Networking](<../../docs/Networking.md>)).
3. `./homelab domain setup` adds the rewrite (Filters › DNS rewrites).
4. Point each device's DNS at 192.168.1.10, or, for every Tailscale device at home and away, install [Ad blocking on the tailnet](<Ad blocking on the tailnet.md>).
5. On the Mac itself: `./homelab domain resolver` (Setup › This Mac finds its apps by name) makes it look up every `*.example.com` name here, also with a VPN on. It asks for the Mac password once.

## How it works

- One Go program is both the DNS server (port 53, TCP and UDP) and the web admin (container port 80, `3003` on this Mac). There is no database server: settings are one YAML file, and the query log and statistics are files in the work folder.
- Each query is checked against the DNS rewrites, your custom rules, and the blocklists (downloaded and refreshed on a timer). A rewrite answers with its address, a blocked name gets an empty answer (`0.0.0.0` in the default mode), and everything else goes to the upstream servers and is cached.
- Every device whose DNS is 192.168.1.10 uses it. The wildcard rewrite is how `*.example.com` reaches Nginx Proxy Manager without leaving the house.
- The CLI talks to its HTTP API (`/control/...`) with `ADGUARD_USER` and `ADGUARD_PASSWORD` to add and update the rewrite.

## Where things live

| What | Where |
|---|---|
| Settings, upstreams, rewrites, filter lists, users | `data/appdata/adguard-home/conf/AdGuardHome.yaml` → `/opt/adguardhome/conf/AdGuardHome.yaml` |
| Query log | `adguard-work` volume → `/opt/adguardhome/work/data/querylog.json` |
| Statistics | `/opt/adguardhome/work/data/stats.db` |
| Downloaded blocklists | `/opt/adguardhome/work/data/filters/` |
| Web sign-in sessions | `/opt/adguardhome/work/data/sessions.db` |

## Everyday use

- **Dashboard:** queries, the blocked share, and the top clients and domains. How long statistics are kept is under Settings › General settings.
- **Query Log:** what a device looked up and why it was blocked or allowed. Each row has buttons to block or unblock that domain.
- **Filters › DNS blocklists:** add lists (Add blocklist › Choose from the list) and check for updates.
- **Filters › Custom filtering rules:** one-off rules, such as `@@||example.com^` to allow a domain or `||ads.example.com^` to block one.
- **Filters › DNS rewrites:** the `*.example.com` rewrite lives here. Add your own for LAN devices, such as a printer.
- **Settings › Client settings:** name devices by address, so the log shows "Kitchen iPad" instead of 192.168.1.x.
- **Pause ad blocking:** the homelab app's AdGuard Home page, *Ad blocking*, for 5 minutes, 30 minutes or 1 hour. It ends by itself, and names are still looked up meanwhile.
- **Setup guide:** how to point each kind of device at it.
- **Which address to give the devices:** the homelab app's AdGuard Home page, *Your devices' DNS*, shows it large with **Copy**, whether it answers there right now, and the steps for the router, iPhone and iPad, a Mac and a Windows PC. It offers an address only when it answers. `./homelab adguard check` ends with the same: *Their DNS, or your router's DNS setting: …*, or *leave their DNS on Automatic* when nothing on the home network reaches it.
- **Devices with Tailscale:** the page's Tailscale address is the Mac's own (the Tailscale app on the Mac) when it runs and AdGuard Home's DNS listens on every address, else the homelab's Tailscale container's. The Mac's own connects to phones directly; the container's often only through a relay. Devices still set up with the container's address keep working. With a domain, `./homelab adguard names tailnet` makes the `*.example.com` rewrite lead to the Mac's own Tailscale address too ([Tailscale](<Tailscale.md#tailscale-on-the-mac-itself-with-a-domain>)).

## The DNS relay

On a machine whose container engine doesn't let the house reach AdGuard Home's own port (ISSUE-0029: it answers at `127.0.0.1`, and nothing on the home network reaches it at the machine's address), the homelab can answer the house itself.

- **In the app:** AdGuard Home's page › *Your devices' DNS* › **Answer the house from this Mac** (this PC, this machine) does the same as the commands below, says *Turning on…*, and shows the address once the house reaches it, or why the relay couldn't take port 53, with **Try again**. Home's DNS warning has the same button. Once the house reaches it, **Set up your devices…** walks the router (or each device), keeping the machine's address, and a check that a real device's lookup arrives.
- `./homelab adguard relay on` publishes AdGuard Home's DNS on `127.0.0.1` only (`ADGUARD_DNS_BIND_IP`), starts it again there, and switches the relay on (`ADGUARD_DNS_RELAY=true`). The agent's relay reads its switch every 2 seconds and starts answering at once; `./homelab adguard relay` runs it in Terminal instead. It keeps where it answers, or why it can't, in `data/dns-relay.json` for the page.
- The relay listens on this machine's home-network address, port 53, over UDP and TCP, and passes each lookup to AdGuard Home on `127.0.0.1:53` as it is, then the answer back. It reads no names and keeps only the address of the last device it answered, with the time, for the setup's **Check a device** step. It answers only home-network, tailnet and local addresses, 256 lookups at a time, each within 5 seconds, and follows a new address from the router within 30 seconds.
- **Never on a Mac:** the owner's Mac refused it port 53 (Dec 1, 2026: `bind: permission denied`). macOS lets a program that isn't an administrator take a port below 1024 only on every address at once, and the relay asks for one. So on a Mac nothing offers it: `./homelab adguard relay on` says so and changes nothing, Settings has no switch for it, Home's DNS warning has no **Answer the house** button, and AdGuard Home's page offers **Apps' names on Tailscale › Use Tailscale** in its place, which runs `./homelab adguard names tailnet` (the why on its ⓘ). A relay switched on before still shows its switch, so it can go off.
- AdGuard Home then sees every lookup from the house as coming from one address, so its per-device statistics lump them together, as with ad blocking on the tailnet.
- `./homelab adguard check` says whether it is on, and whether the house reaches it (*What to give the phones and computers*).
- `./homelab adguard relay off` switches the relay off, and it lets port 53 go within seconds (it reads its switch every 2 seconds); then AdGuard Home's DNS goes back on every address.

## Connects to

- Sends every `*.example.com` name to [Nginx Proxy Manager](<Nginx Proxy Manager.md>) on this Mac.
- [Ad blocking on the tailnet](<Ad blocking on the tailnet.md>) passes it the lookups of every Tailscale device, once the tailnet's DNS setting points at this machine's tailnet address. In Home mode that is the only way devices use it: no address depends on it, so it is an optional pick (**Ad blocking**).
- [Tailscale](<Tailscale.md>) uses it as the split-DNS nameserver for `example.com`, so the names work away from home.
- `./homelab domain setup` writes the rewrite through its API with `ADGUARD_USER` and `ADGUARD_PASSWORD`. `ADGUARD_PORT` (3003) and `ADGUARD_SETUP_PORT` (3002) are its ports on this Mac; `HOMELAB_DOMAIN` is the rewritten name.
- [Uptime Kuma](<../security/Uptime Kuma.md>) checks both its web page and a real lookup ([Monitoring](<../../docs/Monitoring.md>)).
- Without it, `./homelab domain setup --dns hosts` writes the names into `/etc/hosts` instead ([Networking](<../../docs/Networking.md>)).

## Tinkering ideas

- Settings › Client settings: give a child's device its own client with blocked services (Filters › Blocked services lists them), Safe Search, or parental control, leaving everyone else alone.
- Filters › DNS blocklists › Add blocklist › Choose from the list: add a malware or tracker list and watch the blocked share on the dashboard.
- Settings › DNS settings: compare the upstream modes (load balancing, parallel requests, fastest IP address) by the average processing time on the dashboard.
- Settings › DNS settings: turn on DNSSEC validation.
- Custom filtering rules with `$client`, such as `||youtube.com^$client=192.168.1.42`, to block a domain for one device only.
- Query Log: filter by one device for a day to see how chatty it is.

## Useful commands

The API takes the admin login from `.env` (`ADGUARD_USER`, `ADGUARD_PASSWORD`). `dig` against 192.168.1.10 asks AdGuard directly; a blocked name answers `0.0.0.0`.

```zsh
./homelab logs adguard-home -f
./homelab compose adguard-home restart adguard-home
dig npm.example.com @192.168.1.10
dig doubleclick.net @192.168.1.10
curl -s -u admin:<password> http://localhost:3003/control/status
curl -s -u admin:<password> http://localhost:3003/control/rewrite/list
curl -s -u admin:<password> "http://localhost:3003/control/querylog?limit=20"
```

## API

- Sign-in: HTTP basic auth with the admin login (`ADGUARD_USER`, `ADGUARD_PASSWORD`).
- Base URL: `http://localhost:3003/control` on this Mac.
- Example: `curl -s -u admin:<password> http://localhost:3003/control/stats`.
- Reference: the OpenAPI file in the [openapi folder](https://github.com/AdguardTeam/AdGuardHome/tree/master/openapi) of the source repo.

## Learn more

- [AdGuard Home wiki](https://github.com/AdguardTeam/AdGuardHome/wiki)
- [Source on GitHub](https://github.com/AdguardTeam/AdGuardHome)
- [Image on Docker Hub](https://hub.docker.com/r/adguard/adguardhome)

## Backup

`data/appdata/adguard-home/conf` (settings, rewrites, filter list choices) is in the Homelab AppData job. The query log and statistics (`adguard-work` volume) are not backed up.

## Troubleshooting

| Symptom | Fix |
|---|---|
| Won't start: port 53 in use | Something on the Mac holds 53, usually Internet Sharing. Turn it off |
| Admin page unreachable after the wizard | The admin port was set to something other than 80. Set `http.address: 0.0.0.0:80` in `conf/AdGuardHome.yaml` and restart |
| A device can't open `*.example.com` | Its DNS is not 192.168.1.10. Check with `dig npm.example.com @192.168.1.10` |
| The Mac can't open `*.example.com`, often with a VPN on | `./homelab domain resolver --apply` |
| A site is broken by blocking | Query log › find the blocked request › Unblock |
| It answers on the Mac (`127.0.0.1`) but no device reaches it at the Mac's address, and Home says *nothing on your home network reaches it* | Leave the devices' DNS on Automatic so the house stays online. With OrbStack: System Settings › Privacy & Security › Local Network › OrbStack on, then `orb stop` and open OrbStack again. Ad blocking on the tailnet (`./homelab install tailnet-dns`) doesn't go through the home network at all (ISSUE-0029) |
