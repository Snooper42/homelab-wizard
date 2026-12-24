package domain

import (
	"context"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/npm/npmtest"
)

func TestOverdue(t *testing.T) {
	now := time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, provider, expires string
		days                    int
		overdue                 bool
	}{
		{"weeks left", "letsencrypt", "2027-02-20 02:00:00", 58, false},
		{"NPM is only starting to renew", "letsencrypt", "2027-01-22 10:00:00", 29, false},
		{"a day of failed renewals", "letsencrypt", "2027-01-21 10:00:00", 28, true},
		{"as an ISO time", "letsencrypt", "2027-01-05T02:00:00.000Z", 12, true},
		{"run out", "letsencrypt", "2026-12-20 02:00:00", 0, true},
		{"the household's own", "other", "2026-12-26 02:00:00", 0, false},
		{"no time to go by", "letsencrypt", "", 0, false},
	} {
		if days, overdue := Overdue(npm.Certificate{Provider: c.provider, ExpiresOn: c.expires}, now); days != c.days || overdue != c.overdue {
			t.Errorf("%s: %d days, overdue %v", c.name, days, overdue)
		}
	}
}

// Of two certificates for the domain, the one that lasts longest is used, whichever NPM lists first.
func TestFindWildcardPrefersTheLongest(t *testing.T) {
	srv := npmtest.NewFakeServer("a@b.c", "pw")
	defer srv.Close()
	srv.Certs = []npm.Certificate{
		{ID: 1, DomainNames: []string{"*.example.com"}, ExpiresOn: "2027-01-05 00:00:00"},
		{ID: 2, DomainNames: []string{"*.example.com"}, ExpiresOn: "2027-03-20 00:00:00"},
		{ID: 3, DomainNames: []string{"*.example.net"}, ExpiresOn: "2028-01-01 00:00:00"},
	}
	c := npm.New(srv.URL)
	if err := c.Login(context.Background(), "a@b.c", "pw"); err != nil {
		t.Fatal(err)
	}
	if cert, found, err := FindWildcard(context.Background(), c, "example.com"); err != nil || !found || cert.ID != 2 {
		t.Errorf("%+v %v %v", cert, found, err)
	}
}
