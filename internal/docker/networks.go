package docker

import (
	"context"
	"fmt"
	"strings"
)

// The tunnel's own network (N21): cloudflared alone, at TunnelAddress, and
// the proxy, which takes a visitor's address from CF-Connecting-IP only
// when the request comes from TunnelAddress (dockerfiles/npm-crowdsec
// homelab-init.sh). Its subnet is fixed, from a range homes and Docker do
// not hand out (RFC 2544's), and Docker gives the proxy an address from
// TunnelRange, so TunnelAddress is cloudflared's whatever starts first.
const (
	TunnelNetwork = "homelab-tunnel"
	TunnelSubnet  = "198.18.89.0/29"
	TunnelRange   = "198.18.89.4/30"
	TunnelAddress = "198.18.89.2"
)

// The front network (backlog item 68): the apps that believe a forwarded
// visitor's address and scheme (Nextcloud, Firefly III and its importer)
// are on it and not on the shared homelab network, so the proxy and
// Tailscale Serve reach them only from their fixed addresses here, the
// only ones those apps trust. A device at home that sends X-Forwarded-For
// to an app's own port arrives from Docker's gateway, which is trusted no
// more, and so does every other app.
const (
	FrontNetwork      = "homelab-front"
	FrontSubnet       = "198.18.89.16/28"
	FrontRange        = "198.18.89.24/29"
	FrontProxyAddress = "198.18.89.18"
	FrontServeAddress = "198.18.89.19"
)

// fixedNetworks are the external networks made with settings of their
// own, and the settings.
var fixedNetworks = map[string][]string{
	TunnelNetwork: {"--subnet", TunnelSubnet, "--ip-range", TunnelRange},
	FrontNetwork:  {"--subnet", FrontSubnet, "--ip-range", FrontRange},
}

// EnsureNetwork creates an external network if it does not exist yet.
func (c *Client) EnsureNetwork(ctx context.Context, name string) (created bool, err error) {
	if _, err := c.Runner.Output(ctx, c.Bin, "network", "inspect", name); err == nil {
		return false, nil
	}
	if _, err := c.Runner.Output(ctx, c.Bin, append([]string{"network", "create", name}, fixedNetworks[name]...)...); err != nil {
		return false, err
	}
	return true, nil
}

// ensureFixedNetworks makes the networks with fixed settings before a
// project starts: an install made before one existed has none, and the
// proxy's project names it, however the project is started (up, update,
// heal, a rollback).
func (c *Client) ensureFixedNetworks(ctx context.Context) error {
	for name := range fixedNetworks {
		if _, err := c.EnsureNetwork(ctx, name); err != nil {
			return fmt.Errorf("making the %s network (%s): %w", name, strings.Join(fixedNetworks[name], " "), err)
		}
	}
	return nil
}
