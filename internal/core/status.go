package core

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/asleep"
	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/engine"
	"github.com/Snooper42/homelab-wizard/internal/outside"
	"github.com/Snooper42/homelab-wizard/internal/releases"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// Status is the state of every app in the homelab at root.
func Status(ctx context.Context, root string) (api.Status, error) {
	return status(ctx, root, api.StatusOf)
}

// StatusNow is Status without waiting for the apps' pages (Checking says
// some are still to be asked; api.Probe asks them), for a screen to show
// at once. It asks the agent when it runs, so the window, the menu bar
// item, and the phone share one reading of the runtime per change.
func StatusNow(ctx context.Context, root string) (api.Status, error) {
	if c, err := engine.Dial(ctx, root); err == nil {
		return c.StatusNow(ctx)
	}
	return StatusHere(ctx, root)
}

// LastStatus is the last Status the agent read, and when, for a window to
// draw at once while it reads a fresh one; ok is false when no agent
// answers or it has read none yet.
func LastStatus(ctx context.Context, root string) (r api.Reading, ok bool) {
	c, err := engine.Dial(ctx, root)
	if err != nil {
		return r, false
	}
	r, err = c.LastStatus(ctx)
	return r, err == nil
}

// StatusHere is StatusNow read by this process, for the agent itself.
func StatusHere(ctx context.Context, root string) (api.Status, error) {
	return status(ctx, root, api.StatusRemembered)
}

func status(ctx context.Context, root string, of func(context.Context, *catalog.Catalog, []docker.Container, map[string]string, bool) api.Status) (api.Status, error) {
	c, err := Catalog(root)
	if err != nil {
		return api.Status{}, err
	}
	client, containers, err := Containers(ctx)
	if err != nil {
		return api.Status{}, err
	}
	st := of(ctx, c, containers, Env(root), false)
	st.MarkChanged(api.Changed(ctx, c, client, filepath.Join(root, ".env"), containers))
	st.BatteryPaused = battery.Load(battery.Path(root)).Paused
	if r := stopped.Load(stopped.Path(root)); len(r) > 0 {
		st.Stopped = r
		for i, a := range st.Apps {
			st.Apps[i].Asleep = a.State == "stopped" && r[a.ID].Why == asleep.Why
			st.Apps[i].HalfPutBack = a.State == "stopped" && r[a.ID].Why == stopped.HalfPutBack
		}
	}
	return st, nil
}

// Usage is what each running app takes from the machine right now, busiest
// first: the compose service names the app, so Immich's helpers show as
// themselves rather than as Immich.
func Usage(ctx context.Context) ([]docker.Stat, error) {
	client, containers, err := Containers(ctx)
	if err != nil {
		return nil, err
	}
	stats, err := client.Stats(ctx)
	if err != nil {
		return nil, err
	}
	service := map[string]string{}
	for _, c := range containers {
		if s := c.Service(); s != "" {
			service[c.Name] = s
		}
	}
	for i, s := range stats {
		if id := service[s.Name]; id != "" {
			stats[i].Name = id
		}
	}
	return stats, nil
}

// ReleaseNotes is what updating app id brings: the releases newer than the
// version it runs, from the project its image is built from.
func ReleaseNotes(ctx context.Context, root, id string) (releases.Preview, error) {
	c, err := Catalog(root)
	if err != nil {
		return releases.Preview{}, err
	}
	a, ok := c.Get(id)
	if !ok || a.Native() != nil {
		return releases.Preview{}, fmt.Errorf("unknown container app %q", id)
	}
	_, containers, err := Containers(ctx)
	if err != nil {
		return releases.Preview{}, err
	}
	st, m := detect.Analyze(c, containers).State(id)
	if st != detect.Running || m == nil {
		return releases.Preview{}, fmt.Errorf("%s is not running", a.Name())
	}
	return releases.For(ctx, releases.CachePath(root), id, a.Meta.Releases, m.Container.Image, m.Container.Labels)
}

// WatchAddress has the watchdog check an address of the household's own (a
// site, a port, or a device), asked once now so its row says how it is; no
// address lets go of the one of that name.
func WatchAddress(ctx context.Context, root, name, address string) error {
	if address == "" {
		_, err := outside.RemoveAddress(root, name)
		return err
	}
	if err := outside.AddAddress(root, name, address); err != nil {
		return err
	}
	outside.CheckAddresses(ctx, root, strings.Join(strings.Fields(name), " "), time.Now())
	return nil
}

// Watch has the watchdog check a container that isn't the homelab's, by
// name, or stop checking it (Home › Your own apps, homelab outside watch).
func Watch(ctx context.Context, root, name string, on bool) error {
	c, err := Catalog(root)
	if err != nil {
		return err
	}
	_, containers, err := Containers(ctx)
	if err != nil {
		return err
	}
	return outside.Watch(root, name, on, outside.Others(root, detect.Analyze(c, containers).Unmatched, containers))
}
