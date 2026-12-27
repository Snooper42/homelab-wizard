package main

import (
	"context"
	"testing"
)

// A double-click on the window's top strip does what the Mac's own setting says.
func TestTitleDoubleClick(t *testing.T) {
	a, _ := testApp(t)
	wasSetting, wasZoom, wasFill, wasMin := titleSetting, windowToggleMaximise, windowFill, windowMinimise
	t.Cleanup(func() {
		titleSetting, windowToggleMaximise, windowFill, windowMinimise = wasSetting, wasZoom, wasFill, wasMin
	})
	did := ""
	windowToggleMaximise = func(context.Context) { did += "zoom" }
	windowFill = func(context.Context) { did += "fill" }
	windowMinimise = func(context.Context) { did += "minimise" }
	for setting, want := range map[string]string{
		"": "zoom", "Maximize\n": "zoom", "Fill\n": "fill", "Minimize\n": "minimise", "None\n": "",
	} {
		did = ""
		titleSetting = func() string { return setting }
		a.TitleDoubleClick()
		if did != want {
			t.Errorf("set to %q: %q, want %q", setting, did, want)
		}
	}
}
