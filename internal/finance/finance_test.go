package finance

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func date(s string) time.Time {
	d, err := day(s, time.UTC)
	if err != nil {
		panic(err)
	}
	return d
}

// household is two earners, a checking account, a card, savings, a 401(k), and a car loan.
func household() Plan {
	return Plan{
		Cushion: 500,
		People: []Earner{
			{ID: "alex", Name: "Alex", Net: 2150, Schedule: Schedule{Every: Biweekly, Start: "2026-11-06"}, Gross: 3050,
				Deductions: []Deduction{{Name: "401(k)", Amount: 183, Account: "k401"}, {Name: "Medical", Amount: 118}}},
			{ID: "jordan", Name: "Jordan", Net: 2400, Schedule: Schedule{Every: Monthly, Start: "2026-01-26"}},
		},
		Accounts: []Account{
			{ID: "chk", Name: "Chase Checking", Kind: Checking, Balance: 2512.40},
			{ID: "sav", Name: "Savings", Kind: Savings, Balance: 6500, Rate: 3.2},
			{ID: "visa", Name: "Chase Freedom", Kind: Card, Balance: 1240.55, Pending: 84.10},
			{ID: "k401", Name: "401(k)", Kind: Retirement, Balance: 38500},
			{ID: "carloan", Name: "Car loan", Kind: Loan, Balance: 11240, Original: 24000},
			{ID: "rav4", Name: "RAV4", Kind: Car, Balance: 18500, Loan: "carloan"},
		},
		Payments: []Payment{
			{ID: "mortgage", Name: "Mortgage", Amount: 1845, Schedule: Schedule{Every: Monthly, Start: "2026-01-01"}},
			{ID: "food", Name: "Groceries", Amount: 200, Schedule: Schedule{Every: Weekly, Start: "2026-10-31"}},
			{ID: "save", Name: "Savings", Amount: 200, To: "sav", Schedule: Schedule{Every: Biweekly, Start: "2026-11-06"}},
			{ID: "visapay", Name: "Chase Freedom", Amount: 900, Card: "visa", Schedule: Schedule{Every: Monthly, Start: "2026-01-21"}},
			{ID: "car", Name: "Car payment", Amount: 412, To: "carloan", Schedule: Schedule{Every: Monthly, Start: "2026-01-15"}},
		},
	}
}

// Each balance typed in is kept by its day, the last of a day in place of
// the earlier; net worth is read from them day by day.
func TestHistory(t *testing.T) {
	p := Plan{Accounts: []Account{
		{ID: "chk", Name: "Checking", Kind: Checking, Balance: 1000, Updated: "2026-10-01"},
		{ID: "visa", Name: "Visa", Kind: Card, Balance: 200, Pending: 50, Updated: "2026-10-01"},
	}}
	p, _ = Clean(p)
	p.Accounts[0].Balance, p.Accounts[0].Updated = 1500, "2026-10-03"
	p, _ = Clean(p)
	p.Accounts[0].Balance = 1400 // typed again that day
	p.Accounts[0].History = append(p.Accounts[0].History, Point{"2026-09-28", 900})
	p, _ = Clean(p)
	if h := p.Accounts[0].History; len(h) != 3 || h[0] != (Point{"2026-09-28", 900}) || h[1] != (Point{"2026-10-01", 1000}) || h[2] != (Point{"2026-10-03", 1400}) {
		t.Fatalf("checking: %+v", h)
	}
	if h := p.Accounts[1].History; len(h) != 1 || h[0].Amount != 250 {
		t.Fatalf("the card owes its pending too: %+v", h)
	}
	// Before Oct 1 the card owes what it first did; Oct 3 checking's new balance.
	w := Project(p, date("2026-10-04"), 1).Worth
	want := []Point{{"2026-09-28", 650}, {"2026-09-29", 650}, {"2026-09-30", 650}, {"2026-10-01", 750}, {"2026-10-02", 750}, {"2026-10-03", 1150}, {"2026-10-04", 1150}}
	if len(w) != len(want) {
		t.Fatalf("worth: %+v", w)
	}
	for i := range want {
		if w[i] != want[i] {
			t.Fatalf("worth: %+v", w)
		}
	}
	// An account with nothing kept counts at its balance throughout.
	p.Accounts = append(p.Accounts, Account{ID: "car", Name: "Car", Kind: Car, Balance: 10000})
	if w := Project(p, date("2026-10-04"), 1).Worth; w[0].Amount != 10650 || w[len(w)-1].Amount != 11150 {
		t.Fatalf("with the car: %+v", w)
	}
	// Nothing kept: no line.
	if w := Project(household(), date("2026-10-04"), 1).Worth; len(w) != 0 {
		t.Fatalf("no history: %+v", w)
	}
	// No more than ten years.
	a := Account{Name: "A", Kind: Savings, Balance: 1, Updated: "2026-10-01"}
	for i := 0; i < keptDays+5; i++ {
		a.History = append(a.History, Point{dateOf(date("2010-01-01").AddDate(0, 0, i)), 1})
	}
	a.record()
	if len(a.History) != keptDays || a.History[len(a.History)-1].Date != "2026-10-01" {
		t.Fatalf("%d kept, last %+v", len(a.History), a.History[len(a.History)-1])
	}
}

