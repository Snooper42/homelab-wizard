package cli

import (
	"context"
	"os"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/history"
)

// ActorEnv names who asked for a command run as its own process: a
// phone's call through the companion sets it to the phone's name.
const ActorEnv = "HOMELAB_ACTOR"

// Who is who's doing what this process does: the phone that asked for it,
// else this computer (its window, the menu bar, or a terminal).
func (h *Homelab) Who() string {
	if a := strings.TrimSpace(os.Getenv(ActorEnv)); a != "" {
		return a
	}
	return history.ThisComputer
}

// WhoAsked is who a phone's call came from, by the phone's name; this
// computer when it wasn't a phone's.
func WhoAsked(ctx context.Context) string {
	if d, ok := companion.Caller(ctx); ok && strings.TrimSpace(d.Name) != "" {
		return d.Name
	}
	return history.ThisComputer
}

// Record keeps a line in the record of what was done (internal/history),
// best effort.
func (h *Homelab) Record(kind, app, who, text string) {
	history.Record(h.Root, history.Entry{Kind: kind, App: app, Who: who, Text: text})
}

// AppName is an app's name, or its id when the catalog doesn't know it.
func (h *Homelab) AppName(id string) string {
	if a, ok := h.Catalog.Get(id); ok {
		return a.Name()
	}
	return id
}

// RecordFinances keeps a Finances change, in words only (never an amount),
// and only for the household's own Finances: a member's are theirs.
func (h *Homelab) RecordFinances(froot, who, text string) {
	if froot == h.Root {
		h.Record("finances", "", who, text)
	}
}
