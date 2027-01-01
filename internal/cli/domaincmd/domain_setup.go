package domaincmd

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

func (h *Cmd) DomainSetup(ctx context.Context, args []string) error {
	env0 := h.EnvMap()
	o, pos, sslSet, err := domainFlags(args, env0)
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
	if !sslSet && o.cfToken != "" {
		o.ssl = true
	}
	if o.ssl && o.cfToken == "" {
		return fmt.Errorf("--ssl issues a wildcard Let's Encrypt certificate through Cloudflare DNS; set CLOUDFLARE_API_TOKEN in .env (%s) or pass --cloudflare-token", cli.CloudflarePermissions)
	}

	p, err := h.planDomain(ctx, dom, &o)
	if err != nil || p == nil {
		return err
	}
	p.show(ctx)
	if o.dryRun {
		h.UI.Printf("\n%s\n", h.UI.Dim("Dry run: nothing was changed."))
		return nil
	}
	if err := h.GoAhead(*o.apply, "\nApply?"); err != nil {
		return err
	}
	return p.apply(ctx)
}

// domainFlags reads domain setup's flags; sslSet says whether --ssl was given.
func domainFlags(args []string, env0 map[string]string) (o domainOptions, pos []string, sslSet bool, err error) {
	fs := cli.NewFlags("domain setup")
	o = domainOptions{apply: cli.ApplyFlag(fs)}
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
	if pos, err = cli.ParseFlags(fs, args); err != nil {
		return o, nil, false, err
	}
	fs.Visit(func(f *flag.Flag) { sslSet = sslSet || f.Name == "ssl" })
	return o, pos, sslSet, nil
}

// domainPlan is what domain setup found and will do for one domain: shown as
// the plan, then applied step by step.
type domainPlan struct {
	h          *Cmd
	o          *domainOptions
	dom        string
	client     *docker.Client
	containers []docker.Container
	report     *detect.Report
	env        *envfile.File
	envChanges []envfile.Change
	envMap     map[string]string
	lookup     compose.Lookup
	routes     []domain.Route
	// lanIP is this machine's home-network address, when DNS or the home
	// record needs it; home says the home record goes in Cloudflare's DNS.
	lanIP string
	home  bool
	// public go through the tunnel; kept are home only, taken off it.
	public, kept []domain.Route
	tunnel       domain.Tunnel
	tunnelNote   string
	scheme       string
	// oldCert is the certificate renew replaced, 0 for none.
	oldCert int
}

func (p *domainPlan) running(id string) bool {
	st, _ := p.report.State(id)
	return st == detect.Running
}

// planDomain finds what domain setup will do: the apps' hostnames, how the
// home network finds them, and what goes through the tunnel. With --auto
// before the domain has been set up, it says so and returns no plan.
func (h *Cmd) planDomain(ctx context.Context, dom string, o *domainOptions) (*domainPlan, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	p := &domainPlan{h: h, o: o, dom: dom, client: client, containers: containers}
	p.report = detect.Analyze(h.Catalog, containers)
	if p.env, p.envChanges, err = envfile.Prepare(h.EnvFile, filepath.Join(h.Root, ".env.example"), domain.HostIdentity()); err != nil {
		return nil, err
	}
	if cur, _ := p.env.Get("HOMELAB_DOMAIN"); cur != dom {
		p.env.Set("HOMELAB_DOMAIN", dom)
	}
	p.envMap = p.env.Map()
	p.lookup = compose.MapLookup(p.envMap)
	if o.auto {
		// Only where Set up the domain has run: the proxy is up with its
		// certificate. DNS needs nothing (AdGuard's *.domain rewrite covers
		// new names; /etc/hosts would ask for a password).
		if !p.running(cli.NpmID) || !h.hasWildcard(ctx, p.envMap, dom) {
			h.UI.Info("new apps get their %s addresses once Setup › Set up the domain has run", dom)
			return nil, nil
		}
		// LAN only: new apps get their proxy hosts; publishing to the
		// internet stays a deliberate Set up the domain with a tunnel.
		o.dns, o.noTunnel, *o.apply = "none", true, true
	}
	if err := p.planRoutes(); err != nil {
		return nil, err
	}
	if err := p.planDNS(); err != nil {
		return nil, err
	}
	if err := p.planTunnel(ctx); err != nil {
		return nil, err
	}
	return p, nil
}

