package domaincmd

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"

	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// This machine's own Tailscale (internal/tailnet's Host): the Mac app, apart
// from the homelab's Tailscale container. The apps' names can lead to its
// address (homelab adguard names tailnet), and AdGuard Home's DNS is
// reached there when AdGuard Home listens on every address.

// ErrNoHostTailscale: this machine has no Tailscale of its own installed.
var ErrNoHostTailscale = errors.New("Tailscale isn't installed on this machine itself (the homelab's Tailscale container is apart from it)")

// HostTailnet reads this machine's own Tailscale: its address, whether it
// is connected, and whether it uses the tailnet's DNS for itself. The
// tests answer for it.
var HostTailnet = func(ctx context.Context) (tailnet.Host, error) {
	cli := tailnet.HostCLI()
	if cli == "" {
		return tailnet.Host{}, ErrNoHostTailscale
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	run := func(args ...string) ([]byte, error) {
		return procattr.Hide(exec.CommandContext(ctx, cli, args...)).Output()
	}
	out, err := run("status", "--json")
	if err != nil {
		// Switched off in its menu, it says "Tailscale is stopped." and
		// exits 1: read as not connected, not as a failure.
		return tailnet.Host{Self: tailnet.Self{State: "Stopped"}}, nil
	}
	self, err := tailnet.ParseStatus(out)
	if err != nil {
		return tailnet.Host{}, err
	}
	h := tailnet.Host{Self: self}
	if prefs, err := run("debug", "prefs"); err == nil {
		h.AcceptsDNS, _ = tailnet.ParsePrefs(prefs)
	}
	return h, nil
}

// NamesOnTailnet: the apps' names lead to this machine's own Tailscale
// address (NAMES_ON_TAILNET=true), not its home-network one.
func NamesOnTailnet(env map[string]string) bool { return env[tailnet.NamesKey] == "true" }

// HostTailnetIP is this machine's own Tailscale address while it is
// connected, "" otherwise.
func HostTailnetIP(ctx context.Context) string {
	h, err := HostTailnet(ctx)
	if err != nil || !h.Running {
		return ""
	}
	return h.IP
}

// adguardNames is homelab adguard names: where the apps' names lead, and
// with tailnet or home, moving them there (AdGuard Home's *.domain rewrite,
// which the devices whose DNS is AdGuard Home's ask). The Cloudflare record,
// for the devices that ask public DNS, stays on the home-network address.
func (h *Cmd) adguardNames(ctx context.Context, args []string) error {
	u := h.UI
	env := h.EnvMap()
	dom := env["HOMELAB_DOMAIN"]
	if dom == "" {
		return fmt.Errorf("no domain is set (HOMELAB_DOMAIN): without one, every app already has its Tailscale address (homelab tailnet setup)")
	}
	if env["ADGUARD_PASSWORD"] == "" {
		return fmt.Errorf("AdGuard Home isn't set up yet: homelab adguard setup")
	}
	if len(args) == 0 {
		where := "this machine's home-network address"
		if NamesOnTailnet(env) {
			where = "this machine's own Tailscale address"
		}
		u.Info("the apps' names (*.%s) lead to %s; homelab adguard names tailnet|home moves them", dom, where)
		return nil
	}
	if len(args) != 1 || (args[0] != "tailnet" && args[0] != "home") {
		return fmt.Errorf("usage: homelab adguard names [tailnet | home]")
	}
	path := domain.HomePath(h.Root)
	saved := domain.LoadHome(path)
	var ip string
	if args[0] == "tailnet" {
		host, err := HostTailnet(ctx)
		if err != nil {
			return fmt.Errorf("%w: install it from tailscale.com and sign in with the household's account, then try again", err)
		}
		if !host.Running || host.IP == "" {
			return fmt.Errorf("Tailscale on this machine isn't connected (%s): switch it on in its menu, then try again", cmp.Or(host.State, "not signed in"))
		}
		ip = host.IP
		saved.Tailnet = ip
	} else {
		lan, err := LanAddress()
		if err != nil || lan == "" {
			return fmt.Errorf("this machine has no home-network address now: connect it to the home network, then try again")
		}
		ip = lan
		saved.Tailnet = ""
		if saved.Address == "" {
			saved.Address, saved.Network = lan, domain.NetworkOf(lan)
		}
	}
	ag := domain.NewAdGuard("http://127.0.0.1:"+env["ADGUARD_PORT"], env["ADGUARD_USER"], env["ADGUARD_PASSWORD"])
	h.keepAdguardCopy(env)
	action, err := ag.UpsertRewrite(ctx, "*."+dom, ip)
	if err != nil {
		return fmt.Errorf("AdGuard Home didn't take the new address: %w", err)
	}
	if err := h.SetEnv(tailnet.NamesKey, fmt.Sprint(args[0] == "tailnet")); err != nil {
		return err
	}
	saved.AdGuard = true
	if err := saved.Save(path); err != nil {
		u.Warn("could not keep the address for the watchdog: %v", err)
	}
	u.OK("AdGuard Home: *.%s → %s (%s)", dom, ip, action)
	if args[0] == "tailnet" {
		u.Info("the apps' names now open at home and away on devices with Tailscale whose DNS is AdGuard Home's; devices without Tailscale still find them through public DNS at home")
		h.WarnHostDNS(ctx)
	}
	return nil
}

// WarnHostDNS says when this machine itself asks the tailnet's DNS: on the
// machine that runs AdGuard Home, it then can't look anything up while
// AdGuard Home is down, not even what would fix it.
func (h *Cmd) WarnHostDNS(ctx context.Context) {
	host, err := HostTailnet(ctx)
	if err != nil || !host.Running || !host.AcceptsDNS {
		return
	}
	h.UI.Warn("this machine uses Tailscale's DNS for itself: with the tailnet's DNS on its own AdGuard Home, it can't look anything up while AdGuard Home is down, not even what would fix it. %s set --accept-dns=false (or Tailscale › Settings › Use Tailscale DNS settings off)", cmp.Or(tailnet.HostCLI(), "tailscale"))
}

// HostConnected reports whether this machine's own Tailscale is connected.
func HostConnected(ctx context.Context) bool {
	h, err := HostTailnet(ctx)
	return err == nil && h.Running
}

// HostServe runs one tailscale serve command on this machine's own
// Tailscale. The tests answer for it.
var HostServe = func(ctx context.Context, args ...string) error {
	cli := tailnet.HostCLI()
	if cli == "" {
		return ErrNoHostTailscale
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := procattr.Hide(exec.CommandContext(ctx, cli, args...)).CombinedOutput() // #nosec G204 -- Tailscale's own CLI, arguments from tailnet.HostServeArgs
	if err != nil {
		return fmt.Errorf("%v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// hostServeFile keeps the serve commands this homelab gave this machine's
// own Tailscale, so a port it no longer serves is taken off, and only that.
const hostServeFile = "serve-host.json"

// tailnetOnHost is homelab tailnet setup on this machine's own Tailscale
// (DEV-11): tailscale serve for each running app, then the same addresses
// in .env as the container gives, and TAILNET_SERVE=host.
func (h *Cmd) tailnetOnHost(ctx context.Context, client *docker.Client, report *detect.Report, auto bool) error {
	u := h.UI
	self, err := HostTailnet(ctx)
	if err != nil || !self.Running || self.Host == "" {
		if auto {
			return nil
		}
		if err != nil {
			return err
		}
		return fmt.Errorf("Tailscale on %s isn't connected: open it and sign in", h.Host.Machine)
	}
	env := h.EnvMap()
	running := h.tailnetApps(ctx, report, env)
	routes := tailnet.Routes(running, compose.MapLookup(env))
	forwards := tailnet.Forwards(running, compose.MapLookup(env))
	cmds := tailnet.HostServeArgs(routes, forwards)
	path := appdata.Path(h.Root, "tailscale", hostServeFile)
	old, _ := os.ReadFile(path)
	var before [][]string
	_ = json.Unmarshal(old, &before)
	now, err := json.Marshal(cmds)
	if err != nil {
		return err
	}
	same := bytes.Equal(old, now)
	if !same {
		for _, a := range append(tailnet.HostServeOff(before, cmds), cmds...) {
			if err := HostServe(ctx, a...); err != nil {
				return fmt.Errorf("tailscale %s: %w", strings.Join(a, " "), err)
			}
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, now, 0o644); err != nil {
			return err
		}
	}
	if err := h.tailnetAddresses(ctx, client, report, routes, self.Host, map[string]string{tailnet.ServeKey: "host"}); err != nil {
		return err
	}
	if !self.HTTPS {
		u.Warn("the tailnet gives out no certificates yet, so the addresses do not open: Tailscale admin console › DNS › turn on MagicDNS and HTTPS Certificates")
	}
	if auto && same {
		return nil
	}
	h.tailnetTable(routes, forwards, self.Host)
	return nil
}
