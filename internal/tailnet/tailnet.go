// Package tailnet is Home mode: without a domain, every app gets a private
// https address on your Tailscale network, https://homelab.<tailnet>.ts.net
// :<port>, with a certificate Tailscale provides. The Tailscale container
// serves them (Tailscale Serve) from a config file the CLI writes, so no
// domain, Cloudflare account, router change, or open port is needed.
package tailnet

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/ports"
)

// App is the Tailscale service.
const App = "tailscale"

// ConfigFile is the serve config, inside Tailscale's data folder (mounted
// at /var/lib/tailscale, where TS_SERVE_CONFIG points).
const ConfigFile = "data/appdata/tailscale/serve.json"

// Route is one app on the tailnet: its port there and where it answers.
type Route struct {
	App    *catalog.App
	Port   int    // the app's port on this machine, reused on the tailnet
	Target string // http://<service>:<container port>
}

// Routes are the apps with a web page, each on the port it has on this
// machine. Apps without a fixed port are left out.
func Routes(apps []*catalog.App, lookup compose.Lookup) []Route {
	var out []Route
	seen := map[int]bool{}
	for _, a := range apps {
		if !a.HasWeb() || a.Internal() || a.Local() {
			continue
		}
		port, target := 0, ""
		if n := a.Native(); n != nil {
			port, target = n.Port, fmt.Sprintf("http://host.docker.internal:%d", n.Port)
		} else {
			for _, b := range ports.AppBindings(a, lookup) {
				if b.Container == a.WebContainerPort(lookup) {
					port = b.HostPort
				}
			}
			target = fmt.Sprintf("http://%s:%d", a.ProxyTargetFor(lookup), a.WebContainerPort(lookup))
		}
		if port <= 0 || seen[port] {
			continue
		}
		seen[port] = true
		out = append(out, Route{App: a, Port: port, Target: target})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

// Forward is a plain TCP port passed through to an app on the tailnet, for
// a protocol that isn't a web page (Syncthing's sync port).
type Forward struct {
	App    *catalog.App
	Port   int    // the port on the tailnet
	Target string // <service>:<container port>
}

// tcpPorts are the apps whose own protocol devices reach on the tailnet, by
// port. Syncthing's devices sync over TCP 22000; QUIC and local discovery
// don't cross Tailscale Serve, and devices fall back to TCP by themselves.
var tcpPorts = map[string][]int{"syncthing": {22000}}

// Forwards are the TCP ports of the running apps that speak a protocol of
// their own, each passed to the app's container on the same port.
func Forwards(apps []*catalog.App, lookup compose.Lookup) []Forward {
	var out []Forward
	for _, a := range apps {
		if a.Native() != nil || a.Local() {
			continue
		}
		for _, p := range tcpPorts[a.ID] {
			out = append(out, Forward{App: a, Port: p, Target: fmt.Sprintf("%s:%d", a.ProxyTargetFor(lookup), p)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

// ServeConfig is Tailscale Serve's configuration for the routes: HTTPS on
// each port, proxied to the app, and each forward's port passed through as
// plain TCP. ${TS_CERT_DOMAIN} is filled in by the container with the
// machine's tailnet name. Tailscale takes HTTPS or TCPForward on a port,
// never both (ipn.TCPPortHandler), so a forward on a port a web page
// already has is left out: the page keeps its address.
func ServeConfig(routes []Route, forwards ...Forward) []byte {
	type handler struct {
		Proxy string `json:"Proxy"`
	}
	type web struct {
		Handlers map[string]handler `json:"Handlers"`
	}
	type tcp struct {
		HTTPS      bool   `json:"HTTPS,omitempty"`
		TCPForward string `json:"TCPForward,omitempty"`
	}
	cfg := struct {
		TCP map[string]tcp `json:"TCP"`
		Web map[string]web `json:"Web"`
	}{TCP: map[string]tcp{}, Web: map[string]web{}}
	for _, r := range routes {
		p := strconv.Itoa(r.Port)
		cfg.TCP[p] = tcp{HTTPS: true}
		cfg.Web["${TS_CERT_DOMAIN}:"+p] = web{Handlers: map[string]handler{"/": {Proxy: r.Target}}}
	}
	for _, f := range forwards {
		p := strconv.Itoa(f.Port)
		if _, taken := cfg.TCP[p]; taken || f.Port <= 0 {
			continue
		}
		cfg.TCP[p] = tcp{TCPForward: f.Target}
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	return append(data, '\n')
}

// Self is this machine on the tailnet, from `tailscale status --json`.
type Self struct {
	Running bool
	State   string // Running, NeedsLogin, ...
	Host    string // homelab.tail1234.ts.net
	IP      string // its IPv4 address on the tailnet, 100.x.y.z
	// HTTPS is whether the tailnet hands out certificates (DNS page of
	// the admin console: MagicDNS and HTTPS Certificates on).
	HTTPS bool
	// AuthURL is where to sign in while it waits for a login (no auth key).
	AuthURL string
}

// LoginLink finds the sign-in link Tailscale logs while it waits for a
// login, for when its status does not carry one yet.
var LoginLink = regexp.MustCompile(`https://login\.tailscale\.com/a/[A-Za-z0-9]+`)

// ParseStatus reads `tailscale status --json`.
func ParseStatus(data []byte) (Self, error) {
	var st struct {
		BackendState string
		AuthURL      string
		CertDomains  []string
		Self         struct {
			DNSName      string
			TailscaleIPs []string
		}
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return Self{}, fmt.Errorf("Tailscale's status could not be read: %w", err)
	}
	s := Self{Running: st.BackendState == "Running", State: st.BackendState, Host: strings.TrimSuffix(st.Self.DNSName, "."), HTTPS: len(st.CertDomains) > 0, AuthURL: st.AuthURL}
	for _, ip := range st.Self.TailscaleIPs {
		if !strings.Contains(ip, ":") {
			s.IP = ip
			break
		}
	}
	return s, nil
}

// DNSApp forwards DNS on this machine's tailnet address to AdGuard Home,
// so the tailnet's DNS setting can point every device at it.
const DNSApp = "tailnet-dns"

// DNSAdmin is where the tailnet's nameservers are set.
const DNSAdmin = "https://login.tailscale.com/admin/dns"

// Address is an app's address on the tailnet, without the scheme.
func Address(host string, port int) string { return host + ":" + strconv.Itoa(port) }
