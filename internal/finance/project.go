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
	end := today.AddDate(0, 0, horizon)
	v := View{Plan: p, Today: dateOf(today), Since: []Past{}, Periods: []Period{}, Paydays: []Payday{}, Days: []Day{}}
	// A car with its purchase is worth what it is read to be today; an
	// account kept in another currency is read in the plan's, its
	// transactions too; a card paid off with each paycheck is read as a
	// payment of its own. The plan the screen keeps (v.Plan) stays as saved.
	p = p.carsNow(today)
	l = l.from(p.TrackFrom).inHome(p)
	p = p.inHome()
	// A card paid off with each paycheck with no spending typed in pays,
	// after its first payday, what the ledger says goes on it.
	v.CardSpend = p.cardSpend(l, today)
	p = p.withCardSpend(v.CardSpend)
	p.Payments = p.WithCards()
	for _, a := range p.Accounts {
		if a.Kind == Checking {
			v.Checking = a.ID
			break
		}
	}
	kind := map[string]string{}
	bal := map[string]float64{}
	// The day each balance was typed in: its own, the plan's, or today when
	// neither says; never after today, nor more than a horizon before.
	typed := map[string]time.Time{}
	start := today
	for _, a := range p.Accounts {
		kind[a.ID] = a.Kind
		bal[a.ID] = a.Balance
		if a.Kind == Card {
			bal[a.ID] = a.Owed()
		}
		t, said := today, false
		for _, s := range []string{a.Updated, p.Updated} {
			if d, err := day(s, loc); err == nil {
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
		typed[a.ID] = t
		if t.Before(start) {
			start = t
		}
		if said && (a.Kind == Checking || a.Kind == Card) && (v.Typed == "" || dateOf(t) < v.Typed) {
			v.Typed = dateOf(t)
		}
	}
	// A loan read from its papers owes, at the start of today, what they
	// say after the payments due before it: as if typed in this morning.
	// Ahead it owes what they say after each payment due, whatever the plan
	// pays into it (one half of a payment split with someone the plan
	// doesn't list, say), so it falls as the Loans card says.
	papered := map[string]bool{}
	owing := map[string]float64{}
	dueAhead := map[string][]Installment{}
	for _, a := range p.Accounts {
		if rows, made, owed, ok := papers(p, a, today); ok {
			bal[a.ID], typed[a.ID], papered[a.ID] = owed, today, true
			owing[a.ID], dueAhead[a.ID] = owed, rows[made:]
		}
	}
	inBalance := map[string]bool{}
	for _, k := range p.InBalance {
		inBalance[k] = true
	}
	// counts says whether an event moves an account's balance as typed in:
	// one after the day it was typed in, or any day for one waiting. On
	// that day a paycheck is taken to be in it (balances are typed once the
	// pay is there), and a payment still comes out unless the household
	// said the balance has it (Plan.InBalance).
	counts := func(e *event, account string) bool {
		t, ok := typed[account]
		if e.waiting || !ok || e.was.After(t) {
			return true
		}
		return e.pay != nil && e.was.Equal(t) && !inBalance[e.key]
	}
	waiting := map[string]bool{}
	for _, k := range p.Waiting {
		waiting[k] = true
	}
	events := events(p, v.Checking, start, today, end, bal, typed, waiting)
	events, v.Paid = matchLedger(p, events, l.Transactions, start, loc)
	happened := map[string][]Transaction{}
	for _, t := range l.Transactions {
		if t.Date <= dateOf(today) {
			happened[t.Date] = append(happened[t.Date], t)
		}
	}

	// What each does, to which accounts.
	sides := func(e *event) []side {
		if e.person != nil {
			to := e.person.Account
			if to == "" {
				to = v.Checking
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
			return []side{{toOf(e.pay, v.Checking), e.amt}}
		}
		from := e.pay.From
		if from == "" {
			from = v.Checking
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

	// list adds one dated on or before today to Since when a balance is
	// taken to hold it (or it waits), with its amount as counted.
	list := func(e *event) {
		if e.was.After(today) {
			return
		}
		past := Past{Key: e.key, Date: dateOf(e.was), Waiting: e.waiting, Typed: !e.waiting, InBalance: e.pay != nil && !e.waiting && inBalance[e.key]}
		listed := e.waiting
		for _, s := range sides(e) {
			t, ok := typed[s.account]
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
			past.In = to == "" || to == v.Checking
			past.Outside = !past.In
		} else {
			from, to := e.pay.From, toOf(e.pay, v.Checking)
			past.Payment, past.Amount = e.pay.ID, cents(e.amt)
			past.In = (e.pay.Payer != "" || from != "" && from != v.Checking) && to == v.Checking
			past.Outside = (e.pay.Payer != "" || from != "" && from != v.Checking) && !past.In
		}
		v.Since = append(v.Since, past)
	}

	// Cards paid in full: no interest.
	inFull := map[string]bool{}
	for _, x := range p.Payments {
		if x.Card != "" {
			inFull[x.Card] = true
		}
	}
	// A loan's balance typed in is what is left of it; the interest since
	// its last payment before that day is owed too, and the next pays it.
	paidOn := map[string]time.Time{}
	for _, x := range p.Payments {
		t, ok := typed[x.To]
		if !ok || kind[x.To] != Loan || papered[x.To] {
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
			bal[a.ID] += bal[a.ID] * a.Rate / 100 / 365 * (typed[a.ID].Sub(last).Hours() / 24)
		}
	}

	// Spending on a card that the plan does not list: a card payment's
	// usual amount, a day at a time from one payment to the next, so the
	// card owes it when the next is paid.
	type spend struct {
		card     string
		from, to time.Time // after from, through to
		daily    float64
	}
	var spends []spend
	for _, x := range p.Payments {
		if x.Card == "" || x.Amount <= 0 {
			continue
		}
		var last time.Time
		for _, d := range p.Dates(x.Schedule, start, end) {
			if !d.After(typed[x.Card]) {
				continue
			}
			if !last.IsZero() {
				spends = append(spends, spend{x.Card, last, d, x.Amount / (d.Sub(last).Hours() / 24)})
			}
			last = d
		}
	}

	// Checking's paydays ahead: a period starts at each.
	checks := 0
	for i := range events {
		e := &events[i]
		if e.person != nil && !e.day.Before(today) && counts(e, v.Checking) && (e.person.Account == "" || e.person.Account == v.Checking) {
			checks++
		}
	}

	// Each day: its paychecks, then its payments, then a day's interest.
	// Before today only what a balance does not hold yet counts. From today
	// a paycheck into checking closes the period before it and opens its
	// own, until there are periods after now; with none ahead, now runs a
	// month, so the payments still show. The chart goes on to its last day.
	var per *Period
	open := func(k string, pd *Payday, carried float64) {
		per = &Period{Now: pd == nil, Start: k, Pay: pd, Carried: cents(carried), Rows: []Row{}}
	}
	shut := func(d time.Time) {
		if per == nil {
			return
		}
		per.Last = dateOf(d.AddDate(0, 0, -1))
		per.In, per.Out, per.Saved = cents(per.In), cents(per.Out), cents(per.Saved)
		per.Left = cents(bal[v.Checking])
		per.Accounts = rounded(bal)
		v.Periods = append(v.Periods, *per)
		per = nil
	}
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
	monthOn := today.AddDate(0, 1, 0)
	yearOn := today.AddDate(1, 0, 0) // the calendar reads this far (Later)
	// cardDue is the day a card is next paid from d on: the first day of a
	// payment that pays its balance (a card paid each paycheck's included),
	// "" when the plan pays it with none.
	cardDue := func(card string, d time.Time) string {
		due := ""
		for _, x := range p.Payments {
			if x.Card != card {
				continue
			}
			if ds := p.Dates(x.Schedule, d, d.AddDate(0, 0, 62)); len(ds) > 0 && (due == "" || dateOf(ds[0]) < due) {
				due = dateOf(ds[0])
			}
		}
		return due
	}
	// The working of the two checking figures: each change to checking, as
	// it happens, until the next paycheck into it has landed.
	var trail []Step
	recording := v.Checking != ""
	note := func(d time.Time, s Step, before float64) {
		n := bal[v.Checking] - before
		if !recording || math.Abs(n) < 0.005 {
			return
		}
		s.Date, s.After = dateOf(d), cents(bal[v.Checking])
		if last := len(trail) - 1; s.Interest && last >= 0 && trail[last].Interest {
			// A day's interest is one row with the days before it.
			trail[last].Amount += n
			trail[last].Date, trail[last].After = s.Date, s.After
			return
		}
		s.Amount = n
		trail = append(trail, s)
	}
	settle := func(steps []Step) []Step {
		out := append([]Step{}, steps...)
		for i := range out {
			out[i].Amount = cents(out[i].Amount)
		}
		return out
	}
	if recording {
		v.CheckingNow = &Working{From: dateOf(typed[v.Checking]), Start: cents(bal[v.Checking])}
	}
	nowAt := 0
	next := 0
	for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
		k := dateOf(d)
		ahead := !d.Before(today)
		// What the ledger says happened that day, on each account whose
		// balance was typed in before it (today's is in today's start).
		for _, t := range happened[k] {
			before := bal[v.Checking]
			for _, sd := range txSides(t) {
				if tt, ok := typed[sd.account]; ok && d.After(tt) {
					move(bal, kind, sd.account, sd.amount)
				}
			}
			note(d, Step{Transaction: t.ID, Name: t.Payee}, before)
		}
		if d.Equal(today) {
			v.Start = rounded(bal)
			if v.CheckingNow != nil {
				nowAt = len(trail)
				v.CheckingNow.Date, v.CheckingNow.Steps, v.CheckingNow.Result = k, settle(trail), cents(bal[v.Checking])
			}
		}
		var todays []*event
		for ; next < len(events) && !events[next].day.After(d); next++ {
			todays = append(todays, &events[next])
		}
		carried := bal[v.Checking] // before the day's paychecks
		for _, sp := range spends {
			if d.After(sp.from) && !d.After(sp.to) && d.After(typed[sp.card]) {
				move(bal, kind, sp.card, -sp.daily)
			}
		}
		// The day's paychecks: a payday, when anything of them counts. One
		// into checking closes the period before it, then they land.
		var pd *Payday
		into := false
		for _, e := range todays {
			if e.person == nil || !ahead {
				continue
			}
			counted := false
			for _, s := range sides(e) {
				counted = counted || counts(e, s.account)
			}
			if !counted {
				continue
			}
			if pd == nil {
				pd = &Payday{Date: k}
			}
			pd.People = append(pd.People, e.person.ID)
			pd.Total += e.person.Net
			if to := e.person.Account; (to == "" || to == v.Checking) && counts(e, v.Checking) {
				pd.Amount += e.person.Net
				into = true
			}
			if e.why != "" {
				pd.Moved = append(pd.Moved, Moved{Person: e.person.ID, From: dateOf(e.due), Why: e.why})
			}
		}
		if pd != nil {
			pd.Amount, pd.Total = cents(pd.Amount), cents(pd.Total)
			if len(v.Paydays) < periods {
				v.Paydays = append(v.Paydays, *pd)
			}
		}
		if into {
			shut(d)
		}
		for _, e := range todays {
			if e.person == nil {
				continue
			}
			list(e)
			before := bal[v.Checking]
			for _, s := range sides(e) {
				if counts(e, s.account) {
					move(bal, kind, s.account, s.amount)
				}
			}
			note(d, Step{People: []string{e.person.ID}}, before)
		}
		// The next paycheck into checking is in: the second figure's working ends.
		if into && recording && v.AfterPay == nil {
			v.AfterPay = &Working{Date: k, From: dateOf(today), Start: v.Start[v.Checking], Steps: settle(trail[nowAt:]), Result: cents(bal[v.Checking])}
			recording = false
		}
		var ev, charges []Event
		if ahead {
			if into {
				if len(v.Periods) <= periods {
					open(k, pd, carried)
				}
				ev = append(ev, Event{People: pd.People, Amount: pd.Amount})
			} else if d.Equal(today) {
				open(k, nil, carried)
			} else if checks == 0 && d.Equal(monthOn) {
				shut(d)
			}
			if per != nil && into {
				per.In += pd.Amount
			}
			if per == nil && len(v.Days) >= chartDays && len(v.Paydays) >= periods && !d.Before(yearOn) {
				break
			}
		}
		// The day's payments.
		for _, e := range todays {
			if e.pay == nil {
				continue
			}
			// A card's payment pays what it owes then; nothing owed, no row.
			if e.pay.Card != "" && counts(e, e.pay.Card) {
				e.amt = bal[e.pay.Card]
			}
			if e.amt < 0.005 {
				continue
			}
			list(e)
			before := bal[v.Checking]
			r, event, counted := pay(e, sides(e), bal, kind, v.Checking, func(a string) bool { return counts(e, a) })
			note(d, Step{Payment: e.pay.ID}, before)
			if !counted || !ahead {
				continue
			}
			r.Late = e.waiting && e.was.Before(today)
			if event != nil && event.Card != "" {
				event.Due = cardDue(event.Card, d)
				charges = append(charges, *event)
			} else if event != nil {
				ev = append(ev, *event)
			}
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
		// A day's interest: earned on savings, charged on a loan, and on a
		// card that carries a balance (one paid in full each time pays none).
		before := bal[v.Checking]
		for _, a := range p.Accounts {
			if papered[a.ID] {
				rows := dueAhead[a.ID]
				for len(rows) > 0 && rows[0].Date <= k {
					owing[a.ID], rows = rows[0].After, rows[1:]
				}
				bal[a.ID], dueAhead[a.ID] = owing[a.ID], rows
				continue
			}
			if a.Rate > 0 && !inFull[a.ID] && (ahead || d.After(typed[a.ID])) {
				bal[a.ID] += bal[a.ID] * a.Rate / 100 / 365
			}
		}
		note(d, Step{Interest: true}, before)
		if ahead && len(v.Days) >= chartDays && d.Before(yearOn) && len(ev)+len(charges) > 0 {
			v.Later = append(v.Later, Day{Date: k, Events: ev, Charges: charges})
		}
		if ahead && (len(v.Days) < chartDays || d.Before(yearOn)) {
			if len(v.Days) < chartDays {
				v.Days = append(v.Days, Day{Date: k, Balance: cents(bal[v.Checking]), Events: ev, Charges: charges})
			}
			if h := HolidayIn(d, p.Holidays); h != "" {
				if v.Holidays == nil {
					v.Holidays = map[string]string{}
				}
				v.Holidays[k] = h
			}
		}
	}
	v.Before = paydaysBefore(p, v.Checking, today)
	// The goals, once today's balances and the paydays ahead are read.
	v.Goals = goalsNow(p, v.Start, v.Paydays, today)
	v.Loans = loansNow(p, v.Start, today)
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
