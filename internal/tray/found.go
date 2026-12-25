//go:build !darwin || cgo

package tray

import "github.com/Snooper42/homelab-wizard/internal/selfupdate"

// Found is what the app's last look for updates found (internal/selfupdate,
// which homelab serve reads too).
type Found = selfupdate.Found

// FoundPath, LoadFound and SaveFound are where it's kept.
var (
	FoundPath = selfupdate.FoundPath
	LoadFound = selfupdate.LoadFound
	SaveFound = selfupdate.SaveFound
)

// UpdateItem is the menu's update line: "Update to 0.15.0", or "" when
// nothing waits.
func UpdateItem(f Found) string {
	switch {
	case !f.Ready:
		return ""
	case f.Version != "":
		return "Update to " + f.Version
	}
	return "Update Homelab Wizard"
}
