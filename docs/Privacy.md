# Privacy

Homelab Wizard runs on your own computer, and its iPhone and iPad app shows and controls it. The maker runs no server, has no account for you, and receives nothing: no analytics, no crash reports.

## The iPhone and iPad app

- **What it talks to:** the one computer you paired it with, over https, and, to see whether they answer, the addresses of the apps on that computer. No one else: no analytics, no advertising, no crash reports to the maker.
- **What it keeps on the device:** the pairing's key, in the Keychain, never synced; if you use Finances, a sealed copy to read away from home, encrypted with a key that never leaves the device and left out of backups; and small settings. Unpairing deletes the key and the copies.
- **The camera** reads the pairing code, and takes a photo of a receipt or a card when you ask. The photo goes to your computer only.
- **Face ID or Touch ID** is checked by the device. The app only learns yes or no.
- **Notifications** are shown by the device from what your computer says.
- **The sample homelab** is made up and part of the app. Looking around it sends nothing.

## The computer

Every outside address Homelab Wizard itself contacts. What each request carries, and how its key is kept: [Security](<Security.md#what-leaves-this-computer-and-on-whose-click-november-2026>).

**By itself, on every homelab:**

| Asks | For | It learns |
|---|---|---|
| GitHub (`api.github.com`, `github.com`) | Updates to Homelab Wizard, every 15 minutes | Which build is asked for |
| GitHub (`api.github.com`, `github.com`) | The list of critical security holes in the apps' images, once a day at most | Nothing of yours: everyone gets the same list, and it is compared on your computer |
| Each app's image registry (Docker Hub, GitHub's, Quay) | The apps, when installed and each night | Which app and version |
| Alpine Linux's package servers, and GitHub | Two small parts the homelab builds itself: the database copier and the proxy's CrowdSec check | Nothing of yours |

**By itself, once you set up what needs it:**

| You set up | Asks | It learns |
|---|---|---|
| Ad blocking (AdGuard Home) | Cloudflare and Quad9, for every name your devices look up that isn't blocked or yours | The names looked up, encrypted on the way. AdGuard Home's own page lets you pick another. When AdGuard Home stops answering, `1.1.1.1` and `9.9.9.9` are asked for a made-up name, to tell whose fault it is |
| Alerts on the phone (ntfy) | `ntfy.sh`, to wake an iPhone | That an alert is waiting. Its words, a film's name among them, stay on your computer |
| A domain | Cloudflare (`api.cloudflare.com`, and its resolver `1.1.1.1` every 15 minutes) | Your apps' names and home address, with your token |
| A domain | The registry that keeps its ending's names (Verisign for `.com`), once a week, and daily in its last weeks, to see when it runs out. Which registry comes from a list at IANA (`data.iana.org`) | The name you bought, such as `example.com`. Never an app's address. IANA hears no name |
| An outside heartbeat | The ping address you pasted, every 15 minutes | That the computer is up, and which checks fail, by name. A failing app's name can include your domain |
| Backups | The cloud drive or folder you picked | Encrypted copies |
| Alerts on the web page | Your browser's push service (Apple, Google, Mozilla or Microsoft) | That an alert was sent. Its words, a film's name among them, are encrypted |
| A bank connection | SimpleFIN Bridge or Plaid (`production.plaid.com`), once a day | Which account to read. Nothing of yours is sent but its key |
| A Logo.dev key | Logo.dev (`img.logo.dev`), once per name | The name of a shop, service or payee. Never an amount or a person |
| TorBox | TorBox (`api.torbox.app`), up to every minute, and its file servers while something plays | Which releases you want or play, with your key |
| Saved Cloudflare, Hardcover and Comic Vine keys | Their own service, every 6 hours, to see that the key still works | The key |
| Game requests | GitHub (`raw.githubusercontent.com`), every 90 days, on **Connect apps** | Nothing of yours: lists of which games exist |
| Library, for music | LRCLIB (`lrclib.net`), MusicBrainz (`musicbrainz.org`), Cover Art Archive, iTunes, Amazon, AlbumArt.org and Last.fm; AcoustID, only with its `fpcalc` tool installed | Songs' and albums' titles, artists and lengths, from new music or a cleanup. AcoustID gets a song's sound fingerprint. Never a file |
| Library, for books | Google Books and Open Library, and Hardcover (`api.hardcover.app`, `assets.hardcover.app`) with your key | A book's title, author and ISBN. Never a file |
| Library, for comics, with your Comic Vine key | Comic Vine (`comicvine.gamespot.com`) | A series' name, and your key. Never a file |
| Library > Requests | TMDB (`image.tmdb.org`), once for each small picture | Which films and shows the pictures are of. The computer asks, never your phone. A search, or a list you add, goes to Seerr, on this computer, which asks TMDB for it |

