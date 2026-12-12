package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/adopt"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// DockerUsage is what the engine keeps on disk, for people: "images 24.1GB
// (12.3GB unused), build cache 1.1GB (1.1GB unused)".
func DockerUsage(us []docker.Usage) string {
	var parts []string
	for _, u := range us {
		if u.Size == "" || u.Size == "0B" {
			continue
		}
		part := strings.ToLower(u.Type) + " " + u.Size
		if unused := u.Unused(); unused != "" && unused != "0B" {
			part += " (" + unused + " unused)"
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "nothing yet"
	}
	return strings.Join(parts, ", ")
}

// InspectOld reads an old container's image, mounts, and environment.
func InspectOld(ctx context.Context, client *docker.Client, name string) (adopt.Old, bool, error) {
	out, err := client.Runner.Output(ctx, client.Bin, "inspect", name)
	if err != nil {
		return adopt.Old{}, false, fmt.Errorf("inspecting %s: %w", name, err)
	}
	var info []struct {
		Config struct {
			Image string
			Env   []string
		}
		State  struct{ Running bool }
		Mounts []adopt.Mount
	}
	if err := json.Unmarshal(out, &info); err != nil || len(info) == 0 {
		return adopt.Old{}, false, fmt.Errorf("reading docker inspect %s: %v", name, err)
	}
	old := adopt.Old{Name: name, Image: info[0].Config.Image, Mounts: info[0].Mounts, Env: map[string]string{}}
	for _, kv := range info[0].Config.Env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			old.Env[k] = v
		}
	}
	return old, info[0].State.Running, nil
}

// Move is a container still in an old project, and where its app lives now.
type Move struct {
	App       *catalog.App
	Container docker.Container
}

// Moves lists the containers to move into their apps' current projects.
func Moves(c *catalog.Catalog, containers []docker.Container) []Move {
	var out []Move
	for _, ctr := range containers {
		if !catalog.LegacyProjects[ctr.Project()] {
			continue
		}
		a, ok := c.Get(ctr.Service())
		if !ok || a.ID != ctr.Service() || a.Native() != nil || a.Project() == ctr.Project() {
			continue
		}
		out = append(out, Move{a, ctr})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].App.ID < out[j].App.ID })
	return out
}
