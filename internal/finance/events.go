package finance

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// LifeEvent is something years off that Net worth's long forecast counts: a
// home, a child, a cost, money in, or retiring. Nothing else in the plan
// reads it, so it changes no paycheck, budget or balance.
type LifeEvent struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// On is the month it happens (YYYY-MM).
	On string `json:"on"`
	// Amount is what it comes to once: a home's price, a cost, money in. For
	// retiring it is what a year costs from then (0: what the plan spends).
	Amount float64 `json:"amount,omitempty"`
	// Monthly is what it changes a month from then, for Years (0: for good).
	// For a home it is what no longer goes out (the rent).
	Monthly float64 `json:"monthly,omitempty"`
	Years   int     `json:"years,omitempty"`
	// A home: what is paid down, the loan's yearly rate (percent), and
	// whether the one owned now is sold for it.
	Down float64 `json:"down,omitempty"`
	Rate float64 `json:"rate,omitempty"`
	Sell bool    `json:"sell,omitempty"`
}

const (
	maxLifeEvents = 60
	maxEventYears = 60
	maxEventName  = 60
)

var eventKinds = []string{"home", "child", "cost", "income", "retire"}

// cleanEvents checks each life event, gives it an ID, and puts them in order.
func (c *cleaner) cleanEvents() error {
	if len(c.p.Events) > maxLifeEvents {
		return fmt.Errorf("%d life events: a plan keeps at most %d", len(c.p.Events), maxLifeEvents)
	}
	retires := 0
	for i := range c.p.Events {
		e := &c.p.Events[i]
		e.Name = clip(strings.TrimSpace(e.Name), maxEventName)
		if e.Name == "" {
			return fmt.Errorf("a life event has no name")
		}
		if !slices.Contains(eventKinds, e.Kind) {
			return fmt.Errorf("%s: a life event of kind %q", e.Name, e.Kind)
		}
		if e.Kind == "retire" {
			if retires++; retires > 1 {
				return fmt.Errorf("%s: the forecast counts one retirement", e.Name)
			}
		}
		if _, err := time.Parse("2006-01", e.On); err != nil {
			return fmt.Errorf("%s: its month %q isn't one", e.Name, e.On)
		}
		for _, n := range []*float64{&e.Amount, &e.Monthly, &e.Down} {
			if math.IsNaN(*n) || *n < 0 {
				return fmt.Errorf("%s: an amount below nothing", e.Name)
			}
			if *n >= maxMoney {
				return fmt.Errorf("%s: %w", e.Name, ErrTooLarge)
			}
			*n = cents(*n)
		}
		if e.Years < 0 || e.Years > maxEventYears {
			return fmt.Errorf("%s: from 0 to %d years", e.Name, maxEventYears)
		}
		if e.Kind != "home" {
			e.Down, e.Rate, e.Sell = 0, 0, false
		}
		if e.Down > e.Amount {
			return fmt.Errorf("%s: more down than it costs", e.Name)
		}
		if math.IsNaN(e.Rate) || e.Rate < 0 || e.Rate > 30 {
			return fmt.Errorf("%s: a rate from 0 to 30%%", e.Name)
		}
		if e.Kind != "retire" && e.Amount == 0 && e.Monthly == 0 {
			return fmt.Errorf("%s: it has no amount", e.Name)
		}
		e.ID = c.id(e.ID, e.Name, "event")
	}
	sort.SliceStable(c.p.Events, func(i, j int) bool { return c.p.Events[i].On < c.p.Events[j].On })
	return nil
}