**Only when you click:**

| You click | Asks | It learns |
|---|---|---|
| **Ask**, beside the calculator | The company whose key you pasted (Claude, OpenAI or Google) | Your question, today's date and your categories' names. Never an amount, a payee or an account. With Ollama, nothing leaves the computer |
| **Update prices**, for cards | TCGdex (`api.tcgdex.net`) | A card's name |
| **Get the real logo** | That company's own website | Nothing but the visit |
| What an update brings | GitHub (`api.github.com`) | Which app |
| Install ffmpeg for Library, on a Mac or Linux PC without Homebrew | Its builder (`ffmpeg.martin-riedl.de`) | Nothing but the download |
| Install Ollama, or get a model for it | Homebrew, then Ollama's own library | Which model. What you ask it later stays on the computer |
| Install Python or ffmpeg, with Homebrew or winget on the computer. The Mac app brings its own Python | Homebrew or winget, from its own servers | What is being installed |
| Library's first music job, once, where the app has no Python of its own (Windows, Linux, and the Mac download for both processors until its first update) | Python's package index (`pypi.org`), for the music tools | Which tools. Each download is checked before it is used |
| Set up Docker, on Linux | Docker (`download.docker.com`) and GitHub | Nothing but the download |
| `homelab mac-check` in Terminal, with slskd running | `ipinfo.io`, once from this computer and once through the VPN, to see that the two differ | Both addresses, and nothing else |

What a company keeps of a question is in its own terms; Google may use what is asked with a free key to improve its products.

The apps you install (Immich, Jellyfin and the rest) make requests of their own, such as film details and map tiles. Tailscale's service knows your devices, not what passes between them.

Some apps also tell their makers how they are used. Homelab Wizard turns that off in Changedetection.io, Docmost, Dozzle, Duplicati, Feishin, Lidarr, Navidrome, Open WebUI, Pocket ID, Prowlarr, Radarr, Sonarr, Stirling PDF, Tailscale, and the search inside Karakeep and Linkwarden. With Tailscale's log off, its support may not be able to help with this computer. To send it again, set `TAILSCALE_NO_LOGS=false` in `.env` and run `homelab install tailscale --apply`.

These still tell their makers something:

| App | Sends | Turn it off |
|---|---|---|
| CrowdSec, in every homelab | To `api.crowdsec.net`: each attack it catches (the attacker's address, which rule caught it and when), an id for your CrowdSec, and the rules and versions it runs. The shared list of known attackers comes back | Left on, for that list |
| Bazarr, until **Connect apps** next runs, which turns it off | To Google Analytics: an id for your install, and its version and those of Sonarr, Radarr and the system | In its settings, under Analytics |
| Homarr | To `hog.homarr.dev`, once a week: an id for your install, its version, and counts of what is set up. No names or addresses | In its settings: *Help us improve Homarr* |
| Kavita | From a day after it is installed: which features are used, how many files, and its version, system, processor and memory. No file names | In its settings, under General: *Allow Anonymous Usage Collection* |
| Syncthing | When it crashes: its version and what it was doing, with no file names. It asks before it sends usage figures | In its advanced settings: *Crash Reporting Enabled* |
| Cloudflare Tunnel | When it fails: the error and its version | It has no switch for this |

Two are not settled: Linkwarden and Tdarr. Nothing was found that says whether they report their use, or that they don't. The others were checked in their makers' documents or published source, not by watching what they send.

## Questions

Open an issue on [GitHub](https://github.com/Snooper42/homelab-wizard/issues). Leave your own addresses and names out: it's public.
