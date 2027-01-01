package appscmd

import (
	"context"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/imagecheck"
	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
)

// ImageCheck fetches the daily list of critical security holes in the catalog's images, once its signature shows the
// project made it. Tests stand in for it.
var ImageCheck = func(ctx context.Context) ([]byte, error) {
	return selfupdate.ImageCheck(ctx, "Snooper42/homelab-wizard")
}

// closedHoles says of an app which critical security holes its update closes, from the daily image check. The list is
// compared here: nobody is told which apps run.
func (h *Cmd) closedHoles(ctx context.Context) func(id string) []string {
	none := func(string) []string { return nil }
	client, err := h.Docker(ctx)
	if err != nil {
		return none
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return none
	}
	now := time.Now()
	list, ok := imagecheck.Keep(ctx, h.Root, now, ImageCheck)
	if !ok {
		return none
	}
	report := detect.Analyze(h.Catalog, containers)
	return func(id string) []string {
		ctr, running := cli.RunningContainer(report, id)
		if !running {
			return nil
		}
		here, err := client.RepoDigests(ctx, ctr.ImageID)
		if err != nil || len(here) == 0 {
			return nil // built here, or not known
		}
		return list.Of(ctr.Image, here, now).Fixes
	}
}
