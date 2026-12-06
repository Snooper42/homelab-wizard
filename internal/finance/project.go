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
	v.Loans = loansNow(pr.p, v.Start, today)
	return v
}

// projection is one reading of the plan forward: what ProjectWith works
// from, and the balances as it goes a day at a time.
type projection struct {
	p                Plan // as read: cars now, in the plan's currency, cards paid with each paycheck
	l                Ledger
	v                View
	today, end       time.Time
	loc              *time.Location
	periods          int
	monthOn, yearOn  time.Time
	start            time.Time // the first day read: the earliest a balance was typed in
	kind             map[string]string
	bal              map[string]float64
	typed            map[string]time.Time // the day each balance was typed in
	inBalance        map[string]bool      // Plan.InBalance
	papered          map[string]bool      // loans read from their papers
	owing            map[string]float64   // what a papered loan owes now
	dueAhead         map[string][]Installment
	inFull           map[string]bool // cards paid in full: no interest
	events           []event
	happened         map[string][]Transaction // the ledger's, by day, up to today
	spends           []spend
	checks           int // checking's paydays ahead
	per              *Period
	trail            []Step // the working of the two checking figures
	recording        bool
	nowAt, nextEvent int
}

// spend is spending on a card that the plan does not list: a card
// payment's usual amount, a day at a time from one payment to the next.
type spend struct {
	card     string
	from, to time.Time // after from, through to
	daily    float64
}

// readPlan: a car with its purchase is worth what it is read to be today;
// an account kept in another currency is read in the plan's, its
// transactions too; a card paid off with each paycheck is read as a payment
// of its own. The plan the screen keeps (v.Plan) stays as saved.
func (pr *projection) readPlan(p Plan, l Ledger) {
	today := pr.today
	p = p.carsNow(today)
	l = l.from(p.TrackFrom).inHome(p)
	p = p.inHome()
	// A card paid off with each paycheck with no spending typed in pays,
	// after its first payday, what the ledger says goes on it.
	pr.v.CardSpend = p.cardSpend(l, today)
	p = p.withCardSpend(pr.v.CardSpend)
	p.Payments = p.WithCards()
	for _, a := range p.Accounts {
		if a.Kind == Checking {
			pr.v.Checking = a.ID
			break
		}
	}
	pr.p, pr.l = p, l
}

// readBalances: each account's balance, and the day it was typed in: its
// own, the plan's, or today when neither says; never after today, nor more
// than a horizon before.
func (pr *projection) readBalances() {
	p, today, v := pr.p, pr.today, &pr.v
	pr.kind, pr.bal, pr.typed = map[string]string{}, map[string]float64{}, map[string]time.Time{}
	pr.start = today
	for _, a := range p.Accounts {
		pr.kind[a.ID] = a.Kind
		pr.bal[a.ID] = a.Balance
		if a.Kind == Card {
			pr.bal[a.ID] = a.Owed()
		}
		t, said := today, false
		for _, s := range []string{a.Updated, p.Updated} {
			if d, err := day(s, pr.loc); err == nil {
				t, said = d, true
				break
			}
		}
		if t.After(today) {
			t = today
		}
		if t.Before(today.AddDate(0, 0, -horizon)) {
			t = today.AddDate(0, 0, -horizon)
		}
		pr.typed[a.ID] = t
		if t.Before(pr.start) {
			pr.start = t
		}
		if said && (a.Kind == Checking || a.Kind == Card) && (v.Typed == "" || dateOf(t) < v.Typed) {
			v.Typed = dateOf(t)
		}
	}
}

// readPapers: a loan read from its papers owes, at the start of today, what
// they say after the payments due before it: as if typed in this morning.
// Ahead it owes what they say after each payment due, whatever the plan
// pays into it (one half of a payment split with someone the plan doesn't
// list, say), so it falls as the Loans card says.
func (pr *projection) readPapers() {
	pr.papered, pr.owing, pr.dueAhead = map[string]bool{}, map[string]float64{}, map[string][]Installment{}
	for _, a := range pr.p.Accounts {
		if rows, made, owed, ok := papers(pr.p, a, pr.today); ok {
			pr.bal[a.ID], pr.typed[a.ID], pr.papered[a.ID] = owed, pr.today, true
			pr.owing[a.ID], pr.dueAhead[a.ID] = owed, rows[made:]
		}
	}
	pr.inBalance = map[string]bool{}
	for _, k := range pr.p.InBalance {
		pr.inBalance[k] = true
	}
}

