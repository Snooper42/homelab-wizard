package linkscmd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

const (
	// sitesOutFor is how long every search site is out before they are tested by itself, and sitesAgain how often after.
	sitesOutFor = 30 * time.Minute
	sitesAgain  = 6 * time.Hour
	// sitesSaid is how long they are out before it is said.
	sitesSaid = 90 * time.Minute
)

// sitesOut is kept in data/search-sites.json while no search site can be asked.
type sitesOut struct {
	Since  time.Time `json:"since"`
	Tested time.Time `json:"tested,omitzero"`
	Said   string    `json:"said,omitempty"`
}

func sitesPath(root string) string { return filepath.Join(root, "data", "search-sites.json") }

// vpnDown is whether the search sites are asked through the VPN and it isn't up.
func (h *Cmd) vpnDown(report *detect.Report) bool {
	if !catalog.SearchThroughVPN(compose.MapLookup(h.EnvMap())) {
		return false
	}
	c, up := cli.RunningContainer(report, catalog.VPNApp)
	return !up || c.Health == "unhealthy" || c.Health == "starting"
}

// sitesCheck is what to say of the search sites, "" when at least one works. With repair they are tested first. known is
// false when Prowlarr can't be asked and nothing was said before: at rest, what was said stays said.
func (h *Cmd) sitesCheck(ctx context.Context, report *detect.Report, repair bool, now time.Time) (said string, known bool) {
	var kept sitesOut
	if b, err := lockedfile.Read(sitesPath(h.Root)); err == nil {
		_ = json.Unmarshal(b, &kept)
	}
	if _, up := cli.RunningContainer(report, "prowlarr"); !up {
		return kept.Said, kept.Said != ""
	}
	if h.vpnDown(report) {
		return "", true // the VPN they are asked through is down: its own row says so
	}
	w, err := h.wirer(ctx)
	if err != nil {
		return kept.Said, kept.Said != ""
	}
	s := w.Sites(ctx)
	if !s.Read {
		return kept.Said, kept.Said != ""
	}
	b := wiring.LoadBest(wiring.BestPath(h.Root))
	none := s.None && b.On && len(b.Titles) > 0 // with nothing asked for, a homelab with no site yet is Setup's to say
	if !s.Out && !none {
		_ = os.Remove(sitesPath(h.Root))
		return "", true
	}
	if kept.Since.IsZero() {
		kept.Since = now
	}
	if s.Out && repair && now.Sub(kept.Since) >= sitesOutFor && now.Sub(kept.Tested) >= sitesAgain {
		w.TestSites(ctx)
		kept.Tested = now
		if s = w.Sites(ctx); s.Read && !s.Out && !s.None {
			_ = os.Remove(sitesPath(h.Root))
			return "", true
		}
	}
	if kept.Said = ""; now.Sub(kept.Since) >= sitesSaid {
		if kept.Said = "no search site answers"; none {
			kept.Said = "no search site is on in Prowlarr"
		}
	}
	if repair {
		data, _ := json.Marshal(kept)
		if err := lockedfile.Write(sitesPath(h.Root), append(data, '\n'), 0o600); err != nil {
			h.UI.Warn("could not keep how the search sites are: %v", err)
		}
	}
	return kept.Said, true
}
