package main

import "strings"

// TitleDoubleClick is a double-click on the window's top strip (parts/titlebar.ts). The Mac's own
// title bar is hidden there, so the app does what System Settings › Desktop & Dock says of it:
// fill the screen (and back), minimise, or nothing.
func (a *App) TitleDoubleClick() {
	switch titleAction(titleSetting()) {
	case "fill":
		windowToggleMaximise(a.ctx)
	case "minimise":
		windowMinimise(a.ctx)
	}
}

// titleAction reads macOS's AppleActionOnDoubleClick: Maximize (Zoom), Fill, Minimize or None.
// Never set, or a word a later macOS adds, fills the screen, as a new Mac does.
func titleAction(setting string) string {
	switch strings.TrimSpace(setting) {
	case "Minimize":
		return "minimise"
	case "None":
		return ""
	}
	return "fill"
}
