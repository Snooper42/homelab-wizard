package jobscmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/Snooper42/homelab-wizard/internal/core"
)

// startTrayHelper starts the app's tray icon when it is to start at sign-in,
// so Windows' Startup apps lists one Homelab Wizard, this job. The icon exits
// by itself if one runs.
func startTrayHelper(self string) {
	if !core.TrayAtLoginAsked() {
		return
	}
	app := trayAppFor(self)
	if app == "" {
		return
	}
	// Through start, whose cmd.exe ends at once: a child of this job would be
	// closed with it each time the job is stopped (taskkill /T).
	c := exec.Command("cmd.exe")
	c.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       `cmd.exe /d /s /c "start "" "` + app + `" --tray"`,
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	_ = c.Run()
}

// trayAppFor is the app beside the CLI at self: as the installer names it,
// or as the portable folder does.
func trayAppFor(self string) string {
	for _, name := range []string{"Homelab Wizard.exe", "homelab-wizard.exe"} {
		p := filepath.Join(filepath.Dir(self), name)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}
