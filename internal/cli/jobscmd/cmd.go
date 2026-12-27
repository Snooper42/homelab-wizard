// Package jobscmd is the homelab's background jobs (cmd/homelab): the agent,
// the watchdog with its healing and restart loops, homelab schedule, awake
// and the battery saver, the drives waited for, quit and resume, notify,
// the weekly summary (digest), outside stacks, and memory and usage.
package jobscmd

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Cmd runs the background jobs on a homelab. The hooks are what they call
// in other commands (cmd/homelab sets them).
type Cmd struct {
	*cli.Homelab
	// The other groups of commands, as cmd/homelab makes them.
	Backup func() *backupcmd.Cmd
	Domain func() *domaincmd.Cmd
	Links  func() *linkscmd.Cmd
	Serve  func() *servecmd.Cmd
	// AlertFilling warns when a disk is filling (the watchdog's storage
	// check); StartApps starts apps of one Compose project (the battery
	// saver's and stopped apps' way back).
	AlertFilling func(ctx context.Context, vols []diskspace.Volume, env map[string]string)
	// Rejoin brings back the apps cut off from the network they share.
	Rejoin    func(ctx context.Context, client *docker.Client, through []string) []string
	StartApps func(ctx context.Context, client *docker.Client, p docker.Project, profiles []string, action string, ids []string) error
	// Here runs another homelab command in this process, saying what it says
	// to u: the agent's always-on parts, one program rather than one each.
	Here func(ctx context.Context, u *ui.UI, args ...string) error
}
