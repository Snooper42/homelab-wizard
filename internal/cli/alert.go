package cli

import (
	"context"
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
func (h *Homelab) Alert(ctx context.Context, topic string, m notify.Message) {
	// Kept in the computer's record of alerts first, whether or not the
	// phone's are set up (the app's and the phones' Every alert…).
	history.RecordAlert(h.Root, alertRecord(topic, m))
	env := h.EnvMap()
	if !strings.EqualFold(env["DESKTOP_ALERTS"], "false") {
		_ = DesktopNotify(ctx, m.Title, m.Body)
	}
	m = notify.Hush(m, env[notify.QuietHoursKey], AlertNow())
	h.Push(ctx, topic, m)
	if env["NTFY_PUBLISH_TOKEN"] == "" {
		return // phone alerts are not set up yet (Set up the alert token)
	}
	// Overnight (QUIET_HOURS, 22-7 by default) it reaches the phone without
	// a sound, unless it is serious.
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
	a := history.Alert{Topic: topic, Title: m.Title, Body: m.Body, Priority: m.Priority, Checks: m.Checks}
	if m.Kept != "" {
		a.Title, a.Body = m.Kept, ""
	}
	return a
}
