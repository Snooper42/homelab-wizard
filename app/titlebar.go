package main

import "strings"

// TitleDoubleClick is a double-click on the window's top strip (parts/titlebar.ts). The Mac's own
// title bar is hidden there, so the app does what System Settings › Desktop & Dock says of it:
// zoom (and back), fill the screen (and back), minimise, or nothing.
func (a *App) TitleDoubleClick() {
	switch titleAction(titleSetting()) {
	case "zoom":
		windowToggleMaximise(a.ctx)
	case "fill":
		windowFill(a.ctx)
	case "minimise":
		windowMinimise(a.ctx)
	}
}

// titleAction reads macOS's AppleActionOnDoubleClick: Maximize (Zoom), Fill, Minimize or None.
// Never set, or a word a later macOS adds, zooms, which is as large as the pages need (zoom.go).
func titleAction(setting string) string {
	switch strings.TrimSpace(setting) {
	case "Minimize":
		return "minimise"
	case "Fill":
		return "fill"
	case "None":
		return ""
	}
	return "zoom"
}
