package main

import (
	"os"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/finance"
)

// Try a change reads a plan forward as a save would, and keeps nothing: the
// plan on disk is as it was, and a plan a save would refuse is refused.
func TestTryFinancesKeepsNothing(t *testing.T) {
	a := &App{root: t.TempDir()}
	plan := finance.Plan{Accounts: []finance.Account{{Name: "Checking", Kind: finance.Checking, Balance: 1000}},
		Payments: []finance.Payment{{Name: "Rent", Amount: 400, Schedule: finance.Schedule{Every: finance.Monthly, Start: "2026-01-01"}}}}
	saved, err := a.SaveFinances(plan)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(finance.Path(a.root))
	tried := saved.Plan
	tried.Payments = append(tried.Payments, finance.Payment{Name: "Gym", Amount: 50, Schedule: finance.Schedule{Every: finance.Monthly, Start: "2026-01-05"}})
	v, err := a.TryFinances(tried)
	if err != nil || len(v.Plan.Payments) != 2 || v.Plan.Payments[1].ID != "gym" || len(v.Months) == 0 {
		t.Fatalf("TryFinances: %d payments, %d months, %v", len(v.Plan.Payments), len(v.Months), err)
	}
	if last, was := v.Months[len(v.Months)-1].End, saved.Months[len(saved.Months)-1].End; was-last < 50*11 {
		t.Errorf("a year of $50 a month took %v off the year's end, want at least %v", was-last, 50*11)
	}
	if after, _ := os.ReadFile(finance.Path(a.root)); string(after) != string(before) {
		t.Error("trying a change wrote the plan")
	}
	if _, err := a.TryFinances(finance.Plan{Accounts: []finance.Account{{Kind: "piggy", Name: "x"}}}); err == nil {
		t.Error("a plan a save refuses was read forward")
	}
}
