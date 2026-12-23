package finance

import (
	"slices"
	"testing"
)

// The accounts' order on the screens is the household's own; the plan's list
// keeps its order, so which checking is read never changes with it.
func TestTheAccountsOrderIsKeptApartFromTheList(t *testing.T) {
	p := Plan{Accounts: []Account{{ID: "a", Kind: Checking, Name: "First"}, {ID: "b", Kind: Checking, Name: "Second"}},
		AccountOrder: []string{"group:cards", "b", "gone", "b", "group:made-up", "a", "group:cards", "group:cash"}}
	got, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"group:cards", "b", "a", "group:cash"}; !slices.Equal(got.AccountOrder, want) {
		t.Errorf("order %v, want %v", got.AccountOrder, want)
	}
	if got.Accounts[0].ID != "a" || got.Accounts[1].ID != "b" {
		t.Errorf("the accounts themselves moved: %v, %v", got.Accounts[0].ID, got.Accounts[1].ID)
	}
	got.Accounts = got.Accounts[:1]
	if got, err = Clean(got); err != nil || slices.Contains(got.AccountOrder, "b") {
		t.Errorf("an account taken away is still in the order: %v, %v", got.AccountOrder, err)
	}
}
