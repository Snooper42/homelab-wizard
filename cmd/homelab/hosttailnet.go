package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// This machine's own Tailscale (internal/tailnet's Host): the Mac app, apart
// from the homelab's Tailscale container. The apps' names can lead to its
// address (homelab adguard names tailnet), and AdGuard Home's DNS is
// reached there when AdGuard Home listens on every address.

// errNoHostTailscale: this machine has no Tailscale of its own installed.
var errNoHostTailscale = errors.New("Tailscale isn't installed on this machine itself (the homelab's Tailscale container is apart from it)")

// hostTailnet reads this machine's own Tailscale: its address, whether it
// is connected, and whether it uses the tailnet's DNS for itself. The
// tests answer for it.
var hostTailnet = func(ctx context.Context) (tailnet.Host, error) {
	cli := tailnet.HostCLI()
	if cli == "" {
		return tailnet.Host{}, errNoHostTailscale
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

// namesOnTailnet: the apps' names lead to this machine's own Tailscale
// address (NAMES_ON_TAILNET=true), not its home-network one.
func namesOnTailnet(env map[string]string) bool { return env[tailnet.NamesKey] == "true" }

// hostTailnetIP is this machine's own Tailscale address while it is
// connected, "" otherwise.
func hostTailnetIP(ctx context.Context) string {
	h, err := hostTailnet(ctx)
	if err != nil || !h.Running {
		return ""
	}
	return h.IP
}

// adguardNames is homelab adguard names: where the apps' names lead, and
// with tailnet or home, moving them there (AdGuard Home's *.domain rewrite,
// which the devices whose DNS is AdGuard Home's ask). The Cloudflare record,
// for the devices that ask public DNS, stays on the home-network address.
func (h *homelab) adguardNames(ctx context.Context, args []string) error {
	u := h.ui
	env := h.envMap()
	dom := env["HOMELAB_DOMAIN"]
	if dom == "" {
		return fmt.Errorf("no domain is set (HOMELAB_DOMAIN): without one, every app already has its Tailscale address (homelab tailnet setup)")
	}
	if env["ADGUARD_PASSWORD"] == "" {
		return fmt.Errorf("AdGuard Home isn't set up yet: homelab adguard setup")
	}
	if len(args) == 0 {
		where := "this machine's home-network address"
		if namesOnTailnet(env) {
			where = "this machine's own Tailscale address"
		}
		u.Info("the apps' names (*.%s) lead to %s; homelab adguard names tailnet|home moves them", dom, where)
		return nil
	}
	if len(args) != 1 || (args[0] != "tailnet" && args[0] != "home") {
		return fmt.Errorf("usage: homelab adguard names [tailnet | home]")
	}
	path := domain.HomePath(h.root)
	saved := domain.LoadHome(path)
	var ip string
	if args[0] == "tailnet" {
		host, err := hostTailnet(ctx)
		if err != nil {
			return fmt.Errorf("%w: install it from tailscale.com and sign in with the household's account, then try again", err)
		}
		if !host.Running || host.IP == "" {
			return fmt.Errorf("Tailscale on this machine isn't connected (%s): switch it on in its menu, then try again", cmp.Or(host.State, "not signed in"))
		}
		ip = host.IP
		saved.Tailnet = ip
	} else {
		lan, err := lanAddress()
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
	if err := h.setEnv(tailnet.NamesKey, fmt.Sprint(args[0] == "tailnet")); err != nil {
		return err
	}
	saved.AdGuard = true
	if err := saved.Save(path); err != nil {
		u.Warn("could not keep the address for the watchdog: %v", err)
	}
	u.OK("AdGuard Home: *.%s → %s (%s)", dom, ip, action)
	if args[0] == "tailnet" {
		u.Info("the apps' names now open at home and away on devices with Tailscale whose DNS is AdGuard Home's; devices without Tailscale still find them through public DNS at home")
		h.warnHostDNS(ctx)
	}
	return nil
}

// warnHostDNS says when this machine itself asks the tailnet's DNS: on the
// machine that runs AdGuard Home, it then can't look anything up while
// AdGuard Home is down, not even what would fix it.
func (h *homelab) warnHostDNS(ctx context.Context) {
	host, err := hostTailnet(ctx)
	if err != nil || !host.Running || !host.AcceptsDNS {
		return
	}
	h.ui.Warn("this machine uses Tailscale's DNS for itself: with the tailnet's DNS on its own AdGuard Home, it can't look anything up while AdGuard Home is down, not even what would fix it. %s set --accept-dns=false (or Tailscale › Settings › Use Tailscale DNS settings off)", cmp.Or(tailnet.HostCLI(), "tailscale"))
}
