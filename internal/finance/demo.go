package finance

import (
	"fmt"
	"math/rand/v2"
	"time"
)

// Demo is a made-up household to try Finances with, or to show it by, in
// place of the real one: its plan read forward, and what happened to its
// money.
type Demo struct {
	View   View   `json:"view"`
	Ledger Ledger `json:"ledger"`
}

// Demonstrate reads a made-up plan and ledger forward as the household's own
// are, checked as a save checks them. The page holds both and sends them back
// with each change: no file is read or written here, so the real ones can't
// be touched. With no accounts it is the made-up household as it starts.
func Demonstrate(p Plan, l Ledger, now time.Time) (Demo, error) {
	if len(p.Accounts) == 0 {
		p, l = demoPlan(now), Ledger{}
		l.Transactions = demoLedger(p, now)
	}
	p, err := Clean(p)
	if err != nil {
		return Demo{}, err
	}
	l, err = CleanLedger(mendLinks(l, p, func(Transaction) bool { return true }), p)
	if err != nil {
		return Demo{}, err
	}
	p.Rev, l.Rev = "demo", "demo"
	return Demo{ProjectWith(p, l, now, Ahead), l}, nil
}

// demoPlan is two earners with a home, a car, cards, savings and
// investments, its days counted from now.
func demoPlan(now time.Time) Plan {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	ago := func(days int) string { return dateOf(today.AddDate(0, 0, -days)) }
	// The day of the month a payment is due, first more than a year ago.
	on := func(d int) Schedule {
		return Schedule{Every: Monthly, Start: dateOf(time.Date(today.Year()-1, today.Month()-1, d, 0, 0, 0, 0, time.UTC))}
	}
	paid := Schedule{Every: Biweekly, Start: ago(26*14 - 5)}
	p := Plan{
		Cushion: 500,
		Updated: ago(0),
		People: []Earner{
			{ID: "alex", Name: "Alex", Net: 2350, Gross: 3250, Schedule: paid, Deductions: []Deduction{{Name: "401(k)", Amount: 195, Account: "k401"}, {Name: "Medical", Amount: 118}}},
			{ID: "jordan", Name: "Jordan", Net: 2600, Schedule: on(26)},
		},
		Accounts: []Account{
			{ID: "chk", Name: "Everyday Checking", Kind: Checking, Institution: "chase", Balance: 3184.62},
			{ID: "sav", Name: "Savings", Kind: Savings, Institution: "ally", Balance: 14250, Rate: 3.8},
			{ID: "brk", Name: "Brokerage", Kind: Investment, Institution: "robinhood", Balance: 9080},
			{ID: "roth", Name: "Roth IRA", Kind: Retirement, Institution: "fidelity", Balance: 21940},
			{ID: "k401", Name: "401(k)", Kind: Retirement, Institution: "fidelity", Balance: 48600},
			{ID: "visa", Name: "Freedom Card", Kind: Card, Institution: "chase", Balance: 842.17},
			{ID: "amex", Name: "Gold Card", Kind: Card, Institution: "americanexpress", Balance: 316.4},
			{ID: "mortgage", Name: "Mortgage", Kind: Loan, Institution: "wellsfargo", Balance: 287400, Original: 320000},
			{ID: "carloan", Name: "Car loan", Kind: Loan, Institution: "toyota", Balance: 11240, Original: 24000},
			{ID: "home", Name: "Home", Kind: Home, Balance: 412000, Loan: "mortgage"},
			{ID: "car", Name: "Toyota RAV4", Kind: Car, Institution: "toyota", Balance: 18500, Loan: "carloan"},
		},
		Payments: []Payment{
			{ID: "mortgagepay", Name: "Mortgage", Amount: 1845, Kind: "home", Institution: "wellsfargo", To: "mortgage", Schedule: on(1)},
			{ID: "netflix", Name: "Netflix", Amount: 17.99, Kind: "subscriptions", Institution: "netflix", Schedule: on(3)},
			{ID: "internet", Name: "Xfinity", Amount: 70, Kind: "utilities", Institution: "xfinity", Schedule: on(9)},
			{ID: "insurance", Name: "Geico", Amount: 142, Kind: "car", Institution: "geico", Schedule: on(12)},
			{ID: "spotify", Name: "Spotify", Amount: 11.99, Kind: "subscriptions", Institution: "spotify", Schedule: on(14)},
			{ID: "carpay", Name: "Car payment", Amount: 412, Kind: "car", Institution: "toyota", To: "carloan", Schedule: on(15)},
			{ID: "electric", Name: "Electric", Amount: 128, Estimate: true, Kind: "utilities", Schedule: on(18)},
			{ID: "phones", Name: "Verizon", Amount: 95, Kind: "utilities", Institution: "verizon", Schedule: on(22)},
			{ID: "rothpay", Name: "Roth IRA", Amount: 250, Kind: "savings", Institution: "fidelity", To: "roth", Schedule: on(27)},
			{ID: "save", Name: "Savings", Amount: 200, Kind: "savings", Institution: "ally", To: "sav", Schedule: paid},
			{ID: "visapay", Name: "Freedom Card", Amount: 620, Kind: "cards", Institution: "chase", Card: "visa", Schedule: on(21)},
			{ID: "amexpay", Name: "Gold Card", Amount: 300, Kind: "cards", Institution: "americanexpress", Card: "amex", Schedule: on(8)},
		},
		Budgets: []Budget{{Category: "Groceries", Amount: 650}, {Category: "Eating out", Amount: 220}, {Category: "Gas", Amount: 160}, {Category: "Shopping", Amount: 200}},
		Goals: []Goal{
			{ID: "emergency", Name: "Emergency fund", Target: 20000, Date: dateOf(today.AddDate(1, 2, 0)), Shares: []GoalShare{{Account: "sav", Percent: 100}}},
			{ID: "trip", Name: "Trip to Japan", Target: 6000, Date: dateOf(today.AddDate(0, 9, 0)), Shares: []GoalShare{{Account: "brk", Percent: 40}}},
		},
	}
	for i := range p.Accounts {
		p.Accounts[i].Updated = ago(0)
	}
	// A year of balances, a week apart: money growing, what is owed paid down.
	week := map[string]float64{Checking: 9, Savings: 118, Investment: 46, Retirement: 210, Card: -3, Loan: -150, Home: 210, Car: -38}
	for i := range p.Accounts {
		a := &p.Accounts[i]
		for w := 52; w >= 1; w-- {
			wobble := float64((w*37+i*11)%9-4) * week[a.Kind] / 3
			a.History = append(a.History, Point{ago(7 * w), cents(a.Balance - float64(w)*week[a.Kind] + wobble)})
		}
	}
	held := map[string][]Holding{
		"k401": {{Symbol: "FXAIX", Name: "Fidelity 500 Index Fund", Shares: 160, Paid: 24100, Value: 33200}, {Symbol: "VXUS", Name: "Vanguard Total International Stock ETF", Shares: 220, Paid: 13300, Value: 15400}},
		"roth": {{Symbol: "VTI", Name: "Vanguard Total Stock Market ETF", Shares: 62, Paid: 13900, Value: 18140}, {Symbol: "BND", Name: "Vanguard Total Bond Market ETF", Shares: 52, Paid: 3920, Value: 3800}},
		"brk":  {{Symbol: "AAPL", Name: "Apple", Shares: 16, Paid: 2640, Value: 3760}, {Symbol: "VOO", Name: "Vanguard S&P 500 ETF", Shares: 9, Paid: 4050, Value: 5320}},
	}
	p.HoldingsRead = today.Add(7 * time.Hour).Format(time.RFC3339)
	for i := range p.Accounts {
		a := &p.Accounts[i]
		for _, h := range held[a.ID] {
			for w := 26; w >= 0; w-- {
				h.History = append(h.History, Point{ago(7 * w), cents(h.Value * (1 - float64(w)*0.006 + float64((w*31+i)%7-3)*0.004))})
			}
			a.Holdings = append(a.Holdings, h)
		}
	}
	for k, s := range []int{688, 694, 701, 699, 712, 724} {
		p.Scores = append(p.Scores, Score{ID: fmt.Sprintf("a%d", k), Who: "alex", On: ago(30*(5-k) + 3), Score: s, Kind: "fico"},
			Score{ID: fmt.Sprintf("j%d", k), Who: "jordan", On: ago(30*(5-k) + 3), Score: s + 31 - 4*k, Kind: "fico"})
	}
	return p
}

