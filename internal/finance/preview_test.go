package finance

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// The preview's example household (app/preview/finance.json): the
// screenshots and smoke checks run the Finances screen on it without the Go
// side. To update it after changing Project or the example:
//
//	go test ./internal/finance -run TestPreview -update
var update = flag.Bool("update", false, "rewrite app/preview/finance.json")

func example() Plan {
	p := household()
	p.Updated = "2026-10-30"
	p.Accounts = []Account{
		{ID: "chk", Name: "Chase Checking", Kind: Checking, Institution: "chase", Balance: 2512.40, Detail: "••4821", Updated: "2026-10-30"},
		{ID: "sav", Name: "BofA Savings", Kind: Savings, Institution: "bankofamerica", Balance: 6500, Rate: 3.2, Updated: "2026-10-30"},
		{ID: "brk", Name: "Robinhood", Kind: Investment, Institution: "robinhood", Balance: 8200, Updated: "2026-10-28"},
		{ID: "roth", Name: "Roth IRA", Kind: Retirement, Institution: "robinhood", Balance: 14600, Updated: "2026-10-28"},
		{ID: "k401", Name: "Fidelity 401(k)", Kind: Retirement, Institution: "fidelity", Balance: 38500, Updated: "2026-10-25"},
		{ID: "visa", Name: "Chase Freedom", Kind: Card, Institution: "chase", Balance: 1240.55, Pending: 84.10, Updated: "2026-10-30"},
		{ID: "amex", Name: "Amex Gold", Kind: Card, Institution: "americanexpress", Balance: 386.20, Updated: "2026-10-30"},
		{ID: "mortgage", Name: "Mortgage", Kind: Loan, Institution: "wellsfargo", Balance: 287400, Original: 320000},
		{ID: "carloan", Name: "Toyota Financial", Kind: Loan, Institution: "toyota", Balance: 11240, Original: 24000},
		{ID: "home", Name: "Home", Kind: Home, Institution: "zillow", Balance: 410000, Loan: "mortgage", Detail: "Bought May 2022"},
		{ID: "rav4", Name: "2022 Toyota RAV4", Kind: Car, Institution: "toyota", Balance: 18500, Loan: "carloan", Detail: "XLE, 31,400 miles", Bought: 32000, BoughtOn: "2022-03-15", Holds: "holds"},
	}
	// Thirteen weeks of balances typed in, so net worth has a line: money
	// growing a little each week, the cards and loans paid down.
	for i := range p.Accounts {
		a := &p.Accounts[i]
		if a.Kind == Home || a.Kind == Car {
			continue
		}
		step := map[string]float64{Checking: 37, Savings: 210, Investment: 64, Retirement: 180, Card: -23, Loan: -410}[a.Kind]
		for w := 13; w >= 1; w-- {
			wobble := float64((w*37+i*11)%9-4) * step / 6
			a.History = append(a.History, Point{dateOf(date("2026-10-30").AddDate(0, 0, -7*w)), cents(a.Balance - float64(w)*step + wobble)})
		}
	}
	// What Ghostfolio read for the investment accounts (Net worth ›
	// Investments): four weekly reads, the 401(k) with some cash besides,
	// NVDA with no logo of its own, BND below what went in.
	p.HoldingsRead = "2026-10-30T07:02:00Z"
	held := map[string][]Holding{
		"k401": {{Symbol: "VTI", Name: "Vanguard Total Stock Market ETF", Shares: 92.4, Paid: 18210, Value: 26420}, {Symbol: "VXUS", Name: "Vanguard Total International Stock ETF", Shares: 120, Paid: 6950, Value: 7380}, {Symbol: "FXAIX", Name: "Fidelity 500 Index Fund", Shares: 21.5, Paid: 3900, Value: 4400}},
		"roth": {{Symbol: "BND", Name: "Vanguard Total Bond Market ETF", Shares: 140, Paid: 10480, Value: 10150}, {Symbol: "VOO", Name: "Vanguard S&P 500 ETF", Shares: 8, Paid: 3620, Value: 4450}},
		"brk":  {{Symbol: "AAPL", Name: "Apple", Shares: 14, Paid: 2310, Value: 3290}, {Symbol: "AMZN", Name: "Amazon", Shares: 12, Paid: 1980, Value: 2610}, {Symbol: "GOOGL", Name: "Alphabet", Shares: 9, Paid: 1450, Value: 1660}, {Symbol: "NVDA", Name: "NVIDIA", Shares: 3, Paid: 400, Value: 640}},
	}
	for i := range p.Accounts {
		a := &p.Accounts[i]
		for _, h := range held[a.ID] {
			for w, f := range []float64{0.94, 0.97, 0.955, 1} {
				h.History = append(h.History, Point{dateOf(date("2026-10-30").AddDate(0, 0, -7*(3-w))), cents(h.Value * f)})
			}
			a.Holdings = append(a.Holdings, h)
		}
	}
	p.Payments = []Payment{
		{ID: "mortgagepay", Name: "Mortgage", Amount: 1845, Kind: "home", Institution: "wellsfargo", To: "mortgage", Schedule: Schedule{Every: Monthly, Start: "2026-01-01"}},
		{ID: "netflix", Name: "Netflix", Amount: 15.49, Kind: "subscriptions", Institution: "netflix", Schedule: Schedule{Every: Monthly, Start: "2026-01-03"}},
		{ID: "peloton", Name: "Peloton", Amount: 44, Kind: "subscriptions", Institution: "peloton", Schedule: Schedule{Every: Monthly, Start: "2026-01-05"}},
		{ID: "internet", Name: "Internet", Amount: 70, Kind: "utilities", Schedule: Schedule{Every: Monthly, Start: "2026-01-09"}},
		{ID: "amexpay", Name: "Amex Gold", Amount: 300, Kind: "cards", Institution: "americanexpress", Card: "amex", Schedule: Schedule{Every: Monthly, Start: "2026-01-09"}},
		{ID: "insurance", Name: "Car insurance", Amount: 168, Kind: "car", Schedule: Schedule{Every: Monthly, Start: "2026-01-12"}},
		{ID: "spotify", Name: "Spotify", Amount: 11.99, Kind: "subscriptions", Institution: "spotify", Schedule: Schedule{Every: Monthly, Start: "2026-01-14"}},
		{ID: "carpay", Name: "Car payment", Amount: 412, Kind: "car", Institution: "toyota", To: "carloan", Schedule: Schedule{Every: Monthly, Start: "2026-01-15"}},
		{ID: "electric", Name: "Electric", Amount: 140, Estimate: true, Kind: "utilities", Schedule: Schedule{Every: Monthly, Start: "2026-01-18"}},
		{ID: "visapay", Name: "Chase Freedom", Amount: 900, Kind: "cards", Institution: "chase", Card: "visa", Schedule: Schedule{Every: Monthly, Start: "2026-01-21"}},
		{ID: "phones", Name: "Verizon", Amount: 95, Kind: "utilities", Institution: "verizon", Schedule: Schedule{Every: Monthly, Start: "2026-01-22"}},
		{ID: "rothpay", Name: "Roth IRA", Amount: 250, Kind: "savings", Institution: "robinhood", To: "roth", Schedule: Schedule{Every: Monthly, Start: "2026-01-27"}},
		{ID: "hoa", Name: "HOA", Amount: 310, Kind: "home", Schedule: Schedule{Every: Monthly, Start: "2026-01-28"}},
		{ID: "water", Name: "Water and sewer", Amount: 120, Kind: "utilities", Schedule: Schedule{Every: Quarterly, Start: "2026-01-10"}},
		{ID: "food", Name: "Groceries and gas", Amount: 200, Kind: "spending", Schedule: Schedule{Every: Weekly, Start: "2026-10-31"}},
		{ID: "save", Name: "Savings", Amount: 200, Kind: "savings", Institution: "bankofamerica", To: "sav", Schedule: Schedule{Every: Biweekly, Start: "2026-11-06"}},
		// No logo picked: each shows the brand in its name, and the yearly one its day a year on.
		{ID: "amc", Name: "AMC A-List", Amount: 29.95, Kind: "subscriptions", Schedule: Schedule{Every: Monthly, Start: "2026-01-11"}},
		{ID: "lumora", Name: "Lumora Pro", Amount: 200, Kind: "subscriptions", Type: "software", Schedule: Schedule{Every: Yearly, Start: "2025-10-23"}},
	}
	// Budgets this month, from the ledger: Lumora Pro's $200 puts Subscriptions over.
	p.Budgets = []Budget{{Category: "Food", Amount: 600}, {Category: "Car", Amount: 300}, {Category: "Subscriptions", Amount: 150}}
	// Goals: an emergency fund, all of savings, on pace; a trip from a quarter of the brokerage, behind.
	p.Goals = []Goal{
		{ID: "emergency", Name: "Emergency fund", Target: 12000, Date: "2028-06-30", Shares: []GoalShare{{Account: "sav", Percent: 100}}},
		{ID: "japan", Name: "Japan trip", Target: 6000, Date: "2027-04-01", Shares: []GoalShare{{Account: "brk", Percent: 25}}},
	}
	return p
}

