package jobscmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// StoppedApps is what homelab quit stopped, kept in scripts/logs/stopped.json
// until homelab resume, opening the app, or the agent's next start starts
// them again. While the file is there the homelab counts as quit.
type StoppedApps struct {
	At         time.Time `json:"at"`
	Containers []string  `json:"containers"`
}

func (h *Cmd) stoppedFile() string { return filepath.Join(h.LogsDir(), "stopped.json") }

// Quitted reports whether homelab quit stopped the homelab and nothing has
// started it again since.
func (h *Cmd) Quitted() bool {
	_, err := os.Stat(h.stoppedFile())
	return err == nil
}

func (h *Cmd) loadStopped() (StoppedApps, error) {
	var s StoppedApps
	data, err := os.ReadFile(h.stoppedFile())
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(data, &s)
}

// Quit stops the homelab until the app opens again or the next login: the
// background agent (it stays installed), the menu bar item, and every app.
func (h *Cmd) Quit(ctx context.Context, args []string) error {
	fs := cli.NewFlags("quit")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	u := h.UI
	tray := cli.TrayName()
	u.Title("Quit the homelab")
	u.Info("stop the background agent until the next login (it stays installed)")
	u.Info("quit %s", tray)
	u.Info("stop every app; opening Homelab Wizard, the next login, or homelab resume starts them again")
	if err := h.GoAhead(*apply, "\nQuit?"); err != nil {
		return err
	}
	// The agent first, so it does not start the apps again.
	if l, err := h.Scheduler(); err != nil {
		u.Warn("the background agent: %v", err)
	} else {
		for _, j := range schedule.Every() {
			if !l.Status(j.Label).Installed && j.Label != Jobs()[0].Label {
				continue // an optional one that is off
			}
			if err := l.Pause(j.Label); err != nil {
				u.Warn("%s: %v", j.Label, err)
				continue
			}
			u.OK("stopped %s until the next login", j.Label)
		}
	}
	if core.QuitTray() {
		u.OK("quit %s", tray)
	}
	if err := h.MakeLogsDir(); err != nil {
		return err
	}
	// Quit twice: the first one's list still counts.
	s, _ := h.loadStopped()
	s.At = time.Now()
	client, err := h.Docker(ctx)
	if err != nil {
		u.Warn("the container runtime is not running, so there are no apps to stop: %v", err)
		return h.SaveStopped(s)
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	projects := map[string]bool{}
	for _, f := range h.Catalog.Files {
		projects[f.Name] = true
	}
	var names []string
	for _, c := range containers {
		if c.Running && projects[c.Project()] {
			names = append(names, c.Name)
			if !slices.Contains(s.Containers, c.Name) {
				s.Containers = append(s.Containers, c.Name)
			}
		}
	}
	// Written before stopping, so a quit cut short still knows what to start.
	if err := h.SaveStopped(s); err != nil {
		return err
	}
	if len(names) == 0 {
		u.OK("no apps were running")
		return nil
	}
	if _, err := client.Runner.Output(ctx, client.Bin, append([]string{"stop"}, names...)...); err != nil {
		return err
	}
	u.OK("stopped %d containers", len(names))
	return nil
}

// SaveStopped replaces the list whole: one torn by a quit cut short would
// be unreadable, and startStopped would start nothing. It is apart from
// internal/stopped's data/stopped.json on purpose: that one is apps a
// person stopped, which nothing starts by itself; this one is everything
// quit stopped, all started again together.
func (h *Cmd) SaveStopped(s StoppedApps) error {
	data, _ := json.MarshalIndent(s, "", "  ")
	return lockedfile.Write(h.stoppedFile(), data, 0o644)
}

// Resume undoes homelab quit: the background agent runs again, and the
// apps quit stopped start. The app runs it each time it opens.
func (h *Cmd) Resume(ctx context.Context, args []string) error {
	fs := cli.NewFlags("resume")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	u := h.UI
	// The agent first: it is quick, and the Setup steps count it.
	if l, err := h.Scheduler(); err == nil {
		for _, j := range schedule.Every() {
			if err := l.Resume(j.Label); err != nil {
				u.Warn("%s: %v", j.Label, err)
			}
		}
	}
	n, err := h.startStopped(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		u.OK("started %d containers homelab quit stopped", n)
	}
	return nil
}

// startStopped starts the containers homelab quit stopped and forgets the
// list; it returns how many started. With the runtime not running it
// keeps the list for the next try.
func (h *Cmd) startStopped(ctx context.Context) (int, error) {
	s, err := h.loadStopped()
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		h.UI.Warn("%s: %v", h.Rel(h.stoppedFile()), err)
		return 0, os.Remove(h.stoppedFile())
	}
	if len(s.Containers) > 0 {
		client, err := h.Docker(ctx)
		if err != nil {
			return 0, err
		}
		// Rolled back meanwhile, and cut short: not on half of each day.
		cs, err := client.Containers(ctx)
		if err != nil {
			return 0, err
		}
		s.Containers = slices.DeleteFunc(s.Containers, func(name string) bool {
			return slices.ContainsFunc(cs, func(c docker.Container) bool {
				return (c.Name == name || c.ID == name) && stopped.CutShort(h.Root, c.Service())
			})
		})
	}
	started := len(s.Containers)
	if len(s.Containers) > 0 {
		client, err := h.Docker(ctx)
		if err != nil {
			return 0, err
		}
		if _, err := client.Runner.Output(ctx, client.Bin, append([]string{"start"}, s.Containers...)...); err != nil {
			// One removed since: start the others one by one.
			for _, name := range s.Containers {
				if _, err := client.Runner.Output(ctx, client.Bin, "start", name); err != nil {
					h.UI.Warn("%s: %v", name, err)
					started--
				}
			}
			// None started because the runtime went meanwhile: the list
			// stays for the next try.
			if started == 0 {
				if _, err := client.Containers(ctx); err != nil {
					return 0, err
				}
			}
		}
	}
	if err := os.Remove(h.stoppedFile()); err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	return started, nil
}
