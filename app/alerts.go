package main

import (
	"time"

	"github.com/Snooper42/homelab-wizard/internal/alertset"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/notify"
)

// AlertSettings is Settings › Alerts: each kind of alert, this computer's
// screen, the quiet hours, and what each paired device hears.
func (a *App) AlertSettings() alertset.View { return alertset.Read(a.root, nil, time.Now()) }

// SetAlerts makes one change there.
func (a *App) SetAlerts(c alertset.Change) (alertset.View, error) {
	did, err := alertset.Apply(a.root, c, time.Now())
	if err != nil {
		return a.AlertSettings(), err
	}
	history.Record(a.root, history.Entry{Kind: "settings", Who: history.ThisComputer, Text: did})
	return a.AlertSettings(), nil
}

// TestAlert shows one alert of kind on this computer's screen.
func (a *App) TestAlert(kind notify.Kind) error {
	ctx, cancel := a.timed()
	defer cancel()
	m := alertset.Test(a.root, kind)
	if notify.LoadPrefs(a.root, nil).ScreenSound && !m.Silent() {
		ctx = notify.Aloud(ctx)
	}
	return notify.Desktop(ctx, m.Title, m.Body)
}
