package finance

import (
	"reflect"
	"strings"
	"testing"
)

// Rollover keeps rolling: what was left (or spent beyond) in each month or
// pay period since the one it was turned on in comes into this one, not
// only last time's.
func TestBudgetRolloverAddsUpSinceItWasTurnedOn(t *testing.T) {
	p := household()
	p.Budgets = []Budget{
		// Turned on in August: August $20 left, September $60 over, October $50 left: November has $100 + $10.
		{Category: "Food", Amount: 100, Rollover: true, Since: "2026-08-14"},
		// No day it was turned on (a plan from before): only October's rolls, as it always did.
		{Category: "Car", Amount: 100, Rollover: true},
		// Turned on this month: nothing has rolled yet.
		{Category: "Fun", Amount: 100, Rollover: true, Since: "2026-11-03"},
		// Per paycheck (Jordan's, the 26th, on the Friday before a weekend), since Aug 30: the pay periods
		// Aug 26 to Sep 24 ($100 left, nothing spent) and Sep 25 to Oct 25 ($40 over) roll into Oct 26's.
		{Category: "Utilities", Amount: 100, Per: Paycheck, Rollover: true, Since: "2026-08-30"},
	}
	p, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	l := Ledger{Transactions: []Transaction{
		{Date: "2026-07-10", Account: "chk", Amount: -500, Category: "Groceries"}, // before Since: not counted
		{Date: "2026-08-10", Account: "chk", Amount: -80, Category: "Groceries"},
		{Date: "2026-09-10", Account: "chk", Amount: -160, Category: "Eating out"},
		{Date: "2026-10-10", Account: "chk", Amount: -50, Category: "Food"},
		{Date: "2026-11-02", Account: "chk", Amount: -30, Category: "Groceries"},
		{Date: "2026-09-02", Account: "chk", Amount: -90, Category: "Gas"},
		{Date: "2026-10-02", Account: "chk", Amount: -70, Category: "Gas"},
		{Date: "2026-10-01", Account: "chk", Amount: -140, Category: "Electric"},
		{Date: "2026-10-28", Account: "chk", Amount: -10, Category: "Water"},
	}}
	// Nov 5: Alex's first paycheck is Nov 6, so the pay period is still Jordan's Oct 26 to Nov 5.
	v := ProjectWith(p, l, date("2026-11-05"), 2)
	by := map[string]BudgetNow{}
	for _, b := range v.Budgets {
		by[b.Category] = b
	}
	if f := by["Food"]; f.Rolled != 10 || f.Amount != 110 || f.Spent != 30 || f.Left != 80 {
		t.Errorf("Food, rolling since August: %+v", f)
	}
	if c := by["Car"]; c.Rolled != 30 || c.Amount != 130 {
		t.Errorf("Car, rolling with no day it began: %+v", c)
	}
	if f := by["Fun"]; f.Rolled != 0 || f.Amount != 100 {
		t.Errorf("Fun, rolling from this month: %+v", f)
	}
	if u := by["Utilities"]; u.Start != "2026-10-26" || u.Rolled != 60 || u.Amount != 160 || u.Spent != 10 || u.Left != 150 {
		t.Errorf("Utilities, rolling per paycheck since Aug 30: %+v", u)
	}

	// Since must be a day; turning rollover off forgets it.
	q := household()
	q.Budgets = []Budget{{Category: "Food", Amount: 5, Rollover: true, Since: "August"}}
	if _, err := Clean(q); err == nil || !strings.Contains(err.Error(), "Food") {
		t.Errorf("a budget rolling since %q: %v", "August", err)
	}
	q.Budgets = []Budget{{Category: "Food", Amount: 5, Since: "2026-08-01"}}
	if q, err = Clean(q); err != nil || q.Budgets[0].Since != "" {
		t.Errorf("Since kept on a budget that doesn't roll over: %+v, %v", q.Budgets, err)
	}
}

