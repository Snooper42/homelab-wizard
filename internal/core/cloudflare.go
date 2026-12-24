package core

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/settings"
)

const tokenKey = "CLOUDFLARE_API_TOKEN"

// cloudflareAPI is Cloudflare's own ("") or, in a test, a stand-in for it.
var cloudflareAPI = ""

// SetCloudflareToken keeps a new Cloudflare API token once Cloudflare has taken it for the homelab's domain: a wrong one
// never replaces the one there is. It is written, never read back or said.
func SetCloudflareToken(ctx context.Context, root, token string) error {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 200 || strings.ContainsAny(token, " \t\r\n\"'\\$") {
		return errors.New("that doesn't look like a Cloudflare token")
	}
	dom := Env(root)["HOMELAB_DOMAIN"]
	if dom == "" {
		return errors.New("no domain is set up yet")
	}
	cf := domain.NewCloudflare(token)
	if cloudflareAPI != "" {
		cf.BaseURL = cloudflareAPI
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := cf.ZoneID(ctx, dom); err != nil {
		return errors.New("Cloudflare didn't take that token for your domain")
	}
	return settings.Save(root, map[string]string{tokenKey: token})
}
