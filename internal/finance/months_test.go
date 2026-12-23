package finance

import (
	"math"
	"testing"
)

// Months are checking month by month for a year: each adds up from the
// one before (its end is the last end plus what came in less what went
// out), its low is its lowest day on the chart, and the part month a year
// out is left off. The household's: Alex every two weeks from Nov 6,
// Jordan on the 26th, so December has four checks (Alex's Dec 4, 18 and
// 31, a day early for New Year's Day, and Jordan's) and two $200 into
// savings (Dec 4 and 18: a payment is not moved off a holiday).
func TestMonthsAhead(t *testing.T) {
	p := household()
	v := Project(p, date("2026-10-30"), Ahead)
	if len(v.Months) != 12 || v.Months[0].Month != "2026-10" || v.Months[11].Month != "2027-09" {
		t.Fatalf("months %d: %+v", len(v.Months), v.Months)
	}
	end := v.Start["chk"]
	for _, m := range v.Months {
		if got := cents(end + m.In - m.Out); math.Abs(got-m.End) > 0.005 {
			t.Errorf("%s ends at %v, but %v + %v − %v is %v", m.Month, m.End, end, m.In, m.Out, got)
		}
		if m.Low > m.End || m.Saved > m.Out {
			t.Errorf("%s: low %v over its end %v, or saved %v over out %v", m.Month, m.Low, m.End, m.Saved, m.Out)
		}
		end = m.End
	}
	for _, d := range v.Days {
		for _, m := range v.Months {
			if d.Date[:7] == m.Month && d.Balance < m.Low-0.005 {
				t.Errorf("%s: %v on %s is under its low %v", m.Month, d.Balance, d.Date, m.Low)
			}
		}
	}
	dec := v.Months[2]
	if dec.Paychecks != 4 || dec.In != 3*2150+2400 || dec.Saved != 2*200 {
		t.Errorf("December: %+v", dec)
	}
	// Every account comes to something at a month's end, and checking's is the month's own end.
	for i, m := range v.Months {
		if m.Accounts[v.Checking] != m.End {
			t.Errorf("month %d: checking %v among the accounts, want its end %v", i, m.Accounts[v.Checking], m.End)
		}
		if len(m.Accounts) != len(p.Accounts) {
			t.Errorf("month %d holds %d accounts, want %d", i, len(m.Accounts), len(p.Accounts))
		}
	}
	// A raise from Jan 1 shows in January's money in, and every end after it.
	p.People[1].Changes = []PayChange{{From: "2027-01-01", Net: 2600}}
	r := Project(p, date("2026-10-30"), Ahead)
	if got := r.Months[3].In - v.Months[3].In; got != 200 {
		t.Errorf("January's in grew by %v with the raise, want 200", got)
	}
	if got := r.Months[11].End - v.Months[11].End; math.Abs(got-9*200) > 0.005 {
		t.Errorf("checking at September's end grew by %v, want %v", got, 9*200)
	}
	if v := Project(Plan{}, date("2026-10-30"), Ahead); len(v.Months) != 0 {
		t.Errorf("no checking, yet months: %+v", v.Months)
	}
}
