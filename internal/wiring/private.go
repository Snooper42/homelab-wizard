package wiring

import (
	"context"

	"errors"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"strings"
	"time"
)

// gluetunIPFile is where Gluetun writes the address it reached the internet
// from, asked through the tunnel, each time the VPN connects, and empties
// when it stops (PUBLICIP_FILE, in its /gluetun folder so this computer can
// read it).
const gluetunIPFile = "ip"

// vpnInterface is the tunnel Gluetun brings up (its VPN_INTERFACE default),
// the one network qBittorrent is tied to.
const vpnInterface = "tun0"

// OwnNetwork is what is wrong when qBittorrent isn't in the VPN's network.
const OwnNetwork = "qBittorrent has a network of its own, not the VPN's: its downloads could leave through your home connection. Its compose file should say network_mode: service:gluetun."

// Privacy is whether qBittorrent's downloads leave only through the VPN,
// in words for Setup and qBittorrent's page.
type Privacy struct {
	Private bool   `json:"private"`
	Said    string `json:"said"`
	// Fix is "wire" when Connect apps puts it right, FixQbitPassword when qBittorrent's password isn't the one here.
	Fix string `json:"fix,omitempty"`
	// Read: they could be asked, so Said is how things are. Not when
	// qBittorrent isn't running (it rests by day), refused homelab's
	// sign-in, or didn't answer.
	Read bool `json:"-"`
	// VPNOff: Gluetun isn't running, whoever stopped it.
	VPNOff bool `json:"-"`
	// Search says where Prowlarr's searches leave from (searching through
	// the VPN, catalog.SearchThroughVPN); "" while Prowlarr isn't running.
	Search string `json:"search,omitempty"`
}

// Privacy checks that the downloads are private (arr-loop item 2), from
// what Gluetun and qBittorrent say, asking no outside service: qBittorrent
// lives in Gluetun's network (whose firewall lets nothing out but the
// tunnel), the VPN is connected, and qBittorrent is tied to the tunnel, so
// it uses no other network even if the firewall were open. It changes
// nothing, and tries qBittorrent once rather than waiting for it.
func (w *Wirer) Privacy(ctx context.Context) Privacy {
	p := w.downloadsPrivate(ctx)
	p.Search = w.searchPrivate()
	return p
}

// searchPrivate says where the searches leave from: Prowlarr in Gluetun's
// network goes through the tunnel, as qBittorrent does.
func (w *Wirer) searchPrivate() string {
	p, ok := w.Apps["prowlarr"]
	switch {
	case !ok:
		return ""
	case p.Stale != "":
		return p.Stale
	case strings.Contains(p.Internal, "//gluetun:"):
		if s, ok := w.Apps[catalog.SolverApp]; ok && !s.Tunnel {
			return "FlareSolverr still opens the search sites that check for a browser from your home connection: it hasn't moved behind the VPN yet. Fix it on Home (or homelab fix) starts it again on its new settings."
		}
		return "Searching goes through ProtonVPN too: the search sites see its address, not yours."
	case w.searchMeant():
		// The setting is on, but this Prowlarr was made before it.
		return "Searching still leaves through your home connection: Prowlarr hasn't moved behind the VPN yet. Fix it on Home (or homelab fix) starts it again on its new settings."
	}
	return "Searching leaves through your home connection: the search sites see your address. Turn on Search through the VPN in Settings to change that (it needs the ProtonVPN key)."
}

// downloadsPrivate is the downloads' half of Privacy.
func (w *Wirer) downloadsPrivate(ctx context.Context) Privacy {
	q, ok := w.Apps["qbittorrent"]
	switch {
	case !ok:
		return Privacy{Said: "qBittorrent isn't running, so nothing is downloading."}
	case !strings.Contains(q.Internal, "//gluetun:"):
		return Privacy{Read: true, Said: OwnNetwork}
	}
	if _, ok := w.Apps["gluetun"]; !ok {
		return Privacy{Read: true, VPNOff: true, Said: "The VPN isn't running, so qBittorrent has no network: nothing downloads, and nothing leaves through your home connection. Start Gluetun on Home."}
	}
	if !w.vpnConnected() {
		return Privacy{Read: true, Said: "The VPN hasn't connected yet: nothing downloads until it does, and nothing leaves through your home connection meanwhile."}
	}
	if w.Env["QBITTORRENT_PASSWORD"] == "" {
		return Privacy{Said: "Can't ask qBittorrent which network it uses: " + qbitSignInHelp + "."}
	}
	once := *w
	once.Wait = 0
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sid, err := once.qbitSignIn(ctx)
	var prefs map[string]any
	if err == nil {
		err = once.qbitCall(ctx, sid, "app/preferences", nil, &prefs)
	}
	var refused *qbitRefused
	switch {
	case errors.As(err, &refused) && refused.fix != "":
		return Privacy{Said: "Can't ask qBittorrent: its password isn't the one homelab has. The VPN is connected, and qBittorrent has no other network.", Fix: refused.fix}
	case errors.As(err, &refused):
		return Privacy{Said: "Can't ask qBittorrent which network it uses. " + refused.why}
	case errors.Is(err, errQbitSignIn):
		return Privacy{Said: "Can't ask qBittorrent which network it uses: it refused the sign-in. Check QBITTORRENT_PASSWORD (and QBITTORRENT_USER) in Settings."}
	case err != nil:
		return Privacy{Said: "Can't ask qBittorrent which network it uses: it didn't answer."}
	}
	if iface, _ := prefs["current_network_interface"].(string); iface != vpnInterface {
		return Privacy{Read: true, Said: "The VPN is connected, but qBittorrent isn't tied to the VPN's tunnel yet. Connect apps ties it.", Fix: "wire"}
	}
	return Privacy{Read: true, Private: true, Said: "qBittorrent's downloads leave only through ProtonVPN, never your home connection."}
}

// vpnConnected reports whether Gluetun has an address from the tunnel now.
func (w *Wirer) vpnConnected() bool {
	dir := w.Apps["gluetun"].ConfigDir
	if dir == "" {
		return false
	}
	data, err := lockedfile.ReadIn(dir, gluetunIPFile)
	return err == nil && strings.TrimSpace(string(data)) != ""
}

// searchMeant is whether the settings put Prowlarr behind the VPN
// (catalog.SearchThroughVPN), whatever its container does today.
func (w *Wirer) searchMeant() bool {
	return catalog.SearchThroughVPN(compose.MapLookup(w.Env))
}
