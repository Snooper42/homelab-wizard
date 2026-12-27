# Homelab Wizard (desktop app)

A [Wails v2](https://wails.io) app over the same engine as the `homelab` CLI: Go in `app.go`, and a TypeScript and Preact frontend in `../web/src`, compiled by esbuild into `../web/dist` (built, not committed: `make frontend`; the root module embeds it as package `web`, so `homelab serve` shows the same screens on a phone). What the app shares with the CLI and the menu bar item is `internal/core`.

| Screen | What it holds | Where it is in `web/src` |
|---|---|---|
| **Home** | Every app live, by category; Analytics, Subscriptions, **Find an app** and the page of each app to add; Backups | `status`, `choose`, `page`, `backups`, `updates` |
| **Library** | Music, movies, TV, books, audiobooks, comics, games and podcasts on the media drive | `tidy`, `drop` |
| **Finances** | The household's money, typed in by hand, read from a bank's file, or from a bank connection if one is turned on | `finances` |
| **Settings** | Setup, the household, devices, alerts, access, this machine and each app's own settings | `settings`, `setup`, `phone` |
| **Welcome** | A new homelab's first picks, or its restore from a backup | `welcome` |
| Everywhere | The command palette (⌘K), sheets, and the parts every screen shares | `palette`, `sheets`, `parts` |

Pictures of each and what it does: the [Tour](../docs/Tour.md). What each works on, on a phone or another computer: [What each device can do](../docs/Parity.md). The menu bar item is `internal/tray`.

Settings › This Mac turns on **Start at login** for the menu bar item (the tray icon on Windows and Linux): the app's login item on macOS (without it, a LaunchAgent in `~/Library/LaunchAgents`), an entry in `~/.config/autostart` on Linux (for an AppImage, it starts the AppImage file), and a value in the user's Run key on Windows. Keyboard: Cmd (Ctrl on Windows and Linux) with 1 to 7 picks a screen (Find an app, Home, Backups, Setup, Settings, Finances, Library), comma opens Settings, R refreshes the screen (F5 too, on Windows and Linux; F1 there opens Getting Started), F finds an app or a setting, plus and minus make the text bigger or smaller (80% to 200%, kept on this machine) with 0 back to the usual size, and Escape clears a search. Every link that acts (Open Setup, Show, go back) is reached with Tab and pressed with Enter or Space. For VoiceOver, picking a screen moves to its heading and marks the sidebar button as the current page, logs are announced as logs, and errors and results are read out when they appear. On the Mac the window follows the platform: the window buttons sit in a translucent sidebar (as in Finder and Mail), and the menu bar has the app, Edit, View (the screens, Finances on ⌘6, Settings… ⌘, and Reload ⌘R), Window, and Help menus, with an About panel showing the version. On Windows 11 the navigation pane sits on Mica (build 22621 and later; older Windows keeps an opaque window) with Segoe UI Variable, a grey selection and the accent pill beside it as in Settings, accent badges, 4px controls, and thin scroll bars; on Linux the sidebar and controls follow GNOME's Adwaita, and on KDE Plasma (SteamOS's desktop mode) Breeze: its greys, Noto Sans, bordered buttons, and the accent-tinted selection. Each platform uses its own greys and accent colour rather than the logo's navy. Everywhere, buttons show the arrow rather than a hand, labels do not select (fields, logs, and errors do), and focus rings appear for the keyboard only. On macOS the menu bar item is in the app itself, which macOS starts at login and which stays when its window closes (`onerow.go`). Without its login item (macOS 12, or one switched off), the background agent shows it in its own process (`cmd/homelab/menubar_darwin.go`, built with `-tags menubar`), or, without the agent, a helper inside the bundle does (`Contents/Helpers/homelab-tray`, built from `cmd/homelab-tray`). On Windows and Linux it runs outside the window's process: the app binary runs it with `--tray`. On Linux it needs a desktop with a status-notifier tray (KDE, or GNOME with the AppIndicator extension).

## Run and build

Needs Go 1.26+ (Go fetches the version in `go.mod` by itself) and the Wails CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`, then `wails doctor` for the platform prerequisites (Xcode command line tools on macOS; `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` on Linux, built with `-tags webkit2_41`; WebView2 on Windows, already present on Windows 11).

```bash
make frontend             # ../web/dist, from ../web/src (npm run build)
cd app
wails dev                 # live window; a new build of ../web/dist reloads (wails.json assetdir)
wails build               # build/bin/Homelab Wizard.app (macOS), homelab-wizard(.exe)
```

The packages are built by `.github/workflows/release.yml` ([Releasing](../docs/Releasing.md#each-platforms-build) lists what each holds):

| Platform | How | Files |
|---|---|---|
| macOS | `wails build -platform darwin/universal`, then the tray helper and CLI into `Contents/Helpers` | DMG |
| Windows | `wails build -platform windows/amd64,windows/arm64 -nsis`, then `makensis` again with the CLI for each processor (`build/windows/installer/project.nsi`, Wails' script plus the CLI) | one installer for x64 and ARM64, a portable zip for each |
| Linux | `wails build -tags webkit2_41` on Ubuntu 22.04, then `nfpm` (`packaging/nfpm.yaml`) | .deb, .rpm, Arch package, tarball |
| SteamOS | `packaging/appimage.sh`: linuxdeploy with its GTK plugin, WebKitGTK's helper processes copied in, and the library pointed at them; `packaging/appimage-smoke.sh` starts it with the system's WebKitGTK moved away | AppImage |

The Windows installer cross-builds on Linux too (`wails build -platform windows/amd64 -nsis` with `nsis` installed), and the AppImage builds on any Ubuntu 22.04 or later with the Linux prerequisites, ImageMagick, and Python 3.

The app finds the homelab folder in this order: the one chosen in Setup, `$HOMELAB_ROOT`, `~/Homelab`, `~/homelab-setup`. `make frontend-check` (also in CI) builds `web/dist` from `web/src`, type-checks it, and runs the frontend's lint (`preview/lint.mjs`, `preview/words.mjs`; [CONTRIBUTING](../CONTRIBUTING.md) has the rules). To see the frontend without Wails, `make screenshots` opens it in Chromium with the fake backend in `preview/mock.js` (the real catalog, example state) and writes `docs/images/app-*.png`; `node preview/shoot.mjs status` takes one screen.

It is a separate Go module (`app/go.mod`, pointing at the repo with a `replace`), so the CLI and CI do not depend on Wails.
