package cli

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
)

// CheckDisks reads the disks; tests replace it.
var CheckDisks = diskspace.Check

// DuplicatiLogin signs in to this machine's Duplicati (DUPLICATI_PORT, DUPLICATI_PASSWORD).
func (h *Homelab) DuplicatiLogin(ctx context.Context) (*duplicati.Client, error) {
	env := h.EnvMap()
	port := env["DUPLICATI_PORT"]
	if port == "" {
		port = "8200"
	}
	return duplicati.Login(ctx, "http://127.0.0.1:"+port, env["DUPLICATI_PASSWORD"])
}

// HouseholdApp reports an app the household itself uses (not the
// machinery behind it), for welcome pages and people's start pages.
func HouseholdApp(a *catalog.App) bool {
	if !a.HasWeb() || a.Internal() || a.Meta.Admin || a.ID == "homepage" {
		return false
	}
	switch a.Meta.Category {
	case "network", "system":
		return false
	case "security":
		return a.ID == "vaultwarden"
	}
	return true
}
