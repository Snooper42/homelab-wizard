package main

import (
	"context"
	"testing"
)

// A double-click on the window's top strip does what the Mac's own setting says.
func TestTitleDoubleClick(t *testing.T) {
	a, _ := testApp(t)
	wasSetting, wasFill, wasMin := titleSetting, windowToggleMaximise, windowMinimise
	t.Cleanup(func() { titleSetting, windowToggleMaximise, windowMinimise = wasSetting, wasFill, wasMin })
	did := ""
	windowToggleMaximise = func(context.Context) { did += "fill" }
	windowMinimise = func(context.Context) { did += "minimise" }
	for setting, want := range map[string]string{
		"": "fill", "Maximize\n": "fill", "Fill\n": "fill", "Minimize\n": "minimise", "None\n": "",
	} {
		did = ""
		titleSetting = func() string { return setting }
		a.TitleDoubleClick()
		if did != want {
			t.Errorf("set to %q: %q, want %q", setting, did, want)
		}
	}
}