// planRoutes: which apps get a hostname: everything running with a web UI
// (plus the proxy itself and native apps), or the --apps selection.
func (p *domainPlan) planRoutes() error {
	h := p.h
	var targets []*catalog.App
	if p.o.apps != "" {
		sel, err := selector.Resolve(h.Catalog, cli.SplitList(p.o.apps), nil)
		if err != nil {
			return err
		}
		for _, a := range sel.Apps {
			if sel.Requested[a.ID] {
				targets = append(targets, a)
			}
		}
	} else {
		for _, a := range h.Catalog.Apps {
			if a.ID == cli.NpmID || a.Native() != nil || p.running(a.ID) {
				targets = append(targets, a)
			}
		}
	}
	// The homelab's own helpers go along whatever was asked for.
	p.routes = domain.Routes(append(targets, h.Catalog.HelpersOn(p.lookup)...), p.dom, p.lookup)
	return nil
}

// planDNS: LAN DNS is AdGuard when it runs and the CLI can sign in,
// otherwise /etc/hosts; and whether the home record goes in Cloudflare.
func (p *domainPlan) planDNS() error {
	o := p.o
	if o.dns == "" {
		o.dns = "hosts"
		if p.running(cli.AdguardID) && p.envMap["ADGUARD_PASSWORD"] != "" {
			o.dns = "adguard"
		}
	}
	switch o.dns {
	case "adguard", "hosts", "none":
	default:
		return fmt.Errorf("--dns must be adguard, hosts, or none")
	}
	var err error
	p.lanIP = o.ip
	if o.dns == "adguard" && p.lanIP == "" {
		if p.lanIP, err = LanAddress(); err != nil {
			return fmt.Errorf("could not detect %s's LAN address; pass --ip: %w", p.h.Host.Machine, err)
		}
	}
	// The home record: *.domain in Cloudflare's DNS leads to this machine's
	// address at home, so the apps open at home whatever DNS a device
	// asks (a VPN's, the router's). --auto leaves it: the wildcard already
	// covers a new app's name.
	p.home = o.cfToken != "" && !o.noHome && !o.auto
	if p.home && p.lanIP == "" {
		if p.lanIP, err = LanAddress(); err != nil {
			p.home = false
		}
	}
	return nil
}

// planTunnel: public hostnames through the tunnel; the household's home-only
// apps are kept off it, and taken off when they are on it.
func (p *domainPlan) planTunnel(ctx context.Context) error {
	h, o := p.h, p.o
	switch {
	case o.noTunnel:
	case p.envMap["TUNNEL_TOKEN"] == "":
		p.tunnelNote = "TUNNEL_TOKEN is empty, so no app is published to the internet"
	case o.cfToken == "":
		p.tunnelNote = "CLOUDFLARE_API_TOKEN is empty, so the tunnel's public hostnames are left as they are"
	default:
		var err error
		if p.tunnel, err = domain.ParseTunnelToken(p.envMap["TUNNEL_TOKEN"]); err != nil {
			return err
		}
		// Unread, the household's home-only list would publish every app
		// on it: nothing is published until it can be read.
		homeOnly, err := applist.HomeOnly.Read(h.Root)
		if err != nil {
			return fmt.Errorf("the home-only list can't be read, so no app is put on the internet: %w", err)
		}
		for _, r := range p.routes {
			if r.App.Public() && slices.Contains(homeOnly, r.App.ID) {
				p.kept = append(p.kept, r)
				continue
			}
			if ok, why := h.mayPublish(ctx, r.App, p.envMap); ok {
				p.public = append(p.public, r)
			} else if why != "" {
				p.tunnelNote = why
			} else if r.App.Public() {
				p.tunnelNote = r.App.Name() + " stays off the internet until homelab notify setup has run (it needs the publishers' token)"
			}
		}
	}
	return nil
}

