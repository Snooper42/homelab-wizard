package wiring

import (
	"sort"
	"time"
)

// BestData is homelab links best --json's data (a versioned contract: add
// fields only).
type BestData struct {
	On     bool `json:"on"`
	Wanted int  `json:"wanted"`
	Looked int  `json:"looked"`
	Sent   int  `json:"sent"`
	Later  int  `json:"later"`
	// Bettered is how many titles in the library were looked at for
	// something better.
	Bettered int `json:"bettered"`
	// Status is what --status, --on and --off add; a round has none.
	Status *BestStatus `json:"status,omitempty"`
}

// BestStatus is how it stands, for the app's window.
type BestStatus struct {
	// Key is whether Sign-in details has the TorBox key it needs.
	Key bool `json:"key"`
	// Waiting are the titles looked for and not there yet.
	Waiting []BestWaiting `json:"waiting"`
	// Done are the last ones filed, the newest first.
	Done []BestDone `json:"done"`
}

// BestWaiting is a film, or a season's missing episodes.
type BestWaiting struct {
	App    string `json:"app"`
	Name   string `json:"name"`
	Season *int   `json:"season,omitempty"`
	// Coming is a version found and on its way; Next is the next look.
	Coming bool      `json:"coming,omitempty"`
	Next   time.Time `json:"next"`
}

// Status is it all from the record: nothing is asked of any app.
func (b Best) Status(key bool) BestData {
	st := &BestStatus{Key: key, Waiting: []BestWaiting{}, Done: append([]BestDone{}, b.Done...)}
	for _, t := range b.Titles {
		if t.Name == "" {
			continue // looked for before names were kept
		}
		w := BestWaiting{App: t.App, Name: t.Name, Coming: len(t.Sent) > 0, Next: t.Next}
		if t.App == "sonarr" {
			w.Season = &t.Season
		}
		st.Waiting = append(st.Waiting, w)
	}
	sort.Slice(st.Waiting, func(i, j int) bool {
		x, y := st.Waiting[i], st.Waiting[j]
		if x.Coming != y.Coming {
			return x.Coming
		}
		if x.Name != y.Name {
			return x.Name < y.Name
		}
		return x.Season != nil && y.Season != nil && *x.Season < *y.Season
	})
	return BestData{On: b.On, Wanted: len(b.Titles), Status: st}
}
