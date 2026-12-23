package finance

import (
	"fmt"
	"strings"
	"testing"
)

func chasePlan() (Plan, Ledger) {
	p := Plan{Updated: "2026-10-30", Accounts: []Account{{ID: "chk", Name: "Checking", Kind: Checking, Balance: 1000}, {ID: "sav", Name: "Savings", Kind: Savings}},
		Payments: []Payment{{ID: "hulu", Name: "Hulu", Amount: 17.99, Kind: "subscriptions", Trial: true, Schedule: Schedule{Every: Monthly, Start: "2026-11-01"}}}}
	l := Ledger{Transactions: []Transaction{
		{ID: "a", Date: "2026-10-10", Account: "chk", Amount: -80, Payee: "Target", Back: 42.10, BackBy: "2026-10-30"},
		{ID: "b", Date: "2026-10-12", Account: "chk", Amount: -30, Payee: "Costco", Back: 30},
		{ID: "c", Date: "2026-10-14", Account: "chk", Amount: -42.10, Payee: "Target", Back: 42.10, BackBy: "2026-10-23"},
	}}
	return p, l
}

// Money waited for is gone from the list once it is in, from the same place, for as much, on that day or after; one
// arrival ends one wait.
func TestWaitingFor(t *testing.T) {
	p, l := chasePlan()
	ids := func(l Ledger) string {
		var out []string
		for _, o := range ProjectWith(p, l, date("2026-10-30"), 3).Back {
			out = append(out, o.Transaction)
		}
		return strings.Join(out, "")
	}
	if got := ids(l); got != "cab" {
		t.Fatalf("waiting: %s, want the first due first and no day last", got)
	}
	with := func(in ...Transaction) Ledger {
		return Ledger{Transactions: append(append([]Transaction{}, l.Transactions...), in...)}
	}
	for _, c := range []struct {
		name string
		in   Transaction
		left string
	}{
		{"one refund ends one wait", Transaction{ID: "r", Date: "2026-10-20", Account: "chk", Amount: 42.10, Payee: "TARGET 00012"}, "cb"},
		{"another place", Transaction{ID: "r", Date: "2026-10-20", Account: "chk", Amount: 42.10, Payee: "Targeted Ads"}, "cab"},
		{"another amount", Transaction{ID: "r", Date: "2026-10-20", Account: "chk", Amount: 12, Payee: "Target"}, "cab"},
		{"before it was bought", Transaction{ID: "r", Date: "2026-10-09", Account: "chk", Amount: 42.10, Payee: "Target"}, "cab"},
		{"a transfer", Transaction{ID: "r", Date: "2026-10-20", Account: "chk", To: "sav", Amount: -30, Payee: "Costco"}, "cab"},
		{"no name", Transaction{ID: "r", Date: "2026-10-20", Account: "chk", Amount: 30}, "cab"},
	} {
		if got := ids(with(c.in)); got != c.left {
			t.Errorf("%s: %s, want %s", c.name, got, c.left)
		}
	}
	if got := ids(with(Transaction{ID: "r", Date: "2026-10-20", Account: "chk", Amount: 42.10, Payee: "Target"}, Transaction{ID: "s", Date: "2026-10-21", Account: "chk", Amount: 42.10, Payee: "Target"})); got != "b" {
		t.Errorf("both in: %s", got)
	}
}

func TestCleanKeepsWhatIsWaitedFor(t *testing.T) {
	p, l := chasePlan()
	if c, err := CleanLedger(l, p); err != nil || c.Transactions[0].Back != 42.10 || c.Transactions[0].BackBy != "2026-10-30" {
		t.Fatalf("%+v %v", c.Transactions, err)
	}
	for name, tx := range map[string]Transaction{
		"more than it cost": {Date: "2026-10-10", Account: "chk", Amount: -10, Payee: "Target", Back: 10.01},
		"no such day":       {Date: "2026-10-10", Account: "chk", Amount: -10, Payee: "Target", Back: 10, BackBy: "soon"},
	} {
		if _, err := CleanLedger(Ledger{Transactions: []Transaction{tx}}, p); err == nil {
			t.Errorf("%s was kept", name)
		}
	}
	// Money in, or moved, waits for nothing.
	c, err := CleanLedger(Ledger{Transactions: []Transaction{{Date: "2026-10-10", Account: "chk", Amount: 10, Payee: "Target", Back: 5, BackBy: "2026-10-30"}}}, p)
	if err != nil || c.Transactions[0].Back != 0 || c.Transactions[0].BackBy != "" {
		t.Errorf("%+v %v", c.Transactions, err)
	}
	p.Payments = append(p.Payments, Payment{Name: "Share", Amount: 5, Payer: "Jamie", Trial: true, Schedule: Schedule{Every: Monthly, Start: "2026-11-01"}})
	if q, err := Clean(p); err != nil || !q.Payments[0].Trial || q.Payments[1].Trial {
		t.Errorf("%+v %v", q.Payments, err)
	}
}

// A trial is told of once, two days before; a refund on its day and each week after, until it is in or turned off.
func TestChaseReminders(t *testing.T) {
	p, l := chasePlan()
	at := func(d string) (out []string) {
		for _, r := range Reminders(ProjectWith(p, l, date(d), 3), date(d), func(n float64) string { return fmt.Sprintf("$%.2f", n) }) {
			if r.Kind == RemindChase {
				out = append(out, r.Title+" / "+r.Body)
			}
		}
		return out
	}
	got := at("2026-10-30")
	want := []string{"Hulu's free trial ends in 2 days / Then it is $17.99. Cancel before Sun, Nov 1 if you don't want it.",
		"$42.10 back from Target? / It was due by Fri, Oct 23. Finances stops asking once it's in.",
		"$42.10 back from Target? / It was due by Fri, Oct 30. Finances stops asking once it's in."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
	if got := at("2026-10-31"); len(got) != 0 {
		t.Errorf("again the day after: %q", got)
	}
	p.Quiet = []string{RemindChase}
	if got := at("2026-10-30"); len(got) != 0 {
		t.Errorf("turned off: %q", got)
	}
}
