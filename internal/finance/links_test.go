package finance

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A payment's ID is its own for good: a new account, goal or person of the same name takes another, not the payment's.
// Once it did, and every transaction that paid it named a payment the plan had no more.
func TestAPaymentKeepsItsIDWhenAnAccountTakesItsName(t *testing.T) {
	p, err := Clean(Plan{Accounts: []Account{{Name: "Checking", Kind: "checking"}}, Payments: []Payment{{Name: "Apple Savings", Amount: 50, From: "checking", Schedule: Schedule{Every: "month", Start: "2026-01-16"}}}})
	if err != nil {
		t.Fatal(err)
	}
	id := p.Payments[0].ID
	if id != "apple-savings" {
		t.Fatalf("the payment's ID: %q", id)
	}
	p.Accounts = append(p.Accounts, Account{Name: "Apple Savings", Kind: "savings"})
	p.People = append(p.People, Earner{Name: "Apple Savings", Net: 1, Schedule: Schedule{Every: "month", Start: "2026-01-01"}})
	if p, err = Clean(p); err != nil {
		t.Fatal(err)
	}
	p.Goals = append(p.Goals, Goal{Name: "Apple Savings", Target: 1000, Shares: []GoalShare{{Account: p.Accounts[1].ID, Percent: 100}}})
	if p, err = Clean(p); err != nil {
		t.Fatal(err)
	}
	if p.Payments[0].ID != id {
		t.Errorf("the payment became %q", p.Payments[0].ID)
	}
	seen := map[string]bool{}
	for _, x := range []string{p.Accounts[0].ID, p.Accounts[1].ID, p.People[0].ID, p.Goals[0].ID, p.Payments[0].ID} {
		if x == "" || seen[x] {
			t.Errorf("two are %q", x)
		}
		seen[x] = true
	}
}

// A ledger that names payments the plan has no more still takes a new transaction: one renumbered is linked again by its
// name, one removed is linked to nothing, and nothing else of either changes. One never seen before is still refused.
func TestALedgerWithLinksToPaymentsGoneStillSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	month := func(id, name string, amount float64) Payment {
		return Payment{ID: id, Name: name, Amount: amount, From: "chk", Schedule: Schedule{Every: "month", Start: "2026-01-16"}}
	}
	p := Plan{Accounts: []Account{{ID: "chk", Name: "Checking", Kind: "checking"}},
		Payments: []Payment{month("apple-savings-3", "Apple Savings", 50), month("gym", "Gym", 20), month("rent-old", "Rent", 900)}}
	first, err := SaveLedger(path, Ledger{Rev: noFile, Transactions: []Transaction{
		{ID: "a", Date: "2026-11-16", Account: "chk", Amount: -50, Payee: "apple savings", Payment: "apple-savings-3", Note: "kept"},
		{ID: "b", Date: "2026-11-17", Account: "chk", Amount: -20, Payee: "Gym", Payment: "gym", Extra: true},
		{ID: "c", Date: "2026-11-18", Account: "chk", Amount: -900, Payee: "Rent", Payment: "rent-old"},
	}}, p)
	if err != nil {
		t.Fatal(err)
	}
	// The savings were renumbered, the gym deleted, and the rent is now two of a name: only the amount tells them apart.
	p.Payments = []Payment{month("apple-savings-2", "Apple Savings", 55), month("rent-a", "Rent", 100), month("rent-b", "Rent", 900)}
	if v := ProjectWith(p, first, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 2); len(v.Paid) != 2 {
		t.Errorf("read forward, paid: %+v", v.Paid)
	}
	first.Transactions = append(first.Transactions, Transaction{Date: "2026-12-16", Account: "chk", Amount: -55, Payee: "Apple Savings", Payment: "apple-savings-2"})
	got, err := SaveLedger(path, first, p)
	if err != nil {
		t.Fatalf("a new transaction can't be saved: %v", err)
	}
	links := map[string]string{}
	for _, x := range got.Transactions {
		links[x.ID] = x.Payment
	}
	if len(got.Transactions) != 4 || links["a"] != "apple-savings-2" || links["b"] != "" || links["c"] != "rent-b" || got.Transactions[0].Note != "kept" || got.Transactions[1].Extra {
		t.Errorf("saved: %+v", got.Transactions)
	}
	// From a page left open since before the renumbering: a new one still names the old ID, and its name says which it is.
	late := got
	late.Transactions = append(append([]Transaction{}, got.Transactions...), Transaction{Date: "2026-12-18", Account: "chk", Amount: -55, Payee: "Apple Savings", Payment: "apple-savings-3"})
	if late, err := CleanLedger(mendLinks(late, p, func(Transaction) bool { return false }), p); err != nil || late.Transactions[4].Payment != "apple-savings-2" {
		t.Errorf("from an old page: %v %+v", err, late.Transactions)
	}
	got.Transactions = append(got.Transactions, Transaction{Date: "2026-12-17", Account: "chk", Amount: -1, Payee: "New", Payment: "zzz"})
	if _, err := SaveLedger(path, got, p); err == nil || !strings.Contains(err.Error(), `no planned payment "zzz"`) {
		t.Errorf("one naming no payment, never seen before: %v", err)
	}
}
