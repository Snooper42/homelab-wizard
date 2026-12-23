package banksync

import (
	"context"
	"errors"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

// Quick is Sync now's answer, for a page or a phone too: whether a bank is
// read here, when it last was, and what came in. Never a link, a key, or a
// bank's own words.
type Quick struct {
	On      bool   `json:"on"`
	Last    string `json:"last,omitempty"` // RFC 3339
	Added   int    `json:"added"`
	Pending int    `json:"pending"`
	// Again: a bank wants the household, at the computer.
	Again bool `json:"again"`
	// Unmatched: a bank is connected, and none of its accounts is one of
	// the plan's yet, so nothing is read.
	Unmatched bool `json:"unmatched,omitempty"`
}

// SyncNow is the daily read, now (read), or only how it stands. A bank that
// didn't answer while another did is in Again, or read again by the daily one.
func SyncNow(ctx context.Context, root string, banks Banks, now time.Time, read bool) (Quick, error) {
	p, err := finance.Load(finance.Path(root))
	if err != nil {
		return Quick{}, err
	}
	open := banks.On() && !finance.HasSealed(root)
	q := Quick{On: open && matched(p), Unmatched: open && !matched(p)}
	if !q.On {
		if read {
			return q, ErrNotSet
		}
		return q, nil
	}
	if read {
		var out Outcome
		out, err = Sync(ctx, root, banks, now, true)
		q.Added, q.Pending = out.Added, out.Pending
	}
	s := Load(root)
	q.Again = banks.SimpleFIN != "" && s.Refused
	for _, b := range banks.Plaid {
		q.Again = q.Again || s.Again[b.Institution]
	}
	if !s.Last.IsZero() {
		q.Last = s.Last.Format(time.RFC3339)
		if err != nil && s.Last.Equal(now) {
			err = nil // some answered: what they had is in
		}
	}
	return q, err
}

// ReadForScreen is every account the banks have, to be matched on a screen.
// What some answered is shown, and why another didn't among its problems.
func ReadForScreen(ctx context.Context, root string, banks Banks, now time.Time) (simplefin.Read, error) {
	if !banks.On() {
		return simplefin.Read{}, errors.New("no bank connected: connect one, with a SimpleFIN setup code or through Plaid")
	}
	read, simple, others := ReadAll(ctx, root, banks, now)
	bad := errors.Join(simple, others)
	if len(read.Accounts) == 0 && bad != nil {
		return simplefin.Read{}, bad
	}
	if bad != nil {
		read.Problems = append(read.Problems, bad.Error())
	}
	return read, nil
}
