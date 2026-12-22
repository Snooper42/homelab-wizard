package finance

import (
	"slices"
	"testing"
)

// A goal to pay off a loan counts what has been paid of what it owed when
// it was set, and its pace is how fast the loan falls.
func TestDebtGoal(t *testing.T) {
	today := date("2026-10-20")
	p := Plan{
		Accounts: []Account{
			{ID: "car", Name: "Car loan", Kind: Loan, Balance: 6000, Updated: "2026-10-20", History: []Point{{"2026-07-20", 7500}, {"2026-10-20", 6000}}},
			{ID: "sav", Name: "Savings", Kind: Savings, Balance: 900},
		},
		Goals: []Goal{{Name: "Car paid off", Target: 8000, Date: "2027-12-20", Debt: "car", Shares: []GoalShare{{"sav", 100}}}},
	}
	p, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	if p.Goals[0].Shares != nil {
		t.Error("a debt goal keeps shares of what is saved")
	}
	g := ProjectWith(p, Ledger{}, today, 2).Goals[0]
	if g.Saved != 2000 || g.Left != 6000 || g.Debt != "car" {
		t.Errorf("paid %v, left %v of %q", g.Saved, g.Left, g.Debt)
	}
	if !g.Paced || g.Pace < 480 || g.Pace > 510 || g.Behind {
		t.Errorf("pace %v behind %v, want about 500 a month and on track", g.Pace, g.Behind)
	}
	// Owing more than when it was set is nothing paid, never less.
	p.Accounts[0].Balance, p.Accounts[0].History = 9000, nil
	if g := ProjectWith(p, Ledger{}, today, 2).Goals[0]; g.Saved != 0 || g.Left != 9000 {
		t.Errorf("owing more: paid %v, left %v", g.Saved, g.Left)
	}
	p.Goals[0].Debt = "sav"
	if _, err := Clean(p); err == nil {
		t.Error("a savings account was taken as a debt")
	}
}

func TestCleanFire(t *testing.T) {
	less, none := -1.0, 0.0
	p := Plan{Accounts: []Account{{ID: "roth", Name: "Roth", Kind: Retirement}}, FireAccounts: []string{"roth", "gone"}, FireSave: &none}
	p, err := Clean(p)
	if err != nil || !slices.Equal(p.FireAccounts, []string{"roth"}) || p.FireSave == nil {
		t.Fatalf("kept %v %v, %v", p.FireAccounts, p.FireSave, err)
	}
	p.FireSave = &less
	if _, err := Clean(p); err == nil {
		t.Error("putting by less than nothing was taken")
	}
	p.FireSave, p.FireSpend = nil, -5
	if _, err := Clean(p); err == nil {
		t.Error("spending less than nothing was taken")
	}
}
