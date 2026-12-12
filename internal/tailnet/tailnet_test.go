package tailnet

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
)

func repoCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	c, err := catalog.Load(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRoutesAndServeConfig(t *testing.T) {
	c := repoCatalog(t)
	var apps []*catalog.App
	for _, id := range []string{"vaultwarden", "immich-server", "jellyfin", "immich-database", "tailscale"} {
		a, ok := c.Get(id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		apps = append(apps, a)
	}
	lookup := compose.MapLookup(map[string]string{"VAULTWARDEN_PORT": "8087", "IMMICH_PORT": "8013"})
	routes := Routes(apps, lookup)
	got := map[string]string{}
	for _, r := range routes {
		got[r.App.ID] = Address("homelab.tail1.ts.net", r.Port) + " → " + r.Target
	}
	want := map[string]string{
		"vaultwarden":   "homelab.tail1.ts.net:8087 → http://vaultwarden:80",
		"immich-server": "homelab.tail1.ts.net:8013 → http://immich-server:2283",
		"jellyfin":      "homelab.tail1.ts.net:8096 → http://host.docker.internal:8096",
	}
	if len(got) != len(want) {
		t.Fatalf("routes %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
	var cfg struct {
		TCP map[string]struct{ HTTPS bool }
		Web map[string]struct {
			Handlers map[string]struct{ Proxy string }
		}
	}
	if err := json.Unmarshal(ServeConfig(routes), &cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.TCP["8087"].HTTPS || cfg.Web["${TS_CERT_DOMAIN}:8087"].Handlers["/"].Proxy != "http://vaultwarden:80" {
		t.Errorf("serve config: %+v", cfg)
	}
}

func TestParseStatus(t *testing.T) {
	s, err := ParseStatus([]byte(`{"BackendState":"Running","Self":{"DNSName":"homelab.tail1.ts.net.","TailscaleIPs":["fd7a:115c:a1e0::1","100.101.102.103"]}}`))
	if err != nil || !s.Running || s.Host != "homelab.tail1.ts.net" || s.IP != "100.101.102.103" {
		t.Errorf("%+v %v", s, err)
	}
	if s, _ := ParseStatus([]byte(`{"BackendState":"NeedsLogin","Self":{}}`)); s.Running || !strings.EqualFold(s.State, "needslogin") {
		t.Errorf("%+v", s)
	}
}

// Dozzle has no sign-in of its own, so it gets no tailnet address (Security.md, L1).
func TestLocalAppsHaveNoRoute(t *testing.T) {
	c := repoCatalog(t)
	dozzle, ok := c.Get("dozzle")
	if !ok || !dozzle.Local() {
		t.Fatal("dozzle should be local")
	}
	if r := Routes([]*catalog.App{dozzle}, compose.MapLookup(nil)); len(r) != 0 {
		t.Errorf("routes: %+v", r)
	}
}

func serveTCP(t *testing.T, data []byte) map[string]map[string]any {
	t.Helper()
	var cfg struct {
		TCP map[string]map[string]any
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg.TCP
}

// Syncthing's devices reach its sync port on the tailnet as plain TCP,
// passed to the container; its web page keeps its HTTPS address.
func TestSyncthingSyncPortOnTheTailnet(t *testing.T) {
	c := repoCatalog(t)
	st, ok := c.Get("syncthing")
	if !ok {
		t.Fatal("no syncthing")
	}
	lookup := compose.MapLookup(nil)
	apps := []*catalog.App{st}
	fw := Forwards(apps, lookup)
	if len(fw) != 1 || fw[0].Port != 22000 || fw[0].Target != "syncthing:22000" {
		t.Fatalf("forwards %+v", fw)
	}
	tcp := serveTCP(t, ServeConfig(Routes(apps, lookup), fw...))
	if got := tcp["22000"]; len(got) != 1 || got["TCPForward"] != "syncthing:22000" {
		t.Errorf("22000: %v, want only TCPForward syncthing:22000", got)
	}
	if got := tcp["8384"]; len(got) != 1 || got["HTTPS"] != true {
		t.Errorf("8384: %v, want only HTTPS", got)
	}
}

// Without Syncthing running there's no sync port, and the web routes' config
// is byte for byte what it was before forwards existed.
func TestNoSyncPortWithoutSyncthing(t *testing.T) {
	c := repoCatalog(t)
	vw, _ := c.Get("vaultwarden")
	lookup := compose.MapLookup(map[string]string{"VAULTWARDEN_PORT": "8087"})
	apps := []*catalog.App{vw}
	if fw := Forwards(apps, lookup); len(fw) != 0 {
		t.Fatalf("forwards %+v", fw)
	}
	got := string(ServeConfig(Routes(apps, lookup), Forwards(apps, lookup)...))
	want := `{
  "TCP": {
    "8087": {
      "HTTPS": true
    }
  },
  "Web": {
    "${TS_CERT_DOMAIN}:8087": {
      "Handlers": {
        "/": {
          "Proxy": "http://vaultwarden:80"
        }
      }
    }
  }
}
`
	if got != want {
		t.Errorf("serve config:\n%s\nwant:\n%s", got, want)
	}
}

// Tailscale takes HTTPS or TCPForward on a port, never both: when a web page
// already has the port, the forward is left out and the page keeps it.
func TestForwardNeverSharesAWebPort(t *testing.T) {
	c := repoCatalog(t)
	vw, _ := c.Get("vaultwarden")
	st, _ := c.Get("syncthing")
	lookup := compose.MapLookup(map[string]string{"VAULTWARDEN_PORT": "22000"})
	routes := Routes([]*catalog.App{vw}, lookup)
	tcp := serveTCP(t, ServeConfig(routes, Forwards([]*catalog.App{st}, lookup)...))
	if got := tcp["22000"]; len(got) != 1 || got["HTTPS"] != true {
		t.Errorf("22000: %v, want the web page's HTTPS alone", got)
	}
	// Two forwards on one port: the first keeps it.
	other := Forward{App: st, Port: 22000, Target: "other:22000"}
	tcp = serveTCP(t, ServeConfig(nil, Forward{App: st, Port: 22000, Target: "syncthing:22000"}, other))
	if tcp["22000"]["TCPForward"] != "syncthing:22000" {
		t.Errorf("22000: %v", tcp["22000"])
	}
}

// CouchDB, for Obsidian's LiveSync, is kept to the tailnet: there it has
// HTTPS on its own port (Obsidian on the iPhone and iPad needs HTTPS),
// proxied to the container from the root, where LiveSync talks to it.
func TestCouchDBIsServedOnTheTailnet(t *testing.T) {
	c := repoCatalog(t)
	couch, ok := c.Get("couchdb")
	if !ok || !couch.TailnetOnly() {
		t.Fatal("couchdb should be in the catalog, kept to the tailnet")
	}
	routes := Routes([]*catalog.App{couch}, compose.MapLookup(nil))
	if len(routes) != 1 || routes[0].Port != 5984 || routes[0].Target != "http://couchdb:5984" {
		t.Fatalf("routes: %+v", routes)
	}
	cfg := string(ServeConfig(routes))
	if !strings.Contains(cfg, `"5984": {`) || !strings.Contains(cfg, `"HTTPS": true`) || !strings.Contains(cfg, `"Proxy": "http://couchdb:5984"`) {
		t.Errorf("serve config:\n%s", cfg)
	}
	if f := Forwards([]*catalog.App{couch}, compose.MapLookup(nil)); len(f) != 0 {
		t.Errorf("CouchDB is reached over HTTPS, not a raw TCP forward: %+v", f)
	}
}
