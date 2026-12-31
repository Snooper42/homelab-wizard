package mediacmd

import (
	"context"
	"net/http"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Films and TV come as whole files only while the drive has room for them (the owner's drive filled up in one night,
// Dec 30, 2026). Sonarr and Radarr do refuse a release that would leave less than their minimum, but judge each alone:
// not what qBittorrent has yet to fetch, nor the many others sent the same minute.

// wholeRoom is the room there must be for whole files, over what the apps leave free and what is still coming.
const wholeRoom = 100 << 30

// Why whole files are held back, as requests.json keeps it: turned off, too little room, or room that can't be told.
const (
	wholeOff  = "off"
	wholeLow  = "low"
	wholeAway = "away"
)

// wholeHeld is why whole files are held back; "" when they may come. known is whether free and coming could be read.
func wholeHeld(env map[string]string, known bool, free uint64, coming int64) string {
	switch need := uint64(max(coming, 0)) + uint64(wiring.ImportMinimumGB(env))<<30 + wholeRoom; { // #nosec G115 -- neither is negative
	case off(env[wiring.WholeFilesKey]):
		return wholeOff
	case !known:
		return wholeAway
	case free < need:
		return wholeLow
	}
	return ""
}

// WholeLow is whether whole files are held back for want of room.
func (h *Cmd) WholeLow() bool { return loadRequests(h.Root).Whole == wholeLow }

// tendWhole holds back Sonarr's and Radarr's whole files, or lets them come again: the agent's every minute. Only with
// Decypharr installed, stopped or not: without it whole files are all there is.
func (h *Cmd) tendWhole(ctx context.Context) error {
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return nil // Docker isn't up: next minute
	}
	var up []string
	for _, id := range []string{"sonarr", "radarr"} {
		if _, ok := apps[id]; ok {
			up = append(up, id)
		}
	}
	if len(up) == 0 {
		return nil // at rest: the clients stay as they are
	}
	docker, err := h.Docker(ctx)
	if err != nil {
		return nil
	}
	containers, err := docker.Containers(ctx)
	if err != nil {
		return nil
	}
	there := map[string]bool{}
	for _, c := range containers {
		there[c.Service()] = true
	}
	env, why := h.EnvMap(), ""
	if there["decypharr"] && env["TORBOX_API_KEY"] != "" {
		client := &http.Client{Timeout: 20 * time.Second}
		free, known := h.albumFree(env)
		var coming int64
		if there["qbittorrent"] {
			torrents, err := qbitList(ctx, client, qbitURL(apps["qbittorrent"], env), env)
			known = known && err == nil
			for _, t := range torrents {
				coming += max(t.AmountLeft, 0)
			}
		}
		why = wholeHeld(env, known, free, coming)
	}
	w := &wiring.Wirer{Apps: apps, Env: env, HTTP: &http.Client{Timeout: 20 * time.Second}}
	for _, id := range up {
		if !arrAnswers(ctx, w.HTTP, apps[id]) {
			continue // not set up yet, or still starting
		}
		if _, err := w.HoldWhole(ctx, id, why != ""); err != nil {
			h.UI.Warn("%s: its whole-file downloads couldn't be set: %v", apps[id].Name, err)
		}
	}
	rec := loadRequests(h.Root)
	if rec.Whole == why {
		return nil
	}
	rec.Whole = why
	return rec.save(h.Root)
}
