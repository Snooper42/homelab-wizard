// Package carecmd is the homelab's care commands (cmd/homelab): doctor,
// validate and docs, report, fix, the weekly clean and the storage care,
// cleanup, updates and upgrade, the kit, setup's checklist and the
// container runtime.
package carecmd

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
)

// Cmd runs the care commands on a homelab. The hooks are what they call in
// other commands (cmd/homelab sets them).
type Cmd struct {
	*cli.Homelab
	// The other groups of commands, as cmd/homelab makes them.
	Backup func() *backupcmd.Cmd
	Domain func() *domaincmd.Cmd
	Jobs   func() *jobscmd.Cmd
	Serve  func() *servecmd.Cmd
	// The apps' commands fix and doctor run: homelab install, up and
	// status, and the status they read (StatusOf).
	Install  func(ctx context.Context, args []string) error
	Up       func(ctx context.Context, args []string) error
	Status   func(ctx context.Context, args []string) error
	StatusOf func(ctx context.Context, all bool) (api.Status, error)
	// ReleaseNotes prints what updating one app brings (homelab updates
	// notes <app>).
	ReleaseNotes func(ctx context.Context, id string) error
}
