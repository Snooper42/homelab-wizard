package domaincmd

import (
	"context"
	"io"
	"net/url"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/npm/npmtest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestWakeRoutes(t *testing.T) {
	api := npmtest.NewFakeServer("homelab@example.com", "npm-pw")
	defer api.Close()
	at, _ := url.Parse(api.URL)
	ctx := context.Background()
	run := func(running bool, env ...string) error {
		t.Helper()
		root, _ := clitest.RepoCopy(t, append(env, "NPM_ADMIN_PORT="+at.Port(), "NPM_API_EMAIL=homelab@example.com")...)
		clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_network-nginx-proxy-manager-1", Image: "nginx-proxy-manager", Running: running, Project: "homelab_network", Service: "nginx-proxy-manager"}})
		h, err := newCmd(&ui.UI{Out: io.Discard}, root)
		if err != nil {
			t.Fatal(err)
		}
		return h.WakeRoutes(ctx, map[string]int{"stirling-pdf": 18095, "no-such-app": 1})
	}
	c := npm.New(api.URL)
	if err := c.Login(ctx, api.Email, api.Password); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateProxyHost(ctx, npm.ProxyHost{DomainNames: []string{"pdf.example.com"}, ForwardScheme: "http", ForwardHost: "stirling-pdf", ForwardPort: 8080}); err != nil {
		t.Fatal(err)
	}
	// Two typed in by hand: a name of the household's own by the container's name, and one to another app.
	for _, h := range []npm.ProxyHost{{DomainNames: []string{"tools.example.org"}, ForwardHost: "homelab_documents-stirling-pdf-1", ForwardPort: 8080},
		{DomainNames: []string{"other.example.org"}, ForwardHost: "vaultwarden", ForwardPort: 8080}} {
		h.ForwardScheme = "http"
		if _, err := c.CreateProxyHost(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	asked := len(api.Requests)
	was := ProxyWakes
	defer func() { ProxyWakes = was }()
	ProxyWakes = true // as on a Mac or Windows, whatever runs this test
	if err := run(true, "HOMELAB_DOMAIN=example.com", "NPM_API_PASSWORD="); err == nil || len(api.Requests) != asked {
		t.Errorf("without a sign-in it can't tell which addresses there are: %v %v", err, api.Requests[asked:])
	}
	ProxyWakes = false
	if err := run(true, "NPM_API_PASSWORD=npm-pw"); err == nil || len(api.Requests) != asked {
		t.Errorf("on Linux the proxy can't wake one: %v %v", err, api.Requests[asked:])
	}
	ProxyWakes = true
	if err := run(false, "HOMELAB_DOMAIN=example.com", "NPM_API_PASSWORD=npm-pw"); err != nil || len(api.Requests) != asked {
		t.Errorf("the proxy is off: %v %v", err, api.Requests[asked:])
	}
	if err := run(true, "HOMELAB_DOMAIN=example.com", "NPM_API_PASSWORD=wrong"); err == nil {
		t.Error("a refused sign-in said nothing")
	}
	if err := run(true, "NPM_API_PASSWORD=npm-pw"); err != nil { // no domain set in homelab: the addresses are there all the same
		t.Fatal(err)
	}
	hosts, err := c.ProxyHosts(ctx)
	if err != nil || len(hosts) != 3 {
		t.Fatalf("%v %+v", err, hosts)
	}
	for _, h := range hosts {
		if want := h.DomainNames[0] != "other.example.org"; strings.Contains(h.AdvancedConfig, ":18095") != want {
			t.Errorf("%s: %q", h.DomainNames[0], h.AdvancedConfig)
		}
	}
}
