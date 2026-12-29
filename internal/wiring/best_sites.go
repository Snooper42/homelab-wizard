package wiring

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// siteApps are the apps that ask the search sites, each with a list of its own of those that failed it.
var siteApps = []string{"prowlarr", "sonarr", "radarr"}

// Sites is how the search sites are, for all of them at once.
type Sites struct {
	Read bool // Prowlarr said
	None bool // none is on there
	Out  bool // every one that is on is blocked, for Prowlarr or for an app that asks through it
}

// Sites asks the apps that are up; it changes nothing and names no site.
func (w *Wirer) Sites(ctx context.Context) (s Sites) {
	p := w.SearchSites(ctx)
	if s.Read = p.Read; !s.Read {
		return s
	}
	s.None, s.Out = p.On == 0, p.On > 0 && p.Working == 0
	for _, app := range siteApps[1:] {
		s.Out = s.Out || !s.None && w.noSites(ctx, app)
	}
	return s
}

// noSites is whether an app says none of its search sites is available: its check is an error then, and a warning with
// only some out.
func (w *Wirer) noSites(ctx context.Context, app string) bool {
	key, err := w.apiKey(app)
	if !w.has(app) || err != nil || key == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var health []struct {
		Source string `json:"source"`
		Type   string `json:"type"`
	}
	if w.call(ctx, app, key, http.MethodGet, "health", nil, &health) != nil {
		return false
	}
	for _, h := range health {
		if (h.Source == "IndexerStatusCheck" || h.Source == "IndexerLongTermStatusCheck") && strings.EqualFold(h.Type, "error") {
			return true
		}
	}
	return false
}

// TestSites has the app that leaves its search sites out try them now, as its own Test All does: one that answers is used
// again at once, where the app would wait up to a day. Each try counts at the site, so only an app with every one out
// asks: Prowlarr first, and the others, which ask through it, once it has one that works.
func (w *Wirer) TestSites(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	test := func(app string) {
		if key, err := w.apiKey(app); err == nil {
			_ = w.call(ctx, app, key, http.MethodPost, "indexer/testall", nil, nil) // refused while one still fails: Sites says how it went
		}
	}
	p := w.SearchSites(ctx)
	if p.On > 0 && p.Working == 0 {
		test(siteApps[0])
		p = w.SearchSites(ctx)
	}
	if p.Working == 0 {
		return
	}
	for _, app := range siteApps[1:] {
		if w.noSites(ctx, app) {
			test(app)
		}
	}
}
