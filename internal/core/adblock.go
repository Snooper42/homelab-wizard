package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/domain"
)

// Blocking is whether AdGuard Home blocks ads now, for its page's Ad blocking card.
type Blocking struct {
	On bool `json:"on"`
	// Until is when a pause ends (RFC 3339): AdGuard Home turns it back on by itself. "" while it is on, and when it
	// was turned off in AdGuard Home with no end.
	Until string `json:"until,omitempty"`
	// Problem is why it couldn't be read: "stopped" (AdGuard Home isn't running), "signin" (it refused ours), or
	// "silent" (no answer).
	Problem string `json:"problem,omitempty"`
}

// Pauses are the minutes ad blocking may be paused for. Every one ends.
var Pauses = []int{5, 30, 60}

// errAdguardSilent is AdGuard Home running but giving no answer to use.
var errAdguardSilent = errors.New("AdGuard Home didn't answer")

// adguardHome is AdGuard Home on this machine, with the sign-in the homelab keeps, while it runs.
func adguardHome(ctx context.Context, root string) (*domain.AdGuard, error) {
	c, err := Catalog(root)
	if err != nil {
		return nil, err
	}
	_, containers, err := Containers(ctx)
	if err != nil {
		return nil, err
	}
	if st, _ := detect.Analyze(c, containers).State("adguard-home"); st != detect.Running {
		return nil, ErrNoAdguard
	}
	env := Env(root)
	return domain.NewAdGuard("http://127.0.0.1:"+cmp.Or(env["ADGUARD_PORT"], "3003"), cmp.Or(env["ADGUARD_USER"], "admin"), env["ADGUARD_PASSWORD"]), nil
}

// readBlocking asks AdGuard Home; its error is domain.ErrAdGuardSignIn, or errAdguardSilent for any other.
func readBlocking(ctx context.Context, ag *domain.AdGuard) (Blocking, error) {
	p, err := ag.Protection(ctx)
	switch {
	case errors.Is(err, domain.ErrAdGuardSignIn):
		return Blocking{}, err
	case err != nil:
		return Blocking{}, errAdguardSilent
	}
	b := Blocking{On: p.Enabled}
	if !p.Enabled && p.Left > 0 {
		b.Until = time.Now().Add(p.Left).UTC().Format(time.RFC3339)
	}
	return b, nil
}

// AdBlocking is AdGuard Home's page's Ad blocking card: on, paused until when, off, or why it can't be read.
func AdBlocking(ctx context.Context, root string) Blocking {
	ag, err := adguardHome(ctx, root)
	if err != nil {
		return Blocking{Problem: "stopped"}
	}
	b, err := readBlocking(ctx, ag)
	switch {
	case errors.Is(err, domain.ErrAdGuardSignIn):
		b.Problem = "signin"
	case err != nil:
		b.Problem = "silent"
	}
	return b
}

// PauseAdBlocking pauses ad blocking for the whole house for one of Pauses, with AdGuard Home's own timed switch, so
// it comes back by itself with this machine's app closed; 0 turns it on now. Names are still looked up, the apps'
// own included. What was turned off in AdGuard Home by hand can only be turned on: a pause would end that by itself.
func PauseAdBlocking(ctx context.Context, root string, minutes int) (Blocking, error) {
	if minutes != 0 && !slices.Contains(Pauses, minutes) {
		return Blocking{}, fmt.Errorf("ad blocking is paused for 5, 30 or 60 minutes, not %d", minutes)
	}
	ag, err := adguardHome(ctx, root)
	if err != nil {
		return Blocking{}, err
	}
	now, err := readBlocking(ctx, ag)
	switch {
	case errors.Is(err, domain.ErrAdGuardSignIn):
		return Blocking{}, errors.New("AdGuard Home refused the homelab's sign-in, so nothing was changed")
	case err != nil:
		return Blocking{}, fmt.Errorf("%w, so nothing was changed", err)
	case minutes != 0 && !now.On && now.Until == "":
		return Blocking{}, errors.New("ad blocking is already off, with no end: turn it on first")
	}
	if err := ag.SetProtection(ctx, minutes == 0, time.Duration(minutes)*time.Minute); err != nil {
		return Blocking{}, errors.New("AdGuard Home didn't take the change")
	}
	return readBlocking(ctx, ag)
}

// AdBlockingWords is what the record of what was done says of a change (internal/history).
func AdBlockingWords(minutes int) string {
	switch minutes {
	case 0:
		return "Turned ad blocking on"
	case 60:
		return "Paused ad blocking for 1 hour"
	}
	return fmt.Sprintf("Paused ad blocking for %d minutes", minutes)
}
