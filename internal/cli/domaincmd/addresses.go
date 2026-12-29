package domaincmd

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/turn"
)

// AddressCheckName is the watchdog's check that every running app opens at its own https address.
const AddressCheckName = "app addresses"

// errNoProxy: the proxy itself doesn't answer, which says nothing about one app's address.
var errNoProxy = errors.New("the proxy doesn't answer")

// addressWait is how long a repaired address may take to be served: the proxy reads its settings again first.
var addressWait = 12 * time.Second

// AddressCheck opens the https address of every running app as a browser does, up to the certificate. One with no proxy
// host is refused there ("unrecognized name"), and the app only ever seems broken: installs from the web page left their
// apps so (the owner's PC, Dec 26). With repair, each is given its address, and the check fails only for those that
// still don't open. Until Set up the domain has made the certificate, there is nothing to check.
func (h *Cmd) AddressCheck(ctx context.Context, report *detect.Report, env map[string]string, repair bool) []health.Result {
	if strings.EqualFold(env["AUTO_DOMAIN"], "false") {
		return nil // the household makes its own
	}
	if _, busy := turn.First(h.Root); busy && os.Getenv(turn.Env) == "" {
		return nil // an install, say, is about to make them
	}
	dom := env["HOMELAB_DOMAIN"]
	if dom == "" {
		if repair && h.tailnetMissing(ctx, report, env) {
			if err := h.withTurn(ctx, func() error { return h.tailnetSetup(ctx, true) }); err != nil {
				h.UI.Warn("could not give every app its address on the tailnet: %v", err)
			}
		}
		return nil
	}
	if _, ok := cli.RunningContainer(report, cli.NpmID); !ok {
		return nil
	}
	p := &domainPlan{h: h, o: &domainOptions{}, dom: dom, report: report, envMap: env, lookup: compose.MapLookup(env)}
	if err := p.planRoutes(); err != nil {
		return nil
	}
	shut, err := shutAddresses(ctx, env, p.routes)
	if err != nil || len(shut) == len(p.routes) && !h.hasWildcard(ctx, env, dom) {
		return nil
	}
	r := health.Result{Name: AddressCheckName, URL: "https://" + dom, Status: 200}
	if len(shut) == 0 {
		return []health.Result{r}
	}
	why := ""
	if repair {
		if shut, err = p.openAddresses(ctx, shut); err != nil {
			why = " (" + err.Error() + ")"
		}
	} else {
		shut = p.notSwitchedOff(ctx, shut)
	}
	if len(shut) > 0 {
		r.Err = fmt.Errorf("%s: no secure address yet, so a browser can't open it%s. Set up the domain again in Setup", strings.Join(routeNames(shut), ", "), why)
	}
	return []health.Result{r}
}

// DomainRepair is `homelab domain repair`: AddressCheck with its answer said, for Home's Fix and a terminal.
func (h *Cmd) DomainRepair(ctx context.Context, args []string) error {
	fs := cli.NewFlags("domain repair")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	rs := h.AddressCheck(ctx, detect.Analyze(h.Catalog, containers), h.EnvMap(), *apply)
	switch {
	case len(rs) == 0:
		h.UI.Info("nothing to check: the apps get their addresses once Setup › Set up the domain has run")
	case rs[0].Err != nil:
		return rs[0].Err
	default:
		h.UI.OK("every running app opens at its own https address")
	}
	return nil
}

func routeNames(routes []domain.Route) []string {
	var out []string
	for _, r := range routes {
		out = append(out, r.App.Name())
	}
	slices.Sort(out)
	return out
}

// shutAddresses are the routes whose https address the proxy refuses, or answers with another name's certificate.
func shutAddresses(ctx context.Context, env map[string]string, routes []domain.Route) ([]domain.Route, error) {
	addr := net.JoinHostPort(proxyAddress(env), cmp.Or(env["NPM_HTTPS_PORT"], "443"))
	errs := make([]error, len(routes))
	var wg sync.WaitGroup
	free := make(chan struct{}, 8)
	for i, r := range routes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			free <- struct{}{}
			defer func() { <-free }()
			errs[i] = opensSecurely(ctx, addr, r.Host)
		}()
	}
	wg.Wait()
	var shut []domain.Route
	for i, err := range errs {
		if errors.Is(err, errNoProxy) {
			return nil, err
		}
		if err != nil {
			shut = append(shut, routes[i])
		}
	}
	return shut, nil
}

// opensSecurely is nil when the proxy serves host with a certificate made for it. Who signed that certificate and when it
// ends are CertificateCheck's.
func opensSecurely(ctx context.Context, addr, host string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return errNoProxy
	}
	defer raw.Close()
	err = tls.Client(raw, &tls.Config{ServerName: host, RootCAs: CertificateRoots, MinVersion: tls.VersionTLS12}).HandshakeContext(ctx)
	if ctx.Err() != nil {
		return errNoProxy
	}
	var ended x509.CertificateInvalidError
	var unknown x509.UnknownAuthorityError
	if errors.As(err, &ended) || errors.As(err, &unknown) {
		return nil
	}
	return err
}

