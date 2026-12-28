// Package backupcmd is the homelab's data commands (cmd/homelab): homelab
// backup and its nightly run, backup-check, restore-test, duplicati, kopia,
// rebuild, rollback and the copies kept before updates, db, move, export,
// verify-live and the recovery kit.
package backupcmd

import (
	"context"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/storage"
)

// Cmd runs the data commands on a homelab. The hooks are what they call in
// other commands (cmd/homelab sets them).
type Cmd struct {
	*cli.Homelab
	// The nightly run's extras: what grew, the weekly clean, Finances'
	// reminders, and the weekly summary.
	RecordGrowth     func(rec storage.Record, now time.Time)
	WeeklyClean      func(ctx context.Context, client *docker.Client, report *detect.Report, containers []docker.Container, now time.Time)
	FinanceReminders func(ctx context.Context, now time.Time)
	SendWeekly       func(ctx context.Context)
	// Move's: the jobs' schedule (homelab schedule), and starting apps
	// with the install flow, applied.
	Schedule     func(ctx context.Context, args []string) error
	InstallApply func(ctx context.Context, ids []string, title string) error
	// within hears how far a backup is that is one step of a longer job
	// (move out), whose bar its own steps would turn back.
	within func(n, total int)
}
