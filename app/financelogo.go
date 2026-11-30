package main

import (
	"context"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/sitelogo"
)

// AppLogo is a company's own logo found on its website: the image as a
// data URL in its own type (the screen makes it a small PNG to keep), and
// the address it came from.
type AppLogo struct {
	Image string `json:"image"`
	From  string `json:"from"`
}

// FinancesFetchLogo finds a company's real logo (Get the real logo, in a
// logo's picker or Finances' Logos), only when asked: from Logo.dev when the
// household added its key (LOGO_DEV_TOKEN, opt-in), else, or when Logo.dev
// has none, from the company's own website; what it finds is kept only in
// the household's plan (internal/sitelogo).
func (a *App) FinancesFetchLogo(site string) (AppLogo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	// Logo.dev first, when the household added its key (opt-in): its logos are clean squares at 256 px. Without
	// one, or with none there for this site, the site's own icon, as before.
	if token := core.Env(a.root)["LOGO_DEV_TOKEN"]; token != "" {
		if l, err := fromLogoDev(ctx, site, token); err == nil {
			return AppLogo(l), nil
		}
	}
	l, err := sitelogo.Fetch(ctx, site)
	return AppLogo(l), err
}

// fromLogoDev is sitelogo.FromLogoDev; the tests answer for it.
var fromLogoDev = sitelogo.FromLogoDev