// paidEach is the example with both cards paid off in full with each
// paycheck, and no card payments of their own (app/preview/finance-cards.json).
func paidEach() Plan {
	p := example()
	for i := range p.Accounts {
		if a := &p.Accounts[i]; a.Kind == Card {
			a.PaidEach, a.Spend = true, map[string]float64{"visa": 450, "amex": 150}[a.ID]
		}
	}
	var keep []Payment
	for _, x := range p.Payments {
		if x.Card == "" {
			keep = append(keep, x)
		}
	}
	p.Payments = keep
	return p
}

// moneyInExample is the example household with a share of the mortgage,
// $900, sent by Sam (outside it) on the 3rd of each month into checking.
func moneyInExample() Plan {
	p := example()
	p.Payments = append(p.Payments, Payment{ID: "share", Name: "Mortgage share", Amount: 900, Kind: "home", Payer: "Sam", Schedule: Schedule{Every: Monthly, Start: "2026-01-03"}})
	return p
}

// exampleLedger is a week of what actually happened to the example
// household (app/preview/ledger.json): three planned payments paid (Verizon,
// Lumora Pro, the Roth IRA), groceries, gas, a paycheck, and Costco on the
// card the day the balances were typed in.
func exampleLedger() Ledger {
	return Ledger{Transactions: []Transaction{
		{ID: "t1", Date: "2026-10-22", Account: "chk", Amount: -95, Payee: "Verizon", Category: "Utilities", Payment: "phones"},
		{ID: "t2", Date: "2026-10-23", Account: "visa", Amount: -200, Payee: "Lumora Pro", Category: "Subscriptions", Payment: "lumora"},
		{ID: "t3", Date: "2026-10-24", Account: "chk", Amount: -63.75, Payee: "Trader Joe's", Category: "Groceries"},
		{ID: "t4", Date: "2026-10-26", Account: "chk", Amount: 2400, Payee: "Jordan's paycheck", Category: "Income"},
		{ID: "t5", Date: "2026-10-27", Account: "chk", Amount: -250, To: "roth", Payee: "Roth IRA", Payment: "rothpay"},
		{ID: "t6", Date: "2026-10-28", Account: "chk", Amount: -48.2, Payee: "Shell", Category: "Gas", Note: "Road trip", Tags: []string{"road trip"}},
		{ID: "t7", Date: "2026-10-30", Account: "visa", Amount: -86.1, Payee: "Costco", Category: "Groceries"},
	}}
}

