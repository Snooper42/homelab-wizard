//go:build !darwin || cgo

// Command homelab-tray is the macOS menu bar item on its own, shipped
// inside the app bundle (Contents/Helpers) for a Mac whose background agent
// is not installed; the agent shows the item itself. On Windows and Linux
// the app binary runs the same item with --tray.
package main

import (
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/tray"
)

func main() {
	core.FixPath()
	tray.Run(tray.OpenWizard)
}
