package finance

import (
	"slices"
	"strings"
	"testing"
)

// The arithmetic a household does by hand in a spreadsheet, line by line:
// what is in checking, each paycheck and bill on its day, and what is left
// after it. Every line has to be the same to the cent.
func TestForecastIsTheSpreadsheet(t *testing.T) {
	p := Plan{
		People: []Earner{
			{ID: "alex", Name: "Alex", Net: 2150.37, Schedule: Schedule{Every: Biweekly, Start: "2026-11-06"}},
			{ID: "jordan", Name: "Jordan", Net: 1804.12, Schedule: Schedule{Every: Biweekly, Start: "2026-11-13"}},
		},
		Accounts: []Account{
			{ID: "chk", Name: "Checking", Kind: Checking, Balance: 1312.40, Updated: "2026-11-02"},
			{ID: "visa", Name: "Visa", Kind: Card, Balance: 640.55, Pending: 21.10, Updated: "2026-11-02"},
			{ID: "sav", Name: "Savings", Kind: Savings, Balance: 6500, Updated: "2026-11-02"},
		},
		Payments: []Payment{
			{ID: "net", Name: "Internet", Amount: 79.99, Schedule: Schedule{Every: Monthly, Start: "2026-01-05"}},
			{ID: "save", Name: "Savings", Amount: 250, To: "sav", Schedule: Schedule{Every: Biweekly, Start: "2026-11-06"}},
			{ID: "power", Name: "Electric", Amount: 143.27, Schedule: Schedule{Every: Monthly, Start: "2026-01-10"}},
			{ID: "pay", Name: "Visa", Amount: 500, Card: "visa", Schedule: Schedule{Every: Monthly, Start: "2026-01-12"}},
			{ID: "rent", Name: "Rent", Amount: 1650, Schedule: Schedule{Every: Monthly, Start: "2026-01-15"}},
		},
	}
	// Bought with the debit card since the balance was typed in, and a day's groceries on the day it was, which it has already.
	l := Ledger{Transactions: []Transaction{
		{ID: "t1", Date: "2026-11-02", Account: "chk", Amount: -60, Payee: "Market"},
		{ID: "t2", Date: "2026-11-03", Account: "chk", Amount: -41.18, Payee: "Hardware store"},
	}}
	v := ProjectWith(p, l, date("2026-11-04"), 3)
	type line struct {
		what  string
		after float64
	}
	want := [][]line{
		{{"start", 1271.22}, {"net", 1191.23}},                                        // 1312.40 - 41.18; - 79.99
		{{"start", 3341.60}, {"save", 3091.60}, {"power", 2948.33}, {"pay", 2286.68}}, // + 2150.37; - 250; - 143.27; - 661.65
		{{"start", 4090.80}, {"rent", 2440.80}},                                       // + 1804.12; - 1650
	}
	for i, lines := range want {
		per := v.Periods[i]
		got := []line{{"start", cents(per.Carried + per.In)}}
		for _, r := range per.Rows {
			got = append(got, line{r.Payment, r.After})
		}
		if !slices.Equal(got, lines) {
			t.Errorf("paycheck %d: %v, by hand %v", i, got, lines)
		}
		if per.Left != lines[len(lines)-1].after {
			t.Errorf("paycheck %d leaves %v, by hand %v", i, per.Left, lines[len(lines)-1].after)
		}
	}
}

// What was said before a paycheck came in stays once it has; until then
// each save says it again.
func TestRemember(t *testing.T) {
	p := household()
	p.Accounts[0].Updated = "2026-10-30"
	p = Remember(p, Ledger{}, date("2026-10-30"))
	find := func(last string) Said {
		k := slices.IndexFunc(p.Said, func(s Said) bool { return s.Last == last })
		if k < 0 {
			t.Fatalf("nothing said of %s: %+v", last, p.Said)
		}
		return p.Said[k]
	}
	now := Project(p, date("2026-10-30"), saidAhead)
	if s := find("2026-11-05"); s.Left != 467.40 || s.On != "2026-10-30" || s.Out != 2045 {
		t.Fatalf("until the first paycheck: %+v", s)
	}
	first := find(now.Periods[1].Last)
	if first.Left != now.Periods[1].Left || cents(2512.40+first.In-first.Out) != first.Left {
		t.Fatalf("the first paycheck: %+v, %v", first, now.Periods[1].Left)
	}
	// Another balance typed in a few days on: the period under way keeps what was said first, the next is said again.
	p.Accounts[0].Balance, p.Accounts[0].Updated = 2300, "2026-11-01"
	p = Remember(p, Ledger{}, date("2026-11-01"))
	if s := find("2026-11-05"); s.Left != 467.40 || s.On != "2026-10-30" {
		t.Fatalf("said again once under way: %+v", s)
	}
	if s := find(first.Last); s.On != "2026-11-01" || s.Left == first.Left {
		t.Fatalf("not said again before it came in: %+v", s)
	}
	if len(p.Said) != 3 || !slices.IsSortedFunc(p.Said, func(a, b Said) int { return strings.Compare(a.Last, b.Last) }) {
		t.Fatalf("kept: %+v", p.Said)
	}
	// The payday moves: the day ahead nothing ends on goes, the ones past stay.
	p.People[0].Schedule.Start = "2026-11-10"
	p = Remember(p, Ledger{}, date("2026-11-07"))
	if find("2026-11-05").Left != 467.40 {
		t.Fatal("a past one went")
	}
	for _, s := range p.Said {
		if s.Last >= "2026-11-07" && !slices.ContainsFunc(Project(p, date("2026-11-07"), saidAhead).Periods, func(x Period) bool { return x.Last == s.Last }) {
			t.Fatalf("kept for no paycheck: %+v", s)
		}
	}
	// No paycheck, or a plan the save refuses: nothing said, nothing lost.
	if got := Remember(Plan{Accounts: p.Accounts}, Ledger{}, date("2026-11-07")); len(got.Said) != 0 {
		t.Fatalf("said with no paycheck: %+v", got.Said)
	}
	bad := p
	bad.TrackFrom = "soon"
	if got := Remember(bad, Ledger{}, date("2026-11-07")); len(got.Said) != len(p.Said) {
		t.Fatalf("a plan refused: %+v", got.Said)
	}
}