// show prints the plan: what starts, the certificate, DNS, the tunnel, and
// each hostname.
func (p *domainPlan) show(ctx context.Context) {
	h, o, u, dom := p.h, p.o, p.h.UI, p.dom
	u.Title("Domain plan: " + dom)
	if p.running(cli.NpmID) {
		u.Info("use the running Nginx Proxy Manager")
	} else {
		u.Info("start Nginx Proxy Manager (and CrowdSec)")
	}
	for _, c := range p.envChanges {
		if c.Key == ".env" {
			u.Info("create .env from .env.example")
		}
	}
	if o.ssl {
		u.Info("wildcard certificate for *.%s from Let's Encrypt (Cloudflare DNS challenge)", dom)
	}
	switch o.dns {
	case "adguard":
		if NamesOnTailnet(p.envMap) {
			u.Info("AdGuard Home: *.%s → %s (%s's own Tailscale address)", dom, cmp.Or(HostTailnetIP(ctx), "left as it is while Tailscale is off"), h.Host.Machine)
			break
		}
		u.Info("AdGuard Home: *.%s → %s (%s)", dom, p.lanIP, h.Host.Machine)
	case "hosts":
		u.Info("add %d hostname(s) to the hosts file on %s (%s) %s", len(p.routes), h.Host.Machine, domain.HostsPath(), u.Dim("(asks for an administrator; other devices need AdGuard)"))
	case "none":
		u.Info("DNS: not changed; point *.%s at %s yourself", dom, h.Host.Machine)
	}
	if p.home {
		u.Info("Cloudflare DNS: *.%s → %s, so the apps open at home with a VPN on too %s", dom, p.lanIP, u.Dim("(DNS only: that address leads nowhere outside your home)"))
	}
	if len(p.public) > 0 {
		u.Info("Cloudflare Tunnel: publish %d app(s) through the proxy", len(p.public))
	}
	if p.tunnelNote != "" {
		u.Info("%s", p.tunnelNote)
	}
	if len(p.kept) > 0 {
		var apps []*catalog.App
		for _, r := range p.kept {
			apps = append(apps, r.App)
		}
		u.Info("home only, kept off the internet: %s %s", homeOnlyNames(apps), u.Dim("(Reach it away from home, on each one's page)"))
	}
	p.scheme = "http"
	if o.ssl || h.hasWildcard(ctx, p.envMap, dom) {
		p.scheme = "https"
	}
	u.Printf("\n  %s\n", u.Bold(fmt.Sprintf("Hostnames (%d)", len(p.routes))))
	var rows [][]string
	for _, r := range p.routes {
		flag := ""
		if len(p.public) > 0 && slices.ContainsFunc(p.public, func(q domain.Route) bool { return q.Host == r.Host }) {
			flag = u.Green("public")
		}
		rows = append(rows, []string{u.Cyan(p.scheme + "://" + r.Host), u.Dim("→ " + r.ForwardHost + ":" + strconv.Itoa(r.ForwardPort)), flag})
	}
	u.Table(nil, rows)
}

