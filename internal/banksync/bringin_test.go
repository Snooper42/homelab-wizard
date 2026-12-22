package banksync

import (
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

func bankRead(rows ...simplefin.Transaction) simplefin.Read {
	return simplefin.Read{Accounts: []simplefin.Account{{ID: "B-CHK", Transactions: rows}}}
}

// What is in already, each way it can be, is never brought in twice.
func TestBringInNeverTwice(t *testing.T) {
	row := func(id, day string, amount float64, payee string) simplefin.Transaction {
		return simplefin.Transaction{ID: id, Date: day, Amount: amount, Payee: payee}
	}
	tx := func(day string, amount float64, payee string) finance.Transaction {
		return finance.Transaction{ID: "a", Account: "chk", Date: day, Amount: amount, Payee: payee}
	}
	// old is one the bank gave before, so reads start 5 days ahead of it.
	old := finance.Transaction{ID: "old", Account: "chk", Date: "2026-06-10", Amount: -1, Payee: "Old", Bank: "old"}
	with := func(q finance.Transaction, f func(*finance.Transaction)) finance.Transaction { f(&q); return q }
	for _, c := range []struct {
		name           string
		have           []finance.Transaction
		rows           []simplefin.Transaction
		added, matched int
	}{
		{"by its ID, renamed and moved a day since", []finance.Transaction{with(tx("2026-06-09", -5, "HOA"), func(q *finance.Transaction) { q.Bank = "t1" })},
			[]simplefin.Transaction{row("t1", "2026-06-10", -5, "SUNSET PALMS EAS")}, 0, 0},
		{"from a file, the same day", []finance.Transaction{tx("2026-06-10", -5, "Corner Bakery")},
			[]simplefin.Transaction{row("t1", "2026-06-10", -5, "CORNER BAKERY 0042")}, 0, 1},
		{"two alike on one day, one in", []finance.Transaction{tx("2026-06-10", -5, "Corner Bakery")},
			[]simplefin.Transaction{row("t1", "2026-06-10", -5, "Corner Bakery"), row("t2", "2026-06-10", -5, "Corner Bakery")}, 1, 1},
		{"typed when bought, posted 3 days later", []finance.Transaction{old, tx("2026-06-09", -5, "Corner Bakery")},
			[]simplefin.Transaction{row("t1", "2026-06-12", -5, "Corner Bakery")}, 0, 1},
		{"typed 8 days before: another visit", []finance.Transaction{old, tx("2026-06-06", -5, "Corner Bakery")},
			[]simplefin.Transaction{row("t1", "2026-06-14", -5, "Corner Bakery")}, 1, 0},
		{"another amount", []finance.Transaction{tx("2026-06-10", -5, "Corner Bakery")},
			[]simplefin.Transaction{row("t1", "2026-06-10", -5.01, "Corner Bakery")}, 1, 0},
		{"another payee", []finance.Transaction{tx("2026-06-10", -5, "Shell")},
			[]simplefin.Transaction{row("t1", "2026-06-10", -5, "Corner Bakery")}, 1, 0},
		{"another account", []finance.Transaction{with(tx("2026-06-10", -5, "Corner Bakery"), func(q *finance.Transaction) { q.Account = "sav" })},
			[]simplefin.Transaction{row("t1", "2026-06-10", -5, "Corner Bakery")}, 1, 0},
		{"renamed, the bank's words in its note", []finance.Transaction{with(tx("2026-06-10", -5, "Breakfast"), func(q *finance.Transaction) { q.Note = "CORNER BAKERY 0042" })},
			[]simplefin.Transaction{row("t1", "2026-06-10", -5, "CORNER BAKERY 0042")}, 0, 1},
		{"the arriving half of a transfer", []finance.Transaction{{ID: "m", Account: "sav", To: "chk", Date: "2026-06-10", Amount: -200}},
			[]simplefin.Transaction{row("t1", "2026-06-12", 200, "TRANSFER FROM SAVINGS")}, 0, 1},
		{"pending, or of nothing", nil,
			[]simplefin.Transaction{{ID: "p", Date: "2026-06-10", Amount: -5, Payee: "Shell", Pending: true}, row("z", "2026-06-10", 0, "Fee")}, 0, 0},
		{"older than the 5 days read again", []finance.Transaction{old},
			[]simplefin.Transaction{row("t0", "2026-06-04", -7, "Shell"), row("t1", "2026-06-05", -8, "Shell")}, 1, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, l, res := bringIn(plan(), finance.Ledger{Transactions: c.have}, bankRead(c.rows...), func(string) bool { return true }, map[string]string{}, noon)
			if res.Added != c.added || res.Matched != c.matched {
				t.Fatalf("%+v, want %d added and %d matched\n%+v", res, c.added, c.matched, l.Transactions)
			}
			// The same read again brings in nothing at all.
			if _, _, again := bringIn(plan(), l, bankRead(c.rows...), func(string) bool { return true }, map[string]string{}, noon); again.Added+again.Matched != 0 {
				t.Errorf("read again: %+v", again)
			}
		})
	}
}

