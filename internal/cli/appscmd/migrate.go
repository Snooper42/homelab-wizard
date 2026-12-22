package appscmd

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// Migrate moves apps from an old Compose project into the one they belong
// to now: a fresh backup first, then each old container is removed and the
// app started again in its category's project. Data stays where it is:
// the folders under data/ and the named volumes keep their names.
func (h *Cmd) Migrate(ctx context.Context, args []string) error {
	fs := cli.NewFlags("migrate")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	u := h.UI
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	ms := cli.Moves(h.Catalog, containers)
	if len(ms) == 0 {
		u.OK("every app is in its category's project; nothing to move")
		return nil
	}
	u.Title("Move apps into their category projects")
	byProject := map[string][]string{}
	var start []string
	for _, m := range ms {
		byProject[m.App.Project()] = append(byProject[m.App.Project()], m.App.Name())
		if m.Container.Running {
			start = append(start, m.App.ID)
		}
	}
	var projects []string
	for p := range byProject {
		projects = append(projects, p)
	}
	sort.Strings(projects)
	for _, p := range projects {
		u.Info("%s: %s", p, strings.Join(byProject[p], ", "))
	}
	u.Info("each app's container is recreated in its new project, %d of them started again; settings and data stay (data/ folders and volumes keep their names)", len(start))
	u.Info("a backup runs first, as the nightly one does")
	if err := h.GoAhead(*apply, fmt.Sprintf("\nMove %d app(s)?", len(ms))); err != nil {
		return err
	}

	if err := h.Backup().Backup(ctx, []string{"--apply"}); err != nil {
		return fmt.Errorf("the backup before moving failed, so nothing was moved: %w", err)
	}
	gone := map[string]bool{}
	start = nil
	var stopped error
	for _, m := range ms {
		if stopped = ctx.Err(); stopped != nil {
			break
		}
		if _, err := client.Runner.Output(ctx, client.Bin, "rm", "--force", m.Container.Name); err != nil {
			stopped = fmt.Errorf("removing %s: %w", m.Container.Name, err)
			break
		}
		gone[m.Container.Name] = true
		if m.Container.Running {
			start = append(start, m.App.ID)
		}
		u.OK("removed %s (%s moves to %s)", m.Container.Name, m.App.Name(), m.App.Project())
	}
	var left []docker.Container
	for _, c := range containers {
		if !gone[c.Name] {
			left = append(left, c)
		}
	}
	// An interrupted move too: what was removed starts again in its new
	// project, whatever stopped the rest.
	ctx = context.WithoutCancel(ctx)
	if down := h.startMoved(ctx, client, left, start); len(down) > 0 {
		err := fmt.Errorf("moved, but not started: %s; their data is as it was: homelab install %s", strings.Join(down, ", "), strings.Join(down, " "))
		return errors.Join(stopped, err)
	}
	if stopped != nil {
		return fmt.Errorf("%w; %d of %d moved, and running as before; run homelab migrate again for the rest", stopped, len(gone), len(ms))
	}
	u.OK("moved %d app(s); %s now shows them by category", len(ms), h.Host.Runtime)
	return nil
}

// startMoved starts the moved apps, together, then each by itself when that
// fails, so one that can't start leaves no other down. It returns those not
// started.
func (h *Cmd) startMoved(ctx context.Context, client *docker.Client, left []docker.Container, ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	err := h.InstallApps(ctx, client, left, ids)
	if err == nil {
		return nil
	}
	h.UI.Warn("starting the moved apps together: %v", err)
	var down []string
	for _, id := range ids {
		if err := h.InstallApps(ctx, client, left, []string{id}); err != nil {
			h.UI.Warn("%s: %v", id, err)
			down = append(down, id)
		}
	}
	return down
}
