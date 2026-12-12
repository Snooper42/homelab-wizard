package finance

import (
	"slices"
	"sort"
	"time"
)

// pastPaydays is how many paydays before today View.Before holds: about
// half a year of paychecks every two weeks.
const pastPaydays = 12

// paydaysBefore are the paydays into checking before today, newest first,
// at most pastPaydays: each earner's schedule run back (Schedule.Back),
// moved before a weekend or holiday as a paycheck ahead is, two people
// paid on one day one payday. Someone paid into another account starts no
// period, so isn't here (as Periods' paydays).
func paydaysBefore(p Plan, checking string, today time.Time) []Payday {
	from := today.AddDate(-1, 0, 0)
	byDay := map[string]*Payday{}
	for i := range p.People {
		e := &p.People[i]
		if e.Account != "" && e.Account != checking {
			continue
		}
		for _, due := range e.Schedule.Back(from).Dates(from.AddDate(0, 0, -10), today) {
			d, why := BankDayIn(due, p.Holidays)
			if d.Before(from) || !d.Before(today) {
				continue
			}
			k := dateOf(d)
			pd := byDay[k]
			if pd == nil {
				pd = &Payday{Date: k}
				byDay[k] = pd
			}
			if slices.Contains(pd.People, e.ID) {
				continue
			}
			pd.People = append(pd.People, e.ID)
			net := e.On(d).Net
			pd.Amount, pd.Total = cents(pd.Amount+net), cents(pd.Total+net)
			if why != "" {
				pd.Moved = append(pd.Moved, Moved{Person: e.ID, From: dateOf(due), Why: why})
			}
		}
	}
	out := make([]Payday, 0, len(byDay))
	for _, pd := range byDay {
		out = append(out, *pd)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	if len(out) > pastPaydays {
		out = out[:pastPaydays]
	}
	return out
}
