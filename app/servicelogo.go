package main

import (
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/servicelogo"
)

// SubscriptionLogos is the real logo of each paid service Home ›
// Subscriptions names, kept on this computer (internal/servicelogo). With
// the household's Logo.dev key (LOGO_DEV_TOKEN, opt-in) the services not
// asked yet are looked up once, by their websites alone, while the page
// asks again (Finding); without it nothing is asked of anyone. The key
// stays on this computer.
func (a *App) SubscriptionLogos() servicelogo.Logos {
	return servicelogo.Get(a.root, core.Env(a.root)["LOGO_DEV_TOKEN"])
}
