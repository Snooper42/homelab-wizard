package carecmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
)

// Cleanup removes the stopped containers an older setup left behind once
// their apps run in the homelab (after homelab adopt). Volumes go only with
// --volumes, and only when no other container uses them; folders are
// never touched.
func (h *Cmd) Cleanup(ctx context.Context, args []string) error {
	fs := cli.NewFlags("cleanup")
	apply := cli.ApplyFlag(fs)
	withVolumes := fs.Bool("volumes", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	ours := map[string]bool{}
	for _, f := range h.Catalog.Files {
		ours[f.Name] = true
	}
	type old struct{ name, image, app string }
	var olds []old
	seen := map[string]bool{}
	for _, a := range h.Catalog.Apps {
		if st, _ := report.State(a.ID); st != detect.Running {
			continue // only apps the homelab runs itself
		}
		for _, c := range containers {
			if c.Running || ours[c.Project()] || seen[c.Name] {
				continue
			}
			matched := c.Name == a.ID
			for _, m := range report.Matches(a.ID) {
				matched = matched || m.Container.Name == c.Name
			}
			if matched {
				seen[c.Name] = true
				olds = append(olds, old{c.Name, c.Image, a.ID})
			}
		}
	}
	// --json without --apply: the old containers as a plan (Home's Remove old containers sheet), nothing removed.
	if h.UI.JSON && !*apply {
		plan := api.CleanupPlan{Containers: []api.CleanupContainer{}}
		for _, o := range olds {
			plan.Containers = append(plan.Containers, api.CleanupContainer{Name: o.name, Image: o.image, App: o.app, AppName: h.AppName(o.app)})
		}
		cli.Emit(h.UI, "cleanup-plan", plan)
		return nil
	}
	var volumes, kept []string
	if *withVolumes {
		for _, o := range olds {
			info, _, err := cli.InspectOld(ctx, client, o.name)
			if err != nil {
				return err
			}
			for _, m := range info.Mounts {
				if m.Type != "volume" || m.Name == "" {
					continue
				}
				out, _ := client.Runner.Output(ctx, client.Bin, "ps", "--all", "--filter", "volume="+m.Name, "--format", "{{.Names}}")
				shared := false
				for _, user := range strings.Fields(string(out)) {
					shared = shared || !seen[user]
				}
				if shared {
					kept = append(kept, m.Name)
				} else {
					volumes = append(volumes, m.Name)
				}
			}
		}
	}

	u := h.UI
	u.Title("Clean up")
	if len(olds) == 0 {
		u.Println("Nothing to clean up: no stopped container belongs to an app the homelab now runs.")
		return nil
	}
	for _, o := range olds {
		u.Info("remove container %s %s", o.name, u.Dim("("+o.image+"; the homelab runs "+o.app+")"))
	}
	for _, v := range volumes {
		u.Info("remove volume %s", v)
	}
	for _, v := range kept {
		u.Info("keep volume %s %s", v, u.Dim("(another container uses it)"))
	}
	if !*withVolumes {
		u.Printf("  %s\n", u.Dim("Their volumes stay; add --volumes to remove them too (only after checking the apps in the homelab)."))
	}
	u.Printf("  %s\n", u.Dim("Folders the old containers used are never touched; delete them yourself when sure."))
	if err := h.GoAhead(*apply, fmt.Sprintf("\nRemove %d container(s) and %d volume(s)?", len(olds), len(volumes))); err != nil {
		return err
	}
	names := make([]string, len(olds))
	for i, o := range olds {
		names[i] = o.name
	}
	if _, err := client.Runner.Output(ctx, client.Bin, append([]string{"rm"}, names...)...); err != nil {
		return fmt.Errorf("removing containers: %w", err)
	}
	u.OK("removed %d container(s)", len(names))
	if len(volumes) > 0 {
		if _, err := client.Runner.Output(ctx, client.Bin, append([]string{"volume", "rm"}, volumes...)...); err != nil {
			return fmt.Errorf("removing volumes: %w", err)
		}
		u.OK("removed %d volume(s)", len(volumes))
	}
	return nil
}
