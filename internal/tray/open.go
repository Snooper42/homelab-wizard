//go:build !darwin || cgo

package tray

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Beside shows the item in a process that does more, the Mac's background
// agent; ended runs as the item goes, which on a Mac ends the process.
func Beside(ended func()) { show(OpenWizard, ended) }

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
