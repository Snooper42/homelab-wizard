package finance

import "testing"

// An account is a person's while they are in the plan, and everyone's once they leave it.
func TestWhoseAnAccountIs(t *testing.T) {
	pay := Schedule{Every: "month", Start: "2026-01-05"}
	p := Plan{
		People:   []Earner{{ID: "alex", Name: "Alex", Net: 2000, Schedule: pay}, {ID: "sam", Name: "Sam", Net: 1000, Schedule: pay}},
		Accounts: []Account{{ID: "joint", Name: "Joint", Kind: Checking}, {ID: "hers", Name: "Hers", Kind: Checking, Whose: "sam"}},
		Split:    "income",
	}
	got, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Accounts[0].Whose != "" || got.Accounts[1].Whose != "sam" || got.Split != "income" {
		t.Errorf("kept %q and %q, split %q", got.Accounts[0].Whose, got.Accounts[1].Whose, got.Split)
	}
	got.People = got.People[:1]
	if got, err = Clean(got); err != nil {
		t.Fatal(err)
	}
	if got.Accounts[1].Whose != "" {
		t.Errorf("still %q's, who has left", got.Accounts[1].Whose)
	}
	got.Split = "coin"
	if _, err := Clean(got); err == nil {
		t.Error("a split nobody knows was kept")
	}
}
