package finance

import (
	"slices"
	"strings"
	"time"
)

// Said is what the plan said checking would hold at the end of a paycheck,
// and what it counted on until then, kept so Paychecks can show how close
// it came once the day has passed. It holds the last reading made before
// the paycheck came in, or the first after it when there was none.
type Said struct {
	Last string  `json:"last"` // the day before the next paycheck
	On   string  `json:"on"`   // the day it was read
	Left float64 `json:"left"`
	// In and Out are checking's from On to Last, as planned.
	In  float64 `json:"in"`
	Out float64 `json:"out"`
}

const (
	// saidAhead is how many paychecks ahead are remembered, saidKept how
	// many in all: more than a year of weekly ones.
	saidAhead, saidKept = 2, 60
)

// Remember is the plan with what it says now of the paychecks nearest,
// kept with it at each save: read before the paycheck comes in, a reading
// takes the place of the one before it; after, the first one stays.
func Remember(p Plan, l Ledger, now time.Time) Plan {
	read, err := Clean(p)
	if err != nil {
		return p // the save says what is wrong with it
	}
	v := ProjectWith(read, l, now, saidAhead)
	if v.Checking == "" || len(v.Paydays) == 0 {
		return p // with no paycheck ahead, now runs a month and ends at none
	}
	said := slices.Clone(p.Said)
	in, out := 0.0, 0.0
	for _, per := range v.Periods {
		in, out = in+per.In, out+per.Out
		s := Said{Last: per.Last, On: v.Today, Left: per.Left, In: cents(in), Out: cents(out)}
		k := slices.IndexFunc(said, func(x Said) bool { return x.Last == s.Last })
		switch {
		case k < 0:
			said = append(said, s)
		case !per.Now:
			said[k] = s
		}
	}
	// A payday that moved leaves a day ahead that no paycheck ends on now.
	said = slices.DeleteFunc(said, func(x Said) bool {
		return x.Last >= v.Today && !slices.ContainsFunc(v.Periods, func(per Period) bool { return per.Last == x.Last })
	})
	slices.SortFunc(said, func(a, b Said) int { return strings.Compare(a.Last, b.Last) })
	if n := len(said); n > saidKept {
		said = said[n-saidKept:]
	}
	p.Said = said
	return p
}
