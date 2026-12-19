// Package appscmd is the homelab's app commands (cmd/homelab): status, apps
// and bundles, plan, up and install, start, stop, restart, update and
// remove, logs and compose, adopt, custom apps, history, migrate, the
// household's people and their accounts, pin, sign-ups, single sign-on,
// a command's turn, uninstall, and wire (Connect apps).
package appscmd

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/releases"
)

// Cmd runs the app commands on a homelab. The hooks are what they call in
// other commands (cmd/homelab sets them).
type Cmd struct {
	*cli.Homelab
	// The other groups of commands, as cmd/homelab makes them.
	Backup func() *backupcmd.Cmd
	Domain func() *domaincmd.Cmd
	Jobs   func() *jobscmd.Cmd
	Media  func() *mediacmd.Cmd
	Serve  func() *servecmd.Cmd
	// From notes.go (beside the Ollama explanations, which stay in
	// cmd/homelab): homelab logs --explain, and what an update brings.
	ExplainLogs func(ctx context.Context, client *docker.Client, a *catalog.App, logArgs []string) error
	WhatsNew    func(ctx context.Context, ids []string)
	// Previews are what updating each of ids brings, from their projects' releases (update --all --json).
	Previews func(ctx context.Context, ids []string) []releases.Preview
}
