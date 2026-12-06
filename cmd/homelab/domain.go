package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/selector"
)

const (
	npmID     = "nginx-proxy-manager"
	adguardID = "adguard-home"
	tunnelID  = "cloudflared"
	// tunnelService is where the tunnel sends public traffic: the proxy, so
	// CrowdSec sees and blocks it like LAN traffic.
	tunnelService = "http://" + npmID + ":80"
)

// cloudflareAPI is the Cloudflare API base URL (tests point it at a fake).
var cloudflareAPI = "https://api.cloudflare.com/client/v4"

func (h *homelab) domain(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: homelab domain setup [domain] | homelab domain status")
	}
	switch args[0] {
	case "setup":
		return h.domainSetup(ctx, args[1:])
	case "status":
		return h.domainStatus(ctx)
	case "resolver":
		return h.domainResolver(args[1:])
	}
	return fmt.Errorf("unknown domain command %q (setup, status, resolver)", args[0])
}

// domainResolver makes this machine look up every name under the domain
// in AdGuard Home on this machine (/etc/resolver/<domain> on a Mac),
// whatever DNS the network or a VPN sets, and for apps added later too.
// --undo takes that back, and homelab's lines in the hosts file too.
func (h *homelab) domainResolver(args []string) error {
	fs := cli.NewFlags("domain resolver")
	apply := cli.ApplyFlag(fs)
	ip := fs.String("ip", "", "")
	undo := fs.Bool("undo", false, "")
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	dom := h.EnvMap()["HOMELAB_DOMAIN"]
	if *undo {
		if len(rest) > 0 {
			dom = rest[0] // a domain the homelab had before
		}
		return h.domainResolverUndo(dom, *apply)
	}
	if dom == "" {
		return fmt.Errorf("no domain yet (HOMELAB_DOMAIN): in Home mode the tailnet's own names work already")
	}
	lan := *ip
	if lan == "" {
		var err error
		if lan, err = domain.LANAddress(); err != nil {
			return fmt.Errorf("could not detect %s's address on the home network; pass --ip: %w", h.Host.Machine, err)
		}
	}
	u := h.UI
	machine := h.Host.Machine
	if domain.FindsByName(dom, lan) {
		u.OK("%s already looks up every %s name in AdGuard Home (%s)", machine, dom, domain.ResolverWhere(dom))
		return nil
	}
	u.Title(strings.ToUpper(machine[:1]) + machine[1:] + " finds its apps by name")
	u.Info("set %s: every %s name is looked up in AdGuard Home at %s", domain.ResolverWhere(dom), dom, lan)
	u.Info("%s", u.Dim("it works with a VPN on, and for apps added later; it asks for the administrator's password once"))
	if err := h.GoAhead(*apply, "\nSet it?"); err != nil {
		return err
	}
	if err := domain.SetResolver(dom, lan); err != nil {
		return err
	}
	u.OK("%s looks up every %s name in AdGuard Home", machine, dom)
	return nil
}

// domainResolverUndo takes back what this machine was given to find its
// apps by name: homelab's resolver for dom, and homelab's lines in the
// hosts file (domain setup --dns hosts).
func (h *homelab) domainResolverUndo(dom string, apply bool) error {
	u, machine := h.UI, h.Host.Machine
	resolver := dom != "" && domain.ResolverPresent(dom)
	hostsFile := domain.HostsPath()
	current, err := os.ReadFile(hostsFile)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	next := domain.HostsBlock(string(current), "", nil)
	hosts := next != string(current)
	if !resolver && !hosts {
		u.OK("%s has nothing of homelab's for finding its apps by name: no resolver, no lines in the hosts file", machine)
		return nil
	}
	u.Title(strings.ToUpper(machine[:1]) + machine[1:] + " stops finding its apps by name")
	if resolver {
		u.Info("remove %s: %s names are looked up in the network's DNS again", domain.ResolverWhere(dom), dom)
	}
	if hosts {
		u.Info("remove homelab's lines from the hosts file (%s)", hostsFile)
	}
	u.Info("%s", u.Dim("your other devices and AdGuard Home stay as they are; it asks for the administrator's password"))
	if err := h.GoAhead(apply, "\nRemove it?"); err != nil {
		return err
	}
	if resolver {
		if err := domain.RemoveResolver(dom); err != nil {
			return err
		}
		u.OK("removed %s", domain.ResolverWhere(dom))
	}
	if hosts {
		if err := domain.WriteHosts(hostsFile, next); err != nil {
			return err
		}
		u.OK("removed homelab's lines from the hosts file")
	}
	return nil
}

// findsByName reports whether this machine has something of homelab's
// for finding its apps by name, which uninstall leaves: a resolver for
// the domain, or lines in the hosts file.
func (h *homelab) findsByName() bool {
	if dom := h.EnvMap()["HOMELAB_DOMAIN"]; dom != "" && domain.ResolverPresent(dom) {
		return true
	}
	current, err := os.ReadFile(domain.HostsPath())
	return err == nil && domain.HostsBlock(string(current), "", nil) != string(current)
}

// hasWildcard reports whether NPM already holds a *.domain certificate.
func (h *homelab) hasWildcard(ctx context.Context, env map[string]string, dom string) bool {
	api := npm.New("http://127.0.0.1:" + env["NPM_ADMIN_PORT"])
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if api.Login(ctx, env["NPM_API_EMAIL"], env["NPM_API_PASSWORD"]) != nil {
		return false
	}
	certs, err := api.Certificates(ctx)
	if err != nil {
		return false
	}
	for _, c := range certs {
		for _, d := range c.DomainNames {
			if strings.EqualFold(d, "*."+dom) {
				return true
			}
		}
	}
	return false
}

