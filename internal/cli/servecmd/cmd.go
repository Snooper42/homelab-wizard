// Package servecmd is the homelab's phone and web companion (cmd/homelab):
// homelab serve and its methods for the phones and the web page, homelab
// phone, Finances' reminders and calendar, and a household member's view.
package servecmd

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/cli"
)

// Cmd runs the serve commands on a homelab.
type Cmd struct {
	*cli.Homelab
	// Weekly is the weekly summary (cmd/homelab's digest), with Finances'
	// lines or without them: the phones' Weekly reads it.
	Weekly func(ctx context.Context, money bool) (title, body string, problems int)
}