// A new transaction takes its rule's name and category, else the category
// its payee had last; a payee renamed by hand comes in by that name.
func TestBringInNamesAndCategories(t *testing.T) {
	p := plan()
	p.Rules = []finance.Rule{{Match: "Truly Nolen", Prefix: true, Payee: "Pest control", Category: "home"}}
	p.NarrowRules = []finance.Rule{{Match: "Costco", Category: "home", Tag: "car", Min: 30, Max: 60, Account: "chk"}}
	have := []finance.Transaction{
		{ID: "1", Account: "chk", Date: "2026-05-01", Amount: -3, Payee: "Corner Bakery", Category: "food", Institution: "bakery"},
		{ID: "2", Account: "chk", Date: "2026-05-02", Amount: -4, Payee: "HOA", Note: "SUNSET PALMS EAS 0099 WEB PMT"},
	}
	_, l, _ := bringIn(p, finance.Ledger{Transactions: have}, bankRead(
		simplefin.Transaction{ID: "a", Date: "2026-06-10", Amount: -60, Payee: "TRULY NOLEN 80"},
		simplefin.Transaction{ID: "b", Date: "2026-06-10", Amount: -6, Payee: "CORNER BAKERY 0042"},
		simplefin.Transaction{ID: "c", Date: "2026-06-10", Amount: -90, Payee: "SUNSET PALMS EAS 0101 WEB PMT"},
		simplefin.Transaction{ID: "d", Date: "2026-06-10", Amount: -45, Payee: "COSTCO"},
		simplefin.Transaction{ID: "e", Date: "2026-06-11", Amount: -145, Payee: "COSTCO"},
	), func(string) bool { return true }, map[string]string{}, noon)
	got := map[string]finance.Transaction{}
	for _, q := range l.Transactions {
		got[q.Bank] = q
	}
	if q := got["a"]; q.Payee != "Pest control" || q.Category != "home" {
		t.Errorf("a rule's: %+v", q)
	}
	if q := got["b"]; q.Payee != "Corner Bakery" || q.Category != "food" || q.Institution != "bakery" {
		t.Errorf("as last time: %+v", q)
	}
	if q := got["d"]; q.Category != "home" || len(q.Tags) != 1 || q.Tags[0] != "car" {
		t.Errorf("a rule for the amount: %+v", q)
	}
	if q := got["e"]; q.Category == "home" || len(q.Tags) != 0 {
		t.Errorf("outside the amounts: %+v", q)
	}
	if q := got["c"]; q.Payee != "HOA" {
		t.Errorf("renamed by hand: %+v", q)
	}
}

