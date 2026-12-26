package domaincmd

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/npm/npmtest"
	"github.com/Snooper42/homelab-wizard/internal/turn"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// proxyFor is the https side of the fake proxy: as nginx under Nginx Proxy Manager, it refuses a name with no host, one
// switched off, one without the certificate, and one in stuck (nginx refused it) until that host is saved again.
type proxyFor struct {
	mu    sync.Mutex
	stuck map[string]int // name -> how many of its saves it still ignores
}

func (p *proxyFor) serve(t *testing.T, api *npmtest.FakeServer) (port string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"}, DNSNames: []string{"*.example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(hi *tls.ClientHelloInfo) (*tls.Certificate, error) {
		p.mu.Lock()
		stuck := p.stuck[hi.ServerName]
		p.mu.Unlock()
		if stuck > 0 {
			return nil, errors.New("not served")
		}
		c := npm.New(api.URL)
		if err := c.Login(context.Background(), api.Email, api.Password); err != nil {
			return nil, err
		}
		hosts, err := c.ProxyHosts(context.Background())
		if err != nil {
			return nil, err
		}
		if h, ok := hostOf(hosts, hi.ServerName); ok && !h.Off() && h.CertificateID > 0 {
			return &cert, nil
		}
		return nil, errors.New("unrecognized name")
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { _ = c.(*tls.Conn).Handshake(); c.Close() }()
		}
	}()
	_, port, _ = net.SplitHostPort(l.Addr().String())
	return port
}

