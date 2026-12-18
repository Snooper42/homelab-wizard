package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/dnsguard"
	"github.com/Snooper42/homelab-wizard/internal/dnsprobe"
	"github.com/Snooper42/homelab-wizard/internal/dnsrelay"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// ErrNoCrowdSec means CrowdSec or the proxy is not running, so there is no
// protection to show.
var ErrNoCrowdSec = errors.New("CrowdSec and the proxy are not both running")

// Protection is CrowdSec's view: whether the proxy enforces its bans, and
// what it caught over the last week.
func Protection(ctx context.Context, root string) (crowdsec.Protection, error) {
	c, err := Catalog(root)
	if err != nil {
		return crowdsec.Protection{}, err
	}
	client, containers, err := Containers(ctx)
	if err != nil {
		return crowdsec.Protection{}, err
	}
	report := detect.Analyze(c, containers)
	csState, cs := report.State(crowdsec.App)
	proxyState, _ := report.State(crowdsec.Proxy)
	if csState != detect.Running || proxyState != detect.Running || cs == nil {
		return crowdsec.Protection{}, ErrNoCrowdSec
	}
	run := func(ctx context.Context, args ...string) ([]byte, error) {
		return client.Exec(ctx, cs.Container.Name, args...)
	}
	return crowdsec.ReadSince(ctx, run, time.Now(), crowdsec.LoadCleared(crowdsec.ClearedPath(root)))
}

// ClearStopped clears the proxy's page's list of what CrowdSec stopped today, everywhere: a stop after now shows again.
func ClearStopped(ctx context.Context, root string) (crowdsec.Protection, error) {
	if err := crowdsec.SaveCleared(crowdsec.ClearedPath(root), time.Now()); err != nil {
		return crowdsec.Protection{}, err
	}
	return Protection(ctx, root)
}

// ErrNoTailscale means Tailscale is not running here, so there is no
// tailnet to list.
var ErrNoTailscale = errors.New("Tailscale is not running")

// TailnetDevices is every device on the household's tailnet, from
// Tailscale's status in its container: Settings › Devices on your tailnet.
func TailnetDevices(ctx context.Context, root string) ([]tailnet.Device, error) {
	out, err := TailnetStatus(ctx, root)
	if err != nil {
		return nil, err
	}
	return tailnet.ParseDevices(out)
}

// TailnetStatus is `tailscale status --json` from the Tailscale container;
// ErrNoTailscale while it isn't running.
func TailnetStatus(ctx context.Context, root string) ([]byte, error) {
	c, err := Catalog(root)
	if err != nil {
		return nil, err
	}
	client, containers, err := Containers(ctx)
	if err != nil {
		return nil, err
	}
	st, ts := detect.Analyze(c, containers).State("tailscale")
	if st != detect.Running || ts == nil {
		return nil, ErrNoTailscale
	}
	out, err := client.Exec(ctx, ts.Container.Name, "tailscale", "status", "--json")
	if err != nil {
		return nil, fmt.Errorf("reading Tailscale's status: %w", err)
	}
	return out, nil
}

// ErrNoAdguard means AdGuard Home is not running here, so there is no DNS
// to give the phones and computers.
var ErrNoAdguard = errors.New("AdGuard Home is not running")

// homeLAN and askDNS are this machine's home-network address and a fresh
// lookup (domain.LANAddress, dnsprobe.Answers); the tests answer for them.
var (
	homeLAN = domain.LANAddress
	askDNS  = dnsprobe.Answers
)

// HomeDNS is AdGuard Home's page's "Your devices' DNS" (the owner, Nov 30:
// "make it easy for me to locate the DNS that I have to configure on every
// device"): this machine's home-network address and whether AdGuard Home
// answers there now, its Tailscale address with ad blocking on the
// tailnet, and what is wrong in words (dnsguard.Problem, as the watchdog
// and homelab adguard check say it).
func HomeDNS(ctx context.Context, root string) (dnsguard.Devices, error) {
	c, err := Catalog(root)
	if err != nil {
		return dnsguard.Devices{}, err
	}
	client, containers, err := Containers(ctx)
	if err != nil {
		return dnsguard.Devices{}, err
	}
	report := detect.Analyze(c, containers)
	if st, _ := report.State("adguard-home"); st != detect.Running {
		return dnsguard.Devices{}, ErrNoAdguard
	}
	env := Env(root)
	p := host.Current()
	look := dnsguard.Look{Bound: dnsguard.Bound(env), Machine: p.Machine, NoRelay: dnsrelay.NoPort53}
	if runtime.GOOS == "darwin" {
		look.Renew = "System Settings › Network › Details › TCP/IP › Renew DHCP Lease"
	}
	const timeout = 3 * time.Second
	if ip, err := homeLAN(); err == nil {
		look.LAN = ip
		look.Answers = askDNS(ctx, net.JoinHostPort(ip, "53"), timeout) == nil
	}
	look.Here = look.Answers || askDNS(ctx, dnsguard.HereAddr(env), timeout) == nil
	tsState, ts := report.State(tailnet.App)
	if dnsState, _ := report.State(tailnet.DNSApp); tsState == detect.Running && dnsState == detect.Running && ts != nil {
		if out, err := client.Exec(ctx, ts.Container.Name, "tailscale", "status", "--json"); err == nil {
			if self, err := tailnet.ParseStatus(out); err == nil {
				look.Tailnet = self.IP
			}
		}
	}
	if look.Here && !look.Answers {
		if info, err := client.Info(ctx); err == nil {
			look.Engine = info.Runtime()
		}
	}
	d := dnsguard.Load(dnsguard.Path(root)).Devices(look)
	if env["HOMELAB_DOMAIN"] != "" {
		d.Names = "home"
		if env[tailnet.NamesKey] == "true" {
			d.Names = "tailnet"
		}
	}
	if d.RelayOn = env[dnsrelay.Key] == "true"; d.RelayOn {
		st := dnsrelay.LoadStatus(dnsrelay.StatusPath(root))
		if !d.LANAnswers {
			d.RelayProblem = st.Problem
		}
		if st.LastFrom != "" && !st.LastAt.IsZero() {
			d.LastDevice, d.LastDeviceAt = st.LastFrom, st.LastAt.UTC().Format(time.RFC3339)
		}
	}
	return d, nil
}