func TestPreview(t *testing.T) {
	write := func(name string, v any) {
		t.Helper()
		got, _ := json.MarshalIndent(v, "", " ")
		got = append(got, '\n')
		file := filepath.Join("..", "..", "app", "preview", name)
		if *update {
			if err := os.WriteFile(file, got, 0o644); err != nil {
				t.Fatal(err)
			}
			return
		}
		want, _ := os.ReadFile(file)
		if !bytes.Equal(got, want) {
			t.Fatalf("%s is out of date: go test ./internal/finance -run TestPreview -update", file)
		}
	}
	ex, err := Clean(example())
	if err != nil {
		t.Fatal(err)
	}
	l, err := CleanLedger(exampleLedger(), ex)
	if err != nil {
		t.Fatal(err)
	}
	l.Rev = "r1"
	write("ledger.json", l)
	for name, plan := range map[string]Plan{"finance.json": example(), "finance-cards.json": paidEach(), "finance-moneyin.json": moneyInExample()} {
		p, err := Clean(plan)
		if err != nil {
			t.Fatal(err)
		}
		write(name, ProjectWith(p, l, date("2026-10-30"), 12))
	}
	demo, err := Demonstrate(Plan{}, Ledger{}, date("2026-10-30"))
	if err != nil {
		t.Fatal(err)
	}
	write("demo.json", demo)
	// The first day: a checking account typed in, and nothing else.
	first, err := Clean(Plan{Accounts: []Account{{ID: "chk", Name: "Chase Checking", Kind: Checking, Balance: 2512.40}}})
	if err != nil {
		t.Fatal(err)
	}
	write("finance-first.json", ProjectWith(first, Ledger{}, date("2026-10-30"), 12))
}
