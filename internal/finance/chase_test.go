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

// A yearly contract that needs notice: its last day to cancel is counted back from the day it renews, told of a week and
// a day before, and no longer asked about once it is kept, until the renewal after.
func TestLastDayToCancel(t *testing.T) {
	gym := Payment{ID: "gym", Name: "Gym", Amount: 480, Notice: 30, Schedule: Schedule{Every: Yearly, Start: "2026-01-15"}}
	at := func(x Payment, d string) (string, []string) {
		p := Plan{Updated: d, Accounts: []Account{{ID: "chk", Name: "Checking", Kind: Checking, Balance: 1000}}, Payments: []Payment{x}}
		v := ProjectWith(p, Ledger{}, date(d), 3)
		by := ""
		for _, c := range v.CancelBy {
			by += c.By + " " + c.Renews
		}
		var said []string
		for _, r := range Reminders(v, date(d), func(n float64) string { return fmt.Sprintf("$%.0f", n) }) {
			if r.Kind == RemindChase || r.Kind == RemindRenewal {
				said = append(said, r.Title+" / "+r.Body)
			}
		}
		return by, said
	}
	for _, c := range []struct{ day, by, said string }{
		{"2026-12-01", "2026-12-16 2027-01-15", ""},
		{"2026-12-09", "2026-12-16 2027-01-15", "Last day to cancel Gym is in a week / Cancel by Wed, Dec 16, or it renews on Fri, Jan 15 for $480."},
		{"2026-12-15", "2026-12-16 2027-01-15", "Last day to cancel Gym is tomorrow / Cancel by Wed, Dec 16, or it renews on Fri, Jan 15 for $480."},
		{"2026-12-16", "2026-12-16 2027-01-15", ""},
		{"2026-12-17", "", ""},
		{"2027-01-08", "", ""}, // never "cancel before then": it is too late
		{"2027-01-16", "2027-12-16 2028-01-15", ""},
	} {
		if by, said := at(gym, c.day); by != c.by || strings.Join(said, "|") != c.said {
			t.Errorf("%s: %q %q", c.day, by, said)
		}
	}
	kept := gym
	kept.Kept = "2027-01-15"
	if by, said := at(kept, "2026-12-09"); by != "" || len(said) != 0 {
		t.Errorf("kept, asked again: %q %q", by, said)
	}
	if by, _ := at(kept, "2027-01-16"); by != "2027-12-16 2028-01-15" {
		t.Errorf("the year after: %q", by)
	}
	ends := gym
	ends.Schedule.Until = "2026-12-31"
	if by, _ := at(ends, "2026-12-09"); by != "" {
		t.Errorf("it ends before it renews: %q", by)
	}
}

func TestCleanNotice(t *testing.T) {
	clean := func(x Payment) (Payment, error) {
		x.Name, x.Amount = "Gym", 40
		p, err := Clean(Plan{Payments: []Payment{x}})
		if err != nil {
			return Payment{}, err
		}
		return p.Payments[0], nil
	}
	year := Schedule{Every: Yearly, Start: "2026-01-15"}
	if x, err := clean(Payment{Notice: 30, Kept: "2027-01-15", Schedule: year}); err != nil || x.Notice != 30 || x.Kept != "2027-01-15" {
		t.Errorf("%+v %v", x, err)
	}
	if x, err := clean(Payment{Notice: 30, Kept: "soon", Schedule: year}); err != nil || x.Kept != "" {
		t.Errorf("%+v %v", x, err)
	}
	if x, err := clean(Payment{Notice: 30, Kept: "2027-01-15", Schedule: Schedule{Every: Monthly, Start: "2026-01-15"}}); err != nil || x.Notice != 0 || x.Kept != "" {
		t.Errorf("a monthly one: %+v %v", x, err)
	}
	for _, n := range []int{-1, 181} {
		if _, err := clean(Payment{Notice: n, Schedule: year}); err == nil {
			t.Errorf("%d days' notice was kept", n)
		}
	}
}
