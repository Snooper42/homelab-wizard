package main

import (
	"context"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"strings"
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

// FoundLogos is a round of the logo service: whether it is on (the
// household added LOGO_DEV_TOKEN), Finances as kept after it (none when
// nothing was asked), and why it stopped early, if it did.
type FoundLogos struct {
	On      bool          `json:"on"`
	View    *finance.View `json:"view,omitempty"`
	Stopped string        `json:"stopped,omitempty"`
}

// FinancesFindLogos asks Logo.dev, once each, for the logos Finances has
// none of yet (each payee, account, subscription and bill the page names,
// by its website when known, else its name), and keeps each found in the
// plan, as an image of one's own is; every one asked, found or not, is
// never asked again (Plan.LogosAsked). Without the household's key nothing
// is asked of anyone.
func (a *App) FinancesFindLogos(asks []sitelogo.Ask) (FoundLogos, error) {
	token := core.Env(a.root)["LOGO_DEV_TOKEN"]
	if strings.TrimSpace(token) == "" {
		return FoundLogos{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	v, stopped, err := finance.FindLogos(ctx, a.root, token, asks)
	return FoundLogos{On: true, View: v, Stopped: stopped}, err
}
