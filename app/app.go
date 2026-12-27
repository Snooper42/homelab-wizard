package main

import (
	"bytes"
	"context"
	"fmt"
	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/crash"
	"github.com/Snooper42/homelab-wizard/internal/engine"
	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
	"github.com/Snooper42/homelab-wizard/internal/tray"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
	"github.com/wailsapp/wails/v2/pkg/options"
)

// version and commit are set at build time with -ldflags
// "-X main.version=... -X main.commit=...". commit is the git commit a
// release was built from, for telling when the homelab folder has a newer
// app; it is empty in a local build. repo ("owner/name") is where its
// builds are published, for updating itself.
var (
	version = "dev"
	commit  = ""
	repo    = ""
)

// App is bound to the frontend: each exported method is callable from
// JavaScript as window.go.main.App.<Method>.
type App struct {
	ctx context.Context
	// row is set in the Mac's one program that stays, its window open or closed (onerow.go).
	row *row
	// The sign-in under way on Plaid's page, and the bank it is for (none, a new one).
	signIn  banksync.SignIn
	root    string
	install sync.Mutex // one install at a time
	// updating: the app's own update holds install (turnBusy).
	updating atomic.Bool

	upgradeMu   sync.Mutex // the last check against GitHub, kept 10 minutes
	lastUpgrade *upgrade.Check
	lastApp     *selfupdate.Release

	update pending   // a newer build found in the background
	looks  lookState // the last look for updates

	checking sync.Mutex // Home's Check now: one run at a time

	shownMu sync.Mutex // the apps Status last showed, for Answers
	shown   []api.AppStatus

	loginItemTurn sync.Mutex  // one move to the login item at a time
	share         updateShare // how far Update now is, for the web page (updating.go)

	quitting atomic.Bool // Quit and Stop was chosen: close without asking again
	asking   atomic.Bool // the close's question is open (Windows asks it after the close is held)
	// uninstalled: homelab uninstall --app took the app off. It closes
	// without asking, and writes nothing more (no window size, no update
	// put in place on the way out).
	uninstalled atomic.Bool
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// A mirror of another computer's homelab (mirror.go) runs none here: no agent, no tray, no
	// engine of its own; the host's changes come over the network.
	if hostMirror.get() != nil {
		followAppImage()
		go a.watchUpdates()
		go a.followHost()
		a.windowTheme(tray.LoadAppearance())
		return
	}
	a.root = core.Root()
	// A crash of this window goes to scripts/logs, for Status and the report.
	if a.root != "" {
		_ = crash.Watch(filepath.Join(a.root, "scripts", "logs"), "app", version)
	}
	followAppImage()
	updateIsIn()
	if a.row != nil {
		go a.row.menuBar(a)
		go a.row.quitWhenEnded(a)
	} else {
		startTray()
	}
	// Files dropped wait to be added to an app (drop.go), or to be organized by Library (tidydrop.go).
	onFileDrop(ctx, func(_, _ int, paths []string) { a.droppedAnywhere(paths) })
	go a.watchUpdates()
	go a.moveToAgent()
	// Status follows the engine (the agent's, or the runtime here when the
	// agent is not running): each change goes to the window
	// (status:changed), with the agent's Status after it, which the window
	// draws without asking; from a watcher here it reads Status again.
	go engine.Follow(ctx, a.root, func(c engine.Change) {
		if c.Status != nil {
			a.shownMu.Lock()
			a.shown = slices.Clone(c.Status.Apps)
			a.shownMu.Unlock()
		}
		emitEvent(a.ctx, "status:changed", c)
	})
	// Open on the computer: a page a phone asked this window to show (the
	// companion leaves it, as a file in the homelab folder): the window
	// comes forward on it, saying which phone asked.
	go companion.FollowAsked(ctx, a.root, time.Second, func(x companion.Asked) {
		a.bringForward()
		emitEvent(a.ctx, "open:link", x)
	})
	// Update, pressed on the web page: the update this app finds itself, as its own Update puts it in place.
	go companion.FollowUpdateAsk(ctx, a.root, time.Second, func(companion.UpdateAsked) {
		noteStep("files", 3, "")
		if a.UpdateState().State != "ready" {
			a.LookForUpdates(true)
		}
		if err := a.UpdateNow(); err != nil {
			noteStep("failed", 0, err.Error())
		}
	})
	a.windowTheme(tray.LoadAppearance())
	// What Quit and Stop stopped starts again when the app opens (not when
	// it opens from the tray's Quit, which asks to stop it).
	if a.root != "" && a.row == nil && screenArg(os.Args[1:]) != "quit" {
		go func() { _ = resume(a.root) }()
	}
}

