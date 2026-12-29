package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
)

// stayingApp is the app in the process that stays, its window put away, and what it does to the window.
func stayingApp(t *testing.T) (*App, *[]string) {
	a, _ := testApp(t)
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	a.row = newRow(ctx, stop)
	did := &[]string{}
	var one sync.Mutex // an open that was asked for runs beside the page's own end
	add := func(what string) {
		one.Lock()
		defer one.Unlock()
		*did = append(*did, what)
	}
	note := func(what string) func(context.Context) { return func(context.Context) { add(what) } }
	file, at := askedFile, filepath.Join(t.TempDir(), "word", "open-asked")
	askedFile = func() string { return at }
	t.Cleanup(func() { askedFile = file })
	end, back := endPage, pageBack
	t.Cleanup(func() { endPage, pageBack = end, back })
	var ended atomic.Bool
	endPage = func(away func() bool) {
		if away() {
			ended.Store(true)
			add("end")
		}
	}
	pageBack = func(reload func()) {
		if !ended.Swap(false) {
			reload()
			return
		}
		add("back")
	}
	checks := awayChecks
	awayChecks = nil // a test that wants them says so
	t.Cleanup(func() { awayChecks = checks })
	keep := []any{dockIcon, windowReload, windowUnminimise, windowShow, appShow, emitEvent}
	t.Cleanup(func() {
		dockIcon, windowReload = keep[0].(func(bool)), keep[1].(func(context.Context))
		windowUnminimise, windowShow, appShow = keep[2].(func(context.Context)), keep[3].(func(context.Context)), keep[4].(func(context.Context))
		emitEvent = keep[5].(func(context.Context, string, ...interface{}))
	})
	dockIcon = func(on bool) { add(map[bool]string{true: "dock", false: "no dock"}[on]) }
	windowReload, windowUnminimise, windowShow, appShow = note("reload"), note("unminimise"), note("show"), note("front")
	emitEvent = func(_ context.Context, name string, data ...interface{}) {
		add(name + " " + data[0].(string))
	}
	return a, did
}

// The window put away has an empty page and no Dock icon; opened, it has its page, on the screen asked for.
func TestOneRowsWindowOpensAndCloses(t *testing.T) {
	a, did := stayingApp(t)
	page := func() string {
		w := httptest.NewRecorder()
		a.emptyWhileAway(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("the app")) })).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		return w.Body.String()
	}
	if got := page(); got != awayPage {
		t.Errorf("before it was opened: %s", got)
	}
	a.openOn("backups")
	if want := []string{"dock", "reload", "unminimise", "show", "front"}; !slices.Equal(*did, want) || page() != "the app" || a.Screen() != "backups" {
		t.Errorf("opened: %v, on %q, %s", *did, a.Screen(), page())
	}
	// Open already: it comes forward and goes to the screen, and its page isn't read again.
	*did = nil
	a.openOn("setup")
	if want := []string{"unminimise", "show", "front", "navigate setup"}; !slices.Equal(*did, want) {
		t.Errorf("opened again: %v", *did)
	}
	*did = nil
	a.row.away(a)
	if want := []string{"no dock", "reload"}; !slices.Equal(*did, want) || page() != awayPage {
		t.Errorf("closed: %v, %s", *did, page())
	}
	*did = nil
	a.row.away(a)
	if len(*did) != 0 {
		t.Errorf("closed twice: %v", *did)
	}
	a.openOn("")
	if a.Screen() != "" {
		t.Errorf("opened plainly after a screen: on %q", a.Screen())
	}
}

// Once the emptied page has loaded its process ends, at login too; opened, it is loaded anew. One opened again before
// that keeps its page.
func TestOneRowEndsThePageOfAClosedWindow(t *testing.T) {
	a, did := stayingApp(t)
	is := func(when string, want ...string) {
		t.Helper()
		if !slices.Equal(*did, want) {
			t.Errorf("%s: %v, want %v", when, *did, want)
		}
		*did = nil
	}
	a.row.ready(a)
	is("at login", "end")
	a.openOn("")
	is("opened", "dock", "back", "unminimise", "show", "front")
	a.row.away(a)
	is("closed", "no dock", "reload")
	a.row.ready(a)
	is("its empty page loaded", "end")
	a.openOn("")
	*did = nil
	a.row.away(a)
	a.openOn("") // before the empty page loaded
	is("closed and opened at once", "no dock", "reload", "dock", "reload", "unminimise", "show", "front")
}

// A page that comes back by itself while the window is put away is ended again; an open window's is left alone.
func TestOneRowEndsAPageThatComesBack(t *testing.T) {
	a, _ := stayingApp(t)
	checks := []time.Duration{time.Millisecond, time.Millisecond}
	ends := 0
	end := func(away func() bool) {
		if away() {
			ends++
		}
	}
	a.row.keepEnded(checks, end)
	if ends != 2 {
		t.Errorf("put away: its page was looked at %d times, want 2", ends)
	}
	a.row.shown.Store(true)
	a.row.keepEnded(checks, end)
	if ends != 2 {
		t.Error("an open window's page was ended")
	}
}

// Opened by hand while the process that stays is only starting (after an update, or a quit), its window still opens.
func TestOneRowOpensWhenAskedAsItStarts(t *testing.T) {
	a, _ := stayingApp(t)
	opened := make(chan struct{}, 2)
	appShow = func(context.Context) { opened <- struct{}{} }
	askOpen("backups")
	a.domReady(context.Background())
	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("the window never opened")
	}
	if _, err := os.Stat(askedFile()); !os.IsNotExist(err) || a.Screen() != "backups" {
		t.Errorf("on %q, and the word is still there: %v", a.Screen(), err)
	}
	// The usual way in answers it, so the next start opens nothing by itself.
	askOpen("")
	a.onSecondInstance(options.SecondInstanceData{})
	if _, ok := askedOpen(); ok {
		t.Error("answered, and still asked")
	}
	// An old word opens nothing.
	askOpen("")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(askedFile(), old, old); err != nil {
		t.Fatal(err)
	}
	if _, ok := askedOpen(); ok {
		t.Error("an hour later it still opens")
	}
}

