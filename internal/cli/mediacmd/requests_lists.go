package mediacmd

import (
	"time"

	"github.com/Snooper42/homelab-wizard/internal/requests"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// listHeld is why no list goes on now, and until when; "" when it may. links is whether films and TV come as links:
// those need only what the apps leave free, whole files the room wholeHeld wants.
func listHeld(env map[string]string, links, known bool, free uint64, rest, now time.Time) (string, time.Time) {
	need := uint64(wiring.ImportMinimumGB(env)) << 30 // #nosec G115 -- not negative
	if !links {
		need += wholeRoom
	}
	switch {
	case !known:
		return requests.HeldDrive, time.Time{}
	case free < need:
		return requests.HeldRoom, time.Time{}
	case links && rest.After(now):
		return requests.HeldTorBox, rest
	}
	return "", time.Time{}
}

// feedList asks for the next title of a list from Library's Requests page, once its turn has come.
func (h *Cmd) feedList(apps map[string]wiring.App, now time.Time) {
	if !requests.ListsWait(h.Root) {
		return
	}
	env := h.EnvMap()
	_, links := apps["decypharr"]
	links = links && env["TORBOX_API_KEY"] != ""
	free, known := h.albumFree(env)
	held, until := listHeld(env, links, known, free, wiring.LoadBest(wiring.BestPath(h.Root)).Rest, now)
	if err := requests.Feed(h.Root, held, until, now); err != nil {
		h.UI.Warn("Requests: the list couldn't go on: %v", err)
	}
}