// readEvents: the plan's paychecks and payments, matched with the ledger,
// and what the ledger says happened up to today.
func (pr *projection) readEvents() {
	waiting := map[string]bool{}
	for _, k := range pr.p.Waiting {
		waiting[k] = true
	}
	pr.events = events(pr.p, pr.v.Checking, pr.start, pr.today, pr.end, pr.bal, pr.typed, waiting)
	pr.events, pr.v.Paid = matchLedger(pr.p, pr.events, pr.l.Transactions, pr.start, pr.loc)
	pr.happened = map[string][]Transaction{}
	for _, t := range pr.l.Transactions {
		if t.Date <= dateOf(pr.today) {
			pr.happened[t.Date] = append(pr.happened[t.Date], t)
		}
	}
}

// counts says whether an event moves an account's balance as typed in:
// one after the day it was typed in, or any day for one waiting. On that
// day a paycheck is taken to be in it (balances are typed once the pay is
// there), and a payment still comes out unless the household said the
// balance has it (Plan.InBalance).
func (pr *projection) counts(e *event, account string) bool {
	t, ok := pr.typed[account]
	if e.waiting || !ok || e.was.After(t) {
		return true
	}
	return e.pay != nil && e.was.Equal(t) && !pr.inBalance[e.key]
}

// sides is what an event does, to which accounts.
func (pr *projection) sides(e *event) []side {
	checking := pr.v.Checking
	if e.person != nil {
		to := e.person.Account
		if to == "" {
			to = checking
		}
		out := []side{{to, e.person.Net}}
		for _, ded := range e.person.Deductions {
			if ded.Account != "" {
				out = append(out, side{ded.Account, ded.Amount})
			}
		}
		return out
	}
	// From someone outside: only into its account.
	if e.pay.Payer != "" {
		return []side{{toOf(e.pay, checking), e.amt}}
	}
	from := e.pay.From
	if from == "" {
		from = checking
	}
	out := []side{{from, -e.amt}}
	if e.pay.To != "" {
		out = append(out, side{e.pay.To, e.amt})
	}
	if e.pay.Card != "" && e.pay.Card != e.pay.To {
		out = append(out, side{e.pay.Card, e.amt})
	}
	return out
}

// list adds one dated on or before today to Since when a balance is taken
// to hold it (or it waits), with its amount as counted.
func (pr *projection) list(e *event) {
	today, checking := pr.today, pr.v.Checking
	if e.was.After(today) {
		return
	}
	past := Past{Key: e.key, Date: dateOf(e.was), Waiting: e.waiting, Typed: !e.waiting, InBalance: e.pay != nil && !e.waiting && pr.inBalance[e.key]}
	listed := e.waiting
	for _, s := range pr.sides(e) {
		t, ok := pr.typed[s.account]
		if !ok || e.waiting {
			continue
		}
		if e.was.Equal(t) {
			listed = true
		} else if t.Before(e.was) && e.was.Before(today) {
			listed, past.Typed = true, false
		}
	}
	if !listed {
		return
	}
	if e.person != nil {
		to := e.person.Account
		past.Person, past.Amount = e.person.ID, cents(e.person.Net)
		past.In = to == "" || to == checking
		past.Outside = !past.In
	} else {
		from, to := e.pay.From, toOf(e.pay, checking)
		past.Payment, past.Amount = e.pay.ID, cents(e.amt)
		past.In = (e.pay.Payer != "" || from != "" && from != checking) && to == checking
		past.Outside = (e.pay.Payer != "" || from != "" && from != checking) && !past.In
	}
	pr.v.Since = append(pr.v.Since, past)
}

// loanInterestSince: a loan's balance typed in is what is left of it; the
// interest since its last payment before that day is owed too, and the next
// pays it. It also notes the cards paid in full, which pay no interest.
func (pr *projection) loanInterestSince() {
	p := pr.p
	pr.inFull = map[string]bool{}
	for _, x := range p.Payments {
		if x.Card != "" {
			pr.inFull[x.Card] = true
		}
	}
	paidOn := map[string]time.Time{}
	for _, x := range p.Payments {
		t, ok := pr.typed[x.To]
		if !ok || pr.kind[x.To] != Loan || pr.papered[x.To] {
			continue
		}
		for _, d := range p.Dates(x.Schedule, t.AddDate(0, 0, -62), t) {
			if d.After(paidOn[x.To]) {
				paidOn[x.To] = d
			}
		}
	}
	for _, a := range p.Accounts {
		if last, ok := paidOn[a.ID]; ok && a.Rate > 0 {
			pr.bal[a.ID] += pr.bal[a.ID] * a.Rate / 100 / 365 * (pr.typed[a.ID].Sub(last).Hours() / 24)
		}
	}
}