// One that pays a planned payment is linked to it, and only when it is
// plainly that one.
func TestBringInLinksPlannedPayments(t *testing.T) {
	monthly := func(day string) finance.Schedule { return finance.Schedule{Every: finance.Monthly, Start: day} }
	p := plan()
	p.Payments = []finance.Payment{
		{ID: "water", Name: "City Water", Amount: 80, Kind: "utilities", Schedule: monthly("2026-06-20")},
		{ID: "rent", Name: "Mortgage", Amount: 1845, Schedule: monthly("2026-06-16")},
		{ID: "one", Name: "Gym", Amount: 25, Schedule: monthly("2026-06-16")},
		{ID: "two", Name: "Music", Amount: 25, Schedule: monthly("2026-06-16")},
		{ID: "jamie", Name: "Share", Payer: "Jamie", Amount: 500, Schedule: monthly("2026-06-16")},
	}
	_, l, _ := bringIn(p, finance.Ledger{}, bankRead(
		simplefin.Transaction{ID: "near", Date: "2026-06-16", Amount: -95, Payee: "CITY WATER"},
		simplefin.Transaction{ID: "exact", Date: "2026-06-16", Amount: -1845, Payee: "BIG LENDER"},
		simplefin.Transaction{ID: "either", Date: "2026-06-16", Amount: -25, Payee: "Somewhere"},
		simplefin.Transaction{ID: "in", Date: "2026-06-16", Amount: 500, Payee: "JAMIE"},
		simplefin.Transaction{ID: "again", Date: "2026-06-16", Amount: -1845, Payee: "BIG LENDER"},
	), func(string) bool { return true }, map[string]string{}, noon)
	want := map[string]string{"near": "water", "exact": "rent", "either": "", "in": "jamie", "again": ""}
	for _, q := range l.Transactions {
		if q.Payment != want[q.Bank] {
			t.Errorf("%s is linked to %q, want %q", q.Bank, q.Payment, want[q.Bank])
		}
	}
}

// The bank's balance is taken only when it is newer, in the account's
// currency, and nothing better keeps it.
func TestTakeBalance(t *testing.T) {
	b := simplefin.Account{ID: "B-CHK", Balance: -40, BalanceDate: "2026-06-14"}
	for name, c := range map[string]struct {
		a    finance.Account
		want float64
	}{
		"an overdrawn checking":      {finance.Account{Kind: finance.Checking, Balance: 7, Updated: "2026-06-13"}, -40},
		"a card owes it":             {finance.Account{Kind: finance.Card, Balance: 7, Updated: "2026-06-13"}, 40},
		"typed that day":             {finance.Account{Kind: finance.Checking, Balance: 7, Updated: "2026-06-14"}, 7},
		"a loan read from papers":    {finance.Account{Kind: finance.Loan, Balance: 7, FirstDue: "2025-01-01"}, 7},
		"one Ghostfolio's prices do": {finance.Account{Kind: finance.Savings, Balance: 7, Holdings: []finance.Holding{{}}}, 7},
	} {
		if took := takeBalance(&c.a, b); c.a.Balance != c.want || took != (c.want != 7) {
			t.Errorf("%s: %v, took %v", name, c.a.Balance, took)
		}
	}
	p := plan()
	r := bankRead(simplefin.Transaction{ID: "a", Date: "2026-06-10", Amount: -5, Payee: "Shell"})
	r.Accounts[0].Currency, r.Accounts[0].Balance, r.Accounts[0].BalanceDate = "EUR", 9, "2026-06-14"
	if _, _, res := bringIn(p, finance.Ledger{}, r, func(string) bool { return true }, map[string]string{}, noon); res.Added+res.Balances != 0 {
		t.Errorf("another currency came in: %+v", res)
	}
	if p.Accounts[0].Balance != 100 {
		t.Error("the plan passed in was changed")
	}
}