// Everything else: this month's spending in what no budget covers, by
// category, the most first; transfers and money in never.
func TestBudgetsEverythingElse(t *testing.T) {
	p := household()
	p.Budgets = []Budget{{Category: "Food", Amount: 600}, {Category: "Electric", Amount: 80, Per: Paycheck}}
	p, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	l := Ledger{Transactions: []Transaction{
		{Date: "2026-09-30", Account: "chk", Amount: -999, Category: "Shopping"}, // last month
		{Date: "2026-10-02", Account: "chk", Amount: -100, Category: "Groceries"},
		{Date: "2026-10-03", Account: "chk", Amount: -40, Category: "Electric"},
		{Date: "2026-10-04", Account: "chk", Amount: -60, Category: "Water"},
		{Date: "2026-10-05", Account: "chk", Amount: -25, Category: "Shopping"},
		{Date: "2026-10-06", Account: "chk", Amount: -80, Category: "shopping"},
		{Date: "2026-10-06", Account: "chk", Amount: 15, Category: "Shopping"}, // a refund
		{Date: "2026-10-07", Account: "chk", Amount: -12.5},                    // no category
		{Date: "2026-10-08", Account: "visa", Amount: -50, Splits: []Split{{Category: "Eating out", Amount: -20}, {Category: "Gifts and giving", Amount: -30}}},
		{Date: "2026-10-09", Account: "chk", Amount: -300, To: "sav", Category: "Shopping"}, // a transfer
		{Date: "2026-10-10", Account: "chk", Amount: 2400, Category: "Paycheck"},
		{Date: "2026-11-01", Account: "chk", Amount: -77, Category: "Shopping"}, // next month
	}}
	v := ProjectWith(p, l, date("2026-10-20"), 2)
	want := &BudgetRest{Start: "2026-10-01", Last: "2026-10-31", Spent: 192.5, Categories: []CategorySpend{
		{Category: "Shopping", Spent: 90}, {Category: "Water", Spent: 60}, {Category: "Gifts and giving", Spent: 30}, {Category: "", Spent: 12.5},
	}}
	if !reflect.DeepEqual(v.Unbudgeted, want) {
		t.Errorf("everything else:\n got %+v\nwant %+v", v.Unbudgeted, want)
	}
	// With no budget, there is no everything else to speak of.
	if v := ProjectWith(household(), l, date("2026-10-20"), 2); v.Unbudgeted != nil {
		t.Errorf("everything else with no budgets: %+v", v.Unbudgeted)
	}
}

// A budget made from what was spent: each spending group's (or lone
// category's) average over the last three whole months the ledger holds,
// rounded up to ten; none from a ledger without a whole month.
func TestBudgetIdeasFromWhatWasSpent(t *testing.T) {
	p := household()
	l := Ledger{Transactions: []Transaction{
		{Date: "2026-07-20", Account: "chk", Amount: -900, Category: "Groceries"}, // July is the ledger's first month, not whole
		{Date: "2026-08-03", Account: "chk", Amount: -300, Category: "Groceries"},
		{Date: "2026-09-03", Account: "chk", Amount: -350, Category: "Groceries"},
		{Date: "2026-10-03", Account: "chk", Amount: -280, Category: "Groceries"},
		{Date: "2026-10-04", Account: "chk", Amount: -42, Category: "Eating out"},
		{Date: "2026-11-02", Account: "chk", Amount: -500, Category: "Groceries"}, // this month: not whole
		{Date: "2026-09-12", Account: "chk", Amount: -61, Category: "Shopping"},
		{Date: "2026-09-13", Account: "chk", Amount: -25, Splits: []Split{{Category: "Gas", Amount: -25}}},
		{Date: "2026-10-12", Account: "chk", Amount: 5, Category: "Travel"},               // only a refund: nothing spent
		{Date: "2026-10-13", Account: "chk", Amount: -300, To: "sav", Category: "Travel"}, // a transfer
		{Date: "2026-10-14", Account: "chk", Amount: 2400, Category: "Paycheck"},
		{Date: "2026-10-15", Account: "chk", Amount: -9},
	}}
	v := ProjectWith(p, l, date("2026-11-10"), 2)
	// Food: (300 + 350 + 322) / 3 = 324 → 330; Shopping: 61 / 3 → 30; Car: 25 / 3 → 10.
	want := []Budget{{Category: "Food", Amount: 330}, {Category: "Shopping", Amount: 30}, {Category: "Car", Amount: 10}}
	if !reflect.DeepEqual(v.BudgetIdeas, want) {
		t.Errorf("budgets from what was spent:\n got %+v\nwant %+v", v.BudgetIdeas, want)
	}
	// Two whole months held: their average.
	if v := ProjectWith(p, l, date("2026-10-10"), 2); len(v.BudgetIdeas) == 0 || v.BudgetIdeas[0] != (Budget{Category: "Food", Amount: 330}) {
		t.Errorf("from August and September: %+v", v.BudgetIdeas)
	}
	// A ledger begun this month: nothing to go on.
	if v := ProjectWith(p, Ledger{Transactions: l.Transactions[5:6]}, date("2026-11-10"), 2); v.BudgetIdeas != nil {
		t.Errorf("from a ledger with no whole month: %+v", v.BudgetIdeas)
	}
}

