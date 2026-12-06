package domaincmd

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/domain"
)

// LanAddress is this machine's address on the home network (tests replace
// it).
var LanAddress = domain.LANAddress

// FollowHome moves the apps' names when the router has given this machine
// another address on the home network: AdGuard's *.domain rewrite and the
// Cloudflare record, whichever domain setup wrote (domain.Home). With the
// names on this machine's own Tailscale address (NAMES_ON_TAILNET), AdGuard's
// rewrite follows that address instead, and the Cloudflare record alone
// follows the home one. It returns what it moved; what fails is tried again
// on the next run.
func (h *Cmd) FollowHome(ctx context.Context, env map[string]string) []string {
	dom := env["HOMELAB_DOMAIN"]
	path := domain.HomePath(h.Root)
	home := domain.LoadHome(path)
	if dom == "" || home.Address == "" {
		return nil
	}
	onTailnet := NamesOnTailnet(env)
	var moved []string
	save := false
	if onTailnet && home.AdGuard && home.Tailnet != "" && env["ADGUARD_PASSWORD"] != "" {
		// A new Tailscale address is rare (signing the machine out and in
		// again); when Tailscale is off, the names stay where they are.
		if ts := HostTailnetIP(ctx); ts != "" && ts != home.Tailnet {
			ag := domain.NewAdGuard("http://127.0.0.1:"+env["ADGUARD_PORT"], env["ADGUARD_USER"], env["ADGUARD_PASSWORD"])
			h.keepAdguardCopy(env)
			if _, err := ag.UpsertRewrite(ctx, "*."+dom, ts); err != nil {
				h.UI.Warn("AdGuard Home still sends *.%s to %s: %v", dom, home.Tailnet, err)
			} else {
				moved = append(moved, "AdGuard Home: *."+dom+" → "+ts)
				home.Tailnet, save = ts, true
			}
		}
	}
	ip, err := LanAddress()
	if err == nil && home.Follows(ip) {
		done := true
		if home.AdGuard && !onTailnet && env["ADGUARD_PASSWORD"] != "" {
			ag := domain.NewAdGuard("http://127.0.0.1:"+env["ADGUARD_PORT"], env["ADGUARD_USER"], env["ADGUARD_PASSWORD"])
			h.keepAdguardCopy(env)
			if _, err := ag.UpsertRewrite(ctx, "*."+dom, ip); err != nil {
				h.UI.Warn("AdGuard Home still sends *.%s to %s: %v", dom, home.Address, err)
				done = false
			} else {
				moved = append(moved, "AdGuard Home: *."+dom+" → "+ip)
			}
		}
		if home.Cloudflare && env["CLOUDFLARE_API_TOKEN"] != "" {
			cf := domain.NewCloudflare(env["CLOUDFLARE_API_TOKEN"])
			cf.BaseURL = cli.CloudflareAPI
			if _, err := domain.HomeRecord(ctx, cf, dom, ip); err != nil {
				h.UI.Warn("Cloudflare still sends *.%s to %s: %v", dom, home.Address, err)
				done = false
			} else {
				moved = append(moved, "Cloudflare DNS: *."+dom+" → "+ip)
			}
		}
		if done {
			home.Address, save = ip, true
		}
	}
	if save {
		if err := home.Save(path); err != nil {
			h.UI.Warn("could not keep the new address: %v", err)
		}
	}
	return moved
}
