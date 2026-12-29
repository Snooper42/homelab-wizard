package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/homelabcmd"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// One Homelab Wizard on a Mac, its window open or closed. macOS starts the app's own program at login (the login item,
// agent/com.homelab.agent.plist; a launchd job where macOS refuses that), and it stays: the background part (backups, the phone's link, keep awake), the menu
// bar item, and the window, which starts put away. Closing the window puts it away again and ends its page, which gives
// the page's memory back; opening the app loads it again. Where there is no
// background job, and on Windows and Linux, the window and the background part stay two programs, as before.

// loginItemArg is what the login item's plist starts the program with.
const loginItemArg = schedule.LoginItemArg

// staysOpen is whether this process is the one that stays.
func staysOpen(args []string) bool {
	return goruntime.GOOS == "darwin" && slices.Contains(args, loginItemArg)
}

// row is the process that stays.
type row struct {
	ctx   context.Context
	stop  context.CancelFunc
	ended chan struct{} // the background part has put its parts away
	shown atomic.Bool   // the window is open, or opening
	first sync.Once     // its page has loaded once
	// screen is where the page starts when the window opens ("" for its own choice).
	screen atomic.Value
}

// runAgent is the background part, until ctx ends; tests stand in for it.
var runAgent = func(ctx context.Context) int {
	return homelabcmd.Run(ctx, ui.New(), []string{"--no-color", "agent", loginItemArg})
}

// agentAgain is how long the background part waits after it ended on its own (no homelab folder yet, a full disk).
var agentAgain = time.Minute

func newRow(ctx context.Context, stop context.CancelFunc) *row {
	r := &row{ctx: ctx, stop: stop, ended: make(chan struct{})}
	r.screen.Store("")
	return r
}

// startRow starts the background part, at once: it doesn't wait for the window.
func startRow() *row {
	signal.Ignore(syscall.SIGPIPE)
	r := newRow(signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP))
	cli.Version = version
	rowProgram()
	go r.background()
	return r
}

func (r *row) background() {
	defer close(r.ended)
	for r.ctx.Err() == nil {
		runAgent(r.ctx)
		select {
		case <-r.ctx.Done():
		case <-time.After(agentAgain):
		}
	}
}

// waitTurn waits while another Homelab Wizard has its window open: one started by hand before the login item was on
// (Setup's). The background part runs meanwhile, and this window's turn comes when that one closes.
func (r *row) waitTurn() {
	for windowTaken() {
		select {
		case <-r.ctx.Done():
			r.end()
		case <-time.After(time.Second):
		}
	}
}

// end leaves once the background part has put its parts away. A clean end: macOS starts it again at the next login, or
// when the app is opened.
func (r *row) end() { r.leave(10*time.Second, 0) }

// exit is os.Exit; tests stand in for it.
var exit = os.Exit

// leave ends the process once the background part has put its parts away, or after most. With any code but 0 macOS
// starts it again: for a log out or restart that another app then holds back, so the homelab is never left off.
func (r *row) leave(most time.Duration, code int) {
	r.stop()
	select {
	case <-r.ended:
	case <-time.After(most):
	}
	exit(code)
}

// askedFile is where an app opened by hand leaves word for the process that stays. The single instance's message is
// lost on one that has only just started, and then the app would seem not to open.
var askedFile = func() string { return filepath.Join(core.TrayDir(), "open-asked") }

// askOpen asks for the window, on a screen ("" for its own choice).
func askOpen(screen string) {
	_ = os.MkdirAll(filepath.Dir(askedFile()), 0o755)
	_ = os.WriteFile(askedFile(), []byte(screen), 0o600)
}

// askedOpen takes what was asked, in the last minute.
func askedOpen() (screen string, ok bool) {
	at, err := os.Stat(askedFile())
	if err != nil {
		return "", false
	}
	b, err := os.ReadFile(askedFile())
	_ = os.Remove(askedFile())
	return string(b), err == nil && time.Since(at.ModTime()) < time.Minute
}

// quitWhenEnded closes the app when macOS or homelab quit asked the process to end.
// Should the window not close, the process ends all the same: one left open kept an update out, with no background part.
func (r *row) quitWhenEnded(a *App) {
	<-r.ctx.Done()
	quitApp(a.ctx)
	time.Sleep(quitWait)
	r.end()
}

