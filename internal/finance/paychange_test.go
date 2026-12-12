package finance

import (
	"math"
	"strings"
	"testing"
)

// A raise from a day on: each paycheck on or after it brings in the new
// take-home, those before the old, and checking's balance ahead grows by
// the difference on each paycheck after it, no more.
func TestPayChangeFromADay(t *testing.T) {
	base := household()
	raised := household()
	raised.People[1].Changes = []PayChange{{From: "2027-01-01", Net: 2700}, {From: "2026-12-01", Net: 2600, Gross: 3400}}
	raised, err := Clean(raised)
	if err != nil {
		t.Fatal(err)
	}
	if c := raised.People[1].Changes; c[0].From != "2026-12-01" || c[1].From != "2027-01-01" {
		t.Fatalf("the changes are not oldest first: %+v", c)
	}
	was, now := Project(base, date("2026-10-30"), 12), Project(raised, date("2026-10-30"), 12)
	jordan := map[string]float64{}
	for i, pd := range now.Paydays {
		if !strings.Contains(strings.Join(pd.People, " "), "jordan") {
			continue
		}
		jordan[pd.Date] = pd.Total - was.Paydays[i].Total + 2400
	}
	// Nov 26 is Thanksgiving (paid the 25th), Dec 26 a Saturday (the 24th).
	for day, want := range map[string]float64{"2026-11-25": 2400, "2026-12-24": 2600, "2027-01-26": 2700} {
		if got := jordan[day]; got != want {
			t.Errorf("Jordan's paycheck on %s: %v, want %v (all %v)", day, got, want, jordan)
		}
	}
	last := func(v View) float64 { return v.Periods[len(v.Periods)-1].Accounts["chk"] }
	// Checking at the end grows by each raised check's difference, no more.
	more := 0.0
	for _, n := range jordan {
		more += n - 2400
	}
	if d := last(now) - last(was); math.Abs(d-more) > 0.005 || more < 500 {
		t.Errorf("checking at the end grew by %v, want %v", d, more)
	}
	// The pay before the first change is kept as typed in, so the stub's gross is still the earner's.
	e := &raised.People[1]
	if e.Net != 2400 || e.On(date("2026-11-30")) != e {
		t.Errorf("the pay before a change: %+v", e)
	}
	// Gross is kept from the change before when one leaves it out.
	if g := e.On(date("2026-12-01")); g.Net != 2600 || g.Gross != 3400 || g == e {
		t.Errorf("the pay from Dec 1: %+v", g)
	}
	if g := e.On(date("2027-03-01")); g.Net != 2700 || g.Gross != 3400 {
		t.Errorf("the pay from Jan 1: %+v", g)
	}
}

// A raise that came in before today shows in the paydays before it too,
// which the Dashboard steps back into.
func TestPayChangeBeforeToday(t *testing.T) {
	p := household()
	p.People[1].Changes = []PayChange{{From: "2026-10-01", Net: 2500}}
	v := Project(p, date("2026-10-30"), 4)
	if got := v.Before[0]; got.Date != "2026-10-26" || got.Amount != 2500 {
		t.Errorf("Oct 26, after the raise: %+v", got)
	}
	if got := v.Before[3]; got.Date != "2026-09-25" || got.Amount != 4550 {
		t.Errorf("Sep 25, before it: %+v", got)
	}
}

func TestCleanPayChanges(t *testing.T) {
	for want, bad := range map[string][]PayChange{
		`on no date "12/01/2026"`: {{From: "12/01/2026", Net: 1}},
		"has no take-home":        {{From: "2026-12-01", Net: 0}},
		"two pay changes on":      {{From: "2026-12-01", Net: 1}, {From: "2026-12-01", Net: 2}},
	} {
		p := household()
		p.People[1].Changes = bad
		if _, err := Clean(p); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	p := household()
	p.People[1].Changes = []PayChange{{From: "2026-12-01", Net: 2600.004, Gross: math.NaN()}}
	if _, err := Clean(p); err == nil {
		t.Error("a gross that is no number was kept")
	}
}
