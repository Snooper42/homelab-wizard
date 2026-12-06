package finance

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestProject(t *testing.T) {
	v := Project(household(), date("2026-10-30").Add(15*time.Hour), 12)
	if v.Today != "2026-10-30" || v.Checking != "chk" {
		t.Fatalf("today %s, checking %s", v.Today, v.Checking)
	}
	now := v.Periods[0]
	// Until Alex's first check: groceries on the 31st and the mortgage on the 1st.
	if !now.Now || now.Start != "2026-10-30" || now.Last != "2026-11-05" || len(now.Rows) != 2 || now.Left != 467.40 || now.Out != 2045 || now.In != 0 {
		t.Fatalf("now: %+v", now)
	}
	alex := v.Periods[1]
	if alex.Pay == nil || alex.Pay.Date != "2026-11-06" || alex.In != 2150 || alex.Carried != 467.40 {
		t.Fatalf("Alex's first check: %+v", alex)
	}
	// Of what it pays, the transfer to savings is kept, not spent; the car loan's payment is spent.
	if alex.Saved != 200 || alex.Out <= alex.Saved {
		t.Fatalf("saved %v of %v", alex.Saved, alex.Out)
	}
	for _, r := range alex.Rows {
		if r.Saved != (r.Payment == "save") {
			t.Fatalf("row %+v", r)
		}
	}
	// The 401(k) deduction grows it; the savings transfer moves money and earns interest.
	if alex.Accounts["k401"] != 38683 || alex.Accounts["sav"] < 6700 || alex.Accounts["sav"] > 6720 {
		t.Fatalf("accounts after Alex's check: %+v", alex.Accounts)
	}
	// The car payment shrinks the loan.
	if alex.Accounts["carloan"] != 10828 {
		t.Fatalf("car loan: %v", alex.Accounts["carloan"])
	}
	// The card's next payment is what it owes now, pending included; the next the usual amount.
	var paid []float64
	for _, p := range v.Periods {
		for _, r := range p.Rows {
			if r.Payment == "visapay" {
				paid = append(paid, r.Amount)
			}
		}
	}
	if len(paid) < 2 || paid[0] != 1324.65 || paid[1] != 900 {
		t.Fatalf("card payments: %v", paid)
	}
	// Each period ends with checking as the rows leave it.
	for _, p := range v.Periods {
		if n := len(p.Rows); n > 0 && p.Rows[n-1].After != p.Left {
			t.Fatalf("%s: last row %v, left %v", p.Start, p.Rows[n-1].After, p.Left)
		}
		if got := cents(p.Carried + p.In - p.Out); got != p.Left {
			t.Fatalf("%s: carried %v + in %v - out %v != %v", p.Start, p.Carried, p.In, p.Out, p.Left)
		}
	}
	// Paydays move before weekends and holidays: Jordan's 26th of November is
	// Thanksgiving, December's a Saturday before Christmas; Alex's 1 January
	// is New Year's Day.
	moved := map[string]string{}
	for _, p := range v.Periods[1:] {
		for _, m := range p.Pay.Moved {
			moved[m.From] = p.Pay.Date + " " + m.Why
		}
	}
	for from, want := range map[string]string{"2026-11-26": "2026-11-25 Thanksgiving", "2026-12-26": "2026-12-24 the weekend and Christmas", "2027-01-01": "2026-12-31 New Year's Day"} {
		if moved[from] != want {
			t.Errorf("%s moved to %q, want %q", from, moved[from], want)
		}
	}
	if len(v.Periods) != 13 {
		t.Fatalf("%d periods", len(v.Periods))
	}
	// The chart: checking each day, the paycheck and payments on it.
	if len(v.Days) != chartDays || v.Days[0].Date != "2026-10-30" || v.Days[1].Balance != 2312.40 || v.Days[7].Balance != alex.Rows[0].After {
		t.Fatalf("days: %+v %+v %+v", v.Days[0], v.Days[1], v.Days[7])
	}
	if ev := v.Days[7].Events; len(ev) < 2 || ev[0].People[0] != "alex" || ev[0].Amount != 2150 || ev[1].Amount >= 0 {
		t.Fatalf("Nov 6 events: %+v", ev)
	}
}

