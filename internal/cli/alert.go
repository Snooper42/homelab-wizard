package cli

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/notify"
)

// Ntfy is the client of this machine's ntfy, publishing with NTFY_PUBLISH_TOKEN.
func (h *Homelab) Ntfy() *notify.Client {
	port := h.EnvMap()["NTFY_PORT"]
	if port == "" {
		port = "9293"
	}
	c := notify.New("http://127.0.0.1:" + port)
	c.Token = h.EnvMap()["NTFY_PUBLISH_TOKEN"]
	c.WebPage = companion.SecureBase(h.EnvMap())
	return c
}

// DesktopNotify shows an alert on this machine's screen; tests replace it.
var DesktopNotify = notify.Desktop

// AlertNow is the time an alert is sent at, for its quiet hours; tests set it.
var AlertNow = time.Now

// Alert publishes best-effort; failures are reported but never fatal. It
// also shows on this machine's screen (DESKTOP_ALERTS, on by default), so
// alerts reach someone before the phone is set up, or when ntfy is down.
// Settings › Alerts says which kinds come, where, and with a sound; the
// record keeps every one.
func (h *Homelab) Alert(ctx context.Context, topic string, m notify.Message) {
	// Kept in the computer's record of alerts first, whether or not the
	// phone's are set up (the app's and the phones' Every alert…).
	m.Kind = notify.KindOf(topic, m)
	history.RecordAlert(h.Root, alertRecord(topic, m))
	env, now := h.EnvMap(), AlertNow()
	prefs := notify.LoadPrefs(h.Root, env)
	way := prefs.Decide(m, env[notify.QuietHoursKey], now)
	if way.Later {
		err := notify.KeepForSummary(h.Root, m, now)
		if err == nil {
			return
		}
		h.UI.Warn("could not keep the alert for the daily summary, so it is sent now: %v", err)
		way.Screen, way.Phones = true, true
	}
	m = way.Message
	if way.Screen {
		h.onScreen(ctx, env, prefs, m)
	}
	if !way.Phones {
		return
	}
	h.Push(ctx, topic, m)
	h.publish(ctx, env, topic, m)
}

// onScreen shows m on this machine's screen (DESKTOP_ALERTS), with a sound
// where that was turned on and m has one.
func (h *Homelab) onScreen(ctx context.Context, env map[string]string, prefs notify.Prefs, m notify.Message) {
	if strings.EqualFold(env["DESKTOP_ALERTS"], "false") {
		return
	}
	if prefs.ScreenSound && !m.Silent() {
		ctx = notify.Aloud(ctx)
	}
	_ = DesktopNotify(ctx, m.Title, m.Body)
}

// DailySummary sends the alerts that waited for it, once its hour has come:
// each place only the kinds that go there.
func (h *Homelab) DailySummary(ctx context.Context) {
	env, now := h.EnvMap(), AlertNow()
	prefs := notify.LoadPrefs(h.Root, env)
	due := notify.SummaryDue(h.Root, prefs, now)
	if len(due) == 0 {
		return
	}
	quiet := env[notify.QuietHoursKey]
	here := func(keep func(notify.Choice) bool) (notify.Message, bool) {
		m, ok := notify.Summary(due, func(k notify.Kind) bool { return keep(prefs.Kinds[k]) })
		return notify.Hush(m, quiet, now), ok
	}
	if m, ok := here(func(c notify.Choice) bool { return !c.Off && !c.ScreenOff }); ok {
		h.onScreen(ctx, env, prefs, m)
	}
	phones := func(c notify.Choice) bool { return !c.Off && !c.PhonesOff }
	h.pushEach(ctx, DigestTopic, func(d companion.Device) (notify.Message, bool) {
		m, ok := notify.Summary(due, func(k notify.Kind) bool {
			return phones(prefs.Kinds[k]) && !slices.Contains(d.Alerts.Muted, string(k))
		})
		if !ok {
			return m, false
		}
		return ForDevice(d, notify.Hush(m, quiet, now))
	})
	if m, ok := here(phones); ok {
		h.publish(ctx, env, DigestTopic, m)
	}
}

// publish sends m to ntfy, where that is set up; one it can't take now is kept.
func (h *Homelab) publish(ctx context.Context, env map[string]string, topic string, m notify.Message) {
	if env["NTFY_PUBLISH_TOKEN"] == "" {
		return // phone alerts are not set up yet (Set up the alert token)
	}
	if err := h.Ntfy().Publish(ctx, topic, m); err != nil {
		h.UI.Warn("could not send the alert: %v", err)
		// Said once only (an app going down), it would never reach the
		// phone: the watchdog sends it once ntfy answers.
		if notify.CanGoLater(err) {
			if err := notify.KeepUnsent(h.Root, topic, m, AlertNow()); err != nil {
				h.UI.Warn("could not keep the alert to send later: %v", err)
			}
		}
	}
}

// alertRecord is m as the record of alerts keeps it: its plain line alone
// when it could carry money (Kept), never its title and body then.
func alertRecord(topic string, m notify.Message) history.Alert {
	a := history.Alert{Topic: topic, Kind: string(m.Kind), Title: m.Title, Body: m.Body, Priority: m.Priority, Checks: m.Checks}
	if m.Kept != "" {
		a.Title, a.Body = m.Kept, ""
	}
	return a
}
