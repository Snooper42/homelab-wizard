package jobscmd

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// ExternalDrive is the drive a path is on ("/Volumes/Hobbies",
// "/media/you/Hobbies", "E:\"), or "" for one on the internal disk.
func ExternalDrive(path string) string { return diskspace.ExternalDrive(path) }

// drives are the external drives the homelab's folder settings and its
// apps' mounted folders live on.
func (h *Cmd) drives(containers []docker.Container) []string {
	var out []string
	add := func(p string) {
		if d := ExternalDrive(p); d != "" && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	env := h.EnvMap()
	for _, s := range diskspace.Settings {
		add(env[s.Key])
	}
	for _, c := range containers {
		if strings.HasPrefix(c.Project(), "homelab") {
			for _, b := range c.Binds {
				add(b)
			}
		}
	}
	slices.Sort(out)
	return out
}

// WaitForDrives waits up to limit for every drive the apps use to be
// mounted: after a restart the startup job runs before the system mounts them.
func (h *Cmd) WaitForDrives(ctx context.Context, limit time.Duration) {
	var containers []docker.Container
	if client, err := h.Docker(ctx); err == nil {
		containers, _ = client.Containers(ctx)
	}
	deadline := time.Now().Add(limit)
	for {
		var missing []string
		for _, d := range h.drives(containers) {
			if !diskspace.Mounted(d) {
				missing = append(missing, d)
			}
		}
		// The media folder itself too, wherever it is.
		if m := h.EnvMap()["MEDIA_ROOT"]; m != "" && ExternalDrive(m) == "" {
			if _, err := os.Stat(m); err != nil {
				missing = append(missing, m)
			}
		}
		if len(missing) == 0 {
			return
		}
		if time.Now().After(deadline) {
			h.UI.Warn("%s still not mounted after %s; apps that need it start once it is (the watchdog checks every 15 minutes)", strings.Join(missing, ", "), limit)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

// FailedToStart reports whether Docker meant to run c but could not, or it
// died on its own: not one stopped by hand. strict asks for Docker's own
// start error (a folder that was missing), which is all the watchdog acts on.
func FailedToStart(c docker.Container, strict bool) bool {
	if c.Running || !strings.HasPrefix(c.Project(), "homelab") {
		return false
	}
	if c.RestartPolicy != "unless-stopped" && c.RestartPolicy != "always" {
		return false
	}
	if c.Error != "" {
		return true
	}
	if strict || c.StartedAt.IsZero() {
		return false
	}
	switch c.ExitCode {
	case 0, 137, 143: // stopped by hand, or by a shutdown that stopped it cleanly
		return false
	}
	return true
}

// StartFailed starts the homelab's containers that could not start (a
// drive mounted late, after a restart) once every folder they mount is
// there, and returns their names. Apps paused on battery or stopped on
// purpose are left as they are.
func (h *Cmd) StartFailed(ctx context.Context, strict bool) []string {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil
	}
	paused := battery.Load(battery.Path(h.Root)).Paused
	held := stopped.Load(stopped.Path(h.Root))
	var started []string
	for _, c := range containers {
		if !FailedToStart(c, strict) || slices.Contains(paused, c.Service()) || held.Has(c.Service()) {
			continue
		}
		ready := true
		for _, b := range c.Binds {
			if _, err := os.Stat(b); err != nil {
				ready = false
			}
		}
		if !ready {
			continue
		}
		if _, err := client.Runner.Output(ctx, client.Bin, "start", c.ID); err == nil {
			started = append(started, c.Name)
			h.NoteStarted(whyDrive, c.Service())
		}
	}
	return started
}

// OpenMacApps opens the native Mac apps (Jellyfin) that are installed but
// not answering, after a restart: their media is on the drives waited for.
func (h *Cmd) OpenMacApps(ctx context.Context) []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	var opened []string
	for _, a := range h.Catalog.Apps {
		n := a.Native()
		if n == nil || !strings.Contains(n.Install, "--cask") || api.NativeUp(ctx, n.Port) {
			continue
		}
		for _, name := range []string{a.Name(), a.Name() + " Server"} {
			if exec.CommandContext(ctx, "open", "-g", "-a", name).Run() == nil {
				opened = append(opened, a.Name())
				break
			}
		}
	}
	return opened
}

// drivesEvery is how often resumeDrives asks Docker again which drives
// apps are waiting for; between, it looks at those drives alone.
var drivesEvery = 10 * time.Minute

// DrivesWaitedFor are the external drives the homelab's apps wait for:
// those Docker could not start because a folder they mount was not there,
// with that folder on a drive that is unplugged now.
func DrivesWaitedFor(containers []docker.Container, missing func([]string) string) []string {
	var out []string
	for _, c := range containers {
		if !FailedToStart(c, true) {
			continue
		}
		if d := missing(c.Binds); d != "" && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out
}

// DriveBack reports whether any of the drives waited for is there again.
func DriveBack(waiting []string, mounted func(string) bool) bool {
	return slices.ContainsFunc(waiting, mounted)
}

// resumeDrives starts the apps that were waiting for a drive within a
// minute of it coming back, rather than at the watchdog's next run: every
// PowerEvery it looks only at the drives waited for (no Docker call), and
// asks Docker which those are every drivesEvery. The awake job runs it.
func (h *Cmd) resumeDrives(ctx context.Context) {
	var waiting []string
	var asked time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(PowerEvery):
		}
		// A job changing the apps (an update) has them: next minute.
		if h.JobRunning() {
			continue
		}
		back := DriveBack(waiting, diskspace.Mounted)
		if !back && time.Since(asked) < drivesEvery {
			continue
		}
		if back {
			if started := h.StartFailed(ctx, true); len(started) > 0 {
				h.UI.Info("its drive is back: started %s", strings.Join(started, ", "))
			}
		}
		client, err := h.Docker(ctx)
		if err != nil {
			continue
		}
		containers, err := client.Containers(ctx)
		if err != nil {
			continue
		}
		waiting, asked = DrivesWaitedFor(containers, diskspace.MissingDrive), time.Now()
	}
}
