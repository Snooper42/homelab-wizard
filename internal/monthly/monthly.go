// Package monthly keeps a line a day of how the homelab did, and adds a
// month of them up: Home › Analytics › This month. The records it is made
// from are short (the watchdog's and the backups' two weeks, what was done's
// 90 days), so the nightly backup writes each day down before they go.
package monthly

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Day is one day, in counts alone: no address, no person, no amount.
type Day struct {
	Date string `json:"date"` // local, 2006-01-02
	// Checks is how many checks ran, Passed how many of them passed.
	Checks int `json:"checks,omitempty"`
	Passed int `json:"passed,omitempty"`
	// Down are the minutes each check was down that day, by its name; an
	// outage, not a blip that passed the next run.
	Down map[string]int `json:"down,omitempty"`
	// Backup is the night's: how many apps were copied and how many failed.
	// Both 0: no backup ran that night.
	Copied int `json:"copied,omitempty"`
	Failed int `json:"failed,omitempty"`
	// Updated are the apps updated that day, by id.
	Updated []string `json:"updated,omitempty"`
	// Undone are the apps put back to the version from before an update.
	Undone []string `json:"undone,omitempty"`
	// Healed is how many times the watchdog restarted an app.
	Healed int `json:"healed,omitempty"`
}

// keepDays is a year and a month, so a month can be held against the same
// one a year before.
const keepDays = 400

// Path is the file in the homelab folder root.
func Path(root string) string { return filepath.Join(root, "data", "days.json") }

// Load reads the days, oldest first; none (or a damaged file) is none.
func Load(path string) []Day {
	var days []Day
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &days)
	}
	return days
}

// Sources is what a day is written down from.
type Sources struct {
	Watchdog health.State
	Nights   []backup.Night
	Done     []history.Entry
}

// Record writes down every finished day the sources still reach, and today
// so far. A day already written is written again, so a night missed (the
// computer off) loses nothing; one the sources no longer reach stays as it is.
func Record(path string, now time.Time, s Sources) error {
	return lockedfile.Update(path, 0o600, func(old []byte) ([]byte, bool) {
		var was []Day
		_ = json.Unmarshal(old, &was)
		data, err := json.Marshal(Merge(was, Days(now, s), now))
		return data, err == nil
	})
}

// Merge puts read's days over was's, oldest first, without those too old.
func Merge(was, read []Day, now time.Time) []Day {
	by := map[string]Day{}
	for _, d := range was {
		by[d.Date] = d
	}
	for _, d := range read {
		// A day the watchdog has begun to forget keeps its fuller record.
		if d.Checks >= by[d.Date].Checks {
			by[d.Date] = d
		}
	}
	oldest := now.AddDate(0, 0, -keepDays).Format(time.DateOnly)
	out := make([]Day, 0, len(by))
	for _, d := range by {
		if d.Date >= oldest {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b Day) int { return strings.Compare(a.Date, b.Date) })
	return out
}

// reach is how far back every source still has the whole of a day: the
// watchdog keeps health.KeepDays with today, the backups as many nights.
const reach = health.KeepDays

// Days are the days the sources reach that had anything to write down,
// oldest first.
func Days(now time.Time, s Sources) []Day {
	var out []Day
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for i := reach - 1; i >= 0; i-- {
		start := today.AddDate(0, 0, -i)
		if d := dayOf(start, now, s); !d.empty() {
			out = append(out, d)
		}
	}
	return out
}

func (d Day) empty() bool {
	return d.Checks == 0 && len(d.Down) == 0 && d.Copied == 0 && d.Failed == 0 && len(d.Updated) == 0 && len(d.Undone) == 0 && d.Healed == 0
}

func dayOf(start, now time.Time, s Sources) Day {
	d := Day{Date: start.Format(time.DateOnly)}
	end := start.AddDate(0, 0, 1)
	if end.After(now) {
		end = now
	}
	for _, days := range s.Watchdog.Days {
		d.Passed += days[d.Date][0]
		d.Checks += days[d.Date][1]
	}
	for name, outages := range s.Watchdog.Outages {
		var down time.Duration
		for _, o := range outages {
			from, to := o.From, o.To
			if to.IsZero() {
				to = now
			}
			if from.Before(start) {
				from = start
			}
			if to.After(end) {
				to = end
			}
			if to.After(from) {
				down += to.Sub(from)
			}
		}
		if m := int(down.Round(time.Minute) / time.Minute); m > 0 {
			if d.Down == nil {
				d.Down = map[string]int{}
			}
			d.Down[name] = m
		}
	}
	for _, n := range s.Nights {
		if n.Date != d.Date {
			continue
		}
		for _, result := range n.Apps {
			switch result {
			case backup.NightCopied:
				d.Copied++
			case backup.NightFailed:
				d.Failed++
			}
		}
	}
	for _, e := range s.Done {
		if e.At.In(start.Location()).Format(time.DateOnly) != d.Date {
			continue
		}
		switch e.Kind {
		case "update":
			if e.App != "" && !slices.Contains(d.Updated, e.App) {
				d.Updated = append(d.Updated, e.App)
			}
		case "rollback":
			if e.App != "" && !slices.Contains(d.Undone, e.App) {
				d.Undone = append(d.Undone, e.App)
			}
		case "heal":
			d.Healed++
		}
	}
	slices.Sort(d.Updated)
	slices.Sort(d.Undone)
	return d
}