// cardSpending: spending on a card that the plan does not list, a card
// payment's usual amount, a day at a time from one payment to the next, so
// the card owes it when the next is paid. It also counts checking's paydays
// ahead: a period starts at each.
func (pr *projection) cardSpending() {
	for _, x := range pr.p.Payments {
		if x.Card == "" || x.Amount <= 0 {
			continue
		}
		var last time.Time
		for _, d := range pr.p.Dates(x.Schedule, pr.start, pr.end) {
			if !d.After(pr.typed[x.Card]) {
				continue
			}
			if !last.IsZero() {
				pr.spends = append(pr.spends, spend{x.Card, last, d, x.Amount / (d.Sub(last).Hours() / 24)})
			}
			last = d
		}
	}
	checking := pr.v.Checking
	for i := range pr.events {
		e := &pr.events[i]
		if e.person != nil && !e.day.Before(pr.today) && pr.counts(e, checking) && (e.person.Account == "" || e.person.Account == checking) {
			pr.checks++
		}
	}
}

// readViews: what the screen shows beside the days, which the balances as
// they go do not change: budgets, recurring finds, worth, and what's due.
func (pr *projection) readViews() {
	p, l, today, v := pr.p, pr.l, pr.today, &pr.v
	v.Categories = p.Categories
	if len(v.Categories) == 0 {
		v.Categories = DefaultCategories()
	}
	v.Budgets = budgetsNow(p, v.Categories, l, today)
	v.Unbudgeted = budgetRest(p, v.Categories, l, today)
	v.BudgetIdeas = budgetIdeas(v.Categories, l, today)
	v.Found = findRecurring(p, l, today)
	v.Worth = worth(p, today)
	v.WorthEstimated, v.WorthBack = worthBack(p, l, today)
	v.Next = nextDays(p, today)
	v.Last = lastDays(p, today)
	v.Dues = dueDays(p, today)
	pr.monthOn = today.AddDate(0, 1, 0)
	pr.yearOn = today.AddDate(1, 0, 0) // the calendar reads this far (Later)
}

// open starts a period at k: at a payday, or now (pd nil).
func (pr *projection) open(k string, pd *Payday, carried float64) {
	pr.per = &Period{Now: pd == nil, Start: k, Pay: pd, Carried: cents(carried), Rows: []Row{}}
}

// shut ends the open period the day before d, if one is open.
func (pr *projection) shut(d time.Time) {
	per := pr.per
	if per == nil {
		return
	}
	per.Last = dateOf(d.AddDate(0, 0, -1))
	per.In, per.Out, per.Saved = cents(per.In), cents(per.Out), cents(per.Saved)
	per.Left = cents(pr.bal[pr.v.Checking])
	per.Accounts = rounded(pr.bal)
	pr.v.Periods = append(pr.v.Periods, *per)
	pr.per = nil
}

// cardDue is the day a card is next paid from d on: the first day of a
// payment that pays its balance (a card paid each paycheck's included), ""
// when the plan pays it with none.
func (pr *projection) cardDue(card string, d time.Time) string {
	due := ""
	for _, x := range pr.p.Payments {
		if x.Card != card {
			continue
		}
		if ds := pr.p.Dates(x.Schedule, d, d.AddDate(0, 0, 62)); len(ds) > 0 && (due == "" || dateOf(ds[0]) < due) {
			due = dateOf(ds[0])
		}
	}
	return due
}

// note records a change to checking in the working of the two checking
// figures, as it happens, until the next paycheck into it has landed.
func (pr *projection) note(d time.Time, s Step, before float64) {
	n := pr.bal[pr.v.Checking] - before
	if !pr.recording || math.Abs(n) < 0.005 {
		return
	}
	s.Date, s.After = dateOf(d), cents(pr.bal[pr.v.Checking])
	if last := len(pr.trail) - 1; s.Interest && last >= 0 && pr.trail[last].Interest {
		// A day's interest is one row with the days before it.
		pr.trail[last].Amount += n
		pr.trail[last].Date, pr.trail[last].After = s.Date, s.After
		return
	}
	s.Amount = n
	pr.trail = append(pr.trail, s)
}

// settle is a working's steps, each in cents.
func settle(steps []Step) []Step {
	out := append([]Step{}, steps...)
	for i := range out {
		out[i].Amount = cents(out[i].Amount)
	}
	return out
}