// At a log out it waits for the background part to end, but not for long, and macOS would start it again.
func TestOneRowLeavesAtLogOut(t *testing.T) {
	saved := exit
	t.Cleanup(func() { exit = saved })
	code := -1
	exit = func(c int) { code = c }
	ctx, stop := context.WithCancel(context.Background())
	r := newRow(ctx, stop)
	r.leave(time.Millisecond, 1)
	if code != 1 || ctx.Err() == nil {
		t.Errorf("left with %d, the background part asked to end: %v", code, ctx.Err())
	}
}

// What macOS or homelab quit ends is asked no question.
func TestOneRowEndsWithoutAsking(t *testing.T) {
	a, _ := stayingApp(t)
	a.row.stop()
	if a.beforeClose(context.Background()) {
		t.Error("held back")
	}
}

// Told to close, the window is nudged until it does, since a Mac's put away has nothing else to wake it; one held back isn't.
func TestTheWindowIsNudgedToClose(t *testing.T) {
	a, _ := stayingApp(t)
	saved, every := nudge, nudgeEvery
	t.Cleanup(func() { nudge, nudgeEvery = saved, every })
	nudged := make(chan bool, 100)
	nudge, nudgeEvery = func() { nudged <- true }, time.Millisecond
	a.uninstalled.Store(false)
	a.asking.Store(true)
	ask := askOffClose
	t.Cleanup(func() { askOffClose = ask })
	askOffClose = true // a question is open: held back
	if !a.closing(context.Background()) {
		t.Fatal("closed over its question")
	}
	select {
	case <-nudged:
		t.Fatal("nudged a window that stays")
	case <-time.After(20 * time.Millisecond):
	}
	a.row.stop()
	if a.closing(context.Background()) {
		t.Fatal("held back")
	}
	for range 50 {
		select {
		case <-nudged:
		case <-time.After(5 * time.Second):
			t.Fatal("not nudged until it closed")
		}
	}
}

// A window that never closes doesn't keep the process, which would keep an update out and the web page off.
func TestOneRowEndsWithAWindowThatStays(t *testing.T) {
	a, _ := stayingApp(t)
	leave, wait := exit, quitWait
	t.Cleanup(func() { exit, quitWait = leave, wait })
	quitWait = time.Millisecond
	code := make(chan int, 1)
	exit = func(c int) { code <- c }
	close(a.row.ended)
	a.row.stop()
	go a.row.quitWhenEnded(a)
	select {
	case c := <-code:
		if c != 0 {
			t.Errorf("ended with %d: macOS would start it again", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still there")
	}
}

// The background part runs at once, comes back when it ends by itself, and ends when asked.
func TestOneRowsBackgroundPartStays(t *testing.T) {
	saved, again := runAgent, agentAgain
	t.Cleanup(func() { runAgent, agentAgain = saved, again })
	agentAgain = time.Millisecond
	runs := make(chan int)
	n := 0
	runAgent = func(ctx context.Context) int {
		n++
		runs <- n
		if n > 1 {
			<-ctx.Done()
		}
		return 1
	}
	ctx, stop := context.WithCancel(context.Background())
	r := newRow(ctx, stop)
	go r.background()
	for want := 1; want <= 2; want++ {
		if got := <-runs; got != want {
			t.Fatalf("run %d, want %d", got, want)
		}
	}
	stop()
	select {
	case <-r.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("still running")
	}
}

// Opened by hand, the app leaves its window to the process that stays, starting or renewing it first; where that can't
// be, it opens a window of its own.
func TestOpenedByHandHandsOver(t *testing.T) {
	for _, c := range []struct {
		name                      string
		running, enabled, current bool
		renewFails, never         bool
		want                      bool
		did                       string
	}{
		{name: "it runs", running: true, want: true},
		{name: "no login item"},
		{name: "quit before", enabled: true, current: true, want: true, did: "start"},
		{name: "after the update that brought it", enabled: true, want: true, did: "renew start"},
		{name: "macOS won't", enabled: true, renewFails: true, did: "renew"},
		{name: "it never comes", enabled: true, current: true, never: true, did: "start"},
	} {
		var did []string
		waited := 0
		got := handing{
			enabled: func() bool { return c.enabled },
			current: func() bool { return c.current },
			renew: func() error {
				did = append(did, "renew")
				if c.renewFails {
					return errors.New("no")
				}
				return nil
			},
			start: func() error { did = append(did, "start"); return nil },
			taken: func() bool { return c.running || !c.never && waited > 3 },
			wait:  func(time.Duration) { waited++ },
		}.to()
		if got != c.want || strings.Join(did, " ") != c.did {
			t.Errorf("%s: %v after %v", c.name, got, did)
		}
	}
}

// macOS refuses the new login item for a moment after the old one goes.
func TestTheLoginItemIsRenewed(t *testing.T) {
	refuse, off := 3, 0
	set := func(on bool) error {
		if !on {
			off++
			return nil
		}
		if refuse--; refuse >= 0 {
			return errors.New("Operation not permitted")
		}
		return nil
	}
	if err := renewLoginItem(set, func(time.Duration) {}); err != nil || off != 1 {
		t.Errorf("%v, taken off %d times", err, off)
	}
	refuse = 99
	if renewLoginItem(set, func(time.Duration) {}) == nil {
		t.Error("said done when macOS refused")
	}
}
