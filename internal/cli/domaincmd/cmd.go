// Package domaincmd is the homelab's network commands (cmd/homelab): homelab
// domain and away (the domain, the tunnel and what is public), tailnet
// (Home mode), adguard and its DNS relay, the watchdog's DNS checks, and
// following the home network when the router moves this machine.
package domaincmd

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// Cmd runs the network commands on a homelab.
type Cmd struct {
	*cli.Homelab
	// DumpBefore dumps the apps' databases before a change that recreates
	// them (cmd/homelab's rollback): Home mode's switch reads it.
	DumpBefore func(ctx context.Context, client *docker.Client, apps []*catalog.App, what string) error
}
