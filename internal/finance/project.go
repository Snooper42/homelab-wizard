package finance

import (
	"math"
	"sort"
	"time"
)

// horizon is how far ahead paychecks and payments are read, and how far
// back a balance typed in is read from; chartDays how many days the chart shows.
const (
	horizon   = 400
	chartDays = 93
)

// event is one paycheck or payment on its day.
type event struct {
	day     time.Time // when it is counted: its own day, or today while it waits
	was     time.Time // its own day
	key     string
	waiting bool
	person  *Earner
	arrived bool   // a paycheck in the ledger already: only its deductions are the plan's
	why     string // a paycheck moved early: why
	due     time.Time
	pay     *Payment
	amt     float64 // a payment's amount
}

// Ahead is how many paychecks Finances reads ahead, on the computer and
// on a phone.
const Ahead = 12

// side is what an event does to one account: money in (or less owed) when positive.
type side struct {
	account string
	amount  float64
}

// Project reads the plan forward, a day at a time: from the day each
// balance was typed in up to today (what has happened since), then
// periods paychecks after the current stretch, and the chart's days, from
// the same balances.
func Project(p Plan, today time.Time, periods int) View {
	return ProjectWith(p, Ledger{}, today, periods)
}

// ProjectWith reads the plan forward as Project does, with what the
// ledger says happened: a transaction that pays a planned payment takes
// the place of that payment's nearest day (paid early, it is not paid
// again), and every transaction dated after an account's balance was
// typed in, up to today, moves that balance. One on or before that day is
// in the balance already; one dated ahead counts once its day comes.
func ProjectWith(p Plan, l Ledger, today time.Time, periods int) View {
	l = mendLinks(l, p, func(Transaction) bool { return true })
	loc := today.Location()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, loc)
	pr := &projection{
		today: today, loc: loc, end: today.AddDate(0, 0, horizon), periods: periods,
		v: View{Plan: p, Today: dateOf(today), Since: []Past{}, Periods: []Period{}, Paydays: []Payday{}, Days: []Day{}},
	}
	pr.readPlan(p, l)
	pr.readBalances()
	pr.readPapers()
	pr.readEvents()
	pr.loanInterestSince()
	pr.cardSpending()
	pr.readViews()
	pr.run()
	v, today := pr.v, pr.today
	v.Before = paydaysBefore(pr.p, v.Checking, today)
	// The goals, once today's balances and the paydays ahead are read.
	v.Goals = goalsNow(pr.p, v.Start, v.Paydays, today)
	v.Back = waitingFor(l.inHome(p))
	v.Loans = loansNow(pr.p, v.Start, today)
	v.PostPay = postPays(v)
	return v
}

// events are the paychecks (moved before a weekend or holiday) and
// payments from start to end, by the day each counts, paychecks first on
// a day and then the largest payment. One waiting (by its key, or a
// paycheck on Plan.NotYet's day) counts today. A card's payment is
// ordered by what it owed when typed in (its first after that) or its
// usual amount; what it pays is what the card owes on the day.
func events(p Plan, checking string, start, today, end time.Time, bal map[string]float64, typed map[string]time.Time, waiting map[string]bool) []event {
	var out []event
	add := func(e event) {
		e.day = e.was
		if e.waiting = waiting[e.key] && !e.was.After(today); e.waiting {
			e.day = today
		}
		out = append(out, e)
	}
	for i := range p.People {
		e := &p.People[i]
		for _, due := range e.Schedule.Dates(start.AddDate(0, 0, -10), end) {
			d, why := BankDayIn(due, p.Holidays)
			if d.Before(start) {
				continue
			}
			ev := event{was: d, key: payKey(e.ID, dateOf(d)), person: e.On(d), why: why, due: due}
			add(ev)
			if p.NotYet == dateOf(d) && !d.After(today) {
				out[len(out)-1].waiting, out[len(out)-1].day = true, today
			}
		}
	}
	for i := range p.Payments {
		x := &p.Payments[i]
		first := true
		for _, d := range p.Dates(x.Schedule, start, end) {
			amt := x.Amount
			if t, ok := typed[x.Card]; x.Card != "" && first && (!ok || d.After(t)) {
				amt, first = bal[x.Card], false
			}
			// Nothing to pay (an amount left at 0): no row. A card's is known on its day.
			if amt <= 0 && x.Card == "" {
				continue
			}
			add(event{was: d, key: "payment:" + x.ID + ":" + dateOf(d), pay: x, amt: amt})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.day.Equal(b.day) {
			return a.day.Before(b.day)
		}
		if (a.person != nil) != (b.person != nil) {
			return a.person != nil
		}
		return a.amt > b.amt
	})
	return out
}

// pay moves one payment's sides that count: its row, its event on the
// chart when checking is in it, and whether anything counted at all.
func pay(e *event, sides []side, bal map[string]float64, kind map[string]string, checking string, counts func(string) bool) (Row, *Event, bool) {
	counted, inChecking := false, false
	for _, s := range sides {
		if !counts(s.account) {
			continue
		}
		move(bal, kind, s.account, s.amount)
		counted = true
		if s.account == checking && checking != "" {
			inChecking = true
		}
	}
	from, to := e.pay.From, toOf(e.pay, checking)
	if from == "" && e.pay.Payer == "" {
		from = checking
	}
	r := Row{Date: dateOf(e.was), Payment: e.pay.ID, Amount: cents(e.amt), Estimate: e.pay.Estimate, After: cents(bal[checking]), Saved: e.pay.Payer == "" && Saving(kind[to])}
	switch {
	case from == checking && (inChecking || checking == ""):
		return r, &Event{Payment: e.pay.ID, Amount: -r.Amount}, counted
	case to == checking && inChecking:
		r.Into = true
		return r, &Event{Payment: e.pay.ID, Amount: r.Amount}, counted
	}
	r.Outside, r.After = true, 0
	if kind[from] == Card {
		// Charged to a card: a charge on its day, apart from checking's events.
		return r, &Event{Payment: e.pay.ID, Amount: -r.Amount, Card: from}, counted
	}
	return r, nil, counted
}

// toOf is the account a payment goes into: its To, or for money from
// someone outside the household with none, checking.
func toOf(x *Payment, checking string) string {
	if x.To == "" && x.Payer != "" {
		return checking
	}
	return x.To
}

// move adds amount to an account: money in for what is there, less owed
// for a card or loan (never below nothing).
func move(bal map[string]float64, kind map[string]string, id string, amount float64) {
	if id == "" {
		return
	}
	if Owed(kind[id]) {
		bal[id] = math.Max(0, bal[id]-amount)
		return
	}
	bal[id] += amount
}

func cents(x float64) float64 { return math.Round(x*100) / 100 }

func rounded(m map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(m))
	for k, v := range m {
		out[k] = cents(v)
	}
	return out
}