// openAddresses gives the shut routes their addresses, and returns those still shut. One switched off in Nginx Proxy
// Manager by hand stays off, and isn't among them.
func (p *domainPlan) openAddresses(ctx context.Context, shut []domain.Route) ([]domain.Route, error) {
	h, env := p.h, p.envMap
	if env["NPM_API_EMAIL"] == "" || env["NPM_API_PASSWORD"] == "" {
		return shut, errors.New("NPM_API_EMAIL and NPM_API_PASSWORD aren't in .env")
	}
	api, err := p.signIn(ctx)
	if err != nil {
		return shut, err
	}
	hosts, err := api.ProxyHosts(ctx)
	if err != nil {
		return shut, err
	}
	if shut = withoutOff(shut, hosts); len(shut) == 0 {
		return nil, nil
	}
	var ids []string
	for _, r := range shut {
		ids = append(ids, r.App.ID)
	}
	err = h.withTurn(ctx, func() error {
		return h.DomainSetup(ctx, []string{"--auto", "--apps", strings.Join(ids, ",")})
	})
	if err != nil {
		return shut, err
	}
	if shut = stillShut(ctx, env, shut); len(shut) == 0 {
		return nil, nil
	}
	// The host is there, and the proxy doesn't serve it: nginx refused it once (its folder away, say), and Nginx Proxy
	// Manager leaves it out from then on. Saved again, it is written again.
	if hosts, err = api.ProxyHosts(ctx); err != nil {
		return shut, err
	}
	for _, r := range shut {
		if host, ok := hostOf(hosts, r.Host); ok {
			if err := api.UpdateProxyHost(ctx, host.ID, host); err != nil {
				return shut, err
			}
		}
	}
	return stillShut(ctx, env, shut), nil
}

// withTurn runs do in a turn of its own, or in the one this command already has (homelab domain repair --apply).
func (h *Cmd) withTurn(ctx context.Context, do func() error) error {
	if os.Getenv(turn.Env) == "" {
		release, err := turn.Hold(ctx, h.Root, "giving apps their addresses")
		if err != nil {
			return err
		}
		defer release()
	}
	return do()
}

// stillShut looks again until every route opens or addressWait has gone by.
func stillShut(ctx context.Context, env map[string]string, routes []domain.Route) []domain.Route {
	for end := time.Now().Add(addressWait); ; {
		left, err := shutAddresses(ctx, env, routes)
		if err == nil && len(left) == 0 {
			return nil
		}
		if err == nil {
			routes = left
		}
		if ctx.Err() != nil || time.Now().After(end) {
			return routes
		}
		time.Sleep(addressWait / 12)
	}
}

// notSwitchedOff is shut without the hosts switched off by hand, where Nginx Proxy Manager can say.
func (p *domainPlan) notSwitchedOff(ctx context.Context, shut []domain.Route) []domain.Route {
	env := p.envMap
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	api := npm.New("http://127.0.0.1:" + env["NPM_ADMIN_PORT"])
	if api.Login(ctx, env["NPM_API_EMAIL"], env["NPM_API_PASSWORD"]) != nil {
		return shut
	}
	hosts, err := api.ProxyHosts(ctx)
	if err != nil {
		return shut
	}
	return withoutOff(shut, hosts)
}

func withoutOff(routes []domain.Route, hosts []npm.ProxyHost) []domain.Route {
	return slices.DeleteFunc(slices.Clone(routes), func(r domain.Route) bool {
		host, ok := hostOf(hosts, r.Host)
		return ok && host.Off()
	})
}

func hostOf(hosts []npm.ProxyHost, name string) (npm.ProxyHost, bool) {
	for _, h := range hosts {
		if slices.ContainsFunc(h.DomainNames, func(d string) bool { return strings.EqualFold(d, name) }) {
			return h, true
		}
	}
	return npm.ProxyHost{}, false
}

// tailnetMissing: Home mode's addresses are set up, and a running app isn't among them.
func (h *Cmd) tailnetMissing(ctx context.Context, report *detect.Report, env map[string]string) bool {
	folder := filepath.Dir(appdata.Path(h.Root, "tailscale", "serve.json"))
	served, err := lockedfile.ReadIn(folder, "serve.json")
	port := func(n int) string { return fmt.Sprintf(`}:%d"`, n) }
	if env[tailnet.ServeKey] == "host" {
		served, err = lockedfile.ReadIn(folder, hostServeFile)
		port = func(n int) string { return fmt.Sprintf(`"--https=%d"`, n) }
	}
	if err != nil {
		return false
	}
	for _, r := range tailnet.Routes(h.tailnetApps(ctx, report, env), compose.MapLookup(env)) {
		if !strings.Contains(string(served), port(r.Port)) {
			return true
		}
	}
	return false
}
