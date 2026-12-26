package main

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/npm/npmtest"
)

// The owner's PC, Dec 26: an app installed from the web page opened to "Secure Connection Failed", as only installs on the
// computer itself gave an app its https address.
func TestAWebInstallGivesTheAppItsAddress(t *testing.T) {
	t.Setenv(asCLI, "1")
	fakeSystemctl(t)
	proxy := npmtest.NewFakeServer("homelab@example.com", "npm-pw")
	defer proxy.Close()
	proxy.Certs = []npm.Certificate{{ID: 7, Provider: "letsencrypt", DomainNames: []string{"*.example.com"}, ExpiresOn: time.Now().AddDate(0, 2, 0).UTC().Format(time.DateTime)}}
	at, _ := url.Parse(proxy.URL)
	npmApp := docker.FakeContainer{Name: "homelab_network-nginx-proxy-manager-1", Image: "npm", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"}
	calls := clitest.FakeDocker(t, []docker.FakeContainer{npmApp})
	clitest.AfterUp(t, []docker.FakeContainer{npmApp, {Name: "homelab_security-uptime-kuma-1", Image: "uptime-kuma", Running: true, Project: "homelab_security", Service: "uptime-kuma"}})
	s, store := auditServer(t, "HOMELAB_DOMAIN=example.com", "NPM_ADMIN_PORT="+at.Port(), "NPM_API_EMAIL=homelab@example.com", "NPM_API_PASSWORD=npm-pw")
	owner, _ := paired(t, store, "Owner", true, "")
	_, _, body := ask(s.Handler(), onTailnet, owner, http.MethodPost, "/api/call/Install", `[["uptime-kuma"], {}]`)
	if !strings.Contains(body, `"id":"uptime-kuma"`) {
		t.Fatalf("not installed: %s\n%s", body, clitest.ReadCalls(t, calls))
	}
	c := npm.New(proxy.URL)
	if err := c.Login(context.Background(), proxy.Email, proxy.Password); err != nil {
		t.Fatal(err)
	}
	hosts, err := c.ProxyHosts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 1 || strings.Join(hosts[0].DomainNames, ",") != "uptime.example.com" || hosts[0].CertificateID != 7 || !hosts[0].SSLForced {
		t.Errorf("its address: %+v\n%s", hosts, body)
	}
	if strings.Contains(body, "npm-pw") {
		t.Error("the page was told the proxy's password")
	}
}