// run reads each day: its paychecks, then its payments, then a day's
// interest. Before today only what a balance does not hold yet counts. From
// today a paycheck into checking closes the period before it and opens its
// own, until there are periods after now; with none ahead, now runs a
// month, so the payments still show. The chart goes on to its last day.
func (pr *projection) run() {
	pr.recording = pr.v.Checking != ""
	if pr.recording {
		pr.v.CheckingNow = &Working{From: dateOf(pr.typed[pr.v.Checking]), Start: cents(pr.bal[pr.v.Checking])}
	}
	for d := pr.start; d.Before(pr.end); d = d.AddDate(0, 0, 1) {
		if !pr.day(d) {
			break
		}
	}
}

// day reads one day; false once nothing more is needed.
func (pr *projection) day(d time.Time) bool {
	v, checking := &pr.v, pr.v.Checking
	k := dateOf(d)
	ahead := !d.Before(pr.today)
	pr.ledgerDay(d, k)
	if d.Equal(pr.today) {
		v.Start = rounded(pr.bal)
		if v.CheckingNow != nil {
			pr.nowAt = len(pr.trail)
			v.CheckingNow.Date, v.CheckingNow.Steps, v.CheckingNow.Result = k, settle(pr.trail), cents(pr.bal[checking])
		}
	}
	var todays []*event
	for ; pr.nextEvent < len(pr.events) && !pr.events[pr.nextEvent].day.After(d); pr.nextEvent++ {
		todays = append(todays, &pr.events[pr.nextEvent])
	}
	carried := pr.bal[checking] // before the day's paychecks
	for _, sp := range pr.spends {
		if d.After(sp.from) && !d.After(sp.to) && d.After(pr.typed[sp.card]) {
			move(pr.bal, pr.kind, sp.card, -sp.daily)
		}
	}
	pd, into := pr.payday(todays, k, ahead)
	if into {
		pr.shut(d)
	}
	pr.paychecks(d, todays)
	// The next paycheck into checking is in: the second figure's working ends.
	if into && pr.recording && v.AfterPay == nil {
		v.AfterPay = &Working{Date: k, From: dateOf(pr.today), Start: v.Start[checking], Steps: settle(pr.trail[pr.nowAt:]), Result: cents(pr.bal[checking])}
		pr.recording = false
	}
	var ev []Event
	if ahead {
		if into {
			if len(v.Periods) <= pr.periods {
				pr.open(k, pd, carried)
			}
			ev = append(ev, Event{People: pd.People, Amount: pd.Amount})
		} else if d.Equal(pr.today) {
			pr.open(k, nil, carried)
		} else if pr.checks == 0 && d.Equal(pr.monthOn) {
			pr.shut(d)
		}
		if pr.per != nil && into {
			pr.per.In += pd.Amount
		}
		if pr.per == nil && len(v.Days) >= chartDays && len(v.Paydays) >= pr.periods && !d.Before(pr.yearOn) {
			return false
		}
	}
	ev, charges := pr.payments(d, todays, ahead, ev)
	pr.interest(d, k, ahead)
	pr.chart(d, k, ahead, ev, charges)
	return true
}

// ledgerDay: what the ledger says happened that day, on each account whose
// balance was typed in before it (today's is in today's start).
func (pr *projection) ledgerDay(d time.Time, k string) {
	for _, t := range pr.happened[k] {
		before := pr.bal[pr.v.Checking]
		for _, sd := range txSides(t) {
			if tt, ok := pr.typed[sd.account]; ok && d.After(tt) {
				move(pr.bal, pr.kind, sd.account, sd.amount)
			}
		}
		pr.note(d, Step{Transaction: t.ID, Name: t.Payee}, before)
	}
}

// payday is the day's paychecks: a payday, when anything of them counts.
// into says one goes into checking, which closes the period before it.
func (pr *projection) payday(todays []*event, k string, ahead bool) (pd *Payday, into bool) {
	checking := pr.v.Checking
	for _, e := range todays {
		if e.person == nil || !ahead {
			continue
		}
		counted := false
		for _, s := range pr.sides(e) {
			counted = counted || pr.counts(e, s.account)
		}
		if !counted {
			continue
		}
		if pd == nil {
			pd = &Payday{Date: k}
		}
		pd.People = append(pd.People, e.person.ID)
		pd.Total += e.person.Net
		if to := e.person.Account; (to == "" || to == checking) && pr.counts(e, checking) {
			pd.Amount += e.person.Net
			into = true
		}
		if e.why != "" {
			pd.Moved = append(pd.Moved, Moved{Person: e.person.ID, From: dateOf(e.due), Why: e.why})
		}
	}
	if pd != nil {
		pd.Amount, pd.Total = cents(pd.Amount), cents(pd.Total)
		if len(pr.v.Paydays) < pr.periods {
			pr.v.Paydays = append(pr.v.Paydays, *pd)
		}
	}
	return pd, into
}