// installApps runs the normal install flow for a few apps without prompting.
func (h *homelab) installApps(ctx context.Context, client *docker.Client, containers []docker.Container, ids []string) error {
	sel, err := selector.Resolve(h.Catalog, ids, nil)
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	plan, err := install.Build(install.Inputs{
		Catalog: h.Catalog, EnvFile: h.EnvFile, EnvExample: filepath.Join(h.Root, ".env.example"),
		Containers: containers, Prober: newProber(), Identity: domain.HostIdentity(), Home: home,
	}, sel)
	if err != nil {
		return err
	}
	if !plan.Ready() {
		h.showPlan("Starting "+strings.Join(ids, ", "), plan)
		return fmt.Errorf("cannot start %s", strings.Join(ids, ", "))
	}
	return install.Apply(ctx, plan, client, h.Catalog, h.EnvFile)
}

func (h *homelab) domainStatus(ctx context.Context) error {
	env := h.EnvMap()
	u := h.UI
	dom := env["HOMELAB_DOMAIN"]
	u.Title("Domain")
	if dom == "" {
		u.Printf("  No domain set. Run: %s\n", u.Bold("homelab domain setup example.com"))
		return nil
	}
	u.Info("domain: %s", dom)
	u.Info("proxy listens on %s (HTTP %s, HTTPS %s)", env["LAN_BIND_IP"], env["NPM_HTTP_PORT"], env["NPM_HTTPS_PORT"])
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	var public []string
	var homeOnly []*catalog.App
	for _, a := range h.Catalog.Apps {
		if st, _ := report.State(a.ID); st != detect.Running {
			continue
		}
		if a.Public() && h.homeOnly(a) {
			homeOnly = append(homeOnly, a)
			continue
		}
		if ok, why := h.mayPublish(ctx, a, env); ok {
			public = append(public, a.Subdomain()+"."+dom)
		} else if why != "" && env["TUNNEL_TOKEN"] != "" {
			u.Info("%s", why)
		}
	}
	sort.Strings(public)
	switch {
	case env["TUNNEL_TOKEN"] == "":
		u.Info("public apps: none (TUNNEL_TOKEN is empty)")
	case len(public) == 0:
		u.Info("public apps: none running")
	default:
		u.Info("public apps: %s", strings.Join(public, ", "))
	}
	if len(homeOnly) > 0 {
		u.Info("home only: %s", homeOnlyNames(homeOnly))
		// Checked, not assumed: as the internet sees each name.
		for _, r := range h.homeOnlyChecks(ctx, dom) {
			if r.Err != nil {
				u.Warn("%v", r.Err)
			}
		}
	}
	if st, _ := report.State(npmID); st != detect.Running {
		u.Warn("Nginx Proxy Manager is not running")
		return nil
	}
	api := npm.New("http://127.0.0.1:" + env["NPM_ADMIN_PORT"])
	if err := api.Login(ctx, env["NPM_API_EMAIL"], env["NPM_API_PASSWORD"]); err != nil {
		u.Warn("cannot read proxy hosts: %v", err)
		return nil
	}
	hosts, err := api.ProxyHosts(ctx)
	if err != nil {
		return err
	}
	var rows [][]string
	for _, ph := range hosts {
		tls := u.Dim("http")
		if ph.CertificateID > 0 {
			tls = u.Green("https")
		}
		rows = append(rows, []string{strings.Join(ph.DomainNames, ", "), u.Dim("→ " + ph.ForwardHost + ":" + strconv.Itoa(ph.ForwardPort)), tls})
	}
	u.Printf("\n")
	u.Table([]string{"HOST", "TARGET", "TLS"}, rows)
	if left := domain.Leftover(hosts, h.notInstalled(report), dom, compose.MapLookup(env)); len(left) > 0 {
		var names []string
		for _, ph := range left {
			names = append(names, ph.DomainNames[0])
		}
		u.Warn("%d address(es) of apps no longer installed answer 502: %s (homelab domain setup removes them)", len(left), strings.Join(names, ", "))
	}
	return nil
}

// notInstalled is the catalog's apps with no container on this machine,
// leaving the proxy and apps run outside containers (Jellyfin on the Mac),
// whose addresses stay.
func (h *homelab) notInstalled(report *detect.Report) []*catalog.App {
	var out []*catalog.App
	for _, a := range h.Catalog.Apps {
		if a.ID == npmID || a.Native() != nil {
			continue
		}
		if st, _ := report.State(a.ID); st == detect.NotInstalled {
			out = append(out, a)
		}
	}
	return out
}

// cloudflarePermissions is what CLOUDFLARE_API_TOKEN needs.
const cloudflarePermissions = "Zone › Zone › Read, Zone › DNS › Edit, and Account › Cloudflare Tunnel › Edit"

// publishable reports whether an app may be published through the tunnel:
// ntfy only once its publishers use a token, since anonymous write grants
// must never face the internet.
func publishable(id string, public bool, env map[string]string) bool {
	return public && (id != "ntfy" || env["NTFY_PUBLISH_TOKEN"] != "")
}

// companionKeyOK is a COMPANION_PROXY_KEY the proxy host may carry: long,
// and letters and digits only, as it is written into nginx's settings.
var companionKeyOK = regexp.MustCompile(`^[A-Za-z0-9]{24,128}$`).MatchString
