package domaincmd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/domainend"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestRegistrationCheck(t *testing.T) {
	now := time.Date(2027, 2, 20, 12, 0, 0, 0, time.UTC)
	old := domainend.Ask
	t.Cleanup(func() { domainend.Ask = old })
	for _, c := range []struct {
		name, domain string
		end          time.Time
		err          error
		checks       int
		want         string // "" passes
	}{
		{"a year left", "home.example.com", now.AddDate(1, 0, 0), nil, 1, ""},
		{"31 days left", "example.com", now.Add(31 * 24 * time.Hour), nil, 1, ""},
		{"near", "home.example.co.uk", time.Date(2027, 3, 3, 4, 0, 0, 0, time.UTC), nil, 1, "example.co.uk runs out on Mar 3: renew it where you bought it"},
		{"past", "example.com", time.Date(2027, 2, 18, 4, 0, 0, 0, time.UTC), nil, 1, "example.com ran out on Feb 18: renew it now where you bought it"},
		{"no answer", "example.com", time.Time{}, errors.New("no answer"), 0, ""},
		{"no domain", "", now, nil, 0, ""},
		{"a free name", "sam.duckdns.org", now, nil, 0, ""},
	} {
		root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN="+c.domain)
		h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
		if err != nil {
			t.Fatal(err)
		}
		domainend.Ask = func(context.Context, string) (time.Time, error) { return c.end, c.err }
		env := map[string]string{"HOMELAB_DOMAIN": c.domain}
		rs := h.RegistrationCheck(context.Background(), env, now)
		if len(rs) != c.checks {
			t.Errorf("%s: %+v", c.name, rs)
			continue
		}
		if c.checks == 1 && (rs[0].Name != RegistrationCheckName || rs[0].OK() != (c.want == "") || (c.want != "" && !strings.HasPrefix(rs[0].Err.Error(), c.want))) {
			t.Errorf("%s: %+v", c.name, rs)
		}
		// After a restart, with the registry out of reach, what was heard still counts.
		domainend.Ask = func(context.Context, string) (time.Time, error) { return time.Time{}, errors.New("offline") }
		if again := h.RegistrationCheck(context.Background(), env, now.Add(25*time.Hour)); len(again) != c.checks {
			t.Errorf("%s, a day on with no answer: %+v", c.name, again)
		}
	}
}
