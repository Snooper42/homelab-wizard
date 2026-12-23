package finance

import (
	"math"
	"slices"
	"testing"
)

// paid is a household whose checking was typed in on Oct 30, before Alex's
// Friday paycheck of Nov 6 ($2,150, and $183 of it into the 401(k)).
func paidHousehold() Plan {
	p := household()
	p.Updated = "2026-10-30"
	p.Payments = nil
	return p
}

func payTx(date string, amount float64, payee string, more ...func(*Transaction)) Transaction {
	t := Transaction{ID: "t" + date, Date: date, Account: "chk", Amount: amount, Payee: payee}
	for _, f := range more {
		f(&t)
	}
	return t
}

// A paycheck in the ledger takes its payday's place: checking has it once,
// the 401(k) still gets its part, and the plan asks about it no more.
func TestAPaycheckInTheLedgerCountsOnce(t *testing.T) {
	without := ProjectWith(paidHousehold(), Ledger{}, date("2026-11-08"), 3)
	if len(without.PayDue) != 2 || without.PayDue[0] != (PayDue{"jordan", "2026-10-26", 2400}) || without.PayDue[1] != (PayDue{"alex", "2026-11-06", 2150}) {
		t.Fatalf("asked for: %+v", without.PayDue)
	}
	for name, tx := range map[string]Transaction{
		"the same amount":            payTx("2026-11-06", 2150, "ACME CORP"),
		"called a paycheck, over":    payTx("2026-11-06", 2300.10, "Acme payroll"),
		"by its category, a day off": payTx("2026-11-05", 2100, "Acme", func(t *Transaction) { t.Category = "Paycheck" }),
		"said to be Alex's":          payTx("2026-11-04", 900, "Acme", func(t *Transaction) { t.Pay = "alex" }),
	} {
		t.Run(name, func(t *testing.T) {
			v := ProjectWith(paidHousehold(), Ledger{Transactions: []Transaction{tx}}, date("2026-11-08"), 3)
			if len(v.PayIn) != 1 || v.PayIn[0].Person != "alex" || v.PayIn[0].Due != "2026-11-06" || v.PayIn[0].Transaction != tx.ID {
				t.Fatalf("in: %+v", v.PayIn)
			}
			if got, want := v.Start["chk"], cents(without.Start["chk"]-2150+tx.Amount); got != want {
				t.Fatalf("checking has %.2f, not %.2f", got, want)
			}
			if v.Start["k401"] != without.Start["k401"] {
				t.Fatalf("the 401(k) has %.2f, not %.2f", v.Start["k401"], without.Start["k401"])
			}
			if len(v.PayDue) != 1 || v.PayDue[0].Person != "jordan" {
				t.Fatalf("still asked for: %+v", v.PayDue)
			}
			if slices.ContainsFunc(v.Since, func(x Past) bool { return x.Person == "alex" }) {
				t.Fatalf("still asked whether it is in the balance: %+v", v.Since)
			}
		})
	}
}

// Money in that is no paycheck is only itself, and the plan's still counts.
func TestMoneyInThatIsNoPaycheck(t *testing.T) {
	without := ProjectWith(paidHousehold(), Ledger{}, date("2026-11-08"), 3)
	for name, tx := range map[string]Transaction{
		"another amount":      payTx("2026-11-06", 2100, "Sam"),
		"a week off":          payTx("2026-11-01", 2150, "Acme payroll"),
		"another account":     payTx("2026-11-06", 2150, "Acme payroll", func(t *Transaction) { t.Account = "sav" }),
		"said to be nothing":  payTx("2026-11-06", 2150, "Acme", func(t *Transaction) { t.NotPlanned = true }),
		"a small one, called": payTx("2026-11-06", 40, "Payroll correction"),
	} {
		v := ProjectWith(paidHousehold(), Ledger{Transactions: []Transaction{tx}}, date("2026-11-08"), 3)
		if len(v.PayIn) != 0 {
			t.Fatalf("%s: taken for a paycheck: %+v", name, v.PayIn)
		}
		if got, want := v.Start[tx.Account], cents(without.Start[tx.Account]+tx.Amount); math.Abs(got-want) > 1 { // savings' interest on it
			t.Fatalf("%s: %.2f, not %.2f", name, got, want)
		}
	}
}

