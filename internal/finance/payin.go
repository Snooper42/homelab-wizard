package finance

import (
	"math"
	"slices"
	"strings"
	"time"
)

// PayIn is a paycheck the ledger has: the transaction it came in as takes
// the place of that payday in the plan, so it is never counted twice.
type PayIn struct {
	Person      string  `json:"person"`
	Due         string  `json:"due"`  // its payday
	Date        string  `json:"date"` // the transaction's
	Amount      float64 `json:"amount"`
	Planned     float64 `json:"planned"`
	Transaction string  `json:"transaction"`
}

// PayDue is a payday of the last two weeks, today included, the ledger has
// no paycheck for: the plan counts it as it comes, and Recurring offers to
// add it.
type PayDue struct {
	Person string  `json:"person"`
	Due    string  `json:"due"`
	Amount float64 `json:"amount"`
}

const (
	// payNear is how many days from a payday a paycheck may come in and be
	// that day's; payFar, when the household said whose it is.
	payNear, payFar = 4, 10
	// payAsk is how far back a payday with no paycheck is asked about.
	payAsk = 14
)

// payKey names a person's payday, as in Plan.Waiting and Plan.Skipped.
func payKey(person, date string) string { return "pay:" + person + ":" + date }

// paydays are a person's paydays from one day to another, each on the day
// the bank pays it.
func (p Plan) paydays(e *Earner, from, to time.Time) []time.Time {
	var out []time.Time
	for _, due := range e.Schedule.Back(from.AddDate(0, 0, -10)).Dates(from.AddDate(0, 0, -10), to.AddDate(0, 0, 10)) {
		if d, _ := BankDayIn(due, p.Holidays); !d.Before(from) && !d.After(to) && !slices.ContainsFunc(out, d.Equal) {
			out = append(out, d)
		}
	}
	return out
}

// paycheckWords are what a paycheck is called, in its payee or category.
var paycheckWords = []string{"paycheck", "payroll", "salary", "wages", "direct dep", "dir dep", "payday"}

// matchPay finds the paycheck each payday came in as: money into the
// person's account near the day, said to be theirs (Transaction.Pay), or
// for the same amount, or called a paycheck and for about as much. Those
// said go first; each payday has one, and each transaction is one.
func matchPay(p Plan, checking string, txs []Transaction, today time.Time) []PayIn {
	var out []PayIn
	taken := map[string]bool{}
	for _, said := range []bool{true, false} {
		for _, t := range txs {
			if t.Amount <= 0 || t.To != "" || t.Payment != "" || said != (t.Pay != "") || !said && t.NotPlanned {
				continue
			}
			on, err := day(t.Date, today.Location())
			if err != nil || on.After(today) {
				continue
			}
			words := strings.ToLower(t.Payee + " " + t.Category)
			called := slices.ContainsFunc(paycheckWords, func(w string) bool { return strings.Contains(words, w) })
			window := payNear
			if said {
				window = payFar
			}
			var best *PayIn
			var worst float64
			for i := range p.People {
				e := &p.People[i]
				if said && e.ID != t.Pay || !said && t.Account != e.Account && (e.Account != "" || t.Account != checking) {
					continue
				}
				named := e.Name != "" && strings.Contains(words, strings.ToLower(e.Name))
				for _, d := range p.paydays(e, on.AddDate(0, 0, -window), on.AddDate(0, 0, window)) {
					net := e.On(d).Net
					off := math.Abs(t.Amount - net)
					if taken[payKey(e.ID, dateOf(d))] || net <= 0 || !said && off >= 1 && !(called && off <= net/2) {
						continue
					}
					// Whose it is by name, then by the amount, then the nearest day.
					far := off/net*100 + math.Abs(on.Sub(d).Hours()/24)/100
					if !named {
						far += 1000
					}
					if best == nil || far < worst {
						best, worst = &PayIn{Person: e.ID, Due: dateOf(d), Date: t.Date, Amount: cents(t.Amount), Planned: cents(net), Transaction: t.ID}, far
					}
				}
			}
			if best != nil {
				taken[payKey(best.Person, best.Due)] = true
				out = append(out, *best)
			}
		}
	}
	return out
}

// payDues are the paydays of the last two weeks with no paycheck in the
// ledger, the oldest first, but those skipped.
func payDues(p Plan, in []PayIn, today time.Time) []PayDue {
	var out []PayDue
	for i := range p.People {
		e := &p.People[i]
		for _, d := range p.paydays(e, today.AddDate(0, 0, -payAsk), today) {
			k, net := dateOf(d), cents(e.On(d).Net)
			if net <= 0 || k < e.Schedule.Start || slices.Contains(p.Skipped, payKey(e.ID, k)) ||
				slices.ContainsFunc(in, func(x PayIn) bool { return x.Person == e.ID && x.Due == k }) {
				continue
			}
			out = append(out, PayDue{Person: e.ID, Due: k, Amount: net})
		}
	}
	slices.SortStableFunc(out, func(a, b PayDue) int { return strings.Compare(a.Due, b.Due) })
	return out
}

// arrive marks each payday whose paycheck is in the ledger: what it pays
// into its account is the transaction's to say, and only its deductions
// (a 401(k)) still go where they go. One the household said is not in the
// balance yet (waiting) still counts when its transaction can't: dated on
// or before the day the balance was typed in.
func (pr *projection) arrive() {
	in := map[string]PayIn{}
	for _, x := range pr.v.PayIn {
		in[payKey(x.Person, x.Due)] = x
	}
	for i := range pr.events {
		e := &pr.events[i]
		if e.person == nil {
			continue
		}
		x, ok := in[e.key]
		if !ok {
			continue
		}
		to := e.person.Account
		if to == "" {
			to = pr.v.Checking
		}
		on, err := day(x.Date, pr.loc)
		typed, known := pr.typed[to]
		e.arrived = !e.waiting || err == nil && known && on.After(typed)
	}
}
