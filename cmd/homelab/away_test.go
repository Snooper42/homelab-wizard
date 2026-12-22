package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// fakeTunnel is a Cloudflare with one tunnel and one zone: its ingress
// rules and its CNAME records by name, as the homelab reads and writes
// them, and records of the household's own.
type fakeTunnel struct {
	ingress []map[string]any
	dns     map[string]string // name -> CNAME target
	other   map[string]string // name -> an A record's address, not the homelab's
	byHand  map[string]bool   // names in dns the household made itself, with no comment
}

func newFakeTunnel(t *testing.T) *fakeTunnel {
	f := &fakeTunnel{dns: map[string]string{}, other: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": v}) }
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/configurations") && r.Method == http.MethodGet:
			ok(map[string]any{"config": map[string]any{"ingress": f.ingress}})
		case strings.HasSuffix(r.URL.Path, "/configurations") && r.Method == http.MethodPut:
			var in struct {
				Config struct {
					Ingress []map[string]any `json:"ingress"`
				} `json:"config"`
			}
			_ = json.Unmarshal(body, &in)
			f.ingress = in.Config.Ingress
			ok(nil)
		case r.URL.Path == "/zones":
			ok([]map[string]string{{"id": "z1"}})
		case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodGet:
			name := r.URL.Query().Get("name")
			switch {
			case f.dns[name] != "":
				rec := map[string]any{"id": name, "type": "CNAME", "content": f.dns[name], "proxied": true}
				if !f.byHand[name] {
					rec["comment"] = domain.Comment
				}
				ok([]map[string]any{rec})
			case f.other[name] != "":
				ok([]map[string]any{{"id": "own-" + name, "type": "A", "content": f.other[name]}})
			default:
				ok([]any{})
			}
		case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodPost:
			var rec map[string]any
			_ = json.Unmarshal(body, &rec)
			f.dns[rec["name"].(string)] = rec["content"].(string)
			ok(rec)
		case strings.HasPrefix(r.URL.Path, "/zones/z1/dns_records/") && r.Method == http.MethodDelete:
			delete(f.dns, strings.TrimPrefix(r.URL.Path, "/zones/z1/dns_records/"))
			ok(nil)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	saved := cli.CloudflareAPI
	cli.CloudflareAPI = srv.URL
	t.Cleanup(func() { cli.CloudflareAPI = saved })
	return f
}

// public are the hostnames in the tunnel.
func (f *fakeTunnel) public() []string {
	var out []string
	for _, r := range f.ingress {
		if h, ok := r["hostname"].(string); ok {
			out = append(out, h)
		}
	}
	return out
}

// Reach it away from home, off: the app goes on the household's list and
// its hostname comes out of the tunnel and Cloudflare's DNS, and nothing
// else does; on puts it back. An app that is never public has no switch.
func TestAwayOffKeepsAnAppHomeOnly(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server", Running: true, Project: "homelab_security", Service: "vaultwarden"},
	})
	f := newFakeTunnel(t)
	f.ingress = []map[string]any{
		{"hostname": "passwords.example.com", "service": cli.TunnelService},
		{"hostname": "photos.example.com", "service": cli.TunnelService},
		{"hostname": "homelab-away.example.com", "service": "http://host.docker.internal:8099"},
		{"service": "http_status:404"},
	}
	f.dns["passwords.example.com"] = "tun-1.cfargotunnel.com"
	f.dns["photos.example.com"] = "tun-1.cfargotunnel.com"
	token := base64.StdEncoding.EncodeToString([]byte(`{"a":"acct","t":"tun-1","s":"c2VjcmV0"}`))
	root, _ := clitest.RepoCopy(t, "TUNNEL_TOKEN="+token, "CLOUDFLARE_API_TOKEN=cf-token", "HOMELAB_DOMAIN=example.com")

	out, code := homelabCmd(t, root, "", "away", "off", "vaultwarden")
	if code != 0 || !strings.Contains(out, "Vaultwarden is home only: passwords.example.com opens on the home network, and nowhere else") {
		t.Fatalf("away off (exit %d):\n%s", code, out)
	}
	if !slices.Contains(applist.HomeOnly.Load(root, nil), "vaultwarden") {
		t.Error("vaultwarden is not on the home-only list")
	}
	if got := strings.Join(f.public(), ","); got != "photos.example.com,homelab-away.example.com" {
		t.Errorf("tunnel after off: %s", got)
	}
	if _, ok := f.dns["passwords.example.com"]; ok || f.dns["photos.example.com"] == "" {
		t.Errorf("dns after off: %v", f.dns)
	}

	out, code = homelabCmd(t, root, "", "away", "on", "vaultwarden")
	if code != 0 || !strings.Contains(out, "Vaultwarden opens away from home at https://passwords.example.com") {
		t.Fatalf("away on (exit %d):\n%s", code, out)
	}
	if slices.Contains(applist.HomeOnly.Load(root, nil), "vaultwarden") {
		t.Error("vaultwarden is still on the home-only list")
	}
	if !slices.Contains(f.public(), "passwords.example.com") || f.dns["passwords.example.com"] != "tun-1.cfargotunnel.com" {
		t.Errorf("on: tunnel %v, dns %v", f.public(), f.dns)
	}

	// A record the household made for the name is theirs: said, not removed.
	delete(f.dns, "passwords.example.com")
	f.other["passwords.example.com"] = "203.0.113.7"
	if out, code = homelabCmd(t, root, "", "away", "off", "vaultwarden"); code != 0 || !strings.Contains(out, "passwords.example.com has its own A record: left as it is") {
		t.Errorf("own record (exit %d):\n%s", code, out)
	}

	if out, code = homelabCmd(t, root, "", "away", "off", "sonarr"); code == 0 || !strings.Contains(out, "never put on the internet") {
		t.Errorf("an app that is never public (exit %d):\n%s", code, out)
	}
	if out, code = homelabCmd(t, root, "", "away", "maybe", "vaultwarden"); code == 0 || !strings.Contains(out, "usage: homelab away on|off") {
		t.Errorf("a wrong word (exit %d):\n%s", code, out)
	}
}

