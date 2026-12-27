// Command homelab runs the homelab on macOS (OrbStack) or Linux (Docker
// Engine): it starts the
// baseline, slots in optional apps, wires up the domain, and runs the
// scheduled jobs (backups, watchdog). compose.yaml and stacks/*/compose.yaml
// are the catalog.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/homelabcmd"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() { os.Exit(program(os.Args[1:])) }

// program is the whole of it with these arguments, and the code it exits with.
func program(args []string) int {
	// A closed terminal (SIGHUP) cancels like Ctrl-C, so cleanups such as
	// closing Vaultwarden sign-ups still run. Output to a reader that went
	// away (the app quit) is dropped instead of killing the command.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	signal.Ignore(syscall.SIGPIPE)
	cli.Version = version
	return around(ctx, stop, args, func() int { return homelabcmd.Run(ctx, ui.New(), args) })
}
