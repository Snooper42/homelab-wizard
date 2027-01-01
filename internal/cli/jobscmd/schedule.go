package jobscmd

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
)

// lastingBinary is a path to this CLI that the scheduled jobs can still run
// later. A CLI inside an AppImage (its folder is mounted only while the app
// runs) or a macOS app started from the download folder (moved to a random
// read-only path) is copied to bin/ in the homelab folder first.
func (h *Cmd) lastingBinary(bin string) (string, error) {
	if !transientPath(bin, os.Getenv("APPDIR")) {
		return bin, nil
	}
	dst := filepath.Join(h.Root, "bin", filepath.Base(bin))
	data, err := os.ReadFile(bin)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp := dst + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	h.UI.Info("copied the CLI to %s, so the jobs do not depend on the app being open", h.Rel(dst))
	return dst, nil
}

// transientPath reports a path that goes away: inside the running
// AppImage (appDir, or its usual mount and extraction folders) or a
// translocated macOS app.
func transientPath(p, appDir string) bool {
	if appDir != "" && strings.HasPrefix(p, strings.TrimSuffix(appDir, "/")+"/") {
		return true
	}
	for _, s := range []string{"/.mount_", "/appimage_extracted_", "/AppTranslocation/"} {
		if strings.Contains(p, s) {
			return true
		}
	}
	return false
}

func Jobs() []schedule.Job { return schedule.Jobs() }

// Optional puts the jobs the household turned on there and takes away those it turned off, and leaves the agent, and the
// apps and pages it runs, as they are.
func (h *Cmd) Optional() error {
	l, err := h.Scheduler()
	if err != nil {
		return err
	}
	env := h.EnvMap()
	for _, j := range schedule.Unwanted(env) {
		if l.Status(j.Label).Installed {
			if err := l.Remove(j.Label); err != nil {
				return err
			}
		}
	}
	bin, err := cli.Program()
	if err != nil {
		return err
	}
	bin, _ = filepath.EvalSymlinks(bin)
	if bin, err = h.lastingBinary(bin); err != nil {
		return err
	}
	if err := h.MakeLogsDir(); err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	for _, j := range schedule.Wanted(env)[len(Jobs()):] {
		if err := l.InstallJob(j, j.Binary(bin), h.Root, h.LogsDir(), h.Host.JobPath(home)); err != nil {
			return err
		}
	}
	return nil
}

func (h *Cmd) Scheduler() (schedule.Scheduler, error) { return schedule.For(h.Host) }

func Lingering() bool { return schedule.Lingering() }

// LoginName is the account loginctl enable-linger needs: $USER, else the
// account the homelab runs as (USER is unset under sudo -i and some shells).
func LoginName() string {
	if name := os.Getenv("USER"); name != "" {
		return name
	}
	if me, err := user.Current(); err == nil {
		return me.Username
	}
	return "$USER"
}

