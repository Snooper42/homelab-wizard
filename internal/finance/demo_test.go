package finance

import (
	"testing"
	"time"
)

// The made-up household is whole on any day of the year: a year of it, its
// bills found paid, and nothing about to go wrong.
func TestTheDemoHouseholdStandsOnAnyDay(t *testing.T) {
	for d := date("2026-01-01"); d.Year() < 2028; d = d.AddDate(0, 0, 13) {
		got, err := Demonstrate(Plan{}, Ledger{}, d.Add(9*time.Hour))
		if err != nil {
			t.Fatalf("%s: %v", dateOf(d), err)
		}
		v := got.View
		if len(v.Periods) < 12 || len(v.Worth) < 50 || len(got.Ledger.Transactions) < 300 {
			t.Fatalf("%s: %d paychecks, %d days of net worth, %d transactions", dateOf(d), len(v.Periods), len(v.Worth), len(got.Ledger.Transactions))
		}
		if last := got.Ledger.Transactions[len(got.Ledger.Transactions)-1].Date; last > dateOf(d) {
			t.Errorf("%s: something from %s has happened", dateOf(d), last)
		}
		for _, p := range v.Periods {
			if p.Left < 0 {
				t.Errorf("%s: %.2f left after the paycheck of %s", dateOf(d), p.Left, p.Start)
			}
		}
		if v.Worth[0].Amount >= v.Worth[len(v.Worth)-1].Amount {
			t.Errorf("%s: net worth did not grow", dateOf(d))
		}
	}
}

// What is changed in it is read as a save reads it, and a mistake is said.
func TestTheDemoTakesChanges(t *testing.T) {
	now := date("2026-10-30")
	got, err := Demonstrate(Plan{}, Ledger{}, now)
	if err != nil {
		t.Fatal(err)
	}
	p, l := got.View.Plan, got.Ledger
	n := len(l.Transactions)
	l.Transactions = append(l.Transactions, Transaction{Date: "2026-10-30", Account: "chk", Amount: -12.5, Payee: "Chipotle"})
	// A bill taken out leaves what paid it.
	p.Payments = p.Payments[1:]
	next, err := Demonstrate(p, l, now)
	if err != nil || len(next.Ledger.Transactions) != n+1 || len(next.View.Plan.Payments) != len(p.Payments) {
		t.Fatalf("%d of %d transactions, %v", len(next.Ledger.Transactions), n+1, err)
	}
	l.Transactions[0].Amount = 0
	if _, err := Demonstrate(p, l, now); err == nil {
		t.Error("a transaction of nothing is taken")
	}
	p.Accounts[0].Kind = "piggy"
	if _, err := Demonstrate(p, got.Ledger, now); err == nil {
		t.Error("an account of no kind is taken")
	}
}
