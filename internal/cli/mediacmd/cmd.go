// Package mediacmd is the homelab's media commands (cmd/homelab): homelab
// media, Tidy Up's engines, inbox and lock, its health and the Tdarr battery
// hold, and homelab homepage.
package mediacmd

import (
	"github.com/Snooper42/homelab-wizard/internal/cli"
)

// Cmd runs the media commands on a homelab.
type Cmd struct {
	*cli.Homelab
}
