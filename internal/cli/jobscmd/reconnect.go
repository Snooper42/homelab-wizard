package jobscmd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/turn"
)

// RestartEngine restarts the container runtime; EngineWait and AppsWait are how long it, and then the apps that lost
// their drive, are given; ReconnectPoll is how often they are asked. Tests replace them.
var (
	RestartEngine = host.RestartRuntime
	EngineWait    = 3 * time.Minute
	AppsWait      = 4 * time.Minute
	ReconnectPoll = 3 * time.Second
)

// DrivesCmd is homelab drives reconnect: the way back when the runtime itself lost a drive, where restarting the app
// alone brings nothing (the owner, Dec 27). Home's Restart OrbStack runs it.
func (h *Cmd) DrivesCmd(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] != "reconnect" {
		return errors.New("usage: homelab drives reconnect [--apply]")
	}
	fs := cli.NewFlags("drives reconnect")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args[1:]); err != nil {
		return err
	}
	runtime := h.Host.Runtime
	if !host.CanRestartRuntime(h.Host) {
		return errors.New("quit " + runtime + " and open it again")
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	if info, err := client.Info(ctx); err == nil && info.Runtime() != runtime {
		return errors.New("the apps run in " + info.Runtime() + ": quit it and open it again")
	}
	lost, err := h.lost(ctx, client)
	if err != nil {
		return err
	}
	if len(lost) == 0 {
		h.UI.OK("every app reads its drive")
		return nil
	}
	h.UI.Info("%s can't read the drive", h.appNames(lost))
	if err := h.quiet(ctx); err != nil {
		return err
	}
	if err := h.GoAhead(*apply, "Restart "+runtime+"? Every app stops for a minute or two."); err != nil {
		return err
	}
	if err := h.TakeTurn(ctx); err != nil {
		return err
	}
	// The watchdog would find every app gone and say so to the phone.
	release, err := h.WatchdogLock(ctx)
	if err != nil {
		return err
	}
	defer release()
	h.UI.Info("restarting %s", runtime)
	if err := RestartEngine(ctx, h.Host); err != nil {
		return err
	}
	h.UI.Info("waiting for the apps")
	if !until(ctx, EngineWait, func() bool {
		_, err := docker.Answer(ctx, docker.AnswerWait, client.Containers)
		return err == nil
	}) {
		return errors.New(runtime + " didn't come back: open it on the Mac")
	}
	left := lost
	if !until(ctx, AppsWait, func() bool { left = h.unread(ctx, client, lost); return len(left) == 0 }) {
		return errors.New(h.appNames(left) + " still can't read the drive: restart the Mac")
	}
	h.Record("heal", "", h.Who(), "Restarted "+runtime+": the drive is back")
	h.UI.OK("the drive is back for %s", h.appNames(lost))
	return nil
}

// quiet is an error while something would be cut short by every app stopping.
func (h *Cmd) quiet(ctx context.Context) error {
	if t, busy := turn.First(h.Root); busy {
		return errors.New("“" + t.What + "” is still running")
	}
	if media.Held(h.Root) || library.LoadFix(h.Root).Running() != "" {
		return errors.New("Library is still working")
	}
	if h.Links().Playing(ctx, h.EnvMap()) {
		return errors.New("something is playing")
	}
	// A backup that stands still (it may be reading the lost drive) holds no one up.
	if c, err := h.DuplicatiLogin(ctx); err == nil {
		if was := c.Still(ctx); was != "" {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(ReconnectPoll):
			}
			if now := c.Still(ctx); now != "" && now != was {
				return errors.New("a backup is running")
			}
		}
	}
	return nil
}

// lost is the running apps that can't read a drive this computer can.
func (h *Cmd) lost(ctx context.Context, client *docker.Client) ([]string, error) {
	containers, err := docker.Answer(ctx, docker.AnswerWait, client.Containers)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, c := range containers {
		if LostDrive(ctx, client, c, HasFiles) != "" && !slices.Contains(out, c.Service()) {
			out = append(out, c.Service())
		}
	}
	return out, ctx.Err()
}

// unread is which of ids don't run yet, or still can't read their drive.
func (h *Cmd) unread(ctx context.Context, client *docker.Client, ids []string) []string {
	containers, err := docker.Answer(ctx, docker.AnswerWait, client.Containers)
	if err != nil {
		return ids
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		return slices.ContainsFunc(containers, func(c docker.Container) bool {
			return c.Service() == id && c.Running && strings.HasPrefix(c.Project(), "homelab") && LostDrive(ctx, client, c, HasFiles) == ""
		})
	})
}

func (h *Cmd) appNames(ids []string) string {
	var out []string
	for _, id := range ids {
		out = append(out, h.AppName(id))
	}
	return strings.Join(out, ", ")
}

// until asks done again and again, and reports whether it came true in time.
func until(ctx context.Context, wait time.Duration, done func() bool) bool {
	for end := time.Now().Add(wait); ; {
		if done() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(ReconnectPoll):
		}
	}
}
