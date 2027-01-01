package finance

import (
	"math"
	"time"
)

// matchWindow is how far from a planned payment's day a transaction that
// pays it may be and still be that day's: early or late by two weeks.
const matchWindow = 16

// cardWindow is how far from a card's payoff a payment into that card,
// not said to be for any planned payment, may be and still be it.
const cardWindow = 3

// paysCard is the planned payment of the card t pays, for a transfer into
// a card that nobody linked: else the payoff comes out of checking again.
func paysCard(checking string, t Transaction, pays []Payment) string {
	if t.Payment != "" || t.NotPlanned || t.To == "" || t.Amount >= 0 {
		return ""
	}
	found := ""
	for _, x := range pays {
		from := x.From
		if from == "" {
			from = checking
		}
		if x.ID == found || x.Card != t.To || from != t.Account {
			continue
		}
		if found != "" {
			return "" // two payments into one card: which, only the household knows
		}
		found = x.ID
	}
	return found
}

// settles says whether an unlinked payment of this much is a card's payoff
// e. A card's payment takes what the card owes, so one still to come is
// smaller by itself and stays. One due already is settled by at least half
// of what the card owed: a small part paid leaves the rest to come out.
func settles(p Plan, e event, paid float64, today time.Time) bool {
	for _, a := range p.Accounts {
		if a.ID == e.pay.Card {
			return !e.was.After(today) && paid >= a.Owed()
		}
	}
	return false
}

// matchLedger takes out of the events each planned payment's day that a
// transaction pays (the nearest unpaid one within matchWindow days, the
// earlier on a tie), and lists them as paid, in the ledger's order. A day
// before the events start (before any balance was typed in) is matched
// from the payment's own schedule, run back before its start if need be
// (Schedule.Back): listed as paid, with nothing to take out.
func matchLedger(p Plan, checking string, events []event, txs []Transaction, start, today time.Time, loc *time.Location) ([]event, []Paid) {
	paid := map[int]bool{}
	earlier := map[string]bool{} // payment and day, matched before start
	pays := map[string]Payment{}
	all := p.WithCards()
	for _, x := range all {
		pays[x.ID] = x
	}
	gapOf := func(a, b time.Time) int { return int(math.Abs(a.Sub(b).Hours()/24) + 0.5) }
	var out []Paid
	for _, t := range txs {
		// One linked by the household may be two weeks off; one worked out here, a few days.
		window, unlinked := matchWindow, false
		if id := paysCard(checking, t, all); id != "" {
			t.Payment, window, unlinked = id, cardWindow, true
		}
		x, ok := pays[t.Payment]
		on, err := day(t.Date, loc)
		if !ok || err != nil {
			continue
		}
		best, gap := -1, window+1
		for i, e := range events {
			if e.pay == nil || e.pay.ID != t.Payment || paid[i] || unlinked && !settles(p, e, math.Abs(t.Amount), today) {
				continue
			}
			if g := gapOf(on, e.was); g < gap {
				best, gap = i, g
			}
		}
		var due time.Time
		for _, d := range p.Dates(x.Schedule.Back(on.AddDate(0, 0, -window)), on.AddDate(0, 0, -window), on.AddDate(0, 0, window)) {
			if d.Before(start) && !earlier[t.Payment+dateOf(d)] {
				if g := gapOf(on, d); g < gap || g == gap && best >= 0 && d.Before(events[best].was) {
					due, gap, best = d, g, -2
				}
			}
		}
		switch {
		case best == -2:
			earlier[t.Payment+dateOf(due)] = true
			out = append(out, Paid{Payment: t.Payment, Due: dateOf(due), Date: t.Date, Amount: cents(math.Abs(t.Amount)), Planned: cents(x.Amount), Transaction: t.ID})
		case best >= 0:
			paid[best] = true
			e := events[best]
			out = append(out, Paid{Payment: t.Payment, Due: dateOf(e.was), Date: t.Date, Amount: cents(math.Abs(t.Amount)), Planned: cents(e.amt), Transaction: t.ID})
		}
	}
	if len(paid) == 0 {
		return events, out
	}
	kept := make([]event, 0, len(events)-len(paid))
	for i, e := range events {
		if !paid[i] {
			kept = append(kept, e)
		}
	}
	return kept, out
}

// txSides is what a transaction does to each account: its amount to its
// own (signed as the account sees it), and for a transfer the same, the
// other way, to the account it went into.
func txSides(t Transaction) []side {
	out := []side{{t.Account, t.Amount}}
	if t.To != "" {
		out = append(out, side{t.To, -t.Amount})
	}
	return out
}
