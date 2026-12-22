package finance

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	p, err := Clean(Plan{
		Accounts: []Account{{Name: " Checking ", Kind: Checking}, {Name: "Checking", Kind: Savings}},
		People:   []Earner{{Name: "Alex", Schedule: Schedule{Every: Monthly, Start: "2026-01-01"}}},
		Payments: []Payment{{Name: "Rent!", Schedule: Schedule{Every: Monthly, Start: "2026-01-01"}, From: "checking"}},
		Cushion:  -5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Accounts[0].ID != "checking" || p.Accounts[0].Name != "Checking" || p.Accounts[1].ID != "checking-2" || p.People[0].ID != "alex" || p.Payments[0].ID != "rent" || p.Cushion != 0 {
		t.Fatalf("cleaned: %+v", p)
	}
	ok := Schedule{Every: Monthly, Start: "2026-01-01"}
	for want, bad := range map[string]Plan{
		"no name":            {Accounts: []Account{{Kind: Checking}}},
		"unknown kind":       {Accounts: []Account{{Name: "A", Kind: "piggy"}}},
		"is not a loan":      {Accounts: []Account{{ID: "a", Name: "A", Kind: Checking}, {Name: "Car", Kind: Car, Loan: "a"}}},
		"gets paid has no":   {People: []Earner{{Schedule: ok}}},
		"unknown schedule":   {People: []Earner{{Name: "A", Schedule: Schedule{Every: "fortnight", Start: "2026-01-01"}}}},
		"no start date":      {Payments: []Payment{{Name: "A", Schedule: Schedule{Every: Monthly}}}},
		"second day":         {Payments: []Payment{{Name: "A", Schedule: Schedule{Every: TwiceMonth, Start: "2026-01-01"}}}},
		"not the first":      {Payments: []Payment{{Name: "A", Schedule: Schedule{Every: TwiceMonth, Start: "2026-01-15", Day2: 15}}}},
		"ends before it":     {Payments: []Payment{{Name: "A", Schedule: Schedule{Every: Monthly, Start: "2026-03-01", Until: "2026-02-01"}}}},
		"no end date":        {Payments: []Payment{{Name: "A", Schedule: Schedule{Every: Monthly, Start: "2026-03-01", Until: "March"}}}},
		"cannot pay itself":  {Accounts: []Account{{ID: "c", Name: "C", Kind: Card}}, Payments: []Payment{{Name: "A", Schedule: ok, From: "c", Card: "c"}}},
		"a payment has no":   {Payments: []Payment{{Schedule: ok}}},
		`no account "x"`:     {Payments: []Payment{{Name: "A", Schedule: ok, To: "x"}}},
		"'s 401(k): no acco": {People: []Earner{{Name: "A", Schedule: ok, Deductions: []Deduction{{Name: "401(k)", Account: "x"}}}}},
	} {
		if _, err := Clean(bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestCleanSettings(t *testing.T) {
	p, err := Clean(Plan{Currency: " eur ", Holidays: UK})
	if err != nil || p.Currency != "EUR" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := Clean(Plan{Currency: "euro"}); err == nil {
		t.Fatal("a currency that is not a code")
	}
	if _, err := Clean(Plan{Holidays: "mars"}); err == nil {
		t.Fatal("an unknown calendar")
	}
}

// Rules ("Always do this for <payee>"): a payee's name as it comes in, and the name and
// category to give it. Kept trimmed, each name once (the newer replaces the older, whatever its capitals); one with no
// name to match, or nothing to do, is refused; a plan from before rules still reads.
func TestRulesAreCleaned(t *testing.T) {
	p := household()
	p.Rules = []Rule{
		{Match: "  Truly Nolen 80 ", Payee: " Truly Nolen ", Category: "Home"},
		{Match: "GAMESTOP", Category: "Gaming"},
		{Match: "truly nolen 80", Payee: "Truly Nolen", Category: "Repairs"},
	}
	got, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rules) != 2 || got.Rules[0] != (Rule{Match: "GAMESTOP", Category: "Gaming"}) || got.Rules[1] != (Rule{Match: "truly nolen 80", Payee: "Truly Nolen", Category: "Repairs"}) {
		t.Errorf("rules: %+v", got.Rules)
	}
	for _, bad := range []Rule{{Match: " ", Payee: "X"}, {Match: "Store"}, {Match: strings.Repeat("a", 101), Payee: "A"}} {
		p.Rules = []Rule{bad}
		if _, err := Clean(p); err == nil {
			t.Errorf("kept %+v", bad)
		}
	}
	var old Plan
	if err := json.Unmarshal([]byte(`{"people":[],"accounts":[],"payments":[]}`), &old); err != nil || old.Rules != nil {
		t.Fatalf("a plan from before: %v %+v", err, old.Rules)
	}
	if data, _ := json.Marshal(old); strings.Contains(string(data), "rules") {
		t.Errorf("an old plan writes rules: %s", data)
	}
}

// A rule can match every payee starting with its words (Truly Nolen for Truly Nolen 80, 81 and 112): an exact rule and
// a "starts with" rule of the same words are two rules; two of the same kind, the newer wins.
func TestRulesStartingWith(t *testing.T) {
	p := household()
	p.Rules = []Rule{
		{Match: "Pine Pest", Prefix: true, Category: "Home"},
		{Match: "Pine Pest", Payee: "Pine"},
		{Match: "pine pest", Prefix: true, Category: "Repairs"},
	}
	got, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rules) != 2 || got.Rules[0] != (Rule{Match: "Pine Pest", Payee: "Pine"}) || got.Rules[1] != (Rule{Match: "pine pest", Prefix: true, Category: "Repairs"}) {
		t.Errorf("rules: %+v", got.Rules)
	}
}

// A rule can be for some amounts or one account, or add a tag. Those are kept apart from the plain ones, whichever list
// they came in; one for an account that is gone goes with it, and is never widened to every account.
func TestNarrowRulesAreKeptApart(t *testing.T) {
	p := household()
	acct := p.Accounts[0].ID
	gas := Rule{Match: "Costco", Category: "Gas", Min: 30, Max: 60}
	p.Rules = []Rule{{Match: "Costco", Category: "Groceries"}, gas, {Match: "Costco", Category: "Gifts", Account: "gone"}}
	p.NarrowRules = []Rule{{Match: "Costco", Category: "Pets", Account: acct}, {Match: "Clinic", Tag: " HSA "}, {Match: "COSTCO", Category: "Fuel", Min: 30, Max: 60}}
	got, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Rule{{Match: "Costco", Category: "Groceries"}}; !slices.Equal(got.Rules, want) {
		t.Errorf("plain: %+v", got.Rules)
	}
	want := []Rule{{Match: "Costco", Category: "Pets", Account: acct}, {Match: "Clinic", Tag: "hsa"}, {Match: "COSTCO", Category: "Fuel", Min: 30, Max: 60}}
	if !slices.Equal(got.NarrowRules, want) {
		t.Errorf("narrow: %+v", got.NarrowRules)
	}
	for _, bad := range []Rule{{Match: "A", Min: 5, Max: 2, Tag: "x"}, {Match: "A", Min: -1, Tag: "x"}, {Match: "A", Min: 5}} {
		p.Rules, p.NarrowRules = nil, []Rule{bad}
		if _, err := Clean(p); err == nil {
			t.Errorf("kept %+v", bad)
		}
	}
}

// The narrowest rule for a transaction wins, money in or out, its ends included; insights.mjs holds the screen to the same.
func TestRuleFor(t *testing.T) {
	rules := []Rule{
		{Match: "Costco", Category: "Groceries"},
		{Match: "Costco", Category: "Gas", Min: 30, Max: 60},
		{Match: "Costco", Category: "Card gas", Min: 30, Max: 60, Account: "amex"},
		{Match: "Costco", Prefix: true, Category: "Any"},
		{Match: "Costco Travel", Prefix: true, Category: "Travel"},
		{Match: "Rent", Category: "Big", Min: 1000},
	}
	for _, c := range []struct {
		payee, account string
		amount         float64
		want           string
	}{
		{"COSTCO", "chk", -12, "Groceries"}, {"Costco", "chk", -30, "Gas"}, {"Costco", "chk", 60, "Gas"}, {"Costco", "chk", -60.01, "Groceries"},
		{"Costco", "amex", -45, "Card gas"}, {"Costco 114", "amex", -45, "Any"}, {"Costco Travel 9", "chk", -900, "Travel"}, {"Costcode", "chk", -45, ""},
		{"Rent", "chk", -999.99, ""}, {"Rent", "chk", -2000, "Big"}, {"", "chk", -45, ""},
	} {
		got := ""
		if r := RuleFor(rules, c.payee, c.amount, c.account); r != nil {
			got = r.Category
		}
		if got != c.want {
			t.Errorf("%s %v on %s: %q, not %q", c.payee, c.amount, c.account, got, c.want)
		}
	}
}
