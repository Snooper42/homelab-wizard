package main

import "github.com/Snooper42/homelab-wizard/internal/core"

// SetCloudflareToken keeps a new Cloudflare API token once Cloudflare has
// taken it for the homelab's domain (Home's Renew, when the one saved is
// refused).
func (a *App) SetCloudflareToken(token string) error {
	return core.SetCloudflareToken(a.ctx, a.root, token)
}
