package finance

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Score is a credit score as someone typed it in the day they looked it up:
// no service is asked for one. Scores of one kind make a trend; the kinds
// weigh things differently, so they are never compared with each other.
type Score struct {
	ID string `json:"id"`
	// Who is whose it is: a person in the plan (Earner.ID), or a name typed
	// in for someone who isn't paid here.
	Who string `json:"who"`
	// On is the day it was looked up (YYYY-MM-DD).
	On    string `json:"on"`
	Score int    `json:"score"`
	// Kind is FICO's, VantageScore's, or "" when the household can't say.
	Kind string `json:"kind,omitempty"`
}

const (
	maxScores    = 5000
	maxScoreName = 80
	// The industry scores (a car loan's, a card's) run from 250 to 900; the usual ones from 300 to 850.
	leastScore = 250
	mostScore  = 900
)

var scoreKinds = []string{"", "fico", "vantage"}

// cleanScores checks each score, gives it an ID, keeps the last typed for one
// person, kind and day, and puts them oldest first.
func (c *cleaner) cleanScores() error {
	if len(c.p.Scores) > maxScores {
		return fmt.Errorf("%d credit scores: a plan keeps at most %d", len(c.p.Scores), maxScores)
	}
	at := map[string]int{}
	var kept []Score
	for _, s := range c.p.Scores {
		s.Who = clip(strings.TrimSpace(s.Who), maxScoreName)
		if s.Who == "" {
			return fmt.Errorf("a credit score has nobody's name")
		}
		if s.Score < leastScore || s.Score > mostScore {
			return fmt.Errorf("a credit score is from %d to %d", leastScore, mostScore)
		}
		if _, err := time.Parse(time.DateOnly, s.On); err != nil {
			return fmt.Errorf("a credit score's day %q isn't a date", s.On)
		}
		if !slices.Contains(scoreKinds, s.Kind) {
			return fmt.Errorf("a credit score's kind %q: fico or vantage", s.Kind)
		}
		s.ID = c.id(s.ID, "score "+s.On, "score")
		key := strings.ToLower(s.Who) + "\x00" + s.Kind + "\x00" + s.On
		if i, ok := at[key]; ok {
			kept[i] = s
			continue
		}
		at[key] = len(kept)
		kept = append(kept, s)
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].On < kept[j].On })
	c.p.Scores = kept
	return nil
}
