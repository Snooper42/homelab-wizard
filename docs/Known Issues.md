# Known Issues

Open issues, risks, and items to verify on the Mac. Close an issue by moving it to Resolved with the date and what fixed it.

**How an item's status reads (the reliability reset, Nov 27, 2026):** a fix can be `MERGED` (on main, CI green against fakes: it proves the logic, not the machine), then `READY FOR MAC VERIFICATION` (the owner has the exact commands and expected output, in the item's **Verify** line), then `VERIFIED` (the owner ran it on the real machine and pasted the output back). Only the owner's pasted output makes an item `VERIFIED`; CI passing never does. "To verify" in the table below means none of these yet.

**The quickest way through them:** `./homelab mac-check`, then [the short sittings](<Testing.md#short-sittings-for-known-issues>). *Seen with* another item means one look answers both; it stays open until that look. *Not needed for 1.0* says why.

| ID | Title | Severity | Status |
|---|---|---|---|
| ISSUE-0001 | Custom proxy image not yet built on the Mac | High | Verified on Linux, to verify on the Mac |
| ISSUE-0002 | Client addresses for LAN requests through OrbStack | Low | To verify |
| ISSUE-0003 | Duplicati writing into the Proton Drive folder | High | VERIFIED (Dec 11, 2026, v0.58.9) |
| ISSUE-0004 | Domain automation not yet run against the live services | Medium | Partly verified, to verify |
| ISSUE-0005 | Scheduled jobs not yet run under launchd | Medium | VERIFIED (Dec 11, 2026, v0.58.9) |
| ISSUE-0006 | No alert when OrbStack itself is down | Medium | Fixed, to verify |
| ISSUE-0007 | Nothing starts after a restart until someone logs in | Medium | Accepted; doctor now says it (READY FOR MAC VERIFICATION) |
| ISSUE-0008 | With a domain, each device's DNS is set by hand | Low | Accepted |
| ISSUE-0009 | MoneyMatter runs Intel-only images under Rosetta | Low | Accepted |
| ISSUE-0010 | Immich machine learning runs on the CPU | Low | Accepted |
| ISSUE-0011 | Alerts reach the phone only on the home network | Medium | Fixed, to verify |
| ISSUE-0012 | Linux host profile not yet run on the Steam Machine | Medium | To verify |
| ISSUE-0013 | Windows host profile not yet run on the Windows PC | Medium | To verify |
| ISSUE-0014 | Release builds not yet opened on a Mac, a Windows PC, or SteamOS | Medium | Partly verified, to verify |
| ISSUE-0015 | App wiring and the menu bar item not yet run against real apps | Medium | Wiring VERIFIED (Dec 11–12, 2026, v0.59.3), but for the Usenet server; the menu bar half READY FOR MAC VERIFICATION; seen with ISSUE-0177 |
| ISSUE-0016 | Duplicati jobs, restores, and repairs through its API not yet run against the real image | High | VERIFIED (Dec 11, 2026, v0.58.9) |
| ISSUE-0017 | Updates from the app not yet run on the Mac | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0191 |
| ISSUE-0018 | Disk space readings not yet compared on the Mac | Low | VERIFIED (Dec 11, 2026, v0.58.9) |
| ISSUE-0019 | A cloud drive's own quota cannot be read | Low | Accepted |
| ISSUE-0020 | Vaultwarden web vault shows a black screen in LibreWolf | Low | Accepted |
| ISSUE-0021 | Installing and updating the app on Windows and Linux not yet run everywhere | Medium | To verify |
| ISSUE-0022 | A rollback brings back the image, not the data the newer version changed | Medium | Resolved |
| ISSUE-0023 | Nextcloud's default port is the phone companion's | Low | Resolved |
| ISSUE-0025 | A home-only app could stay on the internet, unnoticed | High | VERIFIED (Dec 11, 2026, v0.58.9) |
| ISSUE-0024 | The homelab's own records in `data/` were not in the off-site backup | Medium | Resolved |
| ISSUE-0026 | AdGuard Home's DNS could stop while its page answered, unnoticed | High | Fixed; watchdog half VERIFIED (Dec 11, 2026); the outage test READY FOR MAC VERIFICATION; not needed for 1.0: the test takes the house's DNS down |
| ISSUE-0030 | Phones reached the homelab's Tailscale only through a relay, even at home | Medium | Fixed (the Mac's own Tailscale); READY FOR MAC VERIFICATION |
| ISSUE-0031 | The iPad loses all internet while Tailscale is connected; tailnet traffic still works | Medium | Open (not the homelab's code); one lead: the house account's managed Screen Time web filter |
| ISSUE-0029 | The house couldn't reach AdGuard Home at the Mac's address, and nothing said so | High | Detection fixed, READY FOR MAC VERIFICATION; cause open, narrowed to port 53; the relay can't take port 53 on a Mac |
| ISSUE-0028 | AdGuard Home's one upstream dropped lookups (`unexpected EOF`) | Medium | VERIFIED (Dec 11, 2026, v0.58.9) |
| ISSUE-0027 | Every device lost DNS when the Mac's address moved, while every check passed | High | VERIFIED (Dec 11, 2026, v0.58.9) |
| ISSUE-0032 | The Mac's app mirrored on another computer not yet run between two real computers | Medium | READY FOR MAC VERIFICATION; not needed for 1.0: needs a second computer |
| ISSUE-0033 | Syncthing over the tailnet not yet run with a real phone away from home | Medium | READY FOR MAC VERIFICATION; not needed for 1.0: needs a phone away from home |
| ISSUE-0034 | TV's missing episodes from Sonarr not yet compared with a real Sonarr | Low | READY FOR MAC VERIFICATION |
| ISSUE-0035 | Audiobooks' match through Audiobookshelf not yet run against a real Audiobookshelf | Low | READY FOR MAC VERIFICATION |
| ISSUE-0036 | The inbox's check of a download with Radarr and Sonarr not yet run against the real apps | Low | READY FOR MAC VERIFICATION; not needed for 1.0: long, and optional |
| ISSUE-0038 | `homelab notes` not yet run against the real Syncthing, CouchDB, Deno and an iPad | Medium | READY FOR MAC VERIFICATION; not needed for 1.0: long, and optional |
| ISSUE-0037 | CouchDB for Obsidian's LiveSync not yet reached from a real iPhone or iPad over the tailnet | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0039 | Comics' match against Comic Vine not yet run against the real Comic Vine | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0299 |
| ISSUE-0040 | Filing comics not yet run with the real ComicTagger, Komga and Kavita | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0299 |
| ISSUE-0041 | Decypharr from the Store not yet started on a real Mac with a real TorBox key | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0311 |
| ISSUE-0042 | Decypharr's wiring to Sonarr, Radarr and Bazarr not yet run against the real apps | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0311 |
| ISSUE-0043 | The weekly link check and Links card not yet run against the real Decypharr and TorBox | Medium | VERIFIED |
| ISSUE-0044 | The foreign-dub rule from Connect apps not yet run against the real Sonarr and Radarr | Low | VERIFIED |
| ISSUE-0045 | slskd from the Store not yet started on a real Mac with a real Soulseek login | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0046 | DroppedNeedle and its wiring not yet run against the real app, slskd and the Mac's Music | High | READY FOR MAC VERIFICATION |
| ISSUE-0048 | The first run's Welcome not yet run on a fresh folder on a real Mac | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0107 |
| ISSUE-0049 | Install OrbStack with Homebrew, and Home mode on the Mac's own Tailscale, not yet run on a real Mac | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0107 |
| ISSUE-0050 | The sidebar's resizing, Categories fold and the back bar not yet tried in the real Mac app | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0110 |
| ISSUE-0051 | An app to add's shorter page not yet tried with a key already in the real `.env` | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0184 |
| ISSUE-0052 | An app's page: the version from its image and the Updates schedule not yet tried on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0053 | Backups' count and Skipped not yet checked against the real Mac's 18 apps | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0173 |
| ISSUE-0054 | Connect apps' sheet not yet checked against the real Mac's DroppedNeedle and LazyLibrarian links | Low | READY FOR MAC VERIFICATION |
| ISSUE-0055 | Analytics' disk per app, from the volumes' sizes, not yet read on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0063 | Fix it's new sheet not yet run on the real Mac | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0112 |
| ISSUE-0058 | Fix it and Prowlarr's 502 in Gluetun's network not yet tried on the real Mac | High | READY FOR MAC VERIFICATION |
| ISSUE-0060 | Analytics' sort keeping its place not yet tried in the real Mac app | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0147 |
| ISSUE-0064 | Settings' sidebar corner, pinned search and Apps not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0169 |
| ISSUE-0067 | Update apps' rows not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0114 |
| ISSUE-0066 | Home's More… items doing nothing in the real Mac app | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0054 |
| ISSUE-0068 | Finances' eye on the web page: a bare *403 Forbidden* | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0078 |
| ISSUE-0078 | Saving Finances through the proxy refused by CrowdSec (too_many_args) | High | READY FOR MAC VERIFICATION |
| ISSUE-0079 | Storage's split bar and Measure now not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0076 | Remove old containers' rows not yet seen against the real Mac's old containers | Low | READY FOR MAC VERIFICATION |
| ISSUE-0083 | Job panels opened onto a raw command log | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0114 |
| ISSUE-0081 | Restore test Passed on the card above a failed log (too few settled files) | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0173 |
| ISSUE-0082 | Store page overlap on Open WebUI not reproduced in the preview | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0106 |
| ISSUE-0080 | Analytics' Processor counting only the apps (3.6% on a Mac at 61%) | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0077 | Updating left on Home's tiles after the updates finished | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0114 |
| ISSUE-0074 | The window's frame shifting between Settings and the other screens: the fix not yet seen on the real Mac | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0285 |
| ISSUE-0075 | Home steady while Update all runs, not yet watched on the real Mac | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0114 |
| ISSUE-0073 | Finances' third-wide cards in a split window not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0182 |
| ISSUE-0072 | Settings › Library's grouped settings not yet seen against the real Mac's `.env` | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0169 |
| ISSUE-0069 | Settings' fields in one column, Saved and Restart, not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0169 |
| ISSUE-0071 | Settings › Alerts' Quiet hours picker and Alerts sent not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0070 | Setup's Not needed and Access's tidier rows not yet tried on the real Mac | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0174 |
| ISSUE-0065 | Settings' General, This Mac, Appearance and the disk colours not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0057 | An app to add's new page not yet looked at in the real Mac app | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0106 |
| ISSUE-0059 | Free space with what macOS purges, and the Mac's memory in use, not yet read on the real Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0061 | Library went black after a resize: what failed to draw not yet seen | Medium | READY FOR MAC VERIFICATION; not needed for 1.0: only if its error shows |
| ISSUE-0062 | Homelab Wizard's own memory: the smaller logos not yet measured on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0056 | Setup's three stages and Worth doing not yet seen on the real Mac's steps | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0174 |
| ISSUE-0047 | Finances' show-amounts eye refused (403) in the Windows app showing the Mac: cause not yet seen | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0078 |
| ISSUE-0084 | Library's Not set up, Folder not found, Hide and Games not yet seen against the real Mac's drive | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0085 | Library Overview's covers not yet read from the real Mac's libraries | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0204 |
| ISSUE-0086 | Library's pages on one shell not yet seen in the real Mac app | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0204 |
| ISSUE-0087 | Games' box art not yet read from the real Mac's RomM | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0097 |
| ISSUE-0088 | Library's new front page, folds and Music's album table not yet seen with the real Mac's libraries | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0089 | Movies' and TV's tables and shrink filters not yet seen with the real Mac's libraries and Tdarr | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0090 | Remove extras… offered extras and a shrink's work file as copies (fixed); the .tidy-new files left on the Mac not yet looked at | High | READY FOR MAC VERIFICATION |
| ISSUE-0091 | Measure now's time on the real Hobbies drive not yet seen after the parallel walk | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0079 |
| ISSUE-0097 | Games' platforms fold and table not yet seen with the real Mac's RomM folder | Low | READY FOR MAC VERIFICATION |
| ISSUE-0093 | Audiobooks' and Comics' folds and tables not yet seen with the real Mac's libraries | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0298 |
| ISSUE-0095 | Library's one-line job cards and TV's counts not yet seen against the real Mac's TV library | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0100 |
| ISSUE-0092 | Books' review line and table not yet seen with the real Mac's Calibre library | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0205 |
| ISSUE-0094 | Update apps' shorter list not yet seen against the real Mac's apps; Calibre-Web, qBittorrent and Audiobookshelf staying behind not yet explained | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0114 |
| ISSUE-0113 | The app's own hover bubbles, in place of the system's that stayed on screen, not yet seen in the real Mac app | Low | READY FOR MAC VERIFICATION |
| ISSUE-0096 | A long trackpad swipe back not yet tried on the real Mac's trackpad | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0098 |
| ISSUE-0098 | Diagonal two-finger strokes no longer going Back or Forward not yet tried on the Mac's trackpad | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0099 | The battery saver's 20 minutes on battery before it pauses anything not yet tried on the real Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0138 | Renewing the certificate and rerunning a backup from Home's number, not yet tried against the real Mac | High | READY FOR MAC VERIFICATION; seen with ISSUE-0133 |
| ISSUE-0144 | Pinchflat: YouTube channels saved for Jellyfin | Low | READY FOR MAC VERIFICATION; not needed for 1.0: an optional app |
| ISSUE-0145 | Dispatcharr: live TV in Jellyfin | Low | READY FOR MAC VERIFICATION; not needed for 1.0: an optional app |
| ISSUE-0139 | A failed off-site job showed Duplicati's own error, six lines of it | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0173 |
| ISSUE-0140 | Safari's tab showed a grey letter, not the shield | Low | READY FOR MAC VERIFICATION |
| ISSUE-0141 | Home's Needs you says why a backup failed, and what to do | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0193 |
| ISSUE-0142 | Library and Finances turned on or off, from the Welcome and in Settings | Low | READY FOR MAC VERIFICATION |
| ISSUE-0143 | Home kept every app under Your own apps after a lost answer | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0146 | An off-site backup that failed could only be tried again, with nothing to say how far it was | High | READY FOR MAC VERIFICATION; seen with ISSUE-0193 |
| ISSUE-0147 | Analytics on an iPad counted the processor in single cores | Low | READY FOR MAC VERIFICATION |
| ISSUE-0148 | The homelab's memory is one figure | Low | READY FOR MAC VERIFICATION |
| ISSUE-0149 | Library jobs left hidden browsers running | Low | READY FOR MAC VERIFICATION |
| ISSUE-0150 | Download apps kept running by one request nothing was found for | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0372 |
| ISSUE-0151 | Apps nobody uses sleep, and wake when opened | Low | READY FOR MAC VERIFICATION |
| ISSUE-0152 | SeerrNG: one request for a book and its audiobook | Low | READY FOR MAC VERIFICATION; not needed for 1.0: an optional app |
| ISSUE-0153 | ROMarrNG: games on the same request page | Low | READY FOR MAC VERIFICATION; not needed for 1.0: an optional app |
| ISSUE-0154 | Comics fetched by Kapowarr, and filed from Downloads | Low | READY FOR MAC VERIFICATION; not needed for 1.0: an optional app |
| ISSUE-0155 | Apps already running here move in with one button | Low | READY FOR MAC VERIFICATION; not needed for 1.0: nothing to move |
| ISSUE-0156 | An audiobook asked for while the download apps rest could wait for good | Low | READY FOR MAC VERIFICATION; not needed for 1.0: an optional app |
| ISSUE-0157 | Languages to keep took codes only, and a change never reached Tdarr | Low | READY FOR MAC VERIFICATION |
| ISSUE-0158 | Backups and an app's page were long to scroll on a phone | Low | READY FOR MAC VERIFICATION |
| ISSUE-0159 | All apps was thirteen screens on a phone | Low | READY FOR MAC VERIFICATION |
| ISSUE-0160 | All apps put your own apps under a page of suggestions | Low | READY FOR MAC VERIFICATION |
| ISSUE-0161 | A narrow window cut the names in Budgets, Podcasts and Books | Low | READY FOR MAC VERIFICATION |
| ISSUE-0162 | Words printed over each other on a sideways or very small iPhone | Low | READY FOR MAC VERIFICATION |
| ISSUE-0163 | Home: a count printed over a category's name in a narrow window | Low | READY FOR MAC VERIFICATION |
| ISSUE-0164 | Phone: a stack's name broke in two, and a device's lists were cut | Low | READY FOR MAC VERIFICATION |
| ISSUE-0165 | Finances' forms: titles whole and level | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0235 |
| ISSUE-0166 | New stack on a phone turned on its side | Low | READY FOR MAC VERIFICATION |
| ISSUE-0167 | Library: an item's buttons on a phone turned on its side | Low | READY FOR MAC VERIFICATION |
| ISSUE-0168 | Keep or let go and All activity: buttons out of sight in a low window | Low | READY FOR MAC VERIFICATION |
| ISSUE-0169 | Settings jumped as something changed, and Save covered the title | Low | READY FOR MAC VERIFICATION |
| ISSUE-0170 | The apps' one sign-in could only be set up in a terminal | Low | READY FOR MAC VERIFICATION |
| ISSUE-0171 | A lost computer could only be brought back in a terminal | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0172 | Back up now could sit at one line for hours | High | READY FOR MAC VERIFICATION; seen with ISSUE-0193 |
| ISSUE-0173 | Backups: what needs a look is first, with its button | Low | READY FOR MAC VERIFICATION |
| ISSUE-0174 | Setup on the web page: steps with nothing to press, and no way to clear Home's card | Low | READY FOR MAC VERIFICATION |
| ISSUE-0175 | The web page's Face ID lock: another app answered in the phone's place, and it asked over and over | High | READY FOR MAC VERIFICATION |
| ISSUE-0176 | Small things that made people stop, screen by screen | Low | READY FOR MAC VERIFICATION |
| ISSUE-0177 | One app, several programs in Activity Monitor | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0370 |
| ISSUE-0178 | Checking the books opened a hidden browser | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0149 |
| ISSUE-0179 | The calendar's first week sat under the wrong weekdays | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0262 |
| ISSUE-0180 | An update ran again and again when two copies of the app were on one Mac, and blocked installing apps | High | READY FOR MAC VERIFICATION |
| ISSUE-0181 | Login Items showed a black "homelab" on a new Mac | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0195 |
| ISSUE-0182 | The Dashboard left empty space beside its cards at some widths | Low | READY FOR MAC VERIFICATION |
| ISSUE-0183 | Songs listed as file names, and three smaller things | Low | READY FOR MAC VERIFICATION |
| ISSUE-0184 | An app waiting for a key said it twice, and Other apps was one long list | Low | READY FOR MAC VERIFICATION |
| ISSUE-0185 | On an iPhone, Goals, Calendar, the Watchlist and Music's steps wrapped or left gaps | Low | READY FOR MAC VERIFICATION |
| ISSUE-0186 | On an iPhone, the ad-blocking warning gave commands to type | Low | READY FOR MAC VERIFICATION |
| ISSUE-0187 | An update to a folder the app made never went in, and came up again without end | High | READY FOR MAC VERIFICATION |
| ISSUE-0188 | Library was a blank page while the Mac waited for Allow on a drive | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0189 | A Mac without the media drive could not use its own disk, and Duplicati would not install | High | READY FOR MAC VERIFICATION; seen with ISSUE-0107 |
| ISSUE-0190 | An update from a phone left the Mac asking about its drive, with nobody told | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0375 |
| ISSUE-0191 | On a phone an update was hard to find, and gave no sign of how far it was | Low | READY FOR MAC VERIFICATION |
| ISSUE-0192 | On a Mac, the app's new homelab files never went in | High | READY FOR MAC VERIFICATION; seen with ISSUE-0187 |
| ISSUE-0193 | Backups into a cloud drive's folder failed on old files kept online only | High | READY FOR MAC VERIFICATION |
| ISSUE-0194 | Checking Downloads sat full at 15 of 15 | Low | READY FOR MAC VERIFICATION |
| ISSUE-0195 | Login Items kept a black "homelab" while Homelab Wizard was off there | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0370 |
| ISSUE-0196 | An app installed from the web page had no secure address | High | READY FOR MAC VERIFICATION |
| ISSUE-0197 | Analytics' arrow slid down between its rows | Low | READY FOR MAC VERIFICATION |
| ISSUE-0198 | Home's cards show a mark, and pressing it fixes what's wrong, not yet seen on the Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0199 | What's new's own page, not yet seen after a real update | Low | READY FOR MAC VERIFICATION |
| ISSUE-0136 | A photo and a paper added from an iPhone or iPad's Safari, not yet tried on real ones | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0137 | A backup started on the web page, followed to its end, not yet seen on a real iPad | High | READY FOR MAC VERIFICATION; seen with ISSUE-0193 |
| ISSUE-0135 | The web page updating Homelab Wizard, and an alert's buttons opening it, not yet tried on a real Mac, iPhone and iPad | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0132 | The web page on an iPhone: a tab goes to its first page, Settings as a list, and Home's cards on an iPad, not yet seen on real ones | Low | READY FOR MAC VERIFICATION |
| ISSUE-0134 | Problems on an app's page, and the look through every log, not yet tried against the real Mac's apps | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0133 | The domain's certificate renewed with a new Cloudflare token, not yet tried against the real Cloudflare and Let's Encrypt | High | READY FOR MAC VERIFICATION |
| ISSUE-0131 | Send a report from an iPad, and a click on Home's number, not yet tried against the real Mac's apps | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0130 | Files dropped on the window and added to Paperless-ngx, Immich and Library, not yet tried on the Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0128 | The Ask box, with a real key from Claude, OpenAI or Google, not yet tried on the Mac | Low | READY FOR MAC VERIFICATION; not needed for 1.0: needs an AI key of your own |
| ISSUE-0129 | ReadMeABook, one request for an audiobook from its page to Audiobookshelf, not yet tried on the Mac | Low | READY FOR MAC VERIFICATION; not needed for 1.0: an optional app |
| ISSUE-0126 | A person's own Homelab on their phone, from the code to Finances locked with Face ID, not yet tried on a real iPhone | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0125 | Home's cards as links and Backups' one list of what was skipped, not yet seen with the real Mac's apps | Low | READY FOR MAC VERIFICATION |
| ISSUE-0124 | OrbStack stopped or stuck: the alert and the night's jobs, not yet tried on the real Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0123 | An export without passwords, tokens and keys, not yet read over with the real apps' tables | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0122 | A new Pocket ID's first account, and its way in with no passkey, not yet seen on the Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0121 | Watching a container that isn't the homelab's, not yet tried on the real ones | Low | READY FOR MAC VERIFICATION |
| ISSUE-0120 | The web page's own lock (Face ID), and its sidebar, calculator and shortcuts, not yet tried on a real iPad | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0175 |
| ISSUE-0119 | Alerts from the web page itself, on an iPad, an iPhone and a browser, not yet received on a real one | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0116 | Putting back AdGuard Home's settings, which never worked, not yet tried on the real Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0117 | A double-click along the top of the window, and the web page's sidebar on an iPad, not yet tried on the real ones | Low | READY FOR MAC VERIFICATION |
| ISSUE-0118 | Library, Update Apps, installs and Connect apps on the iPhone and iPad, not yet seen on a real one | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0100 | TV's missing episodes, one row a show, not yet seen with the real Mac's Sonarr | Low | READY FOR MAC VERIFICATION |
| ISSUE-0108 | Settings › Devices, Setup and Backups › Skipped: a line a row, not yet seen on a real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0109 | Calibre-Web Automated in Calibre-Web's place: the move, the ingest folder and Send to Kindle not yet run on a real Mac | High | READY FOR MAC VERIFICATION |
| ISSUE-0107 | Jellyfin installing itself from the Welcome, and a new Mac set up from zero, not yet seen on a real Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0106 | An app's Store page: the install over its header, and Install for an app that runs | Low | READY FOR MAC VERIFICATION |
| ISSUE-0111 | The iPhone app's Home cards and hidden amounts, level with the Mac's, not yet seen on the real iPhone | Low | READY FOR MAC VERIFICATION |
| ISSUE-0115 | Lidarr's albums through TorBox, as real songs, not yet tried on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0114 | Update apps' simple list, and Apply new settings' own sheet, not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0112 | Update apps and Fix it while they run and once done, and Fix it's disk row, not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0110 | The sidebar customized in place, and on the right, not yet tried in the real Mac app | Low | READY FOR MAC VERIFICATION |
| ISSUE-0105 | Update apps comparing each image with its registry not yet seen with the real Mac's apps | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0114 |
| ISSUE-0330 | The nightly SQLite copies were made, and loaded by nothing: not yet rebuilt on a real Mac | High | MERGED |
| ISSUE-0104 | Home's cards, one line each, and back by themselves after the apps couldn't be read, not yet seen on the real Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0103 | The finished install's Ready card, and the sign-in sheet without Update apps' rows, not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0106 |
| ISSUE-0102 | Update apps fetching first and touching only the apps with a new image, and Home's cards when a figure can't be read, not yet seen on the real Mac | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0114 |
| ISSUE-0101 | Library's Podcasts page not yet seen with the real Mac's podcasts folder and Audiobookshelf | Low | READY FOR MAC VERIFICATION |

Library and Finances from Dec 21, 2026 (Lane B, ISSUE-0200 to 0299); the table above takes the system side's (Lane A, ISSUE-0104 to 0199):

| ID | Title | Severity | Status |
|---|---|---|---|
| ISSUE-0350 | Install got no ffmpeg on a Mac without Homebrew | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0353 | The green button on a wide screen, not yet seen on the owner's | Low | READY FOR MAC VERIFICATION |
| ISSUE-0355 | Home's second column on a wide window, not yet seen on a real homelab | Low | READY FOR MAC VERIFICATION |
| ISSUE-0369 | Testing the homelab took scripts pasted into Terminal | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0368 | Fix all changed everything at once, and nothing showed that it took | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0374 |
| ISSUE-0367 | Updating Gluetun left Prowlarr, qBittorrent and slskd *Not answering* | High | READY FOR MAC VERIFICATION |
| ISSUE-0366 | *Turn on…* opened Login Items with nothing there to switch on | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0370 |
| ISSUE-0377 | Duplicati's restore leaves out links that point outside a folder, and says it completed | Medium | Open |
| ISSUE-0376 | A start of the apps that hangs still holds up the nightly backup and updates | Medium | Open |
| ISSUE-0341 | Apps' keys read from their own folder only, not yet seen with the real apps | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0134 |
| ISSUE-0340 | Move out and Move in, not yet run on a real Mac | Medium | MERGED |
| ISSUE-0375 | An update started from a phone stopped with the app's window closed, and took the web page with it | High | READY FOR MAC VERIFICATION |
| ISSUE-0374 | Library never ran out of things to tidy | High | READY FOR MAC VERIFICATION |
| ISSUE-0373 | An app asleep didn't wake when opened by its own address | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0372 | The download apps start at night or for a request, not by day | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0371 | What each app holds, and stopping several at once, not yet seen on the owner's | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0370 | macOS never took Homelab Wizard as a background item, so two ran | High | READY FOR MAC VERIFICATION |
| ISSUE-0365 | Giving qBittorrent 5.3 its password changed nothing | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0364 | An update behind a VPN that was down said only *Something went wrong* | Low | READY FOR MAC VERIFICATION |
| ISSUE-0363 | A removed app's database and cache kept running | Low | READY FOR MAC VERIFICATION |
| ISSUE-0362 | Library's History listed faults as done, not yet seen on the owner's | Low | READY FOR MAC VERIFICATION |
| ISSUE-0361 | Fix all gave only numbers, and no bar or *Stop* on another device | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0374 |
| ISSUE-0360 | A removed standard app was called broken, and *Fix it* installed it again | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0359 | Music filed as an audiobook, and albums nobody could name | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0358 | Setup's button for Ollama and its model, not yet pressed on a real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0357 | Podcasts looked after in the app's own code, not yet seen with the real Audiobookshelf | Low | READY FOR MAC VERIFICATION |
| ISSUE-0356 | A second *homelab* came and went every minute | Low | READY FOR MAC VERIFICATION |
| ISSUE-0352 | One Homelab Wizard with its window open too, not yet seen on the owner's Mac | High | READY FOR MAC VERIFICATION; seen with ISSUE-0370 |
| ISSUE-0351 | Python built into the Mac app, not yet seen on a real Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0314 | A music setup made on Python 3.10 moves to a newer one, not yet seen on a real computer | Low | READY FOR MAC VERIFICATION |
| ISSUE-0354 | An app that lost its drive for a moment kept running with its library gone | High | READY FOR MAC VERIFICATION |
| ISSUE-0313 | Links TorBox dropped went unseen while the download apps rested | High | VERIFIED (Dec 27, 2026) |
| ISSUE-0312 | Nothing said so when no request arrived | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0311 | Requested movies and shows never arrived | High | READY FOR MAC VERIFICATION |
| ISSUE-0306 | A better film that never arrived is tried again from another copy, not yet seen on the real homelab | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0305 | Fix all in Library, not yet run on the real libraries | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0374 |
| ISSUE-0307 | Book names from the real title, not yet run on the real Calibre library | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0374 |
| ISSUE-0308 | Author pictures, narrator names and collections in Audiobookshelf, not yet run on the real one | Low | READY FOR MAC VERIFICATION |
| ISSUE-0310 | Songs named, and *(clean)* off album names, not yet run on the real library | Low | READY FOR MAC VERIFICATION |
| ISSUE-0309 | Film series collections in Jellyfin, not yet run on the real one or seen in Infuse | Low | READY FOR MAC VERIFICATION |
| ISSUE-0300 | Best versions: requests, the library's links and dropped links, not yet run on the real homelab | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0304 | Album names lose notes about the copy, not yet run on the real library | Low | READY FOR MAC VERIFICATION |
| ISSUE-0318 | Decypharr's links are checked before they play, not yet seen on the real homelab | High | READY FOR MAC VERIFICATION |
| ISSUE-0319 | The download apps rested with episodes still missing, and forgot what was tried | High | MERGED |
| ISSUE-0320 | A full drive had good downloads deleted and their releases refused for good | High | MERGED |
| ISSUE-0329 | *Play without Decypharr*, not yet turned on at the real homelab | Medium | MERGED |
| ISSUE-0328 | After a new domain or tailnet name, most of the library's links kept the old address and stopped playing | High | MERGED |
| ISSUE-0327 | *Ready to watch* alerts, not yet seen on the real homelab | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0326 | Playing a title without Decypharr, not yet tried with TorBox or a player | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0378 | Requests › Coming up, not yet seen on the real homelab | Low | READY FOR MAC VERIFICATION |
| ISSUE-0325 | Requests › Missing episodes, not yet used on the real homelab | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0324 | Requests › Add a list, not yet used on the real homelab | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0323 | Library › Requests, not yet used on the real homelab or a real iPhone | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0322 | A book asked for could be downloaded again after Library filed it | Medium | MERGED |
| ISSUE-0321 | Films and TV could fill the drive as whole files, though they come as links | High | MERGED |
| ISSUE-0317 | Audiobook series set right in Audiobookshelf, not yet run on the real library | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0374 |
| ISSUE-0316 | Free up space: TV on the drive becomes TorBox links, not yet run on the real library | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0303 | Links TorBox dropped, found every day and renewed first, not yet seen on the real library | Medium | READY FOR MAC VERIFICATION; not needed for 1.0: can't be seen before Jan 21, 2027 |
| ISSUE-0315 | Requests put themselves right: refused copies, new shows, resting search sites, broken downloads; not yet seen on the real homelab | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0302 | Clean albums swapped for explicit ones, not yet run from the app on the real library | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0301 | A requested film came back as its trailer | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0300 |
| ISSUE-0215 | Free software in Home › Subscriptions, not yet seen with the owner's own programs | Low | READY FOR MAC VERIFICATION |
| ISSUE-0216 | A book from Downloads added by Calibre-Web, not yet seen with the real one | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0217 | The calculator, not yet seen on the Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0218 | Reports for any dates, rules, past budgets and the month's bills, not yet seen on the real plan | Low | READY FOR MAC VERIFICATION |
| ISSUE-0219 | Moving in from Monarch, Mint or YNAB with one file, not yet run on a real export | Low | READY FOR MAC VERIFICATION; not needed for 1.0: needs an export from another finance app |
| ISSUE-0220 | Library's New row, search, picture sizes and videos that won't open, not yet seen on the real drive | Low | READY FOR MAC VERIFICATION |
| ISSUE-0221 | Investments: money put in told from gain, not yet seen on the real accounts | Low | READY FOR MAC VERIFICATION |
| ISSUE-0222 | Library's Not watched, not yet seen with the real Jellyfin | Low | READY FOR MAC VERIFICATION |
| ISSUE-0223 | Finances' saved reports, not yet seen on the real plan | Low | READY FOR MAC VERIFICATION |
| ISSUE-0224 | Investments set against the market, not yet seen with the real Ghostfolio | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0271 |
| ISSUE-0225 | Library's drive saying when it fills, not yet seen on the real drive | Low | READY FOR MAC VERIFICATION |
| ISSUE-0226 | One shop by month, a budget covered from another, and a charge that came twice, not yet seen on the real plan | Low | READY FOR MAC VERIFICATION |
| ISSUE-0227 | Recurring transactions added or skipped with a tap, and saving after a payment lost its ID, not yet seen on the real plan | Low | READY FOR MAC VERIFICATION |
| ISSUE-0228 | Transactions file themselves | Low | READY FOR MAC VERIFICATION |
| ISSUE-0229 | A paycheck typed into Transactions was counted twice | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0227 |
| ISSUE-0230 | Adding a transaction on the phone took the long form for a card or a day | Low | READY FOR MAC VERIFICATION |
| ISSUE-0231 | Finances: pages slid when a kind was picked, and cards left empty space between them | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0182 |
| ISSUE-0232 | A transaction added away from home was lost | Low | READY FOR MAC VERIFICATION |
| ISSUE-0233 | Finances: arranging the Dashboard was fiddly | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0266 |
| ISSUE-0234 | In a browser, pop-ups ran past the window and Esc did nothing on an iPad | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0291 |
| ISSUE-0235 | Finances' forms were wide and long | Low | READY FOR MAC VERIFICATION |
| ISSUE-0236 | Paychecks didn't say what each account comes to | Low | READY FOR MAC VERIFICATION |
| ISSUE-0237 | A balance that is off didn't say why | Low | READY FOR MAC VERIFICATION |
| ISSUE-0238 | The inbox filed replaced albums back into Music | Low | READY FOR MAC VERIFICATION |
| ISSUE-0239 | Finances didn't say what can be spent today | Low | READY FOR MAC VERIFICATION |
| ISSUE-0240 | Finances on an iPhone was screens of scrolling, and its charts didn't answer a touch | Low | READY FOR MAC VERIFICATION |
| ISSUE-0241 | A show's page in Library was a list of file names | Low | READY FOR MAC VERIFICATION |
| ISSUE-0242 | Tonight, something to watch by time and mood, not yet seen with the real Jellyfin | Low | READY FOR MAC VERIFICATION |
| ISSUE-0243 | Returns, refunds and free trials on the Dashboard, not yet used on the owner's own | Low | READY FOR MAC VERIFICATION |
| ISSUE-0244 | Which card to use, from the rewards typed in, not yet used at a till | Low | READY FOR MAC VERIFICATION |
| ISSUE-0245 | Carry on, one shelf of what you're partway through, not yet seen with the real Jellyfin and Audiobookshelf | Low | READY FOR MAC VERIFICATION |
| ISSUE-0246 | Ripped songs read now and then for silent damage, not yet run on the real music drive | Low | VERIFIED (Dec 27, 2026) |
| ISSUE-0247 | Transactions asked in plain words, and the year in review, not yet seen with the owner's own | Low | READY FOR MAC VERIFICATION |
| ISSUE-0248 | Keep or let go, not yet run on the real library, Radarr and Sonarr | Low | READY FOR MAC VERIFICATION |
| ISSUE-0249 | Scan a receipt, not yet run on a real receipt | Low | READY FOR MAC VERIFICATION |
| ISSUE-0250 | Finances: Apple Pay adds the transaction itself | Low | READY FOR MAC VERIFICATION |
| ISSUE-0251 | Finances: every screen as tidy as Paychecks, and shorter on a phone | Low | READY FOR MAC VERIFICATION |
| ISSUE-0252 | Complete a set: films missing from a series | Low | READY FOR MAC VERIFICATION |
| ISSUE-0253 | The phone's Transactions list takes too much scrolling | Low | READY FOR MAC VERIFICATION |
| ISSUE-0254 | An iPhone opens a list over Add a transaction | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0230 |
| ISSUE-0255 | Net worth without the repeats, and a card for each goal | Low | READY FOR MAC VERIFICATION |
| ISSUE-0256 | A month to swipe through on the phone, and tidier Budgets, Recurring and Library | Low | READY FOR MAC VERIFICATION |
| ISSUE-0257 | Transactions keeps up with years of history, and a clear first day | Low | READY FOR MAC VERIFICATION |
| ISSUE-0259 | An emblem for every brand that showed only its name | Low | READY FOR MAC VERIFICATION |
| ISSUE-0260 | Music cleanup: copies, artists under several names, missing songs, leftovers | Low | READY FOR MAC VERIFICATION |
| ISSUE-0258 | A transaction added too soon could replace the whole history | High | READY FOR MAC VERIFICATION |
| ISSUE-0261 | The category list was cut off by the form on an iPad | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0262 | A narrow window squeezed the calendar, holdings and money flow | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0263 | The forecast's card ran its date into the amount | Low | READY FOR MAC VERIFICATION |
| ISSUE-0264 | A new credit card offered banks only, not stores | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0265 | Going back landed on Overview, and the browser's lists covered text fields | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0266 | Only the Dashboard could be arranged, and accounts had no order of your own | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0267 | Hidden amounts still told how things stood | High | READY FOR MAC VERIFICATION |
| ISSUE-0268 | An account's page showed little more than its balance | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0269 | Nowhere to keep a credit score | Low | READY FOR MAC VERIFICATION |
| ISSUE-0270 | Net worth read a few months ahead, not years | Low | READY FOR MAC VERIFICATION |
| ISSUE-0271 | Investments compared with one ticker at a time | Low | READY FOR MAC VERIFICATION |
| ISSUE-0272 | Nothing said whether this month's spending runs ahead | Low | READY FOR MAC VERIFICATION |
| ISSUE-0273 | Budgets took a form to change, and never said what was left to budget | Low | READY FOR MAC VERIFICATION |
| ISSUE-0274 | Bank Sync was hard to find, and missing on iPad and phone | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0276 |
| ISSUE-0275 | Connecting a bank was a plain form, on the Mac only | Low | READY FOR MAC VERIFICATION |
| ISSUE-0276 | Nothing listed what the app is connected to | Low | READY FOR MAC VERIFICATION |
| ISSUE-0277 | An empty Finances page was a line of grey text | Low | READY FOR MAC VERIFICATION; not needed for 1.0: only if a page is empty |
| ISSUE-0278 | The numbers in the sidebar didn't say what to do | Low | READY FOR MAC VERIFICATION |
| ISSUE-0279 | A transaction's rule was hard to click and to read | Low | READY FOR MAC VERIFICATION |
| ISSUE-0280 | Library jumped to the top after Leave it | Low | READY FOR MAC VERIFICATION |
| ISSUE-0281 | Needs you was a wall of the same row | Low | READY FOR MAC VERIFICATION |
| ISSUE-0282 | Finances with made-up numbers | Low | READY FOR MAC VERIFICATION |
| ISSUE-0283 | A mortgage payment counts as spent | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0284 | Budgets edited on a phone weren't saved | High | READY FOR MAC VERIFICATION |
| ISSUE-0285 | Finances moved from page to page | Low | READY FOR MAC VERIFICATION |
| ISSUE-0286 | Transactions added on two devices at once were refused | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0287 | Library and Accounts moved as their parts came in | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0285 |
| ISSUE-0288 | A list's headings were hard to tap on a phone | Low | READY FOR MAC VERIFICATION |
| ISSUE-0289 | A phone turned on its side closed a list opened in Library | Low | READY FOR MAC VERIFICATION |
| ISSUE-0290 | Still to come stood in a narrow strip on the Dashboard | Low | READY FOR MAC VERIFICATION |
| ISSUE-0291 | On an iPad, a pop-up ran below the screen, its Save cut in two | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0292 | Comics: a refused Comic Vine key is said, and the list shows series, not publishers | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0298 |
| ISSUE-0293 | A streamed film says its picture and sound; Send to Kindle on a book's page | Low | READY FOR MAC VERIFICATION |
| ISSUE-0294 | The web page on a folding phone (iPhone Duo): closed, turned, open | Low | READY FOR MAC VERIFICATION; not needed for 1.0: needs a folding iPhone |
| ISSUE-0295 | Genres of streamed films and shows, not yet counted on the real library | Low | READY FOR MAC VERIFICATION |
| ISSUE-0296 | A job from the Mac as one line, not yet seen on the owner's iPad | Low | READY FOR MAC VERIFICATION |
| ISSUE-0297 | A film or show asked for never came, and only said Requested | High | READY FOR MAC VERIFICATION; seen with ISSUE-0311 |
| ISSUE-0298 | Comics: nowhere to add the Comic Vine key on an iPad, and no covers | Low | READY FOR MAC VERIFICATION |
| ISSUE-0299 | Collected comics said "no issue number", and filing needed ComicTagger | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0214 | The redrawn logos (Royal Caribbean, Fidelity, American Express, Truly Nolen), not yet seen on the owner's own accounts | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0259 |
| ISSUE-0212 | The logos of subscriptions and payees, not yet seen on the owner's own transactions | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0259 |
| ISSUE-0208 | Filing games already on the drive for RomM, and its Undo, not yet run on the real games | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0200 | slskd's folder in Needs you, and each album in the apps' folders filed by itself, not yet seen on the real Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0201 | The bank read by itself each day not yet seen on the real Mac with a real SimpleFIN link | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0202 | Games from Downloads filed into RomM's folders, not yet seen on the real Mac | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0213 | A book sent from the phone to one person's Kindle, not yet seen with the real Calibre-Web and a real Kindle | Medium | READY FOR MAC VERIFICATION |
| ISSUE-0211 | Library's big jobs only at the Mac, not yet seen on the real phone | Low | READY FOR MAC VERIFICATION |
| ISSUE-0210 | Whose each account is, shared bills, and each member's own reminders, not yet seen with the real household | Low | READY FOR MAC VERIFICATION |
| ISSUE-0209 | Pending charges from the bank, and what's on the cards already, not yet seen with the real banks | Low | READY FOR MAC VERIFICATION |
| ISSUE-0207 | Finances' new Investments line, bills to settle, goals and Your banks, not yet seen on the real plan | Low | READY FOR MAC VERIFICATION |
| ISSUE-0206 | Logos in Finances after the logo service asks once more, not yet seen on the real plan | Low | READY FOR MAC VERIFICATION; seen with ISSUE-0259 |
| ISSUE-0205 | Library's genre menu and its phone dropdown, not yet seen with the real library | Low | READY FOR MAC VERIFICATION |
| ISSUE-0204 | Library's new front page, with Games and Podcasts in the drive's bar, not yet seen on the real Mac | Low | READY FOR MAC VERIFICATION |
| ISSUE-0203 | A bank read through Plaid not yet seen on the real Mac with real Plaid keys | Medium | READY FOR MAC VERIFICATION; seen with ISSUE-0275 |

---

## ISSUE-0317: Audiobook series, not yet run on the real library

**What was wrong:** in Audiobookshelf some books were in no series or the wrong one, one series went by two names, and an edition's word or a genre stood as a series.

**What changed:** *Fix all* has *Audiobook series*. Each book gets the series and number Audible has for that very recording, asked through Audiobookshelf's own finder. Where Audible and what's there differ, Hardcover decides, with its key; without it, the book is left. Tried with a stand-in Audiobookshelf that answers as its code does, not with a live one.

**On the Mac**, an iPad or an iPhone:

1. Library › **Fix all…** lists *Audiobook series* with how many. The first look takes a second or two a book. Press the number: each book, its series now and the one it gets. If they're right, press **Fix all**; it does every part listed.
2. Audiobookshelf › Series: no series named after an edition or a genre, and books that had none are in theirs.
3. Library › History: **Undo** beside *Audiobook series* puts them back.

**Receipt:** `ISSUE-0317: ___ books set right; wrong names gone yes/no; still wrong: ___`

## ISSUE-0316: Free up space, not yet run on the real library

Library › TV › *Free up…* swaps episodes on the drive for TorBox links, each once a link at least as good has opened as whole video. Sonarr moves the old files to its recycle bin. Tried with stand-ins for Sonarr, TorBox and the drive only.

**On the Mac**, with *Best versions* on:

1. Library › TV: within the hour *TV on your drive* says how much could go. Press **Free up…**, untick all but one small show, press **Swap 1**.
2. *Freeing up space* counts up, a season at a time. Play a few of the episodes in Infuse.
3. Once it's done, *Sonarr's recycle bin* says how much it holds. Settings › Storage says the same, under the drive. Press **Empty…** twice: the drive has that much more free.
4. On the iPhone, or in a browser: the same rows, with no button.

**Receipt:** `ISSUE-0316: ___ of ___ episodes swapped; they play yes/no; ___ GB back; no button on the iPhone yes/no`

## ISSUE-0350: Install got no ffmpeg on a Mac without Homebrew

**What was wrong:** Library's **Install** for ffmpeg had no build to fetch, so without Homebrew it could only fail.

**What changed:** it fetches one pinned build for the Mac's or Linux PC's processor, checked before it is unpacked or run. Tried on Linux with the real download; not on a Mac.

**On the Mac:** only on one without Homebrew's ffmpeg: Library › Overview › **Install** beside ffmpeg. It ends with a tick, and `~/.homelab-media/bin/ffmpeg -version` names a version.

**Receipt:** `ISSUE-0350: Install finished yes/no, ffmpeg version ___`

## ISSUE-0353: The green button on a wide screen, not yet seen on the owner's

On an ultrawide screen the green button filled it, and most of it was empty. From 2,000 points wide, it now makes the window 1,600 wide and as tall as the screen; pressed again, it goes back. Option-click still gives full screen. A narrower screen keeps macOS's own button. A window of the test's own does this on GitHub's Mac, whose screen is small, so a wide one is the test's word for it.

**Verify:** on the wide screen, press the green button, press it again, then Option-click it.

**Expect:** the window stands as tall as the screen and about half as wide; it goes back to its size and place; then it fills the screen.

**Receipt:** `ISSUE-0353: green button fits yes/no, goes back yes/no, Option gives full screen yes/no`

## ISSUE-0369: Testing the homelab took scripts pasted into Terminal

The owner (Dec 27) wanted a button for it that can be trusted. Home › More… › *Test everything* runs every check of the watchdog's, says what passed by name and what needs you, and leads to each one's fix. It changes nothing. *Copy result* runs `homelab mac-check`, only on the homelab's own computer.

**Verify:** Home › More… › **Test everything**, open *Drives*, then **Copy result** and paste it somewhere.

**Expect:** your drives by name under *Drives*; the pasted text is `mac-check`'s lines, with no name or address.

**Receipt:** `ISSUE-0369: checks shown yes/no, … passed, the pasted lines yes/no`

## ISSUE-0375: An update started from a phone stopped with the app's window closed

Told to quit with its window closed, the app only marked itself as stopped and waited for something to happen before it looked. So the update gave up on it, its background part had already ended, and the web page answered with an error. Now the app is woken until it has closed, and ends anyway should its window not; the update waits longer than that takes, starts the background part again when the new version didn't go in, and the phone says why.

The version that is running does the updating, so this counts from the update after the one that brings it.

**Verify:** with the window on the Mac closed and an update waiting, press **Update** on your phone.

**Expect:** the page says it is updating, then comes back on the new version within a few minutes, with nothing done at the Mac.

**Receipt:** `ISSUE-0375: updated from the phone yes/no, from ___ to ___`

## ISSUE-0374: Library never ran out of things to tidy

The owner (Dec 28) wants one full tidy, then a list that ends at nothing, with new files right by themselves. Some fixes led to another at the next look: a book's title took up to three rounds, an unknown publisher was swapped for another for ever, and an audiobook joined its second series only after its neighbours had. Each is now followed to its end in one go, tried on thousands of made-up libraries. After a Fix all, what comes later is set right that night, where what came the first day used to wait for a second press. A cover nothing better exists for is looked for once a month, not at every check.

On Dec 29 one series on the owner's shelf had its books named five ways: with the series and a number first, with *Book Four of …* after, or only the series and a number. Each now gets its own title, with the series and its place in their fields and one spelling of the series. A title that is only a number needs a Hardcover key in Settings. Tried on made-up books, not yet on the owner's.

**Verify:** Library › **Try one** on two or three lines first. If they are right, **Fix all**, and look again the next morning.

**Expect:** *Library is tidy*, or only what is under *Not fixed*, with why. The number doesn't grow back.

**Receipt:** `ISSUE-0374: left after Fix all ___, left the next morning ___`

## ISSUE-0373: An app asleep didn't wake when opened by its own address

One asleep woke only from Homelab Wizard; a bookmark, or an app on a phone, found nothing there. Now the agent answers on a sleeping app's port, starts the app on the first real visit, and gives the port back to Docker first. A browser sees *Opening…* and then the app; a phone's app waits for its answer. Checks (Uptime Kuma, the watchdog) don't wake it. Sonarr, Radarr, Lidarr and Bazarr wake the same way while they rest. So does every address in Nginx Proxy Manager that goes to the app, typed in by hand too: the proxy goes to that port while the app is down. Where homelab can't set that up (no Nginx Proxy Manager sign-in in Settings, or Linux with Docker Engine), the app isn't put to sleep by itself. Starting a sleeping app from OrbStack or Docker itself, not Homelab Wizard, finds its port taken.

**Verify:** wait until **Stirling PDF** says *Asleep* on Home (two hours unused). Then open its saved address in the browser; do the same with one from Nginx Proxy Manager.

**Expect:** both show *Opening Stirling PDF…*, then Stirling PDF itself, with nothing pressed.

**Receipt:** `ISSUE-0373: opened by itself yes/no, by its Nginx Proxy Manager address yes/no`

## ISSUE-0372: The download apps start at night or for a request, not by day

The owner (Dec 28) wants Sonarr, Radarr and the rest up only for a job. They rested already, but woke every 12 hours at any hour, every 6 for a request nobody had, and one opened by hand kept all of them up for up to 12. Now they look once a night, at 1:00, for an hour. A new request, or a download that broke, still wakes them by day. One opened by hand keeps them up for three hours. If the computer was off at night, they look the next evening.

**Verify:** in the afternoon, with nothing downloading and nothing asked for that day, open Home › **Media automation**.

**Expect:** Sonarr, Radarr and Prowlarr say *Resting*. Ask for a film in Seerr: within a minute or two they run, and rest again once it is there.

**Receipt:** `ISSUE-0372: asleep by day yes/no, woke for a request yes/no, asleep after yes/no`

## ISSUE-0371: What each app holds, and stopping several at once

The owner (Dec 28) wanted every running app with its memory, sorted, and stopped alone or together. Home › Analytics › Memory now lists them under *Running now*, each with its own database and cache counted in. Stop takes those along too: before, an app you stopped left them running, and holding memory.

**Verify:** Home › Analytics › **Memory**. Tick two apps you don't need now, press **Stop 2 apps** twice, wait until both are gone from the list, then press **Undo**.

**Expect:** the total at the top goes down by about what the two held; after Undo both are back and open as before.

*Resting now*, under the list, has the apps homelab put to rest and what each held before; a running download app says what it is up for.

**Receipt:** `ISSUE-0371: before ___ GB, after ___ GB, both back after Undo yes/no, Resting now says ___ given back`

## ISSUE-0370: macOS never took Homelab Wizard as a background item, so two ran

**What was wrong:** the owner's Mac (Dec 27, 0.77.5) listed a black "homelab" in Login Items, no Homelab Wizard, and two of them in memory. macOS refuses an app's own background item without an Apple Developer ID (*Operation not permitted*), whatever is switched on in the list: a Mac on GitHub with the real download said the same (Dec 28). The app then went back to its old helper, a second program.

**What changed:** the app itself opens at login, which macOS takes without a Developer ID, starts the one program that stays, and leaves. launchd still starts that one again after a crash. Its job is kept out of `~/Library/LaunchAgents`, so Login Items has the app alone; macOS keeps a record of the old helper, switched off. An update moves over by itself: its window blinks once as the one that stays takes it. Where the app isn't in the list, *Turn on…* now puts it there. `app/packaging/one-row-smoke.sh` checks it on each Mac build with the real download: from the old helper, after a crash, quit and opened again, and in a session with no job yet. It found that a startup still waiting for the media drive outlived a crash as a second homelab; one now ends with what started it. What it can't do is log in: that the app opens no window then is for a real Mac.

**Verify:** update, open the app, and wait a minute. Look at System Settings › General › Login Items & Extensions, and at a memory list with the window closed. Then restart the Mac.

**Expect:** Homelab Wizard once, with its icon, under *Open at Login*, and no black "homelab"; one Homelab Wizard in memory. After the restart no window opens, the menu bar icon is there, and the apps start.

**Receipt:** `ISSUE-0370: in Login Items ___, homelab gone yes/no, in memory ___, after the restart: window opened yes/no, apps started yes/no`

## ISSUE-0368: Fix all changed everything at once, and nothing showed that it took

The owner (Dec 27) couldn't trust one press that changes a whole library. An opened line now has *Try one*: the first of its list only, the library read again after, *Checked* or why not, and *Undo*. Fix all reads each library it changed again too, and says *checked* only of what is no longer found.

**Verify:** Library › **Fix all…**, press a number, then **Try one**. Look at that one in its app, then press **Undo**.

**Expect:** one thing under *Tried* with *Checked*, right in its app; after Undo it is as before and back in the list.

**Receipt:** `ISSUE-0368: one changed yes/no, right in the app yes/no, Undo put it back yes/no`

## ISSUE-0367: Updating Gluetun left Prowlarr, qBittorrent and slskd *Not answering*

They live in Gluetun's network. Docker keeps them in the old one when Gluetun is made again or restarted, so they ran and nothing reached them (the owner's Mac, Dec 27, 0.77.0; the same seen with Docker 29.10 on a test computer). A plain restart then stops them. Now whatever updates or restarts Gluetun brings them back after it, and the watchdog does if anything else restarted it. Nothing leaves outside the VPN meanwhile.

**Verify:** Gluetun's page › **Restart**, and wait two minutes.

**Expect:** Prowlarr, qBittorrent and slskd *Up*, without touching them.

**Receipt:** `ISSUE-0367: Prowlarr, qBittorrent and slskd back by themselves yes/no`

## ISSUE-0366: *Turn on…* opened Login Items with nothing there to switch on

On the owner's Mac (Dec 27, 0.76.10, after the list was reset) macOS answered *Operation not permitted*: a person had to allow Homelab Wizard first. The app then took its own entry out and opened the list, which held only the black "homelab". The entry now stays to be switched on, the old helper works until then and goes after, and any other refusal is said in macOS's own words. That macOS waits for approval is read from its answer; its own word for it (*requires approval*) wasn't seen there. A Mac on GitHub registers a stand-in app each run, new and after an old helper (`TestLoginItemForReal`).

**Verify:** Home's number, or Settings › General › Login Items: **Turn on…**, switch **Homelab Wizard** on, and come back to the app. Then restart the Mac.

**Expect:** Login Items lists Homelab Wizard with its icon and no black "homelab"; a memory list has one Homelab Wizard.

**Receipt:** `ISSUE-0366: Homelab Wizard in the list yes/no, homelab gone yes/no, one in memory yes/no`

## ISSUE-0365: Giving qBittorrent 5.3 its password changed nothing

From 5.3 qBittorrent reads its sign-in under `[WebUI]` in its settings file, not `[Preferences]`. *Give qBittorrent its password* wrote the old place, then read it back there and called it right. Both now follow the file's own version, and the button tries the password before saying it works. On the owner's homelab the sign-in worked once the password was moved there by hand (Dec 27); the button itself is not yet seen there.

**Verify:** if *Connect apps* says qBittorrent keeps its own password, press **Give qBittorrent its password**, then **Connect again**.

**Expect:** qBittorrent under *Connected*, and its page opens with the password in its *Sign-in details*.

**Receipt:** `ISSUE-0365: qBittorrent signs in: yes/no`

## ISSUE-0364: An update behind a VPN that was down said only *Something went wrong*

qBittorrent, SABnzbd, slskd and Prowlarr can go through Gluetun, and can't start again while it isn't healthy. Their update stopped them for nothing. They are now left as they were, and the row says *The VPN isn't connected: fix Gluetun first*.

**Verify:** the next time *Update apps* can't update one of them, read its row.

**Expect:** that line while Home says Gluetun is unwell, and the app still running.

**Receipt:** `ISSUE-0364: what the row said: ___`

## ISSUE-0363: A removed app's database and cache kept running

Remove took only the app's own container, so MoneyMatter's server, database, cache and rates stayed up. What nothing else here needs now goes with it. Data stays, and installing the app again brings them all back.

**Verify:** remove MoneyMatter from its page, then run `docker ps --format '{{.Names}}' | grep -c moneymatter`.

**Expect:** `0`

**Receipt:** `ISSUE-0363: moneymatter containers left: ___`

## ISSUE-0362: Library's History listed faults as done, not yet seen on the owner's

What an app couldn't do stood under *Done*, in whole sentences. *Problems* now has each once: what was wrong, and under it what to do. *Only on the Mac* is said once under the list.

**Verify:** Library › the clock, on the Mac and on the iPad.

**Expect:** nothing under *Done* that went wrong, and no *0 empty folders*.

**Receipt:** `ISSUE-0362: problems apart yes/no, rows tidy on the iPad yes/no`

## ISSUE-0361: Fix all gave only numbers, and no bar or *Stop* on another device

"Book details 115" didn't say which books, or what would change. Each number now opens its list from the last look, on any device; looking changes nothing. How far a run is, is kept in `data/media-fix.json`, so a device that didn't start it, or a page opened again, shows the same bar, and one allowed to make changes can stop it.

**Verify:** on the iPad, Library › *Fix all…* › *Book details*. Read down the list, then press *Fix all*, reload the page and open it again. Then *Undo* for *Book details*.

**Expect:** the list says what each book becomes; the bar is still there after the reload; Undo puts the books back.

**Receipt:** `ISSUE-0361: list right yes/no (wrong ones: ___), bar after reload yes/no, Undo yes/no`

## ISSUE-0360: A removed standard app was called broken, and *Fix it* installed it again

An app the homelab starts by default (MoneyMatter, for one) counted as missing once removed: *Not installed* in red under *On the server*, a number on Home, and *Fix it* or the watchdog put it back. A removal is now kept in `data/removed.json`, and the app is one to add, as any other. Installing or starting it takes it off the list. An app that goes by itself is still said and made again.

**Verify:** remove MoneyMatter from its page, wait 20 minutes, then open Home and Finance.

**Expect:** MoneyMatter only under *Add to Finance*, and nothing on Home about it.

**Receipt:** `ISSUE-0360: MoneyMatter only under Add to Finance yes/no, stayed there yes/no`

## ISSUE-0359: Music filed as an audiobook, and albums nobody could name

Three or more long tracks counted as a book, so a box set ripped a disc at a time could go to Audiobooks. A rip's name (FLAC, EAC) or lossless files now say music. One filed before shows in *Needs you* with *Move to Music*, which uses its songs in the Trash. A folder that names its artist and album is filed by itself when a release has the same number of songs, each within 4 seconds.

**Verify:** Library › Overview › *Needs you*, half an hour after updating: *Move to Music* on the box set, *Choose album…* on what is left.

**Expect:** the box set in Navidrome and gone from Audiobookshelf; fewer albums waiting than before.

**Receipt:** `ISSUE-0359: box set in Music yes/no, gone from Audiobooks yes/no, albums still waiting: ___`

## ISSUE-0358: Setup's button for Ollama and its model, not yet pressed on a real Mac

Open WebUI and Paperless-AI needed two commands typed in a terminal before they could answer. Setup's step now installs Ollama with Homebrew and gets Llama 3.2 (about 2 GB), or gets only the model where Ollama already runs (`internal/cli/carecmd/ollama.go`). The tests use a made-up Ollama.

**Verify:** with Open WebUI installed, Settings › Setup, under *Optional*: *Install Ollama*, or *Get a model*. Without Open WebUI there is nothing to check.

**Expect:** a bar that moves to 100%, then the step under *Done*, and Llama 3.2 in Open WebUI's list of models.

**Receipt:** `ISSUE-0358: bar moved yes/no, model in Open WebUI yes/no`

## ISSUE-0357: Podcasts looked after in the app's own code, not yet seen with the real Audiobookshelf

The half-hourly look for missing episodes no longer starts Python (`internal/media/podcasts.go`). Its record is the same file as before, `~/.homelab-media/podcasts.json`.

**Verify:** `./homelab media podcasts status`, which changes nothing.

**Expect:** *N podcasts, all keeping up*, with as many podcasts as Audiobookshelf has, or the ones with episodes missing.

**Receipt:** `ISSUE-0357: podcasts: ___, all keeping up yes/no`

## ISSUE-0356: A second *homelab* came and went every minute

The background part started another copy of itself each minute to look at Library, requests and links, even with nothing to do. It now looks by itself. A Library job, the 15-minute check, backups and updates are still programs of their own while they run, so *Stop* ends only the job.

**Verify:** with nothing running in Library, type *homelab* in Activity Monitor's search and watch for three minutes.

**Expect:** the list stays the same, except for the 15-minute check.

**Receipt:** `ISSUE-0356: list stayed still yes/no`

## ISSUE-0355: Home's second column on a wide window, not yet seen on a real homelab

In a window wide enough, Home shows what needs you, what runs now and the last day's news beside the apps. A card with nothing to say isn't there, and with none the apps have the whole width. Tried with a made-up homelab only.

**Verify:** on the wide screen, press the green button and look at Home. Start a scan in Library, and go back to Home.

**Expect:** *Lately* names last night's backup and updates, the scan is under *Happening now*, and a narrow window looks as before.

**Receipt:** `ISSUE-0355: column shows yes/no, Lately is right yes/no, the scan shows yes/no, narrow window as before yes/no`

## ISSUE-0315: Requests put themselves right, not yet seen on the real homelab

Best versions sends another copy when TorBox refuses one, tells Sonarr which show a release is for when it doesn't know the name, looks again within the hour when a search site rests, and looks every 6 hours for something better than what came out in the last two weeks. A download that broke partway is handed back to Sonarr, Radarr or Lidarr after 6 hours; those in Decypharr only since #1452, before which nothing looked at them. On the owner's Mac (Dec 27, v0.77.5) 25 were still there, most likely as the three apps were asleep: a broken one now wakes them, at most every 6 hours. With every search site out, the sites are tested after half an hour and every 6 hours after; still out after 90 minutes, Home says *No search site answers*, with **Fix**. All of it was tried with stand-ins only.

Many requests at once (Dec 28): *Best versions* looked for five, waited up to two and a half minutes for them to be filed, then took the next five; each episode was opened one by one first; and Jellyfin wasn't told of what was filed after that wait, or found by Sonarr or Radarr. Now the next five are looked for each minute meanwhile (still at most 50 sent an hour), four links are opened at a time, a download not ready is looked at again each minute at first, and Jellyfin is told of each.

On the owner's Mac (Dec 28) 31 films and six shows were filed and told, and Jellyfin had seen none of the shows: it looks only after a minute with nothing new, and new files kept coming. Told for two minutes without such a minute, homelab now starts Jellyfin's library scan, unless one runs or a library folder is empty or away.

Also on Dec 28, a show Jellyfin had taken for another of a like name, and a film it had under no name: homelab now compares Jellyfin's numbers for each title with Radarr's and Sonarr's every 10 minutes, and one still wrong at the next look is matched again, once. And seasons TorBox had ready only in a release of several seasons, which Sonarr turns down: such a release is now sent to Decypharr with the episodes it is for, once for all of a show's seasons looked for together. Where two shows share a name, Sonarr can take a download's links for the other one, and they were never filed: the episodes' titles now say which show they are.

On Dec 28 nothing requested was filed for 8 hours: Decypharr held 111 albums, its list names every song of each, and homelab read only the first megabyte of it, so each round ended there. It reads up to 64 now.

**On the Mac**, or on the iPhone where it says so:

1. On the iPhone, Library › Movies › *Best versions* › **Show…**: the same list as on the Mac.
2. Press **Look now**. Within a minute or two titles move to *On the way*, or say when they're looked for again.
3. A day later, Sonarr › Activity › Queue: none of the old downloads with *qBittorrent is reporting an error*.
4. A new episode that came as *1080p TV*: a day or two later the sheet's *Arrived* has it better, if TorBox has one.
5. Ask for eight or more films in Seerr, one after another: within about 15 minutes those out at home are in Infuse, with no scan started by hand.
6. A film or show that Infuse has as something else: within about 20 minutes it has its own name and picture.
7. A show with whole seasons missing, of which TorBox has a release of all seasons: the missing ones arrive, and the episodes already there stay as they are.

**Receipt:** `ISSUE-0315: list on the iPhone yes/no; Look now: ___ arrived of ___; old errors left: ___; new episode better yes/no; asked for ___ at once, ___ in Infuse after 15 minutes; wrong name put right yes/no; seasons from a pack yes/no`

## ISSUE-0352: One Homelab Wizard with its window open too, not yet seen on the owner's Mac

**What was wrong:** with its window open, Activity Monitor listed two Homelab Wizards: the window and the background helper.

**What changed:** macOS starts the app itself at login, and its window opens and closes in that one program. Closing the window ends its page, which gives its memory back; backups, the phone's link, keep awake and the menu bar icon carry on. An older install moves over at its first opening. The window's page is still drawn by macOS's own web processes, listed under their own names while it is open.

**On the Mac:** update, open the app, and search *homelab* in Activity Monitor: one row. Close the window: the same row, any row of web content for it gone within a few seconds, and the icon stays in the menu bar. Log out and in: one row, no window. Then open the app from the Dock. Restart the Mac once: nothing holds the restart back.

**Receipt:** `ISSUE-0352: rows with the window open ___, closed ___, memory open ___ closed ___, after logging in ___, opened from the Dock yes/no, restart held back yes/no`

## ISSUE-0351: Python built into the Mac app, not yet seen on a real Mac

**What was wrong:** Library's tools and music needed a Python found or installed on the Mac.

**What changed:** the Mac app carries its own Python, with music's packages, inside the app. Nothing is installed, and nothing already on the Mac is touched. There is one download for each processor, larger because it carries Python (131 MB for Apple Silicon and 138 MB for Intel in v0.75.10, against 110 MB for the one without it); an update picks the right one.

**On the Mac:** after updating, Library › Movies › **Scan again**, with `ps -axo command | grep -i python | grep -v grep` in Terminal while it runs. Expected: the path starts with `/Applications/Homelab Wizard.app/`.

**Receipt:** `ISSUE-0351: Python runs from the app yes/no, a scan finished yes/no`

## ISSUE-0314: A music setup made on Python 3.10 moves to a newer one, not yet seen on a real computer

Pillow's security fixes need Python 3.11, so 3.10's pins went. A setup made on 3.10 is made again on a newer Python at the next music job, and put back if that fails; without a newer one, Library has one row with **Install** (Homebrew, winget) or **Get Python**. Tried on Linux with a real 3.10 setup: it moved to 3.13 with Pillow 13.0.0, beets' own library untouched. A computer already on 3.11 or newer sees no change.

**Verify:** `~/.music-cleanup/venv/bin/python -c "import sys, PIL; print(sys.version.split()[0], PIL.__version__)"` after a music job. Expected: 3.11 or newer, and `13.0.0`.

Receipt: `ISSUE-0314: Python ___, Pillow ___`

## ISSUE-0313: Links TorBox dropped went unseen while the download apps rested

**What was wrong:** The check at 05:00 found the library through Sonarr and Radarr, and only while they ran. They mostly rest then, so it saw no links at all and forgot the ones it knew were gone. What it did find was renewed only in the few minutes a day the two were up.

**What changed:** The check reads the library while they rest. When something is gone they start, and stay up until each title could be sent (30 an hour, 23 hours at most). Decypharr's page has *Fix* beside *Broken*, and *Check again* when a check was held back.

**On the Mac:** the morning after updating, run `./homelab links`. *Playing* is about as many as your films and episodes from TorBox, not 0, and *Last checked* is this morning.

**Receipt:** `ISSUE-0313: playing: …, broken: …, checked this morning: yes/no; Fix pressed: yes/no, broken after: …`

**VERIFIED (Dec 27, 2026), from the owner's pasted output of `./homelab mac-check` on the Mac, at 10:54:** *3816 play, 0 broken, checked 5 hours ago*. Nothing was broken, so *Fix* had nothing to do.

## ISSUE-0312: Nothing said so when no request arrived

**What was wrong:** When everything sent to Decypharr got stuck, requests sat at *Processing* for days. Nothing said so, and nothing tried to put it right.

**What changed:** With requests sent several times and nothing at all arriving for three hours, Decypharr is restarted by itself, at most once a day and never while something plays. If nothing comes in the next hour and a half, Home's *Needs you* says *Requests: Nothing arrives*, with *Fix*. A TorBox key that stopped working is said as that, and opens its field.

**On the Mac:** Nothing to do while requests arrive. If that line ever shows, press *Fix* and watch whether requests arrive within the hour.

**Receipt:** `ISSUE-0312: the line showed: yes/no; Fix helped: yes/no`

## ISSUE-0311: Requested movies and shows never arrived

**What was wrong:** With link files only, Decypharr drops each grab from its queue the moment it finishes, and homelab looked only there. So it never saw a request arrive, set the good copy aside as bad, and asked for a worse one, again and again. One download that failed to file also held back every request after it.

**What changed:** What was asked for comes from Sonarr's and Radarr's own history, and is found among everything Decypharr holds. A failed one no longer stops the rest. While nothing at all arrives, the best copy is sent again, never a worse one. Copies set aside by mistake are free again. The shape of Decypharr's answer was checked against a real Decypharr 2.7.2; a finished download was only tried with stand-ins.

**On the Mac:** Update, and wait 15 minutes. Films and shows that sat at *Processing* in Seerr start to appear in Infuse. A lower quality can come first and be replaced later.

**Receipt:** `ISSUE-0311: requests that arrived: ___ of ___, after ___ minutes; still waiting: ___`
## ISSUE-0305: Fix all in Library, not yet run on the real libraries

One press sets right film, episode and album names, extra copies, songs out of place and book details. Radarr and Sonarr keep what they know of a file (its quality) when it is renamed. Proved on made-up libraries: every file came back where it started after Undo.

**On the Mac:**

1. Library › **Check**, on the card at the top. It changes nothing and says how many things there are.
2. **Fix all…** lists them by kind. Press **Fix all**. The bar moves, and **Hide** leaves it running.
3. In Radarr, a film that was renamed still shows the same quality, and it plays in Infuse.
4. **Show… › Undo** on *Film names*: the old names are back. Then the same on a phone allowed to make changes.
5. Press **Fix all** on the phone at night, with the Mac plugged in and its lid open. In the morning **Check** again: only what is new is found, and *Not fixed* says why for each left.

Receipt: `ISSUE-0305: ___ found, ___ fixed, quality kept yes/no, plays yes/no, Undo on the Mac yes/no, on the phone yes/no, overnight ___ left`

## ISSUE-0306: A better film that never arrived is tried again from another copy, not yet seen on the real homelab

Best versions waited for good on a copy that was sent and never arrived. Now it notices after 2 hours and sends another; after three misses it tries again a week later. Proved with fakes.

**On the Mac:** Library › Movies › *Best versions* › **Show…**, a day after updating. A film stuck below the best quality is under *On the way*, or *Done* with its new quality.

Receipt: `ISSUE-0306: a stuck film moved on yes/no, its quality now ___`

## ISSUE-0307: Book names from the real title, not yet run on the real Calibre library

A book's title could be cut to its series' name, and the list of books to tidy failed to open. Proved with made-up books.

**On the Mac:** Library › Books › **Look…**. The list opens, and no title in it loses its own name. Untick any that look wrong before pressing **Apply**.

Receipt: `ISSUE-0307: list opened yes/no, ___ titles looked wrong`

## ISSUE-0308: Author pictures, narrator names and collections in Audiobookshelf, not yet run on the real one

Fix all fills in Audiobookshelf: a picture for each author its finder knows by that very name, one spelling for a narrator where Audible has the book under the other, and a collection for each author and genre with three or more books. Proved against a stand-in for Audiobookshelf, written from its code.

**On the Mac**, with Audiobookshelf running:

1. Library › **Check**, then **Fix all…**. *Author pictures*, *Narrator names* and *Audiobook collections* each have a number.
2. Press **Fix all**. In the audiobooks app, pull to refresh: Authors have their pictures, and each is the right person. Collections has the authors and genres.
3. **Show… › Undo** on *Audiobook collections*: they're gone, and one you made yourself is still there.

Receipt: `ISSUE-0308: ___ pictures, wrong ones ___, ___ collections, Undo yes/no, own collection kept yes/no`

## ISSUE-0310: Songs named, and *(clean)* off album names, not yet run on the real library

Music cleanup finds songs a download site signed (*[mp3xa.fm]*) and songs with no artist, title or album. The names come from the album's other songs, or from MusicBrainz where the length matches. A song nobody knows is listed and left. *(clean)* goes from album names; the songs keep a hidden note, so the album is still offered for swapping. Proved with real MP3, M4A, FLAC and Ogg files, with MusicBrainz's answers made up.

On the Mac:

1. Library › Music › *Music cleanup* › **Check**. Nothing changes.
2. *Songs to name* › **Name…**. Read the list, then **Name**.
3. *Album names to tidy* › **Rename…**. An album ending in *(clean)* loses it in Navidrome, and is still under *clean albums*.
4. **Undo** each, and look again.

Receipt: `ISSUE-0310: ___ songs named, wrong ones ___, clean gone yes/no, still offered yes/no, Undo yes/no`

## ISSUE-0309: Film series collections in Jellyfin, not yet run on the real one or seen in Infuse

Fix all makes a Jellyfin collection for each film series Radarr knows with two or more films here. Proved against stand-ins for Jellyfin and Radarr, written from Jellyfin's code.

**On the Mac**, with Radarr and Jellyfin running:

1. Library › **Check**, then **Fix all…**: *Film series* has a number. Press **Fix all**.
2. In Jellyfin, Collections has the series, each with its films. In Infuse, refresh the library and look for them.
3. **Show… › Undo** on *Film series*: they're gone, every film is still there, and a collection of yours is too.

Receipt: `ISSUE-0309: ___ series, seen in Infuse yes/no, Undo yes/no, films kept yes/no`

## ISSUE-0304: Album names lose notes about the copy, not yet run on the real library

Music cleanup also lists album names with a note about the copy in them, like *Views (explicit)*, and takes the note out of the songs' tags. Deluxe, live and remastered stay. Proved with real MP3, M4A, FLAC, Ogg and Opus files, not yet with the real library.

**On the Mac:**

1. Library › Music › *To do* › *Album names* › **Check** (or *Music cleanup* › **Check**). Nothing changes.
2. *Album names to tidy* › **Rename…**. Read the list: nothing in it should lose *Deluxe*, *Live* or a year.
3. Untick all but one and press **Rename 1**. After Navidrome's next scan it shows the new name.
4. *Recently done* › **Undo**. The old name is back. Then rename them all.

Receipt: `ISSUE-0304: ___ names listed, all right yes/no, new name in Navidrome yes/no, Undo put it back yes/no`

## ISSUE-0303: Links TorBox dropped, found every day and renewed first, not yet seen on the real library

With Best versions on, the links are checked every day at 05:00 instead of on Sundays, and a title TorBox dropped is fetched again before any that could only be better. Tried with fakes only. The links made around Dec 22, 2026 and not played since could all be dropped together around Jan 21, 2027: that is the real test.

**On the Mac**, with Best versions on:

1. The day after installing: `./homelab links`. The last check was this morning.
2. After Jan 21, 2027, the same: fewer broken each day until none (a few titles are renewed an hour).
3. Play one of them in Infuse.

Receipt: `ISSUE-0303: checked this morning yes/no; after Jan 21: ___ broken, ___ a day later, plays yes/no`

## ISSUE-0302: Clean albums swapped for explicit ones, not yet run from the app on the real library

Library › Music lists the albums named as the clean version, and swaps them for explicit ones from Soulseek. Proved with real MP3 and M4A files and a stand-in for slskd, not yet with the real slskd and library.

**On the Mac**, with slskd running and signed in:

1. Library › Music › *To do* › *Clean albums* › **Check**. It says how many; nothing changes.
2. **Swap…** lists them. **Swap** again starts it; it can take up to two hours, and **Stop** keeps what is done.
3. *Recently done* says *Clean albums swapped*. Play a swapped album: the words are there, and its name, order and cover are as before.
4. **Undo** on that line puts the clean songs back (only if you want to try it: the next swap downloads them again).

Receipt: `ISSUE-0302: ___ clean, ___ swapped, plays explicit yes/no, names and cover right yes/no`

## ISSUE-0300: Best versions: requests, the library's links and dropped links, not yet run on the real homelab

`homelab links best` (Library › Movies or TV › *Best versions*), off until turned on. Every minute it looks for what Seerr sent, and takes the best version TorBox has ready, sent through Decypharr only, so nothing big lands on the drive. After that it goes through the links the library has, and replaces any TorBox dropped. An episode a release numbers differently is filed by its title. Filing was tried with a real Sonarr; TorBox, Seerr, Decypharr and Infuse only as fakes.

**On the Mac**, on 0.70.0 or newer. The standalone script must not run beside it: turn it off first (`python3 ~/Downloads/media-fix.py --background off`).

1. Library › Movies › *Best versions* › **Turn on…** › **Turn on**. The line says *On*, or how many it's looking for.
2. Ask for a film in Seerr that has been out on disc for a while. Within a few minutes the sheet has it under *On the way*, then *Arrived* with its quality (*4K Remux*).
3. Play it in Infuse: the whole film, not a clip.
4. The same with a season of a show; play two of its episodes.
5. A day later, `./homelab links best --status`: titles under *done* marked as better, and the drive no fuller.

Receipt: `ISSUE-0300: film after ___ minutes as ___, plays whole yes/no, season yes/no, better ones after a day: ___, drive no fuller yes/no`

## ISSUE-0301: A requested film came back as its trailer

The owner asked for a film and Infuse played a clip. The release had the film's extras beside it, and Radarr was told to file the whole folder, so each video was filed as the film in turn and the last one stayed. `homelab links file` now reads how long each link is and gives Radarr only the one as long as the film (`internal/wiring/decypharr_film.go`, `TestLinksFileTakesTheFilm`), with Best versions on or off.

**On the Mac**, on 0.70.0 or newer: ask for a film in Seerr and play it in Infuse.

Receipt: `ISSUE-0301: ___ (film) plays whole yes/no`

## ISSUE-0213: A book sent from the phone to one person's Kindle, not yet seen with the real Calibre-Web and a real Kindle

Run here with the real Calibre-Web Automated, made-up books and people, and a stand-in mail server (Dec 22, 2026): each book was mailed only to the person picked, *Library only* to nobody, and one sent while it was stopped was added when it started. No real mail account or Kindle yet. To check on the Mac, with the release that has it, once Calibre-Web Automated runs and sends to a Kindle (ISSUE-0109):

1. In Calibre-Web, each person's own page: their Kindle's address is typed in, and sending new books by itself is turned on. Library's list offers only the people with both.
2. On the phone, Library › Books › *Send a book*: choose an EPUB you don't have yet, pick yourself, **Send**. It says *Waiting for Calibre-Web*, then *In Calibre-Web, for* you.
3. The book is in Calibre-Web, and on your Kindle about 10 minutes later. Nobody else got it.
4. Send another with **Library only**: it's in Calibre-Web, and nobody is mailed.
5. Stop Calibre-Web, send one: it stays *Waiting for Calibre-Web*. Start it again, and it is added.

Calibre-Web skips a book it already has, so it doesn't mail that one again. Its own page can: the book's *Send to eReader*.

Receipt: `ISSUE-0213: came to my Kindle yes/no, nobody else got it yes/no, Library only mailed nobody yes/no, waited while stopped and then added yes/no`

## ISSUE-0211: Library's big jobs only at the Mac, not yet seen on the real phone

On a phone that may make changes, open Library:

1. There's no *Tidy up now*. A row that would change many files (*Shrink*, *Merge*) says *Only on the Mac*.
2. A download in *Needs you* can still be named, kept or left from the phone.
3. On the Mac, the same rows have their buttons.

Receipt: `ISSUE-0211: phone said Only on the Mac yes/no, one download named or left from the phone yes/no/none waiting, buttons on the Mac yes/no`

## ISSUE-0210: Whose each account is, shared bills, and each member's own reminders, not yet seen with the real household

Tested with a made-up household and a stand-in for ntfy. To check on the Mac, with the release that has it:

1. With two people paid in Finances, edit an account and set **Whose**. Accounts and Net worth then have *All*, each name, and *Shared*.
2. Finances › Bills & paychecks › Paychecks: *Shared, each month* has a part for each person, and **By income** changes the parts, not their total.
3. In the homelab folder, for someone in Settings › People: `./homelab notify person <name>` says what it will do, and with `--apply` ends with `reminders go to finances-<name>`. On their phone's ntfy app, add that user and topic. A reminder comes the night before a bill in their own Finances is due, and doesn't show on the Mac.
4. With Paperless running, edit a transaction, **More details**, *In Paperless*: paste a document's link, press **Open**, and the document opens.

Receipt: `ISSUE-0210: accounts by person yes/no, parts add up yes/no, reminder on their phone only yes/no, Paperless opened yes/no`

## ISSUE-0209: Pending charges from the bank, and what's on the cards already, not yet seen with the real banks

Tested with made-up banks only. To check on the Mac, with the release that has it, once a bank is connected (ISSUE-0201):

1. Buy something small with a connected card. The next day, open Finances › Transactions: it's at the top under *Pending*, and not in the count. Not every bank says what is pending; if yours doesn't, there is no *Pending*.
2. A few days later it's among the days, once, and gone from *Pending*.
3. On the Dashboard, *On cards, due later* is what the cards owe less what this paycheck pays them. A click lists each card.
4. On the phone, Finances › Transactions › **Sync now** says how many are new. Finances › Bills & paychecks › Paychecks › **Try a change** shows the year with the change, and Cancel keeps nothing.

Receipt: `ISSUE-0209: pending showed yes/no/bank doesn't say, came in once yes/no, cards figure right yes/no, phone synced yes/no, phone tried a change yes/no`

## ISSUE-0215: Free software in Home › Subscriptions, not yet seen with the owner's own programs

**On the Mac**, once a release has it:

1. Home › Subscriptions › *Free software*: each free program you have in Applications has its paid one ticked.
2. Untick one, then tick it again: *Saved* goes down by its price, and back.
3. Click a free program's name: its source page opens in the browser.
4. Quit the app and open it again: your ticks are as you left them.

Paste back: `ISSUE-0215: ticked by itself: ___, missed: ___, Saved followed yes/no, link opened yes/no, kept yes/no`

## ISSUE-0216: A book from Downloads added by Calibre-Web, not yet seen with the real one

Tested with a stand-in library and folder. To check, with Calibre-Web running and a copy of any EPUB the library doesn't have:

1. Put it in Downloads, wait six minutes, then run `./homelab media inbox --apply`. It says *Gave … to Calibre-Web*, and the file is still in Downloads.
2. Two minutes later run it again. It says *Added … to the library*; the book is in Calibre-Web, the file is in the Trash, and nobody was mailed.
3. Library › Overview › **History** (the clock), *Filed today*: press **Undo** on the book. The file is back in Downloads, and the book is gone from Calibre-Web.

Receipt: `ISSUE-0216: stayed until added yes/no, in Calibre-Web yes/no, nobody mailed yes/no, Undo brought it back yes/no`

## ISSUE-0217: The calculator, not yet seen on the Mac

Finances, Library and Home all have a small calculator: its button is at the end of *Settings*' row in the sidebar, `=` opens it, and ⌘K finds it. On a phone it is in Finances' heading. An amount field takes a sum too.

Seen only in a test browser. On the Mac:

1. Press `=` on Home. A small calculator opens in the corner. Type `12.50+30*2` and Return: it says **72.5**.
2. Click the answer, then paste somewhere: `72.5`.
3. In Finances, *Add a transaction*, type `12.50+30` as the amount and save: the transaction is **$42.50**.

Receipt: `ISSUE-0217: 72.5 yes/no, pasted yes/no, $42.50 yes/no`

## ISSUE-0218: Reports for any dates, rules, past budgets and the month's bills, not yet seen on the real plan

Built and tested against made-up plans only.

**On the Mac**, once a release has it:

1. Finances › Reports: pick *Custom* dates and one account. The figures change, and *What changed* names what went up or down.
2. Finances › Transactions: type `>100` in the search. Only amounts over $100 are listed. The month menu lists each year.
3. Select two transactions, **Add tag…**, then **Undo**: the tag goes on both and comes off both.
4. Transactions › *Manage* › *Rules*: add one for a payee with an amount, and look at how many past transactions it says it changes before saving. **Undo** puts them back.
5. Budgets: go back a month. It shows that month's spending against its budgets.
6. Finances › Bills & paychecks: the top says what this month's bills come to, what's paid and what's left. Compare it with one bill you know was paid.

Receipt: `ISSUE-0218: reports yes/no, >100 yes/no, tag and undo yes/no, rule count right yes/no, last month's budgets right yes/no, month's bills right yes/no`

## ISSUE-0219: Moving in from Monarch, Mint or YNAB with one file, not yet run on a real export

Read from made-up exports in the columns Monarch, Mint and YNAB document; never a real one.

**On the Mac**, once a release has it, and only if you have an export from another app:

1. Finances › Transactions › **Import a file**, and choose the CSV. It lists each account in the file, what it is, how many transactions and their dates. Nothing has been added yet.
2. Match an account you already have to it, or leave it as a new one; set one you don't want to *Leave out*.
3. Bring them in, and look at one account's balance and a transfer between two of them: the transfer is there once.
4. **Undo** takes all of it out again.

Receipt: `ISSUE-0219: from ___, accounts found ___ of ___, transfers once yes/no, undo yes/no`

## ISSUE-0220: Library's New row, search, picture sizes and videos that won't open, not yet seen on the real drive

Tested with made-up folders. Three things only the Mac can show: the date a folder was made (*New* and the newest-first order use it, so a film that was shrunk isn't new again), real covers from Jellyfin and inside songs, and ffprobe on a video that won't open.

**On the Mac**, once a release has it, with the media drive plugged in:

1. Open Library. *New* shows covers of what came in the last month, sharp, the newest first. A film that was only shrunk lately isn't among them.
2. Type part of a title in *Find anything*: it lists what each library has.
3. Library › Movies: scan once (**More › Scan again**). The table has a *Picture* column, and the menu by the genres offers 4K, 1080p and the like, with how many.
4. If the menu offers *Won't open*, play one of those in Jellyfin.
5. Open a show that *Missing episodes* lists: its page says which, by season.
6. Library › Podcasts on the phone: each row has its podcast's name.

Receipt: `ISSUE-0220: New right yes/no, covers sharp yes/no, find yes/no, Picture column yes/no, won't open: ___ (and does it play), missing episodes right yes/no, podcasts named yes/no`

## ISSUE-0221: Investments: money put in told from gain, not yet seen on the real accounts

Tested with made-up accounts only. It starts from the update: nothing kept what was paid in before then.

**On the Mac**, once a release has it, with Ghostfolio running:

1. Finances › Investments › **Sync now**, then again on a later day after a contribution went in.
2. Pick that account and *1M*. Once the range starts after the first sync, the line under the change says *Put in* and *Gain*. *Put in* is the contribution.

Receipt: `ISSUE-0221: put in said ___, the contribution was ___, gain looks right yes/no`

## ISSUE-0222: Library's Not watched, not yet seen with the real Jellyfin

Tested with a stand-in for Jellyfin only.

**On the Mac**, once a release has it, with Jellyfin running and its API key in Settings:

1. Library › Movies, and open the menu beside the genres. Leave the page and come back if *Not watched* isn't there yet: Jellyfin is read in the background first.
2. Pick **Not watched**. The biggest is on top.
3. Look for a film somebody in the house has seen or started: it isn't in the list.

Receipt: `ISSUE-0222: Not watched offered yes/no, biggest first yes/no, a watched film in it: ___`

## ISSUE-0223: Finances' saved reports, not yet seen on the real plan

**On the Mac**, once a release has it:

1. Finances › Reports. Pick **This year** and one account, then **Save report**, type a name, and press Return.
2. Pick another page, come back to Reports, and click the name: the same stretch and account are on.
3. Open Reports on your phone: the name is there too.

Receipt: `ISSUE-0223: saved and opened again yes/no, on the phone yes/no`

## ISSUE-0224: Investments set against the market, not yet seen with the real Ghostfolio

Tested with a stand-in for Ghostfolio only; the address and its answer were read from Ghostfolio's own source.

**On the Mac**, once a release has it, with Ghostfolio running:

1. Finances › Investments, pick **1M**, and in *Compare* pick **S&P 500 (VOO)**. VOO goes on the Watchlist.
2. If it says there are no VOO prices that far back, press **Sync now** a few minutes later: Ghostfolio gathers them the first time.
3. It says how VOO did over the same days. Once what you put in is known for the whole range, it says what the same money in VOO would be, with a dashed line.

Receipt: `ISSUE-0224: compared yes/no, what it said: ___`

## ISSUE-0225: Library's drive saying when it fills, not yet seen on the real drive

**On the Mac**, once a release has it and the watchdog has run for a week:

1. Library › Overview, the drive. If it's filling, it says *Full around* a month (or a day, in yellow, when it's under a month off). A drive that isn't filling, or is over a year from full, says nothing.
2. Click it: what grew most this week shows under it.

Receipt: `ISSUE-0225: Full around ___, This week: ___`

## ISSUE-0226: One shop by month, a budget covered from another, and a charge that came twice, not yet seen on the real plan

**On the Mac**, once a release has it:

1. Finances › Transactions: search a shop you use every month. Small bars show what it came to each month; click one, and only that month is listed.
2. Finances › Budgets: one gone over has **Cover … from**. Pick another: the first is no longer over, the other has that much less left. **Undo** puts both back.
3. Dashboard › *Worth a look*: anything that says *Charged twice?* is two of the same charge a day apart at most.

Receipt: `ISSUE-0226: bars right yes/no, covered and undone yes/no, Charged twice said of: ___ (right yes/no)`

## ISSUE-0227: Recurring transactions added or skipped with a tap, and saving after a payment lost its ID, not yet seen on the real plan

Tested with a made-up household only. On the phone and the Mac, with the release that has it:

1. Open Finances on the phone. **Recurring** is the first card: each bill, subscription and transfer whose day came in the last two weeks and isn't in Transactions yet.
2. Press **Add** on Apple Savings (or any transfer). It goes from the list, and Transactions has it on its day, between the two accounts. No red message.
3. Press **Skip** on one: nothing is added, and it isn't asked about again. **Undo** on the note brings it back.
4. Tap the name of a bill that came to another amount: the form opens filled in, on the amount. Change it and save.
5. Add an ordinary transaction by hand: it saves.

Receipt: `ISSUE-0227: Add worked on ___, Skip stayed gone yes/no, changed amount saved yes/no, by hand saved yes/no, red message: ___`

## ISSUE-0228: Transactions file themselves

Tested with a made-up household only. On the phone and the Mac, with the release that has it:

1. Press **Add** and type `Chipotle`: its logo shows, and the tag under the amount says **Eating out**. Type `Shell` over it: **Gas**.
2. Type a restaurant near you the app can't know by name, such as one with *Grill*, *Pizza* or *Cafe* in it: **Eating out** again.
3. Type a name that says nothing, such as a friend's: a few categories show under it. Tap one and save. Add the same name again: it has that category already.
4. Open **Transactions**. If some older ones have no category, **Sort** and a number is beside the search: press it, look them over, and press **Undo** if they're wrong.

Receipt: `ISSUE-0228: Chipotle filed as ___, local place ___ filed as ___, name asked once yes/no, Sort did ___ of ___ right, wrong ones: ___`

## ISSUE-0229: A paycheck typed into Transactions was counted twice

**What was wrong.** A paycheck typed into Transactions was added to the account, and the plan's own paycheck for that payday was added too, so checking read too high until its balance was typed in again. Recurring listed bills and transfers but no paychecks.

**What changed.** A paycheck in Transactions takes its payday's place, so it counts once: money into the person's account within 4 days of the payday, for the same amount, or called a paycheck and for about as much. Its deductions, like a 401(k), still go where they go. A payday with none in Transactions is in Recurring for two weeks, with **Add** and **Skip**. Skip only stops it asking: the plan counts the paycheck as before.

**Check on the Mac.** In Finances, after a payday that is not in Transactions yet:

1. Note *Checking now* on the Dashboard. In **Recurring**, press **Add** beside the paycheck. *Checking now* stays the same, and the paycheck is in Transactions once.
2. Press **Undo**. The paycheck is back in Recurring, and *Checking now* has not moved.

Receipt: `ISSUE-0229: Checking now before ___ after ___, paycheck in Transactions once: yes/no`

## ISSUE-0230: Adding a transaction on the phone took the long form for a card or a day

**What was wrong.** On the phone, buying on another card or adding yesterday's lunch meant opening the whole long form, and a transfer could not be saved without it: its other account was hidden there. A place gone to every week was typed each time.

**What changed.** A new transaction shows its account and day under the amount, each picked with a tap, and a transfer shows both accounts. The places typed most are under *Paid to* with their logos: one tap fills in the name, its category and its account, and puts the cursor on the amount. A new place starts on the account most of the last ten purchases typed by hand were on.

**Check on the phone.** In Finances, press **Add**:

1. Tap one of the places under *Paid to*. The cursor is on the amount; type it and press **Save**. That is all it takes.
2. Press **Add** again and tap **Today**. The phone's own calendar opens; pick yesterday, and it says so.
3. Press **Transfer**. Both accounts show without *More details*.

Receipt: `ISSUE-0230: saved with one tap and an amount: yes/no, day picked in place: yes/no, transfer shows both accounts: yes/no`

## ISSUE-0231: Finances: pages slid when a kind was picked, and cards left empty space between them

**What was wrong.** On an iPad and a computer, picking *Cards* or *Bills* over Payments made the page slide, the choices with it: a shorter list left the page too short to stay scrolled where it was. And cards were laid out in rows, so a tall one left an empty stretch beside each short one, on the Dashboard most of all.

**What changed.** What you click stays where it is on the screen, in Finances and Library, and the page gives the spare room back as you scroll. The Dashboard, Bills & paychecks, Paychecks and Reports put each card under the one above it, and one with nothing to sit beside takes the whole row.

**Check on the iPad, then on the Mac.** In Finances:

1. Open **Bills & paychecks**, scroll to *Payments*, and press *Cards*, *Bills* and *All*. The choices don't move.
2. Open the **Dashboard** and scroll to its end. No empty stretch between two cards.

Receipt: `ISSUE-0231: choices stay still: yes/no, no empty space between cards: yes/no`

## ISSUE-0232: A transaction added away from home was lost

**What was wrong.** With the phone out of reach of home (Tailscale off, no signal), a transaction typed in was refused and lost, and Finances opened there said only that the file could not be read.

**What changed.** On a phone or the web page, a transaction added while home doesn't answer waits on the phone, under *Waiting for home*, and is saved by itself once it does. Each has its own ID from the start, so one that got through with its answer lost is never saved twice. One home refuses says why and keeps none of the others back. Finances opened away from home offer *Add a transaction*. For that the phone keeps the accounts' names, the categories and the last places typed, with no amount or balance; both go when it is paired again as someone else's. Private Finances are as before: their changes wait sealed. Anything but adding, changing a balance or a bill, still needs home.

**Check on the phone.** With Finances open:

1. Turn Tailscale off, away from the home Wi-Fi, and add a transaction. It shows under *Waiting for home*.
2. Close the page and open it again. *Away from home* still lists it.
3. Turn Tailscale back on and wait half a minute. The card goes, and the transaction is in Transactions once.

Receipt: `ISSUE-0232: waited on the phone: yes/no, still there after reopening: yes/no, saved once by itself: yes/no`

## ISSUE-0233: Finances: arranging the Dashboard was fiddly

On the Dashboard, *Arrange* moved a card only by a small handle, showed nothing until it was dropped, and sized one with three small buttons. Now a card is dragged from anywhere on it and the others make room as it goes; either side pulled resizes it, to a third, half, two thirds or the whole row; and arranging starts from the board as it stands. On a touch screen a card is held a moment first, so a swipe still scrolls. **•••** on a card has the same moves for a keyboard. The layout stays on each device; a phone's cards stack as before.

To check, on the Mac and then the iPad:

1. Finances › Dashboard, then the **Arrange** button at the top right. Nothing should move.
2. Drag *Net worth* by its middle to another column. On the iPad, hold it for a moment first. The others slide out of its way, and it lands on the dashed outline.
3. Pull a card's side. It follows your pointer or finger, and lands on the nearest width.
4. On the iPad, swipe over a card: the page scrolls and no card moves.
5. **Undo** twice, then **Done**.

Receipt: `ISSUE-0233: Mac drag and resize: yes/no, iPad drag and resize: yes/no, iPad swipe scrolls: yes/no`

## ISSUE-0234: In a browser, pop-ups ran past the window and Esc did nothing on an iPad

In a browser every pop-up was as wide as the window, whatever the window, and took no account of the text size: with larger text both its sides were cut off, on an iPad most of all. The size meant for phones is now for phones alone; a browser and an iPad have the app's, in the middle. Safari on an iPad calls a hardware keyboard's Escape by another name while a field has the focus, so it closed nothing; that name, and ⌘. on a keyboard without the key, now count as Escape in every menu and pop-up. A tap on the dimmed page closes one on an iPad too, and Finances' have a **✕**. What was typed is asked about before it is dropped, as with Cancel.

To check, on the iPad with its keyboard, in Safari:

1. Finances › Transactions, then a transaction. The pop-up is in the middle, with space on every side.
2. Press **Esc**. It closes. Open it again and press **✕**, then again and tap outside it.
3. Type a letter in it, then **Esc**: it asks first, and a second **Esc** closes it.

On the iPhone, open a show in Library and add an account in Finances. Each is as bright as the rest of the app was, with the page dimmed behind it, and its buttons are clear of the tab bar. (Safari stacked the page's sections apart, so the dimmed page was drawn over the pop-up. Pop-ups, errors and the calculator are now in the browser's top layer.)

Receipt: `ISSUE-0234: whole and centred: yes/no, Esc: yes/no, ✕: yes/no, tap outside: yes/no, bright on the iPhone: yes/no`

## ISSUE-0235: Finances' forms were wide and long

Finances' forms had two wide columns, every extra laid out whether it was used or not, and in *Add a payment* a wall of logos in the middle. Now a form is a narrow card, a detail to a line: its name on the left, what it is on the right. *Split it*, *Add a receipt*, *Paperless*, *Taxes* and *Change logo* are one row of buttons, each opening what it is for; one already used shows by itself.

To check, on the Mac and then the iPad:

1. Finances › Transactions, then a transaction. It is a narrow card, all of it in sight.
2. **Split it** opens its parts, and **Taxes** its three tags. **Cancel** twice drops it.
3. Bills & paychecks › Paychecks › **Income**, then the pencil by a name. The same card, with a box around each list and date.

Receipt: `ISSUE-0235: narrow and whole on the Mac: yes/no, on the iPad: yes/no`

## ISSUE-0236: Paychecks didn't say what each account comes to

Finances › Bills & paychecks › **Paychecks** now answers what each account will hold after each paycheck. It is in parts, so a phone doesn't scroll one long page: **Forecast**, **Income** and **More** (and **Paycheck** on a phone, where the forecast's headings open it).

The forecast's figures are the plan's own, read forward: nothing in it is a guess, and nothing tried is saved until **Keep it**.

To check, on the Mac and then on the iPhone:

1. Finances › Bills & paychecks › Paychecks. A column for each paycheck, a row for each account. The first column's *Starts with* is checking's balance now.
2. Click an account's name. The chart draws that account.
3. **By month**, then **›** to the last month: each account at each month's end.
4. **Try a change** › *Save more*, an amount, **Add to forecast**. The table shows the difference under each figure. **Clear** takes it off, and the plan is as it was.
5. On the iPhone, tap a paycheck's heading: that paycheck opens, with where it goes.

Receipt: `ISSUE-0236: starts with my balance: yes/no, by month: yes/no, try a change and clear: yes/no, paycheck opens on the iPhone: yes/no`

## ISSUE-0237: A balance that is off didn't say why

**Update balance** (an account's page, Accounts, and **Update balances**) now says why a balance differs from what was expected. It reads only Transactions and the plan: one in twice, two digits swapped, money in typed as money out, one still on its way, one on another account, a planned payment not out yet or early. Each has one button that puts it right with **Save**; pressed again, it doesn't. With nothing that explains it, **Add** keeps the difference as a transaction of its own. Nothing changes before Save.

To check, on the Mac or the phone:

1. Finances › Transactions, add one of $5.00 at a shop to checking, dated today, twice.
2. Accounts › checking › **Update balance**. Type what the bank shows.
3. If it is off by one of them, the pop-up says that one is in twice. **Remove one**, then **Save**: one is left in Transactions, and the balance is the bank's.

A balance typed in today counts today's transactions as in it already, so step 3 needs a balance last typed in before today.

Receipt: `ISSUE-0237: said why: yes/no, one left after Save: yes/no, balance is the bank's: yes/no`

## ISSUE-0238: The inbox filed replaced albums back into Music

Lidarr, Sonarr and Radarr can keep what they replace in a recycling bin, `recycle` in `DOWNLOADS_ROOT`. The inbox took each album in it for a new download and filed it, so a clean album came back beside the explicit one that replaced it. It now leaves that folder alone: nothing in it is filed, trashed or listed in *Needs you*. Anything already filed back stays in Music.

To check, on the Mac, in the homelab folder:

1. `./homelab media inbox` (a preview: it moves nothing). No line names something in `recycle`.
2. `ls "$(grep '^DOWNLOADS_ROOT=' .env | cut -d= -f2)/recycle"` lists what the apps replaced, still there.

Receipt: `ISSUE-0238: recycle named in the preview: yes/no, folder still there: yes/no`

## ISSUE-0239: Finances didn't say what can be spent today

**Safe to spend** is one line at the top of the Dashboard on a phone, and over the paycheck card on the computer. It is checking's lowest day before the plan's next three months run out, less your cushion and what is on a card no planned payment covers. Below it is what that is a day until the next paycheck. Tap it for how it adds up.

To check, on the iPhone:

1. Finances › Dashboard. **Safe to spend** is the first line.
2. Tap it. The lowest day, your cushion and any card add up to the figure.
3. Add a transaction of $10.00 from checking dated today, then look again: with checking's balance typed in before today, it is $10.00 lower. Remove it, and the figure is back.

Receipt: `ISSUE-0239: first on the phone: yes/no, adds up: yes/no, $10 lower after the transaction: yes/no`

## ISSUE-0240: Finances on an iPhone was screens of scrolling, and its charts didn't answer a touch

On an iPhone the Dashboard was nine screens of scrolling, Net worth and Reports over three. Each is now in parts, one at a time, no card in two of them:

- **Dashboard:** Today, Paycheck, Spending, Worth
- **Net worth:** Over time, Accounts, Loans
- **Reports:** Summary, Where it went, Flow

*Coming up* has the next five bills, and **Show all**. On the computer and an iPad each page is whole, as before.

Point at a part of a chart, or touch it: it stays lit with its row, the rest fades, and the ring's middle says that part's amount and share.

To check:

1. On the iPhone, Finances › Dashboard: the four parts fill the row, and none is over three screens.
2. On the Mac, point at a row under *Where the money went*. Its piece of the ring is lit, the others faded. Move away: all are back.
3. On the iPhone, touch a piece of that ring: the same. Touch it again: all are back.

Receipt: `ISSUE-0240: parts on the iPhone: yes/no, lit on the Mac: yes/no, lit on the iPhone: yes/no`

## ISSUE-0241: A show's page in Library was a list of file names

A show's page in Library listed its files: a release's name cut short, a stream as "211 bytes". It now lists its seasons, each with how many episodes it has or lacks. One unfolds at a time: each episode by its number and name, the missing ones in their places, a size only for a video on the drive. A name comes from the `.nfo` beside the episode or from a tidy file name; with neither it reads *Episode 6*, and the file's own name shows on hover.

It only reads names: a stream or a link is never opened, followed or moved.

To check, on the iPhone:

1. Library › TV, then a show you stream. Its seasons are folded, with no file names and no bytes.
2. Tap a season. Its episodes are in order.

Receipt: `ISSUE-0241: seasons folded: yes/no, episodes in order: yes/no, any without a name: ___`

## ISSUE-0242: Tonight, something to watch by time and mood, not yet seen with the real Jellyfin

Library's front page has **Tonight**: three films or shows nobody here has watched, by how long there is and by mood. **Show others** gives three more, never one already shown until all have been. Each opens its page, with the app that plays it.

It reads Jellyfin on this Mac only (its key in Settings), and keeps nothing but the two picks, on the device they were made on. Without Jellyfin, or with everything watched, it isn't there. Tried with a stand-in for Jellyfin, not a real one.

To check:

1. Library, on the iPhone or the Mac. **Tonight** is under *New*, within a few seconds of the first visit.
2. Pick *Under 90 min* and a mood. What it shows fits both, and nobody here has watched it.
3. **Show others** a few times: none comes back.

Receipt: `ISSUE-0242: Tonight shows: yes/no, fits the time and mood: yes/no, one already watched offered: ___`

## ISSUE-0243: Returns, refunds and free trials on the Dashboard, not yet used on the owner's own

The Dashboard has **To chase**: free trials that end within two weeks, and money still to come back. Nothing to follow up, no card.

- **Money back:** open a purchase, **Money back**, how much and by when. It leaves the list once a transaction brings that much in from the same place, or with **Got it**, which adds one.
- **A free trial:** a new subscription has *Free trial until* its first charge. **Keep** ends the trial; **Cancelled** takes it off the plan. Each has Undo.
- **Reminders:** two days before a trial ends, and on the day the money was due, then weekly. One switch in Finances' Settings turns both off.

Tried with made-up data. The reminders go the way Finances' others do.

To check, on the iPhone or the Mac:

1. Mark a purchase **Money back**, with yesterday as its day: it is in *To chase*, in orange.
2. Press **Got it**: the money is in Transactions and the row is gone. **Undo** brings it back.

Receipt: `ISSUE-0243: listed: yes/no, Got it added it and the row went: yes/no, Undo: yes/no`

## ISSUE-0244: Which card to use, from the rewards typed in, not yet used at a till

A card keeps what it gives back: Accounts, a card, **Edit**, **Add its rewards**, a percent on everything and more on some categories. With two cards filled in, Accounts lists the best card for each. Adding a purchase on another card offers the better one; one tap switches to it. It never switches by itself.

Nothing is looked up: the percents are the ones typed in. A category with none of its own takes its group's.

To check, on the iPhone:

1. Type the rewards of two cards. Accounts shows **Best card for**.
2. Add a grocery purchase on the card that gives less: the better one is offered under the category.

Receipt: `ISSUE-0244: listed: yes/no, offered: yes/no, one tap switched it: yes/no`

## ISSUE-0245: Carry on, one shelf of what you're partway through, not yet seen with the real Jellyfin and Audiobookshelf

Library's front page has **Carry on**: films and shows from Jellyfin, audiobooks and podcasts from Audiobookshelf, that you started and didn't finish, the last touched first. Each opens in its app where you left it. Six at most, none left alone for two months.

- It reads both apps on this Mac only, with the keys in Settings. An app with no key, or not answering, is left out.
- Jellyfin knows everyone's; only its administrator's is shown, so nobody sees what others here are watching.
- Books on a Kindle and comics aren't in it.

Tried with stand-ins for both apps, not the real ones.

To check, on the iPhone or the Mac:

1. Stop a film, a show or an audiobook partway. Open Library: it is in **Carry on**, with how far in along its foot.
2. Tap it: its app opens at that title.

Receipt: `ISSUE-0245: shows what I started: yes/no, opened the right one: yes/no, anything of somebody else's: yes/no`

## ISSUE-0246: Ripped songs read now and then for silent damage, not yet run on the real music drive

A drive can lose a few bytes of a song with nobody touching it, and the next backup then keeps the damaged copy. Once a day, after 03:00, homelab reads songs for ten minutes and compares each with how it read before. One with the same size and date that reads differently is said in **Needs you**: *1 song may be damaged*, with which.

- It only ever reads. It never changes, moves or replaces a song.
- **They play fine** takes the songs as they are now. One brought back from a backup goes off the list by itself the next day.
- Each song is read again about once a month. The first pass only learns how each one reads, so damage from before then can't be seen.
- A tag editor that keeps a file's old date looks the same as damage: listen, then **They play fine**.
- It stops when a Library job starts, and does nothing while the drive is away.

Tried on made-up files, not a real drive.

To check, on the Mac, a day or two after the update:

1. `python3 -c 'import json; print(len(json.load(open("data/music-guard.json"))["songs"]))'` in the homelab folder prints how many songs it has read, more each day.
2. Library, **Needs you**: no songs listed, unless one changed.

Receipt: `ISSUE-0246: songs read: ___, damaged listed: ___`

**VERIFIED (Dec 27, 2026), from the owner's pasted output of `./homelab mac-check` on the Mac:** *15687 songs read, 0 to look at*.

## ISSUE-0247: Transactions asked in plain words, and the year in review, not yet seen with the owner's own

**Transactions' search answers questions.** *eating out since June*, *biggest purchase this year*, *how often do I go to Costco*, *average groceries*: one figure over the list, which narrows to what was asked. It is worked out on the device, from words the app knows; nothing is sent anywhere. Plain words search as before.

**The year in review** is on the Dashboard all January: money in, out, kept, where most went, the place visited most, the biggest purchase and the most expensive month. Reports has the same under *Highlights* for This year and Last year. Planned bills are left out of the places and the biggest purchase.

To check, on the iPhone or the Mac:

1. Finances, Transactions: type *eating out this month*. The figure matches Reports' *Eating out* for This month.
2. Type a shop's name alone: the list as before, no figure over it.
3. Reports, This year: *Highlights* has places you know.

Receipt: `ISSUE-0247: matched Reports: yes/no, a question it got wrong: ___`

## ISSUE-0248: Keep or let go, not yet run on the real library, Radarr and Sonarr

**Keep or let go** is on Library's front page: the films and shows nobody has watched, here a month or more, one at a time, the biggest first. A swipe left (or *Let go*) marks it, a swipe right (or *Keep*) leaves it be for a year; *Undo last* takes an answer back. A phone or a web page only marks. *Needs you* then has *N films to let go* on this computer, whose *Let go…* asks once, puts their folders in the Trash and has Radarr or Sonarr stop looking for them. *Undo* puts them back (they stay unmonitored there). A folder with a link or a `.strm` in it is never offered and never moved, and one somebody has watched since stays.

To check on the Mac, with one film you don't want:

1. Library on the iPhone: *Keep or let go*, *Go through*, swipe one left. *Done*.
2. On the iPhone, *Needs you* has *1 film to let go*, with *Only on the Mac*.
3. On the Mac, the same row: *Let go…*, *Put them in the Trash*. The film is in the Trash, and Radarr shows it unmonitored.
4. *Undo* on its line: the film is back in its folder and plays.

Receipt: `ISSUE-0248: marked on the phone: yes/no, in the Trash: yes/no, back after Undo and plays: yes/no`

## ISSUE-0249: Scan a receipt, not yet run on a real receipt

**Scan a receipt**, in *Add a transaction*, takes a photo (or a PDF, which is only kept) and fills in the place, the amount and the day, whichever are still empty. When the things on it add up to the total, *Split:* offers them by category, the tax shared out. The words are read on the homelab's own computer: by macOS's text recognition on a Mac, by Tesseract on Linux where it is installed. Nothing is sent anywhere. One it can't read is kept, and typed by hand. Private Finances on a phone are sealed before they reach the homelab, so their receipts are kept but not read.

Tested here with drawn receipts, not photos of real ones. To check on the Mac:

1. On the iPhone, Finances: *Add a transaction*, *Scan a receipt*, and photograph a grocery receipt. The place, the amount and the day are filled in.
2. On a Target or Costco receipt with more than groceries on it, *Split:* shows the parts. Press it: the parts add up to the total.
3. *Save*. The transaction has *Receipt* under it, and opens it.

Receipt: `ISSUE-0249: place: right/wrong/empty, amount: right/wrong/empty, day: right/wrong/empty, split offered: yes/no`

## ISSUE-0250: Finances: Apple Pay adds the transaction itself

**Apple Pay**, under *Transactions › Manage*, gives an iPhone Shortcut what it needs to add each tap by itself: the shop, the amount and the card, filed in its category like one typed in. A card is matched to its account by name, or by where its last tap was kept; a guess waits in *To review*. The Shortcut's key is made here, kept in `.env` only (`FINANCES_TAP_SECRET`), and can do nothing but add a purchase, at most 40 an hour; the same tap sent twice within two minutes is one. When it last got through is kept in `data/finance-tap.json`, without shop, card or amount. It is taken over https only (Tailscale or the domain), never through Cloudflare, and never over the home Wi-Fi unencrypted.

Tested here by sending purchases to it, not from a real iPhone. Apple now and then sends a tap late, or without its shop: that one is added as *Apple Pay*. To check:

1. On the iPhone, Finances: *Transactions*, *Manage*, *Apple Pay*, *Set it up*. Follow the five steps in Shortcuts; the last says by itself when the iPhone got through.
2. With Tailscale on, pay for something small by tapping the phone. It shows in Transactions within a minute, with its logo and category.
3. Look at its account. If it's the wrong one, change it: the next tap with that card goes to the right one.

Receipt: `ISSUE-0250: the last step said it works: yes/no, added by itself: yes/no, shop and amount right: yes/no, account right the second time: yes/no`

## ISSUE-0251: Finances: every screen as tidy as Paychecks, and shorter on a phone

Finances' screens brought up to Paychecks: **Recurring** lists each payment under the paycheck that pays it, with what that paycheck pays in all; **Accounts** starts with what you own, owe and have together, its cards side by side, and the wide table under them is gone (*Paychecks › Forecast* has it); **Goals**, **Budgets** and **Net worth** say less, the rest on hover or a click away; **Transactions** has less empty space. On a phone, *Recurring* stops after the next paycheck until *Show later paychecks*, and the Dashboard's *Paycheck* and *Spending* are shorter.

Tested here in Chromium at a computer's and an iPhone's size, light and dark, not on a real iPad or iPhone. To check:

1. *Bills & paychecks › Recurring*: the headings are your next paychecks, each bill under the one that pays it.
2. *Accounts*: the three figures on top add up, and no table is under the cards.
3. On the iPhone: *Recurring* ends with *Show later paychecks*, and a tap shows the rest.

Receipt: `ISSUE-0251: bills under the right paycheck: yes/no, Accounts adds up: yes/no, later paychecks on the iPhone: yes/no`

## ISSUE-0252: Complete a set: films missing from a series

**Complete a set**, on Library's Movies: the films missing from a series some of which are here, by series, those nearest to complete first, each with **Request**, which asks Seerr for it. Films not out yet, and those Radarr was told never to add, aren't listed.

Tested here with a stand-in for Radarr and Seerr, not the real ones. The list comes from Radarr, which rests most of the day: it is read within a few minutes of Radarr's next start (every 12 hours, or when something is requested). To check:

1. *Library › Movies*: *Complete a set* says how many films, in how many series; **Show** lists them.
2. **Request** on one you want: it says *Requested*, and Seerr's own page lists it.

Receipt: `ISSUE-0252: Complete a set lists films really missing: yes/no, the request is in Seerr: yes/no`

## ISSUE-0253: The phone's Transactions list takes too much scrolling

On a phone, Finances › Transactions showed about five purchases to a screen: the month's figures, a row of buttons and a two-line summary came first, and each purchase took three lines. Now Select and Import a file are in **Manage**, the sort is with the filters (and stays in sight when it isn't newest first), the month's figures are on Budgets, and a purchase is two lines, its account beside its category. A transfer says from where to where. In Reports, the stretch is a pop-up: *This year* was cut off. **Verify on the Mac:** none of it runs there; on the iPhone, open Finances › Transactions and see each purchase in two lines, its account beside its category; open **Manage** and find *Select* and *Import a file*; open Reports and pick *Dates* from the first pop-up. Receipt: `ISSUE-0253: purchases on one screen ___, Select in Manage: yes/no, Reports' dates fit: yes/no`

## ISSUE-0254: An iPhone opens a list over Add a transaction

On an iPhone, tapping *Add a transaction* opened a list of every place ever typed, over the form: Safari shows the whole of a browser's own list as soon as its field is active. Now nothing opens by itself. As a place is typed, up to four it could be show under it with their logos, the ones used most first, and one tapped fills in its name, category and account. Category, tag and currency fields offer a few the same way. **Manage › Categories** is a line for each category, and the one tapped opens to change its name, group and icon, or delete it. A group renamed keeps the categories under it. **Verify on the Mac:** none of it runs there; on the iPhone, open Finances and tap **Add**: no list covers the form. Type two letters of a place you use, and tap it under the field. Then open Transactions › Manage › Categories and tap one. Receipt: `ISSUE-0254: a list over the form yes/no, places offered as typed yes/no, Categories is one line each yes/no`

## ISSUE-0255: Net worth without the repeats, and a card for each goal

Net worth said again what the Dashboard and Accounts say (every account and its balance, and the figure three times), and Goals was two thin rows. Net worth is now one chart under its figure, then *What moved it* (each kind of account by what it added or took, its accounts a press away), *Where it's heading* (when it reaches the next round figures at the pace it has gone) and the loans. Each goal is a card: a ring round its icon, what is left, what it needs a paycheck, and **Reserve** on it. An account's equity, share paid off, pending charges and own currency are on Accounts.

**On the Mac**
1. Finances › Net worth. The figure is over the chart, and no list repeats every account. In *What moved it*, press **Loans**: your loans open under it, and the amounts add up to the change over the chart.
2. *Where it's heading* has up to three round figures with a month each.
3. Finances › Goals. Each goal is a card. **Reserve** on one puts its share by with each paycheck; **Undo** takes it back.
4. Finances › Accounts. A home says its equity and a loan how much of it is paid.

**Receipt:** `ISSUE-0255: net worth moved by ___, goals ___ cards, Reserve and Undo worked: yes/no`

## ISSUE-0256: A month to swipe through on the phone, and tidier Budgets, Recurring and Library

The Finances calendar on a phone was a list of weeks. It is a month now: a dot for money in, out, or on a card, a swipe to turn the month, and the pressed day opens under it. Budgets opens a line at a time, Recurring's lines are short, and Transactions on the Mac fits more on a screen. Library's front page shows its libraries two across on a phone, a library with no genres counted says so once, and a phone keeps the last 400 covers in memory, not 1,000.

**On your iPhone** (the web page)
1. Finances › Recurring › Calendar. A month shows. Swipe left: the next month. Press a day with a dot: what happens that day opens under the month.
2. Library. The eight libraries are two across, all on one screen.

**Receipt:** `ISSUE-0256: month and swipe worked: yes/no, libraries two across: yes/no`

## ISSUE-0257: Transactions keeps up with years of history, and a clear first day

With a few years of transactions, Transactions took over a second to open and about two seconds for each letter searched: every letter looked for unlinked bills, wrote out every date and matched every shop's name again. Each is done once now. And with only an account typed in, pages no longer show rows of zeros, *Safe to spend* before a bill is known, or a countdown to a paycheck nobody typed in.

**On the Mac**
1. Finances › Transactions, with all your history. Type a shop's name in the search: the list follows as you type.

**Receipt:** `ISSUE-0257: search kept up as I typed: yes/no, about ___ transactions`

## ISSUE-0258: A transaction added too soon could replace the whole history

A transaction added before the list had been read, or while it couldn't be read, was saved as the whole list: every one before it was gone. The computer now refuses any save of the transactions or the plan from a page that never read them. One added before the list is in joins it, and Transactions says when it can't be read, with **Try again**.

**On the Mac**
1. Finances › Transactions: check that your history goes back as far as you remember.
2. Open the app and press **N** straight away on Finances, add a small transaction, then look at Transactions: it is there, with all the others.

**Receipt:** `ISSUE-0258: history whole: yes/no; one added at once joined the others: yes/no`

## ISSUE-0259: An emblem for every brand that showed only its name

Finances shows an emblem for each of the brands that had only their name until now, 463 of them: a plain shape in the
brand's colours for what it's known for, or its initials in a badge. They're drawn for the app, not the companies' own
artwork. A company whose logo is its short name (Gap, UBS, IHG) keeps it.

On the Mac: **Finances › Transactions**, and **Finances › Bills & paychecks**. No row shows a long name squeezed into its circle.

## ISSUE-0260: Music cleanup: copies, artists under several names, missing songs, leftovers

Library › Music › *To do* has **Music cleanup**. **Check** reads the library and changes nothing. Then a row for each thing found: copies of the same music (**Remove…**), artists under several names (**Rename…**, with the name to keep), things out of place (**Tidy…**), and albums missing songs (**Show**, a list only). Each opens a list with a tick for every line. What goes, goes to the Trash; *Recently done* has **Undo**, which also puts names and moved songs back. A phone or another computer sees the lists and can't change anything.

Two copies count as the same only when ffmpeg hears the same recording. Live, remix, deluxe and clean versions are left alone.

Merged against made-up songs, never a real library. On the Mac:

1. Library › Music › *To do* › **Music cleanup** › **Check**. The first look at a large library can take a while; a second is quick.
2. Open each list and read it. Nothing in it should be a live, remix or deluxe version.
3. In **Remove…**, untick all but one, press **Remove 1**, and check the better copy still plays.
4. *Recently done* › **Undo**. The copy is back.
5. Do the same with one artist in **Rename…**, then **Undo**. The old name is back in its songs.

In Terminal, the look alone: `homelab media music cleanup`. It ends with what it found and changes nothing.

## ISSUE-0261: The category list was cut off by the form on an iPad

**What happened:** the *Pick a category* list in *Add a transaction* was cut off by the form's edges, so part of it couldn't be read or tapped. The list of names that opens as you type a split's category was cut off the same way on a phone.

**What changed:** both open in front of the form, whole, inside the window. The category list starts at its first category, lines up with its button, and by touch no keyboard opens over it.

**Check on an iPad:** Finances › Transactions › *Add a transaction*, type a place it doesn't know, and tap *Pick a category*. The whole list shows, and scrolls. With a keyboard attached, type `gas`: only matching ones are left.

**Receipt:** `ISSUE-0261: whole list on the iPad: yes/no; typing searches it: yes/no`

## ISSUE-0262: A narrow window squeezed the calendar, holdings and money flow

**What happened:** in a window about half a laptop's screen wide, the calendar shared its row with the day beside it. Each day was a sliver, its logos in a pile and its amount cut off. At nearby widths, Investments cut its holdings' names and Reports' money flow wrote one label over another.

**What changed:** the calendar has the whole row until there's room for both. Investments' positions are a line each in a narrow window, and the money flow's first names stop before the next label.

**On the Mac:** Finances › Bills & paychecks › *Calendar*, then drag the window's edge slowly from wide to narrow. Every day stays wide enough for its amount. Do the same on **Investments** and **Reports**.

**Receipt:** `ISSUE-0262: calendar whole at every width: yes/no; Investments and Reports too: yes/no`

## ISSUE-0263: The forecast's card ran its date into the amount

**What happened:** pointing at the paychecks forecast ran the date into its amount ("May 6$2,709.74") and said the date twice. The shaded paycheck had no date under it.

**What changed:** the card has the paycheck and its amount side by side, with the account and the day it lasts until under them. The shaded paycheck's date is always shown, in bold.

**On the Mac:** Finances › Paychecks, and point along the *Forecast* line. Pick another paycheck in the table: the shading and the bold date follow it.

**Receipt:** `ISSUE-0263: forecast card reads clearly: yes/no; bold date under the shading: yes/no`

## ISSUE-0264: A new credit card offered banks only, not stores

**What happened:** adding a credit card offered only banks. Searching for a store with its own card, such as Best Buy or JCPenney, found nothing.

**What changed:** store cards are listed after the banks, and the search looks at every brand the app draws. Spaces don't matter and one letter may be off ("BestBuy", "JC Penny"). 24 stores without a logo have one.

**On the Mac:** Finances › Net worth › Add an account › *Credit card*. Search *BestBuy*, then *JC Penny*, and pick one: its logo and name fill in. Cancel when done.

**Receipt:** `ISSUE-0264: Best Buy found: yes/no; JCPenney found: yes/no`

## ISSUE-0265: Going back landed on Overview, and the browser's lists covered text fields

**What happened:** on an iPad, going back (a swipe, or the browser's Back) opened Overview after a wait, not the page before. Safari also put its own list of past entries over a text field, and Settings and the calculator in the sidebar weren't in line.

**What changed:** each step back opens the page it was, account pages among them. The app's text fields ask the browser for no suggestions; its own matches still show. The calculator's button stands level with Settings.

**On an iPad, in Safari** (the tests run in Chromium):

1. *Finances › Accounts*, open an account, open *Reports*, then swipe back twice. Expect the account, then *Accounts*.
2. *Add a transaction*, then tap *Paid to*. Expect no list from the browser over the form.

**Receipt:** `ISSUE-0265: back opens the page before: yes/no; nothing pops up over a field: yes/no`

## ISSUE-0266: Only the Dashboard could be arranged, and accounts had no order of your own

**What happened:** accounts showed in the order they were typed in, and only the Dashboard's cards could be moved.

**What changed:** *Arrange* on Accounts puts accounts and groups in your order; the sidebar follows it. The button at the top right also works on Reports, Net worth, Budgets, Goals, Paychecks, an account's page and Library's front page: drag a card, pull a side, or hide it. Library's cards go up and down only. Each page keeps its own layout on that device; a phone shows the usual order.

**On the Mac:**

1. *Finances › Accounts › Arrange*. Drag one account over another, then *Done*. Expect the new order there and in the sidebar.
2. *Finances › Reports*, the button at the top right. Drag *Money flow* to the top, then *Done*. Open another page and come back: it is still first.
3. *Library*, the same button. Move a card, then *Reset to the usual*.

**Receipt:** `ISSUE-0266: accounts in my order: yes/no; Reports and Library arranged and kept: yes/no`

## ISSUE-0267: Hidden amounts still told how things stood

**What happened:** with amounts hidden, the words *over*, red and green, the length of bars and percentages still told how things stood, and *Edit budgets* showed its figures.

**What changed:** none of those show while amounts are hidden, in Budgets, Transactions, Collection, Investments or any form. The app's own category list is used in *Edit budgets* and card rewards, not the browser's.

**On the Mac:** hide amounts with the eye, then look at Budgets, an opened transaction, Collection, Investments and *Edit budgets*. Expect dots, and no percentage, red or green.

**Receipt:** `ISSUE-0267: nothing told while hidden: yes/no; Edit budgets hidden too: yes/no`

## ISSUE-0268: An account's page showed little more than its balance

**What happened:** an investment account's page showed only its balance, a collection's page no cards, and a transaction couldn't be added from an account's page.

**What changed:** an investment account lists its holdings, each with *Change shares* (you bought or sold, or the count was wrong). A collection's page shows its cards. *Add* on an account's page starts on that account, and a longer list can be searched there.

**On the Mac:**

1. Open an investment account. Expect its holdings. Only if a share count is really wrong: open the holding, *Change shares*, and check the new count here and in Ghostfolio.
2. Open the account for your cards. Expect the cards, each opening its own page.
3. Open checking and press *Add*. Expect checking already picked. Cancel.

**Receipt:** `ISSUE-0268: holdings on the account's page: yes/no; cards too: yes/no; Add starts on the account: yes/no`

## ISSUE-0269: Nowhere to keep a credit score

**What happened:** Finances had nowhere to keep a credit score.

**What changed:** *Net worth › Credit scores* keeps the scores typed in, for each person, and draws how each has gone. No service is asked for one. FICO and VantageScore weigh things differently, so each has its own trend. Hidden amounts hide them.

**On the Mac:** *Finances › Net worth › Credit scores › Add a score*. Type one for an earlier day, then today's.

**Receipt:** `ISSUE-0269: both scores kept yes/no, the trend drawn yes/no, on the Dashboard yes/no`

## ISSUE-0270: Net worth read a few months ahead, not years

**What happened:** *Net worth* carried the last few months on for good, and said nothing of a home, a child or retiring.

**What changed:** *Net worth › The years ahead* reads net worth 10 to 40 years out, in today's money, from what is put by, growth, and each loan as it is paid. Life events (a home, a child, a cost, money in, retiring) sit on the line: drag one to another month, or press it to change it. It says when money would run out. Nothing else in Finances reads the events. It took the place of *Where it's heading*.

**On the Mac:** *Finances › Net worth › The years ahead › Add an event*. Add *Retire*, then drag it ten years earlier.

**Receipt:** `ISSUE-0270: the event dragged yes/no, the figure changed with it yes/no, still there after reopening yes/no`

## ISSUE-0271: Investments compared with one ticker at a time

**What happened:** *Investments* could be set against one ticker at a time, from a list, and nothing showed which holding made or lost the most.

**What changed:** Cards under the line (S&P 500, US stocks, Overseas, Bonds, and any ticker followed) are ticked to draw each in its own colour, two or more at once. Each says how it did over the same days, and how far ahead or behind you are. *Positions* has a bar for what each holding made or lost. *Net worth › What moved it* fills its row.

**On the Mac:** *Finances › Investments*: tick *S&P 500* and *Bonds*. The first tick follows the ticker, so its line starts once its prices are read.

**Receipt:** `ISSUE-0271: two cards ticked yes/no, a gain bar on each holding yes/no`

## ISSUE-0272: Nothing said whether this month's spending runs ahead

**What happened:** The Dashboard said what was spent this month, not whether that is more or less than usual for the day.

**What changed:** *Spending so far* draws this month's spending day by day over last month's, and says how much more or less it is than by the same day. It shows once Transactions holds the whole of last month. *Where the money went* no longer says the same total twice.

**On the Mac:** *Finances › Dashboard*: *Spending so far*, on a day after the first of a month.

**Receipt:** `ISSUE-0272: two lines yes/no, the figure is right yes/no`

## ISSUE-0273: Budgets took a form to change, and never said what was left to budget

**What happened:** Budgets showed what was left, but changing one meant opening a form, and nothing said how much of the pay was still unbudgeted.

**What changed:** On a Mac or iPad, Budgets is in columns: planned, spent, and left. Type over a planned amount to change it; Undo puts it back. *Left to budget* says what a typical month has left once bills, saving, and budgets are taken out.

**On the Mac:** *Finances › Budgets*: change a planned amount and press Return, then Undo.

**Receipt:** `ISSUE-0273: changed in place yes/no, Undo yes/no, left to budget right yes/no`

## ISSUE-0274: Bank Sync was hard to find, and missing on iPad and phone

**What happened:** Bank Sync could only be found as *From the bank* on Transactions, in the Mac app. An iPad or phone said nothing about it.

**What changed:** *Accounts* has a *Bank Sync* line: **Set up** or **Manage** in the Mac app, and on a phone or iPad where to set it up, or **Sync now** once a bank is connected. Keys and setup codes are still typed on the Mac only.

**On the Mac:** *Finances › Accounts*: *Bank Sync* opens *Connect your bank*. On the iPad, the same line says where to set it up, or has **Sync now**.

**Receipt:** `ISSUE-0274: Mac opens it yes/no, iPad says so yes/no`

## ISSUE-0275: Connecting a bank was a plain form, on the Mac only

**What happened:** connecting a bank was a plain form on the Mac app's Transactions, and nowhere on an iPad or phone.

**What changed:** *Connect a bank* on Accounts, on the Mac, an iPad and a phone allowed to change Finances. You sign in on Plaid's own page in its own window, the app sees it come in and asks which account is which, and an account you don't have yet can be added there. Plaid's keys, a SimpleFIN setup code and *Disconnect* stay on the Mac. A bank's account is never offered into another bank's.

**On the Mac:** (needs Plaid's free Trial keys from dashboard.plaid.com; each bank uses 1 of its 10 for good)

1. Finances › Accounts › **Connect a bank** › **Continue**. Paste the keys, then **Open Plaid**. Expect Plaid's page in your browser.
2. Sign in to one bank. Expect the app to say it is connected within a few seconds, and list its accounts.
3. Check each account's pick, then **Bring them in**. Expect how many came in, waiting under *To review*.
4. On the iPad, Accounts › **Manage** › **Add a bank** › **Continue** › **Open Plaid**. Expect Plaid's page in a new tab. Close it and cancel unless you want a second bank.

**Receipt:** `ISSUE-0275: bank connected from the app: yes/no; accounts matched right: yes/no; Plaid's page opens on the iPad: yes/no`

## ISSUE-0276: Nothing listed what the app is connected to

**What happened:** nothing said in one place what the app reads from, or whether a bank wanted a sign-in.

**What changed:** Settings › *Connections* lists each bank, SimpleFIN, and the apps here that Finances reads from (Ghostfolio, Firefly III, Wallos, Paperless, Apple Pay), when each was last read, and the button to connect or fix it. On a phone or iPad too, for one allowed to change Finances.

**On the Mac:**

1. Settings › **Connections**. Expect your banks (or *Off*) and the apps you run.
2. Press the button beside a bank. Expect its window, and Settings again once it closes.

**Receipt:** `ISSUE-0276: Connections lists what I use: yes/no; closing a window comes back to Settings: yes/no`

## ISSUE-0277: An empty Finances page was a line of grey text

**What happened:** a page with nothing in it was a line of grey text.

**What changed:** Transactions, Budgets, Bills, Goals, Collection, Investments and Reports show their icon and a few words. Budgets has its one button there; the others are started by the *Add* at the top, not said twice.

**On the Mac:** nothing to do unless one of yours is empty: expect its icon, and one button that starts it, there or at the top.

**Receipt:** `ISSUE-0277: an empty page shows its icon and button: yes/no/none empty`

## ISSUE-0278: The numbers in the sidebar didn't say what to do

**What happened:** a number in the sidebar didn't say what it counted, or how to clear it. Clicking Library's or Overview's number could leave *Needs you* closed. A check of the new music library with nothing left to compare stopped with an error, and stayed counted for good.

**What changed:** a number opens the list of what it counts, each with its button. Library's and Overview's are the same count. A check with nothing left to compare is over and goes. Finances' number opens Paychecks.

**On the Mac**:

1. Click the number beside Library, then the one beside Overview: expect the same number, and what's waiting listed.
2. Use a row's button, or **Hide**: expect the number to go down.

**Receipt:** `ISSUE-0278: the numbers say what they count, and go down: yes/no`

## ISSUE-0279: A transaction's rule was hard to click and to read

**What happened:** *Always do this…* in a transaction was a crowded line of small boxes, some of them off until a circle was picked, so a click on one did nothing.

**What changed:** it's **Do this every time**. Under it, one line each: which names, which amounts, and whether to change those already in. Every box is full size and takes the first click.

**On the Mac or an iPad**:

1. Finances › Transactions: open one, change its category, tick **Do this every time**.
2. Click in the *Names* box with the trackpad: expect to type at once.

**Receipt:** `ISSUE-0279: the rule's boxes take the first click: yes/no`

## ISSUE-0280: Library jumped to the top after Leave it

**What happened:** *Leave it* on a download put a card at the top of the page and jumped there.

**What changed:** *Leave it*, *Keep both*, *File*, *Undo* and *Trash it* work on their own row, and the page stays where it is. A longer job started from down the page is followed at the foot of the window.

**On the Mac or an iPad**:

1. Library › Overview › Needs you: scroll down and press **Leave it** on a few in a row. Expect each to go, and the page to stay put.

**Receipt:** `ISSUE-0280: Leave it keeps the page where it is: yes/no`

## ISSUE-0281: Needs you was a wall of the same row

**What happened:** two dozen downloads waiting for one reason were two dozen rows saying it, each with its button, and *Only on the Mac* stood on every row.

**What changed:** downloads waiting for the same reason are one line, with **Leave all** and **Show**. *Only on the Mac* is a heading over its rows. A job followed from down the page is a small bar.

**On the Mac or an iPad**:

1. Library › Overview › Needs you: expect one line for downloads that wait for the same reason. **Show** lists them by name.
2. **Leave all**, if you mean to: it asks first, then the line goes. The files stay in Downloads.

**Receipt:** `ISSUE-0281: alike downloads are one line, and Leave all leaves them in Downloads: yes/no/none alike`

## ISSUE-0282: Finances with made-up numbers

**What was missing:** Finances could only be tried, or shown to someone, with your own numbers.

**What changed:** *Try it with made-up numbers* shows a made-up household in place of yours, a year of it, on every page. It says **Demo** on each. What you change in it stays in it, and it goes when you turn it off or open the app again. It is kept in that window only: no file is read or written, and nothing goes to a bank or another service. Private Finances don't offer it.

**On the Mac**:

1. Finances › the arrow beside Add › **Try it with made-up numbers**: expect *Demo* above every page, with Alex and Jordan's accounts.
2. Add a transaction in it, then **Turn off**: expect your own numbers back, without that transaction.

**Receipt:** `ISSUE-0282: the demo shows made-up numbers, and mine come back untouched: yes/no`

## ISSUE-0283: A mortgage payment counts as spent

**What happened:** a payment into a loan's account (the mortgage, the car) was read as money moved between your own accounts. Reports, Budgets and the Dashboard left it out of what was spent, and the money flow showed it as *Kept as cash*, so a month looked better than it was.

**What changed:** it is spent, under *Mortgage or rent* or *Car*, in every total, as the plan already counted it. Money into savings and a card paid off are still only moved.

**On the Mac**:

1. Finances › Reports › Last month: expect the mortgage under *Home*, and *Money out* to have it.
2. Finances › Budgets, on the same month: expect its *Everything else* to have it too, unless *Home* has a budget.

**Receipt:** `ISSUE-0283: the mortgage counts as spent in Reports and Budgets: yes/no`

## ISSUE-0284: Budgets edited on a phone weren't saved

**What happened.** Budgets edited on a phone weren't saved, and the form stayed open. Every save of the plan was refused when anything else had saved it since it was read: another device, or a logo being fetched. The reason showed for six seconds at the top of the screen, where an iPhone's keyboard can push it out of sight.

**Now.** A change goes in beside the other one when they are to different parts of the plan. When both changed the same part, nothing is overwritten: the form stays, and says why beside **Save**.

**On the Mac.** With Finances open on the Mac and an iPhone, change something on the Mac (**Settings** in Finances, the quiet hours), then a budget on the iPhone, without reloading it. **Save** closes the form, and both changes are there.

Checked against a made-up plan in Chromium, not on an iPhone.

**Receipt:** `ISSUE-0284: a budget on the iPhone and a change on the Mac, both kept: yes/no`

## ISSUE-0285: Finances moved from page to page

**What happened.** Going from one Finances page to another moved the page: the Dashboard's header took two rows where the others took one, *Add* and the eye shifted, and *Bills & paychecks* opened two more lines in the sidebar, pushing the rest down.

**Now.** Every page has the same one-row header in a Mac or iPad window, and the sidebar keeps one line for each part. **List**, **Calendar** and **Paychecks** are in the header of *Bills & paychecks*. Library's shelves (*New*, *Carry on*) coming in late no longer move what you scrolled to.

**On the Mac.** Click down Finances' sidebar, then in and out of **Bills & paychecks**: the title, **Add** and the sidebar stay where they are.

Measured on all 12 pages at four window sizes in Chromium, not in Safari on an iPad.

**Receipt:** `ISSUE-0285: title, Add and sidebar hold still from page to page: yes/no`

## ISSUE-0286: Transactions added on two devices at once were refused

**What happened.** A transaction added or changed on one device was refused when another device, or the bank's daily read, had saved one since.

**Now.** It goes in beside the other. When both changed the same transaction, or both added what looks like the same one (same day, account and amount), nothing is saved over or counted twice: the form stays, and says why beside **Save**.

**On the Mac.** With Finances open on the Mac and an iPhone, add a transaction on the Mac, then another on the iPhone without reloading it: both are there.

**Receipt:** `ISSUE-0286: a transaction added on each of two devices, both kept: yes/no`

## ISSUE-0287: Library and Accounts moved as their parts came in

**What happened:** Library's front page, Books and Accounts were drawn without the parts read a moment later (*Carry on*, *New*, *Tonight*, *Send a book*, *Bank Sync*), and each pushed the page down as it came in, every time the page was opened.

**What changed:** coming back to a page, those parts are there at once as they were last seen, and the fresh answer takes their place. *Bank Sync* keeps its line from the start. Each library's list comes back the same way, and on a phone its menus keep their line. The first time a page is opened after the app starts, Library's shelves can still come in a moment later.

**On the Mac or an iPad:**

1. Library, then Movies, then Library again: expect the shelves there at once, and nothing sliding down.
2. Finances › Accounts: expect the accounts to stay where they are as *Bank Sync* says how it stands.

Measured in Chromium with slow, made-up answers, not in Safari on an iPad.

**Receipt:** `ISSUE-0287: Library and Accounts hold still when I come back: yes/no`

## ISSUE-0288: A list's headings were hard to tap on a phone

**What happened:** on a phone, the headings that sort a library's list were a line of small print, easy to miss with a finger. *Send a book* came in a moment after Books opened, and pushed the list down.

**What changed:** a heading's whole cell takes the tap. *Send a book* keeps its place on a device that has shown it before, and goes if books can't be sent any more.

**On the iPhone:**

1. Library › Books: tap **Size** over the list. Expect the list sorted by size on the first tap.
2. Close the app, open it again, then Library › Books: expect the list to stay where it is.

**Receipt:** `ISSUE-0288: Size sorts on the first tap: yes/no; the list stays put: yes/no`

## ISSUE-0289: A phone turned on its side closed a list opened in Library

**What happened:** on an iPhone, with a list opened on Library's front page (*24 downloads*, **Show**), turning the phone on its side closed it. The page was built anew each time its width crossed the phone's.

**What changed:** the front page is built alike at every width, so what was opened stays open.

**To check, on the iPhone:** Library › *Needs you* › **Show** on a line of several downloads, then turn the phone on its side and back. The list is still open.

**Receipt:** `ISSUE-0289: the list stays open when I turn the phone: yes/no`

## ISSUE-0290: Still to come stood in a narrow strip on the Dashboard

On the Dashboard, by month, *Still to come* stood in a narrow strip down the middle of its card, its three amounts one under the other. The amount fields added to Budgets had been given the same style name as the card, so the card was laid out as one of them. *Waiting for home*, the card for transactions not saved yet, had taken the look of the bank sign-in's spinner line the same way. Each has a name of its own now, and a check fails if a card's name is used again.

**To check on the iPad:** open Finances › Dashboard, choose **Month**, and scroll to *Still to come*. Its three amounts stand side by side, and its list goes from one edge of the card to the other.

**Paste back:** `ISSUE-0290: Still to come fills its card: yes/no`

## ISSUE-0291: On an iPad, a pop-up ran below the screen, its Save cut in two

On the iPad, a transaction opened in Safari ran past the bottom of the screen: **Delete**, **Cancel** and **Save** were cut in two, and there was nothing left to scroll. Its height was worked out from the page's height with Safari's own bars gone, about a tenth more than what shows. Every pop-up, menu and list sized that way now follows what shows, and a check fails for one that doesn't.

The tests make Chromium count heights as Safari does; only an iPad shows Safari itself.

**To check on the iPad:** in Finances › Transactions, open a transaction. **Delete**, **Cancel** and **Save** are whole at the bottom of the window, and the window ends above the screen's edge.

**Paste back:** `ISSUE-0291: Save, Cancel and Delete are whole: yes/no`

## ISSUE-0292: Comics: a refused Comic Vine key is said, and the list shows series, not publishers

With a key Comic Vine refused, Library › Comics said Comic Vine wasn't answering (*answered 401*), with only *Try again*. It now says the key wasn't accepted, with *Change key…* beside it. The key is taken out of whatever was copied with it, has a *Test* in Settings, and is tested with the other saved keys. Comics sorted by publisher (*DC/Batman*) were listed as the publishers, with no issues and no size: each series is listed now, with its publisher under its name.

**On the iPad**, in Library › Comics:

1. Press *Check*. With a good key it checks your comics; with a bad one it says so, and *Change key…* opens the setting. *Test* there says whether Comic Vine accepts it.
2. The list shows your series, each with its issues and size, not DC, Marvel and the rest.

Paste back: `ISSUE-0292: the check runs, or says the key is refused: yes/no; the list shows series: yes/no`

## ISSUE-0293: A streamed film says its picture and sound; Send to Kindle on a book's page

**What changed:** a streamed film's page says its picture and sound (*4K · Blu-ray · TrueHD · Streamed*) in place of cut-off file names and the size of a link; the links themselves are untouched. A book that is in Calibre-Web has **Send to Kindle** on its page, which opens that book there, where its send button is: handing Calibre-Web the file again would add a second copy.

**On the iPad:** Library › Movies, open a film that plays from TorBox. Then Library › Books, open a book and press Send to Kindle.

**Receipt:** `ISSUE-0293: the film reads well: yes/no; the right book opened in Calibre-Web: yes/no`

## ISSUE-0294: The web page on a folding phone (iPhone Duo): closed, turned, open

The web page had nothing made for a folding phone (iPhone Duo). Turned on its side while closed, the bar and the heading took most of the height; open, it was one phone's column stretched wide; open and turned, the filters of Transactions cut their own words.

**Now:** closed and turned, the bar stands at the side. Open, Home's cards, your apps and Finances' cards are in two columns. Open and turned, it is the iPad's page, its filters whole. Folding it mid-form keeps what was typed. With iOS 27.3, the page makes room for the keyboard on any iPhone: a pop-up's Save stays above it, and the bar goes under it. It goes by the page's size, never the phone's name. Checked in Chromium at the sizes published for Safari on it, not on the phone itself.

**On an iPhone Duo, in Safari:**
1. Open the homelab's page with the phone closed, then turn it: Home, Library, Finances and Settings are down the right side.
2. Open the phone: Home shows Backups and This machine side by side.
3. Finances › Transactions › Add: type a place and an amount, then fold or open the phone. Both are still there.
4. On any iPhone with iOS 27.3: in the same form, tap Amount. Save is right above the keyboard.

**Receipt:** `ISSUE-0294: bar at the side when turned: yes/no; two columns open: yes/no; typed words kept: yes/no; Save above the keyboard: yes/no`

## ISSUE-0295: Genres of streamed films and shows, not yet counted on the real library

**What changed:** Library counts the genres of films and shows that play from TorBox. It skipped them before, so a library of links alone said *No films in the library yet to count*. The genres come from Jellyfin.

**On the iPad:** Library › Movies, *Count again*. It says how many genres there are, and the menu over the list has them. The same in TV.

**Receipt:** `ISSUE-0295: Movies has genres: yes/no; TV has genres: yes/no`

## ISSUE-0296: A job from the Mac as one line, not yet seen on the owner's iPad

**What changed:** a Library job started on the Mac (in Terminal, or by the homelab) shows as one slim line on its own library's page and Overview. On the other libraries' pages it's the small bar at the foot, the same one a job started from the page has.

**On the iPad or iPhone,** with a job running on the Mac: open Library › Music, then Library › TV.

**Receipt:** `ISSUE-0296: one line on its own page: yes/no; the small bar on the others: yes/no`

## ISSUE-0297: A film or show asked for never came, and only said Requested

**What was wrong:** three ways a film or show asked for never came, each saying *Requested* the whole time. Seerr hands a request to Radarr or Sonarr once: while they rested it was marked failed, which nothing read, so nobody woke them or asked again. A running Library job kept them resting until it ended. And one not found on the first look was not looked for again while they stayed up for it.

**What changed:** a check of its own each minute, beside Library's jobs, wakes them for a failed request too and has Seerr hand it over again: at once, then after 10 minutes, an hour, 6 hours, then daily, for 30 days. What was asked for and isn't here is searched for every 6 hours (*Best versions* does its own looking when it is on). **Complete a set** says where each one stands: *Requested*, *Trying again*, *On the way* or *Not found yet*.

Read from Seerr 3.4's source and tested with a stand-in for it and Radarr, not the real ones. Whether this is what held up the owner's own requests isn't known yet.

**On the Mac or iPad:** a few minutes after updating, open Library › Movies › *Complete a set*. The films asked for earlier say *On the way* or *Not found yet*. Then ask for one more.

**Receipt:** `ISSUE-0297: what the earlier ones say: …; a new request arrived: yes/no, after … minutes`

## ISSUE-0298: Comics: nowhere to add the Comic Vine key on an iPad, and no covers

**What was wrong:** a Comic Vine key could only be added in the Mac app's Settings › Connected apps, and Comics didn't say so; on an iPad there was nowhere. A series without a cover picture beside its files showed a plain icon.

**What changed:** **Add key…** on Library › Comics opens a small box, on the Mac, iPad and iPhone. The key is tried with Comic Vine as it's pasted, kept only if it works, and the comics are checked with it straight away. *More › Change Comic Vine key…* changes it later. Covers now come from the first page inside the first issue (`.cbz` and `.cbr`), with no key needed.

**On the iPad:** Library › Comics: covers show. **Add key…**, **Paste key**.

**Receipt:** `ISSUE-0298: covers show: yes/no; the key was taken on the iPad: yes/no`

## ISSUE-0299: Collected comics said "no issue number", and filing needed ComicTagger

**What was wrong:** the Comic Vine check read every comic as a single issue. A collected edition (*Amazing Spider-Man Masterworks Vol. 3*) has a volume number, so it said *No issue number*: 130 of one library's 136. Filing then asked for ComicTagger, installed in Terminal, and one damaged comic stopped the whole filing.

**What changed:** a collected edition goes by its volume, in a series that is itself a collection, whichever way round Comic Vine writes its name. *Batman Vol. 2* is still never taken for issue 2 of Batman: it says *Collected edition*. A comic with no number is matched only to a series of one issue. Library files comics by itself (the details written in, a `.cbr` opened with the Mac's own `bsdtar`): nothing to install. One that can't be opened stays, and the rest are filed. What needs a look is said once a series.

**On the Mac:** Library › Comics › **Check**. Expected: far more matched than before, and no line about ComicTagger. Then **File…**, look at a few in Komga or Kavita, and press **Undo** in Recently done if anything looks wrong.

**Receipt:** `ISSUE-0299: comics matched: N of N; no ComicTagger line: yes/no; filed ones open: yes/no`

## ISSUE-0214: The redrawn logos, not yet seen on the owner's own accounts

**On the Mac**, once a release has it:

1. Finances › Accounts: Fidelity shows its green pyramid and American Express a blue circle filled to its edge.
2. Finances › Transactions: Royal Caribbean shows a sharp white crown and anchor on navy, and Truly Nolen its yellow badge.
3. Home › Subscriptions: no logo is blurred, or a small picture in a white ring.
4. To use a picture of your own instead, open the transaction or account, pick it under *Logo*, and save: yours shows.

Paste back: `ISSUE-0214: Fidelity ok/no, Amex fills its circle yes/no, Royal Caribbean sharp yes/no, Truly Nolen ok/no, still wrong: ___`

## ISSUE-0212: The logos of subscriptions and payees, not yet seen on the owner's own transactions

The tests use made-up payees; a bank writes each shop its own way. To check on the Mac, with the release that has it:

1. Open Finances › Transactions and scroll a month: each shop, restaurant and airline has its own logo, sharp, never stretched or cut off.
2. Open the dashboard's Subscriptions: each has its own logo. YouTube TV, YouTube Music and YouTube are three different ones.
3. Look for a person or a small local business with another brand's logo. There should be none.

Paste back: `ISSUE-0212: wrong or missing logos: ___ (none, or the payee's wording as the bank writes it)`

## ISSUE-0208: Filing games already on the drive for RomM, and its Undo, not yet run on the real games

`homelab media games` lifts games out of franchise folders for RomM, sets whole, with Undo. Proved with made-up libraries only (failed moves, a pulled drive, a run cut off), never on real games or the real exFAT drive.

**Verify on the Mac**, in the homelab folder with the games' drive plugged in:

1. A preview only: `./homelab media games scan`. In a library filed already it ends with *Every game is in place*, or lists a few to file. Nothing moves.
   Or in the app: Library › Games. With everything in place there is no line about filing; else **Preview** lists the games, and Cancel moves nothing.
2. `ls -a "$(grep '^MEDIA_ROOT=' .env | cut -d= -f2)/games/.romm-filing"`: `moves.tsv` is there as before, and no `filed-…tsv` is.
3. `./homelab media games undo` says *There's nothing to undo.* It never offers the filing another script did.
4. Only if step 1 listed games you agree with: `./homelab media games file --apply`, and answer yes. Then `./homelab media games undo --apply` puts them back.

5. Library › Games › *Platforms*: consoles with their BIOS files say *BIOS complete*. PlayStation 2 is complete with one file.

Receipt: `ISSUE-0208: step 1 ended with ___, moves.tsv still there yes/no, undo offered nothing yes/no, consoles saying BIOS missing: ___`

## ISSUE-0207: Finances' new Investments line, bills to settle, goals and Your banks, not yet seen on the real plan

Tested with a made-up household only. To check on the Mac, with the release that has it:

1. Open Finances › Investments and click one account, then a second: the line, the figure and the positions follow the ones picked. *All accounts* brings them all back.
2. If the Dashboard has *Recurring*, press **Skip** on one, then **Undo**: it goes, then comes back.
3. Open Finances › Goals: each goal with a day says *On track* or *Behind*, and *Financial independence* has a year.
4. Open Finances on the phone, then Transactions: the list starts under the month's three figures, and **Filters** opens the pop-ups.

5. In Transactions › **From the bank** › **Your banks**: each connection is listed as *Read every day*, or has **Reconnect**. With Plaid keys saved, **Reconnect** opens Plaid's page in the browser, and the row turns to *Read every day* a few seconds after you finish there.

Receipt: `ISSUE-0207: Investments follows the accounts yes/no, Your banks listed yes/no, Reconnect worked yes/no/not needed, Skip and Undo yes/no/none to try, goals marked yes/no, phone list near the top yes/no`

## ISSUE-0206: Logos in Finances after the logo service asks once more, not yet seen on the real plan

The tests use a stand-in for Logo.dev and made-up shops. To check on the Mac, with the release that has it:

1. Open Finances › Net worth: Fidelity is the green pyramid, American Express the blue *AMEX*, and each other bank its own logo. None is a letter.
2. Open Transactions, wait a minute, then open it again: the shops' logos are sharp and fill their circles.
3. Open Library › Games: each game has its console in colour.

Receipt: `ISSUE-0206: accounts with a letter ___, blurry shops ___, consoles in colour yes/no`

## ISSUE-0205: Library's genre menu and its phone dropdown, not yet seen with the real library

The genre count now keeps each film's, show's and book's genre (`~/.homelab-media/genres-<library>.json`) for the table to filter by. Proved with made-up films and books only.

**Verify on the Mac:**

1. Library › Movies › *To do* › *Genres not counted yet* › **Count**. When it ends, a genre menu stands over the films; **Drama** lists only dramas.
2. On the phone, open Library: one dropdown says *Overview*; tapped, it lists every section, and **Movies** opens Movies.

---

## ISSUE-0204: Library's new front page, with Games and Podcasts in the drive's bar, not yet seen on the real Mac

Games' folder is measured in the background with the libraries, at most every six hours, so its part of the bar comes a while after the first look. Proved with made-up folders and sizes only.

**Verify on the Mac:** open Library, and open it again a few minutes later.

1. The drive's bar names Games and Podcasts, each with a size close to what Finder's Get Info says for its folder.
2. *Needs you* › **Show**: *Blocked* comes first, then *Needs a look*, then *Can be tidier*; **Movies** across its top leaves only films.

---

## ISSUE-0203: A bank read through Plaid not yet seen on the real Mac with real Plaid keys

A bank SimpleFIN can't read could only come in from a file. Now `homelab finances plaid connect` signs in to it on Plaid's page and it is read with the others (`internal/plaid`), as `Bank Sync.md` says. Proved with a stand-in for Plaid only, never with real keys or a real bank.

**Verify on the Mac** (with a Plaid Trial plan's production keys in `.env`; connecting a bank uses one of its 10 places for good):

1. `./homelab finances plaid connect`, then sign in on the page it names: *(the bank) is connected: N accounts*.
2. `./homelab finances plaid connect` again with the same bank: *(the bank) is connected already: kept as it was*.
3. Finances › Transactions › **From the bank** lists its accounts. Bring one in, then `./homelab finances bank --apply`, twice: the second says *0 new transactions to review*.

---

## ISSUE-0202: Games from Downloads filed into RomM's folders, not yet seen on the real Mac

A game in Downloads was left there. Now the inbox files it in `games/roms/{platform}` (`tools/media/games_file.py`), sets whole, names unchanged. Proved with made-up files in temporary folders only (`tests/test_games.py`), never with a real game or RomM.

**Verify on the Mac** (from the first release after 0.61.0): put one game you own, and one `.cue` game in its folder, in Downloads and wait 5 minutes, then in the homelab folder:

1. `./homelab media inbox --apply`: *Filed (its name) in (its platform)* for each, unless the minute's own run filed them first.
2. Library's **History** (the clock) has a line for each, *Games › (platform)*. **Undo** on one puts it back in Downloads, whole.
3. After RomM's next scan, the other is there.
4. Put an update for a Switch game you have in Downloads: it lands in `games/roms/switch/(the game)/update`, and after RomM's next scan the game is one entry with the update under **Files**.

---

## ISSUE-0201: The bank read by itself each day not yet seen on the real Mac with a real SimpleFIN link

The bank was read only by hand. Now the computer's timetable reads it once a day (`internal/banksync`, `homelab finances bank --apply`), as `Bank Sync.md` says. Proved with a stand-in for SimpleFIN and temporary folders only.

**Verify on the Mac** (from the first release after 0.61.0, with a bank connected and each account brought in once by hand):

1. `cd ~/homelab && ./homelab finances bank`: *From the bank: N new transactions to review, N balances. Nothing is saved yet: add --apply*.
2. `./homelab finances bank --apply`, then the first command again: *0 new transactions to review, 0 balances*. In Finances › Transactions, none is there twice.
3. The next day after 8 in the morning, with the computer awake: `tail -3 scripts/logs/finances-bank.log` ends with that morning's *From the bank:* line.

---

## ISSUE-0200: slskd's folder in Needs you, and each album in the apps' folders filed by itself, not yet seen on the real Mac

The inbox took each folder directly in downloads for one download, the apps' own included. `soulseek`, held for DroppedNeedle, stood in *Needs you* after half an hour, and `droppedneedle`, with every album in it, was filed as one: an album that couldn't be filed held up the rest, and once all of it was filed the folder itself was removed. Now the homelab lists the apps' folders (`AppFolders`, `internal/media/settings.go`) and the sweep looks inside them (`downloads_in`, `tools/media/inbox_classify.py`); no answer in Needs a look acts on one whole. Proved with temporary folders only (`InboxAppFolders`).

**Verify on the Mac** (from the first release after 0.61.0): in the homelab folder, `./homelab media inbox --apply`, then `python3 -c 'import json; print([n["name"] for n in json.load(open("data/media-needs.json")) if n["name"] in ("soulseek","droppedneedle")])'` prints `[]`; `ls -d "$(grep '^DOWNLOADS_ROOT=' .env | cut -d= -f2)/soulseek"` prints the folder; Library's *Needs you* has no *soulseek* row.

---

<!-- Lane A (the system side): add an issue just below this one. -->
## ISSUE-0377: Duplicati's restore leaves out links that point outside a folder, and says it completed
Restored from Duplicati's own page, a link in an app's folder that points outside it (`/config/lib`) is left out, and Duplicati says *Completed* with no warning. Seen on 2.4.1.1, on Linux, Dec 31, 2026. `homelab rebuild` brings such links back; `homelab restore check` compares what came back with Duplicati's list of the night, and names what is missing.
**Until then:** after a restore from Duplicati's page, compare the folder with the app's own before using it.
## ISSUE-0376: A start of the apps that hangs still holds up the nightly backup and updates
When the apps' start after a restart never ends, the health checks run beside it from two hours in (#1503) and can alert. The rest of the timetable, the nightly backup and updates among it, still waits for the start to end.
**Until then:** when the alert comes, restart OrbStack (or Docker), or the computer.
## ISSUE-0341: Apps' keys read from their own folder only, not yet seen with the real apps
Since #1484 an app's key is read only from a file in the app's own folder, and one that is a link to somewhere else is refused and said. Proved with made-up folders. On the real Mac, every key that worked before has to work still.
**Verify:** Home › More… › **Test everything**, then **Copy result**, the morning after updating.
**Expect:** the line *ISSUE-0134* says *0 keys refused*.
## ISSUE-0340: Move out and Move in, not yet run on a real Mac
A move to another computer: one file with everything, and the steps that bring it back there (#1458 to #1485). Each night it is run on Linux with real Docker and real apps (`TestRebuildFromDuplicati`). Not yet seen: a real Mac at either end, and the refusal of a Desktop or Documents folder that iCloud Drive syncs on a Mac signed in to iCloud.
**On a Mac:** needs a second computer. Not beside a homelab that runs: both would use the same ports and names. The file holds every password: delete it after.

## ISSUE-0330: The nightly SQLite copies were made, and loaded by nothing

**What was wrong** (found by reading the code, Dec 28, 2026): each night the homelab makes a checked copy of about 30 apps' SQLite databases, but `homelab rebuild` and `homelab move in` loaded only the PostgreSQL ones. DroppedNeedle's database is in a Docker volume, in no folder's backup, so it would come back empty. After a rebuild the others start on Duplicati's copy of their folder, made while they ran, which can be torn. Baikal and Open WebUI had no checked copy at all.

**What changed:** before the apps start, each SQLite database is checked. Only a damaged or missing one is replaced, with the newest copy that is good; the damaged file is kept beside it as `<file>.damaged-<stamp>`. A good file, or one that couldn't be checked, is left alone. Baikal and Open WebUI are copied each night too. `homelab validate` refuses a SQLite copy that nothing could put back.

**How it is tested:** against fakes, and each night against real Docker on Linux (`TestRebuildFromDuplicati`): Vaultwarden's database is cut in half before Duplicati copies it, DroppedNeedle's is in its volume, and both must sign in after the rebuild. Not run on a Mac: a rebuild there means a second, empty homelab folder.

## ISSUE-0354: An app that lost its drive for a moment kept running with its library gone

**What was wrong:** an external drive dropped out and came back. The Mac read it again, but Navidrome, running through it, got "Bad file descriptor" and greyed out every album. *Tidy Navidrome* would then have removed those songs' entries, with their plays. And *Fix all* stood at 0% with its ring on the wrong row while it was still checking.

**What changed:** the watchdog, every 15 minutes, restarts an app that can't read a drive the computer can (once in 6 hours at most; *Restart an app that stops answering* turns it off), and says so. Jellyfin and Decypharr wait until nothing plays. When the restart didn't bring the drive back, OrbStack itself lost it (the owner's Mac, Dec 27): it restarts no other app, and Home's *Drive* row has **Restart OrbStack** (`homelab drives reconnect`), from the phone too. That stops every app for a minute or two, not while something plays or runs, and says *Drive is back* only once every app reads it. *Tidy Navidrome* keeps every entry whose song is on the drive, and stops when that is most of them. *Fix all* says *Checking your libraries*, on the row it is on.

**Verify on the Mac:** with Navidrome open, eject the drive, plug it in again, and wait 20 minutes. Then, in the homelab folder: `docker exec $(docker ps -q --filter label=com.docker.compose.service=navidrome) ls /Volumes/<drive>/music | wc -l`. Expected: as many folders as the Mac shows, and a notice that names Navidrome.

If Home shows *Drive, Apps lost it* instead, press **Restart OrbStack** and run the command again.

**Receipt:** `ISSUE-0354: folders ___, the notice came yes/no, Restart OrbStack brought it back yes/no/not needed`

## ISSUE-0138: Renewing the certificate and rerunning a backup from Home's number, not yet tried against the real Mac

- **What happened (Dec 24, an iPad):** *Needs you* listed the certificate, Nginx Proxy Manager's log about the same certificate, and a failed Duplicati job. Each had only *Open*, and none led to a place where it could be put right from the iPad.
- **Fixed:** the first two are one row with **Renew** (`homelab domain renew`, the certificate alone); a new Cloudflare token is asked for there, only when the saved one is refused, and saved once Cloudflare takes it. The job has **Back up now** (`homelab duplicati run "<job>"`), which checks its files again if they had failed a check. A Duplicati job is never repaired by itself: a repair can delete files at the destination.
- **Proven so far:** against a stand-in proxy, Cloudflare and Duplicati only.

**Verify on the Mac or the iPad:** Home's number › **Renew** says *Renewed* within two minutes, and the number goes. **Back up now** beside *Photos backup* says *Backed up*, or why it couldn't.

## ISSUE-0139: A failed off-site job showed Duplicati's own error, six lines of it

**What happened (Dec 24, an iPhone):** three off-site jobs had failed, and Backups showed Duplicati's own error for each, a backup file's long name in it, over six lines. The job's size and next run were pushed to the side.

**What changed:** the reason in a few words (`internal/duplicati/why.go`), what to do about it a tap or a hover away, and size and next run on a line of their own under the name. The watchdog's alert says the same words. An error the homelab has no words for is kept on one line, without the file's name.

**Not known yet:** why the files couldn't be read. *Input/output error* on a file in the cloud drive's folder fits one the drive keeps online only ([ISSUE-0003](<#issue-0003-duplicati-writing-into-the-proton-drive-folder>)), but it hasn't been looked at on the Mac.

**To check, on the iPhone:** Home › Backups. Each job is a name, then its size and when it runs next. One that failed also has a few red words; tap them for what to do.

**Receipt:** `ISSUE-0139: a failed job is a few words: yes/no; a tap says what to do: yes/no`

## ISSUE-0140: Safari's tab showed a grey letter, not the shield

The homelab's tab in Safari on the iPad showed a grey letter, not the shield, even after an update gave its icons new addresses. The page gave Safari a PNG, also under the name `favicon.ico`. Safari is reported to take a real `.ico` before any PNG (WebKit bug 315573), so there is one now, with the shield at 16, 32 and 48 pixels. The larger icon also answers at the two addresses Safari tries by itself (`/apple-touch-icon.png` and `/apple-touch-icon-precomposed.png`).

Tests check what is sent, not what Safari draws with it.

**To check on the iPad:** update the Mac, close every tab of the homelab, then open its page in a new tab. The tab shows the blue shield. If it still shows a letter: Settings › Apps › Safari › Advanced › Website Data, delete the homelab's entry, and open the page again. First make sure no transaction is still waiting to save: deleting the entry drops it, and the iPad has to be paired again.

**Paste back:** `ISSUE-0140: the shield shows in Safari's tab: yes/no; after deleting Website Data: yes/no/not needed`

## ISSUE-0141: Home's Needs you says why a backup failed, and what to do

Home's *Needs you* listed each failed off-site backup on its own row, all saying *Last run failed*: nothing about why, or what to do. Backups that failed for the same reason are now one row, counted once, with the reason and what to do first. It names the app that keeps the backup folder in sync, such as Proton Drive. *Back up now* runs each in turn.

**On the iPad**, with an off-site backup that failed:

1. Tap the number on Home. One row names the backups, says why they failed, and what to do.
2. Do that on the Mac, then tap *Back up now*. The row says *Backed up* and the number goes.

Paste back: `ISSUE-0141: the row says why and what to do: yes/no; gone after a good backup: yes/no`

## ISSUE-0142: Library and Finances turned on or off, from the Welcome and in Settings

**What changed:** Library and Finances can each be turned off, for every device at once (`SHOW_LIBRARY`, `SHOW_FINANCES`; Settings › General). Off hides the section and rests its own work: filing downloads, bank reads, money alerts. Nothing in it is deleted, and a household member's own Finances are not affected. A new homelab starts with both off, and the Welcome asks. Its sidebar lists what was picked and ticks each off as it starts.

**On the Mac:** open Settings › General and turn Finances off. It goes from the sidebar here and, once looked at again, from the iPad. Turn it on: everything is as it was.

**Receipt:** `ISSUE-0142: Finances off everywhere: yes/no; back with everything in it: yes/no`

## ISSUE-0143: Home kept every app under Your own apps after a lost answer

**What was wrong:** the page asked for the catalog once as it opened. When that one answer was lost (an iPad waking up, a change of network), Home knew no app's category and drew all of them under Your own apps until the next refresh.

**What changed:** it keeps asking until the catalog comes, and draws no drawer meanwhile rather than a wrong one.

**On the iPad:** use Home as usual for a day, refreshing it now and then.

**Receipt:** `ISSUE-0143: the categories always there: yes/no`

## ISSUE-0144: Pinchflat: YouTube channels saved for Jellyfin

**What changed:** Pinchflat is in the Store. It saves new videos from the YouTube channels and playlists you add into a folder of their own on the media drive, for a Jellyfin library. It can't reach any other folder.

**On the Mac:** install Pinchflat, add one channel with a cutoff date of last week (its note has the steps), and add the `youtube` folder to Jellyfin as Shows.

**Receipt:** `ISSUE-0144: a video saved by itself: yes/no; it plays in Jellyfin with its picture: yes/no`

## ISSUE-0146: An off-site backup that failed could only be tried again, with nothing to say how far it was

**What was wrong:** *Back up now* on a failed off-site backup only ran it again, so one that couldn't read a file the cloud drive keeps online failed again. The backups ran one by one from the page, so closing it stopped the rest. Nothing said how far one was. One that took longer than 15 minutes was called failed, because Duplicati's sign-in had run out. On an iPhone, any command that was hidden went out of sight altogether.

**What changed:** *Back up now* first fetches the backup's own small files, and the one Duplicati named, from the cloud drive, then backs up; one command runs them all on the homelab, page or no page. The row says *Backing up 1 of 3 · 45%*, or *Waiting for the backup folder* when nothing has moved for five minutes. **Minimize** puts it in a small bar that follows you, and a tap brings the window back.

**Not known yet:** whether files kept online are why the owner's backups fail, and whether macOS lets the homelab fetch them.

**On the iPad:** tap the number on Home, **Back up now**, then **Minimize**. The bar goes on over other pages; the same on the iPhone.

**Receipt:** `ISSUE-0146: percent seen: yes/no; minimized and went on: yes/no; ended with: Backed up / the words shown`

## ISSUE-0147: Analytics on an iPad counted the processor in single cores

**What was wrong:** on an iPad or iPhone, Analytics counted the processor in single cores: *225.5% of a core*, its bar full, and Memory had no bar.

**What changed:** every figure is of the homelab's whole machine, on every device. **Processor**, **Memory** and **Drives** have a screen each: what is used now and by what, the last hour, and every app by its use; Drives shows each drive, what is on it, and when it is full at the rate it fills. A tap on a card opens it, or the arrow beside *Analytics* in the sidebar, folded until pressed. Live figures only: no history is kept.

**On the iPad:** Home › Analytics: Processor says *in use*, Memory has a bar. Tap **Processor**.

**Receipt:** `ISSUE-0147: Processor is under 100% and says in use: yes/no; each card opens its screen: yes/no`

## ISSUE-0148: The homelab's memory is one figure

**What was wrong:** Analytics counted only the apps' containers as the homelab's memory. The container engine around them, Jellyfin, and what a Library job opens (Calibre, its browser) were in *Everything else*, or a dozen rows in Activity Monitor.

**What changed:** Memory's card says one figure, *Your whole homelab · 11.7 GB*. Its screen says of what: your apps, the engine's own part, Jellyfin, jobs running now, and the app itself. It is counted as Activity Monitor counts it. A Calibre you opened yourself isn't in it. A part that can't be read is named, never shown as 0. On Linux and Windows, and with Docker Desktop's newer engine, the engine's part can't be told, so the apps' sum stands there.

**On the Mac:** open Home › Analytics › Memory, wait ten seconds, and open Activity Monitor › Memory beside it. Add up OrbStack Helper, OrbStack, Jellyfin Server and homelab. The one figure should be within about 1 GB of that, when no Library job runs.

**Receipt:** `ISSUE-0148: the Your whole homelab figure: … GB; Activity Monitor's rows added up: … GB`

## ISSUE-0149: Library jobs left hidden browsers running

**What was wrong:** when Library stopped a book lookup that took too long, the browser Calibre had opened for it kept running, with nothing left to close it: up to a row for each of its tabs in the Mac's own list, and close to 1 GB a browser.

**What changed:** a Library job closes what its tools opened, as soon as the tool that opened it has ended, and everything left when the job is over or stopped. Only what that job was seen to open: a Calibre or a browser of your own is never touched, nor the container engine. On Windows nothing changes.

**On the Mac:** restart it once, so what earlier versions left is gone. Run Library › Books › **Check**, wait for it to end, then open Activity Monitor › Memory and search *calibre*, then *camoufox*. Expected: nothing for either. macOS keeps other makers' programs in rows of their own, so OrbStack, OrbStack Helper, Jellyfin Server and homelab stay.

**Receipt:** `ISSUE-0149: after a Books check, calibre or camoufox rows: none/N`

## ISSUE-0150: Download apps kept running by one request nothing was found for

**What was wrong:** the download apps rest when there is nothing to do, but one request nothing was found for, or one download that no longer moved, kept all of them running for good: about 1.9 GB on a 16 GB Mac.

**What changed:** a new request or a download on its way keeps them up, as before. A request not found within an hour and a half, or a queue in which nothing has moved for two hours, doesn't. They look again every 6 hours, and at once for a new request.

**On the Mac:** leave it alone for three hours with nothing downloading, then `docker ps --format '{{.Names}}' | grep -c 'sonarr\|radarr\|lidarr\|prowlarr\|bazarr'` shows `0`. Ask for a film in Seerr: within two minutes the same line shows `5`.

**Receipt:** ISSUE-0150: after three quiet hours: … running; after a new request: … running

## ISSUE-0151: Apps nobody uses sleep, and wake when opened

**What was wrong:** apps opened now and then (Stirling-PDF, Komga, Kavita, RomM, MoneyMatter) held about 1.1 GB on a 16 GB Mac all day.

**What changed:** each sleeps while nobody uses it, unless you turn that off: Home › Analytics › Memory › *Sleep when not used*, or the app's own page. (Where its Nginx Proxy Manager address couldn't wake it, only one you turn on: ISSUE-0373.) It is stopped after two or three hours without use (RomM twelve, for a game played in the browser), its database left up. Opening it from Homelab Wizard wakes it. Asleep, it is still backed up and updated at night, and nothing alerts. Its own address and phone apps wake it too (ISSUE-0373). An app resting for Library is now backed up too, and no longer says *Stopped by you*.

**On the Mac:** leave Stirling-PDF alone for three hours, then `./homelab status | grep -i stirling` says it is stopped and Home says *Asleep*. Press Open: a small sheet says *Waking Stirling-PDF…*, then its page opens.

**Receipt:** ISSUE-0151: asleep after … hours: yes/no; Open woke it in about … seconds; memory before … GB, after … GB

## ISSUE-0152: SeerrNG: one request for a book and its audiobook

**What changed:** SeerrNG is in the Store, with ChaptarrNG, which finds the books. One search, one press, and the book, the audiobook or both arrive in Books and Audiobooks. Tried with the real apps, a stand-in site and a stand-in Jellyfin; TorBox bringing a real book isn't tried.

**On the Mac:** install SeerrNG (it asks for your free Hardcover key), then Home › More… › Connect apps. Open SeerrNG, sign in with your Jellyfin name, search a title, choose the book and the audiobook, press Request.

**Receipt:** `ISSUE-0152: book in Books: yes/no; audiobook in Audiobooks: yes/no; request says Available: yes/no, after … minutes`

## ISSUE-0153: ROMarrNG: games on the same request page

**What changed:** ROMarrNG is in the Store. With SeerrNG it adds Games to the request page: search a title, choose the console, press Request, and it arrives in Games by console. Tried with the real apps and a stand-in site; a real site isn't tried.

**On the Mac:** with SeerrNG set up, install ROMarrNG (it asks for nothing), then Home › More… › Connect apps. Open SeerrNG, choose Games, search a title one of your Prowlarr sites has, press Request.

**Receipt:** `ISSUE-0153: Games in SeerrNG: yes/no; the game in Library › Games, right console: yes/no, after … minutes`

## ISSUE-0154: Comics fetched by Kapowarr, and filed from Downloads

**What was wrong:** nothing fetched comics, and Library left a comic in Downloads where it was. With the comics drive away, one downloaded beside a book went to the Trash as a leftover.

**What changed:** Kapowarr is in the Store: follow a series and its issues come by themselves. Library files comics from Downloads, Kapowarr's or your own, into their series' folder in Comics, with Undo. A comic is never a leftover. Kapowarr wasn't tried with a real Comic Vine key or a real download.

**On the Mac:** install Kapowarr, then Home › More… › Connect apps. Open Kapowarr, Add Volume, pick a short series. With Auto-file on, its issues are in Library › Comics a few minutes after they finish.

**Receipt:** `ISSUE-0154: Connect apps all done: yes/no; the comic in Library › Comics: yes/no, after … minutes; downloaded twice: yes/no`

## ISSUE-0155: Apps already running here move in with one button

**What was wrong:** someone with a server already running apps had to move them one command at a time, and the first page offered them nothing. An app that didn't start after moving was left half moved.

**What changed:** Home › More… › *Move apps in* lists every app of the Store already running here, whatever its containers are called. One button moves them, one at a time, with their data. One that doesn't start is put back as it was. One that would leave something behind stays, with the reason. *Move in* is also on Welcome and on such an app's page. The old containers are only stopped, and other containers are left alone.

**On the Mac:** only for a machine that runs apps outside the homelab. Home › More… › *Move apps in*, untick what should stay, then *Move N in*. Nothing to do where every app is already the homelab's: the button isn't there.

**Receipt:** `ISSUE-0155: apps moved in: …; put back: …; their data is there: yes/no`

## ISSUE-0156: An audiobook asked for while the download apps rest could wait for good

**What was wrong:** the download apps rest while nothing is on its way. An audiobook asked for in ReadMeABook meanwhile was looked for once, with Prowlarr asleep, and again only at midnight, when Prowlarr was most likely asleep too. It could wait for good.

**What changed:** the request wakes them, and ReadMeABook is told to look again as soon as Prowlarr answers. One nobody has is looked for again every six hours. Tested against a stand-in written from ReadMeABook's own code. LazyLibrarian is not covered: it searches on its own times.

**On the Mac:** with ReadMeABook installed and Prowlarr resting (`./homelab status | grep -i prowlarr` says so), ask for an audiobook. Within about ten minutes Prowlarr runs, and the book is downloading or says it wasn't found.

**Receipt:** `ISSUE-0156: Prowlarr woke after … minutes; the audiobook: downloading/not found/still waiting`

## ISSUE-0157: Languages to keep took codes only, and a change never reached Tdarr

**What was wrong:** *Languages to keep* was a box for codes. A name or a short code typed there (*English*, *fr*) matches no track in a film, so Tdarr would have removed every subtitle, those to keep with them; *fra* missed the many files that say *fre*. And a change to it, or to *Shrink video to*, never reached Tdarr once it was set up. *ProtonVPN server countries* and Paperless's language were typed too: one Gluetun or Paperless doesn't know stops downloads, or reading documents.

**What changed:** languages are picked by name, and the last one can't be taken out. What was typed before is read right too. The VPN's countries (those with servers for torrents) and Paperless's languages (the five it comes with) are picked the same way. The next *Shrink*, or the next time Library collects from Tdarr, gives Tdarr the new choice; plugins someone changed in Tdarr itself are left alone. Tested against a stand-in for Tdarr.

**On the Mac:** *Settings › Library*: add a language and save. Press *Shrink* on Movies (or wait, with films already queued). The job's lines say *Tdarr has the languages and video codec from Settings now*. In Tdarr, *Libraries › Tidy Up · Movies › Transcode options* lists the language in both *Clean* plugins. Take it out again after.

**Receipt:** `ISSUE-0157: languages shown by name: yes/no; Tdarr has the added one: yes/no`

## ISSUE-0158: Backups and an app's page were long to scroll on a phone

**What was wrong:** on a phone, Backups listed every app that was fine, and every off-site job that ran, open: nearly two screens to scroll past. An app's page gave a card's height to each *Nothing yet*.

**What changed:** on a phone what's fine is folded under its count, and what needs a look stays open. An empty card is two lines beside its button. On the Mac and an iPad nothing changes.

**On the iPhone:** open *Home › Backups*: *Up to date* and *Jobs* are one line each, and a tap opens them.

**Receipt:** `ISSUE-0158: Backups folds what's fine: yes/no; a tap opens it: yes/no`

## ISSUE-0159: All apps was thirteen screens on a phone

**What was wrong:** *All apps* was thirteen screens on an iPhone: big tiles, two to a line, that didn't say what an app does.

**What changed:** on a phone an app to add is one row: its logo, its name, what it does, and *Install*. What goes with your apps, and the stacks, show their first few, with *Show all*. A stack you made always shows. The Mac and an iPad keep the tiles.

**On the iPhone:** open *Home › All apps*.

**Receipt:** `ISSUE-0159: apps to add are rows that say what they do: yes/no; Show all works: yes/no`

## ISSUE-0160: All apps put your own apps under a page of suggestions

**What was wrong:** *All apps* opened on about twenty suggestions, with the apps you already have below them.

**What changed:** it shows one line of what goes with your apps and one of stacks, each with *Show all*, then your own apps.

**On the Mac:** open *Home › All apps*.

**Receipt:** `ISSUE-0160: my own apps are in sight without a long scroll: yes/no`

## ISSUE-0161: A narrow window cut the names in Budgets, Podcasts and Books

**What was wrong:** With the Homelab Wizard window made narrow, Budgets cut its category names to a few letters and stacked the month's three figures, and Library cut the names of podcasts and books.

**What changed:** In a narrow window the names keep their room. The columns that give way (a podcast's size, a book's format) are on that item's own page. The month's three figures stand side by side.

**On the Mac:** Make the window as narrow as it goes with the sidebar's words still showing. Open *Finances › Budgets*, then *Library › Podcasts* and *Books*.

**Receipt:** `ISSUE-0161: names readable in a narrow window: yes/no`

## ISSUE-0162: Words printed over each other on a sideways or very small iPhone

**What was wrong:** On an iPhone turned sideways, *Folder missing* printed over *Audiobooks* on Library's front page, *Net worth* broke onto two lines, and Budgets stacked the month's three figures. On the smallest iPhones, Net worth's figure ran into its gain, and Movies and Investments cut a line off.

**What changed:** Each has its own room at those sizes.

**On the iPhone:** Turn it sideways and open *Library*, then *Finances › Budgets* and *Net worth*.

**Receipt:** `ISSUE-0162: sideways, nothing printed over anything else: yes/no`

## ISSUE-0163: Home: a count printed over a category's name in a narrow window

**What was wrong:** On Home, with a window about as wide as an iPad, *4 running* was printed over a category's name when that row also had an *Apply* button. On the smallest iPhones, a budget's figures ran into what was left of it, and Investments' *Gain* into *This month*. The layout check compared boxes, so words that ran out of theirs passed it.

**What changed:** Beside an *Apply* button, or in a narrow column, the count stands without its word. The smallest iPhones give those figures their own room. The layout check now fails when words are printed over other words, on every screen it looks at.

**On the Mac:** With new settings waiting to be applied, open Home and make the window narrow. Each category's name is readable beside its count and *Apply*.

**Receipt:** `ISSUE-0163: names on Home readable in a narrow window: yes/no`

## ISSUE-0164: Phone: a stack's name broke in two, and a device's lists were cut

**What was wrong:** On a phone, a stack's name broke in the middle of a word (*Clo-ud*). In *Settings › Devices*, the lists were cut (*Can make chan*) on the smallest iPhones and on a phone turned sideways. On the smallest iPhones, an app's *Memory* and *Last backup* stood away from the edge, and *Update* stood alone on the left.

**What changed:** A stack's name goes under its apps' icons, on one line. The lists have the room their words need. An app's page lines up, and *Update* is on the right.

**On the iPhone:** Open a stack you made from *All apps*, then *Settings › Devices* with the phone turned sideways.

**Receipt:** `ISSUE-0164: stack name whole: yes/no; device lists whole, sideways: yes/no`

## ISSUE-0165: Finances' forms: titles whole and level

**What was wrong:** on the smallest iPhones, *Add someone who gets paid* was cut to "Add someone who g…" and its picture was squashed. In the forms without a picture, the title sat higher than the ✕ beside it.

**What changed:** the form is *Add a paycheck*, as the button that opens it says. Every Finances form's title is level with its ✕, and a picture beside it stays round.

**On the Mac:** Finances › Bills & paychecks › Paychecks › *Add a paycheck*. The title is level with the ✕.

**Receipt:** `ISSUE-0165: title level with the ✕: yes/no`

## ISSUE-0166: New stack on a phone turned on its side

**What was wrong:** on a phone turned on its side, *New stack* and *Edit stack* had their *Make stack* and *Save* below the edge. They had both a *Close* and a *Cancel*, and a smaller title than every other pop-up. On the smallest iPhones, *Remove old containers* touched its button and *Connect apps* broke over two lines.

**What changed:** the stack's buttons stay in sight at any size, and *Cancel* is the one way out. The titles keep clear of what is beside them.

**On the Mac:** on the iPhone turned on its side, Home › All apps › *New stack*: *Make stack* is in sight.

**Receipt:** `ISSUE-0166: Make stack in sight on its side: yes/no`

## ISSUE-0167: Library: an item's buttons on a phone turned on its side

**What was wrong:** on a phone turned on its side, an album's or a show's page in Library had its *Close* and *Open* below the edge, under the songs.

**What changed:** the two buttons stay in sight, and the list goes under them.

**On the Mac:** on the iPhone turned on its side, Library › Music › an album: *Close* and *Open* are in sight.

**Receipt:** `ISSUE-0167: Close and Open in sight on its side: yes/no`

## ISSUE-0168: Keep or let go and All activity: buttons out of sight in a low window

**What was wrong:** in Library's *Keep or let go*, on a phone turned on its side and in a low window, the cover took all the room and *Keep*, *Let go* and *Done* were below the edge. An app's *All activity* had a small bare search box, and its *Close* went below the edge. Some pop-ups' titles sat lower than the button beside them. On the smallest phones, a payment in Finances › Recurring broke on to three lines, and Library's *Find anything* was half its card's width.

**What changed:** the cover stands beside the buttons, or shrinks; *All activity* has the app's own search box and its *Close* stays in sight; titles are level with their buttons; a payment is two lines, and *Find anything* spans its card.

**On the Mac:** on the iPhone turned on its side, Library › *Keep or let go* › Go through: the cover and every button show at once.

**Receipt:** `ISSUE-0168: every button in sight on its side: yes/no`

## ISSUE-0169: Settings jumped as something changed, and Save covered the title

**What was wrong:** On every Settings page, changing anything brought in a bar with *Save*: the page went down under the finger, and the bar covered half the title. *Hidden libraries* was a box for typed codes. A Comic Vine key that stopped working sent you from *Needs you* to Settings to look for its box. In a low window, *Add your own app* had its button below the edge.

**What changed:** *Save* comes up level with the page's title, or across from *‹ Settings* on a phone; nothing moves, and it stays in sight as the page scrolls. *Hidden libraries* are picked by name. *Needs you* takes a new Comic Vine key right in its row. *Add app* stays in sight.

**On the Mac:** 1. Settings › Library: turn a switch off. The page doesn't move, and *Save 1 change* is beside the title. Turn it back on. 2. The same page: *Hidden libraries* offers names to pick. 3. The same page on the iPhone: *Save* is at the top right, also after scrolling.

**Receipt:** ISSUE-0169: page held still: yes/no; libraries picked by name: yes/no; Save at the top right on the iPhone: yes/no

## ISSUE-0170: The apps' one sign-in could only be set up in a terminal

**What was wrong:** Karakeep, Open WebUI, Paperless-ngx, Mealie and Vikunja can take the household's Pocket ID passkeys, but only `./homelab sso setup` in a terminal connected them: no screen did, or said which were.

**What changed:** Settings › People has a *One sign-in* box: each running app that can, *Passkey* or *Its own password*, and **Use passkeys** for the ones that aren't yet. Each is backed up and restarted; one that doesn't start that way is started again as it was. The box shows only with Pocket ID running and a domain. Immich keeps its own steps (`./homelab sso setup immich-server`).

**On the Mac:** with Pocket ID and a domain, Settings › People › *One sign-in*: press **Use passkeys**, then sign in to one of the apps listed with your passkey.

**Receipt:** ISSUE-0170: the box lists the apps: yes/no; one opens with a passkey: yes/no

## ISSUE-0171: A lost computer could only be brought back in a terminal

**What was wrong:** with the computer lost, bringing everything back from the backups was `./homelab rebuild` in a terminal only. The new computer's Welcome screen never said it could be done.

**What changed:** the Welcome has **Restore it from a backup**: the backup folder (found from the drive or cloud folder it is in, too), the Secrets passphrase, and one bar with what is being brought back. A stop says why on the same page, with everything typed kept; once the files are back it carries on with no passphrase, also after the app was closed. At the end it names what lives on its own drive and isn't there yet (photos, books). Only on the computer itself, never from a phone, and never over apps' data that is already there.

**On the Mac:** needs a second computer, or a new user account with no homelab: install the app, **Set it up for me**, then **Restore it from a backup**. Don't leave both running. Skip it if you have neither.

**Receipt:** ISSUE-0171: restored on another computer: yes/no/skipped; the apps opened with their data: yes/no

## ISSUE-0172: Back up now could sit at one line for hours

**What was wrong:** *Back up now* could sit at "Backing up 1 of 3…" for hours. Fetching a backup's files from the cloud drive took up to 15 minutes a job without a word. When Duplicati was held by another backup that never moved, the next one waited behind it for good, and nothing said so. Duplicati's own Stop does nothing then. After three hours it ended as "Backed up". And once Safari loaded the page anew, the backup was no longer followed.

**What changed:** Every stage is said: *Getting files ready · 40%*, *Waiting for Photos*, *Paused while Library works*, then the backup's own percentage. A file the cloud drive doesn't hand over within a minute is passed over. When nothing has moved for 30 minutes the wait ends, with what to do. *Try again* then starts Duplicati again if it still stands exactly where it stood, and goes on. A backup still running after three hours says *Still going*. The small bar comes back after the page loads anew.

**On the Mac:** Open Proton Drive and let it finish. On the iPhone, press *Back up now* in Home's *Needs you*, then *Minimize*. The bar changes its words or its percentage as it goes, and ends with *Backed up* or a reason.

**Receipt:** `ISSUE-0172: the bar said more than "Backing up": yes/no; it ended with: …`

## ISSUE-0173: Backups: what needs a look is first, with its button

**What was wrong:** Backups that failed were at the foot of the page, one red row each, with nothing to press, under a long list of apps that were fine. Finances' demo was only in the menu beside *Add*.

**What changed:** What needs a look is at the top: backups that failed for one reason are one row, with why, what to do and *Back up now*. What's fine is folded under its count, for the apps and for the encrypted backups. A copy that shrank to under half its size stays in sight. *Finances demo* is also in Settings › General.

**On the Mac:** Open Backups: what failed is first, and *Up to date* opens to the rest. Settings › General › *Finances demo* › *Try it*: expect *Demo* above Finances.

**Receipt:** `ISSUE-0173: what needs a look is first, with its button: yes/no; the demo opens from Settings: yes/no`

## ISSUE-0174: Setup on the web page: steps with nothing to press, and no way to clear Home's card

**What was wrong:** On the web page, Setup left out which steps are optional. *19 passwords aren't in your password manager yet* and *Access away from home* counted as left to do, on Home's *Finish setting up* too, with no button to do them or put them away. The passwords could only be ticked one app at a time.

**What changed:** Every step left has a button that does it, or says it is done on the computer; an optional one has *Not needed*. *Save them* lists every password still to save, each with *Copy* and a tick, and *I have them all*. Home's card goes once they are done or not needed. A device that only looks is asked for nothing.

**On the Mac, or an iPad that may make changes:** Settings › Setup, *Optional* › *Show*, *Save them*: copy one, tick it, *Done*. The number goes down. Press *Not needed* on one you don't want: Home stops asking.

**Receipt:** `ISSUE-0174: Save them lists every password: yes/no; Not needed clears it from Home: yes/no`

## ISSUE-0175: The web page's Face ID lock: another app answered in the phone's place, and it asked over and over

**What was wrong:** On the owner's iPhone, unlocking never showed Face ID, then said *that wasn't this device's Face ID lock: try again* time after time, with an empty button. A password manager's Safari extension can answer in the phone's place, which fits what was seen but isn't proven.

**What changed:** Where an extension stands in the way, the page asks the browser itself, so the pop-up is the phone's own. A passkey that isn't this device's ends the question with why, in place of asking the same again. The button says *Use Face ID* and keeps its words. Each passkey is named after its device. Proven with a browser's stand-in Face ID and a stand-in extension (`settings-people.mjs`, `lock_test.go`), not with Safari's.

**Again, Dec 29:** the page opened by itself with no Face ID, and the button was empty while it waited. The computer opens only for the device's own passkey, saying it checked who it was; a password app that keeps the passkey can say so without asking. That fits what was seen but isn't proven. A new passkey now names its maker: one from a password app is refused by name (*Proton Pass took it. Pick Passwords in the pop-up.*), and on an iPhone or iPad only Apple's own is taken. A lock made before says *Turn off and on again* in Settings. The button keeps its words while it waits.

**On the iPhone:** Settings › Devices, turn *Lock with Face ID* off and on again. If it won't turn off, remove the iPhone in Settings › Devices on the computer and pair it again. Expect the phone's own Face ID pop-up. Close the page, open it: *Homelab is locked*, then Face ID.

**Receipt:** `ISSUE-0175: Face ID's own pop-up shows: yes/no; it opens after: yes/no; the button has its words: yes/no`

## ISSUE-0176: Small things that made people stop, screen by screen

**What was wrong:** Looked at screen by screen on a Mac, an iPad and an iPhone, small things made people stop. Finances' pages said their own name twice, once at the top and again on the first card. Analytics' charts were marked at odd numbers. A to-do in Library showed a size without saying what it was for. A new app's page had a grey *Install* above the box it was waiting for. *Move apps in* had its button in the top corner. *Keep awake* in Setup said it was off, with nothing to press. *Search through the VPN* was a list of two.

**What changed:** The first card says what it holds (*7 transactions*, *Oct 1 to today*, *2 goals*). Charts are marked at round numbers. Library says *Frees 380 GB*. What an app needs filled in comes before *Install*. *Move apps in* has its buttons at the foot, as other pop-ups do. *Keep awake* has *Turn on*, on the phone too. *Search through the VPN* is a switch.

**On the Mac:** Open *Finances › Transactions*: the first list is headed by how many there are. Open *Settings* and search for *VPN*: *Search through the VPN* is a switch. Open an app to add that needs a key, such as SeerrNG: the key's box is above *Install*.

**Receipt:** `ISSUE-0176: the count heads Transactions: yes/no; the VPN setting is a switch: yes/no; the key's box is above Install: yes/no`

## ISSUE-0177: One app, several programs in Activity Monitor

**What was wrong:** the background helper started the phone pages, keep awake, the DNS relay and the menu bar item as programs of their own, all day. Activity Monitor listed several Homelab Wizard icons for one app, and a *caffeinate* beside them.

**What changed:** on a Mac all of them run inside the helper. Each part still writes its own log, and one that fails is started again without the others noticing. An item that ever took the helper down with it is left out at the helper's next start, so backups never depend on an icon. Quitting ends everything at once.

**On the Mac:** update, wait two minutes, close the window, and search *homelab* in Activity Monitor: one row, Homelab Wizard or homelab, with the app's logo. The icon is in the menu bar, and the page on your phone opens. Then *Quit Homelab Wizard…* in the icon's menu: no row is left. Opening the app brings everything back.

**Receipt:** `ISSUE-0177: rows with the window closed: N; the menu bar icon and the phone page: yes/no; rows after Quit: N`

## ISSUE-0178: Checking the books opened a hidden browser

**What was wrong:** checking the books opened a hidden browser, Camoufox, once for each of four lookups at a time: Calibre reads Amazon and Google Images through one. Activity Monitor filled with programs nobody had installed, about 3 GB of them on Dec 24.

**What changed:** Library asks Google Books and Open Library, which need no browser, and Hardcover for a book's series and a cover the others don't have, with the free key book requests already use (`HARDCOVER_API_KEY`). It takes a book only when title and author are its own, never a set or the nearest one, asks at most once a second, and stops asking when the key is refused. Without a key, series stay as they are.

**On the Mac:** open Activity Monitor and search *camoufox*. In Library › Books press **Review**. Nothing may appear while it runs, and books in a series get theirs in the list to review.

**Receipt:** `ISSUE-0178: Camoufox seen during a books review: yes/no; series filled in: N, wrong ones: …`

## ISSUE-0179: The calendar's first week sat under the wrong weekdays

**What was wrong:** In Finances' calendar, a month that doesn't start on a Sunday had its first days in the wrong columns: October 1, 2026, a Thursday, sat under Monday, and that week was stretched tall. From the 4th on the days were right, and so were the amounts and the dates themselves. It came in with v0.71, when the empty pages took a style name the calendar's blank days already had.

**What changed:** The calendar's blank days have a name of their own, and a check reads every day of two months against its weekday.

**On the Mac:** Open *Finances › Bills & paychecks › Calendar*. The 1st sits under its own weekday, and every week is the same height. The same on the iPad and iPhone.

**Receipt:** `ISSUE-0179: the 1st is under the right weekday: yes/no`

## ISSUE-0180: An update ran again and again when two copies of the app were on one Mac, and blocked installing apps

**What was wrong:** Two copies of Homelab Wizard on one Mac (an old one in Downloads, a new one in Applications, on a relative's Mac, Dec 25) each put their own files into the homelab's folder, whichever was older, so the update ran again and again. While it did, no app could be installed, and an install made the update fail with "another install or setup step is running".

**What changed:** The app's files carry the day they were made, and from this version on an older copy never puts its own over newer ones. A copy from before this version still would, so an old one is best deleted. An update still being finished runs by itself once each time the app is opened. It waits for an install rather than failing, and an install waits for it. Its line names the apps it is starting, its bar never goes back, and a stopped one can be closed.

**On the Mac:** Delete any other copy of Homelab Wizard (look in Downloads), update the one in Applications, and open it twice.

**Receipt:** `ISSUE-0180: no update starts by itself after the first time: yes/no; an app installs while an update finishes: yes/no`

## ISSUE-0181: Login Items showed a black "homelab" on a new Mac

**What was wrong:** On a new Mac, Login Items listed "homelab, from an unidentified developer" with a black icon until the app was opened a second time.

**What changed:** Setup turns on Homelab Wizard's own login item, with its name and icon, before anything else would.

**On the Mac:** System Settings › General › Login Items & Extensions, after setup or after opening the updated app once.

**Receipt:** `ISSUE-0181: the background item is called Homelab Wizard, with its icon: yes/no`

## ISSUE-0182: The Dashboard left empty space beside its cards at some widths

**What was wrong:** At some window widths the Dashboard left empty space beside a card, a big figure ran into the pill beside it, and *Worth a look* had a dot by itself on a line.

**What changed:** The cards are placed so that none leaves a hole, trying other places and wider cards before settling. A figure and its pill never touch: the pill goes under when there isn't room. The dot stays with its words.

**On the Mac:** Finances › Dashboard; make the window narrower and wider.

**Receipt:** `ISSUE-0182: no empty space beside a card, at any width: yes/no; no figure touches what is next to it: yes/no`

## ISSUE-0183: Songs listed as file names, and three smaller things

**What was wrong:** An album listed its songs by file name, Accounts didn't say whose accounts were shown, a long folder path broke in the middle of a word on the iPhone, and Analytics showed a search box before there was anything to search.

**What changed:** Songs show their number and name, Accounts names the person picked, a path breaks after a slash, and the search box comes with the list.

**On the Mac:** Library › Music, open an album.

**Receipt:** `ISSUE-0183: an album lists its songs by name: yes/no`

## ISSUE-0184: An app waiting for a key said it twice, and Other apps was one long list

**What was wrong:** an app waiting only for a key said so twice: an orange *slskd · After Gluetun* above the very box that asks for Gluetun's key, and on a real homelab it read *waits for gluetun*. Settings › *Other apps* was one wall of eighteen rows under a red *OA*. On an iPhone, the names of the apps a person may use were cut off (*Audiobooksh…*).

**What changed:** the plan names a wait only when nothing on the page settles it, by the app's name. *Other apps* is grouped (Finances, Downloads, Usenet) under a plain icon. A long app name goes on to a second line. A card on Home that can't be read keeps its name beside its mark.

**Check it:** in the Store, open slskd: only the boxes to fill in and *3 left*, no orange line. Settings › Apps › *Other apps*: headings, and a grey icon.

## ISSUE-0185: On an iPhone, Goals, Calendar, the Watchlist and Music's steps wrapped or left gaps

On an iPhone, a goal's name and amount wrapped onto two lines beside its mark, Coming up and the calendar's day card had wide gaps between their parts, an empty Watchlist kept a second line far below its name, and Music's step bar put *Only on the Mac* on a line of its own.

A goal's name and mark now share one line with its amount whole under them, each card keeps one gap between its parts, the Watchlist says *Prices of what you don't own* under its name, and Music's step bar is two short lines.

On an iPhone Duo opened up, *Budgets to watch* was a tall empty card beside *Coming up*, the last card of *Spending* sat alone in half the width, *Tonight*'s covers took a third of the screen each, and a list's filter and search each had a line. Now the lists take the full width, the last card fills its row, covers sit beside their words, and the filter shares a line with the search. On an iPad, the four things to compare your investments with are four across, not three and one. In Settings, an empty box says *Not set*.

**To check, on an iPhone:** open Finances › Goals, Investments and Recurring › Calendar, then Library › Music. Nothing wraps oddly or floats on its own.

## ISSUE-0186: On an iPhone, the ad-blocking warning gave commands to type

On a phone, Home's ad-blocking warning ended with commands to type and no way to act on it. It now says what helps from there (*Keep your devices' DNS on Automatic for now.*) and where the fix is: *Fix it on the Mac, on AdGuard Home's page.* Subscriptions' list of where the savings come from has two columns on a phone, half as tall.

On a phone turned on its side, Settings › Alerts squeezed the first of the quiet hours down to its arrow: both are whole, on one line. *Tonight*'s covers are small beside their words there too.

**To check, on an iPhone:** open Home › Subscriptions: the list under *Saved* has two columns. Turn it on its side in Settings › Alerts: both quiet hours can be read.

## ISSUE-0187: An update to a folder the app made never went in, and came up again without end

A homelab folder the desktop app made has no release tag, and `homelab upgrade --apply` stopped at *no release … yet* with exit 0. So the files inside each new app never went in, the app said *Updated to*, and the same update was there again. It was called 0.68.0 (the `VERSION` file's lowest number, not the app's), and *Later* and *Hide* left the line up while *Updated to* was kept. The files now go in, the line names the app's own version, *Later* puts it away, *What's new* folds with *Less* and lists five changes in plain words, and an update whose files didn't go in says so once.

**To check, on a Mac whose homelab folder the app made:** update the app and open it. The update line shows once, then *Updated to* with the app's version, and doesn't come back. `homelab upgrade` in that folder says *up to date with the app's own copy*.

## ISSUE-0188: Library was a blank page while the Mac waited for Allow on a drive

macOS asks again whether Homelab Wizard may use an external drive after an update, and holds every read of it until someone answers. Updated from a phone, Library waited with it and was a blank page. Library now asks the drive first, gives it three seconds, and says *Click Allow on your Mac*; it opens by itself after that. The page also says *Reading…* from the first moment. [A lasting signature](Releasing.md#a-lasting-signature-for-free) stops macOS asking at each update.

**To check, on the Mac and a phone:** after an update, leave the Mac's question open and open Library on the phone: it says to click *Allow*, and fills in once you do.

## ISSUE-0189: A Mac without the media drive could not use its own disk, and Duplicati would not install

A `.env` that names a media drive the Mac never had (`/Volumes/Media`) hid *Where should your libraries live?*, which offers the Mac's own disk: Library only said to plug the drive in. Duplicati wasn't installed for want of that drive, and *Fix it* said only *Didn't work*, with *Logs* of an app that has none, while its page read *Outside the homelab*. Library now asks where the libraries live when the drive was never seen, with *This Mac* to pick; downloads and photos on that drive follow. A drive that was here even once still reads *Drive not plugged in*, and the photos on it stay set to it. *Fix it* says the drive isn't here and offers *Choose folder…*, and an app with no container reads *Not installed*, with *Install*.

**To check, on a Mac with no media drive:** Library opens on *Where should your libraries live?*. Press *Use This Mac*, then *Restart them*: Duplicati is installed and runs.

## ISSUE-0190: An update from a phone left the Mac asking about its drive, with nobody told

Pressed from a phone, an update went in on the Mac, and macOS then asked there about the external drive with nobody to answer. The phone's Settings › This Mac now says so under *Update* (*Then click Allow on your Mac*, and which drive), only when macOS will ask: a build with no lasting signature, and media on an external drive. [A lasting signature](Releasing.md#a-lasting-signature-for-free) ends the question, and the line with it.

**To check, on an iPhone with an update waiting:** Settings › This Mac: the line shows under *Update* and names your drive.

## ISSUE-0191: On a phone an update was hard to find, and gave no sign of how far it was

On the web page an update was only to be found in Settings › This Mac, and once pressed it said *Updating…* and nothing more while the app on the computer closed and opened again. The same quiet card as in the app's window is now at the top of the web page, on a device that may make changes: *Update now*, *What's new* and *Later* (which holds until a newer one). It follows the update as it goes: the apps, the download, *Homelab Wizard opens again by itself*, then *Updated to* the version, on the new page. An update begun on the Mac is followed too. In both places the card names the version it is going to, and its last part says the app opens again, so it doesn't look like a crash.

**To check, on an iPhone with an update waiting:** the card is on Home. Press *Update now*: the bar moves, and it ends with *Updated to* the new version and nothing to press.

## ISSUE-0192: On a Mac, the app's new homelab files never went in

From December 19, 2026, the Mac app's CLI sat in the background agent's own bundle, with `Contents/Helpers/homelab` a link to it. It looked for the app's homelab files beside the program the link led to, where there are none, and called the folder up to date. So a homelab folder the app made took no new files on a Mac, and the same update was offered again and again; from v0.73.8 it said *The update stopped*. A git checkout was never affected.

**Fixed (December 26, 2026):** the CLI finds the files in the app around it, and says so when there are none, never "up to date". Before a Mac build is released, the app on the DMG now has to offer its files to a folder an older app made.

**On the Mac:** a homelab folder the app made, with *Update ready* under the sidebar: press it, then *Update now*. It ends with *Updated to*, and isn't offered again. In Terminal, `~/Homelab/homelab upgrade` then says *up to date*.

**Receipt:** ISSUE-0192: the update went in: yes/no; offered again after opening the app anew: yes/no

## ISSUE-0193: Backups into a cloud drive's folder failed on old files kept online only

Back up now sat at *Checking 1 of 3*, and the off-site jobs failed night after night with *Couldn't read a backup file*. On the owner's Mac (December 26, 2026), the cloud drive's app kept 531 of AppData's backup files, 165 of Databases' and 4,021 of Photos' online only. From inside Docker those can't be opened. Duplicati put each new backup in, then opened a few old files to check them, and called the whole run failed. Tried here with the same Duplicati (2.4.1.1) and files that can't be opened: the same failure.

**Fixed (December 26, 2026):** in a cloud drive's folder Duplicati only adds and deletes files, and opens none: it takes no samples, and an old version's files are deleted once all in them has expired, not read and packed again. The same trial then finished with nothing read back, after failed runs and one cut off halfway too, and restored whole. It is set for every job, at the next *Back up now* or that night. The space old versions take is freed a little later than before. *Back up now* first asks whether the folder answers, starts Duplicati again if not, and says so within two minutes. The weekly check leaves such a job to the restore test, which fetches the files first.

**Not known:** in Databases and Photos the Mac itself couldn't open one of the files either, so the drive's app wasn't handing them over at that moment. Backups no longer depend on it; restoring does.

**On the Mac:** press the number beside Home, then **Back up now**. Each backup ends, and the row goes. With Proton Drive open and signed in, `./homelab restore-test --auto` then restores a few files.

**Receipt:** ISSUE-0193: Back up now finished all: yes/no; the next morning none failed: yes/no; Proton Drive shows no error: yes/no; the restore test passed: yes/no

## ISSUE-0194: Checking Downloads sat full at 15 of 15

**What was wrong:** *Checking Downloads* said *15 of 15*, full, and stayed there. That was the lyrics of the last album it filed, not the job: nothing took its place while the next download was looked up and filed, which could take up to an hour for one album. *Stop* ended the job above, and cut off the tool doing the work under it, which could leave the songs an album was to replace in the Trash.

**What changed:** the bar counts downloads (*2 of 15*), says which one is in hand, and is full only once all are done. One album has ten minutes and half a minute a song, not an hour. *Stop* reaches the tool too: what it had set aside goes back first. On a phone the line keeps turning, and its ⓘ names the download in hand.

**On the Mac or the phone:** put two or more albums in Downloads, then Library › **Tidy up now**. Expected: the count is of downloads and never sits full.

**Receipt:** `ISSUE-0194: counts downloads: yes/no; names the one in hand: yes/no; ended by itself: yes/no`

## ISSUE-0195: Login Items kept a black "homelab" while Homelab Wizard was off there

**What was wrong:** With Homelab Wizard switched off in the Mac's Login Items, its background helper kept running as a black "homelab" beside it. Nothing in the app said so, and it tried to move over only once per version.

**What changed:** Settings › General shows *Login Items: Homelab Wizard is off*, with *Turn on…*. It opens the Mac's list, and the app moves over by itself as you come back. While macOS refuses, the helper keeps running as before. Home says it too, with the same *Turn on…*, since only Settings did (Dec 27).

**On the Mac:** the number beside Home, or Settings › General › Login Items: *Turn on…*, switch Homelab Wizard on, come back. The row goes; in System Settings the black "homelab" is gone and Homelab Wizard says *Running in background*.

**Receipt:** `ISSUE-0195: the black homelab is gone: yes/no; Homelab Wizard runs in the background: yes/no`

## ISSUE-0196: An app installed from the web page had no secure address

**What was wrong:** An app installed from the web page (a phone, an iPad, another computer) was never given its secure address, so opening it said *Secure Connection Failed*. Only installs on the computer itself made one, and nothing looked for an app without it.

**What changed:** Every install makes the address, from any device. Every 15 minutes the watchdog opens each running app's address through the proxy up to its certificate, and makes, or saves again, one that isn't served. One it can't mend is a row under *Needs you* with *Fix*. A proxy host switched off by hand stays off. By hand: `./homelab domain repair --apply`. In Home mode the tailnet's addresses are looked after the same way.

Tried with a real Nginx Proxy Manager and all 73 Store apps with a page.

**On the Mac:** Fifteen minutes after the update, open an app you installed from the browser. Then run `./homelab domain repair`: it says every app opens at its secure address.

**Receipt:** `ISSUE-0196: the app that failed opens: yes/no; domain repair says: …`

## ISSUE-0199: What's new's own page, not yet seen after a real update

**What was wrong:** An update's notes opened as a plain list under its line, the first five only, and were gone once the line was closed.

**What changed:** *What's new* opens a page: the version, then *New*, *Improved* and *Fixed*, a title and a sentence each. Settings › This Mac › Updates › *What's new* opens the last update's again. The update that brings this page was found by the version before it, so its own notes are still one plain list; the one after it is grouped.

**On the Mac:** from the second update on, press **What's new** on the line, then **Update now**. After it opens again, Settings › This Mac › *What's new* › **Show**. The same on the phone.

**Receipt:** `ISSUE-0199: grouped notes before the update: yes/no; Show in Settings after it: yes/no; on the phone: yes/no`

## ISSUE-0197: Analytics' arrow slid down between its rows

**What was wrong:** With Analytics opened in the sidebar, its arrow slid down between *Processor* and *Memory*.

**What changed:** The arrow stays on Analytics' own row, folded or opened.

**On the Mac:** Home › press the arrow beside *Analytics*: it stays beside *Analytics*.

**Receipt:** `ISSUE-0197: the arrow stays beside Analytics: yes/no`

## ISSUE-0198: Home's cards show a mark, and pressing it fixes what's wrong, not yet seen on the Mac

**What was wrong:** nothing: the owner asked for it (Dec 26). A thin tick or coloured words said how a card on Home stands, and putting it right was somewhere else.

**Now:** a green shield when all is well, an amber triangle for what needs attention, a red octagon for what is critical, and no words beside it. Pressing it opens a small panel: what is wrong, a button that fixes it (*Start*, *Back up now*, *Keep awake*), and the way to the page.

**Check:** open Home on the Mac and on the iPhone, and press each of the three marks. If an app is stopped, *Start* in the panel starts it, and the mark turns green.

**Receipt:** `ISSUE-0198: the marks look right: yes/no; pressing one says what's wrong: yes/no; its button fixed it: yes/no`

## ISSUE-0145: Dispatcharr: live TV in Jellyfin

**What changed:** Dispatcharr is in the Store, for a home with a TV service or a tuner: its channels and guide in one list, played in Jellyfin. The homelab brings no channels.

**On the Mac:** only with a channel list of your own. Install Dispatcharr, make its first account straight away, add the list, then add it to Jellyfin (its note has both addresses).

**Receipt:** `ISSUE-0145: a channel plays in Jellyfin: yes/no; the guide shows: yes/no; or: no TV service`

## ISSUE-0136: A photo and a paper added from an iPhone or iPad's Safari, not yet tried on real ones

Safari's own picker, a photo's HEIC and a long video over the tailnet were only tested in Chromium, with a stand-in for Immich.

**Verify on the iPhone:** Home, **⋯**, **Add files…**, pick a photo and a PDF, then **Add 2 files**. Each says *Added*. The photo is in Immich with the day it was taken, and the PDF in Paperless-ngx within a minute or two. The same photo again says *Already there*. On the iPad, drag a photo from Photos beside Safari onto the page: the same box opens.

---

## ISSUE-0137: A backup started on the web page, followed to its end, not yet seen on a real iPad

- **What happened (Dec 24, an iPad in Safari):** *Back up now* showed a bar that only slid, then *The backup failed* and *The homelab can't be reached from here*, though most of the apps had been copied.
- **Why:** the page's request got no answer until the backup ended. A browser gives a silent request up after about a minute, and a proxy in front does too; the backup was a child of that request, so it was stopped with it, whichever app it had come to. What it had copied by then is whole: a copy takes its place only once it's done.
- **Fixed:** a job that takes a while answers a line at a time and is never silent for more than 15 seconds; a change runs to its end on the computer whoever is listening; and a page that loses the line, or that Safari loads anew, picks it up again (`internal/companion/job.go`, `web/dist/companion.js`). The bar says which app and how many, as on the Mac.
- **Proven so far:** against a stand-in companion and a stand-in Docker only.
- **To check on the real Mac and iPad:** start *Back up now* on the iPad, lock the iPad for two minutes while it runs, and open it again. The bar goes on from where it is, and ends with *Backup done*.

## ISSUE-0132: The web page on an iPhone: a tab goes to its first page, Settings as a list, and Home's cards on an iPad, not yet seen on real ones

Tested in Chromium at an iPhone's and an iPad's sizes, not in Safari on either.

**Verify on the iPhone and iPad (READY FOR MAC VERIFICATION, from v0.71.2):** on the iPhone, Home › Overview's menu › *Media*, then tap **Home** at the bottom: Home's first page shows, from its top. Tap **Settings**: a list of pages, each with its color; open one, and *‹ Settings* goes back. On the iPad, Home's three cards sit side by side with the sidebar open; scrolled down, an app's page has a slim bar with ‹ and the app's name, nothing gray above it. On an app's Log, **Copy** turns into a tick, and its last 250 lines paste into Notes.

---

## ISSUE-0135: The web page updating Homelab Wizard, and an alert's buttons opening it, not yet tried on a real Mac, iPhone and iPad

The app on the Mac puts the update in place when the web page asks; the two only met in tests. ntfy's buttons open an address in Safari, which was tested as an address in Chromium.

**Verify on the Mac:** on the iPhone, Settings › This Mac: with a newer version out, *is ready* and **Update**; it says *Updating…*, the app on the Mac restarts, and the new version shows. Settings › Storage › **Measure now**: the bar redraws. Stop an app that alerts you; in the alert, **Show Logs** opens its log in Safari, and **Restart** its page with *Restart* at the bottom, waiting for a tap. On the iPad, scroll a page until Safari's toolbar shrinks: no white band shows under the address.

---

## ISSUE-0134: Problems on an app's page, and the look through every log, not yet tried against the real Mac's apps

What the homelab knows of an app's errors comes from a list (`internal/logwatch/known.go`), each entry tested with a line from a real log. Which errors the Mac's own apps repeat, and whether one that does no harm reads as a problem, shows only there. An error that turns out to matter becomes one more entry, with its line as the test.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.71.5):** Home › an app › **Problems**: rows in plain words, or *No problems today*; **Show log** opens the log. The copy button beside it, pasted into Notes, has no password, no email address, and *example.com* in place of your domain. In Terminal, `./homelab watchdog --now`, then `./homelab problems`: *Problems that keep coming back* with today's time, and *none* or a list.

---

## ISSUE-0133: The domain's certificate renewed with a new Cloudflare token, not yet tried against the real Cloudflare and Let's Encrypt

Nginx Proxy Manager renews with its own copy of the token it was given when the certificate was made. Tested with a stand-in proxy and Cloudflare: a refused token and a refused certificate keep the one in use.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.71.3):** Settings › Cloudflare API token, **Test**: it passes. With under 29 days left, Settings › Setup has *Addresses and certificate* again, with how many days: press **Set up the domain**, and it says *certificate renewed*; Nginx Proxy Manager's SSL Certificates lists one for the domain, 90 days out, and its log has no more *Command failed: certbot renew*. `./homelab domain status` has no line about the certificate.

---

## ISSUE-0131: Send a report from an iPad, and a click on Home's number, not yet tried against the real Mac's apps

The report takes a minute or more on a Mac with many apps, and Safari's share sheet is Apple's: both are only tested in Chromium with a made-up homelab. So is the number that a click puts right.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.71.0):** on the iPad's page, Home › Send a report counts up, then says *Share the report*; a tap opens the share sheet with *homelab-report.txt*. In Terminal, `time ./homelab report --stdout | tail -3` ends in under 4 minutes, and `./homelab report --stdout | grep -c "cut short"` says how many checks were too slow (0 is best). With an app stopped, a click on Home's number starts it and the number goes.

---

## ISSUE-0120: The web page's own lock (Face ID), and its sidebar, calculator and shortcuts, not yet tried on a real iPad

With *Lock with Face ID or Touch ID* on (Settings › Devices, on the web page), the homelab answers that device nothing until the passkey its browser keeps signs for it (`internal/companion/lock.go`), and asks again before a change. Proven: only that passkey, at that address, with the person verified, for a challenge just asked, opens it, and a copied token gets nothing (`lock_test.go`); the page against a real `homelab serve` with a browser's stand-in Face ID. Not proven: Safari's own Face ID and Touch ID, and Android's.

On the owner's iPad (Dec 24) the pop-up offered Proton Pass, which failed with an error of its own, and the switch went back off without a word. It says *Not saved. Pick Passwords in the pop-up.* now; that part is MERGED, until a release has it.

**Verify on the iPad (READY FOR MAC VERIFICATION, from v0.70.2):** open the homelab at its `https://` address, Settings › Devices, and turn on *Lock with Face ID or Touch ID*: it asks twice, once to make the passkey and once to try it. Close the page and open it again: *Homelab is locked*, then your Home. Leave it for over a minute and come back: it asks again. Restart an app more than five minutes later: it asks first. Then, at the foot of the sidebar, press the button at the right, drag a row, and press **Done**: the order stays after the page is opened again.

## ISSUE-0119: Alerts from the web page itself, on an iPad, an iPhone and a browser, not yet received on a real one

The homelab sends each alert to the browsers that asked for it (`internal/webpush`, `internal/cli/push.go`), beside ntfy. Proven: the encryption gives the standard's own example byte for byte (RFC 8291), who is told what, what is sent late, and the page's part against a stand-in for the browser's. Not proven: that Apple's, Google's and Mozilla's servers take it, and that a locked iPad shows it.

**Verify on the iPad (READY FOR MAC VERIFICATION, from v0.70.2):** open the homelab at its `https://` address in Safari, Share › *Add to Home Screen*, and open it from there. Settings › Alerts › *Notifications* on: the iPad asks once, then *Alerts are on* comes. Lock it, and on the Mac run `./homelab notify test`: the test alert shows on the locked screen, and a tap opens the homelab.

## ISSUE-0116: Putting back AdGuard Home's settings, which never worked, not yet tried on the real Mac

Found Dec 22 by making each command that stops something fail midway. `homelab adguard restore --apply` ran `docker run … stop <container>` in place of `docker stop <container>`, so it always failed before changing anything; its test looked for *stop* anywhere in the call. It now goes through `WhileStopped` (`internal/docker/exec.go`), which starts AdGuard Home again whatever happens (`internal/cli/domaincmd/dnsguard.go`, `TestAdguardRestoreThatFailsStartsItAgain`).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.69.4):** `./homelab adguard restore`. If it lists a change, run `./homelab adguard restore --apply`: the house loses names for a few seconds, then *AdGuard Home has its settings from … again*. `./homelab adguard check` then answers.

## ISSUE-0118: Library, Update Apps, installs and Connect apps on the iPhone and iPad, not yet seen on a real one

The iPhone and iPad app had none of Library (the owner, Dec 23: bring it up to date with the Mac's). It now has a tab (a sidebar row on the iPad) with the libraries, what came lately, the drive's bar, a search across every library, each library's list, and a page for each item with its files and missing episodes (`apple-client/Shared/Views/LibraryView.swift`). It reads five of Library's own calls, to look at only (`phoneLibrary` in `internal/cli/servecmd/serve_phone.go`, `TestLibraryOnAPhoneOnlyLooks`), over https and never on a household member's phone.

**Verify on the iPhone and iPad (READY FOR MAC VERIFICATION, from v0.70.3):** put the new app on the phone (`./apple-client/scripts/update-phone.sh`), open **Library**: every library the Mac has, with its size. Open Movies, scroll past the first 60, sort by Largest, pick a genre. Open a film: its cover and **Open Jellyfin**. Turn Tailscale off: Library says why it can't be read. In Settings › Setup, **Update Apps** lists only the apps with an update; press **Update** on one: it says *Updated*, and the others wait. In Subscriptions, tick a program under **Free software**: the total goes up, on the Mac too. Backups › More › **Excluded folders** lists what the Mac's does. In a category, tap an app under **Add to** and press **Install**: it says each step, then *is ready* with **Open**; lock the phone halfway and it still finishes. Setup › **Connect Apps**: each link gets a tick or a reason. Finances › Budgets ends with **Everything Else**. Before pairing (or after Unpair), **Look Around a Sample First** opens a sample; Stop on an app says it's a sample, and **Pair Yours** returns.

## ISSUE-0122: A new Pocket ID's first account, and its way in with no passkey, not yet seen on the Mac

The owner (Dec 23), minutes after installing Pocket ID: "I'm stuck in this loop with Pocket ID. I'm trying to create a passkey for the first time". Its sign-in page takes passkeys alone, so with no account yet it has nobody to let in, and nothing pointed to `/setup`, where the first one is made. Status now asks Pocket ID, with the homelab's own key, whether anyone has an account; until someone does, every **Open** goes to `/setup`. **No passkey?** on its page (the computer only) and `homelab sso signin` give that page, or a link that signs its admin in once, for 15 minutes.

Pocket ID's red line, *your SQLite database is stored on a network-attached drive*, is how it takes the folder OrbStack shares with it. Its database had no copy of its own in the nightly backup, only its folder's; now it has one, checked.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.70.5):** `homelab sso signin` prints a link with `/lc/` in it; opened in a private window, it shows your Pocket ID account without a passkey. The morning after, `ls ~/Homelab/recovery-staging/databases/pocket-id` lists a `.sqlite.gz` file of that night.

---

## ISSUE-0128: The Ask box, with a real key from Claude, OpenAI or Google, not yet tried on the Mac

A question typed in the small box beside the calculator is read by the company whose key was pasted, and the page adds up the answer. Its requests were written from each company's own published types and tested against stand-ins that answer the same way; no real key has been used.

**Verify on the Mac:** copy a key, click the small star beside *Settings*, then **Paste key**. It should say who answers at the bottom right within a few seconds. Ask *How much did I spend this month?*: the figure should be the one Finances › Reports shows for *This month*.

---

## ISSUE-0130: Files dropped on the window and added to Paperless-ngx, Immich and Library, not yet tried on the Mac

**Status:** READY FOR MAC VERIFICATION. Tested with a stand-in for Immich and a temporary folder for Paperless-ngx. Not yet: a drop from the Finder on a page other than Library, the real Immich taking a photo, and Paperless-ngx noticing the copy through the container.

**To check:** on Home, drop a PDF and a photo on the window together. Paste an Immich key when asked (**Get a key** opens where one is made), then press **Add 2 files**.

**Shows:** each file with the app it goes to, then *Added*. The document is in Paperless-ngx within a minute or two and the photo in Immich, and both files are still where they were on the Mac. The same photo dropped again says *Already there*.

## ISSUE-0129: ReadMeABook, one request for an audiobook from its page to Audiobookshelf, not yet tried on the Mac

**Status:** READY FOR MAC VERIFICATION. ReadMeABook 1.4, qBittorrent and a PostgreSQL ran for real in the build's container, with a stand-in for Prowlarr and Audiobookshelf: one request was found, downloaded, copied into its own folder in downloads, and its download cleared away once the book was listed. Not yet: a real site, a real book, and Library filing it on the Mac.

**To check:** install ReadMeABook from the Store, press **Connect apps**, open it, search for a book and press **Request**.

**Shows:** Connect apps lists five links for ReadMeABook, each ticked. The book is in Audiobookshelf within about ten minutes of its download ending, and in ReadMeABook it says *Available*.

## ISSUE-0126: A person's own Homelab on their phone, from the code to Finances locked with Face ID, not yet tried on a real iPhone

Someone added in Settings › People gets a page of their own: their apps, the Library to browse, and Finances locked from the first day. It is tested in Chromium with a made-up household. Face ID, Tailscale on the other phone and the page on the Home Screen are Apple's, and only a real iPhone shows them.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.70.10):** Settings › People › Add, pick two apps, and scan the code with the other iPhone, which is signed in to your Tailscale. It opens on *Good morning* (or afternoon) with their name and those two apps, with the tabs Home, Library and Finances alone. Finances asks for Face ID and shows 16 words before anything else. In Terminal, `./homelab phone list` names the phone as theirs.

---

## ISSUE-0125: Home's cards as links and Backups' one list of what was skipped, not yet seen with the real Mac's apps

A stopped app made Home's first card twice as tall as the others, and Backups listed what was skipped in a card of its own and again under *Each app*. Each card is one line now and opens its page (`web/src/status/Tiles.tsx`), and *Each app* leads with what was skipped (`web/src/backups/Backups.tsx`). Tests use made-up apps, and a database's app is found by its stack in the catalog.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.70.8):** on Home, click an empty part of each of the three cards: All apps, Backups, and Settings › Storage open. On Backups, every row under *Each app* has a › but one whose app was removed, and *Immich database* opens Immich.

---

## ISSUE-0124: OrbStack stopped or stuck: the alert and the night's jobs, not yet tried on the real Mac

With OrbStack stopped, no alert was sent at all: ntfy runs in it. With OrbStack open but not answering, the watchdog waited for it for good, and the background agent waited for the watchdog, so no check, backup or update ran again until a restart. Now the engine has a minute to answer, a watchdog run has an hour, and the alert shows on the Mac's screen and goes to the web page's devices.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.70.6):** quit OrbStack from its menu, then run `homelab watchdog` twice. The second run shows *Homelab: something is down* on the Mac's screen, and on an iPad or phone with the web page's notifications on. Open OrbStack, wait a minute, and run it once more: *Homelab: recovered*.

---

## ISSUE-0123: An export without passwords, tokens and keys, not yet read over with the real apps' tables

`homelab export` wrote every table of every app's database as CSV: people's password hashes, sign-in tokens and the keys apps hold for each other, in a folder made to be taken elsewhere. They are left out now, by the names of tables, columns and settings (`internal/export/secrets.go`), and Paperless's own export loses its passwords. An export made before still has them.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.70.4):** `ls -d ~/Homelab/export-*` lists earlier exports, if any: move those to the Trash. Then `homelab export --apply`, and `grep -rlE '\$2[aby]\$|pbkdf2|argon2' ~/Homelab/export-*/tables` prints nothing.

---

## ISSUE-0121: Watching a container that isn't the homelab's, not yet tried on the real ones

Home names the containers that aren't the homelab's, and the *Alerts* switch has the watchdog check one (`internal/outside/others.go`). Proven against a fake `docker` (`TestWatchAnotherContainer`), not on a Mac's own containers.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.70.1):** on Home press *2 other containers ›*, then turn on *Alerts* for each: the link goes and Your own apps says *2 running*. `./homelab outside` lists both, passing. Stop one in OrbStack: within half an hour Home says *<name> stopped* and an alert comes. Start it again: the warning goes.

## ISSUE-0117: A double-click along the top of the window, and the web page's sidebar on an iPad, not yet tried on the real ones

The Mac's title bar is hidden behind the sidebar (`app/main.go`), so a double-click there did nothing (the owner, Dec 23). The page now answers it over the sidebar's top and the page's (`web/src/parts/titlebar.ts`), and the app does what macOS's own setting says (`app/titlebar.go`, `TestTitleDoubleClick`). Tests can't move a real window.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.69.8):** double-click beside the red, yellow and green buttons: the window fills the screen; again, and it goes back to its size. The same over the page's top. Dragging there still moves the window.

**And on the iPad:** open the homelab's page and scroll the sidebar: Home, Library and Finances stay at its top and Settings at its foot. Pinch in on an app's logo: it stays sharp. Pull the page down from its top: it stays where it is, and no scroll bar shows beside the sidebar. With a Magic Keyboard, swipe two fingers right: back one page; left: forward one page, one step a swipe. Tests send the swipe Chromium's way; only an iPad shows whether Safari answers it as well. The browser's tab shows the shield; one that still shows a letter kept it from before: close that tab and open the page again. Open an app you don't have (Security › Pocket ID), with the page zoomed as you keep it: *‹ Security* in full, and its logo.

## ISSUE-0109: Calibre-Web Automated in Calibre-Web's place, not yet run on a real Mac

The app is `crocodilestick/calibre-web-automated` on Calibre-Web's data. Proven against a fake `docker`: both databases are copied and checked before the first start, a library that can't be copied leaves the old app running, and a rollback starts the earlier image. Not proven: the image itself on Apple silicon, that people and shelves carry over, that a dropped book is added from a folder shared by OrbStack, that a new install with no `app.db` starts, and that mail set from `.env` sends.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.69.0):** `./homelab update calibre-web`; sign in as before and find the same shelves; copy one EPUB into `data/appdata/calibre-web-ingest` and find it in the library within a few minutes; `ls recovery-staging/calibre-web-before-automated` lists `app.db` and `metadata.db`; Connect apps says *Send to Kindle* is done, and a book sent arrives.

---

## ISSUE-0108: Settings › Devices, Setup and Backups › Skipped: a line a row, not yet seen on a real Mac

Each device said what it may do twice, in words and in its pop-ups, and pairing was one crowded line that wrapped. Now a device says when it was last seen, its pop-ups say the rest, and *Add a device* has a row each for Name, Can make changes and Finances (`web/src/settings/Phones.tsx`). A Setup step is its name and its button, with why behind the chevron (`web/src/setup/Checklist.tsx`). Backups › Skipped has a line an app.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.69.0):** Settings › Devices: no device says *Can make changes* under its name. Turn on **Can make changes** under *Add a device*, press **Pair a phone** and pair one: it pairs, and its pop-up says *Can make changes*. Settings › Setup: each step is one line, and its chevron opens why.

---

## ISSUE-0107: Jellyfin installing itself from the Welcome, and a new Mac set up from zero, not yet seen on a real Mac

The Welcome's *Movies and TV* is Jellyfin, which runs on the Mac itself, so Start installed nothing and the plan gave a Terminal command. With Homebrew the install now runs `brew install --cask jellyfin` and opens it, after the containers (`Plan.Native` in `internal/install/install.go`); without Homebrew the Welcome ends on *Almost done* with a **Download** button. `TestFromZero` sets up a homelab from an empty home folder with each of the five picks and no question asked; `TestEachReleasesFolderUpgrades` now covers 0.67.0 and checks the apps' data is left as it was. Both use a fake Docker. On GitHub's Mac it found that Photos, Music and Files were skipped, without a word, on a Mac with no drive named *Media*: a new `.env` now names a `Media` folder in the home folder then (`HostIdentity` in `internal/domain/domain.go`); a homelab already set up still waits for its drive.

The Welcome also says why a start stopped, in the page (`#welcomeReason`), not in a toast that goes; and in dark a picked card keeps its outline under the pointer.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.68.8):** [A new Mac, from zero](<Runbooks.md#a-new-mac-from-zero>), which also covers ISSUE-0048.

---

## ISSUE-0106: An app's Store page: the install over its header, and Install for an app that runs

An install under way kept its bar in Install's corner, against the category and *Before you install*; now it's a card of its own under the header (`dressInstall` in `web/src/screens/choose.ts`, one class in place of nine `:has()` chains). Install reads **Open** once the app runs, **Start** when it's stopped. The page's words are short, with commands and settings under *Setting it up* (`web/src/choose/InstallSheet.tsx`).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.68.7):** open Home › All apps › Open WebUI: nothing sits over the name or *Before you install*, and no *example.com* or *TAILSCALE_HOST* shows. Install it: the bar is on its own card. Press Done, then go forward again: the button says *Open* and opens its tailnet address.

---

## ISSUE-0111: The iPhone app's Home cards and hidden amounts, level with the Mac's, not yet seen on the real iPhone

The iPhone and iPad app is part of 1.0 (the owner, Dec 21), after a hold from Nov 29. Its three Status cards now say one line each, as the Mac's do: *All good*, *2 skipped* (Backups names them), and what's used of the drive; no squares, no bar. A card that can't be read says so, with *Copy Details*. A hidden amount reads `$•••` with its own currency's sign, and never a plus, a minus or a colour that says which way it went: some pages still showed one. **Update Apps** and **Look for Problems** are a row per app, as the computer's sheets: *Update ready* then *Updated*, *Restart* then *Fixed*, and the command's own words under Details. Built and tested by CI's Mac only; there is no Swift compiler where it was written.

**Verify on the iPhone (READY FOR MAC VERIFICATION, from v0.69.3):** put the newest app on it (`./apple-client/scripts/update-phone.sh`). Status: each card is a title, a figure and one line. Finances with amounts hidden: every figure is `$•••`, with no + or − before it, on its home, Cash Flow, Reports and Transactions. Settings › Setup › Update Apps: a row per app, and nothing changes until *Update All*.

## ISSUE-0115: Lidarr's albums through TorBox, as real songs, not yet tried on the real Mac

The owner (Dec 22): connect the music and TorBox automation. Connect apps makes Decypharr Lidarr's first download client, qBittorrent second (`internal/wiring/decypharr.go`). Decypharr writes links by default, which Navidrome can't play; a grab sent with *Sequential Order* is downloaded instead (read in Decypharr v2.7's and v2.7.2's source, `pkg/server/qbit/http.go`), so only Lidarr's client has it on. The songs land in `downloads/music`, which Library files. Decypharr writes each song under its final name from the first byte, so the inbox asks it first which albums aren't finished (`internal/cli/mediacmd/media_inbox_decypharr.go`). Proved against fakes of both apps, never with a TorBox account.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.69.7):** with Decypharr and Lidarr running, Home › More… › **Connect apps**: *Decypharr is the first download client for Lidarr*. In Lidarr, search one album you don't have and pick a release: Decypharr's page shows it, real songs (megabytes, not `.strm`) appear in `downloads/music`, and after a few minutes Library files the album into Music. Then grab one episode in Sonarr: it is still a small link.

## ISSUE-0114: Update apps' simple list, and Apply new settings' own sheet, not yet seen on the real Mac

The owner (Dec 22): the updates screen must be clear to someone using it for the first time, and picked the simple list. Only the apps with an update have a row, each with its own *Update* (`web/src/status/UpdateRows.tsx`). The same day *Apply new settings* looked stuck for Calibre-Web Automated: its new image was downloading and Home showed nothing. Home's amber buttons now open a sheet that says how each app goes (`mendFlow` in `web/src/status/commandSheet.ts`). Proved against the mock-up backend only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.69.5):** Home › Update apps: a row only for an app with an update, and one quiet line for the rest. *What's new* opens under its row. *Update* on one: only that app restarts, and its row says *Updated*. With none left, it says *Everything is up to date*. When Home next offers *Apply new settings*, press it: a sheet says *Downloading…* or *Fixing…*, then *New settings applied*, and the amber goes. On an app's page, *Check for an update* opens the same sheet with that app alone.

## ISSUE-0112: Update apps and Fix it while they run and once done, and Fix it's disk row, not yet seen on the real Mac

The owner (Dec 21, v0.68.0): Update apps said *Checking Ghostfolio · 7 of 9* over ten rows and more, each *Downloaded* one still turning; Fix it, run after it, ended with *Freeing space · 2 of 2* and its bar still there under *Fix 4 things*. The count was of groups of apps, not apps, and Fix it never started or ended the sheet's bar as the other jobs do (`web/src/jobs.ts`, `web/src/status/commandSheet.ts`). Fix it also offered to remove unused images for any low disk, and then said *Didn’t work*: a media drive gains nothing from it. Now only the disk the images are on counts (`internal/cli/carecmd/fix.go`, `imagesPath`). Update all also asked for every app's image again, and rebuilt Nginx Proxy Manager, when the list said 3 had an update; the apps whose registry names the image they run are now left alone (`onNewest` in `internal/cli/appscmd/apps_lifecycle.go`). Proved against the mock and a fake `docker` only.

**Verify on the Mac (from v0.68.3):** Home › Update apps, note the apps listed, then Update all (or the one Update): it says *Getting updates*, only those apps have a row, and a *Downloaded* one has a still arrow. An app that couldn’t be checked joins them only if it did have an update. Then Fix it, when Home offers it: no row or bar of the update; once done, no bar, and the title says *Fixed 3 apps* or *Fixed 3 of 4*. With only a media drive low, `./homelab fix` doesn't offer to free space.

## ISSUE-0110: The sidebar customized in place, and on the right, not yet tried in the real Mac app

The owner (Dec 22): customize and move the sidebar everywhere in the app. The sliders at the sidebar's foot (or *Customize sidebar* on a section's right-click menu) turn its rows into rows to drag, each with an eye to hide it; *Left* or *Right* moves the whole sidebar. It is this computer's own choice (localStorage), as the sidebar's width is, never `.env` (`web/src/parts/sideOrder.ts`, `SideEdit.tsx`). Proved in Chromium only: the Mac app draws with WebKit, and its window buttons stay at the top left, over the page when the sidebar is on the right, so the page's top is 52px there.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.68.1):** drag *Backups* to the top of Home and hide *Subscriptions*, then *Done*: both hold. Choose *Right*: the sidebar is on the right, no title or button is under the window's red, yellow and green buttons, and the window still drags by its top. Quit and reopen: all kept. *Reset* and *Left* put it back.

## ISSUE-0105: Update apps comparing each image with its registry not yet seen with the real Mac's apps

The owner (Dec 21): 13 apps read *not known*. Their images are `:latest` with no version label, so their releases can't be placed. Now `homelab update --all --json` also asks each image's registry for the digest its tag has, without pulling, and compares it with the one the app runs (`internal/cli/appscmd/update_images.go`; the plan's new `image` field, `ready` or `current`). An answer is kept an hour while it says the same (`data/digests.json`), as Docker Hub counts questions. The sheet has a row per app with *Update ready*, *Up to date* or *Can't check*. Nginx Proxy Manager and LazyLibrarian now name where their releases are; Tdarr's GitHub page stopped at version 1, so it has no *What's new*. Proved against a fake `docker` only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.68.0):** Home › Update apps: the line under the list says at most a couple of apps couldn’t be checked. Press Update all: each row turns to *Updated ✓*. Open Update apps again: those apps are now among the ones up to date.

## ISSUE-0104: Home's cards, one line each, and back by themselves after the apps couldn't be read, not yet seen on the real Mac

The owner (Dec 21): Home's three cards were busy and uneven, and at times all three were gone until the app restarted. Each now has a figure and one short line, with the rest on hover (`web/src/status/Tiles.tsx`). They went because a failed reading of the apps emptied their box by hand, behind the drawing code, which then kept updating cards no longer on the page (`web/src/screens/status.ts`, `drawTiles`). Now the Apps card says *Can't read* with *Copy details*, the other two stay, and each card is guarded on its own (`web/src/status/CardGuard.tsx`). Proved against the mock only, with a Status that fails and then answers.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.7):** Home shows Apps, Backups and This Mac, each a figure and one line, with no squares or bars. Quit OrbStack and wait for Home to say so: Apps says *Can't read*, Backups and This Mac stay. Press **Start OrbStack**: Apps shows its count again without reopening the app.

## ISSUE-0103: The finished install's Ready card, and the sign-in sheet without Update apps' rows, not yet seen on the real Mac

The owner (Dec 21, two pictures of slskd): once installed, the plan card kept a greyed Install over a full bar, said *Nothing selected yet*, listed *Ready to open* as bullets, explained Gluetun in a paragraph, and had nowhere plain to finish. They picked a Ready card: *slskd is ready*, *With Gluetun · Running*, **Open slskd** and **Done** (several apps: a row each with Open), the plan, Install, bar, rows and settings hidden, Show details folded under it (`web/src/choose/Started.tsx`, `aside.plan.installed`). The same day slskd's sign-in details opened under AdGuard Home's *Updated ✓* and *12 up to date · 8 not known*: the command sheet is shared, and sign-in details, the QR code, an app's Update and the CLI flows now clear what the last command left (`freshSheet`, `web/src/status/commandSheet.ts`). Proved against the mock only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** install an app from its store page: when it's done the card says *<app> is ready*, with **Open <app>** and **Done**, and no Install button, bar or *Nothing selected yet*; Done goes back. Open Update apps, close it, then open any app's sign-in details (the key on its page): only the address and its logins show.

## ISSUE-0102: Update apps touching only the apps with a new image, and Home's cards when a figure can't be read, not yet seen on the real Mac

The owner (Dec 21, a log and a picture): Update all took "forever". It dumped all 15 databases (Navidrome's 42.7 MB among them) and went through every app, when only AdGuard Home had a new image. Now `homelab update` fetches every image first, quietly (`compose pull --quiet`, `build --pull --quiet`), and only an app whose image changed, or that has no container yet, is dumped, copied and started again (`internal/cli/appscmd/apps_lifecycle.go`, `fetchUpdates`). An app whose image can't be read goes ahead as before. Dumps still come before anything is stopped. Kavita and Komga read as "runs 24.04" and "runs 26.04", which is Ubuntu's version label that their images keep; a version label from an Ubuntu or Debian base is now ignored (`internal/releases`). The same day Home's three cards (Apps, Backups, this Mac) were gone with nothing in their place. A figure they read threw before the guarded drawing, which stopped Home quietly. The cause on the Mac isn't known yet: the figures are now read inside the guard, so the cards show *Couldn't show this* with *Copy details* (`web/src/status/Tiles.tsx`). Proved against a fake `docker` and a mock only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** Home › Update apps › Update all: the dialog lists only the apps with a new image, and `./homelab update --all --apply 2>&1 | grep -c "dump "` counts only those apps' databases (0 when none moved). Update apps shows Kavita and Komga without "runs 24.04" or "26.04". Home shows its three cards; if one says *Can't read*, press *Copy details* and paste what it copied.

## ISSUE-0101: Library's Podcasts page not yet seen with the real Mac's podcasts folder and Audiobookshelf

The owner (Dec 21): "and podcasts? we're missing stuff", and picked a page of their own. Podcasts is a Library section beside Games (`internal/library`, `Podcasts`; `web/src/tidy/Podcasts.tsx`), read from Audiobookshelf's folder (`${MEDIA_ROOT}/podcasts`, a folder each podcast) and never written: each podcast's episodes (its audio files, a level deep; links not counted), their size, its latest episode (when the newest file was written) and its cover file when Audiobookshelf keeps one beside the episodes (with its covers kept in its own metadata, the rows show a blank square). Library's half-hourly look through Audiobookshelf's API puts a feed that can't keep up, or *Not answering*, in To do. The Podcasts fold on Audiobooks is gone. Proved against temp folders and a mock look only.

**On the Mac:** Library › Podcasts: the same podcasts as Audiobookshelf lists, with their episodes and the newest first.

**Receipt:** `ISSUE-0101: same podcasts: yes/no`

## ISSUE-0100: TV's missing episodes, one row a show, not yet seen with the real Mac's Sonarr

The owner (Dec 21, a picture): Missing episodes was a row for every season (Keeping Up with the Kardashians over and over, each with a run of numbers). Now it's one row a show (`web/src/tidy/Video.tsx`, `missingByShow`) with its count from the scan's new `missing_by_show` (every show, up to 500; `tools/media/tv_organizer.py`), and which seasons and episodes, as ranges, behind its ⓘ. The ⓘ can only say what the scan's list holds (its first 50 seasons). Proved against a mock scan only.

**On the Mac:** Library › TV, after a scan, if *Missing episodes* is there: each show is one row, and its ⓘ says which episodes.

**Receipt:** `ISSUE-0100: one row a show: yes/no/none missing`

## ISSUE-0099: The battery saver's 20 minutes on battery before it pauses anything not yet tried on the real Mac

The owner (Dec 21): "Sometimes I want to walk to the living room for 15 minutes with my computer unplugged but I don't want everything to shut off." The battery saver now notes when the Mac was first seen on battery (`unplugged` in `data/battery.json`) and pauses the heavy apps only once it has been on battery for `battery.Grace` (20 minutes): the awake job checks each minute, the watchdog every 15. A running Library job carries on through the same 20 minutes (`internal/media/run.go`); a new heavy one still waits for power before it starts. Plugged in sooner, the moment is cleared and nothing was paused. Proved against a fake power reading and a fake `docker` only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** with Tdarr or Immich running, unplug for 15 minutes and plug back in: `./homelab status` shows them running throughout, and `cat data/battery.json` has no `paused`. Unplug again and wait 25 minutes: they show *Paused on battery*; plug in and within a minute they are running again.

## ISSUE-0098: Diagonal two-finger strokes no longer going Back or Forward not yet tried on the Mac's trackpad

The owner (Dec 21): "If I swipe diagonally it'll go forward or back too." A swipe (`web/src/swipe.ts`) now goes Back or Forward only when it is nearly level, within about 25° (`swipeSlope`, 0.47 up or down per pixel across), over its first pixels and over the whole stroke when it would go; a stroke steeper than that, or one that turns diagonal on the way, is a scroll to its end, momentum included. `app/preview/swipe.mjs` checks 17° and an uneven 20° still go back, and 35°, 42° (with momentum), an uneven 35° and a level start that turns diagonal don't.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Home, then Library, then Settings. Swipe two fingers diagonally (up-right, then down-left) across the window, slowly and fast: you stay on Settings. Swipe level to the right: you go back to Library, one page.

## ISSUE-0113: The app's own hover bubbles, in place of the system's that stayed on screen, not yet seen in the real Mac app

The owner (Dec 22, v0.69.1): the bubble with Network's apps stayed over Home's heading, away from its row. The Mac's web view draws a `title`'s bubble itself and can leave it there when the page moves under it. The app draws it now (`web/src/parts/tips.ts`), and takes it away on a scroll, a click, a key, or once its row is no longer under the pointer. Proved in Chromium only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.69.4):** rest the pointer on *Network* on Home: one bubble, beside it. Scroll: it goes. Rest on it again, then move to *System*: only System's bubble shows. Switch to another app with it open: it goes.

## ISSUE-0096: A long trackpad swipe back not yet tried on the real Mac's trackpad

The owner (Dec 21): a long two-finger swipe back went back several pages. The desktop app pushes no browser history, so it came from the app's own swipe reading (`web/src/swipe.ts`), fed by the wheel events: a long stroke that slowed mid-way, or a long slow one, read as two swipes. Now a second swipe the same way within 300 ms of the last needs the fingers to come to rest first, and a new one starts only from a resting stroke that rises again (#1288; `app/preview/swipe.mjs` has the strokes that went back twice before).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Home, then Library, then Settings. Swipe back with two fingers, long and fast: it lands on Library, one step back. Swipe again: Home. A short swipe still goes back one.

## ISSUE-0094: Update apps' shorter list not yet seen against the real Mac's apps

The owner (Dec 21): Update apps offered *Immich v3.4.3 → v4.0.0* after every Update all, and "that list over time should get smaller but it's always every app". Two causes in the plan (`homelab update --all --json`): Immich's compose pins `${IMMICH_VERSION:-v3}`, so a pull never reaches v4, yet the plan compared against the newest release on GitHub; and an app whose image doesn't label its version (*Newest v1.106.7*) had a row on every check, as it can't be told from one already on its newest. `releases.OnLine` now keeps only the releases an image's major-version tag can bring (`:v3`, `:2`), and such apps go in the folded *not known* count. Update all still pulls every app's image, as before. Not explained yet: Calibre-Web (*ls414 → ls415*), qBittorrent (*ls494 → ls495*) and Audiobookshelf (*2.39.0 → v3.0.0*) run `:latest` and label their version, so a pull should have moved them.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** Home › Update apps: no Immich v4.0.0 row, and no row reading *Newest …*. Press Update all, then open Update apps again: each app that showed *Updated ✓* has no row. For any app still listed, paste the output of `./homelab --json update --all | grep update-plan` and `docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.version"}}' lscr.io/linuxserver/calibre-web:latest ghcr.io/advplyr/audiobookshelf:latest`.

## ISSUE-0097: Games' platforms fold and table not yet seen with the real Mac's RomM folder

The owner's pick (Dec 21): Games (`web/src/tidy/Games.tsx`) is Platforms folded to a line, then every game in a table: its console's icon (a shape per family: upright for Wii and Wii U, disc, cartridge, handheld, wide handheld, two screens, Switch, arcade, computer; Games' pad for a platform not known), its name and its platform. The games are `internal/library`'s Games items, as before: each game once under `roms/{platform}/`, never BIOS or saves. Read only; More has Show in Finder and Hide. RomM's box art is no longer shown.

**On the Mac:** Library › Games: *Platforms* counts as RomM does, each game has its console, and typing a name finds it.

**Receipt:** `ISSUE-0097: counts as RomM: yes/no; finds a game: yes/no`

## ISSUE-0093: Audiobooks' and Comics' folds and tables not yet seen with the real Mac's libraries

The owner's pick (Dec 20), the last of the libraries' pages but Games: Audiobooks and Comics (`web/src/tidy/Shelf.tsx`) are To do, Podcasts (Audiobooks) and Recently done folded to a line each, then a table. Audiobooks lists each `Author/Book` folder with its size; Comics lists each series folder with its issues (its comic files alone: `.cbz`, `.cbr`, `.cb7`, `.cbt`, `.pdf`, `.epub`; never its cover or `ComicInfo.xml`) and their size (`comicFiles`), read only. Merge (and what it wins back), the match through Audiobookshelf, Comic Vine's key, Check, File… (*Only on the Mac* elsewhere) and each Undo are the same rows and calls as before; Comic Vine's credit is under the series. The first line counts audiobooks from the last scan (those to merge and those whole).

**On the Mac:** Library › Audiobooks and Library › Comics: each is listed with its size, and a comic series says as many issues as its folder has in Finder.

**Receipt:** `ISSUE-0093: audiobooks listed: yes/no; issues match: yes/no`

## ISSUE-0092: Books' review line and table not yet seen with the real Mac's Calibre library

The owner's pick (Dec 20): Books (`web/src/tidy/Books.tsx`) opens on the review's line (*N books could look tidier · Look…*); Look… turns it into *The review · X of Y to change*, with *Apply to X books…*, and opens the changes under it (each book's change, its covers before and after, Change or Leave; a misfiled one left alone) while the table steps aside; once applied, the line says when, with *Undo the last apply* (*Only on the Mac* elsewhere). The review, Apply, its confirmation and Undo are the same calls as before. The table lists each Calibre book folder (`Author/Title (id)`) with its formats and size (`bookFiles`, books only, never the cover or metadata), read only.

**On the Mac:** Library › Books: the table lists your books with their formats and sizes. If books *could look tidier*, **Look…** shows each change before anything is applied.

**Receipt:** `ISSUE-0092: books listed: yes/no; changes shown first: yes/no`

## ISSUE-0095: Library's one-line job cards and TV's counts not yet seen against the real Mac's TV library

The owner (Dec 21), on TV after a scan: a card reading *Reading: 495 done* over *Hide technical log*, *Copy log* and the raw `$ homelab media tv scan` output, with *Could free: about 0 bytes* beside *18 to shrink*, *319 episodes* in the header against *Videos: 495*, and *Missing episodes 623* against the scan's *670*. Now: every Library job card (`JobPanel`, and Tidy up now's `InboxBar`) has no log, no Copy log and no command; a done card is its headline with the figures behind ⓘ. A film or TV scan's headline says what could shrink and about how much, never the files read (which take in extras and Decypharr's links, so never matched the episodes). The engine (`video_scan.read`) keeps each video's estimate and counts it for the videos Shrink queued, which the next scan trusts without reading again (that was the 0 bytes). `missing_result` adds `missing_shows`, and the fold counts `missing`, not the list (which stops at 50 seasons). Not changed: the header's episode count (`factsOf`) and the files the scan reads; why 495 and 319 differ on the real library is not yet seen.

**On the Mac:** Library › TV › More › Scan again: one line shows how far it is, then what it found. No log, no command, and no *0 bytes*.

**Receipt:** `ISSUE-0095: one plain line: yes/no; it said: …`

## ISSUE-0091: Measure now's time on the real Hobbies drive not yet seen after the parallel walk

The owner (Dec 20): Settings › Storage's **Measure now** "takes forever and doesn't seem to actually update it". It walked every file of each library on the USB drive one after another, even one Library had measured minutes before, and never kept what it measured, so Library's drive card went on showing its older figure. `diskspace.Folders` now reuses a library measure under 10 minutes old (`LibraryMeasureFresh`), walks the rest three at a time, and keeps each new one (`media.KeepSize`, the record Library reads). Settings still counts Audiobooks and Comics within its *Books* part (`partOf`, by design: its bar has eight colours); Library's drive card shows them apart.

**On the Mac:** Settings › Storage › **Measure now**, soon after opening Library: it finishes in seconds.

**Receipt:** `ISSUE-0091: took about … seconds`

## ISSUE-0090: Remove extras… offered extras and a shrink's work file as copies

The owner (Dec 20) was offered, on TV: *S06E15 New Slogan Deleted Scenes.mkv goes; S06E15 The Wall Deleted Scenes.mkv stays*, and *South Park S20E10.mp4 goes; South Park S20E10.tidy-new.mkv stays* (and 16 more). The first pair is two different extras the episode parser read as S06E15; the second is a shrink's work file: the smaller copy is moved in as `.tidy-new` a moment before the original goes to the Trash and the new one takes its name, so one left behind means that step was cut short (the drive busy, unplugged, or the Mac asleep). `video_scan.duplicates` now leaves out extras (Jellyfin's kinds, by name or folder: `EXTRA_RE`, `EXTRA_DIRS`) and any `.tidy-new` file and its pair (`WORK_RE`); a test of each reproduces the owner's pairs against the old code. Nothing was put in the Trash: the owner didn't press it.

**On the Mac:** Library › TV › More › Scan again. If *To do* has *unfinished shrinks*, press **Keep originals…**, read the names, and confirm: the copies go to the Trash, and *Recently done* has their Undo. *Remove extras…*, if it's there, lists no deleted scenes and no `.tidy-new` file.

**Receipt:** `ISSUE-0090: unfinished shrinks left: …; Remove extras lists only real copies: yes/no`

## ISSUE-0089: Movies' and TV's tables and shrink filters not yet seen with the real Mac's libraries and Tdarr

The owner's pick (Dec 20, with no state column): Movies and TV (`web/src/tidy/Video.tsx`, `Table.tsx`) open on one line for Tdarr's shrinking (the Shrinking card's figures; when all are done, how long each and Tdarr's codec and languages on hover), then *To do*, *Genres* (a list: each genre, its count and share), TV's *Missing episodes* (from the last scan's list; Sonarr or file-name gaps on hover) and *Recently done*, folded, then a table. `TidyItems` lists each film or show folder with its year, size, and a show's seasons and episodes, counting regular video files only (no links, no `.strm`, no samples), and narrows it by `only`: *could* or *shrinking* from the film or TV engine's own record (`~/.homelab-media/movies.json` or `tv.json`, each video's `status`, read and never written), *missing* from the last TV scan's `missing_list`. The Space card is gone; nothing that shrinks, collects or removes changed.

**On the Mac:** Library › Movies, then TV: sizes are near Finder's, and a show's episodes match its folders. A film streamed through Decypharr is listed and is never offered for shrinking.

**Receipt:** `ISSUE-0089: sizes near: yes/no; episodes match: yes/no; streamed never offered: yes/no`

## ISSUE-0088: Library's new front page, folds and Music's album table not yet seen with the real Mac's libraries

The owner's Library redesign (Dec 20): the front page is drawn as Home's overview (`web/src/tidy/Overview.tsx`): the libraries as Home's two-column list, each with up to three covers (`TidyArtwork`) and its media file count only; the media drive as one bar split by library (each library's measured size, the rest as Other; none while the drive is unplugged); *Needs you*, *Today*, *Undo* and *Recently done* folded to one line each (`Fold.tsx`, remembered per Mac in the window's own storage). Music's page (`Music.tsx`) is the swap bar until Step 5, *To do* and *Recently done* folded, and the album table: `TidyItems` reads Artist/Album folders (read only, `internal/library/collection.go`), counting tracks, `.lrc` lyrics files and size per album; covers are 240-pixel copies cached in `~/Library/Caches/Homelab Wizard/covers` (500 MB at most, the least viewed dropped first) and served at `/covers/music/…` by the Mac's own window only. The engines, the swap, shrinking, the books review, the Comic Vine check and every Undo are unchanged; only where their buttons sit moved.

**On the Mac:** Library › Music: click *Album* to sort from A to Z, then type an artist to find. In Activity Monitor, *homelab-wizard* stays within about 50 MB after scrolling through a few hundred albums.

**Receipt:** `ISSUE-0088: sorts and finds: yes/no; memory before … MB, after … MB`

## ISSUE-0087: Games' box art not yet read from the real Mac's RomM

The owner's Library hand-off (PR 5, read-only part): Games' tile and page show up to three box art images from RomM's own data (`appdata/romm/resources/roms/{platform}/{rom}/cover/big.png` in the homelab folder, as `stacks/romm` mounts it), shown whole (`object-fit: contain`); each platform says how many files its `bios/{platform}` folder holds. Both are read only (`TidyArtwork`, `TidyUp.games`); the ROMs' folder is only listed. Filing Inbox downloads into `roms/{platform}/` and a duplicate check with Trash and Undo are not in this release: they wait for the next session, which must keep multi-file sets together, never touch saves or BIOS, and never strip a filename's tags.

**On the Mac:** Library › Games › *Platforms* › Show: a console with BIOS files says how many, and it matches Finder's count of `bios/{platform}` in the games folder.

**Receipt:** `ISSUE-0087: BIOS counts match: yes/no`

## ISSUE-0086: Library's pages on one shell not yet seen in the real Mac app

The owner's Library hand-off (PR 3 and PR 4): every library's page has one shape (`LibraryTab.tsx`, `.tidydash`): the header across, with Music's five steps until Step 5 (the old library freed); *Can be tidier*, *Shrinking* and the books review on the left; *Genres*, *Space* and *Recently done* on the right, one column in a narrow window. Books opens on *N books could look tidier · Look…*; the review opens on *Look…* (or *Review again*), and stays open once applied, with its *Undo the last apply*. TV's shrinking and *Remove extras…*, and Comics' Comic Vine check, are the same rows and cards as before. Decypharr and TorBox streams aren't shown or touched.

**On the Mac:** Library: open each library from the sidebar. Each has its name, its count and size, *To do*, *Recently done* and its table, in that order.

**Receipt:** `ISSUE-0086: each page in one shape: yes/no`

## ISSUE-0085: Library Overview's covers not yet read from the real Mac's libraries

The owner's Library hand-off (PR 2): Overview opens on three figures, its *Needs your OK* names open their library, *Undo* is its own card (every run that can still be put back, not only the last six lines), and each library's tile fans out up to three covers. The covers come from `TidyArtwork` (`internal/library/artwork.go`): a bounded look (at most 80 folders, three deep, newest first) for the cover files the apps keep beside the media (`cover`, `poster`, `folder`, `front`, `album` as .jpg or .png), each opened read only and shrunk to a 240-pixel JPEG in memory, kept an hour. Nothing in a library is written; Games and comics show none (RomM keeps its box art in its own data; comics keep theirs inside the .cbz).

**On the Mac:** Library › Overview: *New* and the libraries' tiles show your real covers.

**Receipt:** `ISSUE-0085: covers show: yes/no`

## ISSUE-0084: Library's Not set up, Folder not found, Hide and Games not yet seen against the real Mac's drive

The owner's Library hand-off (PR 1): a library's page is titled with its name alone, as every page opened from the sidebar is (the *Library › Music* trail it first had was taken out the same day: a trail is only for a page reached from another, `parts/Crumbs.tsx`); the sidebar counts what waits in each library (a plain number, no badge), and each library (Games too) says *Not set up*, *Folder not found* or *Drive not plugged in*. *Not set up* is only a library that never had a folder, a run or a size, with no folder of its own in `.env` and the folder above it there (`internal/library`'s `notSetUp`): with `/Volumes/Hobbies` unplugged every library reads *Drive not plugged in*, and nothing on it is taken as gone. *Hide* keeps `TIDY_HIDDEN` in `.env` (`TidySetHidden`; *Show* under Your libraries brings one back); the Mac refuses to hide a library with work under way (Music mid-swap, films or TV shrinking, a books review or a comics check waiting), so the swap's steps, the shrinking, the review and the Comic Vine check can't drop out of sight. Games is RomM's `games/roms/{platform}/`, counted and never written (a `.cue` with its `.bin` tracks, or a folder dump, counts once).

**On the Mac:** Eject the media drive and open Library: each library says the drive isn't plugged in, and none says *Not set up*. Plug it back in: they come back as they were.

**Receipt:** `ISSUE-0084: unplugged, none says Not set up: yes/no; all back: yes/no`

## ISSUE-0078: Saving Finances through the proxy refused by CrowdSec (too_many_args)

The owner (Dec 20): the Finances eye said *the homelab's proxy blocked it (CrowdSec)*; `cscli alerts list` showed `protocol error: too_many_args` (kind `waf`) from `192.168.107.1`, OrbStack's address for the Mac itself. CrowdSec 1.8.3, which the compose's `:latest` pulls, drops a request with more fields than `SecArgumentsLimit` (1,000 by default) instead of passing on what it couldn't inspect; a save of Finances sends the whole plan in one JSON body, over 1,000 keys and values. `config/crowdsec/appsec-big-uploads.yaml` now raises the limit to 100,000 (`SetArgumentsLimit`), so such a body is inspected in full and let through; no rule is turned off. The nightly proxy test sends a 5,000-field JSON body through the real proxy: it reaches ntfy, with no `too_many_args` alert.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.65.0):** run `./homelab restart crowdsec`, then click the eye in Finances: amounts hide, no error. Then `docker exec $(docker ps -qf name=crowdsec | head -1) cscli alerts list -l 5` lists no new `too_many_args`.

---

## ISSUE-0083: Job panels opened onto a raw command log

The owner (Dec 20): "No more log looking ui globally please." Every job panel (updates, app removal, setup, backups, people, cleanup) now shows a moving bar while it works and the outcome in words when done; the command log stays folded under *Show details* (*Show what happened* after a failure), with *Copy log* where it helps.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** run *Update apps*, remove an app, and *Back up now*: each shows a bar, then a few words; no log opens by itself.

---

## ISSUE-0081: Restore test Passed on the card above a failed log (too few settled files)

The owner's picture (Dec 20): Backups' Restore test said *Passed, 5 minutes ago* while the panel under it said the test failed, its log open: `appdata has too few settled files to test a restore with yet`. That wasn't a failed restore: the job picked (the one tested longest ago) had too few files older than a day. Now `homelab restore-test --auto` gives such a job's turn to the next (`RestoreJobs`), and when none has enough it says *Not ready yet*, exits 0, and notes it (`RestoreLog.lastSkipped` and `skipReason`, new and add-only), never as a drill or a failure. A test that stops before it can record itself (Duplicati unreachable) is recorded as failed, so the card says *Failed* beside it. The panel says the outcome in a few words, its log folded with *Copy log* on a failure, and no red bar. The copies card calls a backup run in the day *Last backup, Today 11:07 AM*, not *Last night*. Tests: `TestRestoreTestSkipsAJobNotReadyYet`, `TestRestoreTestThatStopsIsRecordedFailed`, and the Backups smokes for each outcome.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** Backups › *Test a restore*: the panel says *Restore test passed* (or *Not ready yet*, with its ⓘ on the card), and the card agrees; *Show details* is folded.

## ISSUE-0079: Storage's split bar and Measure now not yet seen on the real Mac

The owner (Dec 20): "improve the storage UI with like a legend and stacked chart with the different media types", and the folder fields ended at different places in a narrow window. Each disk's bar is now split by what takes it (`app.Disk.parts`, new and add-only, from `diskspace.Parts`): the libraries, and now the photos, downloads and backups folders too, measured nightly with each app's folder, by the space they take on disk (a Proton Drive file that is only online counts nothing). *Measure now* measures them again on the spot (`MeasureStorage`); it only reads. A disk getting full keeps its yellow or red fill, the legend still saying what takes it. In a narrow window the buttons keep their slot, so every field ends at the same place.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** Settings › Storage, click *Measure now* (a few minutes with a big media drive): *Measuring…*, then each disk's bar in colours with a legend (Movies, TV, Music… with sizes) whose sizes are near what Finder's *Get Info* say; Analytics' Drives show the same colours (sizes on hover). Narrow the window to half the screen: every field under Folders ends at the same place.

## ISSUE-0082: Store page overlap on Open WebUI not reproduced in the preview

The owner's picture (Dec 20): on Store › Open WebUI the *Documents* label and the Ollama and memory facts stood over the icon, title and *What it does*. The preview at 900, 1024, 1100, 1180 and 1280 wide, light and dark, and right after moving from one app's page to another, shows no overlap, so the cause on the Mac is not known. The head's words now keep their own column (`min-width:0`, wrapping), and *Layout: Store › Open WebUI* checks the page for overlaps at 1280×800 and 1024×720. The same pull request makes the page read as a storefront: *Works with* rows are alike (one line, the commands and settings on hover, a running partner's state), *Day to day* has no `<TAILSCALE_HOST>` or `example.com`, and *Before you install* starts with a capital, without the CLI's aside. The box round *Pocket ID* in the picture is the row's hover, the same for every row.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** Store › Open WebUI, light and dark, the window at its usual size and at half the screen: nothing overlaps; *Works with* rows look alike; *Phone* says *Open its address in Home mode…*. If the overlap is still there, a picture with the window's width.

## ISSUE-0080: Analytics' Processor counting only the apps (3.6% on a Mac at 61%)

The owner's pictures (Dec 20): the Mac's monitor said 61% CPU while Analytics' Processor said 3.6%. The tile added up the apps' containers (docker stats) and divided by the cores, so everything else the Mac ran was left out. The machine's own figure is now read with the machine facts (`core.MachineFacts.cpuUsed`, new and add-only: on a Mac every process's %CPU from `ps` over the cores, on Linux `/proc/stat` between readings), and the tile shows it with the apps' part inside the bar, as Memory does. Where it can't be read (a phone, Windows), the apps' sum as before.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Activity Monitor › CPU beside Home › Analytics while something is busy: Processor's figure within a few points of Activity Monitor's *% User* plus *% System*; hover the bar's two parts: *Apps · …* and *Everything else · …*.

## ISSUE-0077: Updating left on Home's tiles after the updates finished

The owner's picture (Dec 20, v0.64.x): Network's four tiles said *Updating* after Update all had finished. Home counted an app as updating for 2 minutes after the job's last word about it, the *done* word included, and nothing drew Home again once those 2 minutes were up, so the word stayed until Docker's status next changed. Now an app is *Updating* only while the job works on it; the job's *done* reads the status again at once, and Home reads it again once the 2 minutes for a restart to show are over (`job/busy.ts`; the smoke `Updating goes from an app once the job is done with it`, which fails without the fix). The same pull request leaves a clear gap between the rows and the buttons of Fix it, Update apps and Remove old containers (the owner's picture of *Fix 1 app*: 2px; the smoke `… keep a clear gap above their buttons`).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** on Home click *Update apps* › *Update all*, and once it says *Updated N apps*, open a category it updated: no tile says *Updating*. Open *Fix 1 app* (or Update apps): the buttons stand clear of the row above them.

---

## ISSUE-0076: Remove old containers' rows not yet seen against the real Mac's old containers

The owner's screenshot (Dec 19): *Clean up old containers* showed `homelab cleanup`'s terminal words. It now reads `homelab cleanup --json` (`cleanup-plan`, new and add-only; the web page reads it as `CleanupPlan`) and draws a row per container, *Volumes and folders stay* with the why behind ⓘ, *Remove N*; after, the plan is read again and each row says *Removed ✓* or *Not removed*. Volumes still go only from the CLI on the computer (`--volumes`).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** run `./homelab --json cleanup` and expect a line like `{"schema":1,"type":"cleanup-plan","data":{"containers":[{"name":"decypharr","image":"cy01/blackhole:latest","app":"decypharr","appName":"Decypharr"}]}}`. Then on Home open *More… › Clean up old containers*: Decypharr's row with its logo and `cy01/blackhole:latest`; *Remove 1* turns it to *Removed ✓*; opened again it says *Nothing to remove*.

---

## ISSUE-0074: The window's frame shifting between Settings and the other screens: the fix not yet seen on the real Mac

The owner's screenshots (Dec 19, 0.63.3): Settings drew the sidebar's three and the page title about 35px higher than Home › Backups, so every switch jumped. Chromium draws both alike, so the cause is read from the pictures: the sidebar's own box (overflow hidden, which script and focus can still scroll) and the page's root scrolled in WebKit. The window's frame now can't scroll at all (`overflow:clip` on the body and the sidebar, the root `hidden`, no overscroll bounce); only the page and the sidebar's list scroll. A smoke grows the sidebar past the window and asks it to scroll: it stays put.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** click Home, Library, Finances, Settings, then Settings › Storage and Setup: Home, Library and Finances in the sidebar, and the page's title, stay at the same height on every one.

---

## ISSUE-0075: Home steady while Update all runs, not yet watched on the real Mac

The owner (Dec 19, 0.63.3): Home was jumpy while Update all ran in the background. Each app restarts as it is updated, so its category grew a stopped line, an amber *3 of 4* and a *Fix* pill, then took them back. Now an app the running job is building, replacing or starting (or started in the last two minutes, not failed) counts as running on Home and says *Updating* on its tile (`web/src/job/busy.ts`); an app stopped outside the job still shows stopped, amber, with *Fix*.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** on Home click *Update apps* › *Update all*, hide the sheet, and watch Home's categories while it runs: no row grows a second line or turns amber, and an app being restarted says *Updating* in its category.

---

## ISSUE-0073: Finances' third-wide cards in a split window not yet seen on the real Mac

The owner's screenshot (Dec 19): with Net worth, Latest transactions and Cash flow picked a third wide on the Dashboard, a split window kept them three across, merchant names a letter a line. The board's narrow rule lost to the third's own; now a third (or a half) takes half the row below 860px of page and the whole row below 620px.

**On the Mac:** Finances › Dashboard, with a card or two resized to a third: drag the window to half the screen. No name breaks into single letters.

**Receipt:** `ISSUE-0073: names whole in a half window: yes/no`

---

## ISSUE-0072: Settings › Library's grouped settings not yet seen against the real Mac's `.env`

The Settings handoff, PR 3: Library's page shows its everyday settings in four boxes, with pop-ups for the ones that take a few known words (`TIDY_INBOX_WHEN`, `TIDY_LYRICS`, `TIDY_VIDEO_CODEC`, `TIDY_TDARR_PACE`, `TIDY_MUSIC_ENGINE`). A value the pop-up doesn't know stays shown as it is. No default changed. Proved against the preview's `.env.example` only.

**On the Mac:** Settings › Library: the switches and lists show what you set before, and no *Save* appears just from opening the page.

**Receipt:** `ISSUE-0072: as set before: yes/no; no Save on opening: yes/no`

---

## ISSUE-0071: Settings › Alerts' Quiet hours picker and Alerts sent not yet seen on the real Mac

The Settings handoff, PR 4: *Quiet hours* became a switch and two hour pickers writing what `.env` has always held (`22-7`, or `off`; a value the watchdog can't read shows as off). *Alerts sent* lost its *Homelab:* prefixes and its `homelab logs …` lines, marks a down alert red even once it cleared, names each app as a link to its log, folds crash output and long update lists, and filters by kind. Proved against the preview only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Settings › Alerts. Turn *Quiet hours* on, from 11 PM to 6 AM (from v0.82.2 each choice is kept at once, with no Save), and run `grep QUIET_HOURS .env`: it reads `QUIET_HOURS=23-6`, and `HEARTBEAT_URL` and the ntfy password lines are unchanged. In *Alerts sent*, click an app's name in a watchdog alert: its page opens at its log. Choose *Problems* in the list beside the title: only red ones show.

---

## ISSUE-0068: Finances' eye on the web page: a bare *403 Forbidden*

Reported by the owner (Dec 19, DEV-20): showing the amounts on Finances › Transactions failed with a red *403 Forbidden*, on the Windows app connected to the Mac and on the web page at the homelab's own address from any device. The web page read only the homelab's own JSON answers; a refusal in plain text (the homelab turning away what came from outside the home and the tailnet) or a page from the proxy in front of it (CrowdSec, Nginx Proxy Manager) left it a bare *Forbidden*. It now says whose refusal it was, as the computer's mirror has since #1223. Proved against a stand-in only (`app/preview/companion.mjs`, which fails on the code before this fix). The refusal itself is not fixed here: which one it is shows in the new message, and in `./homelab compose crowdsec exec crowdsec cscli alerts list --limit 10` right after it happens.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.63.2):** on the web page at the homelab's address, open Finances › Transactions and click the eye. Either the amounts show, or the red message says who refused (for example *the homelab's proxy blocked it (CrowdSec)*); never a bare *Forbidden*. Paste that message and the `cscli alerts list` output back.

---

## ISSUE-0067: Update apps' rows not yet seen on the real Mac

The owner's screenshot (Dec 19): Update apps listed every app's *is the newest release* line. Its sheet now reads `homelab update --all --json` (`api.UpdatePlan`, add-only) and draws a row per app with a newer release, the rest folded, the held in a line; after *Update all*, each row says *Updated ✓* or *No newer image* (from the run's *Updated:* line). The web page reads it through `homelab serve` (`UpdatePlan`). Proved against fakes only (`TestUpdatePlanJSON` with a fake GitHub, the preview's `Update apps: a row per app…`, `Update apps, once done…`, layout entries *Update apps, …*).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** on Home click *Update apps*: Immich's row (or whichever has a newer release) shows its versions and *What’s new* opens its releases page; *N up to date* opens to the list. Click *Update all*: the per-app bars while it runs, then *Updated N apps* and *Updated ✓* on each row it moved.

---

## ISSUE-0069: Settings' fields in one column, Saved and Restart, not yet seen on the real Mac

The Settings handoff, PR 3 (forms; Dec 19). Every field on a Settings page starts and ends in one column, with a slot after it for *Choose…*, *Copy* and *Test* that every row keeps once one has any. An app's own page drops the app's name from its settings (*Port*), Duplicati's passphrases are *Secrets backup passphrase* and *App data backup passphrase*, and a save says *✓ Saved*, with *Restart <app>* for an app that runs with the old value. Save still sends only what was changed, never an untouched secret. Proved against the preview only (`Settings › Storage: every field starts and ends in one column…` and the same for Access, Alerts and Duplicati; `An app's own settings page names its settings without the app's name…`; `Saving one setting sends it alone, says Saved…`).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Settings › Storage, Access, and Apps › Duplicati, in light and dark, wide and narrow: every field's left edge is on one line, the buttons after them. On Duplicati change *Port*, Save: *✓ Saved* and *Restart Duplicati* show; click it and Duplicati restarts; `grep DUPLICATI_ .env` shows the new port and the passphrases as they were.

---

## ISSUE-0070: Setup's Not needed and Access's tidier rows not yet tried on the real Mac

The Settings handoff, PR 3 (Setup and Access; Dec 19). An optional step (stage 3) has *Not needed*; it is kept in `data/setup.json` (`skipped`), never `.env`, leaves the count and Home's *Worth doing* card, and waits under *Not needed* with *Undo*. A step that can run shows that one button, its settings as a link; the tunnel's step offers Cloudflare's page until `TUNNEL_TOKEN` is set, then *Start the tunnel*. An optional step's setting says no *To do* on Settings. Access: *Addresses* over *Domain* and *Add subdomain automatically*. Setup's tiles: *Checked … ago*, *Kept awake*, the rest on hover, the nightly time as the app writes times. `homelab setup` lists a step not needed as *(not needed)* and doesn't count it. The `--json` step adds `skipped`. Proved against fakes and the preview only (`TestSkipOptionalStep`, `TestTunnelOneThingAtATime`, `TestMirrorMethodsFlags`, `Setup: an optional step marked Not needed…`, `Setup: a step that can run has one button…`, `Settings › Access: no Domain over Domain…`).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** on Setup open *Optional*, click *Not needed* on *Access away from home (Cloudflare Tunnel)*: it moves under *Not needed · 1* and the count drops. Quit and reopen the app: still there. `grep TUNNEL .env` is as it was, and `cat data/setup.json` shows `"skipped": {"tunnel": true}`. Settings › Access: no *To do* on the tunnel token. *Undo* brings the step back.

---

## ISSUE-0066: Home's More… items doing nothing in the real Mac app

Reported by the owner (Dec 19): *Connect apps*, *Clean up old containers* and *Pause updates* in Home's More… menu did nothing. Since #1240 the menu hid itself the moment the mouse button went down on an item, so by the time the button came up the item was gone and WebKit sent no click. The menu now closes on the click itself, before the item's action runs. Proved against the preview only (`More…: a held click on each item does its job`, which fails on the code before this fix).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** on Home open More… and click *Connect apps*: its sheet opens and the menu is closed. Again with *Clean up old containers* (a sheet with what it would remove; Cancel) and *Pause updates* (the item then reads *Resume updates*; click it again).

---

## ISSUE-0065: Settings' General, This Mac, Appearance and the disk colours not yet seen on the real Mac

The Settings handoff, PR 2 (Dec 19). General holds only the time zone, *Start at login* and Appearance (the owner's pick). This Mac: one *Updates* card (version with the build on ⓘ, *Roll back…*, *Check for updates*, *Checked … ago*, *Check now*), *Background jobs* as *Running · N jobs*, no disks (they're on Storage), and *Remove homelab…* on its own row below Help, mounted on the computer only. Appearance's rows end in their controls, the chosen choice in the accent. One helper (`web/src/parts/diskState.ts`) colours a disk on Setup, Storage, Home and Analytics. Proved against the preview only (`Settings opens on General…`, `Start at login, a switch in General`, `Version says up to date once, in the Updates card`, `Roll back, from Settings › This Mac`, `Settings › Appearance…`, `Setup says a disk getting full in yellow, as Home does`).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Settings › General: three rows, nothing else. Turn *Start at login* on, quit and log out and in: the menu bar item opens. Settings › This Mac: the version in the Updates card, *Check now* says *Checked just now*, and *Remove homelab…* is on a row of its own at the foot. Open the web page from the phone: no *Remove homelab*. Appearance in light and dark: the chosen choice is filled with the accent.

---

## ISSUE-0064: Settings' sidebar corner, pinned search and Apps not yet seen on the real Mac

The Settings handoff, PR 1 (Dec 19). The sidebar has no logo and name over it on the computer; on a Mac its top 52px is an empty strip for the window buttons, and in Settings *Search settings* is a row of the sidebar's own over the list, so the list scrolls under it. The ten categories and the apps not installed are gone from the list: one *Apps* row opens a page of the installed apps with a filter and *Show uninstalled*; an app's page has its logo and name, and *‹ Apps* in the bar. A setting's `.env` name is no longer a native tooltip (WebKit could leave it stuck over the bar). Proved against the preview only (`Settings: Apps, one row for every app…`, `Settings looks like System Settings…`, layout entries *Settings › Apps*, *Settings, the list scrolled*).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Settings in light and dark, wide and narrow: the red, yellow and green buttons sit in an empty strip above Home, Library and Finances; scroll the list to its end and *Search settings* stays put, nothing passes under the buttons, and *Settings* at the foot is whole. Hover a row on Storage: no *IMPORT_MIN_FREE_GB* tooltip. Open *Apps*, type *dup*, open Duplicati, then *‹ Apps*.

---

## ISSUE-0060: Analytics' sort keeping its place not yet tried in the real Mac app

The owner's Mac (Dec 19): a click on a column of Analytics' Apps table jumped the page to its middle, and the columns moved sideways. Chromium in the preview never jumped, so the cause in the Mac's WebKit is not seen; the fix keeps the table's header where it was on the screen after the rows reorder and again on the next frame, whatever scrolled, and fixes the columns' widths (`Analytics: a sort keeps the table where it was`, which scrolls the page to the top as the rows move and fails without the fix).

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** Home › Analytics, scroll so the Apps table is halfway down the window, click Memory, then CPU, then App: the table stays where it is and its columns don't move.

---

## ISSUE-0061: Library went black after a resize: what failed to draw not yet seen

The owner's Mac (Dec 19): after moving around the app and resizing the window to half, Library showed its title and nothing under it, on every section, until the app was quit. The preview never failed so, at any width. No page had a guard: a part that throws while drawing leaves Preact's page half drawn for good. Every mount now draws through one (`web/src/parts/guard.tsx`): the part shows *Couldn’t show this* with **Try again** and **Copy details**, the rest of the app keeps working, and the next drawing (another section, Check again) tries again (`A page that fails to draw says so, and comes back`, which fails without it). The cause in Library itself is not yet known.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.62.6):** if Library or any page shows *Couldn’t show this*, click **Copy details** and paste it back: that names the cause. **Try again** or ⌘R brings the page back without quitting.

---

## ISSUE-0062: Homelab Wizard's own memory: the smaller logos not yet measured on the real Mac

The owner's Mac (Dec 19): Activity Monitor showed Homelab Wizard at 430 MB. Every app logo was a 512 px PNG, a megabyte each once decoded, and All apps shows all 78: about 78 MB in the page for pictures drawn at 20 to 88 pt. Pages now load a 96 or 192 px copy by how big they draw it (`srcset` in `AppMark`, copies made by `web/logos.py`): `TestEveryLogoHasItsSmallerCopies`, and the smoke `All apps decodes each logo no bigger than it draws it` at 1x and 2x. Not yet seen: how much of the 430 MB this was (the page runs in WebKit's own process, which Activity Monitor may list apart), and what the rest is.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open All apps, then run `footprint -p "Homelab Wizard"` and `footprint -p "Homelab Wizard Web Content"` (or `ps -axo rss,comm | grep -i homelab`), and paste the output, before and after the update.

---

## ISSUE-0058: Fix it and Prowlarr's 502 in Gluetun's network not yet tried on the real Mac

The owner's Mac (Dec 19): Home said *Fix 2 apps* and Prowlarr and qBittorrent *Its settings changed: Fix applies them*, Prowlarr's address answered *502 Bad Gateway*, and Fix it said *nothing to fix* before and after **Fix these**. Two causes, both fixed against fakes: the app kept each project's hashes until its compose file or `.env` changed, so a Gluetun made again left hashes with its old ID (now kept only while the project's running containers are the same: `TestChangedAsksAgainWhenAContainerIsMadeAgain`); and the hash of an app in Gluetun's network could be taken with an old, stopped Gluetun's ID, so one left in that dead network read as well (now only the running container: `TestConfigHashesUseTheRunningContainersNetwork`). Not yet seen: that this is what the Mac had (the second cause is the likely one for a 502), and Fix it's recreate bringing Prowlarr back.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** before updating, `docker ps -a --filter name=gluetun --format '{{.ID}} {{.Names}} {{.Status}}'` and `docker inspect -f '{{.Name}} {{.HostConfig.NetworkMode}}' $(docker ps -q --filter name=prowlarr --filter name=qbittorrent)`. After it, Home › **Fix 2 apps** › **Fix these**: Prowlarr's address opens its page, and *Apply new settings* is gone from both.

---

## ISSUE-0057: An app to add's new page not yet looked at in the real Mac app

An app to add (Dec 19). Every app you haven't installed opens on one page: Install beside its name when it installs alone with nothing to fill in, what it replaces as one green strip with the year's price (the monthly plan on hover), its note's words in one column (Day to day as rows, each tip's subject on its left) and short facts beside them. Checked in Chromium against the fake backend, light and dark, at 1280×800, 1024×720 and a phone's width (`An app to add: …` and `Find an app: …` smokes, the layout checks). Not yet seen: the page in the Mac app's own WebKit, with the real catalog's notes.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** All apps › Vikunja: Install sits at the right of its name, *Replaces Todoist Pro* shows *$60 a year*, and Day to day lists *Add a task fast*, *Views*, *Today* on the left. Then Immich: the Plan card stays in the side column, with Install in it.

---

## ISSUE-0059: Free space with what macOS purges, and the Mac's memory in use, not yet read on the real Mac

The owner's Mac (Dec 19): Analytics, Home and Settings said *47 GB free* and *Getting full* while System Settings said 191 GB available; Analytics said *1.6 GB in use* of 16 GB (the apps' containers added up) while the Mac used 12.5 GB, 7 of them OrbStack's. Free space now counts macOS's available for important use (Foundation's `NSURLVolumeAvailableCapacityForImportantUsageKey`: through cgo in the app, `osascript` in the CLI and the nightly jobs; `TestUsageCountsWhatTheMacFreesOnDemand`, `TestImportantUsageOnThisMac` on CI's Mac), and memory in use is `vm_stat`'s app memory, wired and compressed (`TestParseVMStat`), Linux's MemTotal less MemAvailable, Windows' total less available. Not yet seen: the figures against the Mac's own, and the watchdog's low-disk check no longer warning at 47 GB.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** Analytics' Drives says about what System Settings › General › Storage leaves free, without *Getting full*; Memory says about what Activity Monitor's *Memory Used* says, and hovering its bar shows *Apps · 1.6 GB*.

---

## ISSUE-0063: Fix it's new sheet not yet run on the real Mac

The owner's mock-up (Dec 19). Fix it's sheet now reads `homelab fix --json` (new, versioned, read-only: `TestFixJSONSaysThePlanAndChangesNothing`) for a row per app, and reads it again after **Fix N apps**: an app still in it says *Didn’t work* with its Logs, the rest *Fixed* (smokes `Fix it shows a row per app, then Fixed`, `Fix it says which app it couldn't fix, with its logs`, `Fix it with nothing to fix says so, Close alone`). Not yet seen: on the Mac, how long the plan takes to read with 36 apps, and the rows against what Home's Fix button counts.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** with an app showing *Its settings changed*, click **Fix 1 app** on Home: a row for it says *Settings changed · Restart with new settings*; **Fix 1 app** in the sheet ends with *Fixed ✓*. `homelab --json fix` in Terminal prints the same plan and changes nothing.

---

## ISSUE-0056: Setup's three stages and Worth doing not yet seen on the real Mac's steps

DEV-12 (Dec 19). Each Setup step carries its stage (`homelab setup --json` gains `stage` and `home`, both added; `TestStages`, `TestStagedDefault`): 1 readies this machine, 2 connects the phones (Tailscale or the home DNS on each device, the address kept), 3 is optional (the password manager account, two-step sign-in, the tunnel, photo links, backups, Duplicati, Kopia, the alerts, the heartbeat, Ollama). A step not named counts as stage 1, so a new step is never left out. Setup is done once stages 1 and 2 are: it leaves Settings' list, and Home's Worth doing lists the alerts, the password manager, and any backup step still not done after the first week. Checked against the preview's fake steps and the CLI's own `setup --json`, not the Mac's.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Settings › Setup: *Ready this Mac* or *Connect your phone* is the open part, with the rest folded. Once both are done, Setup is gone from Settings' list and Home shows Worth doing; *Set up* on a row opens Setup at Optional.

---

## ISSUE-0055: Analytics' disk per app, from the volumes' sizes, not yet read on the real Mac

UI PR 5 (Dec 19). The nightly backup now also reads each named volume's size with `docker system df -v` and keeps it in `data/storage.json` (`volumes`, added; `TestNamedVolumes`, `TestParseVolumes`, and `TestBackupWritesVerifiedFiles` against the fake docker). Analytics gives each volume to its app (by its helper, or its name's first word: `immich-pgdata` to Immich) and adds Immich's photos to Immich. Not yet seen: how long `docker system df -v` takes on the Mac's OrbStack with Immich's library, and that its sizes match OrbStack's own.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** after a night's backup, open Analytics and sort by Disk: Immich and MoneyMatter show a size, not a dash.

---

## ISSUE-0054: Connect apps' sheet not yet checked against the real Mac's DroppedNeedle and LazyLibrarian links

Connect apps (Dec 18). `homelab wire --json` now says each link's app, a short label, whether an earlier failure on that app blocked it (`blocked`), the settings that fix it (`settings`) and the app to open for a step done by hand (`open`); what it configures is unchanged (`TestDescribe`, `TestDroppedNeedleBlockedLinks`, `TestManualLinkOpensItsApp`). The sheet groups by those fields, and More… closes as soon as an item is picked.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** Home › More… › Connect apps: the menu closes, and DroppedNeedle is one row, *Sign-in needed · 3 links blocked*. **Open Settings** opens Settings at DroppedNeedle's password; put it in, then **Connect again**: the row goes.

---

## ISSUE-0053: Backups' count and Skipped not yet checked against the real Mac's 18 apps

UI PR 4 (Dec 18). On the Mac, Backups said *17 of 18 copied* beside *Every copy is up to date*: an app whose copy is *not copied yet* (one added since the last night) was counted in the 18 but listed nowhere. Backups' Skipped and Home's Backups card now name it (*Not copied yet · tonight*), and Skipped shows only when something was not copied. Checked against the fake backend only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Backups: the count's missing apps are each named under Skipped, or there is no Skipped card and the count is whole.

---

## ISSUE-0052: An app's page: the version from its image and the Updates schedule not yet tried on the real Mac

UI PR 3 (Dec 18). Status now says each running or stopped app's image and its short ID (`image`, `imageId`, added to `homelab status --json`; `TestStatusSaysWhatImageAnAppRuns`). An app's page shows its tag as the version, with the ID beside a tag like `latest`. The *Nightly · Sundays only · Off* choice sets the same `updates` and `sundays` settings the two switches did. Checked against the fake backend only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open Nginx Proxy Manager's page: *Version* shows its tag. Pick *Sundays only*, then run `cd ~/Homelab && ./homelab updates`: *On their own days: Nginx Proxy Manager on Sundays*; pick *Nightly* again.

---

## ISSUE-0051: An app to add's shorter page not yet tried with a key already in the real `.env`

UI PR 2 (Dec 18). On an app to add, a setting `.env` holds already is one row, *Set · Change*, with no field: nothing is sent for it, so `homelab install` keeps the saved value (the preview's fake install is checked to receive no value for it). *Change* opens an empty, hidden field, and only what is typed there is sent. Install sits under the plan, above the settings, and the plan no longer scrolls inside itself. Checked in Chromium against the fake backend only.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** with the ProtonVPN key already in `.env`, open qBittorrent or SABnzbd from Media automation: the key is one row, *Set*. Install it, then compare the key in `.env` with what it was before: unchanged.

---

## ISSUE-0050: The sidebar's resizing, Categories fold and the back bar not yet tried in the real Mac app

UI PR 1 (Dec 18). The shell's breadcrumb bar is gone: a page from the sidebar has none, and a page opened from another has one *‹ Parent* back to it. The bar used to show the trail of a hidden page still mounted on the active screen (an app to add, left for Analytics), now asked by whether its part is drawn (`web/src/parts/Crumbs.tsx`). The sidebar's right edge drags between 180 and 360 px and a double-click resets it (`web/src/parts/SideGrip.tsx`); Home's categories fold under *Categories* (`web/src/status/side.ts`); both kept in the window's localStorage, never `.env`. Settings is pinned at the sidebar's foot. Checked in Chromium against the fake backend only, not in the Mac's WebKit window.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** open an uninstalled app from Media automation, then Analytics: no bar over it. Drag the sidebar's edge wider, fold Categories, quit and reopen: both kept. Double-click the edge: the default width.

---

## ISSUE-0049: Install OrbStack with Homebrew, and Home mode on the Mac's own Tailscale, not yet run on a real Mac

DEV-11. On a Mac with Homebrew and no OrbStack, Setup's engine card (and the Welcome's) has **Install OrbStack**: `homelab runtime install --apply` runs `brew install --cask orbstack`, then opens OrbStack (`TestInstallOrbStack`, `TestRuntimeStepInstallsOrbStackWithHomebrew`). Without a domain, when the homelab's Tailscale container isn't installed and the Mac's own Tailscale app is connected, `homelab tailnet setup` puts each running app on it with `tailscale serve --bg --https=<port> http://127.0.0.1:<port>` (Syncthing's sync port as `--tcp`), takes off only the ports it served before, and writes `TAILNET_SERVE=host` (`TestTailnetSetupOnTheMacsOwnTailscale`, `TestServeOnHost`). Proven against fakes only. Not yet seen: Homebrew's cask install asking for a password in the app (it can for `/Applications`); the Mac app's `serve` on the same port number an app publishes on the Mac; the addresses opening on a phone.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** on a Mac with Homebrew and without OrbStack, press Install OrbStack; in a homelab with no domain and no Tailscale container, with the Mac app signed in, run `homelab tailnet setup` and open one app's address on a phone.

---

## ISSUE-0048: The first run's Welcome not yet run on a fresh folder on a real Mac

DEV-10: a homelab with no app yet opens on the Welcome (five starter cards, Start, then Home), no longer on Setup. Start runs `homelab up --apply` (Setup's *Start the homelab* step, through `RunSetup`) and then installs the picked starters (`Install`), under one bar; a stop shows *Try again* and *Open Setup*. Proven against the preview's fake backend (`app/preview/smokes/shell.mjs`, the Welcome's checks). Not yet seen: a real fresh folder on a Mac going from launch to running apps on Home.

**Verify on the Mac (READY FOR MAC VERIFICATION, from v0.67.1):** in a new macOS user account (or with the homelab folder moved aside), open the app, make the folder, pick one starter, press Start, and see it running on Home.

---

## ISSUE-0047: Finances' show-amounts eye refused (403) in the Windows app showing the Mac: cause not yet seen

Seen Dec 2026 (DEV-20): in the Windows app showing the Mac's homelab, Finances' show-amounts eye gave a bare *403 Forbidden*. The eye saves the whole Finances plan. Every refusal the Mac's companion makes on a paired computer carries its reason as JSON, which the app shows, so the bare status came from an answer without it: the companion's guard (a caller not at home or on the tailnet, plain text), or the proxy in front of it, whose CrowdSec AppSec check blocks a request it takes for an attack with its block page. The app now says which (`refusedWhy`, `TestARefusalSaysWho`). Not yet known: which one refused the eye.

**Verify on the Windows PC (READY FOR MAC VERIFICATION, from v0.60.8):** press the eye in Finances and note the message; on the Mac, list CrowdSec's recent alerts.

---

## ISSUE-0046: DroppedNeedle and its wiring not yet run against the real app, slskd and the Mac's Music

DroppedNeedle (`droppedneedle/droppedneedle`) is a catalog app (`./homelab install droppedneedle`) with downloads at `/data` and Music read only at `/music`. Connect apps makes its admin (`DROPPEDNEEDLE_USER`, `DROPPEDNEEDLE_PASSWORD`) through `/api/v3/auth/setup`, sets its library folders (`/data/droppedneedle` first, identified automatically; `/music`, from its tags), turns upgrades and its tag writing on import off, sets its quality list to what Library keeps, and connects slskd (`SLSKD_API_KEY`), Prowlarr and SABnzbd (category `droppedneedle`, folder `droppedneedle-usenet`) and Navidrome. While it is installed, Tidy Up's inbox leaves `soulseek` and `droppedneedle-usenet` to it. Written from its v3.4 API description (`server/openapi/openapi.json`); proven in CI against a fake of that API (`internal/wiring/droppedneedle_test.go`) and a fake `docker` (`TestInboxLeavesSlskdToDroppedNeedle`). On the Mac (Dec 18, v0.61.0) it would not start: it refuses its SQLite database on a folder shared from the Mac (OrbStack's virtiofs), so `/app/cache` is now a Docker volume, its database dumped each night. Not yet seen: the real app taking these settings (its library folder ids are the homelab's own), a requested song going slskd → DroppedNeedle → Tidy Up → Music, and Music staying untouched.

Installed and running on the Mac (the owner, Dec 21, 2026, no output pasted yet).

**Verify on the Mac (READY FOR MAC VERIFICATION),** in the homelab folder:
1. Before anything is requested, note what Music holds (it can take a while for 14,000 songs):
   `M="$(grep '^MEDIA_ROOT=' .env | cut -d= -f2)/music"; find "$M" -type f ! -name '._*' | wc -l; (cd "$M" && find . -type f ! -name '._*' -print0 | sort -z | xargs -0 shasum -a 256) > ~/music-before.sha256`
   Expected: a count close to 14,000.
2. `./homelab doctor`. Expected: no line about DroppedNeedle or slskd.
3. `./homelab wire`. Expected: DroppedNeedle's links to slskd and Navidrome say done (SABnzbd and Prowlarr too, when installed), none *blocked*.
4. Request one single on DroppedNeedle's page from the iPhone. Within the hour: it plays in Navidrome (Arpeggi), and Library › What I did today lists it with **Undo**.
5. `M="$(grep '^MEDIA_ROOT=' .env | cut -d= -f2)/music"; (cd "$M" && shasum -a 256 -c --quiet ~/music-before.sha256); echo "exit $?"`
   Expected: nothing above `exit 0`. Every song that was there is still there, unchanged.

Paste the output of 1, 2, 3 and 5, and say what 4 showed.

---

## ISSUE-0045: slskd from the Store not yet started on a real Mac with a real Soulseek login

slskd (`slskd/slskd`) is a catalog app (`./homelab install slskd`) that needs `SOULSEEK_USER` and `SOULSEEK_PASSWORD`, and runs inside Gluetun's network like qBittorrent. Install makes its page sign-in (`SLSKD_USER`, `SLSKD_PASSWORD`). It downloads to `${DOWNLOADS_ROOT}/soulseek`, keeps partial files in `data/appdata/slskd/incomplete`, and shares only `data/appdata/slskd-shared`. Tidy Up's rest keeps Gluetun up while slskd runs (`TestArrRestKeepsSlskdsTunnel`); the battery saver pauses it with Gluetun. Proven in CI against a fake `docker` and the Store's smoke check. Not yet seen: the real image starting as you, signing in to Soulseek, and a download reaching the music library.

Installed and running on the Mac (the owner, Dec 21, 2026). Its page then refused every sign-in (*Request failed with status code 500*): its log said *The Downloads field specifies a non-existent directory '/downloads'*. Library's sweep had removed the empty `downloads/soulseek`; folders directly in a watched folder now stay (`test_the_sweep_keeps_the_apps_empty_folders_in_downloads`).

**Verify on the Mac (READY FOR MAC VERIFICATION),** in the homelab folder:
1. `./homelab compose slskd exec slskd wget -qO- https://ipinfo.io/ip; echo; curl -s https://ipinfo.io/ip`
   Expected: two different addresses. The first is ProtonVPN's, the second the house's own.
2. `./homelab logs slskd | grep -i -m3 'logged in'`. Expected: a line saying it logged in to Soulseek as `SOULSEEK_USER`.
3. `./homelab compose slskd exec slskd ls -A /shared | wc -l`. Expected: `0` (it shares nothing until you put something there).
4. Music staying untouched is ISSUE-0046's steps 1 and 5.

Paste the output.

---

## ISSUE-0044: The foreign-dub rule from Connect apps not yet run against the real Sonarr and Radarr

Merged Dec 2026: Connect apps makes the custom format *Foreign dub tag, no English* in Sonarr and Radarr, as the owner set it by hand: two required title conditions, a foreign dub or subtitle tag (`esp`, `castellano`, `latino`, `truefrench`, `ita`, `dublado`…) and, negated, an English, dual or multi tag. It scores it -10000 in every quality profile where it scores nothing yet. A format already there by that name is kept as it is, and a score set by hand stays. Proven in CI against a fake Sonarr (`TestNoForeignDubs`), and the conditions against sample titles (`TestForeignDubRule`).

**VERIFIED (Dec 17), from the owner's pasted output of `./homelab wire` on the Mac:** `✓ Sonarr skips foreign dubs with no English (already)` and `✓ Radarr skips foreign dubs with no English (already)`: the format set by hand was recognised by name and kept, with its score.

**How it was checked:** `./homelab wire --apply`. Expected: *Sonarr skips foreign dubs with no English* and *Radarr skips foreign dubs with no English* read ✓, *already* where every profile scores it, or *done* where one didn't yet. In Settings › Profiles, the -10000 you set stays and no second format of that name appears. Paste those two lines.

---

## ISSUE-0043: The weekly link check and Links card not yet run against the real Decypharr and TorBox

Merged Dec 2026: each Sunday at 05:00 the agent runs `homelab links check --apply`. It reads every `.strm` file in Sonarr's `/tv` and Radarr's `/movies` (in a throwaway `alpine` container, the folders read-only, no network), takes each link's release from its `/stream/<hash>/` address, and compares them with TorBox's list, read fresh (`/api/torrents/mylist?bypass_cache=true`). For up to five releases TorBox no longer has, Sonarr or Radarr deletes the link, keeps the episode or film monitored and searches again. It holds back, with an alert, when TorBox lists nothing or more than a tenth (at least five) of the links look gone. Decypharr's own repair is not used: v2.7 reads TorBox's list once per start (`downloadPresentLoaded` is never reset), so it would count every release added since as gone. On the Mac (Dec 17) the first version, which compared Decypharr's own list, covered 1 release of about 1,481 link files; this one reads the files themselves. Proven in CI against fakes (`internal/links`, `internal/wiring/refetch_test.go`, `TestLinks`, the *Decypharr's page, Links* layout screens). Not yet seen: the real library read, TorBox's real list, and a real re-fetch.

**Verify on the Mac (READY FOR MAC VERIFICATION), after updating to the release with this change:**
1. `./homelab links check` (a preview; changes nothing). Expected: a table whose *Links* is close to the number of `.strm` files (about 1,481), *Playing* most of them, and no line saying *None fetched again*.

Paste the output. Once it matches, link-keeper can be stopped.

**VERIFIED (Dec 18, 2026, v0.60.4 on the Mac):** `./homelab links check` printed *Links 3044*, *Playing 3044*, *Broken 0*, *Fetched again 0*, no *None fetched again*, exit 0; `find /Volumes/Hobbies/tv /Volumes/Hobbies/movies -type f -name '*.strm' ! -name '._*' | wc -l` printed 3044. The real library read and TorBox's real list match. A real fetch-again is still unseen, as nothing was broken; the Links card was not looked at.

---

## ISSUE-0042: Decypharr's wiring to Sonarr, Radarr and Bazarr not yet run against the real apps

Merged Dec 2026: with the homelab's own Decypharr running, Connect apps registers Sonarr and Radarr in Decypharr (by category, with their address and key, fetching what TorBox doesn't have ready) and adds Decypharr to each as its first download client, ahead of qBittorrent. Each app gets a remote path mapping (`decypharr` `/downloads/<category>/` → `/downloads/strm/`, with Decypharr naming link folders `filename_no_ext`) so it files the links itself, and keeps finished grabs in Decypharr. It makes `${DOWNLOADS_ROOT}/sonarr` and `/radarr` when the drive is there, turns Bazarr's link-file handling on and its look inside files off, and sends Decypharr a new `app_url` only when the household's address changed. A Decypharr not started by the homelab is never wired. It signs in to Decypharr with the token in Decypharr's own `auth.json`: on the Mac (Dec 17) every Decypharr step was turned down, because Decypharr v2.7.2 sets `DECYPHARR_API_TOKEN` on a copy it then drops, so only its own `auth.json` token works. A new install writes that file first, with the `.env` token and token-only sign-in. Proven in CI against fake Sonarr, Radarr, Bazarr and Decypharr APIs (`internal/wiring/decypharr_test.go`). Not yet seen: Decypharr v2.7's real API taking the settings, a grab reaching TorBox, and Sonarr importing the link through the mapping.

**Verify on the Mac (READY FOR MAC VERIFICATION), while `~/homelab-torbox` still runs:**
1. `./homelab wire`, answering `n` at *Connect them?* (it asks before changing anything). Expected: no line mentions Decypharr or link files, as that Decypharr isn't the homelab's.

Paste the output of step 1. The full check follows once that Decypharr moves into the homelab.

---

## ISSUE-0041: Decypharr from the Store not yet started on a real Mac with a real TorBox key

Merged Dec 2026: Decypharr (`cy01/blackhole`) is a catalog app (`./homelab install decypharr`) that needs `TORBOX_API_KEY`. Install writes its first `config.json` (link files on at `/downloads/strm`, nothing copied, TorBox fetching what it doesn't have ready, the household address in each link) and passes the key and the sign-in token through the environment only. A Decypharr already running outside the homelab holds the install. Proven in CI against a fake `docker` (`TestDecypharrStartsMakingLinkFiles`, `TestDecypharrAddressWithoutADomain`, `TestDecypharrRunningElsewhereHoldsInstall`, `internal/decypharrconf`). Not yet seen: the real image reading that file, and TorBox answering.

Do not pass `--include-existing` while the Decypharr in `~/homelab-torbox` runs: both would write `/downloads/strm`, and Decypharr removes link files it doesn't know. Moving that one into the homelab is its own step.

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. `./homelab install decypharr` (a preview; changes nothing). Expected, while `~/homelab-torbox` runs: `decypharr` is skipped, `already running as container "decypharr" (cy01/blackhole:latest, same image)`.
2. Open the app, Home › All apps › Media automation. Expected: Decypharr with the TorBox logo; its Install asks for *TorBox API key*, with *Open TorBox settings*.

Paste the output of step 1, and say whether step 2 showed it.

---

## ISSUE-0040: Filing comics not yet run with the real ComicTagger, Komga and Kavita

Merged Dec 2026: `homelab media comics file --apply` builds each matched comic's copy in `MEDIA_ROOT/comics/.homelab-comics/new` (ComicTagger offline: `--no-gui --config .homelab-comics/comictagger -e --abort-on-conflict --delete-original` for a `.cbr`, then `-s --tags-write cr -m @metadata.json`), stops Komga and Kavita, moves each original to `.homelab-comics/originals` and each copy to its place, starts them again, and asks each to rescan where its key is in Settings › Library (Komga: `GET /api/v1/libraries`, `POST /api/v1/libraries/{id}/scan`, `X-API-Key`; Kavita: `POST /api/Library/scan-all`, `x-api-key`). `homelab media comics undo --apply` puts every original back and the copies in the Trash. Read from ComicTagger's, Komga 1.6.4's and Kavita 0.9.1.4's code (Dec 11, 2026). Proven in CI with a stand-in ComicTagger and stand-in readers (`tools/media/tests/test_comics.py` `File`, `TestDescribeComicsFileAndUndo`, `TestSettingsKnowTheComicReaders`, `TestPreflight`). Not yet seen: the real ComicTagger's `-m` with `web_links` and `manga`, its `.cbr` export (it needs `unrar`), Komga and Kavita accepting their keys on these calls, and whether Kavita's admin-only scan takes an auth key.

**Verify on the Mac (READY FOR MAC VERIFICATION),** after ISSUE-0039's scan, with a copy of a few comics if you'd rather try it small first:
1. `pipx install 'comictagger[CBR]'` (or the ComicTagger app). `./homelab media preflight`. Expected: *ComicTagger · Installed*.
2. Optional: Komga's API key (your account › API Keys) and Kavita's auth key (User Settings › Auth Keys) in Settings › Library.
3. `./homelab media comics file`. Expected: a list of *old name → new place*, nothing changed.
4. `./homelab media comics file --apply`, answer `y`. Expected: Komga and Kavita stopped and started again, *N comics filed. Undo puts them back.*, and for each reader either nothing more (asked to rescan) or *finds the changes on its own next scan*.
5. Open one filed comic in Komga or Kavita. Expected: its series, number, title and publisher as Comic Vine has them; a manga volume reads right to left.
6. `./homelab media comics undo --apply`, answer `y`. Expected: *N comics are back where they were.*, the folder as it was before step 4, and the copies in the Trash.
7. In Homelab Wizard, Library › **Comics**: **Check again**, then **File N comics…** › **File them**. Expected: the same as step 4, and *Comics filed* in Recently done with **Undo**, which puts them back as step 6 did.

Paste the output of steps 1, 3 (the first few lines), 4 and 6, and say what steps 5 and 7 showed.

---

## ISSUE-0039: Comics' match against Comic Vine not yet run against the real Comic Vine

Merged Dec 2026: `homelab media comics scan` matches each `.cbz` and `.cbr` in `MEDIA_ROOT/comics` against Comic Vine (`GET /api/search/?resources=volume`, then `/api/issues/?filter=volume:<id>`, the key as `api_key` from `COMICVINE_API_KEY` in the engine's environment, a User-Agent of its own, a second between calls, at most 180 a run), plans where each would be filed and lists what needs a look and why; it changes no comic. Endpoints read from Comic Vine's API page and ComicTagger 1.5.5's code (Dec 11, 2026). Proven in CI against a stand-in Comic Vine (`tools/media/tests/test_comics.py`, `TestDescribeComicsScan`, `TestSettings`). Not yet seen: the real Comic Vine's answers for a real collection, and whether its velocity limit tolerates a call a second.

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. Get a free key at https://comicvine.gamespot.com/api/ (signed in) and add it in Settings › Library › *Comic Vine API key*.
2. `./homelab media comics scan`. Expected: a few lines and no error; it ends within a few minutes, or says how many are left for the next run.
3. `./homelab media comics status`. Expected: *Matched*, *To file* and *Needs a look* counts that add up to about the number of comics and manga.
4. Nothing in `MEDIA_ROOT/comics` changed (Komga and Kavita show the same).

Paste the output of steps 2 and 3, and a few lines of `~/.homelab-media/comics.json` `needs` (titles only; no key is in it).

---

## ISSUE-0038: `homelab notes` not yet run against the real Syncthing, CouchDB, Deno and an iPad

Merged Dec 2026: `homelab notes add <Vault> --via syncthing|livesync` makes a vault's Syncthing folder (`obsidian-<slug>`, staggered versions for a year, workspace and trash ignored) or CouchDB database, and sets Syncthing's page login from `.env` when it has none; `homelab notes status [--json]` reads each vault's devices, completion, conflicts and pending devices from the apps themselves; `homelab notes setup-uri <Vault>` runs LiveSync 1.0.54's own generator (`config/couchdb/setup-uri`) in `denoland/deno:2.9.8`, only with a Terminal on stdout. Proven in CI against stand-ins for Syncthing's and CouchDB's APIs and a fake `docker` (`internal/notes`, `cmd/homelab/obsidian_test.go`: no secret on docker's command line or in the output). Not yet seen: the real Syncthing and CouchDB answers, the generator's real run (it fetches LiveSync's library from npm), and an iPad opening the URI.

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. `./homelab install syncthing --apply` and `./homelab install couchdb --apply` (if not yet), then `./homelab notes add "Test Vault" --via syncthing --apply`. Expected: `Test Vault syncs through Syncthing`, `Syncthing's page asks for a login` (the first time), and this Mac's device ID. Opening `http://localhost:8384` asks for `admin` and `SYNCTHING_GUI_PASSWORD` from `.env`.
2. `./homelab notes add "Test Notes" --via livesync --apply`. Expected: `Test Notes has its database (obsidian-test-notes)`.
3. `./homelab notes setup-uri "Test Notes"`. Expected: `Generated couchdb Setup URI.`, `Ephemeral: usable until …`, a passphrase line, and a line starting `obsidian://setuplivesync?settings=`. Don't paste the URI or the passphrase back: say only that they printed.
4. On the iPad, in Obsidian with Self-hosted LiveSync: *Use the copied setup URI*, paste the URI, then the passphrase. Edit a note; it appears in Fauxton's `obsidian-test-notes` (`http://localhost:5984/_utils/`) within about 10 seconds.
5. Add the Mac's device ID to Möbius Sync on the iPad, then in Homelab Wizard open Syncthing's page: under **Notes** the iPad *wants to join*; click **Accept** (it shares every vault with it). Then `./homelab notes status --json`. Expected: `"device_id"` is the Mac's ID; `Test Vault` lists the iPad under `"devices"` with `"connected": true` and `"state": "up_to_date"`; `Test Notes` has `"address": "https://<TAILSCALE_HOST>:5984"`.
6. Syncthing's page › **Notes**: `Test Vault` reads *Up to date* in green; turn the iPad's Wi-Fi off and wait a minute: it reads *iPad offline* in yellow, with when it was last seen on hover. **Show** gives this Mac's ID as a QR code that Möbius Sync can scan. CouchDB's page › **Notes** lists `Test Notes`, with the tailnet address at the top of the page.
7. CouchDB's page › **Notes** › **New vault** › **Add…**, type `App Vault`, **Add**. Expected: *App Vault* joins the list, and a line *App Vault on the iPad* gives `homelab notes setup-uri 'App Vault'` with **Copy**; `./homelab notes status` lists it. On Syncthing's page, **Add…** `App Folder` the same way: it joins the list, with no Terminal line.

Paste the output of steps 1, 2 and 5, and say whether steps 3, 4, 6 and 7 happened.

---

## ISSUE-0037: CouchDB for Obsidian's LiveSync not yet reached from a real iPhone or iPad over the tailnet

Merged Dec 2026: CouchDB 3 is a catalog app (`./homelab install couchdb`) with Self-hosted LiveSync's settings (`config/couchdb/livesync.ini`, checked against LiveSync 1.0.54's `utils/couchdb/provision.ts`), its administrator from `.env`, and an HTTPS address on the tailnet only (`https://<TAILSCALE_HOST>:5984`; no proxy host, never public). Proven in CI: the tailnet route and no domain route (`TestCouchDBIsServedOnTheTailnet`, `TestTailnetOnlyAppsHaveNoDomainRoute`), and against a real Docker Engine a vault's database made, a note put in and read back after the wipe and move in, and after a rebuild from Duplicati's copy of its live files (`test/realdocker` `couchdb`). Not yet seen: Docker Desktop or OrbStack on the Mac, Tailscale Serve's certificate, and Obsidian on iOS.

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. `./homelab install couchdb --apply`, then `./homelab tailnet setup`. Expected: its table lists `https://<TAILSCALE_HOST>:5984  CouchDB`.
2. From another device on the tailnet (a laptop, or a terminal app on the iPad): `curl -s -o /dev/null -w "%{http_code}\n" https://<TAILSCALE_HOST>:5984/`. Expected: `401`.
3. On the Mac, in the homelab folder (the password goes to curl on its input, not its command line): `printf 'user = "admin:%s"\n' "$(grep '^COUCHDB_PASSWORD=' .env | cut -d= -f2-)" | curl -s -K - https://<TAILSCALE_HOST>:5984/`. Expected: `{"couchdb":"Welcome","version":"3.…`.
4. On the iPad, in Obsidian with Self-hosted LiveSync, connect a test vault to that address with the user and password from `.env`. Edit a note; it appears in the Mac's copy of the vault within about 10 seconds.

Paste the output of steps 1 to 3, and say whether step 4 happened.

---

## ISSUE-0036: The inbox's check of a download with Radarr and Sonarr not yet run against the real apps

Merged Dec 2026: before the inbox files a film or an episode, it asks Radarr or Sonarr what the file is (`GET /api/v3/parse`, then `/api/v3/movie/lookup` or `/api/v3/series/lookup` for one not in the app's list), with each key from the app's `config.xml` passed in the engine's environment (`RADARR_API_KEY`, `SONARR_API_KEY`). One the app reads otherwise, or doesn't know, waits under Needs a look with both readings; where the app rests or isn't there, the download is filed from its name. Endpoints and fields read from Radarr 7.1.1's and Sonarr 5.0's (develop) code. Proven in CI against a stub Radarr and Sonarr (`tools/media/tests/test_inbox.py` `InboxAsksTheArrApps`, `TestArrKeysByKind`, `TestSettings`). Not yet seen: the real apps' answers for real downloads.

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. `./homelab start radarr` and `./homelab start sonarr`. Pick a film in Radarr and a show in Sonarr.
2. In Terminal, make three stand-in downloads (a word of text each; nothing is filed into a library), old enough that the inbox takes them at once:
   `cd ~/Downloads && echo x > "<Film>.<a wrong year>.mkv" && echo x > Holiday.Clips.2019.mkv && echo x > "<Show>.S01E99.mkv" && touch -t 202601010000 *.mkv`
3. `./homelab media inbox --apply`. Expected, one line each: `Radarr says <Film> (<its year>), not <Film> (<the wrong year>)` (or `Radarr finds no film …` if no film of that title has that year), `Radarr finds no film Holiday Clips (2019)`, and `Sonarr finds no <Show> S01E99`. In Library, **Needs a look** lists the three with the same words.
4. **Leave it** on each (or delete the three files).
5. The next film or episode Radarr or Sonarr downloads shows in **What I did today** as filed, as before.

Paste the output of step 3, and say whether step 5 happened.

---

## ISSUE-0035: Audiobooks' match through Audiobookshelf not yet run against a real Audiobookshelf

Merged Dec 2026: `homelab media audiobooks match` keeps each unmatched book's metadata, asks Audiobookshelf's finder (Audible), applies a match only where title and author agree (`POST /api/items/{id}/match` with that ASIN, covers added only where none), lists the rest with why, and rescans; `homelab media audiobooks undo` puts the last match's books back (`PATCH /api/items/{id}/media`). Endpoints read from Audiobookshelf 2.38.0's code. Proven in CI against a stand-in Audiobookshelf (`tools/media/tests/test_audiobook_match.py`, `TestDescribeAudiobookMatch`, `TestEveryLibraryUndoIsHostOnly`). Not yet seen: a real Audiobookshelf's finder and Quick Match, and Undo leaving a book exactly as it was.

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. In Audiobookshelf, note one unmatched book's title, author, narrator and series (no ASIN under its details).
2. With Audiobookshelf running: `./homelab media audiobooks match`. Expected: `Matched <title>` lines, then the result line with `matched` and `waiting`. In Library › Audiobooks, *N books need a look* lists the rest, each with why.
3. In Audiobookshelf, the book from step 1 shows the matched details and an ASIN.
4. `./homelab media audiobooks undo` and answer `y`. Expected: `Put back N books`. The book from step 1 shows exactly what you noted, and no ASIN.
5. `./homelab stop audiobookshelf`, then `./homelab media audiobooks match`. Expected: `Audiobookshelf isn't answering at http://localhost:13378 … Nothing was changed.` Then `./homelab start audiobookshelf`.

Paste the output of steps 2, 4 and 5, and say whether steps 3 and 4 matched what you noted.

---

## ISSUE-0034: TV's missing episodes from Sonarr not yet compared with a real Sonarr

Merged Dec 2026: TV's scan asks a running Sonarr which episodes are missing (`/api/v3/wanted/missing`: monitored, no file, aired), with its key from Sonarr's `config.xml` passed in the engine's environment (`SONARR_API_KEY`), and reads the file names when Sonarr rests or isn't there. Proven in CI against a stub Sonarr (`tools/media/tests/test_video.py` `MissingFromSonarr`, `TestArrKeysByKind` (was `TestSonarrKeyForTV`), `TestSettings`). Not yet seen: a real Sonarr's answer, and its count matching Sonarr's own screen.

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. With Sonarr running: `./homelab media tv scan`. Expected: a line `Episodes missing  N, in M shows (from Sonarr)`, where N is the number of episodes Sonarr's **Wanted › Missing** lists (monitored only) that have already aired.
2. `./homelab stop sonarr`, then `./homelab media tv scan` again. Expected: `(from the file names)` on that line, or no line when no season has a gap. Then `./homelab start sonarr`.
3. In Library › TV, hover the ⓘ beside *… episodes are missing …*: *From Sonarr: monitored, aired, no file* after step 1.

Paste the two lines from steps 1 and 2, and the count from Sonarr's Wanted › Missing.

---

## ISSUE-0033: Syncthing over the tailnet not yet run with a real phone away from home

Merged Dec 2026: with Syncthing running, `homelab tailnet setup` passes TCP 22000 on the tailnet through to its container (`TCPForward` in `serve.json`, `internal/tailnet` `Forwards`), so a device on Tailscale syncs with the Mac at `tcp://homelab.<tailnet>.ts.net:22000` from anywhere. Proven in CI: the config decodes as Tailscale's own `ipn.ServeConfig` (v1.106.4) with no port both HTTPS and forwarded (`TestSyncthingSyncPortOnTheTailnet`, `TestForwardNeverSharesAWebPort`, `TestTailnetSetupPassesSyncthingsSyncPort`). Not yet seen: Tailscale Serve reaching the container by its service name, and a real device syncing over it.

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. With Syncthing running, `./homelab tailnet setup`: *On your tailnet* lists `tcp://homelab.<tailnet>.ts.net:22000  Syncthing devices`.
2. On the phone, in this Mac's device entry, Advanced › Addresses: `tcp://192.168.1.10:22000, tcp://homelab.<tailnet>.ts.net:22000, dynamic`.
3. Wi-Fi off, mobile data and Tailscale on: in the phone's Syncthing app, this Mac's entry says *Connected* at `homelab.<tailnet>.ts.net:22000` or a `100.x` address, not *relay*. A file added on the phone appears in the Mac's folder.

Paste step 1's table and a screenshot of step 3 back.

---

## ISSUE-0032: The Mac's app mirrored on another computer not yet run between two real computers

Merged Dec 3, 2026: Homelab Wizard on another computer pairs with the Mac (its Settings › Devices code) and shows the Mac's app, every call going to `homelab serve` and its changes streamed back (`app/mirror.go`). Proven in CI against the companion's real handler (`TestTheMirrorCallsTheMac`, `TestFinancesAreRefusedOverTheWiFi`, `TestTheServerRefusesWhatIsOnlyOnTheHost`) and in the preview (the *mirror* smokes). Not yet seen: Bonjour between two real computers (the Mac registers with its own `dns-sd`; the mirror browses with `hashicorp/mdns`), the tailnet search from a computer's own Tailscale, and the Wails window opening on the mirror's page after pairing.

Pairing over plain http on the Wi-Fi gives a mirror that only looks, as a phone: the mirror uses the https address the Mac's Bonjour names (`secure=`, the domain or the tailnet) when it answers from there.

**Verify:** on the second computer, open Homelab Wizard: *Open a homelab* lists the Mac (Same Wi-Fi, and Tailscale when it's on the tailnet). On the Mac, Settings › Devices, tick *Can make changes*, *Pair a phone*; type its code on the other computer: it opens on Home, the foot says *Mac mini · connected*, and Start or Stop on an app there changes it on the Mac.

---

## ISSUE-0029: The house couldn't reach AdGuard Home at the Mac's address, and nothing said so

Found on the owner's machine (Nov 30, 2026): with the devices pointed at the Mac (`192.168.1.10`) for DNS, nothing in the house could look anything up. `homelab adguard check` showed AdGuard Home answering at `127.0.0.1` and timing out at `192.168.1.10`; Home said nothing.

**What the owner's Mac showed:** OrbStack listening on `*:53` (TCP and UDP), `docker.expose_ports_to_lan: true`, the macOS firewall off, AdGuard's access lists empty, and AdGuard's log healthy and listening. A PC on the same network pinged the Mac and reached a plain listener on it (`nc -l 8765`), but not port 53, over TCP or UDP. Turning OrbStack on under Privacy & Security › Local Network, restarting OrbStack, and AdGuard's rate limit at 0 did not change it. **The cause is not known yet**: something between the home network and OrbStack's published port drops the traffic on this Mac.

**Why nothing said so:** the watchdog compared the home address with the one recorded the first time AdGuard Home answered there. It had never answered there, so nothing was recorded and nothing was compared.

**Fixed (Nov 30, 2026; `MERGED`, not `VERIFIED`):** with nothing recorded, AdGuard Home answering on the Mac and not at its home address is a problem of its own (`internal/dnsguard` `Problem`): Home, the watchdog and `homelab adguard check` say so, say to leave the devices on Automatic, name OrbStack's Local Network switch on OrbStack, and give the way round it, ad blocking on the tailnet. With ad blocking on the tailnet running it is no alarm. AdGuard Home's page says which address to give the devices, and never one that doesn't answer.

**Open:** the cause on the owner's Mac. **The way round it (the owner's yes, Nov 30):** `homelab adguard relay on` has the homelab answer DNS on the Mac's own address, as a plain program on the Mac, which the house already reaches, and pass each lookup to AdGuard Home on `127.0.0.1` (`internal/dnsrelay`, [AdGuard Home](<../services/network/AdGuard Home.md#the-dns-relay>)). `READY FOR MAC VERIFICATION` once merged: whether macOS lets the homelab take port 53 without an administrator, and asks *Allow it to find devices on your local network?* for it, is for the Mac to show.

**Verify:** `./homelab adguard check` (it **writes** a copy of AdGuard Home's settings beside them when they have changed, and changes nothing else) ends with *What to give the phones and computers*; AdGuard Home's page in the app shows *Your devices' DNS*.

**Narrowed (Dec 1, 2026, the owner's iPhone on home Wi-Fi, Tailscale off):** the home network does reach OrbStack's published web port: `https://passwords.example.com`, which leads to `192.168.1.10:443`, opened, as did Jellyfin at `192.168.1.10:8096` (a program on the Mac itself). Only port 53 is blocked from the house. **The relay can't help on a Mac yet:** macOS refused it port 53 at `192.168.1.10` (`listen udp 192.168.1.10:53: bind: permission denied`); a program that isn't an administrator may take a port below 1024 only on every address at once. The way round it now is Tailscale (ISSUE-0030).

**The relay no longer offered on a Mac (Dec 17, 2026; `MERGED` once merged, not `VERIFIED`):** Home, AdGuard Home's page, Settings, `homelab adguard check` and the watchdog's words point to the Mac's own Tailscale (`homelab adguard names tailnet`) instead; `homelab adguard relay on` refuses on a Mac and changes nothing. **Verify:** `./homelab adguard relay on` ends with *homelab adguard names tailnet* and exit 1; `./homelab adguard check | grep 'DNS relay'` says *not on a Mac*.

---

## ISSUE-0031: The iPad loses all internet while Tailscale is connected

Found at the owner's home (Dec 2, 2026): with Tailscale connected, the iPad opens the homelab's addresses and reaches the Mac over SSH, but nothing on the internet: Safari, other apps, on home Wi-Fi and on a phone's hotspot, with Tailscale's DNS on or off. With Tailscale off it works. The iPhone and the Windows PC, with the same tailnet settings, work.

**Ruled out:** the tailnet's DNS (one nameserver, the Mac's own Tailscale address `100.64.0.9`, which answers the PC; no split DNS beyond `ts.net`); exit nodes and subnet routes (none offered, none approved: `tailscale debug prefs`, `status --json` on the Mac); a leftover profile or VPN (the iPad's network settings reset, Tailscale reinstalled, the old device removed from the admin console; only Tailscale listed); iCloud Private Relay (off); versions (the same iPadOS and Tailscale versions as the working iPhone).

**Lead:** the iPad is signed in to a second Apple ID in the owner's family, whose Screen Time (greyed out on the iPad) is managed from the organizer's device; its web content filter can stop traffic while a VPN is active. Next: Web Content › Unrestricted Access from the organizer's iPhone; failing that, the Tailscale app's bug report to Tailscale support.

**Meanwhile:** Tailscale off on the iPad at home (the homelab's addresses still open there); on away from home only to reach the homelab.

---

## ISSUE-0030: Phones reached the homelab's Tailscale only through a relay, even at home

Found on the owner's machine (Dec 1, 2026): with the tailnet's DNS on the homelab's Tailscale container (`100.64.0.7`), `tailscale ping` from the container reached the iPhone only `via DERP(mia)`, a relay in Miami, at home on the same Wi-Fi and on mobile data, 90 to 340 ms a ping. The Tailscale app installed on the Mac itself reached the same iPhone on the same Wi-Fi directly (`via 192.168.1.23:41641`). `tailscale netcheck` on the Mac: UDP yes, `MappingVariesByDestIP: false`, no port mapping on the router. On mobile data both still go through the relay (the carrier's network, and nothing on the router opens a path).

**What the code allowed:** the tailnet's DNS, and with a domain AdGuard Home's `*.domain` rewrite, could only lead to the container's address or the home one. With the rewrite on `192.168.1.10`, the apps' names didn't open on mobile data at all once the phone's DNS was AdGuard Home's.

**Fixed (Dec 1, 2026; `MERGED` once merged, not `VERIFIED`):** the homelab reads the Mac's own Tailscale (`internal/tailnet` `HostCLI`, `cmd/homelab/hosttailnet.go`). AdGuard Home's page and `homelab adguard check` give its address for the tailnet's DNS when AdGuard Home listens on every address. `homelab adguard names tailnet` points the rewrite at it (`NAMES_ON_TAILNET`), domain setup and the watchdog keep it there, and `homelab doctor` warns when the Mac itself uses Tailscale's DNS. Set by hand on the owner's Mac the same evening, it worked at home and on mobile data.

**Verify:** in the homelab folder, `./homelab adguard names tailnet` (this one **changes** something: it points the apps' names at the Mac's Tailscale address, unless they are there already) says `AdGuard Home: *.example.com → <the Mac's Tailscale address> (unchanged)` with no warning about this machine's own DNS; `./homelab adguard check | tail -6` gives the same address under *Devices with Tailscale on*; `./homelab doctor | grep -i -E 'tailscale|home dns'` has no *uses Tailscale's DNS for itself* warning. On the phone, on mobile data, the passwords address opens and a news site has no ads.

---

## ISSUE-0028: AdGuard Home's one upstream dropped lookups (`unexpected EOF`)

Found on the owner's machine (Nov 29, 2026): AdGuard Home's log repeated `unexpected EOF` from `dns10.quad9.net`, and each one was a failed lookup somewhere in the house.

**What the code allowed:** a fresh AdGuard Home asks a single upstream (Quad9, its first-run default), one at a time. When that one connection drops, nothing else answers, and no check looked at AdGuard's own upstreams.

**Fixed (Nov 30, 2026; `MERGED`, not `VERIFIED`):**
- `homelab adguard setup` replaces AdGuard's first-run default with two providers over TLS (`tls://1dot1dot1dot1.cloudflare-dns.com`, `tls://dns.quad9.net`), asked in parallel, with bootstrap `1.1.1.1` and `9.9.9.9`; it keeps a copy of the settings first and never touches upstreams the household chose (`cmd/homelab/adguard.go`, `internal/domain/dns.go`).
- `homelab doctor` warns when AdGuard Home has one upstream, or logged five or more upstream failures (`unexpected EOF`, 502) in the last hour (`internal/dnsguard`, `cmd/homelab/dnsguard.go`).

**Verify:** `./homelab doctor` says nothing about AdGuard's upstream. If it warns *asks one upstream DNS server* and no upstream was chosen by hand, `./homelab adguard setup` gives it Cloudflare and Quad9 over TLS, asked in parallel (keeping a copy of the settings first).

**Verified on the Mac (Dec 11, 2026, v0.58.9, macOS 27.0.1 on Apple silicon with OrbStack; the owner's pasted output, over SSH):** `./homelab doctor` printed *✓ AdGuard Home asks 2 upstream DNS servers*, with no upstream warning.

---

## ISSUE-0027: Every device lost DNS when the Mac's address moved, while every check passed

Found on the owner's machine (Nov 29, 2026): every device in the house was pointed at the Mac's address for DNS (AdGuard Home), and working; then every device's DNS stopped at once.

**What the code allowed:** AdGuard Home's DNS is published on every address by default (`LAN_BIND_IP=0.0.0.0`), and the watchdog asked it at `127.0.0.1`. When the router hands the Mac another address (a DHCP lease that changed), AdGuard Home still answers on the Mac itself, so its check passed while every device asked an address that was no longer the Mac's. The watchdog then moved the `*.domain` rewrite to the new address (`followHome`) and said *the apps' names moved with this machine*, which read as all well. With `ADGUARD_DNS_BIND_IP` set, AdGuard Home couldn't publish at all after a restart, and only `homelab doctor` said so. The homelab never rewrites `AdGuardHome.yaml` itself (the first-run wizard, and the `*.domain` rewrite through AdGuard Home's own API, are all it does), but an update of its image can migrate the file and nothing kept a copy.

**Fixed (Nov 29, 2026; `MERGED`, not `VERIFIED`):**
- The watchdog asks AdGuard Home at the Mac's home-network address too, and records that address (and the Tailscale one) in `data/adguard-dns.json` the first time it answers there. A move is said, on Home across the top and in an alert: *Your Mac's network address changed from X to Y, so devices using AdGuard (X) lost DNS*, with the fix for good (a DHCP reservation for X). The record keeps X until `homelab adguard accept`. It also says so when AdGuard Home answers on the Mac but not at its address, and when it is published only on an address that left.
- A copy of `AdGuardHome.yaml` is kept (`conf/homelab-copies`, the last 10, 0600) whenever its DNS settings change, and before the homelab changes the rewrite; the change alerts with what changed. `homelab adguard restore --apply` puts the copy from before back.
- `homelab adguard check` prints it all, changing nothing.

**Verify:** `./homelab adguard check` prints the Mac's addresses, AdGuard Home's port 53 and its DNS settings, changing nothing, and says what moved. Then `./homelab watchdog | grep 'home dns'` prints `✓ home dns`, and `cat data/adguard-dns.json` names the address your devices use.

**Verified on the Mac (Dec 11, 2026, v0.58.9, macOS 27.0.1 on Apple silicon with OrbStack; the owner's pasted output, over SSH):** `./homelab adguard check` printed the Mac's home-network and Tailscale addresses, *its DNS is published on 0.0.0.0:53/tcp, 0.0.0.0:53/udp*, its `bind_hosts` and upstreams, a fresh lookup answering on 127.0.0.1:53 and at the home-network address, and *✓ nothing moved: the devices' address is this machine's*; the watchdog printed *✓ home dns*; and `data/adguard-dns.json` names the home-network address the devices use.

---

## ISSUE-0026: AdGuard Home's DNS could stop while its page answered, unnoticed

On Nov 28, 2026, AdGuard Home on the Mac stopped reaching its upstream (Quad9) for about 35 minutes. Its web page kept answering, which is all the watchdog checked, so nothing alerted or restarted it, and every device that used it lost the internet.

**Fixed (`MERGED`, not `VERIFIED`):** AdGuard Home's watchdog check is now its DNS: a fresh name under `example.com` that no cache holds (`internal/dnsprobe`). When AdGuard Home doesn't answer and public DNS (1.1.1.1, 9.9.9.9) does, the check fails and the watchdog restarts it on its second failing run; the agent asks every minute and runs the watchdog early, so the restart comes about 4 minutes in. With public DNS down too, it says *this machine's internet looks down* and doesn't restart. `AUTO_HEAL=false` turns the restart off.

**Verify:** `./homelab watchdog | grep adguard-home` prints `✓ adguard-home`. Then, at a quiet time (the house's DNS is down for about 5 minutes): in AdGuard Home, Settings › DNS settings, set the only upstream to `https://192.0.2.1/dns-query` (an address that never answers), Apply, and wait. Within about 5 minutes `./homelab history` (or the alert) says AdGuard Home was restarted for *not answering DNS*. Put your upstreams back and Apply.

**Progress (Dec 11, 2026, v0.58.9, the owner's pasted output):** the watchdog half matched: it printed *✓ adguard-home*. Still to do at home: the 5-minute outage test above (READY FOR MAC VERIFICATION).

---

## ISSUE-0025: A home-only app could stay on the internet, unnoticed

Found on the owner's machine (Nov 28, 2026): Vaultwarden and Paperless-ngx were reachable from the internet, though `domain status` listed them *home only*. Cloudflare's tunnel still had their public hostnames (`passwords`, `docs`) from before they were kept home only, and Set up the domain hadn't run since. The owner's `domain setup --apply` took them off; `dig @1.1.1.1` then gave the home record's private address for both.

**Why nothing noticed:** every screen said *home only* from the household's list, never from what the internet sees. And `homelab away off <app>` without `CLOUDFLARE_API_TOKEN` said *it isn't on the internet now* without being able to change, or read, the tunnel.

**Fixed (Nov 28, 2026; `MERGED`, not `VERIFIED`):** each home-only app's name is now checked as the internet sees it, through Cloudflare's public resolver (1.1.1.1), so no Cloudflare token is needed. A public address means it is reachable from outside.
- **The watchdog:** a failing check, *home only (Vaultwarden)*, alerts every run it stays so.
- **`homelab doctor`:** a problem, with what to do.
- **`homelab domain status`:** warns beside its *home only* line.
- **`homelab away off` without the token:** says the name still answers from the internet, instead of the claim.

A name that can't be looked up (no network) gives no verdict, rather than a pass (`internal/domain/exposed.go`, `cmd/homelab/away.go`).

**Verify on the Mac (READY FOR MAC VERIFICATION):** `./homelab doctor` shows no *answers from the internet* line, and `./homelab domain status` shows *home only: Vaultwarden, Paperless-ngx* with no warning under it. Paste both back.

**Verified on the Mac (Dec 11, 2026, v0.58.9, macOS 27.0.1 on Apple silicon with OrbStack; the owner's pasted output, over SSH):** `./homelab doctor` has no *answers from the internet* line; `./homelab domain status` printed *public apps: none (TUNNEL_TOKEN is empty)* and *home only: Vaultwarden, ntfy, Navidrome, Feishin, Audiobookshelf, Calibre-Web, Komga, Immich*, with no warning under it.

---

## ISSUE-0001: Custom proxy image not yet built on the Mac

The image in `dockerfiles/npm-crowdsec` follows CrowdSec's OpenResty reference build, but has not been built and run on Apple Silicon yet.

**Verify:**

1. `./homelab up` builds it; `./homelab logs nginx-proxy-manager` shows no Lua errors.
2. `./homelab compose crowdsec exec crowdsec cscli bouncers list` shows `nginx_proxy_manager` with a recent last pull.
3. Home › Protection says bans are enforced, and the ban test in [Runbooks](<Runbooks.md>) returns 403.

**Progress (October 2026):** on Linux, the nightly workflow's `proxy` job builds this image and runs it with CrowdSec: the bouncer is registered and pulling (`cscli bouncers list`, and the watchdog's check), and a banned address gets 403 through the proxy until the ban is lifted. Still to verify: the build and run on Apple Silicon.

**If it fails:** the proxy still serves traffic with the bouncer off (empty `CROWDSEC_BOUNCER_KEY`). Detection keeps working; only enforcement is missing. A bouncer that worked and then stopped (stale or revoked, often after CrowdSec restarted) is a different case: Protection's **Fix** (`./homelab fix`) reconnects it.

---

## ISSUE-0002: Client addresses for LAN requests through OrbStack

Requests from other LAN devices reach the proxy through OrbStack's port forwarding. Whether the proxy logs the device's real address or OrbStack's gateway address is to be confirmed.

**Impact:** low. CrowdSec never bans private addresses (its default whitelist), so LAN devices cannot be locked out either way. Tunnel traffic carries the visitor's address in `CF-Connecting-IP`, which the proxy uses.

**Verify:** open any app from a phone on Wi-Fi, then look at the address in the newest access log line:

```bash
./homelab compose nginx-proxy-manager exec nginx-proxy-manager sh -c 'tail -n 1 /data/logs/proxy-host-*_access.log'
```

---

## ISSUE-0003: Duplicati writing into the Proton Drive folder

Proton Drive on macOS stores its folder under `~/Library/CloudStorage` (a File Provider folder). Duplicati writes there through OrbStack's file sharing. This combination is to be verified.

**Verify:** run the Homelab Secrets job, confirm the files appear in the Proton Drive web app, then restore one file to `/staging/restore`.

**If it fails:** point `BACKUP_DESTINATION` at a plain local folder and use the Proton Drive app's folder sync, or use Duplicati's own remote destination.

**Progress (Nov 27, 2026, the reliability reset; `MERGED`, not `VERIFIED`):** three failure modes found by reading the code are now handled.
- **Placeholders:** Proton Drive keeps synced files online only until a Mac program reads them, and Duplicati reads the backup from inside Docker's Linux machine. `homelab rebuild` and `homelab restore-test --auto` now read every placeholder (macOS's `SF_DATALESS`) through the Mac first, a file at a time, each within 5 minutes. They say how many they fetched, and stop with *open its app, let it finish syncing* if the drive doesn't hand one over (`internal/backup/hydrate.go`).
- **The folder gone:** if `BACKUP_DESTINATION` isn't there (Proton Drive not running, a drive unplugged), the nightly backup now fails and alerts (`duplicati.Preflight`; SRE audit H6).
- **A drive's empty folder:** if the photos' folder is empty while its backup holds files, the nightly backup fails and alerts rather than letting Duplicati record every photo deleted (H5).

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. `./homelab backup --apply`: it ends with no *is not there* or *is empty or missing* line.
2. Duplicati's UI › Homelab Secrets › **Run now**. Then confirm the newest `duplicati-*.dlist.zip.aes` in the Proton Drive web app.
3. In Finder, right-click the backup folder › **Remove Download**, then `./homelab restore-test --auto`. It should say *downloaded N file(s) of …* and then pass.
4. Paste both outputs back.

Phase 4's live runner (`scripts/verify-mac-live.sh`) does steps 1 and 3 in a temporary folder. With `--cloud` (`homelab doctor --live --cloud`) it also writes a small Duplicati backup into the Proton Drive folder itself, in a `homelab-verify-…` folder of its own, fetches its placeholders back, restores it from its files alone, and removes that folder (READY FOR MAC VERIFICATION).

**Verified on the Mac (Dec 11, 2026, v0.58.9, macOS 27.0.1 on Apple silicon with OrbStack; the owner's pasted output, over SSH):** `./homelab duplicati jobs` lists all eight jobs *ok* with no error; the Proton Drive folder (`~/Library/CloudStorage/ProtonDrive-…-folder/Homelab Backups`) holds a new `duplicati-*.dlist.zip.aes` in `databases`, `secrets`, `appdata` and `photos` for each night from Dec 9 to Dec 11; the Proton Drive app on the owner's phone shows this morning's `databases/duplicati-20261211T090000Z.dlist.zip.aes`, so it reached Proton's cloud; and `./homelab doctor --live --cloud` (17 passed, 0 failed) passed its Proton Drive round trip: a backup written into the Proton Drive folder, its placeholders fetched back, and restored from its files alone.

---

## ISSUE-0004: Domain automation not yet run against the live services

Only with a domain; Home mode does not use it. `./homelab domain setup` is tested against fakes of the Nginx Proxy Manager, AdGuard Home, and Cloudflare APIs.

**Verify:** run `./homelab domain setup --dry-run`, then for real, and check each proxy host, the AdGuard rewrite, the tunnel's public hostnames, and the CNAME records in Cloudflare.

**Progress (October 2026):** the nightly workflow's `domain` job runs `domain setup example.test --dns adguard --ip 127.0.0.1 --no-tunnel` against the real Nginx Proxy Manager (the homelab's own image) and AdGuard Home. It reads each proxy host and the `*.example.test` rewrite back through their APIs, asks AdGuard's DNS for ntfy's name, and gets ntfy's health through the proxy by that name. Still to verify: everything through Cloudflare (the certificate, the tunnel's public hostnames, the CNAME records), which needs a real account.

**Your own records are left alone (December 2026):** Set up the domain used to write over any CNAME with an app's name, one made by hand too. Now only records commented *managed by homelab* are changed or removed; another is left, out of the tunnel, and named in a warning (`internal/domain/dns.go`). Tests keep a zone's MX, SPF, DKIM, DMARC and Proton records byte for byte through every change (`internal/domain/zone_test.go`).

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. In Cloudflare › DNS › Records, choose Export and keep the file. Then `./homelab domain setup --apply`: it should end with *Cloudflare Tunnel: N public hostname(s)*, with a *left as it is* line only for a name you made by hand.
2. Export again and compare the two files: every MX and TXT line, and every CNAME without *managed by homelab*, should be the same in both.
3. `./homelab doctor`: no *home only* line should fail.

---

## ISSUE-0005: Scheduled jobs not yet run under launchd

**Verify:** after `./homelab schedule install`, log out and back in, then check `./homelab schedule status` and the logs in `scripts/logs`. The next morning, confirm a new dump in `recovery-staging/databases`.

**Progress (Nov 27, 2026, the reliability reset; `MERGED`, not `VERIFIED`):** the job's environment under launchd was traced. launchd gives a job only the `PATH` its plist names. That `PATH` had OrbStack's and Homebrew's folders but not Docker Desktop's: its per-user install keeps `docker` and the credential helper every pull asks (`docker-credential-desktop`) in `~/.docker/bin`. So under Docker Desktop, the nightly update's pulls would fail with *executable file not found*. `JobPath` and the docker lookup now include `~/.docker/bin` and the app's own `Contents/Resources/bin`. An agent started from an older plist adds them itself, so no reinstall is needed (`cmd/homelab/agent.go`, `mergePath`).

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. `./homelab schedule install --apply`, then `plutil -lint ~/Library/LaunchAgents/com.homelab.agent.plist`: it should print *OK*.
2. Log out and back in, then `./homelab schedule status`: `com.homelab.agent` should read *installed*, and `tail -n 20 scripts/logs/agent.log` should show no *not found*.
3. The next morning, `ls -t recovery-staging/databases/*/ | head`: today's dumps should be there.

Phase 4's live runner checks steps 1 and 2 and the job's `PATH`.

**Verified on the Mac (Dec 11, 2026, v0.58.9, macOS 27.0.1 on Apple silicon with OrbStack; the owner's pasted output, over SSH):** `plutil -lint` printed *…/com.homelab.agent.plist: OK*; `./homelab schedule status` printed *com.homelab.agent always installed*; the last lines of `scripts/logs/agent.log` have no *not found*; `ls -lt recovery-staging/databases/*/` shows a dump every night at 03:30 and 04:00 from Dec 8 to Dec 11; and the live check printed *PASS The scheduled agent (launchd): the plist parses, only you can change it, it runs, and its PATH finds …/.orbstack/bin/docker*.

---

## ISSUE-0006: No alert when OrbStack itself is down

The watchdog notices that OrbStack is down, but ntfy runs inside OrbStack, so the alert cannot be delivered. The failure is written to `scripts/logs/watchdog.log`.

**Fix (0.3.0):** the watchdog pings `HEARTBEAT_URL` (healthchecks.io) every run, and `/fail` when something is down; the outside monitor alerts when the pings stop ([Monitoring](<Monitoring.md>)). **Verify:** set it up, then quit OrbStack and wait for the alert.

---

## ISSUE-0007: Nothing starts after a restart until someone logs in

FileVault prevents automatic login. OrbStack and the jobs run in the login session.

**Mitigation:** install macOS updates by hand, then log in straight away. The startup job brings the baseline back.

**Feasibility of starting without a login (Nov 27, 2026, the reliability reset):** not safely possible with today's runtime. OrbStack and Docker Desktop are the logged-in person's apps: macOS starts them only in a login session. A LaunchDaemon, which runs at boot before anyone logs in, cannot start them, and with FileVault on the disk is not even unlocked until someone types the password. The routes, safest first:
1. **Planned restarts (macOS updates):** `sudo fdesetup authrestart` unlocks FileVault once, and the Mac logs in by itself. The owner's own step, nothing to install.
2. **Power cuts:** *Start up automatically after a power failure* (`sudo pmset autorestart 1`) turns the Mac on again. It then waits at FileVault's screen, and the heartbeat (ISSUE-0006) is what tells the owner.
3. **Fully unattended:** FileVault off plus automatic login. That trades disk encryption for uptime: the owner's security choice, never made by the homelab.
4. **Not built:** a root runtime (Colima or Lima as a LaunchDaemon). It changes the runtime and the file permissions under every app, a project of its own, not a reliability fix.

**What changed:** `homelab doctor` on a Mac now has *After a restart*, in plain English: whether FileVault stops a restart, whether it logs in by itself, whether it turns on again after a power cut, and how the owner hears it is waiting (`internal/bootcheck`).

**On the Mac (Dec 11, 2026, v0.58.10):** `./homelab doctor` printed *✓ After a power cut, it runs on its battery* (#1196: a laptop rides out a power cut on its battery, so *Start up automatically after a power failure* is not needed). `./homelab tailnet setup` with a domain set printed that the apps keep their addresses, and all five app URL settings stayed blank (#1195). The rest of *After a restart* is still to compare with System Settings.

**Verify on the Mac (READY FOR MAC VERIFICATION):** run `./homelab doctor` and paste its *After a restart* section. Its lines should match System Settings › Privacy & Security › FileVault, Users & Groups › Automatically log in, and Energy › Start up automatically after a power failure.

---

## ISSUE-0008: With a domain, each device's DNS is set by hand

Home mode (the default) is not affected: devices find the apps through Tailscale. With a domain, many ISP gateways cannot hand out a custom DNS server, so devices that do not use 192.168.1.10 cannot resolve `*.example.com` on the LAN; public apps still work through Cloudflare. On the Mac itself, Setup › **This Mac finds its apps by name** (`./homelab domain resolver --apply`) covers it, also with a VPN on.

---

## ISSUE-0009: MoneyMatter runs Intel-only images under Rosetta

The first start takes several minutes (the health checks allow 300 seconds). The images are pinned and left out of the nightly updates.

**Native option:** the frontend and backend build for arm64 from MoneyMatter's own Dockerfiles at the pinned commit; [its note](<../services/finance/MoneyMatter.md>) has the two build commands and the three settings that switch to them (and back). The exchange-rate service stays on Intel because its source is not public. Not yet tried on the Mac. The lasting fix is upstream publishing multi-arch images, which its release workflow already anticipates.

---

## ISSUE-0010: Immich machine learning runs on the CPU

Containers on macOS have no GPU. The first face and smart-search indexing of a large library takes hours; afterwards new photos are processed quickly.

---

## ISSUE-0011: Alerts reach the phone only on the home network

Applies with a domain; in Home mode the phone reaches ntfy over Tailscale. ntfy was LAN-only: its publishers (Duplicati, Uptime Kuma, the watchdog) use anonymous write grants, which must not be reachable from the internet. Away from home the phone cannot fetch messages.

**Fix (0.3.0):** `./homelab notify setup` gives the publishers an access token and removes the anonymous grants; ntfy is marked public, and `domain setup` publishes it only once the token exists. **Verify:** after `notify setup`, the token in Uptime Kuma and Duplicati, and `domain setup`, send `./homelab notify test` with the phone on mobile data.

---

## ISSUE-0012: Linux host profile not yet run on the Steam Machine

The Linux profile (Docker Engine, systemd user units) is tested only with fakes in CI. On SteamOS, whose root filesystem is read-only, Docker runs in the home folder as the user (`homelab runtime install`, [Host](<Host.md#steamos>)). That route was run on a Linux machine in October 2026: the downloads and their checksums, the administrator's script, Docker 29.9.2 started as an ordinary user, and Compose publishing port 80 without root; Docker's setup tool making the user service was not (no systemd for the user there).

**Verify:** on the Steam Machine, Setup › **Set up Docker for me** (or `homelab runtime install --apply`), a reboot, and `docker info` shows *rootless*; then `./homelab doctor`, `./homelab up`, then `./homelab schedule install`, `loginctl enable-linger $USER`, a reboot, and `./homelab schedule status`. MoneyMatter's Intel-only images run natively on x86, so ISSUE-0009 does not apply there.

**Also check, from the October 2026 changes that could not be run here:** as a normal user (not root), `./homelab plan adguard-home nginx-proxy-manager` keeps ports 53, 80, and 443 (only a real holder moves them); on a desktop with systemd-resolved, a new `.env` sets `ADGUARD_DNS_BIND_IP` to the machine's address and AdGuard Home starts; `doctor` reads GNOME's *Automatic suspend*; Setup's backup step offers an external drive mounted in `/media/<you>`; and Status's **Start** for a stopped Jellyfin asks for the password and starts `jellyfin.service`.

**Also check, the native feel:** in KDE's System Settings › Colors & Themes, an accent other than the default blue: the app's links, buttons, and selected sidebar item take it (after Setup › **Check again**, or reopening the app). On GNOME 47 or later, the same with Settings › Appearance › Style › Accent colour.

**Also check, KDE's look:** in desktop mode on the Steam Machine, the app looks like Plasma's own apps (System Settings, Dolphin): Noto Sans, bordered buttons, and the selected sidebar item tinted blue with a blue edge, on Breeze and Breeze Dark.

---

## ISSUE-0013: Windows host profile not yet run on the Windows PC

The Windows profile (Docker Desktop, Task Scheduler, `homelab.cmd`) is tested only with fakes and a cross-compile in CI. Expected rough edge: bind mounts from Windows folders into containers are slower than from WSL 2.

The app is a GUI program, so each command it starts (docker for Status every few seconds, git, the CLI) would get a console window of its own; they start hidden instead. The one background job, the agent (it starts the apps, keeps the PC awake on power, runs the watchdog every 15 minutes and the nightly backup), starts at sign-in from the user's Run key (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, value `homelab-agent`) through `homelab-run.exe` (installed beside the CLI, and built by `homelab.cmd`), a windowless program, so signing in shows no window; without `homelab-run.exe` it is a script in the Startup folder. Installing it removes the separate Task Scheduler jobs older versions made.

**Verify:** on the Windows PC, `homelab.cmd doctor`, `homelab.cmd up`, `homelab.cmd schedule install`, sign out and back in, then `homelab.cmd schedule status` (the agent *runs at sign-in*) and the logs. Task Manager › Startup apps lists `homelab-agent`, signing in opens no window, and Task Scheduler has no Homelab folder left from an older version.

**Also check, from the October 2026 changes:** `doctor` reads the power plan's *Sleep after* (with no console window flashing from the app); Setup's backup step offers OneDrive and the other drive letters, and leaves out Google Drive's own drive; with a domain, **This PC finds its apps by name** shows in the app and its button asks for approval once; Status's **Start** for a stopped Jellyfin starts the `JellyfinServer` service or its tray app; and an account outside `docker-users` gets the group hint, not "Docker Desktop is not running".

**Also check, the native feel:** with an accent other than blue in Settings › Personalization › Colors, the app's links, buttons, and the selected sidebar item take it on light and on dark (after **Check again** on Setup, or reopening the app).

**Also check, high contrast:** Settings › Accessibility › Contrast themes › *Night sky*, Apply: the selected screen is outlined, buttons have borders, links are the theme's link colour, and Status's dots and Setup's bars still show.

---

## ISSUE-0014: Release builds not yet opened on a Mac, a Windows PC, or SteamOS

`release.yml` runs green without secrets and builds, for each platform, the app with its tray and the `homelab` CLI: the macOS universal DMG (signed ad hoc), the Windows installer (x64 and ARM64) and portable zips, the Linux .deb, .rpm, Arch package, and tarball, and an AppImage for SteamOS. The AppImage carries WebKitGTK; each run starts it with the system's copy moved away and checks the window comes up on its own (a screenshot is kept with the run).

Still unproven: opening each on its real machine (step 2 of [Testing](<Testing.md>) for the Mac), and signing, notarization, and the signed installer rebuild, which run once the secrets are added (docs/Releasing.md). The AppImage is built on Ubuntu 22.04, so it needs that release's glibc (2.35) or newer: `ldd --version` on the Steam Machine shows its own.

**Verify:** on the Mac, the DMG as in Testing step 2. On the Steam Machine (desktop mode), download the AppImage, `chmod +x Homelab-Wizard-x86_64.AppImage`, open it, check Settings › This machine shows the machine and the tray icon appears; with the homelab folder chosen, **Install the jobs** and confirm `systemctl --user list-timers` points at `bin/homelab` in the folder. On a Windows PC, run the installer and check `homelab.exe` sits beside the app in its folder.

**Progress (October 2026):** every run of `release.yml` now opens what it built on that system's runner, and keeps a screenshot: the DMG mounted, the app dragged to Applications and started (macOS 15); the installer run silently and the app started with its window, the CLI beside it (Windows Server 2022); the AppImage started without the system's WebKitGTK (Ubuntu 22.04). Still to verify: each on a real machine, with a person's account and screen, and the signed builds.

---

## ISSUE-0015: App wiring and the menu bar item not yet run against real apps

`homelab wire` is tested against fake Prowlarr and Sonarr APIs only; the field names it fills come from each app's own templates, but a version that renames one fails that link with a clear message. The macOS menu bar helper (Objective-C for hiding its Dock icon) has not been compiled yet; the release workflow is the first place it builds.

**Verify:** install `@arr` and qBittorrent with "Connect the apps for me", set `QBITTORRENT_PASSWORD`, run `homelab wire --apply` again, and check Prowlarr › Settings › Apps and Sonarr › Settings › Download Clients. On each machine, check the menu bar or tray item appears once, its links open, and Back up now writes a new dump.

**Progress (October 2026):** the nightly workflow's `wire` job runs `homelab wire --apply` against the real Prowlarr, Sonarr, Radarr, Lidarr, and FlareSolverr: Prowlarr's own API then lists Sonarr, Radarr, and Lidarr as applications at their container addresses and FlareSolverr as its indexer proxy, and a second run finds each link already made. Still to verify: qBittorrent as each app's download client (it waits for Gluetun's VPN key, which needs an account), the menu bar or tray item on each machine.

**Progress (Nov 27, 2026, the reliability reset; `MERGED`, not `VERIFIED`):** the live path was traced. `wire` reaches each app at the address its port is published on: `localhost`, or `BIND_IP` when that names one address. It reads each app's own API key from its settings folder. A key file the app's container wrote as another account (root, mode 0600, as under Docker Engine) used to say *open it once, then try again*, which never helps. It now says the file belongs to another account and gives the `chown` that fixes it (`internal/wiring/keptkey.go`).

**Verify on the Mac (READY FOR MAC VERIFICATION):** with Prowlarr and Sonarr running, `./homelab wire` shows the plan and `./homelab wire --apply` makes the links. Prowlarr › Settings › Apps should list Sonarr, and a second `./homelab wire --apply` should say each link is already made. Phase 4's live runner does the read-only half: each app's key is readable, and its API answers at its address. Paste its output back.

**On the Mac (Dec 11–12, 2026, `VERIFIED` for the wiring):** on Dec 11 (v0.58.10) every link of `./homelab wire --apply` read ✓ (already), but SABnzbd's Usenet server, which has no `USENET_*` settings yet: the owner decides about Usenet later, and until then Sonarr and Radarr wait 60 minutes for Usenet before taking a torrent. On Dec 12 (v0.59.3, with #1198), SABnzbd as the download client for Sonarr, Radarr and Lidarr, and Sonarr's 60-minute wait, all read ✓ (already), with no key rewritten: a saved key the apps show as `********` is now checked with the app's own test, not set again each run. Still to verify: the menu bar item (it appears once, its links open, Back up now writes a new dump).

---

## ISSUE-0016: Duplicati jobs, restores, and repairs through its API not yet run against the real image

`homelab duplicati setup` creates jobs (`POST /api/v1/backups`), runs and repairs them, and sets the alert URL as a default option (`PATCH /api/v1/serversettings`). `restore-test --auto` restores a sample, and Backups reads each job's next run from the proposed schedule in `/api/v1/serverstate`. All of this was written against Duplicati's current source and tested against fakes. The image is pinned (`DUPLICATI_VERSION`, `v2.4.1.1_stable_2026-11-25-ls320` since Nov 28, SRE audit M7), so the nightly update can't change Duplicati's API under the jobs; a newer one is chosen by hand. A refused request fails with Duplicati's own message. Each job is created whole or not at all, and running the step again creates only the jobs still missing.

**Verify:** Setup › **Create the backup jobs**: Duplicati's UI lists the jobs with the right sources, the `/destination/<folder>` targets, AES, and smart retention; Settings › Default options shows `send-http-url`; the first runs finish (Backups › Off-site jobs), and each job shows "next in N hours" matching Duplicati's own *Next scheduled task*. Then Backups › **Test a restore** passes and its tile says how long it took.

**Progress (October 2026):** the nightly run against real Docker (`lscr.io/linuxserver/duplicati:latest`) now does most of this. It gives Duplicati a backup folder and runs `duplicati setup --apply`, then reads each job back through Duplicati's own API: its sources, its `/destination/<folder>` target, AES, smart retention, and its schedule. It checks that `send-http-url` is a default option once the alert token exists, and that Backups (`homelab duplicati jobs`) knows each job's next run. Once Homelab AppData's first run finishes, `restore-test --auto` restores a sample and passes. After the move, the run plays a new machine: the jobs are taken out of Duplicati (their backups stay), `duplicati setup --apply` makes them again and rebuilds each one's database from its backup, and Homelab AppData then backs up into its old folder without an error. Beside it, the nightly `rebuild` job runs every job into a folder, wipes the homelab, and restores each one from its backup files alone with Duplicati's own command line (`homelab rebuild`), then makes the jobs again from their backups. Still to verify: the same on the Mac with Proton Drive (ISSUE-0003).

**Progress (Nov 27, 2026, the reliability reset; `MERGED`, not `VERIFIED`):** a blind restore is checked further. Each PostgreSQL dump `rebuild` loads must load cleanly: psql's output is read, since it exits 0 after errors (SRE audit H1). A cloud drive's placeholders are fetched before Duplicati reads the folder (ISSUE-0003).

**Verify on the Mac (READY FOR MAC VERIFICATION):** Phase 4's live runner rebuilds into a temporary folder from a fresh backup, with nothing of the household's touched. Paste its output back. **Proven against real Docker (Nov 28, Linux):** the live check's database and Duplicati rows pass against real PostgreSQL 17 and the real `linuxserver/duplicati` image, a dump loaded through the checked loader and a backup restored from its files alone. The nightly workflow's `live` job runs them every night; the Mac run confirms the same with OrbStack.

**Verified on the Mac (Dec 11, 2026, v0.58.9, macOS 27.0.1 on Apple silicon with OrbStack; the owner's pasted output, over SSH):** `./homelab doctor --live --cloud` (17 passed, 0 failed) printed PASS for *A database dumped and restored* (PostgreSQL 18), *A database put back after a schema change*, *Immich's database dumped and restored*, and *Duplicati: a blind restore*.

---

## ISSUE-0017: Updates from the app not yet run on the Mac

**Update now** (the line at the top of the window) moves the homelab files forward, then on a Mac downloads the newest Homelab Wizard (the latest build, or the newest `v*` release with `UPDATE_CHANNEL=stable`), checks it against GitHub's SHA-256 checksum, replaces the running app, and opens it again. For a git checkout, the update check runs `git fetch` as the user, with prompts turned off (`GIT_TERMINAL_PROMPT=0`, `ssh -o BatchMode=yes`), and moving forward is a fast-forward to the newest release tag whose build provenance names the commit it points at, followed by `up`. An app opened from Finder relies on the macOS SSH agent (or the keychain) for the GitHub key; without it the check says GitHub could not be reached and uses the last fetch. A folder the app made (**Set it up for me**) moves forward from the files inside the newer app instead.

**Verify:** within 15 minutes of a build of a merged change (or on bringing the window forward), the line at the top says the update is ready, with no **Check again**; **Update now** brings the files in and runs `up`, then replaces the app and opens the new one, which says *Updated to …*; the menu bar's *Update to …* goes away. When only the app is behind, **Update now** does the app alone. With a build from the release workflow, the version row shows `build <commit>`.

**Progress (Nov 27, 2026, the reliability reset; `MERGED`, not `VERIFIED`):** the swap was traced end to end. It keeps the old app until the new one is in place, holds the new build to the installed one's signer, takes the quarantine off, and restarts the agent; no change was needed there. What a waiting update brings is shown on the line: each change merged since the build you run, one plain sentence each, from `selfupdate.Notes`, with *What's new* listing them all. The apps' own updates gained one fix (SRE audit follow-up): an update stops an app to copy its data, and when the new image then could not start (a port taken, a dependency unwell), the app stayed stopped, with no earlier image any rollback knew of. It now goes straight back on the image it ran, with its data from just before, and its updates are held (`backAfterFailedUp`). Rollbacks also now check what they put back (H1 to H3 in `docs/SRE-Audit-2026-11.md`).

**Verify on the Mac (READY FOR MAC VERIFICATION):**
1. After the next merge to main, wait up to 15 minutes, or bring the window forward. The line at the top should say an update is ready, with one plain sentence per change under *What's new*.
2. Click **Update now**. The app should reopen and say *Updated to …*, and Settings › This Mac should show the new version.
3. Run `./homelab update ntfy`, then `./homelab rollback ntfy --apply`. It should end with *runs the image from before*, and `./homelab status` should show ntfy running.

Paste the outputs of steps 2 and 3 back.

---

## ISSUE-0018: Disk space readings not yet compared on the Mac

Settings › This Mac › Storage, `homelab doctor`, and the watchdog read free space with `statfs`, as `df` does: the space free right now. Finder's *Available* also counts purgeable space (caches and iCloud copies macOS deletes when room is needed), so on the Mac the homelab's number can be lower than Finder's, and a disk could read low while Finder still shows room. That errs on the side of warning early. On Windows the reading comes from `GetDiskFreeSpaceEx`. Disks are grouped by device, so folders on the Mac's disk (the homelab folder, the Proton Drive folder) share one line, and the media drive gets its own.

**Verify:** Settings › This Mac › Storage shows two lines, the Mac's disk and the media drive, with free space matching `df -h ~ /Volumes/Media`. With the drive unplugged, its line goes away instead of showing the Mac's disk under its name.

**Progress (Nov 27, 2026, the reliability reset; `MERGED`, not `VERIFIED`):** a disk-full runway. The watchdog keeps each disk's free space once a day (`data/disk-history.json`, 60 days) and fits a line through the last three weeks. If that line reaches full within 14 days, an alert says it in words: which disk, how fast it fills, and roughly when it is full. `homelab doctor` and the live check say so from 30 days. A disk already under its threshold keeps its own alert, so it is not warned twice.

**Verify on the Mac (READY FOR MAC VERIFICATION):** after a week of the watchdog running, `./homelab doctor --live` lists each disk under *Disk space* with its free space (compare `df -h ~ /Volumes/Media`) and, once it has enough days, how many days it has at the rate it fills.

**Verified on the Mac (Dec 11, 2026, v0.58.9, macOS 27.0.1 on Apple silicon with OrbStack; the owner's pasted output, over SSH):** the live check printed *Disk space: homelab folder… 74 GB free of 494 GB (14%); not filling* and *photos, media, downloads 78 GB free of 1.0 TB (7%); full in about 748 days at the rate it fills*; `df -h` shows 69Gi and 73Gi available, which are the same 74 GB and 78 GB.

---

## ISSUE-0019: A cloud drive's own quota cannot be read

The watchdog, `doctor`, and Settings › This Mac › Storage read the free space on the disk that holds `BACKUP_DESTINATION`. A cloud drive's folder (Proton Drive, iCloud Drive, and the like) sits on the Mac's own disk, and the account's storage limit is not visible from the Mac, so a full cloud account is not warned about ahead of time. The off-site jobs then fail, and the watchdog alerts once a job fails or has not succeeded for a week.

**Mitigation:** check the space left in the cloud drive's own app or website now and then (the monthly checks in [Monitoring](<Monitoring.md#daily-and-weekly-checks>)).

---

## ISSUE-0020: Vaultwarden web vault shows a black screen in LibreWolf

In LibreWolf, Vaultwarden's web vault can load as a black screen. The server and the Bitwarden apps are not affected.

**Workaround:** open the web vault in Safari or another browser.

---

## ISSUE-0021: Installing and updating the app on Windows and Linux not yet run everywhere

`install.sh` was run on Ubuntu 24.04: it installed the .deb with apt, and with `HOMELAB_APPIMAGE=1` put the AppImage in `~/Applications`. The self-update code (`Stage` and `Swap`, run from a test harness) replaced an AppImage with the live release's. The silent installer runs on the Windows runner in every `release.yml` run (ISSUE-0014's progress). Still unproven: `install.ps1` on Windows (the agent and tray stopped and started again around the installer), the portable zip's update, a package update through pkexec, and the .rpm and Arch package paths.

Found on a Windows PC (October 2026): updating went round in a loop (the app closed, opened again, still the old version), because SmartScreen or Smart App Control blocked the unsigned installer the update ran as an administrator. Since then the update unpacks the new files with Windows' own PowerShell, as an administrator only when the app is in Program Files, and a build that does not go in place says why when the app opens again instead of offering the same update. Each attempt's steps are in `%LOCALAPPDATA%\Homelab Wizard\update.log`. A PC already in the loop needs this build installed by hand once ([Upgrading](<Upgrading.md>)).

**Verify:** on Windows, run `irm https://raw.githubusercontent.com/Snooper42/homelab-wizard/main/install.ps1 | iex`; the app opens, and after the next change to main the line's **Update now** brings the new build (one approval prompt for Program Files, and no SmartScreen), with the tray item and `homelab-agent` running again after, and `update.log` ending with `done` (Testing W21, W22). On Fedora or Arch, `install.sh`, then the same update from the line (pkexec asks for the password).

---

<!-- Lane B (Library, Finances): add an issue just below this one. -->

## ISSUE-0329: *Play without Decypharr*, not yet turned on at the real homelab

**What it is:** `homelab links stream`, typed at the computer. Turned on, the homelab runs its own player beside Decypharr, with an address at home and on the tailnet, never on the internet. No link uses it yet, so nothing plays differently. It is off in every homelab, and no install or update turns it on. The app shows a row for it on Decypharr's page only while it is on, and there it can only be turned off.

**Not known until it is tried:** whether the containers' proxy reaches a program that listens on the Mac itself alone, as OrbStack is expected to let it. If it doesn't, the command says so and it goes off again by itself, with nothing else changed. Checked with stand-ins, never the real ones.

Nor whether Nginx Proxy Manager keeps the player's addresses out of its logs, as it is told to: one is all it takes to play that film. The same lines did so in a plain nginx. This is looked at before the player is turned on for use.

**One film at a time:** once it is on, `homelab links stream --move "part of a title"` gives it one title's link, and `--back` returns it to Decypharr. Either changes the link only after the film has opened where it is to go. The checks that sign Decypharr's links again leave the player's alone, and a new domain moves both kinds. Checked with stand-ins too. If the record of the way back is lost, `--back` finds it again in Decypharr's own link files, and leaves the film as it is when it can't be sure which file it was. Decypharr's page has both, as **Try one film**, at the computer and on a phone that may make changes.

**All of them:** once one title has gone by hand, `homelab links stream --move-all` gives it the rest: ten links first, then nothing for a day, then ten at a time, every half hour at most and only while nothing plays. One that doesn't open there is put aside and tried again a day later; three new ones in a row, or one of the first ten a day on, and it stops by itself and alerts you once. `--stop` ends it, and `--back-all` gives every link back to Decypharr at once, the record of the way back lost or not. A link that can't go stays with Decypharr and is counted. Checked with stand-ins too.

**Leave it off for now.** ISSUE-0326 comes first: how each player does with TorBox. The steps for this one are written here once that is known.

---

## ISSUE-0328: After a new domain or tailnet name, links kept the old address

**What was wrong:** a link holds the whole address it plays from. With a new address, Decypharr writes only the links in its own folder again. One in the library followed only while it was the same file as Decypharr's, so a copy, one signed again by the homelab, and one whose release Decypharr had let go stayed at the old address and would no longer play. Found by reading Decypharr 2.7.2's source (`pkg/strm/reconcile.go`), not seen on a real homelab.

**Now:** once Connect apps has given Decypharr its new address, the homelab opens a film there, then gives each link in the library that address and has Jellyfin read it again. Only the address changes, never the release, the file or the signature. It moves only its own links: those with Decypharr's signature, or at an earlier address of the homelab's. Any other stays, also when nothing answers there, and is no longer signed either. Activity says how many of each, and *Test everything* what is still waited for. If no film opens at the new address, or the drive is away, nothing is written, an alert says so after an hour, and it is tried again.

**To put it back:** set the earlier domain or tailnet name again and connect apps. The links go back the same way.

There is nothing to run on the Mac for this: it happens only with a new address.

---

## ISSUE-0327: *Ready to watch* alerts, not yet seen on the real homelab

**What it is:** once a film or show you asked for is in Jellyfin, an alert says so, on each device that has alerts on. It was checked against stand-ins for Seerr and Jellyfin, never the real ones.

**Not known until it is tried:** how long after a download ends Jellyfin has read it, and whether the alert arrives on the iPhone and opens Library there.

**To check, once new requests are fine again:**

1. On the iPhone's Homelab Wizard: *Settings › Alerts*. *Notifications* and *Ready to watch* are both on.
2. Ask for one film in *Library › Requests*, one that isn't in the library. Close the app.
3. When the alert *Ready to watch* comes, open Infuse or Jellyfin and play the film.
4. Tap the alert.

**Expected:** one alert with the film's name, usually within ten minutes of it showing as *Arrived*. The film plays. The tap opens *Library*. No second alert for it comes later.

**To undo it:** if you don't want the film, delete it in Radarr with its files.

**Receipt:** `ISSUE-0327: alert came yes/no, about ___ minutes after Arrived; film played yes/no; tap opened Library yes/no; a second alert yes/no`

---

## ISSUE-0326: Playing a title without Decypharr, not yet tried with TorBox or a player

**What it is:** `homelab links play` plays one title of the library from TorBox by itself, for as long as it runs. No link, app or setting changes, and Decypharr goes on as it is. It is there to see how each player does before anything is switched to it. Tried with stand-ins only.

**What the address gives away:** never the TorBox key, nor TorBox's own address. It is signed with a secret made for that run, so it opens nothing once the command ends. With `--on` it answers only on this computer's Tailscale address, never on the home network or the internet.

**On the Mac**, with a film that plays now, once for each player: VLC on the Mac, and Infuse on the iPhone:

1. In Terminal, with a part of the film's title:

   ```sh
   ./homelab links play "part of a title"
   ```

   For the iPhone, with Tailscale on both, and this Mac's Tailscale address in place of 100.x.y.z:

   ```sh
   ./homelab links play --on 100.x.y.z "part of a title"
   ```

2. Open the address it prints: VLC › File › Open Network; on the iPhone, Safari, then Share › Infuse.
3. Play a minute, jump to the middle, then near the end, then back. Pause for two minutes, and go on.
4. In Terminal, press Control-C.

**Expect:** each jump plays within a few seconds, it goes on after the pause, and at the end Terminal says *Connections at once, at most:* and a number under 16. The address no longer opens.

Paste back the line it prints at the end, and leave out the film's title and the address.

**Receipt:** `ISSUE-0326: VLC jumps yes/no, after the pause yes/no, connections ___; Infuse jumps yes/no, after the pause yes/no, connections ___; anything else it said: ___`

---

## ISSUE-0378: Requests › Coming up, not yet seen on the real homelab

**What it is:** Library's Requests page lists the next 14 days from Sonarr's and Radarr's own calendars, read at most once an hour while the page is open. One that rests isn't woken: what it said last stays. It only reads, so it can be checked while new requests are on hold. Tried with stand-ins.

**Verify,** on the iPhone, with Sonarr and Radarr running:

1. Library › Requests, down to *Coming up*. If it isn't there, wait ten seconds.
2. Compare it with *Calendar* in Sonarr and in Radarr.

**Expect:** the same episodes and films, each on the same day, and episodes at the same time. Left out: what is in the library already, what isn't monitored, cinema dates, and a film that has a row of its own on the page.

**Receipt:** `ISSUE-0378: same as Sonarr yes/no; same as Radarr yes/no; on another day: ___`

---

## ISSUE-0325: Requests › Missing episodes, not yet used on the real homelab

**What it is:** Library's Requests page lists the shows with episodes that have aired and aren't in the library. It is read from what *Best versions* keeps, so it needs that on. *Look now* and *Look for all* have *Best versions* look sooner. Tried with stand-ins.

**Not yet:** what is found is fetched, so it waits until the hold on new requests is lifted.

**First:** *Look for all* can fetch a lot. Check the free space, and pick a moment when five minutes of downloads is fine.

**Verify** after that, on the iPhone:

1. Library › Requests, down to *Missing episodes*. Press a show you know, and compare it with the same show in Sonarr.
2. Press *Look now*, and look again after two minutes.
3. Press *Look for all*. After five minutes, press *Stop…*, then *Stop*.

**Expect:**

1. The same seasons, and as many episodes, as Sonarr shows missing among those that aired. A season already under *Waiting for a copy* isn't repeated.
2. It says *Looking*, and then *On the way*, or why not and when it is looked for again.
3. *2 of …* or *3 of … looked for*; then the list goes, and *Look for all* is back.

**Receipt:** `ISSUE-0325: same as Sonarr yes/no; Look now said ___; Look for all reached ___ in 5 minutes; stopped yes/no`

---

## ISSUE-0324: Requests › Add a list, not yet used on the real homelab

**What it is:** *Add a list…* on Library's Requests page asks for the best films or shows of some years and a genre, one at a time. The lists come from TMDB, through Seerr: the best average score with at least 300 votes for a film, 200 for a show. Tried with a stand-in that follows Seerr's source of Dec 31, 2026.

**Not yet:** it requests up to five real films, so it waits until the hold on new requests is lifted.

**Verify** after that, on the iPhone, with room on the drive:

1. Library › Requests › *Add a list…*. Choose *Films*, *Top 50* and a decade, and look through the list.
2. Untick all but five you want, and press *Request 5 films*. Close the page.
3. After five minutes, open it again. Press *Pause*, wait three minutes, then press *Resume*.
4. Press *Stop…*, then *Stop*.

**Expect:**

1. The films are ones you'd expect, and none is in your library already.
2. The list is on the page, with *0 of 5 requested* or *1 of 5 requested*.
3. Two or three are requested by then, and are in the parts under it. While it's paused, the number stays.
4. The list goes. Those already requested stay.

**Receipt:** `ISSUE-0324: good list yes/no; any already in the library yes/no; after 5 minutes ___ of 5; paused held yes/no; stopped yes/no`

---

## ISSUE-0323: Library › Requests, not yet used on the real homelab or a real iPhone

**What it is:** a page to ask for films and shows, and to see where each stands. It works through Seerr, and stops Radarr or Sonarr looking for one you remove. Tried with stand-ins that follow the three apps' source of Dec 31, 2026, and in Chromium at an iPhone's size: not in Safari.

**Verify**, once the update is in, on the iPhone:

1. Open Homelab Wizard, then Library › Requests.
2. Search for a film that isn't out yet and press *Request*. When it says *Requested*, close the page at once and open it again. (One that is found at once is on its way, and can't be removed.)
3. Open Requests on the Mac too, and press the film there.
4. Press *Remove request*, and look the film up in Radarr.

**Expect:**

1. What you asked for before is there, by name, with pictures. Pressing the search field doesn't zoom the page in.
2. The film is there once.
3. It is there within a few seconds, with your iPhone's name.
4. It goes from both. Radarr still lists it, no longer monitored, and nothing was deleted.

**Receipt:** `ISSUE-0323: earlier requests shown yes/no; there after closing yes/no; on the Mac in ___ s; removed yes/no, unmonitored in Radarr yes/no; zoomed in yes/no`

---

## ISSUE-0322: A book asked for could be downloaded again after Library filed it

**What was wrong:** Library moves a book out of ChaptarrNG's folder, so ChaptarrNG thinks it's missing. homelab told it to stop looking only within a day of the book being taken, so a longer time with the computer off left it wanted for good; and each wake had it look for every missing book at once, with no limit. Found in the code.

**What changed:** it is told up to 30 days after, once for each time a book is taken, and not for one asked for again since. Missing books are looked for as Lidarr's albums are: ten a day, only with room, none fetched in the last 30 days unless that failed. What ChaptarrNG takes by itself from its search sites' newest isn't counted. Tried with stand-ins, which follow ChaptarrNG's source of Dec 31, 2026.

**On the Mac**, a day after the update: in ChaptarrNG, a book that came lately is no longer monitored, and Activity › History shows it grabbed once.

ChaptarrNG is asked each minute only whether a book came, and for its whole history once an hour. Whether the real one answers that is told by this, run twice, five minutes apart, with ChaptarrNG running and no new book:

```sh
grep books_read ~/Homelab/data/requests.json
```

**Expect:** the same time both times, unless an hour has passed since it.

**Receipt:** `ISSUE-0322: the book is monitored yes/no; grabbed ___ times; books_read the same yes/no`

---

## ISSUE-0321: Films and TV could fill the drive as whole files, though they come as links

**What was wrong:** with Decypharr first and qBittorrent second, Sonarr and Radarr send a release to qBittorrent when Decypharr doesn't answer, and Usenet to SABnzbd always: whole files. They refuse one that leaves too little room, but judge each alone. Found in the code; not shown to be what filled the owner's drive on Dec 30.

**What changed:** each minute homelab holds those two back in Sonarr and Radarr, with a tag of its own (*homelab-whole-files*), while there is less than 100 GB over the minimum and what qBittorrent still has to fetch, or the setting is off. What is already downloading goes on. Many sent within the same minute can still go over. Tried with stand-ins only: neither app is pinned to a version, and the stand-in follows their source of Dec 31, 2026.

**On the Mac**, a few minutes after the update:

1. Settings › Library › Downloads has *Whole files when there's no link*, on.
2. With less than about 150 GB free: Sonarr › Settings › Download Clients: qBittorrent has the tag *homelab-whole-files*, Decypharr has none.
3. Ask for a film: it comes as before, as a link.

**Receipt:** `ISSUE-0321: ___ GB free; tag on qBittorrent yes/no; on Decypharr yes/no; a film came as a link yes/no`

---

## ISSUE-0320: A full drive had good downloads deleted and their releases refused for good

**What was wrong:** qBittorrent stops a download in error when it can't write it. The stall rescue took that for a broken release after 6 hours: it deleted what had come, marked the release bad and had another fetched, which stopped the same way. Found in the code, not seen on the owner's Mac.

**What changed:** with no room, or the drive away or read-only, a stopped download is left as it is, and so is what Decypharr couldn't finish. With room again, qBittorrent is told to go on with it, once a day at most. The release is blamed only if it stops again while others come in. Tried with stand-ins only, not with a real qBittorrent.

**On the Mac**, only if the drive ever fills: the downloads that stopped are still in qBittorrent, and go on once there is room, unless a finished one there says its files are missing: that one is put right first.

**Receipt:** `ISSUE-0320: still there with the drive full yes/no; went on by themselves yes/no`

---

## ISSUE-0319: The download apps rested with episodes still missing, and forgot what was tried

Seen on the owner's Mac on 0.80. Sonarr and Radarr went to rest 90 minutes after the last request, whatever was still missing, and each rest cleared Best versions' record of it, so every wake began again from the first look. A title whose best three copies TorBox refused never got to the others.

They now stay up while something missing can still be found, for about an hour of looks at a title nobody has, and the record is kept through a rest (`data/links-best.json`). Tried with stand-ins only.

**On the Mac**, the morning after the update:

1. Library › TV › Best versions › Show… lists what is missing also while the apps rest, each with when it is looked for again.
2. Home › Analytics › Memory: the download apps are at rest once nothing new was found for an hour or two, even with something in that list.

**Receipt:** `ISSUE-0319: listed while they rest yes/no; at rest in the morning yes/no; arrived overnight: ___`

---

## ISSUE-0318: Decypharr's links are checked before they play, not yet seen on the real homelab

homelab turns this on by itself, on a homelab that already has links too. It first makes sure every link in the library, and Jellyfin's own copy of it, is ready, and waits while something plays, the drive is away or a link can't be read. It then plays a link to see that it works; if one doesn't, it turns it back, says so, and tries again the next day. A new install has it from the start. Tried with stand-ins only.

**On the Mac**, a day after the update:

1. `homelab mac-check`: the line *ISSUE-0318* says *protected: yes*. If it says no, it says why: paste that line. The library being on an external exFAT drive is the part no test here could try.
2. A film and an episode play in Infuse as before.

**Receipt:** `ISSUE-0318: protected yes/no, why: ___; the drive is exFAT yes/no; a film plays yes/no; an episode plays yes/no`

---

---

## Resolved

### ISSUE-0022: A rollback brings back the image, not the data the newer version changed

Found by the nightly run against real Docker (October 2026). `homelab rollback` (and the watchdog's automatic rollback of an update that leaves an app unwell) starts the image the app ran before its update, on the data as it is now. An app that changes its own data when a newer version starts (a database schema moved on) can then refuse it: ntfy 2.11 rolled back from 2.34 stopped with "unexpected schema version: version 17 is higher than current version 13" and restarted in a loop. The update dumps the app's databases first, but the rollback does not put them back, and not every file an app migrates is dumped (ntfy's message cache is not).

**Workaround:** restore the dump the update took (`recovery-staging/databases/<app>`, the newest before the update's time) as [Disaster Recovery](<Disaster Recovery.md>) describes for that app, or update again (`homelab updates release <app>`, then `homelab update <app>`).

**Progress (October 2026):** `homelab update` now stops each app whose image changed, copies its folders and named volumes and keeps its dumps (`recovery-staging/before-update`), then starts the new image; `homelab rollback` sets today's data aside and puts that copy back with the earlier image. The watchdog's rollback puts the copy back by itself only when the app was never well after the update; otherwise it keeps today's data and its alert names `homelab rollback <app> --data`. Resolved: the nightly updates are run by the agent (`homelab update --all --nightly`), so they are copied too, and Watchtower is gone. The nightly run now proves it across a schema change: it starts on ntfy v2.25.0 (its cache database at schema 15, its users at 8), which refuses the newer ntfy's migrated databases; after the update to the newest (17 and 9), both `homelab rollback` and the watchdog put it back on v2.25.0 with its data from before, and its tokens from then still publish and read.

**Fix (decided in [ADR-0020](<Decisions.md#adr-0020-a-rollback-puts-back-the-apps-data-with-its-image>), October 2026; [Roadmap](<Roadmap.md#10-stable>)):** before an update, keep a copy of the app's data folders and named volumes as well as its dumps, and have the rollback put that copy back with the older image. Large data (photo libraries, media) stays where it is; the apps that keep those (Immich) keep their schema in the database, which the dump covers. `homelab update` and `homelab rollback` do this since 0.13.0 (Progress, above), and since Watchtower went the nightly updates are `homelab update --all --nightly`, so they do it too.

**Resolved (after 0.14.0):** every update, the nightly ones included, copies the app's data first, and a rollback puts it back.

### ISSUE-0023: Nextcloud's default port is the phone companion's

`NEXTCLOUD_PORT` defaulted to 8099, the port the phone companion (`homelab serve`) always listens on, so Nextcloud could take it while the companion was not running.

**Fixed (October 2026):** the install plan never hands a container the fixed port of an app that runs on the machine itself (the phone companion's 8099, Jellyfin's 8096), whether or not that app runs now; a `.env` that still says 8099 gets Nextcloud moved to a free port, and says why. A new `.env` starts Nextcloud on 8089. Jellyfin in a container still takes 8096, the port it stands in for.

---

## ISSUE-0024: The homelab's own records in `data/` were not in the off-site backup

Duplicati's jobs read `data/appdata`, not the files beside it in `data/`: the household (`people.json` and the welcome pages), the paired phones (`phones.json`), the apps' single sign-on settings (`data/sso`), the update history, Setup's ticked steps, and the savings history. A rebuild from the backups lost them.

**Fixed (October 2026):** the nightly backup copies `data/*.json`, `data/people`, and `data/sso` into `recovery-staging/secrets/data`, which the encrypted Homelab Secrets job takes off-site with `.env`. A restore puts them back with `.env` ([Disaster Recovery](<Disaster Recovery.md#scenario-full-mac-rebuild>), step 3).