// Report is one month added up.
type Report struct {
	Month string `json:"month"` // 2006-01
	// Days is how many of its days are on record, Of how many it has had.
	Days int `json:"days"`
	Of   int `json:"of"`
	// Passed is the share of checks that passed, 0 to 1; 0 with Checks 0.
	Checks int     `json:"checks"`
	Passed float64 `json:"passed"`
	// Down are the checks that were down, the longest first.
	Down []Down `json:"down"`
	// Nights the backup copied every app, and nights an app failed.
	Nights       int `json:"nights"`
	NightsFailed int `json:"nightsFailed"`
	// Tests are the restore tests passed, TestsFailed those that weren't.
	Tests       int `json:"tests"`
	TestsFailed int `json:"testsFailed"`
	// Updates is how many updates were put on, Updated the apps they were.
	Updates int      `json:"updates"`
	Updated []string `json:"updated"`
	Undone  []string `json:"undone"`
	Healed  int      `json:"healed"`
	// Saved is what the apps stood in for that month, in dollars: each day's
	// yearly figure's share. 0 with none on record.
	Saved float64 `json:"saved"`
}

// Down is how long one check was down in the month.
type Down struct {
	Name    string `json:"name"`
	Minutes int    `json:"minutes"`
	// Days is on how many days.
	Days int `json:"days"`
}

// Months are the months with a day on record, newest first.
func Months(days []Day) []string {
	out := []string{}
	for _, d := range slices.Backward(days) {
		if m, ok := monthOf(d.Date); ok && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

func monthOf(date string) (string, bool) {
	t, err := time.Parse(time.DateOnly, date)
	return t.Format("2006-01"), err == nil
}

// Of adds month ("2026-12") up from days, the restore tests on record and
// each day's yearly saving.
func Of(month string, days []Day, tests []backup.RestoreRun, yearly map[string]float64, now time.Time) Report {
	r := Report{Month: month, Down: []Down{}, Updated: []string{}, Undone: []string{}}
	first, err := time.ParseInLocation("2006-01", month, now.Location())
	if err != nil {
		return r
	}
	next := first.AddDate(0, 1, 0)
	for d := first; d.Before(next) && !d.After(now); d = d.AddDate(0, 0, 1) {
		r.Of++
		r.Saved += yearly[d.Format(time.DateOnly)] / 365
	}
	passed, down := 0, map[string]*Down{}
	for _, d := range days {
		if !strings.HasPrefix(d.Date, month+"-") {
			continue
		}
		r.Days++
		r.Checks += d.Checks
		passed += d.Passed
		for name, m := range d.Down {
			if down[name] == nil {
				down[name] = &Down{Name: name}
			}
			down[name].Minutes += m
			down[name].Days++
		}
		switch {
		case d.Failed > 0:
			r.NightsFailed++
		case d.Copied > 0:
			r.Nights++
		}
		r.Updates += len(d.Updated)
		r.Updated = append(r.Updated, d.Updated...)
		r.Undone = append(r.Undone, d.Undone...)
		r.Healed += d.Healed
	}
	if r.Checks > 0 {
		r.Passed = float64(passed) / float64(r.Checks)
	}
	for _, d := range down {
		r.Down = append(r.Down, *d)
	}
	slices.SortFunc(r.Down, func(a, b Down) int {
		if a.Minutes != b.Minutes {
			return b.Minutes - a.Minutes
		}
		return strings.Compare(a.Name, b.Name)
	})
	slices.Sort(r.Updated)
	r.Updated = slices.Compact(r.Updated)
	slices.Sort(r.Undone)
	r.Undone = slices.Compact(r.Undone)
	for _, t := range tests {
		if at := t.When.In(now.Location()); at.Before(first) || !at.Before(next) {
			continue
		}
		if t.Passed {
			r.Tests++
		} else {
			r.TestsFailed++
		}
	}
	return r
}
