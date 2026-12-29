package mediacmd

// A game asked for in SeerrNG that no site has is called failed at once, and never looked for again. So is one asked
// for while Prowlarr rests, without a site having been asked. It is handed over again through SeerrNG: ROMarrNG's own
// search for what's wanted finds it too, but SeerrNG goes on saying it failed (0.16.2, tried).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/downloads"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// gameAgain is how long after each try a game nobody had is looked for again; the last one repeats.
var gameAgain = []time.Duration{0, lookAgainEvery, 24 * time.Hour}

// tendGames is SeerrNG's games in homelab media requests, every minute.
func (h *Cmd) tendGames(ctx context.Context, now time.Time) error {
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return nil // Docker isn't up: next minute
	}
	page, ok := apps["seerrng"]
	if _, rom := apps["romarrng"]; !ok || !rom || page.URL == "" {
		return nil
	}
	key := seerrKey(page.ConfigDir)
	games, err := downloads.Games(ctx, page)
	if key == "" || err != nil {
		return nil // starting, or not set up yet
	}
	rec := loadRequests(h.Root)
	before, _ := json.Marshal(rec.Games)
	tried := map[string]requestTry{}
	var due []downloads.Game
	for _, g := range games { // those on their way too: one handed over again keeps its tries
		if now.Sub(g.Created) > requestsSince {
			continue
		}
		id := strconv.Itoa(g.ID)
		t := rec.Games[id]
		if t.Count > 0 {
			tried[id] = t
		}
		if g.NotFound && now.Sub(t.At) >= gameAgain[min(t.Count, len(gameAgain)-1)] {
			due = append(due, g)
		}
	}
	rec.Games = tried
	keep := func() error {
		if after, _ := json.Marshal(rec.Games); string(after) == string(before) {
			return nil
		}
		return rec.save(h.Root)
	}
	if len(due) == 0 {
		return keep()
	}
	if media.LoadRecord(h.Root).ArrResting {
		// Just asked for: wake them. One looked for already waits until they are up anyway, twice a day.
		if !slices.ContainsFunc(due, func(g downloads.Game) bool { return tried[strconv.Itoa(g.ID)].Count == 0 }) {
			return keep()
		}
		h.wakeArr(ctx, func(string) {}, true)
		h.arrWhy(media.UpRequest)
		if apps, _, err = h.arrRunning(ctx); err != nil {
			return keep()
		}
	}
	client := &http.Client{Timeout: 20 * time.Second}
	if a, ok := apps["prowlarr"]; !ok || !sitesAnswer(ctx, client, a) {
		return keep() // stopped by someone, or still starting: not a try
	}
	for _, g := range due {
		id := strconv.Itoa(g.ID)
		tried[id] = requestTry{Count: tried[id].Count + 1, At: now}
		if err := arrPost(ctx, client, fmt.Sprintf("%s/api/v1/request/software/status/%s/retry", strings.TrimRight(page.URL, "/"), id), key, "{}"); err != nil {
			h.UI.Warn("SeerrNG: %s couldn't be looked for again: %v", g.Title, err)
			continue
		}
		h.UI.Info("SeerrNG: looking for %s again", g.Title)
	}
	return keep()
}

// sitesAnswer: Prowlarr is up and takes its key.
func sitesAnswer(ctx context.Context, client *http.Client, a wiring.App) bool {
	key := arrKey(a.ConfigDir)
	var status map[string]any
	return key != "" && a.URL != "" && arrGet(ctx, client, a.URL, "/api/v1/system/status", key, &status) == nil
}
