package banksync

import (
	"encoding/json"
	"os"
	"testing"
)

// testdata/payees.json is what the screen makes of each wording (checked
// there by app/preview/bankfiles.mjs): this side makes the same.
func TestCleanPayeeIsTheScreens(t *testing.T) {
	data, err := os.ReadFile("testdata/payees.json")
	if err != nil {
		t.Fatal(err)
	}
	var list []struct{ Raw, Payee string }
	if err := json.Unmarshal(data, &list); err != nil || len(list) < 100 {
		t.Fatalf("%d payees: %v", len(list), err)
	}
	for _, c := range list {
		if got := cleanPayee(c.Raw); got != c.Payee {
			t.Errorf("%q: %q, the screen says %q", c.Raw, got, c.Payee)
		}
	}
}

func TestAlike(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Trader Joe's", "TRADER JOE'S STORE 552", true}, {"Roth IRA", "TRANSFER TO ROTH", true},
		{"Starbucks", "Dunkin", false}, {"POS PURCHASE", "Card payment", false}, {"HOA", "hoa", true},
	} {
		if got := alike(c.a, c.b); got != c.want {
			t.Errorf("%q and %q: %v", c.a, c.b, got)
		}
	}
}