func TestProjectSkipsNothingToPay(t *testing.T) {
	p := household()
	p.Accounts[2].Balance, p.Accounts[2].Pending = 0, 0 // the card is paid off
	p.Payments = append(p.Payments, Payment{ID: "free", Name: "Free trial", Schedule: Schedule{Every: Monthly, Start: "2026-01-02"}})
	v := Project(p, date("2026-10-30"), 8)
	var visa []float64
	for _, per := range v.Periods {
		for _, r := range per.Rows {
			if r.Payment == "free" {
				t.Fatal("a payment of nothing has a row")
			}
			if r.Payment == "visapay" {
				visa = append(visa, r.Amount)
			}
		}
	}
	// November's card payment is skipped (nothing owed); December's is the usual amount.
	if len(visa) == 0 || visa[0] != 900 {
		t.Fatalf("card payments: %v", visa)
	}
}

func TestProjectWithoutPaychecks(t *testing.T) {
	p := household()
	p.People = nil
	v := Project(p, date("2026-10-30"), 12)
	if len(v.Periods) != 1 || v.Periods[0].Last != "2026-11-29" || len(v.Periods[0].Rows) == 0 {
		t.Fatalf("periods: %+v", v.Periods)
	}
	// A paycheck into another account leaves checking alone, and starts no
	// period of its own: now runs to Jordan's check, the first into checking.
	p = household()
	p.People[0].Account = "sav"
	v = Project(p, date("2026-10-30"), 2)
	now := v.Periods[0]
	if !now.Now || now.Last != "2026-11-24" || now.In != 0 || now.Accounts["sav"] < 8850 || v.Periods[1].Pay.People[0] != "jordan" {
		t.Fatalf("into savings: %+v, then %+v", now, v.Periods[1])
	}
	// The Pay view still has it: nothing into checking, all of it somewhere.
	if pd := v.Paydays[0]; pd.Date != "2026-11-06" || pd.Amount != 0 || pd.Total != 2150 {
		t.Fatalf("paydays: %+v", v.Paydays)
	}
	for _, d := range v.Days {
		for _, e := range d.Events {
			if e.People != nil && e.People[0] == "alex" {
				t.Fatalf("%s: Alex's check into savings is on checking's chart", d.Date)
			}
		}
	}
	// Paid only into savings: now still runs a month.
	p.People = p.People[:1]
	if v := Project(p, date("2026-10-30"), 3); len(v.Periods) != 1 || v.Periods[0].Last != "2026-11-29" || len(v.Paydays) != 3 {
		t.Fatalf("only into savings: %+v", v.Periods)
	}
	if v := Project(Plan{}, date("2026-10-30"), 3); v.Checking != "" || len(v.Periods) != 1 || len(v.Days) != chartDays {
		t.Fatalf("empty plan: %+v", v)
	}
}

// Each period's numbers add up, and the chart agrees with them: checking on
// a period's last day is what it leaves.
func TestProjectAddsUp(t *testing.T) {
	weekly := household()
	weekly.People[0].Schedule = Schedule{Every: Weekly, Start: "2026-11-06"}
	moved := household()
	moved.Payments = append(moved.Payments,
		Payment{ID: "pull", Name: "From savings", Amount: 500, From: "sav", To: "chk", Schedule: Schedule{Every: Monthly, Start: "2026-01-02"}},
		Payment{ID: "roth", Name: "Savings to the 401(k)", Amount: 100, From: "sav", To: "k401", Schedule: Schedule{Every: Monthly, Start: "2026-01-03"}})
	for name, p := range map[string]Plan{"household": household(), "example": example(), "weekly": weekly, "moved in": moved} {
		v := Project(p, date("2026-10-30"), 12)
		if len(v.Days) != chartDays || len(v.Periods) != 13 {
			t.Fatalf("%s: %d days, %d periods", name, len(v.Days), len(v.Periods))
		}
		chart := map[string]float64{}
		for _, d := range v.Days {
			chart[d.Date] = d.Balance
		}
		for i, per := range v.Periods {
			if got := cents(per.Carried + per.In - per.Out); got != per.Left {
				t.Errorf("%s %s: carried %v + in %v - out %v = %v, left %v", name, per.Start, per.Carried, per.In, per.Out, got, per.Left)
			}
			if c, ok := chart[per.Last]; ok && c != per.Left {
				t.Errorf("%s %s: the chart has %v on %s, the period leaves %v", name, per.Start, c, per.Last, per.Left)
			}
			if i > 0 && per.Start != dateOf(date(v.Periods[i-1].Last).AddDate(0, 0, 1)) {
				t.Errorf("%s: %s starts after a gap from %s", name, per.Start, v.Periods[i-1].Last)
			}
		}
	}
}

