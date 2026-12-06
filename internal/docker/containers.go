package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PublishedPort is a host port bound by a container.
type PublishedPort struct {
	HostIP   string
	HostPort int
	Port     int // container port
	Protocol string
}

// Container is the subset of docker inspect the CLI uses.
type Container struct {
	ID      string
	Name    string
	Image   string // what it was started from, e.g. lscr.io/linuxserver/sonarr:latest
	ImageID string // the image it runs, sha256:…
	State   string
	Running bool
	Health  string // "healthy", "unhealthy", "starting", or "" without a healthcheck
	Labels  map[string]string
	Ports   []PublishedPort
	// StartedAt is when the container last started; Restarts counts the
	// times its restart policy restarted it (a crash loop shows here).
	StartedAt time.Time
	Restarts  int
	// Why it last stopped: the error Docker gave when it could not start it
	// (a missing folder, say), its exit code, whether the system stopped it
	// for running out of memory, and when it stopped (zero: never).
	Error      string
	ExitCode   int
	OOMKilled  bool
	FinishedAt time.Time
	// RestartPolicy is "unless-stopped", "always", "no", or "on-failure".
	RestartPolicy string
	// NetworkMode is its network: a network's name ("homelab", "bridge"),
	// or "container:<id>" when it lives in another container's network
	// (network_mode: service:gluetun); "" when the engine didn't say.
	NetworkMode string
	// Binds are the folders on this machine mounted into it.
	Binds []string
	// Mounts are its folders and named volumes, with where they appear
	// inside and whether it can write to them.
	Mounts []Mount
}

// Mount is one of a container's mounts: a folder on this machine (bind,
// Source) or a named volume (volume, Name).
type Mount struct {
	Type     string
	Name     string
	Source   string
	Target   string
	Writable bool
}

// Project returns the compose project label.
func (c Container) Project() string { return c.Labels["com.docker.compose.project"] }

// Service returns the compose service label.
func (c Container) Service() string { return c.Labels["com.docker.compose.service"] }

// Containers lists every container (running or not).
func (c *Client) Containers(ctx context.Context) ([]Container, error) {
	if cs, ok := c.apiContainers(ctx); ok {
		return cs, nil
	}
	out, err := c.Runner.Output(ctx, c.Bin, "ps", "--all", "--quiet", "--no-trunc")
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		return nil, nil
	}
	data, err := c.Runner.Output(ctx, c.Bin, append([]string{"inspect"}, ids...)...)
	if err != nil {
		return nil, err
	}
	return ParseInspect(data)
}

// ParseInspect decodes `docker inspect` output.
func ParseInspect(data []byte) ([]Container, error) {
	var raw []struct {
		ID           string `json:"Id"`
		Name         string `json:"Name"`
		ImageID      string `json:"Image"`
		RestartCount int    `json:"RestartCount"`
		HostConfig   struct {
			RestartPolicy struct {
				Name string `json:"Name"`
			} `json:"RestartPolicy"`
			NetworkMode string `json:"NetworkMode"`
		} `json:"HostConfig"`
		Mounts []struct {
			Type        string `json:"Type"`
			Name        string `json:"Name"`
			Source      string `json:"Source"`
			Destination string `json:"Destination"`
			RW          bool   `json:"RW"`
		} `json:"Mounts"`
		Config struct {
			Image  string            `json:"Image"`
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
		State struct {
			Status     string `json:"Status"`
			Running    bool   `json:"Running"`
			StartedAt  string `json:"StartedAt"`
			Error      string `json:"Error"`
			ExitCode   int    `json:"ExitCode"`
			OOMKilled  bool   `json:"OOMKilled"`
			FinishedAt string `json:"FinishedAt"`
			Health     *struct {
				Status string `json:"Status"`
			} `json:"Health"`
		} `json:"State"`
		NetworkSettings struct {
			Ports map[string][]struct {
				HostIP   string `json:"HostIp"`
				HostPort string `json:"HostPort"`
			} `json:"Ports"`
		} `json:"NetworkSettings"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("docker inspect: %w", err)
	}
	out := make([]Container, 0, len(raw))
	for _, r := range raw {
		c := Container{
			ID:        r.ID,
			Name:      strings.TrimPrefix(r.Name, "/"),
			Image:     r.Config.Image,
			ImageID:   r.ImageID,
			State:     r.State.Status,
			Running:   r.State.Running,
			Labels:    r.Config.Labels,
			Restarts:  r.RestartCount,
			Error:     r.State.Error,
			ExitCode:  r.State.ExitCode,
			OOMKilled: r.State.OOMKilled,

			RestartPolicy: r.HostConfig.RestartPolicy.Name,
			NetworkMode:   r.HostConfig.NetworkMode,
		}
		for _, m := range r.Mounts {
			if m.Type == "bind" && m.Source != "" {
				c.Binds = append(c.Binds, m.Source)
			}
			c.Mounts = append(c.Mounts, Mount{Type: m.Type, Name: m.Name, Source: m.Source, Target: m.Destination, Writable: m.RW})
		}
		// A container that never started reports 0001-01-01.
		if t, err := time.Parse(time.RFC3339Nano, r.State.StartedAt); err == nil && t.Year() > 1 {
			c.StartedAt = t
		}
		if t, err := time.Parse(time.RFC3339Nano, r.State.FinishedAt); err == nil && t.Year() > 1 {
			c.FinishedAt = t
		}
		if r.State.Health != nil {
			c.Health = r.State.Health.Status
		}
		if c.Labels == nil {
			c.Labels = map[string]string{}
		}
		keys := make([]string, 0, len(r.NetworkSettings.Ports))
		for k := range r.NetworkSettings.Ports {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			portStr, proto, _ := strings.Cut(k, "/")
			cport, _ := strconv.Atoi(portStr)
			for _, b := range r.NetworkSettings.Ports[k] {
				hp, err := strconv.Atoi(b.HostPort)
				if err != nil || hp == 0 {
					continue
				}
				c.Ports = append(c.Ports, PublishedPort{HostIP: b.HostIP, HostPort: hp, Port: cport, Protocol: proto})
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// RemoveContainer stops and removes a container (docker rm --force).
func (c *Client) RemoveContainer(ctx context.Context, id string) error {
	_, err := c.Runner.Output(ctx, c.Bin, "rm", "--force", id)
	return err
}
