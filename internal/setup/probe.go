package setup

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/domain"
)

// NetProbe checks the real network.
type NetProbe struct{}

// LANAddress is this machine's address on the home network.
func (NetProbe) LANAddress() (string, error) { return domain.LANAddress() }

// DNS asks server for a well-known name.
func (NetProbe) DNS(ctx context.Context, server string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(server, "53"))
	}}
	_, err := r.LookupHost(ctx, "apple.com")
	return err
}

// AdGuard logs in with the .env credentials.
func (NetProbe) AdGuard(ctx context.Context, env map[string]string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return domain.NewAdGuard("http://127.0.0.1:"+or(env["ADGUARD_PORT"], "3003"), or(env["ADGUARD_USER"], "admin"), env["ADGUARD_PASSWORD"]).Check(ctx)
}

// Cloudflare reads the zone with the token.
func (NetProbe) Cloudflare(ctx context.Context, token, zone string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := domain.NewCloudflare(token).ZoneID(ctx, zone)
	return err
}

// RunsOut is a certificate that still works but should have been renewed by now: NPM's own renewal keeps failing.
type RunsOut struct{ Days int }

func (r RunsOut) Error() string {
	switch r.Days {
	case 0:
		return "runs out today and isn't being renewed"
	case 1:
		return "runs out tomorrow and isn't being renewed"
	}
	return fmt.Sprintf("runs out in %d days and isn't being renewed", r.Days)
}

// Certificate connects to the proxy as hostname and verifies its certificate, and that it isn't one Let's Encrypt made
// whose renewal is overdue (RunsOut). One of the household's own is its own to renew.
func (NetProbe) Certificate(ctx context.Context, ip, hostname string) error {
	d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{ServerName: hostname}}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, "443"))
	if err != nil {
		return err
	}
	defer c.Close()
	if tc, ok := c.(*tls.Conn); ok && len(tc.ConnectionState().PeerCertificates) > 0 {
		return overdue(tc.ConnectionState().PeerCertificates[0], time.Now())
	}
	return nil
}

func overdue(cert *x509.Certificate, now time.Time) error {
	left := cert.NotAfter.Sub(now)
	if left >= domain.RenewOverdue || !slices.Contains(cert.Issuer.Organization, "Let's Encrypt") {
		return nil
	}
	return RunsOut{max(0, int(left/(24*time.Hour)))}
}
