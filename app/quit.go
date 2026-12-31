package main

import (
	"context"
	"fmt"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/turn"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// busy reports whether an install, setup step, or command is running.
func (a *App) busy() bool {
	if a.install.TryLock() {
		a.install.Unlock()
		return false
	}
	return true
}

// askOffClose: on Windows the question is asked once the window's close is
// held back, not inside it (DEV-22: on the PC, × and Quit did nothing, the
// question never showing). A variable, so tests take either way.
var askOffClose = goruntime.GOOS == "windows"

// closing is what Wails asks before it closes the window. Once it may, a Mac is nudged until it has: Wails only marks its
// loop as stopped, right after this answer, which nothing reads until an event comes, and with the window put away none
// did (an update from a phone, Dec 29).
func (a *App) closing(ctx context.Context) (prevent bool) {
	if a.beforeClose(ctx) {
		return true
	}
	go func() {
		for range 50 {
			time.Sleep(nudgeEvery)
			nudge()
		}
	}()
	return false
}

var nudgeEvery = 200 * time.Millisecond

// beforeClose asks before quitting while something runs (an install would
// stop halfway, and an open sign-up window would stay open until its
// timer), then whether to stop the homelab, which quitting does. An app
// update's restart quits without asking.
func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	if a.uninstalled.Load() {
		return false
	}
	// Asked by macOS or homelab quit to end: it is no question, and a window put away has no place to note.
	if a.row != nil && a.row.ctx.Err() != nil {
		return false
	}
	a.rememberWindow(ctx)
	a.update.mu.Lock()
	swapping := a.update.swapping
	a.update.mu.Unlock()
	if swapping || a.quitting.Load() {
		return false
	}
	if askOffClose {
		// One question at a time: a second × while it is open does nothing.
		if a.asking.CompareAndSwap(false, true) {
			go func() {
				defer a.asking.Store(false)
				if a.confirmQuit(ctx) {
					a.quitting.Store(true)
					quitApp(ctx)
				}
			}()
		}
		return true
	}
	return !a.confirmQuit(ctx)
}

// confirmQuit asks whether to quit: first, while something runs, whether to
// leave it half done, then askQuit's question.
func (a *App) confirmQuit(ctx context.Context) bool {
	if a.busy() {
		choice, err := messageDialog(ctx, runtime.MessageDialogOptions{
			Type:          runtime.QuestionDialog,
			Title:         "Something is still running",
			Message:       "An install or setup step is still running. Quitting now can leave it half done. Quit anyway?",
			Buttons:       []string{"Quit", "Keep running"},
			DefaultButton: "Keep running",
			CancelButton:  "Keep running",
		})
		if err != nil || (choice != "Quit" && choice != "Yes") {
			return false
		}
	}
	return a.askQuit(ctx)
}

// askQuit asks once whether to quit and stop the homelab, and on Quit and
// Stop starts homelab quit, which goes on after the window closes: the
// agent until the next login, the menu bar item, and every app.
func (a *App) askQuit(ctx context.Context) bool {
	// Showing another computer's homelab: quitting closes this window only,
	// and the question says so; the homelab there is never stopped from here.
	if c := hostMirror.get(); c != nil {
		choice, err := messageDialog(ctx, runtime.MessageDialogOptions{
			Type:          runtime.QuestionDialog,
			Title:         "Quit Homelab Wizard?",
			Message:       "The homelab on " + c.Host + " keeps running.",
			Buttons:       []string{"Quit", "Cancel"},
			DefaultButton: "Quit",
			CancelButton:  "Cancel",
		})
		if err != nil || (choice != "Quit" && choice != "Yes") {
			return false
		}
		a.quitting.Store(true)
		return true
	}
	if a.root == "" {
		return true // no homelab yet: nothing to stop
	}
	p := host.Current()
	apps := "apps go"
	a.shownMu.Lock()
	n := 0
	for _, s := range a.shown {
		if s.State == "running" {
			n++
		}
	}
	a.shownMu.Unlock()
	if n == 1 {
		apps = "app goes"
	}
	if n > 0 {
		apps = strconv.Itoa(n) + " " + apps
	}
	again := "log in again"
	if p.OS == "windows" {
		again = "sign in again"
	}
	choice, err := messageDialog(ctx, runtime.MessageDialogOptions{
		Type:          runtime.QuestionDialog,
		Title:         "Quit Homelab Wizard and stop the homelab?",
		Message:       jobRunning(a.root) + fmt.Sprintf("Your %s offline, on %s and on your phones, and nothing is backed up or updated until you open Homelab Wizard again (or %s).", apps, p.Machine, again),
		Buttons:       []string{"Quit and Stop", "Cancel"},
		DefaultButton: "Quit and Stop",
		CancelButton:  "Cancel",
	})
	if err != nil || (choice != "Quit and Stop" && choice != "Yes") {
		return false
	}
	a.quitting.Store(true)
	if c := core.CLI(a.root, "quit", "--apply"); c.Start() == nil {
		go c.Wait()
	}
	return true
}

// jobRunning says which job the homelab is in the middle of (internal/turn:
// the agent's nightly backup, an update from a phone), as quitting ends it;
// "" when there is none.
func jobRunning(root string) string {
	t, busy := turn.First(root)
	if !busy || t.What == "" {
		return ""
	}
	what := "“" + t.What + "”" // Updating Immich
	if strings.HasPrefix(t.What, "a ") || strings.HasPrefix(t.What, "the ") {
		what = strings.ToUpper(t.What[:1]) + t.What[1:]
	}
	return what + " is still running and would be left half done.\n\n"
}

// quitIfAsked asks, from the tray's Quit Homelab Wizard…, whether to quit
// and stop the homelab, and quits on Quit and Stop.
func (a *App) quitIfAsked() {
	if a.askQuit(a.ctx) {
		a.quitting.Store(true) // Wails asks beforeClose again: it closes without asking
		quitApp(a.ctx)
	}
}
