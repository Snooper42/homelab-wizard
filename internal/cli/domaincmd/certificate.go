package domaincmd

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/health"
)

// CertificateCheckName is the watchdog's check of the domain's certificate.
const CertificateCheckName = "website certificate"

// certificateWarn is how long before the end the check fails: Nginx Proxy Manager renews 30 days before, so by now it has
// tried and failed for more than a week.
const certificateWarn = 21 * 24 * time.Hour

// CertificateRoots are who the proxy's certificate is checked against: nil is this machine's own list, and tests stand in
// for it.
var CertificateRoots *x509.CertPool

// CertificateCheck is the watchdog's look at the certificate the proxy serves the domain with, failing in its last weeks.
// The apps' addresses answer until its last day, so nothing else sees a renewal that keeps failing: it stands in the
// proxy's own log alone (the owner's Mac, Dec 24, 2026). It reads the end from a connection, as a browser would, so it
// needs no password. With the proxy stopped, no certificate yet, or one from the household's own authority there is no
// check this run, rather than a pass.
func (h *Cmd) CertificateCheck(ctx context.Context, report *detect.Report, env map[string]string, now time.Time) []health.Result {
	dom := env["HOMELAB_DOMAIN"]
	if dom == "" {
		return nil
	}
	if _, ok := cli.RunningContainer(report, cli.NpmID); !ok {
		return nil
	}
	host := "npm." + dom
	end, ok := certificateEnd(ctx, net.JoinHostPort(proxyAddress(env), cmp.Or(env["NPM_HTTPS_PORT"], "443")), host)
	if !ok {
		return nil
	}
	r := health.Result{Name: CertificateCheckName, URL: "https://" + host, Status: 200}
	if left := end.Sub(now); left < certificateWarn {
		r.Err = fmt.Errorf("the certificate for *.%s %s and isn't being renewed. After that every address shows a warning. In Settings, test the Cloudflare API token, or save a new one, then set up the domain again", dom, daysLeft(max(0, int(left/(24*time.Hour)))))
	}
	return []health.Result{r}
}

// proxyAddress is where this machine reaches the proxy: the one address it is published on, or its own.
func proxyAddress(env map[string]string) string {
	if ip := env["LAN_BIND_IP"]; ip != "" && ip != "0.0.0.0" {
		return ip
	}
	return "127.0.0.1"
}

// certificateEnd is when the certificate served for host runs out; ok is false when there is none to go by.
func certificateEnd(ctx context.Context, addr, host string) (end time.Time, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	d := tls.Dialer{Config: &tls.Config{ServerName: host, RootCAs: CertificateRoots, MinVersion: tls.VersionTLS12}}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		// Run out already: refused, as a browser would, with the certificate at hand.
		var bad x509.CertificateInvalidError
		if errors.As(err, &bad) && bad.Reason == x509.Expired && bad.Cert != nil {
			return bad.Cert.NotAfter, true
		}
		return time.Time{}, false
	}
	defer conn.Close()
	tc, isTLS := conn.(*tls.Conn)
	if !isTLS || len(tc.ConnectionState().PeerCertificates) == 0 {
		return time.Time{}, false
	}
	return tc.ConnectionState().PeerCertificates[0].NotAfter, true
}
