package mediacmd

// DroppedNeedle goes on looking for an album nobody shares, but gives up on a single song after a few tries, for good,
// and says so on its own page only. Who shares what on Soulseek changes by the day, so once a day it tries those again.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

const (
	musicEvery = 24 * time.Hour
	// musicSoon is when to ask again after it didn't answer.
	musicSoon = 15 * time.Minute
)

// tendMusic is DroppedNeedle's requests in homelab media requests, every minute.
func (h *Cmd) tendMusic(ctx context.Context, now time.Time) error {
	rec := loadRequests(h.Root)
	if now.Before(rec.MusicNext) {
		return nil
	}
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return nil // Docker isn't up: next minute
	}
	page, ok := apps["droppedneedle"]
	_, soulseek := apps["slskd"]
	_, usenet := apps["sabnzbd"]
	if !ok || page.URL == "" || !soulseek && !usenet {
		return nil // nothing to fetch with: a try now would be wasted
	}
	n, err := wiring.NeedleAgain(ctx, &http.Client{Timeout: 20 * time.Second}, page, h.EnvMap())
	rec.MusicNext = now.Add(musicEvery)
	if err != nil && !errors.Is(err, wiring.ErrNeedleSignIn) {
		rec.MusicNext = now.Add(musicSoon) // starting
	}
	if n > 0 {
		h.UI.Info("DroppedNeedle: trying %d request(s) again", n)
	}
	return rec.save(h.Root)
}
