package main

import (
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/alertset"
	"github.com/Snooper42/homelab-wizard/internal/notify"
)

// Settings › Alerts at the computer: a change is kept, and one that can't be is refused with what is so.
func TestAlertSettings(t *testing.T) {
	a, _ := testApp(t)
	v, err := a.SetAlerts(alertset.Change{Kind: notify.KindLibrary, Choice: &notify.Choice{SoundOff: true}})
	if err != nil || !v.MayChange || !notify.LoadPrefs(a.root, nil).Kinds[notify.KindLibrary].SoundOff {
		t.Fatalf("%+v, %v", v, err)
	}
	if v, err := a.SetAlerts(alertset.Change{Kind: "nothing", Choice: &notify.Choice{}}); err == nil || len(v.Kinds) != len(notify.Kinds) {
		t.Errorf("a kind there isn't: %+v, %v", v, err)
	}
}
