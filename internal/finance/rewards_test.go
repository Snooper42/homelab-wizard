package finance

import (
	"reflect"
	"testing"
)

func TestCleanRewards(t *testing.T) {
	give := []Reward{{Category: " Groceries ", Percent: 4}, {Percent: 1.5}, {Category: "groceries", Percent: 2}, {Category: "Gas"}}
	p, err := Clean(Plan{Accounts: []Account{{Name: "Gold", Kind: Card, Rewards: give}, {Name: "Checking", Kind: Checking, Rewards: give}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []Reward{{Category: "Groceries", Percent: 4}, {Percent: 1.5}}; !reflect.DeepEqual(p.Accounts[0].Rewards, want) {
		t.Errorf("kept %+v, want %+v", p.Accounts[0].Rewards, want)
	}
	if p.Accounts[1].Rewards != nil {
		t.Errorf("checking gives %+v", p.Accounts[1].Rewards)
	}
	for _, n := range []float64{-1, 101} {
		if _, err := Clean(Plan{Accounts: []Account{{Name: "Gold", Kind: Card, Rewards: []Reward{{Percent: n}}}}}); err == nil {
			t.Errorf("%g%% was kept", n)
		}
	}
}