// Money moved into checking from savings comes in: it has a row, the
// period counts it, and the chart has it.
func TestProjectMovedIn(t *testing.T) {
	p := household()
	p.Payments = append(p.Payments, Payment{ID: "pull", Name: "From savings", Amount: 500, From: "sav", To: "chk", Schedule: Schedule{Every: Once, Start: "2026-11-02"}})
	v := Project(p, date("2026-10-30"), 2)
	now := v.Periods[0]
	var row Row
	for _, r := range now.Rows {
		if r.Payment == "pull" {
			row = r
		}
	}
	if !row.Into || row.Outside || row.After != 967.40 || now.In != 500 || now.Left != 967.40 {
		t.Fatalf("moved in: %+v, now %+v", row, now)
	}
	if d := v.Days[3]; d.Date != "2026-11-02" || d.Balance != 967.40 || len(d.Events) != 1 || d.Events[0].Amount != 500 {
		t.Fatalf("the chart on Nov 2: %+v", d)
	}
	if now.Accounts["sav"] > 6010 {
		t.Fatalf("savings did not give it: %v", now.Accounts["sav"])
	}
}

// A bill charged to a card adds to what it owes, not to checking's
// payments; the card's payment pays what it owes on its day: what it owed
// when typed in and the charges since, then its other spending (the usual
// amount, a day at a time) and the charges since the last.
func TestProjectCharges(t *testing.T) {
	p := household()
	p.Payments = append(p.Payments, Payment{ID: "netflix", Name: "Netflix", Amount: 15.49, From: "visa", Schedule: Schedule{Every: Monthly, Start: "2026-01-03"}})
	v := Project(p, date("2026-10-30"), 8)
	var paid []float64
	var charged Row
	for _, per := range v.Periods {
		for _, r := range per.Rows {
			switch r.Payment {
			case "visapay":
				paid = append(paid, r.Amount)
			case "netflix":
				if charged.Payment == "" {
					charged = r
				}
			}
		}
	}
	if len(paid) < 2 || paid[0] != 1340.14 || paid[1] != 915.49 {
		t.Fatalf("card payments: %v", paid)
	}
	if !charged.Outside || charged.Date != "2026-11-03" {
		t.Fatalf("Netflix on the card: %+v", charged)
	}
	if d := v.Days[4]; d.Date != "2026-11-03" || d.Balance != v.Days[3].Balance {
		t.Fatalf("checking paid Netflix on Nov 3: %+v %+v", v.Days[3], d)
	}
	// Between payments the card owes what is spent on it: never nothing while $900 a month goes to it.
	for _, per := range v.Periods {
		if per.Start > "2026-11-21" && (per.Accounts["visa"] <= 0 || per.Accounts["visa"] > 915.49) {
			t.Fatalf("%s: the card owes %v", per.Start, per.Accounts["visa"])
		}
	}
}

