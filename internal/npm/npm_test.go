package npm_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/npm/npmtest"
)

func TestLoginAndTwoFactor(t *testing.T) {
	srv := npmtest.NewFakeServer("homelab@example.com", "s3cret")
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := npm.New(srv.URL)
	if err := c.WaitHealthy(ctx, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := c.Login(ctx, "homelab@example.com", "wrong"); !errors.Is(err, npm.ErrUnauthorized) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := c.ProxyHosts(ctx); !errors.Is(err, npm.ErrUnauthorized) {
		t.Fatalf("unauthenticated call should fail: %v", err)
	}
	if err := c.Login(ctx, "homelab@example.com", "s3cret"); err != nil {
		t.Fatal(err)
	}
	srv.TwoFactor = true
	if err := npm.New(srv.URL).Login(ctx, "homelab@example.com", "s3cret"); !errors.Is(err, npm.ErrTwoFactor) {
		t.Fatalf("2FA accounts should be reported, got %v", err)
	}
}

func TestRequestsMatchTheSchema(t *testing.T) {
	srv := npmtest.NewFakeServer("a@b.c", "pw")
	defer srv.Close()
	ctx := context.Background()
	c := npm.New(srv.URL)
	if err := c.Login(ctx, "a@b.c", "pw"); err != nil {
		t.Fatal(err)
	}
	id, err := c.CreateProxyHost(ctx, npm.ProxyHost{DomainNames: []string{"x.example.com"}, ForwardScheme: "http", ForwardHost: "x", ForwardPort: 80, TrustForwardedProto: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateProxyHost(ctx, id, npm.ProxyHost{DomainNames: []string{"x.example.com"}, ForwardScheme: "http", ForwardHost: "y", ForwardPort: 81}); err != nil {
		t.Fatal(err)
	}
	if srv.Hosts[id].ForwardHost != "y" {
		t.Fatalf("update not applied: %+v", srv.Hosts[id])
	}
	cert, err := c.CloudflareCertificate(ctx, []string{"*.example.com", "example.com"}, "token")
	if err != nil || cert.ID == 0 || !strings.HasPrefix(cert.DomainNames[0], "*.") {
		t.Fatalf("certificate: %+v %v", cert, err)
	}
}

// Before a certificate is replaced, everything that uses it is known: a host of another kind left on a deleted one stops
// answering.
func TestWhoUsesACertificateAndTakingItAway(t *testing.T) {
	srv := npmtest.NewFakeServer("a@b.c", "pw")
	defer srv.Close()
	ctx := context.Background()
	c := npm.New(srv.URL)
	if _, err := c.CertificateUsers(ctx, 1); !errors.Is(err, npm.ErrUnauthorized) {
		t.Errorf("not signed in, it must not read as unused: %v", err)
	}
	if err := c.Login(ctx, "a@b.c", "pw"); err != nil {
		t.Fatal(err)
	}
	old, err := c.CloudflareCertificate(ctx, []string{"*.example.test"}, "token")
	if err != nil {
		t.Fatal(err)
	}
	other, err := c.CloudflareCertificate(ctx, []string{"*.example.test"}, "token")
	if err != nil || other.ID == old.ID {
		t.Fatalf("%+v, %v", other, err)
	}
	for name, cert := range map[string]int{"photos.example.test": old.ID, "films.example.test": other.ID} {
		if _, err := c.CreateProxyHost(ctx, npm.ProxyHost{DomainNames: []string{name}, ForwardScheme: "http", ForwardHost: "x", ForwardPort: 80, CertificateID: cert}); err != nil {
			t.Fatal(err)
		}
	}
	srv.Others = map[string][]map[string]any{
		"redirection-hosts": {{"certificate_id": old.ID, "domain_names": []string{"www.example.test"}}},
		"dead-hosts":        {{"certificate_id": other.ID, "domain_names": []string{"gone.example.test"}}},
		"streams":           {{"certificate_id": old.ID, "incoming_port": 5000}},
	}
	users, err := c.CertificateUsers(ctx, old.ID)
	if err != nil || strings.Join(users, ", ") != "photos.example.test, www.example.test, the stream on port 5000" {
		t.Errorf("%q, %v", users, err)
	}

	if err := c.DeleteCertificate(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	left, err := c.Certificates(ctx)
	if err != nil || len(left) != 1 || left[0].ID != other.ID {
		t.Errorf("left: %+v, %v", left, err)
	}
}

func TestWhenACertificateRunsOut(t *testing.T) {
	want := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	for _, on := range []string{"2026-03-01 12:00:00", "2026-03-01T12:00:00.000Z"} {
		if at, ok := (npm.Certificate{ExpiresOn: on}).Expires(); !ok || !at.Equal(want) {
			t.Errorf("%s: %v, %v", on, at, ok)
		}
	}
	for _, on := range []string{"", "soon"} {
		if _, ok := (npm.Certificate{ExpiresOn: on}).Expires(); ok {
			t.Errorf("%q has a date", on)
		}
	}
}

// NPM's own words for a refusal come back, and never the token that was sent.
func TestARefusedCertificateSaysSoWithoutTheToken(t *testing.T) {
	srv := npmtest.NewFakeServer("a@b.c", "pw")
	defer srv.Close()
	ctx := context.Background()
	c := npm.New(srv.URL)
	if err := c.Login(ctx, "a@b.c", "pw"); err != nil {
		t.Fatal(err)
	}
	srv.RefuseCerts = true
	_, err := c.CloudflareCertificate(ctx, []string{"*.example.test"}, "made-up-token")
	if err == nil || !strings.Contains(err.Error(), "500 Internal Error") || strings.Contains(err.Error(), "made-up-token") {
		t.Errorf("%v", err)
	}
	if err := c.DeleteProxyHost(ctx, 99); err == nil || !strings.Contains(err.Error(), "404 Not Found") {
		t.Errorf("a host that isn't there: %v", err)
	}
}
