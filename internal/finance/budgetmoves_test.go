package finance

import (
	"path/filepath"
	"testing"
	"time"
)

// Money one budget gives another counts for the month it was given in: it leaves the one and comes to the other, all of
// them together come to the same, and what rolls over later is after it. The budgets stay as set.
func TestAMoveCoversABudgetForItsMonth(t *testing.T) {
	p := Plan{
		Budgets: []Budget{{Category: "Eating out", Amount: 100}, {Category: "Groceries", Amount: 400, Rollover: true}, {Category: "Fun", Amount: 50}},
		BudgetMoves: []BudgetMove{
			{Day: "2026-10-20", From: "Groceries", To: "Eating out", Amount: 30},
			{Day: "2026-09-20", From: "Groceries", To: "Fun", Amount: 10},
		},
	}
	l := Ledger{Transactions: []Transaction{
		{ID: "a", Date: "2026-09-02", Amount: -100, Category: "Groceries"},
		{ID: "b", Date: "2026-10-05", Amount: -130, Category: "Eating out"},
	}}
	today := time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)
	now := budgetsNow(p, nil, l, today)
	eat, food, fun := now[0], now[1], now[2]
	if eat.Amount != 130 || eat.Moved != 30 || eat.Left != 0 {
		t.Errorf("covered: %+v", eat)
	}
	// 400, September's 400 - 10 given - 100 spent rolled over, less the 30 given in October.
	if food.Rolled != 290 || food.Moved != -30 || food.Amount != 660 {
		t.Errorf("the one that gave: %+v", food)
	}
	if fun.Moved != 0 || fun.Amount != 50 {
		t.Errorf("September's move counts in October: %+v", fun)
	}
	months := budgetMonths(p, nil, l, today)
	if len(months) != 2 || months[1].Budgets[2].Amount != 60 || months[1].Budgets[0].Moved != 0 {
		t.Errorf("September: %+v", months)
	}
	if months[0].Amount != 130+660+50 {
		t.Errorf("October in all: %v", months[0].Amount)
	}
}

// A paycheck's budget has the moves of its own pay periods.
func TestAMoveInAPayPeriod(t *testing.T) {
	p := Plan{People: []Earner{{ID: "a", Name: "A", Net: 1000, Schedule: Schedule{Every: "2 weeks", Start: "2026-10-02"}}},
		Budgets:     []Budget{{Category: "Fun", Amount: 50, Per: Paycheck}, {Category: "Gas", Amount: 80}},
		BudgetMoves: []BudgetMove{{Day: "2026-10-05", From: "Gas", To: "Fun", Amount: 20}}}
	first, second := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	if n := budgetsNow(p, nil, Ledger{}, first)[0]; n.Amount != 70 {
		t.Errorf("in its pay period: %+v", n)
	}
	if n := budgetsNow(p, nil, Ledger{}, second)[0]; n.Amount != 50 {
		t.Errorf("in the next: %+v", n)
	}
	if m := budgetMonths(p, nil, Ledger{}, second); m[0].Budgets[0].Moved != 20 {
		t.Errorf("October: %+v", m[0].Budgets[0])
	}
}

// Only a move between two budgets still there is kept, under their names as written.
func TestMovesKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	p := Plan{Budgets: []Budget{{Category: "Fun", Amount: 50}, {Category: "Gas", Amount: 80}}, BudgetMoves: []BudgetMove{
		{Day: "2026-10-05", From: " gas", To: "FUN", Amount: 20.004}, {Day: "2026-10-05", From: "Gone", To: "Fun", Amount: 20},
		{Day: "soon", From: "Gas", To: "Fun", Amount: 20}, {Day: "2026-10-05", From: "Gas", To: "gas", Amount: 20}, {Day: "2026-10-05", From: "Gas", To: "Fun", Amount: -5},
	}}
	if _, err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.BudgetMoves) != 1 || got.BudgetMoves[0] != (BudgetMove{Day: "2026-10-05", From: "Gas", To: "Fun", Amount: 20}) {
		t.Errorf("kept %+v", got.BudgetMoves)
	}
}
