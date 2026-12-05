package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/host"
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

// beforeClose asks before quitting while something runs (an install would
// stop halfway, and an open sign-up window would stay open until its
// timer), then whether to stop the homelab, which quitting does. An app
// update's restart quits without asking.
func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	if a.uninstalled.Load() {
		return false
	}
	a.rememberWindow(ctx)
	a.update.mu.Lock()
	swapping := a.update.swapping
	a.update.mu.Unlock()
	if swapping || a.quitting.Load() {
		return false
	}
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
			return true
		}
	}
	return !a.askQuit(ctx)
}

// askQuit asks once whether to quit and stop the homelab, and on Quit and
// Stop starts homelab quit, which goes on after the window closes: the
// agent until the next login, the menu bar item, and every app.
func (a *App) askQuit(ctx context.Context) bool {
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
		Message:       fmt.Sprintf("Your %s offline, on %s and on your phones, and nothing is backed up or updated until you open Homelab Wizard again (or %s).", apps, p.Machine, again),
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

// quitIfAsked asks, from the tray's Quit Homelab Wizard…, whether to quit
// and stop the homelab, and quits on Quit and Stop.
func (a *App) quitIfAsked() {
	if a.askQuit(a.ctx) {
		quitApp(a.ctx)
	}
}
