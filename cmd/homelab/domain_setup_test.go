package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/npm/npmtest"
)

func TestDomainSetupEndToEnd(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_network-nginx-proxy-manager-1", Image: "homelab/nginx-proxy-manager-crowdsec", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"},
		{Name: "homelab_network-adguard-home-1", Image: "adguard/adguardhome", Running: true, Project: "homelab_network", Service: "adguard-home"},
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		{Name: "homelab_immich-immich-server-1", Image: "ghcr.io/immich-app/immich-server:v3", Running: true, Project: "homelab_immich", Service: "immich-server"},
		{Name: "homelab_security-uptime-kuma-1", Image: "louislam/uptime-kuma:2", Running: true, Project: "homelab_security", Service: "uptime-kuma"},
	})
	npmSrv := npmtest.NewFakeServer("homelab@example.com", "npm-pw")
	defer npmSrv.Close()

	rewrites := map[string]string{}
	agSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "admin" || p != "ag-pw" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/control/rewrite/list":
			var list []map[string]string
			for d, a := range rewrites {
				list = append(list, map[string]string{"domain": d, "answer": a})
			}
			_ = json.NewEncoder(w).Encode(list)
		case "/control/rewrite/add":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			rewrites[in["domain"]] = in["answer"]
		}
	}))
	defer agSrv.Close()

	badToken := false // Cloudflare turns the token away
	var ingress []map[string]any
	dns := map[string]string{}
	comments := map[string]string{}     // a CNAME's name -> its comment
	home := map[string]map[string]any{} // the DNS-only *.domain record
	cfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": v}) }
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/configurations") && r.Method == http.MethodGet:
			ok(map[string]any{"config": map[string]any{"ingress": ingress}})
		case strings.HasSuffix(r.URL.Path, "/configurations") && r.Method == http.MethodPut:
			var in struct {
				Config struct {
					Ingress []map[string]any `json:"ingress"`
				} `json:"config"`
			}
			_ = json.Unmarshal(body, &in)
			ingress = in.Config.Ingress
			ok(nil)
		case r.URL.Path == "/zones" && badToken:
			w.WriteHeader(403)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "errors": []map[string]any{{"code": 9109, "message": "Invalid access token"}}})
		case r.URL.Path == "/zones":
			ok([]map[string]string{{"id": "z1"}})
		case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodGet:
			name := r.URL.Query().Get("name")
			if rec, ok2 := home[name]; ok2 {
				ok([]map[string]any{rec})
				return
			}
			if target, ok2 := dns[name]; ok2 {
				ok([]map[string]any{{"id": name, "type": "CNAME", "content": target, "proxied": true, "comment": comments[name]}})
				return
			}
			ok([]any{})
		case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodPost:
			var rec map[string]any
			_ = json.Unmarshal(body, &rec)
			if rec["type"] == "A" {
				rec["id"] = "home"
				home[rec["name"].(string)] = rec
			} else {
				dns[rec["name"].(string)] = rec["content"].(string)
				comments[rec["name"].(string)], _ = rec["comment"].(string)
			}
			ok(rec)
		default:
			w.WriteHeader(404)
		}
	}))
	defer cfSrv.Close()
	cli.CloudflareAPI = cfSrv.URL
	defer func() { cli.CloudflareAPI = "https://api.cloudflare.com/client/v4" }()

	npmURL, _ := url.Parse(npmSrv.URL)
	agURL, _ := url.Parse(agSrv.URL)
	// Immich already has its administrator, so it may go on the internet
	// (an Immich no one has signed up to stays off it: claim.go).
	immichSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"isInitialized":true}`))
	}))
	defer immichSrv.Close()
	immichURL, _ := url.Parse(immichSrv.URL)
	token := base64.StdEncoding.EncodeToString([]byte(`{"a":"acct","t":"tun-1","s":"c2VjcmV0"}`))
	root, _ := clitest.RepoCopy(t, "IMMICH_PORT="+immichURL.Port(),
		"NPM_ADMIN_PORT="+npmURL.Port(), "NPM_API_EMAIL=homelab@example.com", "NPM_API_PASSWORD=npm-pw",
		"ADGUARD_PORT="+agURL.Port(), "ADGUARD_USER=admin", "ADGUARD_PASSWORD=ag-pw",
		"TUNNEL_TOKEN="+token, "CLOUDFLARE_API_TOKEN=cf-token", "HOMELAB_DOMAIN=example.com", "STREAM=on")

	out, code := homelabCmd(t, root, "", "domain", "setup", "Example.com", "--ip", "192.168.1.10", "--dry-run", "--ssl=false")
	if code != 0 || !strings.Contains(out, "http://photos.example.com") || !strings.Contains(out, "AdGuard Home: *.example.com → 192.168.1.10") {
		t.Fatalf("dry run exit %d:\n%s", code, out)
	}
	// With a Cloudflare token the certificate comes along by default.
	if out, _ = homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--dry-run"); !strings.Contains(out, "https://photos.example.com") || !strings.Contains(out, "Cloudflare DNS: *.example.com → 192.168.1.10") {
		t.Fatalf("dry run with a Cloudflare token should plan https and the home record:\n%s", out)
	}
	if len(npmSrv.Hosts) != 0 || len(rewrites) != 0 || len(dns) != 0 || len(home) != 0 {
		t.Fatal("a dry run must not change anything")
	}

	// After an install, --auto waits for Set up the domain (no certificate yet).
	if out, code = homelabCmd(t, root, "", "domain", "setup", "--auto", "--apps", "vaultwarden"); code != 0 || !strings.Contains(out, "once Setup › Set up the domain has run") || len(npmSrv.Hosts) != 0 {
		t.Fatalf("auto before setup (exit %d, %d hosts):\n%s", code, len(npmSrv.Hosts), out)
	}

	// The household keeps Vaultwarden home only: no hostname of it in the tunnel.
	if err := applist.HomeOnly.Set(root, "vaultwarden", true); err != nil {
		t.Fatal(err)
	}
	// Mealie was installed once: its address, as setup made it, is left
	// over and answers 502 (the owner's Mac, Dec 2).
	npmClient := npm.New(npmSrv.URL)
	if err := npmClient.Login(context.Background(), "homelab@example.com", "npm-pw"); err != nil {
		t.Fatal(err)
	}
	mealieApp, _ := clitest.CatalogOf(t).Get("mealie")
	for _, r := range domain.Routes([]*catalog.App{mealieApp}, "example.com", compose.MapLookup(nil)) {
		if _, err := npmClient.CreateProxyHost(context.Background(), npm.ProxyHost{DomainNames: []string{r.Host}, ForwardHost: r.ForwardHost, ForwardPort: r.ForwardPort}); err != nil {
			t.Fatal(err)
		}
	}
	out, code = homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--apply")
	if code != 0 || !strings.Contains(out, "home only, kept off the internet: Vaultwarden") {
		t.Fatalf("domain setup exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "removed mealie.example.com: that app is no longer installed") {
		t.Errorf("Mealie's leftover address not removed:\n%s", out)
	}
	for _, h := range npmSrv.Hosts {
		if h.DomainNames[0] == "mealie.example.com" {
			t.Errorf("Mealie's address is still there: %+v", h)
		}
	}
	hosts := map[string]string{}
	for _, h := range npmSrv.Hosts {
		hosts[h.DomainNames[0]] = h.ForwardHost
		if h.CertificateID == 0 || !h.SSLForced {
			t.Errorf("%s should use the wildcard certificate", h.DomainNames[0])
		}
		if h.DomainNames[0] == "homelab.example.com" {
			// The phone companion's host vouches for https itself (N25): the
			// tunnel never carries it, so it trusts no client's word, and it
			// sends the key now saved in .env.
			key := envValue(t, root, "COMPANION_PROXY_KEY")
			if h.TrustForwardedProto || len(key) < 24 || !strings.Contains(h.AdvancedConfig, `"`+key+`"`) {
				t.Errorf("the companion's host should carry the key saved in .env (%q), not trust X-Forwarded-Proto: %+v", key, h)
			}
			continue
		}
		if !h.TrustForwardedProto {
			t.Errorf("%s should trust X-Forwarded-Proto from the tunnel", h.DomainNames[0])
		}
	}
	if _, ok := hosts["homelab.example.com"]; !ok {
		t.Errorf("no proxy host for the phone companion (all: %v)", hosts)
	}
	for host, target := range map[string]string{
		"photos.example.com":    "immich-server",
		"passwords.example.com": "vaultwarden",
		"uptime.example.com":    "uptime-kuma",
		"npm.example.com":       "nginx-proxy-manager",
		"jellyfin.example.com":  "host.docker.internal",
	} {
		if hosts[host] != target {
			t.Errorf("%s -> %q, want %s (all: %v)", host, hosts[host], target, hosts)
		}
	}
	if rewrites["*.example.com"] != "192.168.1.10" {
		t.Errorf("AdGuard rewrites: %v", rewrites)
	}
	public := map[string]bool{}
	for _, r := range ingress {
		if h, ok := r["hostname"].(string); ok {
			public[h] = true
			if r["service"] != "http://nginx-proxy-manager:80" {
				t.Errorf("%s should go through the proxy, got %v", h, r["service"])
			}
		}
	}
	if !public["photos.example.com"] || public["passwords.example.com"] || public["uptime.example.com"] || public["npm.example.com"] {
		t.Errorf("only public apps not kept home only belong in the tunnel: %v", public)
	}
	// The homelab's own player is for home and the tailnet, whatever else is on the internet.
	if hosts["stream.example.com"] != "host.docker.internal" || public["stream.example.com"] || dns["stream.example.com"] != "" {
		t.Errorf("the player: proxied to %q, in the tunnel %v, in the internet's DNS %q", hosts["stream.example.com"], public["stream.example.com"], dns["stream.example.com"])
	}
	if hosts["passwords.example.com"] != "vaultwarden" {
		t.Error("a home-only app still opens at home through the proxy")
	}
	if dns["photos.example.com"] != "tun-1.cfargotunnel.com" {
		t.Errorf("dns: %v", dns)
	}
	// Every name leads home from any DNS server, a VPN's too.
	if rec := home["*.example.com"]; rec["content"] != "192.168.1.10" || rec["proxied"] != false {
		t.Errorf("home record: %v", home)
	}
	if saved := domain.LoadHome(domain.HomePath(root)); saved.Address != "192.168.1.10" || !saved.AdGuard || !saved.Cloudflare {
		t.Errorf("the watchdog should know the home address: %+v", saved)
	}

	// Re-running changes nothing.
	out, code = homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--apply")
	if code != 0 || strings.Contains(out, "created") || !strings.Contains(out, "unchanged") || !strings.Contains(out, "ingress unchanged") {
		t.Fatalf("second run exit %d:\n%s", code, out)
	}

	// The certificate NPM fails to renew (the owner's Mac, Dec 24): a new one takes its place on every host, one the
	// household made too, and the old one goes.
	expiring := func() int {
		t.Helper()
		c := &npmSrv.Certs[len(npmSrv.Certs)-1]
		c.ExpiresOn = time.Now().UTC().AddDate(0, 0, 12).Format(time.DateTime)
		return c.ID
	}
	setup := func() string {
		t.Helper()
		out, code := homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--apply")
		if code != 0 || strings.Contains(out, "cf-token") {
			t.Fatalf("exit %d:\n%s", code, out)
		}
		return out
	}
	old := expiring()
	npmSrv.Hosts[900] = npm.ProxyHost{DomainNames: []string{"mine.example.com"}, ForwardHost: "10.0.0.30", ForwardPort: 8000, CertificateID: old}
	// Refused: the one there is stays, on every host.
	npmSrv.RefuseCerts = true
	if out := setup(); !strings.Contains(out, "runs out in 11 days and could not be renewed") || len(npmSrv.Certs) != 1 || npmSrv.Certs[0].ID != old {
		t.Errorf("a refused renewal: %+v\n%s", npmSrv.Certs, out)
	}
	npmSrv.RefuseCerts = false
	// A token Cloudflare turns away never gets as far as the proxy.
	badToken = true
	if out, code := homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--apply"); code == 0 || !strings.Contains(out, "the Cloudflare API token doesn't work") || strings.Contains(out, "cf-token") || len(npmSrv.Certs) != 1 {
		t.Errorf("a refused token (exit %d): %+v\n%s", code, npmSrv.Certs, out)
	}
	// Home's Renew: the certificate alone, and a failure is one, with why and nothing of the token.
	if out, code := homelabCmd(t, root, "", "domain", "renew", "--apply"); code == 0 || !strings.Contains(out, "the Cloudflare API token doesn't work") || strings.Contains(out, "cf-token") || len(npmSrv.Certs) != 1 {
		t.Errorf("renew with a refused token (exit %d): %+v\n%s", code, npmSrv.Certs, out)
	}
	badToken = false
	if out, code := homelabCmd(t, root, "", "domain", "renew"); code != 0 || !strings.Contains(out, "Preview only") || npmSrv.Certs[0].ID != old {
		t.Errorf("renew's preview (exit %d): %+v\n%s", code, npmSrv.Certs, out)
	}
	said := logwatch.Problem{Known: "certificate-renewal", Title: "Certificate not renewed", Last: time.Now().Add(-time.Minute)}
	if err := (logwatch.Found{Apps: map[string][]logwatch.Problem{cli.NpmID: {said}}}).Save(root); err != nil {
		t.Fatal(err)
	}
	if out, code := homelabCmd(t, root, "", "domain", "renew", "--apply"); code != 0 || !strings.Contains(out, "certificate renewed for *.example.com") || len(npmSrv.Certs) != 1 || npmSrv.Certs[0].ID == old {
		t.Errorf("renew (exit %d): %+v\n%s", code, npmSrv.Certs, out)
	}
	for _, host := range npmSrv.Hosts {
		if host.CertificateID == old {
			t.Errorf("%v is still on the old certificate after renew", host.DomainNames)
		}
	}
	// What the proxy's log said before is over at once, and one said after is back.
	if f := logwatch.Load(root); len(f.Apps[cli.NpmID]) != 0 || len(f.Still(cli.NpmID, []logwatch.Problem{said})) != 0 {
		t.Errorf("the old failure still stands: %+v", f)
	} else if said.Last = time.Now().Add(time.Minute); len(f.Still(cli.NpmID, []logwatch.Problem{said})) != 1 {
		t.Error("a new failure is taken as put right")
	}
	made := npmSrv.Certs[0].ID
	if out, code := homelabCmd(t, root, "", "domain", "renew", "--apply"); code != 0 || !strings.Contains(out, "isn't due yet") || npmSrv.Certs[0].ID != made {
		t.Errorf("renew again (exit %d): %+v\n%s", code, npmSrv.Certs, out)
	}
	old = expiring()
	if out := setup(); !strings.Contains(out, "certificate renewed for *.example.com") || len(npmSrv.Certs) != 1 || npmSrv.Certs[0].ID == old {
		t.Errorf("the renewal: %+v\n%s", npmSrv.Certs, out)
	}
	for _, host := range npmSrv.Hosts {
		if host.CertificateID == old {
			t.Errorf("%v is still on the old certificate", host.DomainNames)
		}
	}
	// One a redirection still uses stays, and is said.
	old = expiring()
	npmSrv.Others = map[string][]map[string]any{"redirection-hosts": {{"certificate_id": old, "domain_names": []string{"old.example.com"}}}}
	if out := setup(); !strings.Contains(out, "the old certificate stays: old.example.com still uses it") || len(npmSrv.Certs) != 2 {
		t.Errorf("one in use: %+v\n%s", npmSrv.Certs, out)
	}
	// And the new one, which lasts longer, is the one kept to from then on.
	if out := setup(); strings.Contains(out, "enewing") || len(npmSrv.Certs) != 2 {
		t.Errorf("after a renewal: %+v\n%s", npmSrv.Certs, out)
	}
	delete(npmSrv.Hosts, 900)

	// A record the household has since made itself for an app's name is left,
	// and said.
	dns["photos.example.com"], comments["photos.example.com"] = "album.example.net", ""
	out, code = homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--apply")
	if code != 0 || !strings.Contains(out, "photos.example.com points at album.example.net: left as it is") || dns["photos.example.com"] != "album.example.net" {
		t.Errorf("a hand-made record (exit %d), dns %v:\n%s", code, dns, out)
	}
	dns["photos.example.com"], comments["photos.example.com"] = "tun-1.cfargotunnel.com", domain.Comment

	// A home-only list that can't be read publishes nothing: it isn't taken
	// as an empty one, and it isn't overwritten.
	list := applist.HomeOnly.Path(root)
	saved, _ := os.ReadFile(list)
	if err := os.WriteFile(list, []byte(`{"apps": ["vaultwar`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code = homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--apply")
	for _, r := range ingress {
		if r["hostname"] == "passwords.example.com" {
			t.Errorf("a home-only app was published while its list couldn't be read (exit %d):\n%s", code, out)
		}
	}
	if code == 0 || !strings.Contains(out, "home-only.json") {
		t.Errorf("an unreadable home-only list should stop Set up the domain (exit %d):\n%s", code, out)
	}
	if out, code = homelabCmd(t, root, "", "away", "off", "immich"); code == 0 {
		t.Errorf("away off over an unreadable list (exit %d):\n%s", code, out)
	}
	if data, _ := os.ReadFile(list); string(data) != `{"apps": ["vaultwar` {
		t.Errorf("the unreadable list was overwritten: %s", data)
	}
	if err := os.WriteFile(list, saved, 0o600); err != nil {
		t.Fatal(err)
	}

	// A newly installed app gets its host by itself, without a prompt.
	n := len(npmSrv.Hosts)
	for id, h := range npmSrv.Hosts {
		if h.DomainNames[0] == "uptime.example.com" {
			delete(npmSrv.Hosts, id)
		}
	}
	out, code = homelabCmd(t, root, "", "domain", "setup", "--auto", "--apps", "uptime-kuma")
	if code != 0 || len(npmSrv.Hosts) != n || !strings.Contains(out, "https://uptime.example.com") {
		t.Fatalf("auto after setup (exit %d, %d of %d hosts):\n%s", code, len(npmSrv.Hosts), n, out)
	}
}

// envValue is key's value in the homelab's .env.
func envValue(t *testing.T, root, key string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, key+"="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}
