package main

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// migrate moves apps from an old Compose project into the one they belong
// to now: a fresh backup first, then each old container is removed and the
// app started again in its category's project. Data stays where it is:
// the folders under data/ and the named volumes keep their names.
func (h *homelab) migrate(ctx context.Context, args []string) error {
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

	if err := h.backupCmd().Backup(ctx, []string{"--apply"}); err != nil {
		return fmt.Errorf("the backup before moving failed, so nothing was moved: %w", err)
	}
	for _, m := range ms {
		if _, err := client.Runner.Output(ctx, client.Bin, "rm", "--force", m.Container.Name); err != nil {
			return fmt.Errorf("removing %s: %w (the apps moved so far start with homelab up)", m.Container.Name, err)
		}
		u.OK("removed %s (%s moves to %s)", m.Container.Name, m.App.Name(), m.App.Project())
	}
	if len(start) > 0 {
		containers, err = client.Containers(ctx)
		if err != nil {
			return err
		}
		removed := map[string]bool{}
		for _, m := range ms {
			removed[m.Container.Name] = true
		}
		var left []docker.Container
		for _, c := range containers {
			if !removed[c.Name] {
				left = append(left, c)
			}
		}
		if err := h.InstallApps(ctx, client, left, start); err != nil {
			return fmt.Errorf("starting the moved apps: %w (homelab up starts the baseline; homelab install <app> the others)", err)
		}
	}
	u.OK("moved %d app(s); %s now shows them by category", len(ms), h.Host.Runtime)
	return nil
}
