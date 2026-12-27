# Releasing

`.github/workflows/release.yml` builds the desktop app and the CLI for macOS, Windows, and Linux, signs what it has certificates for, and drafts a GitHub release for each `v*` tag. Every change to main that touches the app or the engine also publishes a numbered release with the builds for every system as the latest build (Releases › Latest).

**The pace until 1.0 (the owner, Dec 3, 2026):** every build of main stays a release of its own, as this page describes, until 1.0. Cutting versions by hand ([From 1.0](#from-10-versions-cut-by-hand)) waits until then.

## Version numbers

Every build of main is a release of its own, numbered one more than the newest release: `0.17.0`, `0.17.1`, … `0.17.10`, then `0.18.0` by itself, and so on (the release workflow's `version` job, `internal/tools/nextversion`; the owner's call of November 2026, after builds numbered by their commits reached 0.16.41). `VERSION` is the floor: a newer minor or major there makes the next build that, and a re-run of a released commit keeps its number. Before 0.17.0, a build's patch was the commits since `VERSION` changed. Versions carry no `-beta` from 0.11.0 on (October 2026, the owner's call); 0.9.0-beta to 0.10.0-beta kept it. Nothing needs committing for a build to get its number. A push that changes none of the built paths (docs alone) builds nothing, so the numbers can skip.

## A new minor or major version

Each minor after its `.10` starts by itself; set one by hand only to jump ahead (a big change, or `1.0.0`).

1. Set `VERSION` (`0.12.0`, `1.0.0`) and move the `[Unreleased]` notes in `CHANGELOG.md` under a new `## [0.12.0] - <date>` heading (leave the two marker comments at the top of each `[Unreleased]` section, where each lane adds its next line), with a bold one-line summary of the version.
2. Push to main. That build is `v0.12.0`, which the stable channel moves to, and its release notes are that version's section of the CHANGELOG; the builds after it are `v0.12.1` to `v0.12.10`, then `v0.13.0`.
3. If this version changed the shape of a file the homelab folder keeps (`.env`, `data/*.json`, `scripts/logs/*.json`), add its folder to the upgrade set once it is tagged: `testdata/upgrades/make.sh v0.12.0`, then commit `testdata/upgrades/v0.12.0`. `TestEachReleasesFolderUpgrades` then opens it with every later build.

## Release notes

`CHANGELOG.md` is the patch notes: each version's **New**, **Improved**, and **Fixed**, one plain line each (CONTRIBUTING.md says how to write one). The `publish` job makes each build's notes from it: the version's own section for the first build of a version, then the CHANGELOG entries the release before didn't have (each commit's first line when a build added none). The app shows them before an update.

### Cutting the sections

New lines go under `[Unreleased]`, and a version's section is cut afterwards, a minor version at a time, once its builds are done (its `.10`): `## [0.46.0] - <the date v0.46.0 was built>`, a bold line saying which builds it covers, when, and its first headlines, then its **New**, **Improved** and **Fixed**. An entry goes to the minor of the first release whose commit contains the commit that last changed its line (`git blame` on `CHANGELOG.md`, then the first `v*` tag on main at or after that commit). Entries keep their wording and their order. Under `[Unreleased]` stay the two marker comments, the lines no release contains yet, the lines of the minor still being built, and the line just below each marker: another open pull request adds its line there, and with that line unchanged on both sides it merges cleanly. Moving an entry changes neither the notes of the next build (the `publish` job lists only entries the release before didn't have) nor what the app shows before an update (`internal/upgrade`'s notes skip entries the installed CHANGELOG already has). A pull request that changes only `CHANGELOG.md` skips CI's long checks, so a cut is quick to merge.

The releases page keeps every version, newest first, each titled by its version alone ("0.36.4") with its date and notes, its tag on its commit. A milestone's release starts its notes with its name in bold (0.2.0 **The first install**, 0.3.0 The desktop app, 0.4.0 Windows and Linux, 0.9.0 beta, 0.11.0 Backups and restore, 0.16.0 Finances, 0.17.7 Library, 0.25.0 The web page and phones, 0.48.1 The reliability work, 0.54.0 One section at a time). Builds stay: nothing removes an old release. Only the newest builds and the milestones from 0.11.0 on have files; the others were restored as notes in December 2026, after the history rewrite, and the stable channel skips a release without files. A workflow's token may not create a tag on a commit whose `.github/workflows` differ from main's.

A tag made with your own login (`gh release create`, `git push --tags`) starts a tag build of that commit, as a tag pushed by hand does. GitHub starts no workflow for a push of more than three tags at once, and a release made for a tag that doesn't exist yet makes that tag on main's newest commit, so push the tags first. For a notes-only release of an old commit, cancel those runs in Actions: one that finishes attaches its build to the release, and the stable channel would then offer that old build.

A tag pushed by hand (`git tag v0.10.0 && git push origin v0.10.0`) still builds a draft release with checksums and build provenance, to check for "unsigned" notes and publish yourself.

To get the files without a release (for testing the pipeline), run the workflow by hand: Actions › Release › Run workflow. It builds the Mac app unless you pick **all** (or Windows or Linux) under *Which builds to make*, and the files stay attached to the run for 3 days; a tagged build keeps them 14 days, and the release keeps its own copies.

If a run fails with *Artifact storage quota has been hit*, older runs' files fill the account's storage: run Actions › **Clean up artifacts** (it keeps the newest run's files and deletes the rest), wait for GitHub to recount (up to 12 hours), and run the release again.

## The latest build

Every push to main that changes more than Go tests in `app/`, `web/`, `cmd/`, `internal/`, `go.mod`, `go.sum`, `package-lock.json`, `VERSION`, or the workflow runs the `macos`, `windows`, and `linux` jobs, then the `publish` job makes the numbered release (titled "0.14.3", tag `v0.14.3` on that commit, with its release notes from the CHANGELOG) the repository's Latest, with every build that worked (the Mac build must; a failed Windows or Linux build is left out until the next push). A newer push cancels a build still running. The same files also replace the `nightly` pre-release ("0.14.3 for older apps"), which apps from before numbered releases look for; their next update brings a build that follows the numbered releases.

Each build carries where it came from: `-ldflags` set `main.version`, `main.commit`, and `main.repo` for the app, and `Commit` and `Repo` in `internal/tray` for the menu bar item (the CLI gets `main.version`). The app's update (`internal/selfupdate`, **Update now** on the line at the top of the window) reads the newest build for the update channel (the Latest release on `testing`, the newest `vX.Y.0` release with builds on `stable`), compares its commit with the running build's, downloads the file for how it was installed (the Mac's DMG, the Windows portable zip for the PC's processor, whether the app came from the installer or the zip, with the installer only for a release that has no zip; the AppImage; or the .deb, .rpm, or Arch package), checks it against the SHA-256 digest GitHub records for the asset (and stops if they differ), swaps itself for the new build, and reopens. On Windows a hidden PowerShell script puts the zip's files in place once the app has quit, as an administrator (one approval) only where the account cannot write the folder (Program Files), so SmartScreen and Smart App Control, which blocked the unsigned installer, are not in the way. Each attempt's steps go in `update.log` in the user's cache folder; a build that did not go in place says why when the app opens on the old one, with the release page, and the same update is not offered again. A homelab folder the app made then follows by itself (`homelab upgrade`, *Finishing the update…*), on every system. The app looks every 15 minutes and when its window comes forward; with the window closed, the menu bar item looks on the same schedule and says *Update to …*.

## What gets built

| Platform | Files | Signing |
|---|---|---|
| macOS | `Homelab-Wizard-macOS.dmg` (Apple Silicon and Intel, without Library's own Python; the app beside a shortcut to Applications), `Homelab-Wizard-macOS-Apple-Silicon.dmg` and `Homelab-Wizard-macOS-Intel.dmg` (one processor each, with Library's own Python in it: what `install.sh` and the app's updates fetch), `homelab-darwin-arm64.zip`, `homelab-darwin-amd64.zip` | Developer ID, hardened runtime, notarized; the DMG is stapled |
| Windows | `Homelab-Wizard-Windows-Setup.exe` (NSIS installer for x64 and ARM64 PCs: the app, the `homelab.exe` CLI, and `homelab-run.exe`, which starts the scheduled jobs without a console window, each built for the PC's processor), `Homelab-Wizard-Windows-portable.zip` and `Homelab-Wizard-Windows-ARM64-portable.zip` (the same three files, no installer), `homelab-windows-amd64.exe`, `homelab-windows-arm64.exe` | Authenticode with `signtool`; the installer is rebuilt around the signed files, then signed |
| Linux | `homelab-wizard_<version>_amd64.deb` (Ubuntu 22.04+, Debian 12+), `homelab-wizard-<version>-1.x86_64.rpm` (Fedora), `homelab-wizard-<version>-1-x86_64.pkg.tar.zst` (Arch), `Homelab-Wizard-x86_64.AppImage` (SteamOS, or any system without WebKitGTK), `homelab-wizard-linux-amd64.tar.gz`, `homelab-linux-amd64`, `homelab-linux-arm64` | none; see below |
| All | `SHA256SUMS`, build provenance | `gh attestation verify <file> --repo Snooper42/homelab-wizard` proves a file came from this workflow (the step is skipped if the repository is ever private again; GitHub doesn't store attestations for private personal repositories) |

## Opening an unsigned build

Until the Developer ID secrets are in place, the Mac app is signed ad hoc (or with your own certificate: [A lasting signature for free](#a-lasting-signature-for-free)), which macOS blocks for downloads. After dragging it to Applications, clear the download flag once:

```sh
xattr -dr com.apple.quarantine "/Applications/Homelab Wizard.app"
```

(Or open it, then System Settings › Privacy & Security › Open Anyway.) The app carries its own `homelab` CLI in `Contents/Helpers`, used for Setup's buttons when Go is not installed; with Go, the repository's `./homelab` is used so it always matches the checkout.

## Secrets

Add these in the repository's Settings › Secrets and variables › Actions. Never paste them into a chat, an issue, or a mockup. Missing secrets mean unsigned files, not a failed run.

| Secret | What it is |
|---|---|
| `MACOS_CERT_P12` | Your "Developer ID Application" certificate and key, exported from Keychain Access as .p12, then `base64 -i cert.p12 \| pbcopy` |
| `MACOS_CERT_PASSWORD` | The .p12 export password |
| `MACOS_SIGN_IDENTITY` | The certificate's name, e.g. `Developer ID Application: Your Name (TEAMID)` |
| `APPLE_ID`, `APPLE_TEAM_ID` | The Apple Developer account and its team ID (for notarization) |
| `APPLE_APP_PASSWORD` | An app-specific password from account.apple.com |
| `WINDOWS_CERT_PFX`, `WINDOWS_CERT_PASSWORD` | A code-signing certificate as base64 .pfx, and its password |

macOS signing with a Developer ID needs the Apple Developer Program. Without it, a certificate of your own does most of the job for free (below).

### A lasting signature for free

A build signed ad hoc gets a new signature each time, so macOS takes every update for a new app: it asks again to read the drives, and the agent waits for approval at login (*Looks after the homelab: Stopped*). A self-signed certificate is the same signer on every build, so what you allowed stays allowed. It's made once. In Terminal on the Mac:

```sh
bash <(curl -fsSL https://raw.githubusercontent.com/Snooper42/homelab-wizard/main/scripts/signing-cert.sh)
```

It makes the certificate and saves it as three Actions secrets: `MACOS_CERT_P12`, `MACOS_CERT_PASSWORD` and `MACOS_SIGN_IDENTITY`. With `gh` signed in it does that by itself; without, it opens GitHub's page three times, with the value to paste on the clipboard. The key is never shown, and no copy stays on the Mac. Leave `APPLE_ID` unset: the release then signs with your certificate, without the hardened runtime or a timestamp, and skips notarizing. Don't run it again: an installed copy takes only updates by the same signer, so with a new certificate every copy refuses its updates and has to be installed again by hand. The script stops when there is a certificate already; `--replace` goes on.

The first update signed this way asks once more (the signer changed); every update after keeps what you allowed. macOS still stops the app the first time it's downloaded (Open Anyway, as above), since only a Developer ID removes that. The self-updater keeps a Developer ID's team from build to build; a self-signed build has no team, so it takes updates as before. On Windows, code-signing certificates issued since mid-2023 keep their key on hardware or in a cloud signing service, so most cannot be exported as .pfx. With one of those, replace the "Sign the app" step with the provider's signing tool (for example Microsoft's cloud signing service and its GitHub action). The Microsoft Store is the other route: the Store signs MSIX packages itself, so no certificate is needed, but the MSIX package is not built yet.

Linux packages are not signed; the checksums and build provenance cover them.

## Each platform's build

| | macOS | Windows | Linux packages | AppImage |
|---|---|---|---|---|
| Built on | macOS 15, universal (runs on macOS 14 and later: `dmg-smoke.sh` checks each program's floor) | Windows Server 2022 | Ubuntu 22.04 (its glibc is the oldest supported) | Ubuntu 22.04 |
| Web view | WKWebView (the system's) | WebView2 (the installer fetches it when missing) | WebKitGTK 4.1, a package dependency | WebKitGTK 4.1 inside the file |
| The `homelab` CLI | `Contents/Helpers/homelab` | `homelab.exe` beside the app, with `homelab-run.exe` for windowless jobs | `/usr/bin/homelab` | inside the file |
| The homelab files (`homelab-kit.tar.gz`, for **Set it up for me** and updates without git) | `Contents/Resources/` | beside the app | `/usr/share/homelab-wizard/` | inside the file |
| Menu bar or tray | inside the app itself, which macOS starts at login; without its login item, a helper in the bundle (`Contents/Helpers/homelab-tray`) | the app started with `--tray` | the app started with `--tray` (needs a status-notifier tray: KDE, or GNOME's AppIndicator extension) | the AppImage started with `--tray` |
| Start at login (Settings › This Mac) | a LaunchAgent | the user's Run key | `~/.config/autostart` | `~/.config/autostart`, starting the AppImage file |
| Install | drag to Applications | run the installer, or unzip the portable folder | `sudo apt install ./….deb`, `sudo dnf install ./….rpm`, or `sudo pacman -U ./….pkg.tar.zst` | `chmod +x`, then open it |

The app uses its own CLI for Setup's buttons when Go is not installed; with Go, the folder's `./homelab` is used so it always matches the checkout. When the scheduled jobs are installed from an AppImage (mounted only while it runs) or from a Mac app that was not moved out of the download folder, the CLI is copied to `bin/homelab` in the homelab folder first, so the jobs keep working when the app is closed.

The Linux packages and the AppImage carry AppStream metadata (`app/packaging/io.github.snooper42.HomelabWizard.metainfo.xml`), so Discover, GNOME Software, and AppImage managers show the app's name and summary. The AppImage holds WebKitGTK and its helper processes; `app/packaging/appimage.sh` builds it, pointing the library at the bundled helpers. Each release run starts it with the system's WebKitGTK moved away (`app/packaging/appimage-smoke.sh`) and fails unless the app comes up on its own copy; the run keeps a screenshot as the `linux-appimage-screenshot` artifact.

## Where the version lives

One number, written everywhere by the release build, so nothing is bumped by hand:

| Where | How it gets the number |
|---|---|
| The release's tag (`v0.49.0`) | The workflow makes it |
| The desktop app (Settings › This Mac) and its installer | `-X main.version=…` at build time, and `app/wails.json`'s `productVersion`, set by the workflow before the build |
| The `homelab` CLI (`homelab version`) | `-X main.version=…` at build time |
| The iPhone and iPad app (Settings › About) | The newest release tag in the checkout (`apple-client/scripts/app-version.sh`) |
| `VERSION` | The floor the numbers count up from. Raised by hand only for a new minor or major line |

### How the app picks up a version

The desktop app's updater installs the repository's **Latest** release when it was built from a different commit than the installed app (`internal/selfupdate`, `Release.Newer`). It doesn't compare version numbers. So a published version reaches every household's app however it's numbered, and a merge that publishes nothing changes nothing for them.

Three other things do read the numbers, which is why versions only ever go up:
- the iPhone and iPad app's version (the newest tag);
- the next number the workflow picks (`internal/tools/nextversion`, one more than the newest tag);
- the upgrade tests, which keep a homelab folder for some releases (`testdata/upgrades/<tag>`).

## From 1.0: versions cut by hand

> [!IMPORTANT]
> **Not in effect until 1.0** (the owner, Dec 3, 2026). Until then every merge to main that touches the app publishes a numbered release, as [above](#version-numbers).

### The rules

1. **Merging a pull request never publishes a release and never changes a version.** Main moves on its own; the household's apps don't update with every merge.
2. **A version is cut on purpose**, by hand, from **Actions › Release › Run workflow**, choosing what kind it is:

   | Kind | From v0.48.3 it makes | For |
   |---|---|---|
   | `patch` | v0.48.4 | Fixes only |
   | `minor` | v0.49.0 | New things, a batch of fixes, a change people will notice |
   | `beta` | v0.49.0-beta.1, then .2, … | Trying a minor version on one machine before everyone gets it |

3. **Its notes are written for the household**, under **New**, **Improved** and **Fixed** in plain words: the version's own section of [CHANGELOG](<../CHANGELOG.md>), moved there from *Unreleased* when the version is cut. A line about CI, the docs, tests or wording doesn't go in.
4. **One optional rolling pre-release, `beta-nightly`,** may be rebuilt in place from main for testing. It's a pre-release, never the repository's *Latest*, so no household's app installs it unless someone picks it on purpose.

### Cutting a version

1. On a branch, move the lines under `[Unreleased]` in `CHANGELOG.md` into a new `## [0.49.0] - <today>` section with a bold one-line summary. Leave the two marker comments at the top of each `[Unreleased]` part. Merge it. That publishes nothing.
2. **Actions › Release › Run workflow**, choose the kind, and run it. The workflow works out the number from the newest tag, builds every system, and publishes the release with that section as its notes.
3. Check the release page, then that an installed app offers the update.

### The releases from before

Since 0.17.0 every merge to main that touches the app has published a release. They're kept for history. `scripts/reset-releases.sh` lists the builds between minor versions, and takes them off the releases page only with `--apply --confirm`; it keeps every tag unless told otherwise.
