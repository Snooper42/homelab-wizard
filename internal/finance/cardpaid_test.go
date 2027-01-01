package finance

import "testing"

// cardPaid is a payday, Nov 20, with the balances typed in that day:
// checking $1,000 and a card paid off with each paycheck that owes $300.
func cardPaid() Plan {
	return Plan{
		People: []Earner{{ID: "sam", Name: "Sam", Net: 2000, Schedule: Schedule{Every: Biweekly, Start: "2026-11-06"}}},
		Accounts: []Account{
			{ID: "chk", Name: "Checking", Kind: Checking, Balance: 1000, Updated: "2026-11-20"},
			{ID: "sav", Name: "Savings", Kind: Savings, Balance: 5000, Updated: "2026-11-20"},
			{ID: "visa", Name: "Visa", Kind: Card, Balance: 300, PaidEach: true, Updated: "2026-11-20"},
		},
	}
}

// A card's payment in Transactions is that payday's payoff: it doesn't come
// out of checking a second time.
func TestCardPaymentRecordedSettlesItsPayoff(t *testing.T) {
	endOfDay := func(p Plan, txs ...Transaction) float64 {
		return ProjectWith(p, Ledger{Transactions: txs}, date("2026-11-20"), Ahead).Days[0].Balance
	}
	pay := func(day string, amount float64) Transaction {
		return Transaction{ID: "t1", Date: day, Account: "chk", To: "visa", Amount: -amount, Payee: "Visa payment"}
	}
	not := pay("2026-11-20", 700)
	not.NotPlanned = true
	savings := pay("2026-11-20", 700)
	savings.Account = "sav"
	for _, c := range []struct {
		name string
		txs  []Transaction
		want float64
	}{
		{"nothing recorded", nil, 700},
		{"paid today", []Transaction{pay("2026-11-20", 700)}, 1000},
		{"paid two days early", []Transaction{pay("2026-11-18", 700)}, 1000},
		{"paid a week ago", []Transaction{pay("2026-11-13", 700)}, 700},
		{"a small part of it", []Transaction{pay("2026-11-20", 50)}, 700},
		{"said to be for nothing planned", []Transaction{not}, 700},
		{"paid from savings", []Transaction{savings}, 700},
	} {
		if got := endOfDay(cardPaid(), c.txs...); got != c.want {
			t.Errorf("%s: checking ends the day at %v, want %v", c.name, got, c.want)
		}
	}

	// The next payday's payoff still comes out, with what is spent by then.
	p := cardPaid()
	p.Accounts[2].Spend = 400
	v := ProjectWith(p, Ledger{Transactions: []Transaction{pay("2026-11-20", 700)}}, date("2026-11-20"), Ahead)
	out := 0
	for _, per := range v.Periods {
		for _, r := range per.Rows {
			if r.Payment == CardID("visa") {
				if out++; r.Date == "2026-11-20" {
					t.Errorf("today's payoff is still a bill: %+v", r)
				}
			}
		}
	}
	if out == 0 {
		t.Error("no later payoff comes out")
	}
}

// The same for a payment the plan has into a card, and not when two of them
// go into it: which one was paid, only the household knows.
func TestCardPaymentRecordedSettlesAPlannedOne(t *testing.T) {
	endOfDay := func(planned int) float64 {
		p := cardPaid()
		p.Accounts[2].PaidEach = false
		for _, id := range []string{"a", "b"}[:planned] {
			p.Payments = append(p.Payments, Payment{ID: id, Name: "Visa", Amount: 200, Card: "visa", Schedule: Schedule{Every: Monthly, Start: "2026-01-20"}})
		}
		tx := Transaction{ID: "t1", Date: "2026-11-20", Account: "chk", To: "visa", Amount: -400}
		return ProjectWith(p, Ledger{Transactions: []Transaction{tx}}, date("2026-11-20"), Ahead).Days[0].Balance
	}
	if got := endOfDay(1); got != 1000 {
		t.Errorf("one planned: checking ends the day at %v, want 1000", got)
	}
	if got := endOfDay(2); got != 700 {
		t.Errorf("two planned: checking ends the day at %v, want 700", got)
	}
}

// Paid in the app after the balances were typed that day, the app lowers
// both balances too: checking ends the day where it said it would.
func TestPaidAfterTypingEndsTheDayTheSame(t *testing.T) {
	p := cardPaid()
	p.Accounts[0].Balance, p.Accounts[2].Balance = 700, 0
	tx := Transaction{ID: "t1", Date: "2026-11-20", Account: "chk", To: "visa", Amount: -300, Payment: CardID("visa")}
	before := ProjectWith(cardPaid(), Ledger{}, date("2026-11-20"), Ahead).Days[0].Balance
	after := ProjectWith(p, Ledger{Transactions: []Transaction{tx}}, date("2026-11-20"), Ahead).Days[0].Balance
	if before != 700 || after != before {
		t.Errorf("checking ends the day at %v before paying and %v after, want 700 both", before, after)
	}
}
