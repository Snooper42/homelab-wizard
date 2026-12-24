package finance

import "testing"

// A payment into a loan is spent, under the mortgage's category or the
// car's; one into savings, or a card paid off, is only moved.
func TestALoansPaymentIsSpent(t *testing.T) {
	p := Plan{
		Accounts: []Account{
			{ID: "chk", Name: "Checking", Kind: Checking}, {ID: "sav", Name: "Savings", Kind: Savings}, {ID: "visa", Name: "Visa", Kind: Card},
			{ID: "m", Name: "Mortgage", Kind: Loan}, {ID: "c", Name: "Car loan", Kind: Loan}, {ID: "s", Name: "Student loan", Kind: Loan},
			{ID: "house", Name: "House", Kind: Home, Loan: "m"},
		},
		Payments: []Payment{{ID: "carpay", Name: "Car", Kind: "car", To: "c", Amount: 400}},
		Budgets:  []Budget{{Category: "Home", Amount: 2000}, {Category: "Car", Amount: 500}},
	}
	l := Ledger{Transactions: []Transaction{
		{ID: "1", Date: "2026-10-01", Account: "chk", To: "m", Amount: -1845},
		{ID: "2", Date: "2026-10-02", Account: "chk", To: "c", Amount: -400, Payment: "carpay"},
		{ID: "3", Date: "2026-10-03", Account: "chk", To: "s", Amount: -90},
		{ID: "4", Date: "2026-10-04", Account: "chk", To: "sav", Amount: -200},
		{ID: "5", Date: "2026-10-05", Account: "chk", To: "visa", Amount: -300},
	}}
	cats := DefaultCategories()
	got := spending(l.asSpent(p, cats), "2026-10-01", "2026-10-31")
	want := map[string]float64{"mortgage or rent": 1845, "car": 400, "loans": 90}
	if len(got) != len(want) {
		t.Errorf("spent %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %v, want %v", k, got[k], v)
		}
	}
	for _, b := range budgetsNow(p, cats, l, date("2026-10-30")) {
		if w := map[string]float64{"Home": 1845, "Car": 400}[b.Category]; b.Spent != w {
			t.Errorf("the %s budget has %v spent, want %v", b.Category, b.Spent, w)
		}
	}
	if l.Transactions[0].To != "m" {
		t.Error("the ledger itself was changed")
	}
}
