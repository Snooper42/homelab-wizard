//go:build !darwin || cgo

package tray

import "testing"

func TestTheItemOpensTheAppItIsIn(t *testing.T) {
	for exe, want := range map[string]string{
		"/Applications/Homelab Wizard.app/Contents/Helpers/homelab-tray":                                               "/Applications/Homelab Wizard.app",
		"/Applications/Homelab Wizard.app/Contents/Library/LoginItems/Homelab Wizard Agent.app/Contents/MacOS/homelab": "/Applications/Homelab Wizard.app",
		"/usr/local/bin/homelab": "",
	} {
		if got := appOf(exe); got != want {
			t.Errorf("%s: %q, want %q", exe, got, want)
		}
	}
}
