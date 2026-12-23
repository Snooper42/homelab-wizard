package domaincmd

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// AdguardCmd sets up ad blocking: AdGuard Home's first-run wizard with a
// generated login, and, with the tailnet-dns app, what to put in the
// tailnet's DNS settings so every Tailscale device uses it.
func (h *Cmd) AdguardCmd(ctx context.Context, args []string) error {
	const usage = "usage: homelab adguard setup | check | accept | restore [--apply] | relay [on | off] | names [tailnet | home]"
	if len(args) == 0 {
		return fmt.Errorf(usage)
	}
	switch args[0] {
	case "check":
		return h.adguardCheck(ctx)
	case "accept":
		return h.adguardAccept(ctx)
	case "relay":
		return h.AdguardRelay(ctx, args[1:])
	case "names":
		return h.adguardNames(ctx, args[1:])
	case "restore":
		fs := cli.NewFlags("adguard restore")
		apply := cli.ApplyFlag(fs)
		if _, err := cli.ParseFlags(fs, args[1:]); err != nil {
			return err
		}
		return h.adguardRestore(ctx, *apply)
	case "setup":
	default:
		return fmt.Errorf(usage)
	}
	fs := cli.NewFlags("adguard setup")
	auto := fs.Bool("auto", false, "")
	if _, err := cli.ParseFlags(fs, args[1:]); err != nil {
		return err
	}
	return h.AdguardSetup(ctx, *auto)
}

// AdguardSetup answers AdGuard's wizard when it is waiting and checks the
// login otherwise. With auto (after an install) it says nothing when
// AdGuard is not running.
func (h *Cmd) AdguardSetup(ctx context.Context, auto bool) error {
	u := h.UI
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	if _, ok := cli.RunningContainer(report, cli.AdguardID); !ok {
		if auto {
			return nil
		}
		return fmt.Errorf("AdGuard Home is not running: homelab install @adblock")
	}

	env := h.EnvMap()
	ag := domain.NewAdGuard("http://127.0.0.1:"+cmp.Or(env["ADGUARD_PORT"], "3003"), cmp.Or(env["ADGUARD_USER"], "admin"), env["ADGUARD_PASSWORD"])
	setupURL := "http://127.0.0.1:" + cmp.Or(env["ADGUARD_SETUP_PORT"], "3002")
	switch {
	case ag.FirstRun(ctx, setupURL):
		if ag.Password == "" {
			if ag.Password, err = envfile.NewSecret("ADGUARD_PASSWORD"); err != nil {
				return err
			}
		}
		// Kept before AdGuard has it: a login it took and .env then missed
		// would be one nobody knows.
		f, err := envfile.Load(h.EnvFile)
		if err != nil {
			return err
		}
		f.Set("ADGUARD_USER", ag.User)
		f.Set("ADGUARD_PASSWORD", ag.Password)
		if err := f.Save(); err != nil {
			return err
		}
		if err := ag.Install(ctx, setupURL); err != nil {
			return err
		}
		// AdGuard moves its admin pages to port 80 and starts DNS.
		var checkErr error
		for i := 0; i < 15; i++ {
			if checkErr = ag.Check(ctx); checkErr == nil {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
		if checkErr != nil {
			return fmt.Errorf("AdGuard Home took the setup but does not answer yet: %w (run homelab adguard setup again in a minute)", checkErr)
		}
		u.OK("AdGuard Home is set up; its login is in Settings › AdGuard Home user and AdGuard Home password")
	case ag.Password == "":
		return fmt.Errorf("AdGuard Home was set up in its wizard: put the login you made there in Settings › AdGuard Home user and AdGuard Home password")
	default:
		if err := ag.Check(ctx); err != nil {
			return err
		}
		if !auto {
			u.OK("AdGuard Home accepts the login in Settings")
		}
	}

	if err := h.adguardUpstreams(ctx, ag, env, auto); err != nil {
		u.Warn("AdGuard Home's upstream DNS servers: %v", err)
	}

	ts, tsOK := cli.RunningContainer(report, tailnet.App)
	if _, ok := cli.RunningContainer(report, tailnet.DNSApp); !ok || !tsOK {
		if !auto && env["HOMELAB_DOMAIN"] == "" {
			u.Info("for ad blocking on every Tailscale device, at home and away: homelab install @adblock")
		}
		return nil
	}
	out, err := client.Exec(ctx, ts.Name, "tailscale", "status", "--json")
	if err != nil {
		return fmt.Errorf("reading Tailscale's status: %w", err)
	}
	self, err := tailnet.ParseStatus(out)
	if err != nil {
		return err
	}
	if self.IP == "" {
		return fmt.Errorf("Tailscale is %s, without a tailnet address yet: homelab tailnet setup says why", self.State)
	}
	u.Title("Ad blocking on every Tailscale device")
	u.Printf("  In the Tailscale admin console (%s):\n", u.Cyan(tailnet.DNSAdmin))
	u.Printf("  1. Nameservers › Add nameserver › Custom: %s, then Save.\n", u.Cyan(self.IP))
	u.Printf("  2. Turn on Override DNS servers.\n")
	u.Printf("\n  %s\n", u.Dim("While this machine is off, devices with Tailscale on cannot look up names: turn Tailscale off on them until it is back."))
	return nil
}

// adguardUpstreams gives AdGuard Home two DNS providers over TLS, asked in
// parallel (domain.Redundant), when it still has only its first-run
// wizard's one: with a single upstream, every lookup in the house fails
// whenever that one drops a connection (the owner's logs, Nov 29: Quad9's
// unexpected EOF). Upstreams the household chose are left as they are. A
// copy of AdGuardHome.yaml is kept first.
func (h *Cmd) adguardUpstreams(ctx context.Context, ag *domain.AdGuard, env map[string]string, auto bool) error {
	info, err := ag.DNSInfo(ctx)
	if err != nil {
		return err
	}
	if !domain.IsDefault(info.Upstream) {
		if !auto {
			h.UI.OK("AdGuard Home keeps the upstream DNS servers you set (%s)", strings.Join(info.Upstream, ", "))
		}
		return nil
	}
	h.keepAdguardCopy(env)
	if err := ag.SetUpstreams(ctx, domain.Redundant); err != nil {
		return err
	}
	h.UI.OK("AdGuard Home asks two DNS providers over TLS at once (%s), so one dropping a connection doesn't stop the house's lookups", strings.Join(domain.Redundant.Upstream, ", "))
	return nil
}