// resume runs homelab resume and keeps what it said in
// scripts/logs/resume.log, so an agent it could not start (which nothing
// on screen says yet) can be looked into; its error is the command's.
func resume(root string) error {
	out, err := core.CLI(root, "resume").CombinedOutput()
	var b bytes.Buffer
	fmt.Fprintf(&b, "== %s homelab resume\n%s", time.Now().Format(time.RFC3339), out)
	if err != nil {
		fmt.Fprintf(&b, "failed: %v\n", err)
	}
	dir := filepath.Join(root, "scripts", "logs")
	if os.MkdirAll(dir, 0o755) == nil {
		_ = os.WriteFile(filepath.Join(dir, "resume.log"), b.Bytes(), 0o644)
	}
	if err != nil {
		return fmt.Errorf("homelab resume: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// domReady puts the window back where it was and, opened from the tray's
// Quit Homelab Wizard…, asks whether to quit.
func (a *App) domReady(ctx context.Context) {
	zoomButton()
	if a.row != nil {
		a.row.ready(a)
		return
	}
	a.restoreWindow(ctx)
	if screenArg(os.Args[1:]) == "quit" {
		go a.quitIfAsked()
	}
}

// onSecondInstance brings the window forward when the app is opened again
// (for example from the menu bar) and shows the screen it asked for.
func (a *App) onSecondInstance(data options.SecondInstanceData) {
	if a.row != nil {
		askedOpen() // this is that
	}
	a.openOn(screenArg(data.Args))
}

// openOn brings the window forward, on a screen when one is named; "quit" asks whether to quit.
func (a *App) openOn(screen string) {
	if a.row != nil && screen != "quit" && !a.row.shown.Load() {
		a.row.screen.Store(screen) // its page starts on it (Screen)
	}
	loaded := a.bringForward()
	switch {
	case screen == "quit":
		go a.quitIfAsked()
	case screen != "" && loaded:
		emitEvent(a.ctx, "navigate", screen)
	}
}

// bringForward shows the window, and reports whether its page was there already.
func (a *App) bringForward() bool {
	loaded := a.row == nil || !a.row.show(a)
	windowUnminimise(a.ctx)
	windowShow(a.ctx)
	appShow(a.ctx)
	return loaded
}

// Screen is the screen the app was opened with (--screen NAME), or "".
// Quit is a question, not a screen: the window opens on its usual one.
func (a *App) Screen() string {
	if a.row != nil {
		return a.row.screen.Load().(string)
	}
	if s := screenArg(os.Args[1:]); s != "quit" {
		return s
	}
	return ""
}

func screenArg(args []string) string {
	for i, arg := range args {
		if arg == "--screen" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// timed is the app's context with a time limit, for reads from the
// container runtime that should never leave a screen waiting forever.
func (a *App) timed() (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.ctx, 20*time.Second)
}

// SetAttention shows how many apps need a look on the app's icon (the
// Mac's Dock, a Linux taskbar or dock), as the sidebar's Status count does;
// 0 clears it.
func (a *App) SetAttention(n int) { setBadge(n) }

// Open shows a web page in the default browser, or starts an email. Any
// other kind of address (file:, an app's own scheme) is not opened: the
// page passes on links from outside, such as a release's.
func (a *App) Open(link string) {
	if webLink(link) {
		openURL(a.ctx, link)
	}
}

// webLink reports whether link is an http, https, or mailto address.
func webLink(link string) bool {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return true
	}
	return false
}
