package domaincmd

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// serveCertificate serves a certificate for *.example.com that runs out at end, trusted when trust is set, and returns
// its port.
func serveCertificate(t *testing.T, end time.Time, trust bool) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"}, DNSNames: []string{"*.example.com"},
		NotBefore: end.AddDate(0, 0, -90), NotAfter: end, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	CertificateRoots = x509.NewCertPool()
	if trust {
		CertificateRoots.AddCert(leaf)
	}
	t.Cleanup(func() { CertificateRoots = nil })
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12})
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
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

func TestCertificateCheck(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com")
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	running := detect.Analyze(h.Catalog, []docker.Container{{ID: "1", Name: "homelab_network-nginx-proxy-manager-1", State: "running", Running: true, Image: "homelab/nginx-proxy-manager-crowdsec",
		Labels: map[string]string{"com.docker.compose.project": "homelab_network", "com.docker.compose.service": "nginx-proxy-manager"}}})
	if _, ok := cli.RunningContainer(running, cli.NpmID); !ok {
		t.Fatal("the stand-in proxy isn't running")
	}
	now := time.Now()
	check := func(report *detect.Report, port, dom string) []health.Result {
		return h.CertificateCheck(context.Background(), report, map[string]string{"HOMELAB_DOMAIN": dom, "NPM_HTTPS_PORT": port, "LAN_BIND_IP": "0.0.0.0"}, now)
	}
	for _, c := range []struct {
		name string
		left time.Duration
		want string // "" passes
	}{
		{"weeks left", 60 * 24 * time.Hour, ""},
		{"its last weeks", 12*24*time.Hour + time.Hour, "runs out in 12 days and isn't being renewed"},
		{"tomorrow", 25 * time.Hour, "runs out tomorrow"},
		{"run out", -48 * time.Hour, "runs out today or already has"},
	} {
		rs := check(running, serveCertificate(t, now.Add(c.left), true), "example.com")
		if len(rs) != 1 || rs[0].Name != CertificateCheckName || rs[0].OK() != (c.want == "") || (c.want != "" && !strings.Contains(rs[0].Err.Error(), c.want)) {
			t.Errorf("%s: %+v", c.name, rs)
		}
	}
	// Nothing to go by is no verdict, rather than a pass.
	port := serveCertificate(t, now.Add(time.Hour), false)
	if rs := check(running, port, "example.com"); rs != nil {
		t.Errorf("a certificate no browser trusts: %+v", rs)
	}
	if rs := check(running, port, ""); rs != nil {
		t.Errorf("no domain: %+v", rs)
	}
	if rs := check(detect.Analyze(h.Catalog, nil), port, "example.com"); rs != nil {
		t.Errorf("the proxy stopped: %+v", rs)
	}
	if got := proxyAddress(map[string]string{"LAN_BIND_IP": "10.0.0.30"}); got != "10.0.0.30" {
		t.Errorf("a proxy on one address is reached at %s", got)
	}
}
