// Package netspeed reads how fast the internet connection is from Speedtest
// Tracker's own results, for Analytics' Internet card. The database is only
// read, and of each test only its time, speeds and ping: the address and
// place a test also records are never looked at.
package netspeed

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" driver

	"github.com/Snooper42/homelab-wizard/internal/appdata"
)

// KeepDays is how far back Of looks.
const KeepDays = 30

// most is how many tests are read: one every five minutes for KeepDays.
const most = 288 * KeepDays

// Test is one finished test. Speeds are in bits a second, Ping in
// milliseconds.
type Test struct {
	At   time.Time `json:"at"`
	Down float64   `json:"down"`
	Up   float64   `json:"up"`
	Ping float64   `json:"ping"`
}

// Day is one day's middle test.
type Day struct {
	Day  string  `json:"day"` // 2026-12-31
	Down float64 `json:"down"`
	Up   float64 `json:"up"`
}

// Speed is the connection over the last KeepDays.
type Speed struct {
	Last *Test `json:"last,omitempty"`
	// Failed is when the newest test didn't finish; nil when it did.
	Failed *time.Time `json:"failed,omitempty"`
	// Usual is the middle of every test's speeds, and Days each day's,
	// oldest first.
	Usual Day   `json:"usual"`
	Days  []Day `json:"days"`
}

// Path is where Speedtest Tracker keeps its results.
func Path(root string) string {
	return appdata.Path(root, "speedtest-tracker", "database.sqlite")
}

// Read is the speed as file has it at now; empty, without an error, before
// Speedtest Tracker has made the file.
func Read(file string, now time.Time) (Speed, error) {
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return Speed{Days: []Day{}}, nil
	}
	uri := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(file))
	db, err := sql.Open("sqlite", "file:"+uri+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return Speed{}, err
	}
	defer db.Close()
	// Ookla's own time has its zone; created_at is in the app's, which is this machine's.
	rows, err := db.Query(`SELECT CASE WHEN json_valid(data) THEN COALESCE(json_extract(data, '$.timestamp'), '') ELSE '' END,
		COALESCE(CAST(created_at AS TEXT), ''), status, COALESCE(download, 0), COALESCE(upload, 0), COALESCE(ping, 0)
		FROM results WHERE status IN ('completed', 'failed') ORDER BY id DESC LIMIT ?`, most)
	if err != nil {
		return Speed{}, fmt.Errorf("Speedtest Tracker's results can't be read: %w", err)
	}
	defer rows.Close()
	var tests []Test
	var failed *time.Time
	first := true
	for rows.Next() {
		var stamp, made, status string
		var t Test
		if err := rows.Scan(&stamp, &made, &status, &t.Down, &t.Up, &t.Ping); err != nil {
			return Speed{}, fmt.Errorf("Speedtest Tracker's results can't be read: %w", err)
		}
		t.At = when(stamp, made, now.Location())
		if t.At.IsZero() || t.At.Before(now.AddDate(0, 0, -KeepDays)) {
			continue
		}
		// It keeps bytes a second.
		t.Down, t.Up = t.Down*8, t.Up*8
		if status == "completed" && t.Down > 0 {
			tests = append(tests, t)
		} else if first {
			failed = &t.At
		}
		first = false
	}
	if err := rows.Err(); err != nil {
		return Speed{}, fmt.Errorf("Speedtest Tracker's results can't be read: %w", err)
	}
	s := of(tests)
	s.Failed = failed
	return s, nil
}

// of adds tests (newest first) up.
func of(tests []Test) Speed {
	s := Speed{Days: []Day{}}
	if len(tests) == 0 {
		return s
	}
	s.Last = &tests[0]
	s.Usual = middle("", tests)
	byDay := map[string][]Test{}
	for _, t := range tests {
		d := t.At.Format("2006-01-02")
		byDay[d] = append(byDay[d], t)
	}
	for d, ts := range byDay {
		s.Days = append(s.Days, middle(d, ts))
	}
	slices.SortFunc(s.Days, func(a, b Day) int { return strings.Compare(a.Day, b.Day) })
	return s
}

// middle is the median of ts's speeds, so one bad test doesn't count as a
// slow day.
func middle(day string, ts []Test) Day {
	mid := func(of func(Test) float64) float64 {
		v := make([]float64, len(ts))
		for i, t := range ts {
			v[i] = of(t)
		}
		slices.Sort(v)
		if n := len(v); n%2 == 0 {
			return (v[n/2-1] + v[n/2]) / 2
		}
		return v[len(v)/2]
	}
	return Day{Day: day, Down: mid(func(t Test) float64 { return t.Down }), Up: mid(func(t Test) float64 { return t.Up })}
}

// when is a test's time in loc; zero when neither can be read.
func when(stamp, made string, loc *time.Location) time.Time {
	if t, err := time.Parse(time.RFC3339, stamp); err == nil {
		return t.In(loc)
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", made, loc); err == nil {
		return t
	}
	return time.Time{}
}