// apply carries out the plan, in its numbered steps, and lists the apps'
// addresses.
func (p *domainPlan) apply(ctx context.Context) error {
	if err := p.startProxy(ctx); err != nil {
		return err
	}
	api, err := p.signIn(ctx)
	if err != nil {
		return err
	}
	settings, err := p.certificate(ctx, api)
	if err != nil {
		return err
	}
	results, err := p.proxyHosts(ctx, api, settings)
	if err != nil {
		return err
	}
	p.retireCertificate(ctx, api, settings.CertificateID)
	if err := p.lanDNS(ctx); err != nil {
		return err
	}
	if err := p.publish(ctx); err != nil {
		return err
	}
	if err := p.unpublishKept(ctx); err != nil {
		return err
	}
	u := p.h.UI
	u.Title("Your apps")
	var rows [][]string
	for _, r := range results {
		rows = append(rows, []string{u.Cyan(p.scheme + "://" + r.Route.Host), r.Route.App.Name(), u.Dim(r.Action)})
	}
	u.Table(nil, rows)
	return nil
}

// startProxy, step 1: the proxy is running.
func (p *domainPlan) startProxy(ctx context.Context) error {
	h := p.h
	fromTailnet := h.clearTailnetURLs(p.env)
	if err := p.env.Save(); err != nil {
		return err
	}
	if err := h.recreate(ctx, p.client, p.report, fromTailnet, "with its address on "+p.dom); err != nil {
		return err
	}
	if !p.running(cli.NpmID) {
		if err := h.InstallApps(ctx, p.client, p.containers, []string{cli.NpmID, "crowdsec"}); err != nil {
			return err
		}
		// Installing can move a port that was taken; use what it saved.
		p.envMap = h.EnvMap()
	}
	if p.envMap["NPM_HTTP_PORT"] != "80" || p.envMap["NPM_HTTPS_PORT"] != "443" {
		h.UI.Warn("the proxy listens on ports %s and %s, not 80 and 443, so hostnames only work with the port added; free 80 and 443 and set NPM_HTTP_PORT/NPM_HTTPS_PORT back", p.envMap["NPM_HTTP_PORT"], p.envMap["NPM_HTTPS_PORT"])
	}
	return nil
}

// signIn, step 2: API access with the account created on NPM's first start.
func (p *domainPlan) signIn(ctx context.Context) (*npm.Client, error) {
	envMap := p.envMap
	api := npm.New("http://127.0.0.1:" + envMap["NPM_ADMIN_PORT"])
	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	p.h.UI.Printf("\n  Waiting for Nginx Proxy Manager...\n")
	if err := api.WaitHealthy(waitCtx, 2*time.Second); err != nil {
		return nil, err
	}
	if err := api.Login(ctx, envMap["NPM_API_EMAIL"], envMap["NPM_API_PASSWORD"]); err != nil {
		if errors.Is(err, npm.ErrUnauthorized) {
			return nil, fmt.Errorf("Nginx Proxy Manager rejected NPM_API_EMAIL/NPM_API_PASSWORD from .env. That account is created on NPM's first start; if NPM was set up before, create it in the NPM UI (http://localhost:%s) and update .env", envMap["NPM_ADMIN_PORT"])
		}
		return nil, err
	}
	return api, nil
}

// certificate, step 3: looked up now that NPM answers, so a slow start never
// leaves the hosts without the one they have.
func (p *domainPlan) certificate(ctx context.Context, api *npm.Client) (domain.Settings, error) {
	u, dom := p.h.UI, p.dom
	settings := domain.Settings{}
	cert, found, err := domain.FindWildcard(ctx, api, dom)
	if err != nil {
		return settings, err
	}
	if !found && p.o.ssl {
		u.Printf("  Requesting the certificate (this can take a few minutes)...\n")
		if cert, _, err = domain.WildcardCertificate(ctx, api, dom, p.o.cfToken); err != nil {
			return settings, err
		}
		u.OK("certificate issued for *.%s", dom)
		found = true
	} else if days, overdue := domain.Overdue(cert, time.Now()); found && overdue && !p.o.auto {
		cert = p.renew(ctx, api, cert, days)
	}
	if found {
		settings = domain.Settings{CertificateID: cert.ID, ForceSSL: true}
		p.scheme = "https"
	}
	return settings, nil
}

