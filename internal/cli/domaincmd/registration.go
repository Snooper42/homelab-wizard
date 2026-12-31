package domaincmd

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/domainend"
	"github.com/Snooper42/homelab-wizard/internal/health"
)

// RegistrationCheckName is the watchdog's check of how long the household's domain is still its own.
const RegistrationCheckName = "domain registration"

// RegistrationCheck fails from 30 days before the domain runs out: after that every address stops, and anyone may buy
// the name. The registry is asked once a week (domainend.Keep). With no domain, or no date to go by, there is no check
// this run, rather than a pass or an alert.
func (h *Cmd) RegistrationCheck(ctx context.Context, env map[string]string, now time.Time) []health.Result {
	name, ok := domainend.Bought(env["HOMELAB_DOMAIN"])
	if !ok {
		return nil
	}
	end := domainend.Keep(ctx, h.Root, name, now)
	if end.IsZero() {
		return nil
	}
	r := health.Result{Name: RegistrationCheckName, Status: 200}
	on := end.In(now.Location()).Format("Jan 2")
	switch {
	case !now.Before(end):
		r.Err = errors.New(name + " ran out on " + on + ": renew it now where you bought it, before someone else can take it")
	case end.Sub(now) < domainend.Near:
		r.Err = fmt.Errorf("%s runs out on %s: renew it where you bought it, unless it renews by itself there", name, on)
	}
	return []health.Result{r}
}