// demoLedger is the plan's household over the last year: every paycheck and
// bill on its day, and the groceries, meals and shops between them. The same
// day gives the same ledger.
func demoLedger(p Plan, now time.Time) []Transaction {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	from := today.AddDate(-1, 0, 0)
	var out []Transaction
	add := func(d time.Time, t Transaction) {
		t.ID, t.Date = fmt.Sprintf("demo%d", len(out)+1), dateOf(d)
		out = append(out, t)
	}
	for _, e := range p.People {
		for _, d := range e.Schedule.Dates(from, today) {
			add(d, Transaction{Account: "chk", Amount: e.Net, Payee: e.Name + "'s paycheck", Category: "Paycheck", Pay: e.ID})
		}
	}
	kinds := map[string]string{"subscriptions": "Subscriptions", "utilities": "Utilities", "car": "Car", "home": "Home"}
	for _, x := range p.Payments {
		for i, d := range x.Schedule.Dates(from, today) {
			t := Transaction{Account: "chk", Amount: -x.Amount, Payee: x.Name, Payment: x.ID, To: x.To}
			if x.Card != "" {
				t.To = x.Card
			}
			if t.To == "" {
				t.Category = kinds[x.Kind]
			}
			if x.Estimate {
				t.Amount = -cents(x.Amount + float64((i*17)%41-20))
			}
			add(d, t)
		}
	}
	// Seeded, so what is tried stays put: nothing secret hangs on it.
	r := rand.New(rand.NewPCG(7, 11)) // #nosec G404 -- made-up shopping, not a secret
	shops := []struct {
		payee, category, card string
		every                 int
		low, high             float64
	}{
		{"Trader Joe's", "Groceries", "amex", 8, 38, 92}, {"Costco", "Groceries", "visa", 15, 90, 210}, {"Kroger", "Groceries", "visa", 11, 24, 78},
		{"Chipotle", "Eating out", "amex", 9, 12, 31}, {"Starbucks", "Eating out", "amex", 6, 5, 13}, {"Olive Garden", "Eating out", "visa", 27, 42, 88},
		{"Shell", "Gas", "visa", 10, 34, 58}, {"Amazon", "Shopping", "visa", 12, 11, 94}, {"Target", "Shopping", "visa", 19, 18, 85},
		{"CVS", "Health", "visa", 24, 8, 36}, {"AMC Theatres", "Other", "amex", 38, 24, 47},
	}
	for d := from; !d.After(today); d = d.AddDate(0, 0, 1) {
		for _, s := range shops {
			if r.IntN(s.every) == 0 {
				add(d, Transaction{Account: s.card, Amount: -cents(s.low + r.Float64()*(s.high-s.low)), Payee: s.payee, Category: s.category})
			}
		}
	}
	return out
}
