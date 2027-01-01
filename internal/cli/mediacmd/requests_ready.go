package mediacmd

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/requests"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

const (
	readyMost  = 10 // named one under the other; more are counted
	readyNamed = 3  // of those counted
)

// readyAlert is what can be watched now, as one alert.
func readyAlert(names []string, lists bool) notify.Message {
	m := notify.Message{Kind: notify.KindReady, Title: "Ready to watch", Body: strings.Join(names, "\n"), Priority: 3, Tags: []string{"clapper"},
		Actions: []notify.Action{{Label: "Library", URL: "homelab://library"}}}
	n := len(names)
	if lists {
		m.Priority = 2
		m.Body = fmt.Sprintf("%d from your lists: %s", n, strings.Join(names, ", "))
	}
	if n > readyMost || lists && n > readyNamed {
		what := fmt.Sprintf("%d titles", n)
		if lists {
			what = fmt.Sprintf("%d from your lists", n)
		}
		m.Body = fmt.Sprintf("%s: %s and %d more", what, strings.Join(names[:readyNamed], ", "), n-readyNamed)
	}
	return m
}

// sayReady tells the household what it asked for and can watch now (READY_ALERTS). onWay is whether Seerr has anything
// on its way.
func (h *Cmd) sayReady(ctx context.Context, apps map[string]wiring.App, onWay bool, now time.Time) {
	env := h.EnvMap()
	if strings.EqualFold(strings.TrimSpace(env["READY_ALERTS"]), "false") {
		if err := requests.ForgetReady(h.Root); err != nil {
			h.UI.Warn("Ready to watch: %v", err)
		}
		return
	}
	key := strings.TrimSpace(env["JELLYFIN_API_KEY"])
	if key == "" {
		return
	}
	if _, known := h.albumFree(env); !known {
		return // the drive is unplugged: what Jellyfin still lists can't be played
	}
	jellyfin := "http://localhost:" + cmp.Or(strings.TrimSpace(env["JELLYFIN_PORT"]), "8096")
	got, err := requests.LookReady(ctx, h.Root, requests.Apps(apps), jellyfin, key, onWay, now)
	if err != nil {
		h.UI.Info("Ready to watch: %v; it is looked at again", err)
	}
	if n := len(got.One) + len(got.Lists); n > 0 {
		h.UI.Info("Ready to watch: %d", n) // how many: names are in the alert alone
	}
	if len(got.One) > 0 {
		h.Alert(ctx, cli.DigestTopic, readyAlert(got.One, false))
	}
	if len(got.Lists) > 0 {
		h.Alert(ctx, cli.DigestTopic, readyAlert(got.Lists, true))
	}
}
