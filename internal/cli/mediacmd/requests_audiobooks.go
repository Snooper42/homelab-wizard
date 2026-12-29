package mediacmd

// An audiobook asked for in ReadMeABook while Prowlarr rests is looked for once, with no site to ask, and again only at
// midnight, when Prowlarr most likely rests too: it could wait for good. It wakes them, as a request in Seerr does, and
// ReadMeABook is told to look again.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

const (
	// audiobooksEvery is how often ReadMeABook is asked: each time is a sign-in, so not every minute.
	audiobooksEvery = 5 * time.Minute
	// audiobooksRefused is how long it's left alone after refusing the sign-in, so its account is never locked.
	audiobooksRefused = 12 * time.Hour
)

// audiobookRecord is ReadMeABook's part of data/requests.json.
type audiobookRecord struct {
	Next     time.Time `json:"next"`     // not asked before this
	Searched time.Time `json:"searched"` // when it was last told to look again
}

// tendAudiobooks is ReadMeABook's requests in homelab media requests, every minute.
func (h *Cmd) tendAudiobooks(ctx context.Context, now time.Time) error {
	rec := loadRequests(h.Root)
	if now.Before(rec.Audiobooks.Next) {
		return nil
	}
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return nil // Docker isn't up: next minute
	}
	page, ok := apps["readmeabook"]
	if !ok || page.URL == "" {
		return nil
	}
	client := &http.Client{Timeout: 20 * time.Second}
	asks, look, err := wiring.BooksAsked(ctx, client, page, h.EnvMap())
	rec.Audiobooks.Next = now.Add(audiobooksEvery)
	if errors.Is(err, wiring.ErrBookSignIn) {
		rec.Audiobooks.Next = now.Add(audiobooksRefused)
	}
	if err != nil || asks.Waiting == 0 {
		return rec.save(h.Root) // starting, not set up yet, or nothing to find
	}
	if !asks.Last.After(rec.Audiobooks.Searched) && now.Sub(rec.Audiobooks.Searched) < lookAgainEvery {
		return rec.save(h.Root)
	}
	if rest := media.LoadRecord(h.Root); rest.ArrResting {
		if !requestsWake(asks.Last, rest.ArrRested, now) {
			return rec.save(h.Root)
		}
		h.wakeArr(ctx, func(string) {}, true)
		h.arrWhy(media.UpRequest)
		rec.Audiobooks.Next = time.Time{} // it looks as soon as Prowlarr answers
		if apps, _, err = h.arrRunning(ctx); err != nil {
			return rec.save(h.Root)
		}
	}
	if a, ok := apps["prowlarr"]; !ok || !sitesAnswer(ctx, client, a) {
		return rec.save(h.Root) // stopped by someone, or still starting: not a look
	}
	if err := look(ctx); err != nil {
		rec.Audiobooks.Next = now.Add(audiobooksEvery)
		h.UI.Warn("ReadMeABook couldn't be told to look again: %v", err)
		return rec.save(h.Root)
	}
	rec.Audiobooks = audiobookRecord{Next: now.Add(audiobooksEvery), Searched: now}
	h.UI.Info("ReadMeABook: looking for %d audiobook(s) again", asks.Waiting)
	return rec.save(h.Root)
}
