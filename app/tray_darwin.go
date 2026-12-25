package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
)

// On macOS the menu bar item is a separate helper in the bundle: Wails and
// the tray library both define an AppDelegate class, so they cannot share
// one binary.
func runTrayIfAsked() bool { return false }

// startTray has the menu bar item shown: by the background agent, whose own
// process shows it (cmd/homelab/menubar_darwin.go), or, on a Mac without
// the agent, by the helper, which exits at once if one is running already.
// Under wails dev there is no bundle, so nothing starts.
func startTray() {
	go func() {
		if !core.AskForTray(core.TrayDir(), 6*time.Second) {
			startTrayHelper()
		}
	}()
}

func startTrayHelper() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	helper := filepath.Join(filepath.Dir(exe), "..", "Helpers", "homelab-tray")
	if _, err := os.Stat(helper); err == nil {
		c := exec.Command(helper)
		// Its own session, so it keeps running when the app quits.
		c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if c.Start() == nil {
			go c.Wait()
		}
	}
}
