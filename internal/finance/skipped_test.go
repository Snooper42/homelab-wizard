package finance

import (
	"slices"
	"testing"
)

// A skipped day takes nothing out: the balance typed in before it is not
// lowered by it, the next month's still comes, and a day of a payment the
// plan no longer has goes with it.
func TestSkippedBill(t *testing.T) {
	p := Plan{
		Accounts: []Account{{ID: "chk", Name: "Checking", Kind: Checking, Balance: 1000, Updated: "2026-10-01"}},
		Payments: []Payment{{ID: "gym", Name: "Gym", Amount: 40, Schedule: Schedule{Every: "month", Start: "2026-10-10"}}},
	}
	today := date("2026-10-20")
	if got := ProjectWith(p, Ledger{}, today, 2).Start["chk"]; got != 960 {
		t.Fatalf("a bill since the balance: checking has %v, want 960", got)
	}
	p.Skipped = []string{"payment:gym:2026-10-10", "payment:gym:2026-10-10", "payment:gone:2026-10-10", "payment:gym:someday", "gym"}
	p, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"payment:gym:2026-10-10"}; !slices.Equal(p.Skipped, want) {
		t.Fatalf("kept %v, want %v", p.Skipped, want)
	}
	v := ProjectWith(p, Ledger{}, today, 2)
	if v.Start["chk"] != 1000 {
		t.Errorf("skipped: checking has %v, want 1000", v.Start["chk"])
	}
	for _, s := range v.Since {
		if s.Payment == "gym" {
			t.Errorf("a skipped day is still said to have happened: %+v", s)
		}
	}
	next := slices.ContainsFunc(append(v.Days, v.Later...), func(d Day) bool {
		return d.Date == "2026-11-10" && slices.ContainsFunc(d.Events, func(e Event) bool { return e.Payment == "gym" })
	})
	if !next {
		t.Error("the next one went too")
	}
}
