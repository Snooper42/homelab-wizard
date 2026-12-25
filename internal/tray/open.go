//go:build !darwin || cgo

package tray

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Beside shows the item in a process that does more, the Mac's background
// agent, until it is quit; ended runs once as it goes. False when another
// item is there and stays, and none was shown.
func Beside(ended func()) bool { return show(OpenWizard, 10*time.Second, ended) }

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