// Two paydays, two paychecks; the second for one payday is money of its own.
func TestEachPaydayHasOnePaycheck(t *testing.T) {
	txs := []Transaction{payTx("2026-11-06", 2150, "Acme payroll"), {ID: "again", Date: "2026-11-06", Account: "chk", Amount: 2150, Payee: "Acme payroll"}, payTx("2026-11-20", 2150, "Acme payroll")}
	v := ProjectWith(paidHousehold(), Ledger{Transactions: txs}, date("2026-11-21"), 3)
	var got []string
	for _, x := range v.PayIn {
		got = append(got, x.Transaction+" "+x.Due)
	}
	if !slices.Equal(got, []string{"t2026-11-06 2026-11-06", "t2026-11-20 2026-11-20"}) {
		t.Fatalf("matched %v", got)
	}
}

// In a day early, the money is there once, and the next payday is the one after.
func TestAPaycheckInADayEarly(t *testing.T) {
	p := paidHousehold()
	v := ProjectWith(p, Ledger{Transactions: []Transaction{payTx("2026-11-05", 2150, "Acme payroll")}}, date("2026-11-05"), 3)
	if v.Start["chk"] != cents(2512.40+2150) || v.Paydays[0].Date != "2026-11-20" {
		t.Fatalf("checking %.2f, next payday %s", v.Start["chk"], v.Paydays[0].Date)
	}
	// Typed in that same day, the balance has it already, and Friday's isn't added again.
	p.Updated = "2026-11-05"
	v = ProjectWith(p, Ledger{Transactions: []Transaction{payTx("2026-11-05", 2150, "Acme payroll")}}, date("2026-11-06"), 3)
	if v.Start["chk"] != 2512.40 || v.Paydays[0].Date != "2026-11-20" {
		t.Fatalf("typed that day: checking %.2f, next payday %s", v.Start["chk"], v.Paydays[0].Date)
	}
}

// One said not to be in the balance yet counts still, though its
// transaction is dated the day the balance was typed in.
func TestAWaitingPaycheckStillCounts(t *testing.T) {
	p := paidHousehold()
	p.Updated, p.Waiting = "2026-11-06", []string{"pay:alex:2026-11-06"}
	v := ProjectWith(p, Ledger{Transactions: []Transaction{payTx("2026-11-06", 2150, "Acme payroll")}}, date("2026-11-07"), 3)
	if len(v.Paydays) == 0 || !slices.Contains(v.Paydays[0].People, "alex") || v.Paydays[0].Date != "2026-11-07" {
		t.Fatalf("paydays %+v", v.Paydays)
	}
}

// Skipped, a payday isn't asked about, and still counts; whose paycheck a
// transaction is stays only where it can be one.
func TestPaySkippedAndSaid(t *testing.T) {
	p := paidHousehold()
	p.Skipped = []string{"pay:alex:2026-11-06", "pay:nobody:2026-11-06"}
	p, err := Clean(p)
	if err != nil || !slices.Equal(p.Skipped, []string{"pay:alex:2026-11-06"}) {
		t.Fatalf("skipped %v: %v", p.Skipped, err)
	}
	v := ProjectWith(p, Ledger{}, date("2026-11-08"), 3)
	if slices.ContainsFunc(v.PayDue, func(x PayDue) bool { return x.Person == "alex" }) || v.Start["chk"] != cents(2512.40+2150) {
		t.Fatalf("asked %+v, checking %.2f", v.PayDue, v.Start["chk"])
	}
	l, err := CleanLedger(Ledger{Transactions: []Transaction{
		payTx("2026-11-06", 2150, "Acme", func(t *Transaction) { t.Pay = "alex" }), payTx("2026-11-07", 5, "Sam", func(t *Transaction) { t.Pay = "nobody" }), payTx("2026-11-08", -5, "Sam", func(t *Transaction) { t.Pay = "alex" }),
	}}, p)
	if err != nil || l.Transactions[0].Pay != "alex" || l.Transactions[1].Pay != "" || l.Transactions[2].Pay != "" {
		t.Fatalf("kept %+v: %v", l.Transactions, err)
	}
}