// A loan is charged its rate a day at a time, so a payment pays the
// interest first; a card paid in full each time is charged none, one that
// carries a balance is.
func TestProjectInterest(t *testing.T) {
	p := Plan{
		Accounts: []Account{
			{ID: "chk", Name: "Checking", Kind: Checking, Balance: 5000},
			{ID: "mort", Name: "Mortgage", Kind: Loan, Balance: 287400, Rate: 6.5},
			{ID: "visa", Name: "Visa", Kind: Card, Balance: 1000, Rate: 24},
			{ID: "amex", Name: "Amex", Kind: Card, Balance: 1000, Rate: 24},
		},
		People: []Earner{{ID: "a", Name: "Alex", Net: 9000, Schedule: Schedule{Every: Monthly, Start: "2026-01-05"}}},
		Payments: []Payment{
			{ID: "m", Name: "Mortgage", Amount: 1845, To: "mort", Schedule: Schedule{Every: Monthly, Start: "2026-01-01"}},
			{ID: "v", Name: "Visa", Amount: 300, Card: "visa", Schedule: Schedule{Every: Monthly, Start: "2026-01-20"}},
			{ID: "x", Name: "Amex", Amount: 100, To: "amex", Schedule: Schedule{Every: Monthly, Start: "2026-01-20"}},
		},
	}
	v := Project(p, date("2026-10-30"), 12)
	// Twelve payments a year on, at 6.5% the loan is down about $3,600, not 12 × $1,845.
	mort := v.Periods[11].Accounts["mort"]
	if mort < 283500 || mort > 284200 {
		t.Fatalf("mortgage a year on: %v", mort)
	}
	// The Visa is paid in full: what it owes is its other spending, no interest on it.
	if visa := v.Periods[11].Accounts["visa"]; visa > 300 {
		t.Fatalf("visa: %v", visa)
	}
	// The Amex carries its balance: $100 a month against 2% a month.
	if amex := v.Periods[11].Accounts["amex"]; amex < 1000-12*100+150 || amex > 1000-12*100+300 {
		t.Fatalf("amex: %v", amex)
	}
}

