package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/outside"
)

// UptimeKuma is what Uptime Kuma watches beside the homelab's own apps, from
// its last nightly copy, for Home › Your own apps to add to Addresses.
func UptimeKuma(ctx context.Context, root string) (outside.Kuma, error) {
	mine, err := ownPlaces(root)
	if err != nil {
		return outside.Kuma{}, err
	}
	have, err := outside.Addresses(root)
	if err != nil {
		return outside.Kuma{}, err
	}
	return outside.FromKuma(ctx, filepath.Join(root, "recovery-staging", "databases", "uptime-kuma"), have, mine)
}

// ownPlaces says whether a host and port is one of the homelab's own apps:
// by its name among the containers, its address on the household's domain, or
// the port it has on this machine.
func ownPlaces(root string) (func(host string, port int) bool, error) {
	c, err := Catalog(root)
	if err != nil {
		return nil, err
	}
	env := Env(root)
	lookup := func(k string) (string, bool) {
		if v, ok := env[k]; ok {
			return v, true
		}
		return os.LookupEnv(k)
	}
	hosts, ports := map[string]bool{}, map[int]bool{}
	domain := strings.ToLower(env["HOMELAB_DOMAIN"])
	for _, a := range c.Apps {
		hosts[strings.ToLower(a.ID)] = true
		if domain != "" {
			hosts[strings.ToLower(a.Subdomain())+"."+domain] = true
		}
		if n := a.Native(); n != nil {
			ports[n.Port] = true
			continue
		}
		for _, p := range a.Ports {
			if r, err := p.Resolve(lookup); err == nil {
				ports[r.HostPort] = true
			}
		}
	}
	return func(host string, port int) bool {
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return port != 0 && ports[port]
		}
		return hosts[host]
	}, nil
}

// HomepageLinks are the bookmarks of the household's Homepage that Links
// could have, from its bookmarks.yaml.
func HomepageLinks(root string) (outside.Kuma, error) {
	have, err := outside.Addresses(root)
	if err != nil {
		return outside.Kuma{}, err
	}
	return outside.FromHomepage(appdata.Path(root, "homepage", "bookmarks.yaml"), have)
}

// WatchAddresses has the watchdog check several at once, what UptimeKuma
// found.
func WatchAddresses(ctx context.Context, root string, more []outside.Address) error {
	return outside.AddFound(ctx, root, more)
}
