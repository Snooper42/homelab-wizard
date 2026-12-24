package finance

import (
	"strings"
	"testing"
)

func TestScoresAreKeptOldestFirstAndOnceADay(t *testing.T) {
	p, err := Clean(Plan{Scores: []Score{
		{Who: " alex ", On: "2026-10-01", Score: 742, Kind: "fico"},
		{Who: "alex", On: "2026-08-01", Score: 720, Kind: "fico"},
		{Who: "alex", On: "2026-10-01", Score: 700, Kind: "vantage"},
		{Who: "alex", On: "2026-10-01", Score: 745, Kind: "fico"},
		{Who: "Jordan", On: "2026-10-01", Score: 690},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Scores) != 4 || p.Scores[0].Score != 720 {
		t.Fatalf("kept %+v", p.Scores)
	}
	ids := map[string]bool{}
	for _, s := range p.Scores {
		if s.ID == "" || ids[s.ID] {
			t.Errorf("%+v has no ID of its own", s)
		}
		ids[s.ID] = true
		if s.Score == 742 {
			t.Error("the first of two typed for one day stayed")
		}
	}
	// Cleaning again changes nothing: an ID stays the score's own.
	again, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	for i := range again.Scores {
		if again.Scores[i] != p.Scores[i] {
			t.Errorf("cleaned again: %+v, was %+v", again.Scores[i], p.Scores[i])
		}
	}
}

func TestAScoreThatCannotBeIsRefused(t *testing.T) {
	for want, s := range map[string]Score{
		"nobody's name": {On: "2026-10-01", Score: 700},
		"from 250":      {Who: "alex", On: "2026-10-01", Score: 1000},
		"isn't a date":  {Who: "alex", On: "October", Score: 700},
		"kind":          {Who: "alex", On: "2026-10-01", Score: 700, Kind: "guess"},
	} {
		if _, err := Clean(Plan{Scores: []Score{s}}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %q", s, err, want)
		}
	}
}
