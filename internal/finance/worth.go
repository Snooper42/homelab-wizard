package finance

import (
	"time"
)

// worth is net worth each day from the first point in any account's
// History through today, each account at its last point on or before the
// day: before its first, at its first, and with none, at its balance. At
// most keptDays; none when nothing is kept.
func worth(p Plan, today time.Time) []Point {
	first := today
	for _, a := range p.Accounts {
		if len(a.History) > 0 {
			if d, err := day(a.History[0].Date, today.Location()); err == nil && d.Before(first) {
				first = d
			}
		}
	}
	if min := today.AddDate(0, 0, -keptDays); first.Before(min) {
		first = min
	}
	out := []Point{}
	if first.Equal(today) {
		return out
	}
	at := make([]int, len(p.Accounts)) // each account's next point
	for d := first; !d.After(today); d = d.AddDate(0, 0, 1) {
		k := dateOf(d)
		total := 0.0
		for i, a := range p.Accounts {
			for at[i] < len(a.History) && a.History[at[i]].Date <= k {
				at[i]++
			}
			n := a.Balance
			if a.Kind == Card {
				n = a.Owed()
			}
			if len(a.History) > 0 {
				n = a.History[max(0, at[i]-1)].Amount
			}
			if Owed(a.Kind) {
				n = -n
			}
			total += n
		}
		out = append(out, Point{k, cents(total)})
	}
	return out
}
