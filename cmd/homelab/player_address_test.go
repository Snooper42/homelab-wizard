package main

import (
	"context"
	"io"
	"net/url"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/npm/npmtest"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The homelab's own player has an address on the domain while it is on, on its port, and none once it is off. The rest
// keep theirs, and a player that was never turned on gets none.
func TestThePlayersAddressFollowsItsSwitch(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_network-nginx-proxy-manager-1", Image: "homelab/nginx-proxy-manager-crowdsec", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"},
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
	})
	srv := npmtest.NewFakeServer("homelab@example.com", "npm-pw")
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	root, _ := clitest.RepoCopy(t, "NPM_ADMIN_PORT="+u.Port(), "NPM_API_EMAIL=homelab@example.com", "NPM_API_PASSWORD=npm-pw",
		"HOMELAB_DOMAIN=example.com", "CLOUDFLARE_API_TOKEN=cf-token", "STREAM_PORT=9123")
	set := func(to string) {
		t.Helper()
		h, err := newHomelab(&ui.UI{Out: io.Discard}, root)
		if err == nil {
			err = h.SetEnv("STREAM", to)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	hosts := func(args ...string) map[string]int {
		t.Helper()
		if out, code := homelabCmd(t, root, "", append([]string{"domain", "setup"}, args...)...); code != 0 {
			t.Fatalf("%v (exit %d):\n%s", args, code, out)
		}
		got := map[string]int{}
		for _, h := range srv.Hosts {
			got[h.DomainNames[0]] = h.ForwardPort
			if h.DomainNames[0] != "stream.example.com" {
				continue
			}
			if h.ForwardHost != "host.docker.internal" {
				t.Errorf("it leads to %s", h.ForwardHost)
			}
			// An address there is all it takes to play: the proxy keeps none.
			for _, want := range []string{"access_log off;", "error_log /dev/null crit;", "proxy_buffering off;"} {
				if !strings.Contains(h.AdvancedConfig, want) {
					t.Errorf("its proxy host lacks %q:\n%s", want, h.AdvancedConfig)
				}
			}
		}
		return got
	}
	full, one := []string{"example.com", "--dns", "none", "--no-home-record", "--no-tunnel", "--apply"}, []string{"--auto", "--apps", "decypharr"}
	if got := hosts(full...); got["stream.example.com"] != 0 || got["decypharr.example.com"] == 0 {
		t.Errorf("never turned on: %v", got)
	}
	set("on")
	if got := hosts(one...); got["stream.example.com"] != 9123 {
		t.Errorf("on: %v", got)
	}
	if got := hosts(full...); got["stream.example.com"] != 9123 {
		t.Errorf("on, the whole setup again: %v", got)
	}
	set("off")
	if got := hosts(one...); got["stream.example.com"] != 0 || got["decypharr.example.com"] == 0 || got["jellyfin.example.com"] == 0 {
		t.Errorf("off: %v", got)
	}
}

// On a tailnet without a domain it is the same, through the Mac's own Tailscale.
func TestThePlayerOnTheTailnet(t *testing.T) {
	clitest.FakeDocker(t, nil)
	host, none := tailnet.Host{Self: tailnet.Self{Running: true, HTTPS: true, Host: "mac.tail1234.ts.net", IP: "100.64.0.7"}}, error(nil)
	fakeHostTailnet(t, &host, &none)
	was := domaincmd.HostServe
	t.Cleanup(func() { domaincmd.HostServe = was })
	var ran []string
	domaincmd.HostServe = func(_ context.Context, args ...string) error { ran = append(ran, strings.Join(args, " ")); return nil }
	root, _ := clitest.RepoCopy(t, tailnet.ServeKey+"=host")
	setup := func(to string) string {
		t.Helper()
		h, err := newHomelab(&ui.UI{Out: io.Discard}, root)
		if err == nil {
			err = h.SetEnv("STREAM", to)
		}
		if err != nil {
			t.Fatal(err)
		}
		ran = nil
		if out, code := homelabCmd(t, root, "", "tailnet", "setup"); code != 0 {
			t.Fatalf("exit %d:\n%s", code, out)
		}
		return strings.Join(ran, "\n")
	}
	if got := setup("off"); strings.Contains(got, "8092") {
		t.Errorf("off: %s", got)
	}
	if got := setup("on"); !strings.Contains(got, "8092") || strings.Contains(got, "funnel") {
		t.Errorf("on: %s", got)
	}
	if got := setup("off"); !strings.Contains(got, "8092") || !strings.Contains(got, "off") {
		t.Errorf("off again, its port is left open: %s", got)
	}
}