func TestAddressCheck(t *testing.T) {
	addressWait = 300 * time.Millisecond
	t.Cleanup(func() { addressWait = 12 * time.Second })
	api := npmtest.NewFakeServer("homelab@example.com", "npm-pw")
	defer api.Close()
	proxy := &proxyFor{stuck: map[string]int{}}
	port := proxy.serve(t, api)
	apiURL, _ := url.Parse(api.URL)
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", "NPM_ADMIN_PORT="+apiURL.Port(), "NPM_API_EMAIL=homelab@example.com", "NPM_API_PASSWORD=npm-pw", "NPM_HTTPS_PORT="+port)
	service := func(project, id string) docker.FakeContainer {
		return docker.FakeContainer{Name: project + "-" + id + "-1", Image: id, Running: true, Project: project, Service: id}
	}
	clitest.FakeDocker(t, []docker.FakeContainer{service("homelab_network", "nginx-proxy-manager"), service("homelab_security", "uptime-kuma"), service("homelab_security", "vaultwarden")})
	var out strings.Builder
	h, err := newCmd(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	check := func(repair bool) string {
		t.Helper()
		client, err := h.Docker(ctx)
		if err != nil {
			t.Fatal(err)
		}
		cs, err := client.Containers(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rs := h.AddressCheck(ctx, detect.Analyze(h.Catalog, cs), h.EnvMap(), repair)
		switch {
		case len(rs) == 0:
			return "none"
		case rs[0].Name != AddressCheckName || len(rs) > 1:
			t.Fatalf("%+v", rs)
		case rs[0].Err != nil:
			return rs[0].Err.Error()
		}
		return "ok"
	}
	names := func() (out []string) {
		c := npm.New(api.URL)
		if err := c.Login(ctx, api.Email, api.Password); err != nil {
			t.Fatal(err)
		}
		hosts, _ := c.ProxyHosts(ctx)
		for _, h := range hosts {
			out = append(out, h.DomainNames...)
		}
		return out
	}
	change := func(name string, do func(*npm.ProxyHost) bool) {
		for id, h := range api.Hosts {
			if slices.Contains(h.DomainNames, name) {
				if do(&h) {
					api.Hosts[id] = h
				} else {
					delete(api.Hosts, id)
				}
			}
		}
	}

	// No certificate anywhere yet: Set up the domain hasn't run, so nothing is wrong and nothing is made.
	if got := check(true); got != "none" || len(names()) != 0 {
		t.Fatalf("before the domain is set up: %s, hosts %v", got, names())
	}
	api.Certs = []npm.Certificate{{ID: 7, Provider: "letsencrypt", DomainNames: []string{"example.com", "*.example.com"}, ExpiresOn: time.Now().AddDate(0, 2, 0).UTC().Format(time.DateTime)}}
	if err := h.DomainSetup(ctx, []string{"--auto"}); err != nil {
		t.Fatal(err)
	}
	if got := check(true); got != "ok" {
		t.Fatalf("all set up: %s\n%s", got, out.String())
	}

	// An app installed without its address: Check now says it, and the watchdog's own run makes it.
	change("uptime.example.com", func(*npm.ProxyHost) bool { return false })
	if got := check(false); !strings.HasPrefix(got, "Uptime Kuma: no secure address yet") || slices.Contains(names(), "uptime.example.com") {
		t.Fatalf("looking alone: %s, hosts %v", got, names())
	}
	if got := check(true); got != "ok" || !slices.Contains(names(), "uptime.example.com") {
		t.Fatalf("mended: %s, hosts %v\n%s", got, names(), out.String())
	}
	// On no certificate: given it.
	change("uptime.example.com", func(h *npm.ProxyHost) bool { h.CertificateID = 0; return true })
	if got := check(true); got != "ok" {
		t.Fatalf("a host without its certificate: %s", got)
	}

	// None left at all, with the certificate there: every one is made again.
	for id := range api.Hosts {
		delete(api.Hosts, id)
	}
	if got := check(true); got != "ok" || !slices.Contains(names(), "uptime.example.com") || !slices.Contains(names(), "passwords.example.com") {
		t.Fatalf("every host gone: %s, hosts %v", got, names())
	}

	// Another job (an install) is at it: left for the next run.
	change("uptime.example.com", func(*npm.ProxyHost) bool { return false })
	release, err := turn.Hold(ctx, root, "installing apps")
	if err != nil {
		t.Fatal(err)
	}
	if got := check(true); got != "none" {
		t.Errorf("during an install: %s", got)
	}
	release()
	// AUTO_DOMAIN=false: the household makes its own.
	t.Setenv("AUTO_DOMAIN", "")
	if err := h.SetEnv("AUTO_DOMAIN", "false"); err != nil {
		t.Fatal(err)
	}
	if got := check(true); got != "none" {
		t.Errorf("with AUTO_DOMAIN off: %s", got)
	}
	if err := h.SetEnv("AUTO_DOMAIN", "true"); err != nil {
		t.Fatal(err)
	}
	if got := check(true); got != "ok" {
		t.Fatalf("after them: %s", got)
	}

	// Switched off in Nginx Proxy Manager by hand: it stays off, and isn't a trouble.
	change("uptime.example.com", func(h *npm.ProxyHost) bool { h.Enabled = false; return true })
	for _, repair := range []bool{false, true} {
		if got := check(repair); got != "ok" {
			t.Errorf("switched off by hand (repair %v): %s", repair, got)
		}
	}
	change("uptime.example.com", func(h *npm.ProxyHost) bool {
		if !h.Off() {
			t.Error("a host switched off by hand was switched on")
		}
		h.Enabled = nil
		return true
	})

	// There, and still refused: saved again, and said when that doesn't help either.
	proxy.mu.Lock()
	proxy.stuck["uptime.example.com"] = 1
	proxy.mu.Unlock()
	before := len(api.Requests)
	got := check(true)
	if !strings.HasPrefix(got, "Uptime Kuma: no secure address yet") {
		t.Errorf("one that can't be mended: %s", got)
	}
	if !slices.ContainsFunc(api.Requests[before:], func(r string) bool { return strings.HasPrefix(r, "PUT /api/nginx/proxy-hosts/") }) {
		t.Error("it wasn't saved again")
	}
	// The saved login no longer works: said, with why.
	if err := h.SetEnv("NPM_API_PASSWORD", "old"); err != nil {
		t.Fatal(err)
	}
	if got := check(true); !strings.Contains(got, "NPM_API_PASSWORD") {
		t.Errorf("a refused login: %s", got)
	}
}

// Home mode: an app installed without its address on the tailnet is noticed; one asleep keeps its own.
func TestTailnetMissing(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	komga := docker.Container{ID: "1", Name: "homelab_media-komga-1", State: "running", Running: true, Image: "komga",
		Labels: map[string]string{"com.docker.compose.project": "homelab_media", "com.docker.compose.service": "komga"}}
	path := appdata.Path(root, "tailscale", "serve.json")
	if err := os.MkdirAll(strings.TrimSuffix(path, "serve.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	missing := func(served string) bool {
		if served != "" {
			if err := os.WriteFile(path, []byte(served), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return h.tailnetMissing(context.Background(), detect.Analyze(h.Catalog, []docker.Container{komga}), h.EnvMap())
	}
	if missing("") {
		t.Error("nothing is set up on the tailnet yet")
	}
	if !missing(`{"Web":{"${TS_CERT_DOMAIN}:3001":{}}}`) {
		t.Error("Komga's missing address went unnoticed")
	}
	if missing(`{"Web":{"${TS_CERT_DOMAIN}:25600":{}}}`) {
		t.Error("Komga has its address")
	}
	komga.Running, komga.State = false, "exited"
	if err := os.WriteFile(root+"/data/stopped.json", []byte(`{"komga":{"since":"2026-12-26T00:00:00Z","why":"idle"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if apps := h.tailnetApps(context.Background(), detect.Analyze(h.Catalog, []docker.Container{komga}), h.EnvMap()); !slices.ContainsFunc(apps, func(a *catalog.App) bool { return a.ID == "komga" }) {
		t.Error("an app asleep lost its address")
	}
}