// renew is renewal, with whatever goes wrong said and the certificate there is kept in use.
func (p *domainPlan) renew(ctx context.Context, api *npm.Client, old npm.Certificate, days int) npm.Certificate {
	cert, err := p.renewal(ctx, api, old)
	if err != nil {
		p.h.UI.Warn("the certificate for *.%s %s and could not be renewed: %v", p.dom, daysLeft(days), err)
		return old
	}
	return cert
}

// renewal gets a new certificate in place of one NPM should have renewed by now: it renews with its own copy of the
// Cloudflare token it was made with, so one replaced or taken back since fails every hour, in its log alone (the owner's
// Mac, Dec 24, 2026). The old one goes once the hosts have moved (retireCertificate).
func (p *domainPlan) renewal(ctx context.Context, api *npm.Client, old npm.Certificate) (npm.Certificate, error) {
	u := p.h.UI
	if p.o.cfToken == "" {
		return old, fmt.Errorf("save a Cloudflare API token in Settings first (%s)", cli.CloudflarePermissions)
	}
	cf := domain.NewCloudflare(p.o.cfToken)
	cf.BaseURL = cli.CloudflareAPI
	if _, err := cf.ZoneID(ctx, p.dom); err != nil {
		return old, fmt.Errorf("the Cloudflare API token doesn't work (%w). Make a new one at Cloudflare, save it in Settings, then set up the domain again", err)
	}
	u.Printf("  Renewing the certificate (this can take a few minutes)...\n")
	cert, err := domain.RequestWildcard(ctx, api, p.dom, p.o.cfToken)
	if err != nil {
		return old, err
	}
	u.OK("certificate renewed for *.%s", p.dom)
	p.oldCert = old.ID
	// Its log goes on about the old one for hours: that is over.
	if err := logwatch.PutRight(p.h.Root, cli.NpmID, time.Now(), "certificate-renewal", "cloudflare-token"); err != nil {
		u.Warn("could not note the renewal: %v", err)
	}
	return cert, nil
}

// DomainRenew renews the domain's certificate and nothing else (homelab domain renew): Home's Renew, from the web page
// too, where setting up the whole domain stays at the computer. With one that isn't due it says so.
func (h *Cmd) DomainRenew(ctx context.Context, args []string) error {
	fs := cli.NewFlags("domain renew")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	env := h.EnvMap()
	dom := env["HOMELAB_DOMAIN"]
	if dom == "" {
		return errors.New("no domain is set up yet, so there is no certificate to renew")
	}
	p := &domainPlan{h: h, o: &domainOptions{apply: apply, cfToken: env["CLOUDFLARE_API_TOKEN"]}, dom: dom, envMap: env}
	api, err := p.signIn(ctx)
	if err != nil {
		return err
	}
	cert, found, err := domain.FindWildcard(ctx, api, dom)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("there is no certificate for *.%s yet: homelab domain setup makes one", dom)
	}
	days, overdue := domain.Overdue(cert, time.Now())
	if !overdue {
		h.UI.OK("the certificate for *.%s isn't due yet", dom)
		return nil
	}
	h.UI.Printf("  The certificate for *.%s %s.\n", dom, daysLeft(days))
	if err := h.GoAhead(*apply, "\nGet a new one?"); err != nil {
		return err
	}
	if cert, err = p.renewal(ctx, api, cert); err != nil {
		return err
	}
	p.retireCertificate(ctx, api, cert.ID)
	return nil
}

// daysLeft says how long a certificate has: "runs out in 12 days", "runs out today", in the words of an alert.
func daysLeft(days int) string {
	switch days {
	case 0:
		return "runs out today or already has"
	case 1:
		return "runs out tomorrow"
	}
	return fmt.Sprintf("runs out in %d days", days)
}

