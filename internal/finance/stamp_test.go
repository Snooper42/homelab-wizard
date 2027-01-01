package finance

import (
	"testing"
	"time"
)

// A balance changed by the bank or the iPhone app brings no moment of its
// own; one the web page typed does, and one Undo puts back has its old one.
func TestABalanceChangedWithoutAMomentGetsOne(t *testing.T) {
	at := time.Date(2027, 1, 1, 15, 0, 0, 0, time.Local)
	const old, own = "2027-01-01T09:00:00Z", "2027-01-01T12:00:00Z"
	today, now := dateOf(at), at.UTC().Format(time.RFC3339)
	before := []Account{{ID: "a", Balance: 100, Updated: today, TypedAt: old}}
	for name, c := range map[string]struct {
		a    Account
		want string
	}{
		"typed with no moment":    {Account{ID: "a", Balance: 60, Updated: today, TypedAt: old}, now},
		"pending alone":           {Account{ID: "a", Balance: 100, Pending: 5, Updated: today, TypedAt: old}, now},
		"its own moment":          {Account{ID: "a", Balance: 60, Updated: today, TypedAt: own}, own},
		"nothing changed":         {Account{ID: "a", Balance: 100, Updated: today, TypedAt: old}, old},
		"the bank's, another day": {Account{ID: "a", Balance: 60, Updated: "2026-12-31", TypedAt: old}, ""},
		"a new account":           {Account{ID: "b", Balance: 60, Updated: today}, ""},
	} {
		got := []Account{c.a}
		stampBalances(got, before, at)
		if got[0].TypedAt != c.want {
			t.Errorf("%s: typed at %q, want %q", name, got[0].TypedAt, c.want)
		}
	}
}
