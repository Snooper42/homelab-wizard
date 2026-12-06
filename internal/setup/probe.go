package setup

import (
	"context"
	"crypto/tls"
	"net"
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

// Certificate connects to the proxy as hostname and verifies its certificate.
func (NetProbe) Certificate(ctx context.Context, ip, hostname string) error {
	d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{ServerName: hostname}}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, "443"))
	if err != nil {
		return err
	}
	return c.Close()
}