// retireCertificate puts the hosts still on the certificate renew replaced (a stopped app's, one the household made) on
// the new one, as NPM's own renewal would have, and removes the old one, which NPM would go on failing to renew. A
// redirection or a stream on it is the household's own: it stays, and is said.
func (p *domainPlan) retireCertificate(ctx context.Context, api *npm.Client, cert int) {
	if p.oldCert == 0 {
		return
	}
	hosts, err := api.ProxyHosts(ctx)
	if err != nil {
		p.h.UI.Warn("the old certificate stays: %v", err)
		return
	}
	for _, host := range hosts {
		if host.CertificateID != p.oldCert {
			continue
		}
		host.CertificateID = cert
		if err := api.UpdateProxyHost(ctx, host.ID, host); err != nil {
			p.h.UI.Warn("%s stays on the old certificate: %v", strings.Join(host.DomainNames, ", "), err)
		}
	}
	users, err := api.CertificateUsers(ctx, p.oldCert)
	if err == nil && len(users) > 0 {
		p.h.UI.Warn("the old certificate stays: %s still uses it. Pick the new one there in Nginx Proxy Manager", strings.Join(users, ", "))
		return
	}
	if err == nil {
		err = api.DeleteCertificate(ctx, p.oldCert)
	}
	if err != nil {
		p.h.UI.Warn("the old certificate could not be removed from Nginx Proxy Manager: %v", err)
	}
}

// proxyHosts, step 4: the proxy hosts. The phone companion's host carries its
// key, the companion's only proof that a phone reached it over https (N25):
// made here, and saved once the proxy holds it, so the companion never asks
// for a key its proxy host does not send.
func (p *domainPlan) proxyHosts(ctx context.Context, api *npm.Client, settings domain.Settings) ([]domain.Result, error) {
	h, u, dom := p.h, p.h.UI, p.dom
	companionKey, newKey := p.envMap["COMPANION_PROXY_KEY"], false
	if !companionKeyOK(companionKey) {
		var err error
		if companionKey, err = envfile.NewSecret("COMPANION_PROXY_KEY"); err != nil {
			return nil, err
		}
		newKey = true
	}
	settings.CompanionKey = companionKey
	results, err := domain.Sync(ctx, api, p.routes, settings)
	if newKey && len(results) > 0 {
		err = errors.Join(err, h.SetEnv("COMPANION_PROXY_KEY", companionKey))
	}
	if err != nil {
		return nil, err
	}
	removed, err := domain.Withdraw(ctx, api, h.Catalog.Apps, dom)
	if err != nil {
		return nil, err
	}
	for _, host := range removed {
		u.OK("removed %s: that app is kept to this computer (docs/Security.md, L1)", host)
	}
	// The whole setup (not --apps): the addresses of apps no longer
	// installed only answered 502 (the owner's Mac, Dec 2: six of them).
	if p.o.apps == "" {
		retired, err := domain.Retire(ctx, api, h.notInstalled(p.report), dom, p.lookup)
		if err != nil {
			return nil, err
		}
		for _, host := range retired {
			u.OK("removed %s: that app is no longer installed", host)
		}
	}
	off, err := domain.Retire(ctx, api, h.Catalog.HelpersOff(p.lookup), dom, p.lookup)
	if err != nil {
		return nil, err
	}
	for _, host := range off {
		u.OK("removed %s: it is turned off", host)
	}
	return results, nil
}