// paychecks: the day's paychecks land.
func (pr *projection) paychecks(d time.Time, todays []*event) {
	for _, e := range todays {
		if e.person == nil {
			continue
		}
		pr.list(e)
		before := pr.bal[pr.v.Checking]
		for _, s := range pr.sides(e) {
			if pr.counts(e, s.account) {
				move(pr.bal, pr.kind, s.account, s.amount)
			}
		}
		pr.note(d, Step{People: []string{e.person.ID}}, before)
	}
}

// payments: the day's payments, in the open period's rows; it returns the
// day's events and card charges for the calendar.
func (pr *projection) payments(d time.Time, todays []*event, ahead bool, ev []Event) ([]Event, []Event) {
	var charges []Event
	for _, e := range todays {
		if e.pay == nil {
			continue
		}
		// A card's payment pays what it owes then; nothing owed, no row.
		if e.pay.Card != "" && pr.counts(e, e.pay.Card) {
			e.amt = pr.bal[e.pay.Card]
		}
		if e.amt < 0.005 {
			continue
		}
		pr.list(e)
		before := pr.bal[pr.v.Checking]
		r, event, counted := pay(e, pr.sides(e), pr.bal, pr.kind, pr.v.Checking, func(a string) bool { return pr.counts(e, a) })
		pr.note(d, Step{Payment: e.pay.ID}, before)
		if !counted || !ahead {
			continue
		}
		r.Late = e.waiting && e.was.Before(pr.today)
		if event != nil && event.Card != "" {
			event.Due = pr.cardDue(event.Card, d)
			charges = append(charges, *event)
		} else if event != nil {
			ev = append(ev, *event)
		}
		per := pr.per
		if per == nil {
			continue
		}
		if r.Into {
			per.In += r.Amount
		} else if !r.Outside {
			per.Out += r.Amount
			if r.Saved {
				per.Saved += r.Amount
			}
		}
		per.Rows = append(per.Rows, r)
	}
	return ev, charges
}

// interest: a day's interest, earned on savings, charged on a loan, and on
// a card that carries a balance (one paid in full each time pays none). A
// loan read from its papers owes what they say after each payment due.
func (pr *projection) interest(d time.Time, k string, ahead bool) {
	before := pr.bal[pr.v.Checking]
	for _, a := range pr.p.Accounts {
		if pr.papered[a.ID] {
			rows := pr.dueAhead[a.ID]
			for len(rows) > 0 && rows[0].Date <= k {
				pr.owing[a.ID], rows = rows[0].After, rows[1:]
			}
			pr.bal[a.ID], pr.dueAhead[a.ID] = pr.owing[a.ID], rows
			continue
		}
		if a.Rate > 0 && !pr.inFull[a.ID] && (ahead || d.After(pr.typed[a.ID])) {
			pr.bal[a.ID] += pr.bal[a.ID] * a.Rate / 100 / 365
		}
	}
	pr.note(d, Step{Interest: true}, before)
}

// chart: a day ahead goes on the chart while it has room, on the calendar
// (Later) after, up to a year on; and its holiday, if any.
func (pr *projection) chart(d time.Time, k string, ahead bool, ev, charges []Event) {
	v := &pr.v
	if ahead && len(v.Days) >= chartDays && d.Before(pr.yearOn) && len(ev)+len(charges) > 0 {
		v.Later = append(v.Later, Day{Date: k, Events: ev, Charges: charges})
	}
	if ahead && (len(v.Days) < chartDays || d.Before(pr.yearOn)) {
		if len(v.Days) < chartDays {
			v.Days = append(v.Days, Day{Date: k, Balance: cents(pr.bal[v.Checking]), Events: ev, Charges: charges})
		}
		if h := HolidayIn(d, pr.p.Holidays); h != "" {
			if v.Holidays == nil {
				v.Holidays = map[string]string{}
			}
			v.Holidays[k] = h
		}
	}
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
			ev := event{was: d, key: "pay:" + e.ID + ":" + dateOf(d), person: e, why: why, due: due}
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
