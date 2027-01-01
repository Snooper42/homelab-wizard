package finance

import "testing"

func monthly(day string) Schedule { return Schedule{Every: Monthly, Start: day} }

// The household's own sheet: what is in checking, so many paychecks, less the bills due by then, less what the cards owe now.
func TestPostPay(t *testing.T) {
	home := func(visa, pending float64) Plan {
		return Plan{
			People: []Earner{{ID: "sam", Name: "Sam", Net: 2000, Schedule: Schedule{Every: Biweekly, Start: "2026-11-06"}}},
			Accounts: []Account{
				{ID: "chk", Name: "Checking", Kind: Checking, Balance: 1000, Updated: "2026-10-30"},
				{ID: "sav", Name: "Savings", Kind: Savings, Balance: 5000, Updated: "2026-10-30"},
				{ID: "visa", Name: "Visa", Kind: Card, Balance: visa, Pending: pending, PaidEach: true, Updated: "2026-10-30"},
				{ID: "amex", Name: "Amex", Kind: Card, Balance: 50, Updated: "2026-10-30"},
			},
			Payments: []Payment{
				{ID: "hoa", Name: "HOA", Amount: 300, Schedule: monthly("2026-11-01")},
				{ID: "phone", Name: "Phone", Amount: 80, Schedule: monthly("2026-11-10")},
				{ID: "save", Name: "Savings", Amount: 200, To: "sav", Schedule: Schedule{Every: Biweekly, Start: "2026-11-06"}},
			},
		}
	}
	all := Project(home(400, 25), date("2026-10-30"), 4).PostPay
	if len(all) != 4 {
		t.Fatalf("%d sums for 4 paychecks", len(all))
	}
	one, two := all[0], all[1]
	// 1000 + 2000 - 300 (HOA; the phone bill is after payday) - 200 - 425 - 50
	if one.Date != "2026-11-06" || one.Checks != 1 || one.Now != 1000 || one.Left != 2025 || len(one.Bills) != 1 || one.Savings.Then != 5200 {
		t.Errorf("one paycheck: %+v", one)
	}
	// Two: another paycheck, the phone bill, another 200; the cards once, as they stand today.
	if two.Date != "2026-11-20" || two.Pay[0].Times != 2 || two.Left != 2025+2000-80-200 || two.Saved[0].Amount != 400 || two.Cards[0] != one.Cards[0] || two.Cards[0].Amount != 425 {
		t.Errorf("two paychecks: %+v", two)
	}
	// Spending 60 on a card takes exactly 60 off, now or pending; nothing is guessed.
	for _, p := range []Plan{home(460, 25), home(400, 85)} {
		if got := Project(p, date("2026-10-30"), 4).PostPay; got[0].Left != one.Left-60 || got[1].Left != two.Left-60 {
			t.Errorf("60 more on the card: %v and %v", got[0].Left, got[1].Left)
		}
	}
	// The next paycheck only: no checking, or no paycheck, is no sum.
	none := home(0, 0)
	none.People = nil
	if got := Project(none, date("2026-10-30"), 4).PostPay; got != nil {
		t.Errorf("no paycheck: %+v", got)
	}
}
