package carecmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/rootless"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// RuntimeCmd sets up the container runtime where the homelab can do it
// itself: Docker in the home folder, run as this user (internal/rootless),
// for SteamOS and any Linux without Docker. It needs no homelab folder, so
// it runs before one exists.
//
//	homelab runtime install [--apply]
func RuntimeCmd(ctx context.Context, u *ui.UI, args []string) error {
	if len(args) == 0 || args[0] != "install" {
		return errors.New("usage: homelab runtime install [--apply]")
	}
	fs := cli.NewFlags("runtime install")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args[1:]); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		return macRuntime.install(ctx, u, *apply)
	}
	if runtime.GOOS != "linux" {
		return errors.New("the homelab sets up Docker itself only on Linux: on Windows install Docker Desktop")
	}
	me, err := user.Current()
	if err != nil {
		return err
	}
	if me.Uid == "0" {
		return errors.New("run it as yourself, not as root: Docker runs as the user who sets it up")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	uid, _ := strconv.Atoi(me.Uid)
	check := rootless.Host.Inspect(me.Username, uid)
	if c, err := docker.New(); err == nil {
		if _, err := c.Info(ctx); err == nil {
			u.OK("Docker is already running here; nothing to set up")
			return nil
		}
	}

	u.Title("Set up Docker in your home folder")
	u.Info("Docker %s and Compose %s, from Docker's own downloads (about 110 MB), checked against their checksums, into %s", rootless.Version, rootless.ComposeVersion, rootless.Dir(home))
	if script := check.RootScript(); script != "" {
		var what []string
		if !check.SubIDs {
			what = append(what, "give your account the ID ranges containers use (/etc/subuid and /etc/subgid)")
		}
		if !check.LowPorts {
			what = append(what, fmt.Sprintf("let your account use the ports from %d up, which AdGuard Home and the proxy need (%s)", rootless.LowestPort, rootless.PortsFile))
		}
		u.Info("asks for your password once, to %s", strings.Join(what, ", and "))
	}
	u.Info("Docker's setup makes it a service of yours (systemctl --user docker) and points the docker command at it")
	if !check.Linger {
		u.Info("keeps your services running when no one is logged in (loginctl enable-linger), so the apps start at boot")
	}
	u.Info("%s", u.Dim("Your home folder and /etc are kept across SteamOS updates, so it stays set up."))
	if problems := check.Problems(); len(problems) > 0 {
		return fmt.Errorf("Docker cannot run as you here: %s", strings.Join(problems, "; "))
	}
	if err := (&Cmd{Homelab: &cli.Homelab{UI: u}}).GoAhead(*apply, "\nSet it up?"); err != nil {
		return err
	}

	steps := 3
	n := 0
	step := func(text string) { n++; u.Step(n, steps, "%s", text) }
	step("Downloading Docker")
	shown := -1
	// In a terminal the step's line says what is downloading, drawn again
	// as it goes; elsewhere each file gets its own line.
	say := func(s string) {
		if !strings.HasPrefix(s, "Downloading") || !u.Live || u.JSON || u.Progress {
			u.Info("%s", s)
		}
	}
	if err := rootless.Download(ctx, home, runtime.GOARCH, nil, say, func(share float64) {
		// Whole percents only: the app's bar and a terminal's line move
		// once a percent.
		if p := int(share * 100); p != shown {
			shown = p
			u.StepPercent(n, steps, p, "Downloading Docker")
		}
	}); err != nil {
		return err
	}
	u.OK("Docker %s is in %s", rootless.Version, rootless.Dir(home))

	step("Preparing this system")
	if script := check.RootScript(); script != "" {
		if err := cli.AsAdmin(ctx, script); err != nil {
			return fmt.Errorf("preparing the system: %w", err)
		}
		u.OK("your account has the ID ranges and the ports it needs")
	}
	if !check.Linger {
		if out, err := exec.CommandContext(ctx, "loginctl", "enable-linger", me.Username).CombinedOutput(); err != nil {
			u.Warn("could not keep your services running without a login: %v %s (loginctl enable-linger %s)", err, strings.TrimSpace(string(out)), me.Username)
		} else {
			u.OK("your services keep running without a login")
		}
	}

	step("Starting Docker")
	c := rootless.SetupCommand(ctx, home)
	c.Stdout, c.Stderr = u.Out, u.Out
	if err := c.Run(); err != nil {
		return fmt.Errorf("Docker's setup: %w", err)
	}
	// The service takes a moment to answer.
	client, err := docker.New()
	if err != nil {
		return err
	}
	for i := 0; ; i++ {
		if _, err := client.Info(ctx); err == nil {
			break
		} else if i == 30 {
			return fmt.Errorf("Docker was set up but does not answer yet: %w (systemctl --user status docker says why)", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	u.OK("Docker is running as you; the homelab can start")
	return nil
}

// orbStack installs OrbStack on a Mac with Homebrew (brew install --cask
// orbstack) and opens it: Setup's Install OrbStack (DEV-11). The tests
// answer for each part.
type orbStack struct {
	brew      func() string
	answering func(ctx context.Context) bool
	installed func() bool
	run       func(ctx context.Context, u *ui.UI, args []string) error
	open      func() error
}

var macRuntime = orbStack{
	brew: host.BrewHere,
	answering: func(ctx context.Context) bool {
		c, err := docker.New()
		if err != nil {
			return false
		}
		_, err = c.Info(ctx)
		return err == nil
	},
	installed: func() bool {
		home, _ := os.UserHomeDir()
		for _, dir := range []string{"/Applications", home + "/Applications"} {
			if _, err := os.Stat(dir + "/" + host.For("darwin").RuntimeApp + ".app"); err == nil {
				return true
			}
		}
		return false
	},
	run: func(ctx context.Context, u *ui.UI, args []string) error {
		c := exec.CommandContext(ctx, args[0], args[1:]...) // #nosec G204 -- brew, from host.Brew, with fixed arguments
		c.Stdout, c.Stderr = u.Out, u.Out
		return c.Run()
	},
	open: func() error { _, err := host.AskRuntime(host.For("darwin")); return err },
}

func (m orbStack) install(ctx context.Context, u *ui.UI, apply bool) error {
	p := host.For("darwin") // its words: OrbStack, this Mac
	if m.answering(ctx) {
		u.OK("%s is already running here; nothing to set up", p.Runtime)
		return nil
	}
	if m.installed() {
		u.Info("%s is installed; opening it", p.Runtime)
		return m.open()
	}
	args := p.InstallRuntimeArgs(m.brew())
	if args == nil {
		return fmt.Errorf("Homebrew isn't on %s: download %s from %s", p.Machine, p.Runtime, p.RuntimeDownload)
	}
	u.Title("Install " + p.Runtime)
	u.Info("%s, then %s opens; accept what it asks the first time", p.InstallRuntime, p.Runtime)
	if err := (&Cmd{Homelab: &cli.Homelab{UI: u}}).GoAhead(apply, "\nInstall it?"); err != nil {
		return err
	}
	if err := m.run(ctx, u, args); err != nil {
		return fmt.Errorf("%s: %w", p.InstallRuntime, err)
	}
	u.OK("%s installed", p.Runtime)
	return m.open()
}
