package backupcmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// nightContainer begins the name of the throwaway PostgreSQL a check makes.
const nightContainer = "homelab-night-"

// NightLeft is whether a check of a night was cut short (the power, a kill)
// and left what it had brought back.
func NightLeft(root string) bool {
	left, _ := os.ReadDir(cli.NightDir(root))
	return len(left) > 0
}

// ClearNight removes what checks cut short left: first what was brought back,
// which may be a password vault, then their databases. The caller holds the
// turn, so no check is running. A database that can't be removed now keeps
// its app's empty folder, so that NightLeft still says so.
func (h *Cmd) ClearNight(ctx context.Context) error {
	left, err := os.ReadDir(cli.NightDir(h.Root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var failed []error
	for _, e := range left {
		dir := h.StagingDir("night", e.Name())
		if err := ClearRestore(dir); err != nil {
			// Not what it says: it names a file, and the files may be a vault's.
			failed = append(failed, fmt.Errorf("what a check brought back is still in %s: delete that folder", h.Rel(dir)))
			continue
		}
		if err := h.clearNightDatabase(ctx, e.Name()); err != nil {
			_ = os.Mkdir(dir, 0o700)
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// clearNightDatabase removes the database a check of app made, if it is there.
// Only an app with a PostgreSQL has one, so no other waits for Docker.
func (h *Cmd) clearNightDatabase(ctx context.Context, app string) error {
	a, ok := h.Catalog.Get(app)
	if !ok || !slices.ContainsFunc(a.DependsOn, func(id string) bool { d, ok := h.Catalog.Get(id); return ok && d.Meta.Dump == "postgres" }) {
		return nil
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	for _, c := range containers {
		if strings.TrimPrefix(c.Name, "/") == nightContainer+app {
			return removeNightDatabase(ctx, client, app)
		}
	}
	return nil
}

func removeNightDatabase(ctx context.Context, client *docker.Client, app string) error {
	_, err := client.Runner.Output(ctx, client.Bin, "rm", "--force", "--volumes", nightContainer+app)
	return err
}
