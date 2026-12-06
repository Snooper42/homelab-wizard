package finance

import (
	"time"
)

// lastDays is each payment's last day before today, up to a year back.
func lastDays(p Plan, today time.Time) map[string]string {
	out := map[string]string{}
	for _, x := range p.Payments {
		if ds := p.Dates(x.Schedule, today.AddDate(-1, 0, 0), today.AddDate(0, 0, -1)); len(ds) > 0 {
			out[x.ID] = dateOf(ds[len(ds)-1])
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// DuesBack is how far back View.Dues reads: a bank's file of three months, and some.
const DuesBack = 120

// dueDays is each payment with a set amount's days from DuesBack before
// today to matchWindow after, before its start too (Schedule.Back): the
// household's bills were paid before they were typed into the plan.
func dueDays(p Plan, today time.Time) map[string][]string {
	out := map[string][]string{}
	for _, x := range p.Payments {
		if x.Card != "" || x.Amount <= 0 {
			continue
		}
		// Before the payment's start too: a bill set up today was paid last month (Schedule.Back).
		from := today.AddDate(0, 0, -DuesBack)
		for _, d := range p.Dates(x.Schedule.Back(from), from, today.AddDate(0, 0, matchWindow)) {
			out[x.ID] = append(out[x.ID], dateOf(d))
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// nextDays is each payment's next day on or after today, up to two years ahead.
func nextDays(p Plan, today time.Time) map[string]string {
	out := map[string]string{}
	for _, x := range p.Payments {
		if ds := p.Dates(x.Schedule, today, today.AddDate(2, 0, 0)); len(ds) > 0 {
			out[x.ID] = dateOf(ds[0])
		}
	}
	return out
}
