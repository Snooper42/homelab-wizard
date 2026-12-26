//go:build realdocker

package realdocker

import (
	"bytes"
	"cmp"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/domain"
)

// TestEveryAppsSecureAddress is every app of the Store with a page, behind the real Nginx Proxy Manager: each opens under
// the wildcard certificate, one whose host is gone or lost its certificate is noticed and mended by `homelab domain repair`,
// and one switched off by hand stays off. The owner, Dec 26: a new app's address opened to "Secure Connection Failed".
//
// The apps are stand-ins that only sleep: what is asked is the proxy's answer up to the certificate, before any app's.
// REALDOCKER_DOMAIN=1 runs it (the nightly workflow's domain job).
func TestEveryAppsSecureAddress(t *testing.T) {
	if os.Getenv("REALDOCKER_DOMAIN") == "" {
		t.Skip("REALDOCKER_DOMAIN is not set")
	}
	l := newLab(t)
	var stands []string
	t.Cleanup(func() {
		if t.Failed() {
			l.keepReport()
		}
		if len(stands) > 0 {
			_ = exec.Command("docker", append([]string{"rm", "-f"}, stands...)...).Run()
		}
		_, _ = l.try("uninstall", "--data", "--apply")
	})
	l.run("install", "nginx-proxy-manager", "--apply")
	l.up([]realApp{{id: "nginx-proxy-manager", page: "/api/"}})
	admin := l.url("nginx-proxy-manager")
	var tok string
	waitFor(t, "the proxy's API account", 3*time.Minute, func() (err error) {
		tok, err = l.npmToken()
		return err
	})
	uploadWildcard(t, admin, tok)
	l.setEnv("HOMELAB_DOMAIN", domainUnderTest)

	c, err := catalog.Load(l.root)
	if err != nil {
		t.Fatal(err)
	}
	// Jellyfin is in the Store twice (the Mac's own app, and a container), for one address: a homelab has one of them.
	apps := slices.DeleteFunc(slices.Clone(c.Apps), func(a *catalog.App) bool { return a.ID == "jellyfin-container" })
	routes := domain.Routes(apps, domainUnderTest, func(k string) (string, bool) { v := l.env(k); return v, v != "" })
	image := docker(t, "inspect", "--format", "{{.Image}}", l.container("nginx-proxy-manager"))
	for _, r := range routes {
		if r.App.ID == "nginx-proxy-manager" {
			continue
		}
		name := "homelab-stand-in-" + r.App.ID
		docker(t, "run", "-d", "--name", name, "--network", "none", "--label", "com.docker.compose.project="+r.App.Project(), "--label", "com.docker.compose.service="+r.App.ID,
			"--entrypoint", "sleep", strings.TrimSpace(image), "infinity")
		stands = append(stands, name)
	}
	https := net.JoinHostPort("127.0.0.1", cmp.Or(l.env("NPM_HTTPS_PORT"), "443"))
	refused := func(skip ...string) (out []string) {
		for _, r := range routes {
			if slices.Contains(skip, r.Host) {
				continue
			}
			conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", https, &tls.Config{ServerName: r.Host, InsecureSkipVerify: true}) // #nosec G402 -- the certificate is read below
			if err != nil {
				out = append(out, r.Host+": "+err.Error())
				continue
			}
			if err := conn.ConnectionState().PeerCertificates[0].VerifyHostname(r.Host); err != nil {
				out = append(out, err.Error())
			}
			conn.Close()
		}
		return out
	}
	served := func(when string, skip ...string) {
		t.Helper()
		waitFor(t, when, time.Minute, func() error {
			if bad := refused(skip...); len(bad) > 0 {
				return fmt.Errorf("%d of %d apps: %s", len(bad), len(routes), strings.Join(bad, "; "))
			}
			return nil
		})
	}
	if bad := refused(); len(bad) != len(routes) {
		t.Errorf("before any host is made, %d of %d are refused", len(bad), len(routes))
	}
	l.run("domain", "setup", "--auto")
	served("every app's address")

	hosts := func() (out []map[string]any) {
		if err := request(http.MethodGet, admin+"/api/nginx/proxy-hosts", nil, &out, "Authorization", "Bearer "+tok); err != nil {
			t.Fatal(err)
		}
		return out
	}
	id := func(app string) string {
		i := slices.IndexFunc(routes, func(r domain.Route) bool { return r.App.ID == app })
		for _, h := range hosts() {
			if strings.Contains(fmt.Sprint(h["domain_names"]), routes[i].Host) {
				return fmt.Sprintf("%s/api/nginx/proxy-hosts/%v", admin, h["id"])
			}
		}
		t.Fatalf("no host for %s", app)
		return ""
	}
	auth := []string{"Authorization", "Bearer " + tok}
	// One gone, one without its certificate, one switched off by hand.
	if err := request(http.MethodDelete, id("uptime-kuma"), nil, nil, auth...); err != nil {
		t.Fatal(err)
	}
	if err := request(http.MethodPut, id("vaultwarden"), map[string]any{"certificate_id": 0, "ssl_forced": false}, nil, auth...); err != nil {
		t.Fatal(err)
	}
	if err := request(http.MethodPost, id("ntfy")+"/disable", nil, nil, auth...); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the three refused", time.Minute, func() error {
		if bad := refused(); len(bad) != 3 {
			return fmt.Errorf("%v", bad)
		}
		return nil
	})
	l.run("domain", "repair", "--apply")
	off := ""
	for _, r := range routes {
		if r.App.ID == "ntfy" {
			off = r.Host
		}
	}
	served("the two mended", off)
	if bad := refused(); len(bad) != 1 || !strings.HasPrefix(bad[0], off) {
		t.Errorf("the host switched off by hand was switched on: %v", bad)
	}
	t.Logf("%d apps open at their secure address; a host gone and one without its certificate were mended", len(routes))
}

// uploadWildcard gives the proxy a wildcard certificate of the test's own: Let's Encrypt's needs a domain someone owns.
func uploadWildcard(t *testing.T, admin, tok string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "*." + domainUnderTest}, DNSNames: []string{"*." + domainUnderTest, domainUnderTest}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(0, 2, 0)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	var made struct {
		ID int `json:"id"`
	}
	if err := request(http.MethodPost, admin+"/api/nginx/certificates", map[string]string{"provider": "other", "nice_name": "the test's"}, &made, "Authorization", "Bearer "+tok); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for name, block := range map[string]*pem.Block{"certificate": {Type: "CERTIFICATE", Bytes: der}, "certificate_key": {Type: "PRIVATE KEY", Bytes: keyDER}} {
		w, err := form.CreateFormFile(name, name+".pem")
		if err == nil {
			err = pem.Encode(w, block)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	form.Close()
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/nginx/certificates/%d/upload", admin, made.ID), &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := web.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		t.Fatalf("the certificate's upload: %s", resp.Status)
	}
}