// The months before, as the budgets are now: each month's own spending, a pay period in the month it began in, a category
// under a group with a budget counted once, and nothing before the ledger's first month.
func TestBudgetMonths(t *testing.T) {
	p := household()
	p.Budgets = []Budget{{Category: "Food", Amount: 500}, {Category: "Eating out", Amount: 100, Rollover: true, Since: "2026-09-10"}, {Category: "Fun", Amount: 50, Per: Paycheck}}
	cats := []Category{{Name: "Food"}, {Name: "Eating out", Parent: "Food"}, {Name: "Fun"}, {Name: "Home"}}
	tx := func(day string, amount float64, cat string) Transaction {
		return Transaction{Date: day, Account: "chk", Amount: amount, Category: cat}
	}
	l := Ledger{Transactions: []Transaction{
		tx("2026-08-05", -300, "Food"), tx("2026-09-05", -80, "Eating out"), tx("2026-10-05", -120, "Eating out"), tx("2026-10-06", -600, "Food"),
		tx("2026-10-07", -70, "Home"), tx("2026-11-02", -40, "Food"),
	}}
	today := date("2026-11-10")
	got := budgetMonths(p, cats, l, today)
	if len(got) != 4 || got[0].Month != "2026-11" || got[3].Month != "2026-08" {
		t.Fatalf("months: %+v", got)
	}
	if now := budgetsNow(p, cats, l, today); !reflect.DeepEqual(got[0].Budgets[:2], now[:2]) {
		t.Errorf("this month: %+v, not %+v", got[0].Budgets[:2], now[:2])
	}
	oct := got[1]
	if f := oct.Budgets[0]; f.Spent != 720 || f.Left != -220 || f.Pace != 500 || f.Last != "2026-10-31" {
		t.Errorf("October's food: %+v", f)
	}
	if e := oct.Budgets[1]; e.Rolled != 20 || e.Amount != 120 || e.Left != 0 {
		t.Errorf("October's eating out, with September's left: %+v", e)
	}
	pays := 0
	for _, d := range p.Dates(Schedule{Every: Paycheck}, date("2026-10-01"), date("2026-10-31")) {
		_ = d
		pays++
	}
	if f := oct.Budgets[2]; pays == 0 || f.Amount != float64(pays)*50 || f.Start < "2026-10-01" || f.Start > "2026-10-31" {
		t.Errorf("October's %d paychecks: %+v", pays, f)
	}
	if want := 500 + float64(pays)*50; oct.Amount != want || oct.Spent != 720 {
		t.Errorf("October together: %v of %v, not 720 of %v", oct.Spent, oct.Amount, want)
	}
	if oct.Unbudgeted == nil || oct.Unbudgeted.Spent != 70 {
		t.Errorf("October's rest: %+v", oct.Unbudgeted)
	}
	if budgetMonths(household(), cats, l, today) != nil {
		t.Error("months with no budgets")
	}
}
