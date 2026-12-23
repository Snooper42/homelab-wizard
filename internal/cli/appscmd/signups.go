package appscmd

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
)

// Signups opens Vaultwarden sign-ups for a while, then closes them: on
// time, on Ctrl-C, or as soon as homelab signups close runs elsewhere. If
// this ends before it can, the jobs close them (jobscmd.CloseSignupsWhenDue).
func (h *Cmd) Signups(ctx context.Context, args []string) (err error) {
	fs := cli.NewFlags("signups")
	apply := cli.ApplyFlag(fs)
	dur := fs.Duration("for", 10*time.Minute, "")
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	action := "status"
	if len(rest) > 0 {
		action = rest[0]
	}
	u := h.UI
	switch action {
	case "status":
		if cli.SignupsOpen(h.Root, h.EnvMap()) {
			u.Printf("Vaultwarden sign-ups are open (homelab signups close).\n")
		} else {
			u.Printf("Vaultwarden sign-ups are closed.\n")
		}
		return nil
	case "close":
		if err := h.CloseSignups(ctx); err != nil {
			return stillOpen(err)
		}
		u.OK("sign-ups closed")
		return nil
	case "open":
		if err := h.GoAhead(*apply, fmt.Sprintf("Open Vaultwarden sign-ups for %s?", *dur)); err != nil {
			return err
		}
		// The close is armed first: if opening fails halfway or is
		// interrupted, sign-ups must not stay open.
		closedElsewhere := false
		defer func() {
			if !closedElsewhere {
				// The command's context may be cancelled (Ctrl-C), so close with a fresh one.
				cctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				if cerr := h.CloseSignups(cctx); cerr != nil {
					err = stillOpen(cerr)
					return
				}
			}
			u.OK("sign-ups closed")
		}()
		deadline := time.Now().Add(*dur)
		if err := h.OpenSignups(ctx, deadline); err != nil {
			return err
		}
		env := h.EnvMap()
		local := "http://localhost:" + cmp.Or(env["VAULTWARDEN_PORT"], "8087")
		if addr := h.Jobs().HouseholdAddress("vaultwarden", env); addr != "" {
			u.OK("sign-ups open until %s: create the accounts at %s (on %s, %s works too)", deadline.Format("15:04"), addr, h.Host.Machine, local)
		} else {
			u.OK("sign-ups open until %s: create the accounts at %s", deadline.Format("15:04"), local)
		}
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		lastMinute := int(dur.Minutes())
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
			}
			if !cli.SignupsOpen(h.Root, h.EnvMap()) {
				closedElsewhere = true
				return nil
			}
			left := time.Until(deadline)
			if left <= 0 {
				return nil
			}
			if m := int(left.Minutes()) + 1; m < lastMinute {
				lastMinute = m
				u.Info("%d minute(s) left", m)
			}
		}
	}
	return fmt.Errorf("unknown signups command %q (status, open, close)", action)
}

// stillOpen is a close that failed: Vaultwarden may still run with sign-ups
// open, whatever .env says by now.
func stillOpen(err error) error {
	return fmt.Errorf("Vaultwarden may still take new accounts, and is tried again by itself (or run homelab signups close): %w", err)
}
