package health

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

// Recheck (Check now) recovers what passes again and ends its outage, keeps
// what still fails with its newest words, and leaves a first failure, the
// days' counts and the schedule's last run as they were.
func TestRecheckOnlyClears(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 9, 0, 0, 0, time.Local)
	var s State
	down := func(name, why string) Result { return Result{Name: name, Err: errors.New(why)} }
	up := func(name string) Result { return Result{Name: name, Status: 200} }
	s.Update([]Result{down("dns", "no answer"), down("disk", "full"), up("new")}, t0)
	s.Update([]Result{down("dns", "no answer"), down("disk", "full"), up("new")}, t0.Add(15*time.Minute))
	if !s.Confirmed("dns") || !s.Confirmed("disk") {
		t.Fatalf("not confirmed: %+v", s.Failing)
	}
	days := map[string]map[string][2]int{}
	for k, v := range s.Days {
		days[k] = map[string][2]int{}
		for d, c := range v {
			days[k][d] = c
		}
	}
	last := s.LastRun
	at := t0.Add(20 * time.Minute)
	recovered := s.Recheck([]Result{up("dns"), down("disk", "nearly full"), down("new", "refused")}, at)
	if !reflect.DeepEqual(recovered, []string{"dns"}) {
		t.Fatalf("recovered %v", recovered)
	}
	if s.Confirmed("dns") || s.Problems["dns"] != "" {
		t.Fatalf("dns still shown: %+v %+v", s.Failing, s.Problems)
	}
	if o := s.Outages["dns"]; len(o) != 1 || !o[0].To.Equal(at) {
		t.Fatalf("dns's outage not ended at Check now: %+v", o)
	}
	if !s.Confirmed("disk") || s.Problems["disk"] != "nearly full" || s.Outages["disk"][0].Problem != "nearly full" {
		t.Fatalf("disk not kept with its newest words: %+v %+v", s.Problems, s.Outages["disk"])
	}
	if s.Confirmed("new") || s.Pending["new"] != 0 {
		t.Fatalf("a first failure was counted: %+v %+v", s.Failing, s.Pending)
	}
	if !reflect.DeepEqual(s.Days, days) || !s.LastRun.Equal(last) || !s.Checked.Equal(at) {
		t.Fatalf("the schedule's record changed: days %v, last %v, checked %v", s.Days, s.LastRun, s.Checked)
	}
	if sum := s.SummaryAt(at); !sum.Checked.Equal(at) {
		t.Fatalf("summary checked %v", sum.Checked)
	}
	// The next scheduled run starts the new failure's count from one.
	failed, _ := s.Update([]Result{up("dns"), down("disk", "nearly full"), down("new", "refused")}, t0.Add(30*time.Minute))
	if len(failed) != 0 || s.Pending["new"] != 1 {
		t.Fatalf("the schedule's count: failed %v pending %v", failed, s.Pending)
	}
	if sum := s.SummaryAt(at); !sum.Checked.IsZero() {
		t.Fatalf("an older Check now still said: %v", sum.Checked)
	}
}
