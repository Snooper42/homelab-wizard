package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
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
	fs := newFlags("domain resolver")
	apply := applyFlag(fs)
	ip := fs.String("ip", "", "")
	undo := fs.Bool("undo", false, "")
	rest, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	dom := h.envMap()["HOMELAB_DOMAIN"]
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
			return fmt.Errorf("could not detect %s's address on the home network; pass --ip: %w", h.host.Machine, err)
		}
	}
	u := h.ui
	machine := h.host.Machine
	if domain.FindsByName(dom, lan) {
		u.OK("%s already looks up every %s name in AdGuard Home (%s)", machine, dom, domain.ResolverWhere(dom))
		return nil
	}
	u.Title(strings.ToUpper(machine[:1]) + machine[1:] + " finds its apps by name")
	u.Info("set %s: every %s name is looked up in AdGuard Home at %s", domain.ResolverWhere(dom), dom, lan)
	u.Info("%s", u.Dim("it works with a VPN on, and for apps added later; it asks for the administrator's password once"))
	if err := h.goAhead(*apply, "\nSet it?"); err != nil {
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
	u, machine := h.ui, h.host.Machine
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
	if err := h.goAhead(apply, "\nRemove it?"); err != nil {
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
	if dom := h.envMap()["HOMELAB_DOMAIN"]; dom != "" && domain.ResolverPresent(dom) {
		return true
	}
	current, err := os.ReadFile(domain.HostsPath())
	return err == nil && domain.HostsBlock(string(current), "", nil) != string(current)
}

type domainOptions struct {
	apps, dns, cfToken, ip              string
	ssl, noTunnel, noHome, dryRun, auto bool
	apply                               *bool
}

func (h *homelab) domainSetup(ctx context.Context, args []string) error {
	env0 := h.envMap()
	fs := newFlags("domain setup")
	o := domainOptions{apply: applyFlag(fs)}
	fs.StringVar(&o.apps, "apps", "", "")
	fs.StringVar(&o.dns, "dns", "", "")
	fs.BoolVar(&o.ssl, "ssl", false, "")
	fs.StringVar(&o.cfToken, "cloudflare-token", env0["CLOUDFLARE_API_TOKEN"], "")
	fs.StringVar(&o.ip, "ip", "", "")
	fs.BoolVar(&o.noTunnel, "no-tunnel", false, "")
	fs.BoolVar(&o.noHome, "no-home-record", false, "")
	fs.BoolVar(&o.dryRun, "dry-run", false, "")
	// --auto: after an install, give the new apps their hostnames without
	// asking, once the domain has been set up (the certificate exists).
	fs.BoolVar(&o.auto, "auto", false, "")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	raw := env0["HOMELAB_DOMAIN"]
	if len(pos) > 0 {
		raw = pos[0]
	}
	if o.auto && strings.EqualFold(env0["AUTO_DOMAIN"], "false") {
		return nil // switched off
	}
	if o.auto && raw == "" {
		return h.tailnetSetup(ctx, true) // Home mode: addresses on the tailnet
	}
	if o.auto && (env0["NPM_API_EMAIL"] == "" || env0["NPM_API_PASSWORD"] == "") {
		return nil
	}
	if raw == "" {
		return fmt.Errorf("usage: homelab domain setup <domain>   (for example example.com)")
	}
	dom, err := domain.Normalize(raw)
	if err != nil {
		return err
	}
	// With a Cloudflare token the certificate comes along unless --ssl=false:
	// HTTP-only hostnames would fail on every device pointed at the proxy.
	sslSet := false
	fs.Visit(func(f *flag.Flag) { sslSet = sslSet || f.Name == "ssl" })
	if !sslSet && o.cfToken != "" {
		o.ssl = true
	}
	if o.ssl && o.cfToken == "" {
		return fmt.Errorf("--ssl issues a wildcard Let's Encrypt certificate through Cloudflare DNS; set CLOUDFLARE_API_TOKEN in .env (%s) or pass --cloudflare-token", cloudflarePermissions)
	}

	client, err := h.docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.catalog, containers)
	env, envChanges, err := envfile.Prepare(h.envFile, filepath.Join(h.root, ".env.example"), domain.HostIdentity())
	if err != nil {
		return err
	}
	if cur, _ := env.Get("HOMELAB_DOMAIN"); cur != dom {
		env.Set("HOMELAB_DOMAIN", dom)
	}
	envMap := env.Map()
	lookup := compose.MapLookup(envMap)
	running := func(id string) bool { st, _ := report.State(id); return st == detect.Running }
	if o.auto {
		// Only where Set up the domain has run: the proxy is up with its
		// certificate. DNS needs nothing (AdGuard's *.domain rewrite covers
		// new names; /etc/hosts would ask for a password).
		if !running(npmID) || !h.hasWildcard(ctx, envMap, dom) {
			h.ui.Info("new apps get their %s addresses once Setup › Set up the domain has run", dom)
			return nil
		}
		// LAN only: new apps get their proxy hosts; publishing to the
		// internet stays a deliberate Set up the domain with a tunnel.
		o.dns, o.noTunnel, *o.apply = "none", true, true
	}

	// Which apps get a hostname: everything running with a web UI (plus the
	// proxy itself and native apps), or the --apps selection.
	var targets []*catalog.App
	if o.apps != "" {
		sel, err := selector.Resolve(h.catalog, splitList(o.apps), nil)
		if err != nil {
			return err
		}
		for _, a := range sel.Apps {
			if sel.Requested[a.ID] {
				targets = append(targets, a)
			}
		}
	} else {
		for _, a := range h.catalog.Apps {
			if a.ID == npmID || a.Native() != nil || running(a.ID) {
				targets = append(targets, a)
			}
		}
	}
	routes := domain.Routes(targets, dom, lookup)

	// LAN DNS: AdGuard when it runs and the CLI can sign in, otherwise /etc/hosts.
	if o.dns == "" {
		o.dns = "hosts"
		if running(adguardID) && envMap["ADGUARD_PASSWORD"] != "" {
			o.dns = "adguard"
		}
	}
	switch o.dns {
	case "adguard", "hosts", "none":
	default:
		return fmt.Errorf("--dns must be adguard, hosts, or none")
	}
	lanIP := o.ip
	if o.dns == "adguard" && lanIP == "" {
		if lanIP, err = lanAddress(); err != nil {
			return fmt.Errorf("could not detect %s's LAN address; pass --ip: %w", h.host.Machine, err)
		}
	}
	// The home record: *.domain in Cloudflare's DNS leads to this machine's
	// address at home, so the apps open at home whatever DNS a device
	// asks (a VPN's, the router's). --auto leaves it: the wildcard already
	// covers a new app's name.
	home := o.cfToken != "" && !o.noHome && !o.auto
	if home && lanIP == "" {
		if lanIP, err = lanAddress(); err != nil {
			home = false
		}
	}

	// Public hostnames through the tunnel; the household's home-only apps
	// are kept off it, and taken off when they are on it.
	var public, kept []domain.Route
	var tunnel domain.Tunnel
	tunnelNote := ""
	switch {
	case o.noTunnel:
	case envMap["TUNNEL_TOKEN"] == "":
		tunnelNote = "TUNNEL_TOKEN is empty, so no app is published to the internet"
	case o.cfToken == "":
		tunnelNote = "CLOUDFLARE_API_TOKEN is empty, so the tunnel's public hostnames are left as they are"
	default:
		if tunnel, err = domain.ParseTunnelToken(envMap["TUNNEL_TOKEN"]); err != nil {
			return err
		}
		// Unread, the household's home-only list would publish every app
		// on it: nothing is published until it can be read.
		homeOnly, err := applist.HomeOnly.Read(h.root)
		if err != nil {
			return fmt.Errorf("the home-only list can't be read, so no app is put on the internet: %w", err)
		}
		for _, r := range routes {
			if r.App.Public() && slices.Contains(homeOnly, r.App.ID) {
				kept = append(kept, r)
				continue
			}
			if ok, why := h.mayPublish(ctx, r.App, envMap); ok {
				public = append(public, r)
			} else if why != "" {
				tunnelNote = why
			} else if r.App.Public() {
				tunnelNote = r.App.Name() + " stays off the internet until homelab notify setup has run (it needs the publishers' token)"
			}
		}
	}

	// Show the plan.
	u := h.ui
	u.Title("Domain plan: " + dom)
	if running(npmID) {
		u.Info("use the running Nginx Proxy Manager")
	} else {
		u.Info("start Nginx Proxy Manager (and CrowdSec)")
	}
	for _, c := range envChanges {
		if c.Key == ".env" {
			u.Info("create .env from .env.example")
		}
	}
	if o.ssl {
		u.Info("wildcard certificate for *.%s from Let's Encrypt (Cloudflare DNS challenge)", dom)
	}
	switch o.dns {
	case "adguard":
		if namesOnTailnet(envMap) {
			u.Info("AdGuard Home: *.%s → %s (%s's own Tailscale address)", dom, cmp.Or(hostTailnetIP(ctx), "left as it is while Tailscale is off"), h.host.Machine)
			break
		}
		u.Info("AdGuard Home: *.%s → %s (%s)", dom, lanIP, h.host.Machine)
	case "hosts":
		u.Info("add %d hostname(s) to the hosts file on %s (%s) %s", len(routes), h.host.Machine, domain.HostsPath(), u.Dim("(asks for an administrator; other devices need AdGuard)"))
	case "none":
		u.Info("DNS: not changed; point *.%s at %s yourself", dom, h.host.Machine)
	}
	if home {
		u.Info("Cloudflare DNS: *.%s → %s, so the apps open at home with a VPN on too %s", dom, lanIP, u.Dim("(DNS only: that address leads nowhere outside your home)"))
	}
	if len(public) > 0 {
		u.Info("Cloudflare Tunnel: publish %d app(s) through the proxy", len(public))
	}
	if tunnelNote != "" {
		u.Info("%s", tunnelNote)
	}
	if len(kept) > 0 {
		var apps []*catalog.App
		for _, r := range kept {
			apps = append(apps, r.App)
		}
		u.Info("home only, kept off the internet: %s %s", homeOnlyNames(apps), u.Dim("(Reach it away from home, on each one's page)"))
	}
	scheme := "http"
	if o.ssl || h.hasWildcard(ctx, envMap, dom) {
		scheme = "https"
	}
	u.Printf("\n  %s\n", u.Bold(fmt.Sprintf("Hostnames (%d)", len(routes))))
	var rows [][]string
	for _, r := range routes {
		flag := ""
		if len(public) > 0 && slices.ContainsFunc(public, func(p domain.Route) bool { return p.Host == r.Host }) {
			flag = u.Green("public")
		}
		rows = append(rows, []string{u.Cyan(scheme + "://" + r.Host), u.Dim("→ " + r.ForwardHost + ":" + strconv.Itoa(r.ForwardPort)), flag})
	}
	u.Table(nil, rows)
	if o.dryRun {
		u.Printf("\n%s\n", u.Dim("Dry run: nothing was changed."))
		return nil
	}
	if err := h.goAhead(*o.apply, "\nApply?"); err != nil {
		return err
	}

	// 1. The proxy is running.
	fromTailnet := h.clearTailnetURLs(env)
	if err := env.Save(); err != nil {
		return err
	}
	if err := h.recreate(ctx, client, report, fromTailnet, "with its address on "+dom); err != nil {
		return err
	}
	if !running(npmID) {
		if err := h.installApps(ctx, client, containers, []string{npmID, "crowdsec"}); err != nil {
			return err
		}
		// Installing can move a port that was taken; use what it saved.
		envMap = h.envMap()
	}
	if envMap["NPM_HTTP_PORT"] != "80" || envMap["NPM_HTTPS_PORT"] != "443" {
		u.Warn("the proxy listens on ports %s and %s, not 80 and 443, so hostnames only work with the port added; free 80 and 443 and set NPM_HTTP_PORT/NPM_HTTPS_PORT back", envMap["NPM_HTTP_PORT"], envMap["NPM_HTTPS_PORT"])
	}

	// 2. API access with the account created on NPM's first start.
	api := npm.New("http://127.0.0.1:" + envMap["NPM_ADMIN_PORT"])
	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	u.Printf("\n  Waiting for Nginx Proxy Manager...\n")
	if err := api.WaitHealthy(waitCtx, 2*time.Second); err != nil {
		return err
	}
	if err := api.Login(ctx, envMap["NPM_API_EMAIL"], envMap["NPM_API_PASSWORD"]); err != nil {
		if errors.Is(err, npm.ErrUnauthorized) {
			return fmt.Errorf("Nginx Proxy Manager rejected NPM_API_EMAIL/NPM_API_PASSWORD from .env. That account is created on NPM's first start; if NPM was set up before, create it in the NPM UI (http://localhost:%s) and update .env", envMap["NPM_ADMIN_PORT"])
		}
		return err
	}

	// 3. Certificate: looked up now that NPM answers, so a slow start never
	// leaves the hosts without the one they have.
	settings := domain.Settings{}
	cert, found, err := domain.FindWildcard(ctx, api, dom)
	if err != nil {
		return err
	}
	if !found && o.ssl {
		u.Printf("  Requesting the certificate (this can take a few minutes)...\n")
		if cert, _, err = domain.WildcardCertificate(ctx, api, dom, o.cfToken); err != nil {
			return err
		}
		u.OK("certificate issued for *.%s", dom)
		found = true
	}
	if found {
		settings = domain.Settings{CertificateID: cert.ID, ForceSSL: true}
		scheme = "https"
	}

	// 4. Proxy hosts. The phone companion's host carries its key, the
	// companion's only proof that a phone reached it over https (N25):
	// made here, and saved once the proxy holds it, so the companion never
	// asks for a key its proxy host does not send.
	companionKey, newKey := envMap["COMPANION_PROXY_KEY"], false
	if !companionKeyOK(companionKey) {
		if companionKey, err = envfile.NewSecret("COMPANION_PROXY_KEY"); err != nil {
			return err
		}
		newKey = true
	}
	settings.CompanionKey = companionKey
	results, err := domain.Sync(ctx, api, routes, settings)
	if err != nil {
		return err
	}
	if newKey {
		if err := h.setEnv("COMPANION_PROXY_KEY", companionKey); err != nil {
			return err
		}
	}
	removed, err := domain.Withdraw(ctx, api, h.catalog.Apps, dom)
	if err != nil {
		return err
	}
	for _, host := range removed {
		u.OK("removed %s: that app is kept to this computer (docs/Security.md, L1)", host)
	}
	// The whole setup (not --apps): the addresses of apps no longer
	// installed only answered 502 (the owner's Mac, Dec 2: six of them).
	if o.apps == "" {
		retired, err := domain.Retire(ctx, api, h.notInstalled(report), dom, lookup)
		if err != nil {
			return err
		}
		for _, host := range retired {
			u.OK("removed %s: that app is no longer installed", host)
		}
	}

	// 5. LAN DNS.
	tailnetNames := "" // this machine's own Tailscale address, when the rewrite leads there
	switch o.dns {
	case "adguard":
		// With the names on this machine's own Tailscale address, the
		// rewrite leads there; with Tailscale off now, it is left as it is
		// rather than moved back home.
		target := lanIP
		if namesOnTailnet(envMap) {
			if target = hostTailnetIP(ctx); target == "" {
				u.Warn("AdGuard Home: *.%s left as it is: the names lead to this machine's own Tailscale address (%s), and Tailscale on this machine isn't connected now", dom, tailnet.NamesKey)
				break
			}
			tailnetNames = target
		}
		ag := domain.NewAdGuard("http://127.0.0.1:"+envMap["ADGUARD_PORT"], envMap["ADGUARD_USER"], envMap["ADGUARD_PASSWORD"])
		h.keepAdguardCopy(envMap)
		action, err := ag.UpsertRewrite(ctx, "*."+dom, target)
		if err != nil {
			return err
		}
		u.OK("AdGuard Home: *.%s → %s (%s)", dom, target, action)
	case "hosts":
		hostsFile := domain.HostsPath()
		current, err := os.ReadFile(hostsFile)
		if err != nil {
			return err
		}
		var names []string
		for _, r := range routes {
			names = append(names, r.Host)
		}
		if next := domain.HostsBlock(string(current), "127.0.0.1", names); next != string(current) {
			if err := domain.WriteHosts(hostsFile, next); err != nil {
				return err
			}
		}
		u.OK("the hosts file points %d hostname(s) at %s", len(names), h.host.Machine)
	}
	saved := domain.Home{Address: lanIP, Network: domain.NetworkOf(lanIP), AdGuard: o.dns == "adguard", Tailnet: tailnetNames}
	if namesOnTailnet(envMap) && tailnetNames == "" {
		saved.Tailnet = domain.LoadHome(domain.HomePath(h.root)).Tailnet
	}
	if home {
		cf := domain.NewCloudflare(o.cfToken)
		cf.BaseURL = cloudflareAPI
		if action, err := domain.HomeRecord(ctx, cf, dom, lanIP); err != nil {
			u.Warn("Cloudflare DNS: %v; the apps open at home only on devices that ask AdGuard Home", err)
		} else {
			u.OK("Cloudflare DNS: *.%s → %s (%s)", dom, lanIP, action)
			saved.Cloudflare = true
		}
	}
	if !o.auto && lanIP != "" && (saved.AdGuard || saved.Cloudflare) {
		if err := saved.Save(domain.HomePath(h.root)); err != nil {
			u.Warn("could not keep the home address for the watchdog: %v", err)
		}
	}

	// 6. Public hostnames (the tunnel's own records beat the wildcard).
	if len(public) > 0 {
		var hosts []string
		for _, r := range public {
			hosts = append(hosts, r.Host)
		}
		cf := domain.NewCloudflare(o.cfToken)
		cf.BaseURL = cloudflareAPI
		pub, err := domain.Publish(ctx, cf, tunnel, dom, hosts, tunnelService)
		if err != nil {
			if strings.Contains(err.Error(), "Authentication error") {
				return fmt.Errorf("publishing through the tunnel: the Cloudflare token was refused; it needs %s: %w", cloudflarePermissions, err)
			}
			return fmt.Errorf("publishing through the tunnel: %w", err)
		}
		changed := 0
		for _, a := range pub.DNS {
			if a != "unchanged" {
				changed++
			}
		}
		u.OK("Cloudflare Tunnel: %d public hostname(s) (%d DNS record(s) changed, ingress %s)", len(hosts), changed, map[bool]string{true: "updated", false: "unchanged"}[pub.IngressChanged])
		if !running(tunnelID) {
			u.Warn("cloudflared is not running yet: homelab up starts it now that TUNNEL_TOKEN is set")
		}
	}

	if len(kept) > 0 {
		var hosts []string
		for _, r := range kept {
			hosts = append(hosts, r.Host)
		}
		cf := domain.NewCloudflare(o.cfToken)
		cf.BaseURL = cloudflareAPI
		un, err := domain.Unpublish(ctx, cf, tunnel, dom, hosts, tunnelService)
		if err != nil {
			return fmt.Errorf("taking the home-only apps off the internet: %w", err)
		}
		for _, why := range un.Left {
			u.Warn("%s: left as it is in Cloudflare DNS, as the homelab didn't make it", why)
		}
		for _, why := range un.StillPublic {
			u.Warn("%s: the homelab didn't make them, so it leaves them; change them in Cloudflare to keep it home only", why)
		}
		if un.IngressChanged || len(un.Removed) > 0 {
			u.OK("Cloudflare Tunnel: took %d home-only hostname(s) off the internet", len(un.Removed))
		}
	}

	u.Title("Your apps")
	rows = nil
	for _, r := range results {
		rows = append(rows, []string{u.Cyan(scheme + "://" + r.Route.Host), r.Route.App.Name(), u.Dim(r.Action)})
	}
	u.Table(nil, rows)
	return nil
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
	sel, err := selector.Resolve(h.catalog, ids, nil)
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	plan, err := install.Build(install.Inputs{
		Catalog: h.catalog, EnvFile: h.envFile, EnvExample: filepath.Join(h.root, ".env.example"),
		Containers: containers, Prober: newProber(), Identity: domain.HostIdentity(), Home: home,
	}, sel)
	if err != nil {
		return err
	}
	if !plan.Ready() {
		h.showPlan("Starting "+strings.Join(ids, ", "), plan)
		return fmt.Errorf("cannot start %s", strings.Join(ids, ", "))
	}
	return install.Apply(ctx, plan, client, h.catalog, h.envFile)
}

func (h *homelab) domainStatus(ctx context.Context) error {
	env := h.envMap()
	u := h.ui
	dom := env["HOMELAB_DOMAIN"]
	u.Title("Domain")
	if dom == "" {
		u.Printf("  No domain set. Run: %s\n", u.Bold("homelab domain setup example.com"))
		return nil
	}
	u.Info("domain: %s", dom)
	u.Info("proxy listens on %s (HTTP %s, HTTPS %s)", env["LAN_BIND_IP"], env["NPM_HTTP_PORT"], env["NPM_HTTPS_PORT"])
	client, err := h.docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.catalog, containers)
	var public []string
	var homeOnly []*catalog.App
	for _, a := range h.catalog.Apps {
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
	for _, a := range h.catalog.Apps {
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
