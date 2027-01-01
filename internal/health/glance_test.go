package health

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// A look every minute alerts sooner, and nothing acts on it sooner: Settled
// is as many of the schedule's runs away as without it.
func TestGlance(t *testing.T) {
	at := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	min := func(n int) time.Time { return at.Add(time.Duration(n) * time.Minute) }
	bad, good := Result{Name: "a", Err: errors.New("container unhealthy")}, Result{Name: "a", Status: 200}
	for _, c := range []struct {
		name    string
		pending bool // the schedule saw it fail once before
		runs    int  // the runs it takes from there
	}{{"seen by no run yet", false, 2}, {"seen by one", true, 1}} {
		s := State{}
		s.Update([]Result{good}, min(-15))
		if c.pending {
			s.Update([]Result{bad}, min(0))
		}
		since := map[string]time.Time{"a": min(1)}
		failed, back := s.Glance([]Result{bad}, since, nil, min(3))
		if len(failed) != 1 || back != nil || !s.Confirmed("a") || s.Settled("a") {
			t.Fatalf("%s: %+v %+v", c.name, failed, s)
		}
		if o := s.Outages["a"]; len(o) != 1 || !o[0].From.Equal(min(1)) {
			t.Errorf("%s: down from %+v", c.name, o)
		}
		if again, _ := s.Glance([]Result{bad}, since, nil, min(4)); again != nil {
			t.Errorf("%s: said twice", c.name)
		}
		for n := 1; n <= c.runs; n++ {
			if s.Settled("a") {
				t.Errorf("%s: settled after %d runs", c.name, n-1)
			}
			if failed, _ := s.Update([]Result{bad}, min(15*n)); failed != nil {
				t.Errorf("%s: the schedule says it again", c.name)
			}
		}
		if !s.Settled("a") {
			t.Errorf("%s: not settled after %d runs", c.name, c.runs)
		}
		if _, back := s.Glance(nil, nil, []string{"a", "never"}, min(40)); !slices.Equal(back, []string{"a"}) || s.Confirmed("a") || len(s.Quick) != 0 {
			t.Errorf("%s: back: %v %+v", c.name, back, s)
		}
		if o := s.Outages["a"]; len(o) != 1 || !o[0].To.Equal(min(40)) {
			t.Errorf("%s: outages %+v", c.name, o)
		}
		if _, back := s.Update([]Result{good}, min(45)); back != nil {
			t.Errorf("%s: recovered twice", c.name)
		}
	}
}