// A name the household gave to something else in Cloudflare is never written
// over: turning the app on says so, and neither the record nor the tunnel
// changes. Set up the domain says the same.
func TestAwayLeavesAHandMadeRecordAlone(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server", Running: true, Project: "homelab_security", Service: "vaultwarden"},
	})
	f := newFakeTunnel(t)
	f.ingress = []map[string]any{{"service": "http_status:404"}}
	f.dns["passwords.example.test"] = "vault.example.net"
	f.byHand = map[string]bool{"passwords.example.test": true}
	token := base64.StdEncoding.EncodeToString([]byte(`{"a":"acct","t":"tun-1","s":"c2VjcmV0"}`))
	root, _ := clitest.RepoCopy(t, "TUNNEL_TOKEN="+token, "CLOUDFLARE_API_TOKEN=cf-token", "HOMELAB_DOMAIN=example.test")

	out, code := homelabCmd(t, root, "", "away", "on", "vaultwarden")
	if code != 0 || !strings.Contains(out, "passwords.example.test points at vault.example.net: left as it is") || strings.Contains(out, "opens away from home at") {
		t.Errorf("away on (exit %d):\n%s", code, out)
	}
	if f.dns["passwords.example.test"] != "vault.example.net" || len(f.public()) != 0 {
		t.Errorf("dns %v, tunnel %v", f.dns, f.public())
	}
}

// Without the tunnel set up, the switch is kept for when it is.
func TestAwayWithoutTheTunnelIsKept(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "away", "off", "paperless")
	if code != 0 || !strings.Contains(out, "Paperless-ngx is home only: the internet's DNS doesn't reach it") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "data", "home-only.json")); !strings.Contains(string(data), `"paperless"`) {
		t.Errorf("home-only.json: %s", data)
	}
}

// A public app installed new starts home only; one already there, and an
// app that is never public, are left as they were.
func TestANewPublicAppStartsHomeOnly(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server", Running: false, Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "install", "audiobookshelf", "vaultwarden", "uptime-kuma", "--apply")
	if code != 0 {
		t.Fatalf("install exit %d:\n%s", code, out)
	}
	if got := strings.Join(applist.HomeOnly.Load(root, nil), ","); got != "audiobookshelf" {
		t.Errorf("home only after the install: %q, want audiobookshelf alone", got)
	}
}

// #975: with no Cloudflare token, away off can't change the tunnel, so it
// asks the internet instead of claiming the app is off it. A name still
// answering from the internet (a tunnel hostname from before) is said so.
func TestAwayOffWithoutTheTokenAsksTheInternet(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", "TUNNEL_TOKEN=", "CLOUDFLARE_API_TOKEN=")
	t.Setenv("FAKE_PUBLIC_DNS", "docs.example.com=104.21.32.1,172.67.150.2")
	out, code := homelabCmd(t, root, "", "away", "off", "paperless")
	if code != 0 || !strings.Contains(out, "docs.example.com still answers from the internet (104.21.32.1, 172.67.150.2)") || strings.Contains(out, "doesn't reach it") {
		t.Fatalf("still public: exit %d\n%s", code, out)
	}
	// Once its name leads home only, it says so.
	t.Setenv("FAKE_PUBLIC_DNS", "docs.example.com=10.0.0.30")
	if out, code := homelabCmd(t, root, "", "away", "off", "paperless"); code != 0 || !strings.Contains(out, "the internet's DNS doesn't reach it") {
		t.Fatalf("home record: exit %d\n%s", code, out)
	}
}

// #975: each app kept home only is checked as the internet sees its name,
// failing while it answers from a public address; a name that can't be
// looked up now has no check at all, rather than a pass.
func TestHomeOnlyChecks(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com")
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"vaultwarden", "paperless"} {
		if err := applist.HomeOnly.Set(root, id, true); err != nil {
			t.Fatal(err)
		}
	}
	vw, _ := h.Catalog.Get("vaultwarden")
	pl, _ := h.Catalog.Get("paperless")
	t.Setenv("FAKE_PUBLIC_DNS", vw.Subdomain()+".example.com=104.21.32.1;"+pl.Subdomain()+".example.com=10.0.0.30")
	rs := h.domainCmd().HomeOnlyChecks(context.Background(), "example.com")
	byName := map[string]error{}
	for _, r := range rs {
		byName[r.Name] = r.Err
	}
	if len(rs) != 2 {
		t.Fatalf("%+v", rs)
	}
	if err := byName["home only (Vaultwarden)"]; err == nil || !strings.Contains(err.Error(), "answers from the internet at 104.21.32.1 (Cloudflare's, so through the tunnel)") || !strings.Contains(err.Error(), "domain setup --apply") {
		t.Errorf("Vaultwarden through the tunnel: %v", err)
	}
	if err := byName["home only (Paperless-ngx)"]; err != nil {
		t.Errorf("Paperless-ngx on the home record: %v", err)
	}

	// No network: no verdict, so no check that would read as recovered.
	was := domaincmd.PublicLookup
	domaincmd.PublicLookup = func(context.Context, string) ([]string, error) { return nil, errors.New("network is unreachable") }
	t.Cleanup(func() { domaincmd.PublicLookup = was })
	if rs := h.domainCmd().HomeOnlyChecks(context.Background(), "example.com"); len(rs) != 0 {
		t.Errorf("no network: %+v", rs)
	}
}