// quitWait is how long a window that was told to close has to.
var quitWait = 5 * time.Second

// menuBar shows the menu bar item in this process, when it is wanted (core.TrayGuard).
func (r *row) menuBar(a *App) {
	guard := core.TrayGuard{Dir: core.TrayDir()}
	if !guard.Wait(r.ctx, 2*time.Second) {
		return
	}
	core.QuitTray() // an older version's item, or the helper
	time.AfterFunc(time.Minute, guard.Done)
	go guard.Taken(r.ctx, 2*time.Second)
	go func() {
		<-r.ctx.Done()
		guard.Done()
	}()
	rowTray(a.openOn, r.stop)
}

// show gets the window ready to come forward; false when it is open already.
func (r *row) show(a *App) bool {
	if !r.shown.CompareAndSwap(false, true) {
		return false
	}
	dockIcon(true)
	pageBack(func() { windowReload(a.ctx) })
	return true
}

// ready is the page having loaded: an open window goes where it was, and one put away opens if that was asked as it
// started, or its page ends.
func (r *row) ready(a *App) {
	if r.shown.Load() {
		a.restoreWindow(a.ctx)
		return
	}
	r.first.Do(func() {
		if screen, ok := askedOpen(); ok {
			go a.openOn(screen)
			return
		}
		go r.keepEnded(awayChecks, endPage)
	})
	endPage(r.isAway)
}

func (r *row) isAway() bool { return !r.shown.Load() }

// awayChecks is when, after the window is put away, its page is looked at again.
var awayChecks = []time.Duration{5 * time.Second, 10 * time.Second, 30 * time.Second, 2 * time.Minute}

// keepEnded ends the page of a window put away again, should it come back: macOS loads one whose process it lost by
// itself, which kept its memory for as long as the app ran.
func (r *row) keepEnded(checks []time.Duration, end func(away func() bool)) {
	for _, wait := range checks {
		select {
		case <-r.ctx.Done():
			return
		case <-time.After(wait):
		}
		if !r.isAway() {
			return // opened: closing it looks again
		}
		end(r.isAway)
	}
}

// away puts the window away, as its red button asks: the page is emptied, so it can finish, then ends (ready), and what
// runs goes on.
func (r *row) away(a *App) {
	if !r.shown.Load() {
		return
	}
	a.rememberWindow(a.ctx)
	r.shown.Store(false)
	r.screen.Store("")
	dockIcon(false)
	windowReload(a.ctx)
	go r.keepEnded(awayChecks, endPage)
}

// awayPage is the page of a window put away.
const awayPage = `<!DOCTYPE html><html><head><title>Homelab Wizard</title></head><body></body></html>`

// emptyWhileAway serves the window's page only while the window is open.
func (a *App) emptyWhileAway(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.row != nil && !a.row.shown.Load() && (r.URL.Path == "/" || r.URL.Path == "/index.html") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(awayPage))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handing is what an app opened by hand needs, to leave its window to the process that stays.
type handing struct {
	enabled func() bool         // the login item is on, or its launchd job is there
	current func() bool         // macOS runs this version's program for it
	renew   func() error        // the login item made again, for this version
	start   func() error        // started, where it was quit
	taken   func() bool         // a Homelab Wizard has the window
	wait    func(time.Duration) // time passes
}

// to has the process that stays running, and reports whether it has the window. Then this one goes on only to say it
// was opened (the single instance's own message), and ends. Otherwise it opens a window of its own: the app always opens.
func (h handing) to() bool {
	if h.taken() {
		return true
	}
	if !h.enabled() {
		return false
	}
	if !h.current() && h.renew() != nil {
		return false
	}
	if h.start() != nil {
		return false
	}
	for range 50 {
		if h.taken() {
			return true
		}
		h.wait(200 * time.Millisecond)
	}
	return false
}

// renewLoginItem makes the login item again, so macOS runs what this version's plist names: it keeps the one it read
// before. Taking the old one off can take macOS a moment, during which it refuses the new one.
func renewLoginItem(set func(on bool) error, wait func(time.Duration)) error {
	_ = set(false)
	var err error
	for range 10 {
		if err = set(true); err == nil {
			return nil
		}
		wait(500 * time.Millisecond)
	}
	return err
}
