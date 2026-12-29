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
	asked := len(api.Requests)
	if err := run(true, "NPM_API_PASSWORD=npm-pw"); err != nil || len(api.Requests) != asked {
		t.Errorf("no domain: %v %v", err, api.Requests[asked:])
	}
	if err := run(false, "HOMELAB_DOMAIN=example.com", "NPM_API_PASSWORD=npm-pw"); err != nil || len(api.Requests) != asked {
		t.Errorf("the proxy is off: %v %v", err, api.Requests[asked:])
	}
	if err := run(true, "HOMELAB_DOMAIN=example.com", "NPM_API_PASSWORD=wrong"); err == nil {
		t.Error("a refused sign-in said nothing")
	}
	if err := run(true, "HOMELAB_DOMAIN=example.com", "NPM_API_PASSWORD=npm-pw"); err != nil {
		t.Fatal(err)
	}
	hosts, err := c.ProxyHosts(ctx)
	if err != nil || len(hosts) != 1 || !strings.Contains(hosts[0].AdvancedConfig, ":18095") || hosts[0].ForwardHost != "stirling-pdf" {
		t.Errorf("%v %+v", err, hosts)
	}
}
