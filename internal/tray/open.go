//go:build !darwin || cgo

package tray

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fyne.io/systray"
)

// Beside shows the item in a process that does more, the Mac's background
// agent, until it is quit; ended runs once as it goes. False when another
// item is there and stays, and none was shown.
func Beside(ended func()) bool { return show(OpenWizard, 10*time.Second, ended) }

// InWindow is Beside in the app's own process, whose window library runs the main loop: onMain runs a function on the
// main thread, where macOS wants the item made. The item goes with the process.
func InWindow(openWizard func(screen string), onMain func(func()), ended func()) bool {
	inWindow = true
	gone := make(chan struct{})
	var once sync.Once
	quit = func() { once.Do(func() { close(gone) }) }
	run = func(ready, _ func()) {
		begin, _ := systray.RunWithExternalLoop(ready, nil)
		onMain(begin)
		<-gone
	}
	return show(openWizard, 10*time.Second, ended)
}

// inWindow is that the Dock icon is the window's to show and hide.
var inWindow bool

// OpenWizard opens the app this program lives in on a screen; a running app
// gets the request through its single-instance lock.
func OpenWizard(screen string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if app := appOf(exe); app != "" {
		_ = start(exec.Command("open", "-n", "-a", app, "--args", "--screen", screen))
	}
}

// appOf is the app a program inside it belongs to: the outermost one, as
// the agent's own bundle is inside the app's. "" outside any.
func appOf(exe string) string {
	if i := strings.Index(filepath.ToSlash(exe), ".app/Contents/"); i >= 0 {
		return exe[:i+len(".app")]
	}
	return ""
}