// A payment with each paycheck comes the days that person is paid, moved
// before a weekend or holiday as the check is.
func TestProjectWithEachPaycheck(t *testing.T) {
	p := household()
	p.Payments = []Payment{{ID: "save", Name: "Savings", Amount: 500, To: "sav", Schedule: Schedule{Every: Paycheck, Person: "jordan"}}}
	p, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	v := Project(p, date("2026-10-30"), 8)
	var on []string
	for _, per := range v.Periods {
		for _, r := range per.Rows {
			on = append(on, r.Date)
			if !r.Saved {
				t.Fatalf("%+v", r)
			}
		}
	}
	// Jordan's 26 Nov is Thanksgiving, paid the 25th; 26 Dec is a Saturday before Christmas, paid the 24th.
	if strings.Join(on, " ") != "2026-11-25 2026-12-24" {
		t.Fatalf("saved on %v", on)
	}
	for want, bad := range map[string]Payment{
		`no one "kim"`: {Name: "A", Amount: 1, Schedule: Schedule{Every: Paycheck, Person: "kim"}},
	} {
		if _, err := Clean(Plan{Payments: []Payment{bad}}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if _, err := Clean(Plan{People: []Earner{{Name: "A", Schedule: Schedule{Every: Paycheck, Person: "a"}}}}); err == nil {
		t.Error("someone paid with each of their own paychecks")
	}
}

func TestPayToday(t *testing.T) {
	p := household()
	// Alex is paid today, the day the balances were typed in: taken to be
	// in them, and listed so the household can say it is not.
	v := Project(p, date("2026-11-06"), 3)
	// (Savings' transfer that day is in them too.)
	if len(v.Since) != 2 || v.Since[0].Key != "pay:alex:2026-11-06" || !v.Since[0].Typed || !v.Since[0].In || v.Since[1].Key != "payment:save:2026-11-06" || !v.Periods[0].Now || v.Periods[0].In != 0 {
		t.Fatalf("counted: %+v %+v", v.Since, v.Periods[0])
	}
	// Not in yet: today's stretch is the paycheck's.
	for _, w := range []Plan{{Waiting: []string{"pay:alex:2026-11-06"}}, {NotYet: "2026-11-06"}} {
		p.Waiting, p.NotYet = w.Waiting, w.NotYet
		v = Project(p, date("2026-11-06"), 3)
		first := v.Periods[0]
		if first.Now || first.Pay == nil || first.Pay.Date != "2026-11-06" || first.In != 2150 || first.Carried != 2512.40 || !v.Since[0].Waiting {
			t.Fatalf("not yet (%+v): %+v, since %+v", w, first, v.Since)
		}
	}
	// NotYet for another day changes nothing today.
	p.Waiting, p.NotYet = nil, "2026-10-23"
	if v := Project(p, date("2026-11-06"), 3); !v.Periods[0].Now {
		t.Fatal("an old NotYet held today's check back")
	}
	if v := Project(p, date("2026-11-05"), 3); len(v.Since) != 0 {
		t.Fatalf("listed on a day with nothing on it: %+v", v.Since)
	}
}

// Balances typed in a while ago: what has happened since counts, each
// account from its own day, and is listed.
func TestProjectSince(t *testing.T) {
	p := household()
	p.Updated = "2026-10-20"
	p.Accounts[0].Updated = "2026-10-20" // checking: before Jordan's check on the 26th, and the 21st's card payment
	p.Accounts[2].Updated = "2026-10-25" // the card: after its payment on the 21st
	v := Project(p, date("2026-10-30"), 3)
	if v.Typed != "2026-10-20" {
		t.Fatalf("typed %q", v.Typed)
	}
	// Since the 20th: the card's payment on the 21st (the usual 900, as
	// the card's balance from the 25th is after it) and Jordan's check on
	// the 26th; nothing is dated the 20th itself.
	keys := map[string]Past{}
	for _, s := range v.Since {
		keys[s.Key] = s
	}
	if len(v.Since) != 2 || keys["payment:visapay:2026-10-21"].Amount != 900 || !keys["pay:jordan:2026-10-26"].In || keys["pay:jordan:2026-10-26"].Typed {
		t.Fatalf("since: %+v", v.Since)
	}
	// Checking today: 2512.40 - 900 + 2400. The card held its payment already.
	if v.Start["chk"] != 4012.40 || v.Periods[0].Carried != 4012.40 || v.Start["visa"] != 1324.65 {
		t.Fatalf("start %+v, carried %v", v.Start, v.Periods[0].Carried)
	}
	// The card's next payment is still what it owed when typed in.
	for _, r := range v.Periods[0].Rows {
		if r.Payment == "visapay" {
			t.Fatalf("a card payment before Nov 21: %+v", r)
		}
	}
	// The card's payment on the 21st did not come out: it waits, and comes
	// today, paying what the card owes.
	p.Waiting = []string{"payment:visapay:2026-10-21"}
	v = Project(p, date("2026-10-30"), 3)
	if r := v.Periods[0].Rows[0]; v.Start["chk"] != 4912.40 || r.Payment != "visapay" || !r.Late || r.Date != "2026-10-21" || r.Amount != 1324.65 || v.Days[0].Balance != 3587.75 {
		t.Fatalf("waiting: start %v, rows %+v, day 0 %+v", v.Start["chk"], v.Periods[0].Rows, v.Days[0])
	}
	if s := v.Since; len(s) != 2 || !s[len(s)-1].Waiting {
		t.Fatalf("since, waiting: %+v", s)
	}
	// A bill on the day the balances were typed in still comes out that
	// day (2512.40 - 200), listed so the household can say it is in them.
	p = household()
	p.Updated = "2026-10-31"
	v = Project(p, date("2026-10-31"), 3)
	if v.Since[0].Key != "payment:food:2026-10-31" || !v.Since[0].Typed || v.Since[0].InBalance || v.Start["chk"] != 2512.40 || v.Days[0].Balance != 2312.40 {
		t.Fatalf("on the day: %+v, day 0 %+v", v.Since, v.Days[0])
	}
	// Said to be in them: nothing more comes out.
	p.InBalance = []string{"payment:food:2026-10-31"}
	v = Project(p, date("2026-10-31"), 3)
	if !v.Since[0].InBalance || v.Start["chk"] != 2512.40 || v.Days[0].Balance != 2512.40 {
		t.Fatalf("on the day, in the balance: %+v, day 0 %+v", v.Since, v.Days[0])
	}
	p.InBalance = nil
	// Typed in yesterday: today's bill is still to come.
	p.Updated = "2026-10-30"
	if v := Project(p, date("2026-10-31"), 3); len(v.Since) != 0 || v.Days[0].Balance != 2312.40 {
		t.Fatalf("typed yesterday: %+v, day 0 %+v", v.Since, v.Days[0])
	}
	// No date anywhere: today's.
	if v := Project(household(), date("2026-10-30"), 3); v.Typed != "" || v.Start["chk"] != 2512.40 {
		t.Fatalf("no date: %q %+v", v.Typed, v.Start)
	}
}

// A yearly payment that just came has its next day a year on, past the
// paychecks read ahead; one paid once and gone has none.
func TestProjectNext(t *testing.T) {
	p := household()
	p.Payments = append(p.Payments,
		Payment{ID: "lumora", Name: "Lumora Pro", Amount: 200, Schedule: Schedule{Every: Yearly, Start: "2025-10-23"}},
		Payment{ID: "done", Name: "Couch", Amount: 600, Schedule: Schedule{Every: Once, Start: "2026-03-01"}},
		Payment{ID: "gym", Name: "Gym", Amount: 30, Schedule: Schedule{Every: Paycheck, Person: "alex"}},
	)
	v := Project(p, date("2026-10-31"), 4)
	for id, want := range map[string]string{"lumora": "2027-10-23", "mortgage": "2026-11-01", "food": "2026-10-31", "gym": "2026-11-06"} {
		if got := v.Next[id]; got != want {
			t.Errorf("next %s = %q, want %s", id, got, want)
		}
	}
	if d, ok := v.Next["done"]; ok {
		t.Errorf("a payment that came once and went has a next day: %s", d)
	}
	// The last day before today: a yearly one eight days back, a monthly one this month, one once and gone its day;
	// none for one that starts today, or with pay that starts after it.
	for id, want := range map[string]string{"lumora": "2026-10-23", "mortgage": "2026-10-01", "done": "2026-03-01", "food": "", "gym": ""} {
		if got := v.Last[id]; got != want {
			t.Errorf("last %s = %q, want %q", id, got, want)
		}
	}
	for _, per := range v.Periods {
		for _, r := range per.Rows {
			if r.Payment == "lumora" {
				t.Fatalf("the yearly payment is in the paychecks read ahead: %s", r.Date)
			}
		}
	}
}

// The money calendar marks the bank holidays on the days it shows, in the
// plan's own calendar, and none when it keeps weekends only.
func TestProjectHolidays(t *testing.T) {
	for _, c := range []struct {
		calendar string
		want     map[string]string
	}{
		{"", map[string]string{"2026-11-11": "Veterans Day", "2026-11-26": "Thanksgiving", "2026-12-25": "Christmas"}},
		{UK, map[string]string{"2026-12-25": "Christmas", "2026-12-28": "Boxing Day"}},
		{Weekends, nil},
	} {
		p := household()
		p.Holidays = c.calendar
		v := Project(p, date("2026-10-31"), 4)
		if len(v.Days) == 0 {
			t.Fatal("no days")
		}
		for d, name := range c.want {
			if got := v.Holidays[d]; got != name {
				t.Errorf("%q: %s is %q, want %q", c.calendar, d, got, name)
			}
		}
		if c.want == nil && len(v.Holidays) != 0 {
			t.Errorf("weekends only, yet holidays: %v", v.Holidays)
		}
		// The calendar shows a year from today (Days, then Later).
		last := "2027-10-30"
		for d := range v.Holidays {
			if d < v.Today || d > last {
				t.Errorf("%q: holiday %s is outside the days shown (%s to %s)", c.calendar, d, v.Today, last)
			}
		}
	}
}

// The calendar, further ahead: past the chart's days, a year of the
// paychecks and payments that fall on a day (Later), with no balance; a
// yearly renewal shows on its day, nothing in Days comes again, and
// nothing falls a year or more from today.
func TestLaterDays(t *testing.T) {
	p := household()
	p.Payments = append(p.Payments, Payment{ID: "costco", Name: "Costco membership", Amount: 65, Schedule: Schedule{Every: Yearly, Start: "2026-06-15"}})
	p, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	today := date("2026-10-31")
	v := Project(p, today, 4)
	if len(v.Days) != chartDays || len(v.Later) == 0 {
		t.Fatalf("%d days, %d later", len(v.Days), len(v.Later))
	}
	last := v.Days[len(v.Days)-1].Date
	var renewal bool
	for i, d := range v.Later {
		if d.Date <= last || d.Date >= "2027-10-31" || d.Balance != 0 || len(d.Events) == 0 {
			t.Fatalf("later day %d: %+v (days end %s)", i, d, last)
		}
		if i > 0 && d.Date <= v.Later[i-1].Date {
			t.Fatalf("not in order: %s after %s", d.Date, v.Later[i-1].Date)
		}
		for _, e := range d.Events {
			if e.Payment == "costco" {
				renewal = d.Date == "2027-06-15" && e.Amount == -65
			}
		}
	}
	if !renewal {
		t.Error("the yearly renewal is not on 2027-06-15 for −65")
	}
	// The mortgage, monthly, on each month's 1st past the chart's days.
	months := map[string]bool{}
	for _, d := range v.Later {
		for _, e := range d.Events {
			if e.Payment == "mortgage" {
				months[d.Date[:7]] = true
			}
		}
	}
	if len(months) < 8 {
		t.Errorf("the mortgage in %d later months: %v", len(months), months)
	}
	if v.Holidays["2027-07-05"] == "" && v.Holidays["2027-07-04"] == "" {
		t.Errorf("no bank holiday read a year ahead: %v", len(v.Holidays))
	}
}

// A bill charged to a card shows on its day as a charge, apart from
// checking's events, with its card and the day the card is next paid;
// checking does not move for it that day.
func TestCardChargesOnTheirDay(t *testing.T) {
	p := household()
	without, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Payments = append(p.Payments, Payment{ID: "netflix", Name: "Netflix", Amount: 15.49, From: "visa", Schedule: Schedule{Every: Monthly, Start: "2026-01-03"}})
	p, err = Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	today := date("2026-10-31")
	v, base := Project(p, today, 4), Project(without, today, 4)
	found := 0
	for i, d := range v.Days {
		for _, e := range d.Events {
			if e.Payment == "netflix" {
				t.Fatalf("%s: a card's charge among checking's events", d.Date)
			}
		}
		for _, c := range d.Charges {
			if c.Payment != "netflix" {
				continue
			}
			found++
			if d.Date[8:] != "03" || c.Card != "visa" || c.Amount != -15.49 || c.Due != d.Date[:8]+"21" {
				t.Errorf("charge %+v on %s", c, d.Date)
			}
		}
		// On a charge's own day checking changes as it would without it (the
		// card's payment later is what grows).
		if i > 0 && len(d.Charges) > 0 && math.Abs((d.Balance-v.Days[i-1].Balance)-(base.Days[i].Balance-base.Days[i-1].Balance)) > 0.005 {
			t.Errorf("%s: checking moved for a charge", d.Date)
		}
	}
	if found != 3 {
		t.Errorf("%d charges in the chart's days, want 3 (Nov 3, Dec 3, Jan 3)", found)
	}
	later := 0
	for _, d := range v.Later {
		for _, c := range d.Charges {
			if c.Payment == "netflix" {
				later++
			}
		}
	}
	if later < 8 {
		t.Errorf("%d charges a year ahead", later)
	}
}

// A payment with each paycheck that ends (a share paid until a loan is paid
// off) comes on the paydays up to Until, and none after.
func TestPaycheckPaymentEnds(t *testing.T) {
	p := Plan{People: []Earner{{ID: "a", Name: "A", Schedule: Schedule{Every: Biweekly, Start: "2026-11-06"}}}}
	var got []string
	for _, d := range p.Dates(Schedule{Every: Paycheck, Person: "a", Until: "2026-12-01"}, date("2026-11-01"), date("2026-12-31")) {
		got = append(got, dateOf(d))
	}
	if strings.Join(got, " ") != "2026-11-06 2026-11-20" {
		t.Fatalf("paydays up to Until: %v", got)
	}
}
