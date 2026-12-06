package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// fakeHostTailnet makes *host this machine's own Tailscale (err when it
// isn't installed) until the test ends.
func fakeHostTailnet(t *testing.T, host *tailnet.Host, err *error) {
	t.Helper()
	prev := domaincmd.HostTailnet
	domaincmd.HostTailnet = func(context.Context) (tailnet.Host, error) { return *host, *err }
	t.Cleanup(func() { domaincmd.HostTailnet = prev })
}

// fakeAdGuardRewrites is AdGuard Home's rewrite API over rewrites.
func fakeAdGuardRewrites(t *testing.T, rewrites map[string]string) *url.URL {
	t.Helper()
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/control/rewrite/list":
			var list []map[string]string
			for d, a := range rewrites {
				list = append(list, map[string]string{"domain": d, "answer": a})
			}
			_ = json.NewEncoder(w).Encode(list)
		case "/control/rewrite/update":
			var in map[string]map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			rewrites[in["update"]["domain"]] = in["update"]["answer"]
		case "/control/rewrite/add":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			rewrites[in["domain"]] = in["answer"]
		}
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u
}

func TestFollowHomeOnTailnet(t *testing.T) {
	rewrites := map[string]string{"*.example.com": "100.64.0.7"}
	ag := fakeAdGuardRewrites(t, rewrites)
	record := map[string]any{"id": "r1", "type": "A", "content": "192.168.1.10", "proxied": false, "comment": domain.HomeComment}
	cfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": v}) }
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/zones":
			ok([]map[string]string{{"id": "z1"}})
		case r.Method == http.MethodGet:
			ok([]map[string]any{record})
		case r.Method == http.MethodPut:
			_ = json.Unmarshal(body, &record)
			ok(record)
		}
	}))
	defer cfSrv.Close()
	cli.CloudflareAPI = cfSrv.URL
	defer func() { cli.CloudflareAPI = "https://api.cloudflare.com/client/v4" }()
	ip := "192.168.1.10"
	fakeLAN(t, &ip)
	host, hostErr := tailnet.Host{Self: tailnet.Self{Running: true, IP: "100.64.0.7"}}, error(nil)
	fakeHostTailnet(t, &host, &hostErr)

	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: io.Discard}, root)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"HOMELAB_DOMAIN": "example.com", "CLOUDFLARE_API_TOKEN": "cf", "ADGUARD_PORT": ag.Port(), "ADGUARD_USER": "admin", "ADGUARD_PASSWORD": "pw", tailnet.NamesKey: "true"}
	ctx := context.Background()
	path := domain.HomePath(root)
	if err := (domain.Home{Address: "192.168.1.10", Network: "192.168.1.0/24", AdGuard: true, Cloudflare: true, Tailnet: "100.64.0.7"}).Save(path); err != nil {
		t.Fatal(err)
	}
	if moved := h.domainCmd().FollowHome(ctx, env); moved != nil {
		t.Fatalf("nothing changed: %v", moved)
	}

	// The router gave this machine a new address: Cloudflare's record
	// follows it, AdGuard's names stay on the Tailscale address.
	ip = "192.168.1.23"
	moved := h.domainCmd().FollowHome(ctx, env)
	if len(moved) != 1 || !strings.HasPrefix(moved[0], "Cloudflare DNS: *.example.com → 192.168.1.23") {
		t.Fatalf("moved: %v", moved)
	}
	if rewrites["*.example.com"] != "100.64.0.7" || record["content"] != "192.168.1.23" {
		t.Fatalf("rewrites %v, record %v", rewrites, record)
	}
	if saved := domain.LoadHome(path); saved.Address != "192.168.1.23" || saved.Tailnet != "100.64.0.7" {
		t.Fatalf("saved %+v", saved)
	}

	// Tailscale off on this machine: the names stay where they are.
	host = tailnet.Host{Self: tailnet.Self{State: "Stopped"}}
	if moved := h.domainCmd().FollowHome(ctx, env); moved != nil || rewrites["*.example.com"] != "100.64.0.7" {
		t.Fatalf("Tailscale off: %v %v", moved, rewrites)
	}

	// A new Tailscale address (signed out and in again): AdGuard's names follow it.
	host = tailnet.Host{Self: tailnet.Self{Running: true, IP: "100.64.0.9"}}
	moved = h.domainCmd().FollowHome(ctx, env)
	if len(moved) != 1 || moved[0] != "AdGuard Home: *.example.com → 100.64.0.9" || rewrites["*.example.com"] != "100.64.0.9" {
		t.Fatalf("new Tailscale address: %v %v", moved, rewrites)
	}
	if saved := domain.LoadHome(path); saved.Tailnet != "100.64.0.9" {
		t.Fatalf("saved %+v", saved)
	}

	// Back on the home network's address (NAMES_ON_TAILNET off): a new home
	// address moves AdGuard's names again, as before.
	env[tailnet.NamesKey] = "false"
	ip = "192.168.1.30"
	moved = h.domainCmd().FollowHome(ctx, env)
	if len(moved) != 2 || rewrites["*.example.com"] != "192.168.1.30" {
		t.Fatalf("home: %v %v", moved, rewrites)
	}
}