// Collectibles (cards, jewelry) are a kind of their own: owned, not owed, and not savings.
func TestCollectibles(t *testing.T) {
	p, err := Clean(Plan{Accounts: []Account{{Name: "Trading cards", Kind: Collectible, Balance: 2400}}})
	if err != nil {
		t.Fatal(err)
	}
	if a := p.Accounts[0]; a.ID != "trading-cards" || a.Kind != Collectible || a.Balance != 2400 {
		t.Fatalf("cleaned: %+v", a)
	}
	if Owed(Collectible) || Saving(Collectible) {
		t.Error("collectibles are owed or counted as saving")
	}
}

// A subscription's type is optional: a file from before it loads and
// cleans with none, one typed in is kept in lower case, and one this
// version does not know is kept as it is.
func TestPaymentType(t *testing.T) {
	path := Path(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"payments":[{"id":"netflix","name":"Netflix","amount":15.49,"kind":"subscriptions","schedule":{"every":"month","start":"2026-01-03"}}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if p, err = Clean(p); err != nil || p.Payments[0].Type != "" {
		t.Fatalf("a file from before types: type %q, %v", p.Payments[0].Type, err)
	}
	p.Payments[0].Type = " Streaming "
	p.Payments = append(p.Payments, Payment{Name: "Later", Amount: 1, Type: "pets", Schedule: Schedule{Every: Monthly, Start: "2026-01-01"}})
	if p, err = Clean(p); err != nil {
		t.Fatal(err)
	}
	if p.Payments[0].Type != "streaming" || p.Payments[1].Type != "pets" {
		t.Errorf("types after Clean: %q, %q", p.Payments[0].Type, p.Payments[1].Type)
	}
	data, _ := json.Marshal(Payment{Name: "Plain", Amount: 1})
	if strings.Contains(string(data), "type") {
		t.Errorf("a payment with no type writes one: %s", data)
	}
}

// With each paycheck and no one named is every payday into checking,
// whoever is paid: Alex's every other Friday and Jordan's on the 26th
// (Thanksgiving's paid the 25th), in order; a check into savings is none.
func TestWithEveryPaycheck(t *testing.T) {
	p := household()
	p.People = append(p.People, Earner{ID: "sam", Name: "Sam", Net: 640, Account: "sav", Schedule: Schedule{Every: Monthly, Start: "2026-01-10"}})
	p.Payments = []Payment{{ID: "roth", Name: "Roth", Amount: 500, To: "sav", Schedule: Schedule{Every: Paycheck}}}
	p, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range p.Dates(p.Payments[0].Schedule, date("2026-10-31"), date("2026-12-10")) {
		got = append(got, dateOf(d))
	}
	if strings.Join(got, " ") != "2026-11-06 2026-11-20 2026-11-25 2026-12-04" {
		t.Errorf("with each paycheck on %v", got)
	}
}

// A card paid off in full with each paycheck: its whole balance on each
// payday into checking (today's on the first, then what went on it since,
// at Spend), with no interest, in each period's payments; the plan keeps
// no payment for it, an older file loads without it, and a payment that
// pays the same card off is refused.
func TestCardPaidEachPaycheck(t *testing.T) {
	p := household()
	p.Payments = p.Payments[:3] // no card payment of its own
	p.Accounts[2].PaidEach, p.Accounts[2].Spend, p.Accounts[2].Rate = true, 400, 24
	p.Accounts[1].PaidEach = true // not a card: dropped
	p, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	if p.Accounts[1].PaidEach {
		t.Error("savings kept paid off with each paycheck")
	}
	v := Project(p, date("2026-10-31"), 4)
	if len(v.Plan.Payments) != 3 {
		t.Fatalf("the plan gained a payment: %d", len(v.Plan.Payments))
	}
	paid := map[string]float64{}
	for _, per := range v.Periods {
		for _, r := range per.Rows {
			if r.Payment == CardID("visa") {
				paid[r.Date] = r.Amount
				if per.Out < r.Amount {
					t.Errorf("%s: the payoff is not in what the period pays (%v)", r.Date, per.Out)
				}
			}
		}
	}
	for d, want := range map[string]float64{"2026-11-06": 1324.65, "2026-11-20": 400, "2026-11-25": 400} {
		if got := paid[d]; math.Abs(got-want) > 0.01 {
			t.Errorf("paid off on %s: %v, want %v (all %v)", d, got, want, paid)
		}
	}
	if v.Next[CardID("visa")] != "2026-11-06" {
		t.Errorf("next payoff %q", v.Next[CardID("visa")])
	}
	bad := household()
	bad.Accounts[2].PaidEach = true
	if _, err := Clean(bad); err == nil || !strings.Contains(err.Error(), "paid off with each paycheck already") {
		t.Errorf("a card paid off twice over: %v", err)
	}
	data, _ := json.Marshal(Account{Name: "Plain", Kind: Card})
	if strings.Contains(string(data), "paidEach") || strings.Contains(string(data), "spend") {
		t.Errorf("an account written with the new fields unset: %s", data)
	}
	var old Plan
	if err := json.Unmarshal([]byte(`{"accounts":[{"id":"visa","name":"Visa","kind":"card","balance":10}]}`), &old); err != nil || old.Accounts[0].PaidEach || old.Accounts[0].Spend != 0 {
		t.Errorf("an older file: %+v, %v", old.Accounts, err)
	}
}

// Pending charges are the bank's alone: an account with no bank keeps none, and one that can't be read is refused.
func TestCleanUnposted(t *testing.T) {
	with := func(bank string, u ...Unposted) Plan {
		return Plan{Accounts: []Account{{Name: "Card", Kind: Card, SimpleFIN: bank, Unposted: u}}}
	}
	ok := Unposted{Date: "2026-06-14", Amount: -5, Payee: "Kiosk"}
	if p, err := Clean(with("B", ok)); err != nil || len(p.Accounts[0].Unposted) != 1 {
		t.Errorf("%+v %v", p.Accounts, err)
	}
	if p, err := Clean(with("", ok)); err != nil || p.Accounts[0].Unposted != nil {
		t.Errorf("no bank: %+v %v", p.Accounts, err)
	}
	many := make([]Unposted, maxUnposted+1)
	for i := range many {
		many[i] = ok
	}
	for name, bad := range map[string][]Unposted{"no day": {{Amount: -5}}, "nothing": {{Date: "2026-06-14"}}, "too many": many} {
		if _, err := Clean(with("B", bad...)); err == nil {
			t.Errorf("%s was kept", name)
		}
	}
}
