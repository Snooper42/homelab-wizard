package finance

import (
	"math"
	"sort"
	"strings"
	"time"
)

// Owing is money the household waits to have back: a return, a refund, what a friend will send. It is gone from the
// list once a transaction brings it.
type Owing struct {
	// Transaction is what it was paid in, by ID.
	Transaction string  `json:"transaction"`
	Payee       string  `json:"payee"`
	Institution string  `json:"institution,omitempty"`
	Amount      float64 `json:"amount"`
	// By is the day it should be here (YYYY-MM-DD); empty, none was said.
	By string `json:"by,omitempty"`
}

// waitingFor is what the ledger still waits to have back, the first due first. Each amount is ended by money in from
// the same place, that much, on that day or after; one arrival ends one wait.
func waitingFor(l Ledger) []Owing {
	used := map[int]bool{}
	var out []Owing
	for _, t := range l.Transactions {
		if t.Back <= 0 {
			continue
		}
		came := false
		for i, in := range l.Transactions {
			if used[i] || in.Amount <= 0 || in.To != "" || in.Date < t.Date || math.Abs(in.Amount-t.Back) >= 0.005 || !samePlace(in.Payee, t.Payee) {
				continue
			}
			used[i], came = true, true
			break
		}
		if !came {
			out = append(out, Owing{Transaction: t.ID, Payee: t.Payee, Institution: t.Institution, Amount: t.Back, By: t.BackBy})
		}
	}
	// No day said comes last.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].By, out[j].By
		return a != "" && (b == "" || a < b)
	})
	return out
}

// samePlace: one name starts the other, letters and digits only ("Target" and "TARGET 00012", never "Targeted Ads").
func samePlace(a, b string) bool {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r < 128 })
	}
	x, y := words(a), words(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(x) == 0 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// maxNotice is the longest notice to cancel, in days.
const maxNotice = 180

// cancelAhead are the days before the last day to cancel that a reminder comes: a week, to decide, and the day before.
var cancelAhead = []int{7, 1}

// CancelBy is a payment that renews by itself unless it is cancelled in time.
type CancelBy struct {
	Payment string `json:"payment"`
	// By is the last day to cancel, and Renews the day it is charged again (both YYYY-MM-DD).
	By     string `json:"by"`
	Renews string `json:"renews"`
}

// cancelBy is each payment with a notice that can still be cancelled before it next renews, the soonest first. One the
// household keeps past that renewal, one that ends before it, and one whose last day is gone are left out.
func cancelBy(p Plan, next map[string]string, today time.Time) []CancelBy {
	var out []CancelBy
	for _, x := range p.Payments {
		renews, err := day(next[x.ID], today.Location())
		if x.Notice == 0 || err != nil || x.Kept == next[x.ID] {
			continue
		}
		if by := dateOf(renews.AddDate(0, 0, -x.Notice)); by >= dateOf(today) {
			out = append(out, CancelBy{Payment: x.ID, By: by, Renews: next[x.ID]})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].By < out[j].By })
	return out
}

// chaseAhead is how many days before a free trial's first charge its reminder comes: time to cancel.
const chaseAhead = 2

// chase is the reminders of what to follow up: a trial about to be charged for, and money not back on its day, then
// each week after.
func chase(v View, day0 time.Time, money func(float64) string) []Reminder {
	var out []Reminder
	for _, x := range v.Plan.Payments {
		if x.Trial && x.Schedule.Start == dateOf(day0.AddDate(0, 0, chaseAhead)) {
			out = append(out, Reminder{RemindChase, x.Name + "'s free trial ends in 2 days", "Then it is " + money(x.Amount) + ". Cancel before " + day0.AddDate(0, 0, chaseAhead).Format("Mon, Jan 2") + " if you don't want it."})
		}
	}
	names := map[string]Payment{}
	for _, x := range v.Plan.Payments {
		names[x.ID] = x
	}
	for _, c := range v.CancelBy {
		for _, n := range cancelAhead {
			if c.By != dateOf(day0.AddDate(0, 0, n)) {
				continue
			}
			x, when := names[c.Payment], "in a week"
			if n == 1 {
				when = "tomorrow"
			}
			renews, _ := day(c.Renews, day0.Location())
			out = append(out, Reminder{RemindChase, "Last day to cancel " + x.Name + " is " + when, "Cancel by " + day0.AddDate(0, 0, n).Format("Mon, Jan 2") + ", or it renews on " + renews.Format("Mon, Jan 2") + " for " + money(x.Amount) + "."})
		}
	}
	for _, o := range v.Back {
		by, err := day(o.By, day0.Location())
		if err != nil {
			continue
		}
		if late := int(math.Round(day0.Sub(by).Hours() / 24)); late >= 0 && late%7 == 0 {
			out = append(out, Reminder{RemindChase, money(o.Amount) + " back from " + o.Payee + "?", "It was due by " + by.Format("Mon, Jan 2") + ". Finances stops asking once it's in."})
		}
	}
	return out
}