// What is pending shows on the account and is owed on a card, is never in the ledger, and is gone once it posts,
// whatever its amount or ID is by then.
func TestPendingChargesComeAndPost(t *testing.T) {
	p := plan()
	p.Accounts[1].SimpleFIN = "B-CARD"
	typed := finance.Transaction{ID: "typed", Account: "card", Date: "2026-06-13", Amount: -12, Payee: "Lunch"}
	pend := func(id, day string, amount float64, payee string) simplefin.Transaction {
		return simplefin.Transaction{ID: id, Date: day, Amount: amount, Payee: payee, Pending: true}
	}
	card := simplefin.Account{ID: "B-CARD", Balance: -100, BalanceDate: "2026-06-14", Pending: []simplefin.Transaction{
		pend("p1", "2026-06-12", -40, "SHELL OIL 0042"), pend("p2", "2026-06-14", -12, "CAFE"), pend("p3", "2026-06-14", 15, "REFUND"), pend("p4", "2026-06-14", 0, "HOLD")}}
	all := func(string) bool { return true }
	seen := map[string]string{}
	p, l, res := bringIn(p, finance.Ledger{Transactions: []finance.Transaction{typed}}, simplefin.Read{Accounts: []simplefin.Account{card}}, all, seen, noon)
	a := p.Accounts[1]
	if len(l.Transactions) != 1 || res.Added != 0 || res.Pending != 1 {
		t.Fatalf("pending got into the ledger: %+v %+v", l.Transactions, res)
	}
	// The one typed in already isn't said twice; the refund takes from what is owed.
	if len(a.Unposted) != 2 || a.Unposted[0].Amount != 15 || a.Unposted[1].Payee != "Shell" || a.Pending != 25 || a.Owed() != 125 {
		t.Fatalf("%+v pending %v", a.Unposted, a.Pending)
	}
	if clean, err := finance.Clean(p); err != nil || len(clean.Accounts[1].Unposted) != 2 {
		t.Errorf("a save loses them: %v", err)
	}

	// The same read again that day changes nothing, so nothing is saved.
	if _, _, res := bringIn(p, l, simplefin.Read{Accounts: []simplefin.Account{card}}, all, seen, noon); res.Pending+res.Balances+res.Added != 0 {
		t.Errorf("again: %+v", res)
	}

	// Posted for more (a tip, a full tank), with another ID: once in the ledger, no longer pending.
	card.Balance, card.BalanceDate, card.Pending = -146, "2026-06-15", nil
	card.Transactions = []simplefin.Transaction{{ID: "t9", Date: "2026-06-15", Amount: -46, Payee: "SHELL OIL 0042"}}
	p, l, res = bringIn(p, l, simplefin.Read{Accounts: []simplefin.Account{card}}, all, seen, noon.AddDate(0, 0, 1))
	if a = p.Accounts[1]; res.Added != 1 || len(l.Transactions) != 2 || len(a.Unposted) != 0 || a.Pending != 0 || a.Owed() != 146 {
		t.Errorf("posted: %+v, %+v pending %v", res, a.Unposted, a.Pending)
	}

	// Typed in since the bank's day: what was typed as pending stays, and checking's own balance is never touched by it.
	p.Accounts[1].Updated, p.Accounts[1].Pending = "2026-06-20", 7
	card.Pending = []simplefin.Transaction{pend("p5", "2026-06-15", -9, "KIOSK")}
	p.Accounts[0].Updated = "2026-06-20"
	was := p.Accounts[0].Balance
	chk := simplefin.Account{ID: "B-CHK", Balance: 5, BalanceDate: "2026-06-15", Pending: []simplefin.Transaction{pend("p6", "2026-06-15", -30, "CITY WATER")}}
	p, _, _ = bringIn(p, l, simplefin.Read{Accounts: []simplefin.Account{chk, card}}, all, seen, noon.AddDate(0, 0, 1))
	if p.Accounts[1].Pending != 7 || len(p.Accounts[1].Unposted) != 1 || p.Accounts[0].Balance != was || p.Accounts[0].Pending != 0 || len(p.Accounts[0].Unposted) != 1 {
		t.Errorf("typed since: %+v / %+v", p.Accounts[1], p.Accounts[0])
	}
}