// Schedule installs, shows, or removes the scheduled jobs.
func (h *Cmd) Schedule(_ context.Context, args []string) error {
	if len(args) == 0 {
		args = []string{"status"}
	}
	fs := cli.NewFlags("schedule")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args[1:]); err != nil {
		return err
	}
	l, err := h.Scheduler()
	if err != nil {
		return err
	}
	u, env := h.UI, h.EnvMap()
	switch args[0] {
	case "status":
		u.Title("Scheduled jobs")
		var rows [][]string
		wanted := len(schedule.Wanted(env))
		for i, j := range append(schedule.Wanted(env), schedule.Unwanted(env)...) {
			s := l.Status(j.Label)
			if i >= wanted && !s.Installed {
				continue // off, and not there: as it should be
			}
			state := u.Yellow("not installed")
			switch {
			case s.Installed && h.Quitted():
				state = u.Yellow("stopped by homelab quit until the next login (homelab resume)")
			case s.Loaded:
				state = u.Green("installed")
				if s.LastExit != "" && s.LastExit != "0" && !strings.Contains(s.LastExit, "never") {
					state = u.Red("last run failed (" + s.LastExit + ")")
				}
			case s.Installed:
				state = u.Yellow("present, not loaded")
			}
			rows = append(rows, []string{j.Label, j.When(), state, u.Dim(j.Description)})
		}
		u.Table(nil, rows)
		u.Printf("\n  %s\n", u.Dim("Logs: "+h.Rel(h.LogsDir())+"/<job>.log"))
		if h.Host.Scheduler == "systemd" && !Lingering() {
			u.Printf("  %s\n", u.Yellow("Jobs run only while you are logged in: loginctl enable-linger "+LoginName()))
		}
		return nil
	case "install":
		bin, err := cli.Program()
		if err != nil {
			return err
		}
		bin, _ = filepath.EvalSymlinks(bin)
		if bin, err = h.lastingBinary(bin); err != nil {
			return err
		}
		// On a Mac with Homelab Wizard installed, the agent is the app's own
		// program, whichever homelab ran this (a git checkout's ./homelab
		// too): one Homelab Wizard, not the app and a helper.
		if agent := schedule.AgentBinary(); agent != "" {
			bin = agent
		}
		jobs := schedule.Wanted(env)
		home, _ := os.UserHomeDir()
		path := h.Host.JobPath(home)
		u.Title("Install scheduled jobs")
		for _, j := range jobs {
			u.Info("%s: %s, %s", j.Label, j.When(), j.Description)
		}
		u.Info("runs %s from %s", h.Rel(bin), h.Root)
		if err := h.GoAhead(*apply, "\nInstall?"); err != nil {
			return err
		}
		if err := h.MakeLogsDir(); err != nil {
			return err
		}
		for _, j := range jobs {
			if err := l.InstallJob(j, j.Binary(bin), h.Root, h.LogsDir(), path); err != nil {
				return err
			}
			u.OK("%s", j.Label)
		}
		for _, j := range schedule.Unwanted(env) { // turned off
			if l.Status(j.Label).Installed {
				if err := l.Remove(j.Label); err != nil {
					return err
				}
				u.OK("removed %s (it is off)", j.Label)
			}
		}
		// The separate jobs older versions installed, now the agent's work.
		for _, label := range schedule.Legacy {
			if l.Status(label).Installed {
				if err := l.Remove(label); err == nil {
					u.OK("removed %s (the agent does its work now)", label)
				}
			}
		}
		// Jobs an older version installed under names no longer used.
		if ld, ok := l.(schedule.Launchd); ok {
			for _, label := range ld.Stale(jobs) {
				if err := ld.Remove(label); err == nil {
					u.OK("removed the old job %s", label)
				}
			}
		}
		if h.Host.Scheduler == "systemd" && !Lingering() {
			u.Warn("to run the jobs at boot and after you log out: loginctl enable-linger %s", LoginName())
		}
		return nil
	case "remove":
		u.Title("Remove scheduled jobs")
		jobs := Jobs()
		for _, j := range schedule.Every()[len(jobs):] { // the optional ones there are, on or off
			if l.Status(j.Label).Installed {
				jobs = append(jobs, j)
			}
		}
		for _, j := range jobs {
			u.Info("%s: %s", j.Label, j.Description)
		}
		u.Info("the apps keep running; they just won't start after a restart, be backed up nightly, or be watched (homelab schedule install puts the jobs back)")
		if err := h.GoAhead(*apply, "\nRemove?"); err != nil {
			return err
		}
		for _, j := range jobs {
			if err := l.Remove(j.Label); err != nil {
				return err
			}
			u.OK("removed %s", j.Label)
		}
		for _, label := range schedule.Legacy {
			if l.Status(label).Installed {
				_ = l.Remove(label)
			}
		}
		return nil
	}
	return fmt.Errorf("unknown schedule command %q (install, status, remove)", args[0])
}
