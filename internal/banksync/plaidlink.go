package banksync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/plaid"
)

// LinkKey keeps a sign-in under way in .env, so that one finished after its
// screen or command closed is still picked up: at Plaid it has used one of the 10.
const LinkKey = "PLAID_LINK_SECRET"

// Joined is a bank signed in to on Plaid's page: its name, how many of its
// accounts were shared, and whether it was connected already (kept as it was).
type Joined struct {
	Name     string
	Accounts int
	Had      bool
}

// StartPlaid makes the page a new bank is signed in to on, keeping its token
// with save (.env), or refuses when the Trial plan's banks are all used.
func StartPlaid(ctx context.Context, root string, banks Banks, save func(key, value string) error) (plaid.Link, error) {
	if used := max(Load(root).BanksEver, len(banks.Plaid)); used >= plaid.MaxBanks {
		return plaid.Link{}, fmt.Errorf("Plaid's Trial plan takes %d banks ever, and all are used", plaid.MaxBanks)
	}
	l, err := plaid.Start(ctx, banks.Keys, "")
	if err != nil {
		return l, err
	}
	return l, save(LinkKey, l.Token)
}

// KeepSigned takes the access token of each bank signed in to, and keeps it
// at once: lost, its place in the Trial plan is gone. A bank connected
// already isn't connected twice. One that fails leaves the sign-in kept, to
// be picked up again.
func KeepSigned(ctx context.Context, root string, banks Banks, signed []plaid.Signed, save func(key, value string) error) ([]Joined, error) {
	var bad error
	var out []Joined
	kept := slices.Clone(banks.Plaid)
	for _, s := range signed {
		if slices.ContainsFunc(kept, func(b plaid.Bank) bool { return b.Institution == s.Institution }) {
			out = append(out, Joined{s.Name, s.Accounts, true})
			continue
		}
		access, err := plaid.Exchange(ctx, banks.Keys, s.Public)
		if err != nil {
			bad = errors.Join(bad, err)
			continue
		}
		kept = append(kept, plaid.Bank{Institution: s.Institution, Access: access})
		if err := save(plaid.BanksKey, plaid.Write(kept)); err != nil {
			return out, errors.Join(bad, err)
		}
		_ = NoteBank(root, s.Institution, s.Name, true)
		out = append(out, Joined{s.Name, s.Accounts, false})
	}
	if bad != nil {
		return out, bad
	}
	return out, save(LinkKey, "")
}

// noteAgain keeps which of Plaid's banks want to be signed in to again, as
// the last read of each said; one not named keeps what it had.
func noteAgain(root string, said map[string]bool) {
	had := Load(root).Again
	same := true
	for k, v := range said {
		same = same && had[k] == v
	}
	if same {
		return
	}
	_ = change(root, func(s *State) {
		for k, v := range said {
			if v {
				if s.Again == nil {
					s.Again = map[string]bool{}
				}
				s.Again[k] = true
			} else {
				delete(s.Again, k)
			}
		}
	})
}

// SignedAgain checks a bank signed in to again answers, and says so to the record.
func SignedAgain(ctx context.Context, root string, keys plaid.Keys, b plaid.Bank) error {
	now := time.Now()
	if _, err := FetchPlaid(ctx, keys, b.Access, now.AddDate(0, 0, -1), now); err != nil {
		return err
	}
	noteAgain(root, map[string]bool{b.Institution: false})
	return nil
}