// lanDNS, step 5: AdGuard's *.domain rewrite or the hosts file, the home
// record in Cloudflare, and the home address kept for the watchdog.
func (p *domainPlan) lanDNS(ctx context.Context) error {
	h, u, dom, envMap, lanIP := p.h, p.h.UI, p.dom, p.envMap, p.lanIP
	tailnetNames := "" // this machine's own Tailscale address, when the rewrite leads there
	switch p.o.dns {
	case "adguard":
		// With the names on this machine's own Tailscale address, the
		// rewrite leads there; with Tailscale off now, it is left as it is
		// rather than moved back home.
		target := lanIP
		if NamesOnTailnet(envMap) {
			if target = HostTailnetIP(ctx); target == "" {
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
		for _, r := range p.routes {
			names = append(names, r.Host)
		}
		if next := domain.HostsBlock(string(current), "127.0.0.1", names); next != string(current) {
			if err := domain.WriteHosts(hostsFile, next); err != nil {
				return err
			}
		}
		u.OK("the hosts file points %d hostname(s) at %s", len(names), h.Host.Machine)
	}
	saved := domain.Home{Address: lanIP, Network: domain.NetworkOf(lanIP), AdGuard: p.o.dns == "adguard", Tailnet: tailnetNames}
	if NamesOnTailnet(envMap) && tailnetNames == "" {
		saved.Tailnet = domain.LoadHome(domain.HomePath(h.Root)).Tailnet
	}
	if p.home {
		cf := domain.NewCloudflare(p.o.cfToken)
		cf.BaseURL = cli.CloudflareAPI
		if action, err := domain.HomeRecord(ctx, cf, dom, lanIP); err != nil {
			u.Warn("Cloudflare DNS: %v; the apps open at home only on devices that ask AdGuard Home", err)
		} else {
			u.OK("Cloudflare DNS: *.%s → %s (%s)", dom, lanIP, action)
			saved.Cloudflare = true
		}
	}
	if !p.o.auto && lanIP != "" && (saved.AdGuard || saved.Cloudflare) {
		if err := saved.Save(domain.HomePath(h.Root)); err != nil {
			u.Warn("could not keep the home address for the watchdog: %v", err)
		}
	}
	return nil
}

// publish, step 6: public hostnames (the tunnel's own records beat the
// wildcard).
func (p *domainPlan) publish(ctx context.Context) error {
	if len(p.public) == 0 {
		return nil
	}
	u := p.h.UI
	var hosts []string
	for _, r := range p.public {
		hosts = append(hosts, r.Host)
	}
	cf := domain.NewCloudflare(p.o.cfToken)
	cf.BaseURL = cli.CloudflareAPI
	pub, err := domain.Publish(ctx, cf, p.tunnel, p.dom, hosts, cli.TunnelService)
	if err != nil {
		if strings.Contains(err.Error(), "Authentication error") {
			return fmt.Errorf("publishing through the tunnel: the Cloudflare token was refused; it needs %s: %w", cli.CloudflarePermissions, err)
		}
		return fmt.Errorf("publishing through the tunnel: %w", err)
	}
	for _, why := range pub.Left {
		u.Warn("%s: left as it is, as the homelab didn't make that record, so the app isn't on the internet; to put it there, remove the record in Cloudflare DNS and set up the domain again", why)
	}
	changed := 0
	for _, a := range pub.DNS {
		if a != "unchanged" {
			changed++
		}
	}
	u.OK("Cloudflare Tunnel: %d public hostname(s) (%d DNS record(s) changed, ingress %s)", len(pub.DNS), changed, map[bool]string{true: "updated", false: "unchanged"}[pub.IngressChanged])
	if !p.running(tunnelID) {
		u.Warn("cloudflared is not running yet: homelab up starts it now that TUNNEL_TOKEN is set")
	}
	return nil
}

// unpublishKept takes the household's home-only apps off the tunnel.
func (p *domainPlan) unpublishKept(ctx context.Context) error {
	if len(p.kept) == 0 {
		return nil
	}
	u := p.h.UI
	var hosts []string
	for _, r := range p.kept {
		hosts = append(hosts, r.Host)
	}
	cf := domain.NewCloudflare(p.o.cfToken)
	cf.BaseURL = cli.CloudflareAPI
	un, err := domain.Unpublish(ctx, cf, p.tunnel, p.dom, hosts, cli.TunnelService)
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
	return nil
}

type domainOptions struct {
	apps, dns, cfToken, ip              string
	ssl, noTunnel, noHome, dryRun, auto bool
	apply                               *bool
}