func TestAdguardNames(t *testing.T) {
	rewrites := map[string]string{"*.example.com": "192.168.1.10"}
	ag := fakeAdGuardRewrites(t, rewrites)
	ip := "192.168.1.10"
	fakeLAN(t, &ip)
	host, hostErr := tailnet.Host{Self: tailnet.Self{Running: true, IP: "100.64.0.7"}, AcceptsDNS: true}, error(nil)
	fakeHostTailnet(t, &host, &hostErr)
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", "ADGUARD_PORT="+ag.Port(), "ADGUARD_USER=admin", "ADGUARD_PASSWORD=pw")
	if err := (domain.Home{Address: "192.168.1.10", Network: "192.168.1.0/24", AdGuard: true, Cloudflare: true}).Save(domain.HomePath(root)); err != nil {
		t.Fatal(err)
	}
	env := func() string { data, _ := os.ReadFile(filepath.Join(root, ".env")); return string(data) }

	out, code := homelabCmd(t, root, "", "adguard", "names", "tailnet")
	if code != 0 || rewrites["*.example.com"] != "100.64.0.7" || !strings.Contains(env(), tailnet.NamesKey+"=true") {
		t.Fatalf("tailnet: code %d, rewrites %v\n%s", code, rewrites, out)
	}
	if saved := domain.LoadHome(domain.HomePath(root)); saved.Tailnet != "100.64.0.7" || saved.Address != "192.168.1.10" || !saved.Cloudflare {
		t.Fatalf("saved %+v", saved)
	}
	// This machine asks the tailnet's DNS for itself: said, with the fix.
	if !strings.Contains(out, "set --accept-dns=false") {
		t.Fatalf("no warning about this machine's own DNS:\n%s", out)
	}
	if out, _ := homelabCmd(t, root, "", "adguard", "names"); !strings.Contains(out, "own Tailscale address") {
		t.Fatalf("where they lead:\n%s", out)
	}

	out, code = homelabCmd(t, root, "", "adguard", "names", "home")
	if code != 0 || rewrites["*.example.com"] != "192.168.1.10" || !strings.Contains(env(), tailnet.NamesKey+"=false") {
		t.Fatalf("home: code %d, rewrites %v\n%s", code, rewrites, out)
	}
	if saved := domain.LoadHome(domain.HomePath(root)); saved.Tailnet != "" {
		t.Fatalf("saved %+v", saved)
	}

	// Nothing changes when this machine's own Tailscale can't be used.
	host = tailnet.Host{Self: tailnet.Self{State: "Stopped"}}
	if out, code := homelabCmd(t, root, "", "adguard", "names", "tailnet"); code == 0 || !strings.Contains(out, "isn't connected (Stopped)") || rewrites["*.example.com"] != "192.168.1.10" {
		t.Fatalf("stopped: code %d %v\n%s", code, rewrites, out)
	}
	hostErr = domaincmd.ErrNoHostTailscale
	if out, code := homelabCmd(t, root, "", "adguard", "names", "tailnet"); code == 0 || !strings.Contains(out, "install it from tailscale.com") || strings.Contains(env(), tailnet.NamesKey+"=true") {
		t.Fatalf("not installed: code %d\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "adguard", "names", "away"); code == 0 || !strings.Contains(out, "usage: homelab adguard names") {
		t.Fatalf("a wrong word: code %d\n%s", code, out)
	}
}

func TestAdguardNamesNeedsADomain(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=", "ADGUARD_PASSWORD=pw")
	if out, code := homelabCmd(t, root, "", "adguard", "names", "tailnet"); code == 0 || !strings.Contains(out, "no domain is set") {
		t.Fatalf("code %d\n%s", code, out)
	}
}

func TestTailnetDNSPrefersTheMacsOwn(t *testing.T) {
	host, hostErr := tailnet.Host{Self: tailnet.Self{Running: true, IP: "100.64.0.9"}}, error(nil)
	fakeHostTailnet(t, &host, &hostErr)
	prev := domaincmd.TailnetSelfIP
	domaincmd.TailnetSelfIP = func(context.Context, *docker.Client, *detect.Report) string { return "100.64.0.7" }
	t.Cleanup(func() { domaincmd.TailnetSelfIP = prev })
	h := &homelab{Homelab: &cli.Homelab{UI: &ui.UI{Out: &bytes.Buffer{}}}}
	ctx := context.Background()

	if ip, also := h.domainCmd().TailnetDNS(ctx, nil, nil, map[string]string{"LAN_BIND_IP": "0.0.0.0"}); ip != "100.64.0.9" || also != "100.64.0.7" {
		t.Fatalf("every address: %q %q", ip, also)
	}
	// AdGuard Home's DNS on 127.0.0.1 only (the relay on): the Mac's own
	// Tailscale address doesn't reach it, the container's does.
	if ip, also := h.domainCmd().TailnetDNS(ctx, nil, nil, map[string]string{"ADGUARD_DNS_BIND_IP": "127.0.0.1"}); ip != "100.64.0.7" || also != "" {
		t.Fatalf("on 127.0.0.1: %q %q", ip, also)
	}
	host = tailnet.Host{Self: tailnet.Self{State: "Stopped"}}
	if ip, also := h.domainCmd().TailnetDNS(ctx, nil, nil, map[string]string{}); ip != "100.64.0.7" || also != "" {
		t.Fatalf("Tailscale off on the Mac: %q %q", ip, also)
	}
}

// Set up the domain, with the names on this machine's own Tailscale: its
// plan says that address, never the home-network one, and with Tailscale
// off it says the names are left as they are.
func TestDomainSetupPlansTheTailnetNames(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_network-nginx-proxy-manager-1", Image: "homelab/nginx-proxy-manager-crowdsec", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"},
		{Name: "homelab_network-adguard-home-1", Image: "adguard/adguardhome", Running: true, Project: "homelab_network", Service: "adguard-home"},
	})
	host, hostErr := tailnet.Host{Self: tailnet.Self{Running: true, IP: "100.64.0.7"}}, error(nil)
	fakeHostTailnet(t, &host, &hostErr)
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", tailnet.NamesKey+"=true", "ADGUARD_PASSWORD=pw")
	out, code := homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--dry-run", "--ssl=false")
	if code != 0 || !strings.Contains(out, "AdGuard Home: *.example.com → 100.64.0.7") || strings.Contains(out, "AdGuard Home: *.example.com → 192.168.1.10") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	host = tailnet.Host{Self: tailnet.Self{State: "Stopped"}}
	if out, _ := homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--dry-run", "--ssl=false"); !strings.Contains(out, "left as it is while Tailscale is off") {
		t.Fatalf("Tailscale off:\n%s", out)
	}
}
