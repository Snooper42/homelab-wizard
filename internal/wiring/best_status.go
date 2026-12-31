package wiring

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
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
	// Unreleased are those nobody can have yet, the soonest first.
	Unreleased []BestUnreleased `json:"unreleased,omitempty"`
	// Space is TV on the drive that could be links, and how freeing it goes.
	Space *SpaceStatus `json:"space,omitempty"`
}

// BestWaiting is a film, or a season's missing episodes.
type BestWaiting struct {
	App    string `json:"app"`
	Name   string `json:"name"`
	Season *int   `json:"season,omitempty"`
	// Coming is a version found and on its way; Next is the next look.
	Coming bool      `json:"coming,omitempty"`
	Next   time.Time `json:"next"`
	// Why it isn't there yet (WhyNone…); empty when coming, or not looked for since this was kept.
	Why string `json:"why,omitempty"`
}

// ReadBest is the "links-best" line of homelab links best --json, or what
// its "error" line says; failed is how the command ended.
func ReadBest(out []byte, failed error) (BestData, error) {
	for _, line := range strings.Split(string(out), "\n") {
		var l struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) != nil {
			continue
		}
		var d BestData
		var e struct {
			Message string `json:"message"`
		}
		switch {
		case l.Type == "links-best" && failed == nil && json.Unmarshal(l.Data, &d) == nil:
			return d, nil
		case l.Type == "error" && json.Unmarshal(l.Data, &e) == nil && e.Message != "":
			return d, errors.New(e.Message)
		}
	}
	return BestData{}, errors.New("the best versions' status was empty")
}

// againPath is the ask to look now. It has a file of its own, as a round
// under way writes the record whole when it ends.
func againPath(best string) string { return filepath.Join(filepath.Dir(best), "links-again") }

// AskAgain has the next round, within a minute, look for all that's missing.
func AskAgain(best string) error {
	if err := os.MkdirAll(filepath.Dir(best), 0o755); err != nil {
		return err
	}
	return os.WriteFile(againPath(best), nil, 0o600)
}

// forPath is the ask to look now for some titles only (AskFor), by their keys, one a line.
func forPath(best string) string { return filepath.Join(filepath.Dir(best), "links-again-for") }

// AskFor has the next round look for these ("film-7", "season-3-2") now, and nothing else sooner than it would.
func AskFor(best string, keys ...string) error {
	return lockedfile.Update(forPath(best), 0o600, func(old []byte) ([]byte, bool) {
		all := strings.Fields(string(old))
		for _, k := range keys {
			if !slices.Contains(all, k) {
				all = append(all, k)
			}
		}
		return []byte(strings.Join(all, "\n") + "\n"), len(all) > 0
	})
}

// AskedFor is what AskFor was asked, and no round took up since.
func AskedFor(best string) []string {
	b, _ := lockedfile.Read(forPath(best))
	return strings.Fields(string(b))
}

// Asked is whether AskAgain or AskFor was, and no round began since.
func Asked(best string) bool {
	_, all := os.Stat(againPath(best))
	_, some := os.Stat(forPath(best))
	return all == nil || some == nil
}

// AskedAll is whether AskAgain was.
func AskedAll(best string) bool { _, err := os.Stat(againPath(best)); return err == nil }

// TakeAgain does as AskAgain and AskFor asked, once. What is on its way is left alone.
func (b *Best) TakeAgain(best string) {
	if _, err := os.Stat(forPath(best)); err == nil {
		b.takeFor(best)
	}
	if AskedAll(best) && os.Remove(againPath(best)) == nil {
		b.LookNow()
	}
}

func (b *Best) takeFor(best string) {
	_ = lockedfile.Update(forPath(best), 0o600, func(old []byte) ([]byte, bool) {
		for _, k := range strings.Fields(string(old)) {
			if t, ok := b.Titles[k]; ok && len(t.Sent) == 0 {
				t.Looks, t.Next = 0, time.Time{}
				b.Titles[k] = t
			}
		}
		return nil, len(old) > 0
	})
}

// LookNow makes every title still missing due.
func (b *Best) LookNow() {
	for k, t := range b.Titles {
		if len(t.Sent) == 0 {
			t.Looks, t.Next = 0, time.Time{}
			b.Titles[k] = t
		}
	}
}

// DriveLow has Status say the drive is too low for those TorBox doesn't have ready: they could come as whole files
// otherwise. It is for showing only, not to be saved.
func (b *Best) DriveLow() {
	for k, t := range b.Titles {
		if t.Why == WhyNotReady {
			t.Why = WhyDriveLow
			b.Titles[k] = t
		}
	}
}

// Status is it all from the record: nothing is asked of any app.
func (b Best) Status(key bool) BestData {
	st := &BestStatus{Key: key, Waiting: []BestWaiting{}, Done: append([]BestDone{}, b.Done...), Unreleased: b.Unreleased, Space: b.SpaceStatus(time.Now())}
	for _, t := range b.Titles {
		if t.Name == "" {
			continue // looked for before names were kept
		}
		w := BestWaiting{App: t.App, Name: t.Name, Coming: len(t.Sent) > 0, Next: t.Next, Why: t.Why}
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
