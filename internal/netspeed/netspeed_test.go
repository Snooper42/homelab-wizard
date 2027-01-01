package netspeed

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	zone = time.FixedZone("home", -5*3600)
	now  = time.Date(2026, 12, 31, 20, 0, 0, 0, zone)
)

// results makes Speedtest Tracker's table, as its migrations do, with rows.
func results(t *testing.T, rows ...[]any) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "a #1 50% home", "database.sqlite")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+strings.NewReplacer("%", "%25", "#", "%23").Replace(filepath.ToSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE results (id integer primary key autoincrement not null, service varchar not null default 'ookla',
		ping float, download integer, upload integer, comments text, data text, status varchar not null,
		scheduled tinyint(1) not null default 0, created_at datetime, updated_at datetime)`); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO results (data, created_at, status, download, upload, ping) VALUES (?, ?, ?, ?, ?, ?)`, r...); err != nil {
			t.Fatal(err)
		}
	}
	return file
}

func stamp(at string) string {
	return `{"type":"result","timestamp":"` + at + `","interface":{"externalIp":"203.0.113.9"},"isp":"Example"}`
}

func TestTheSpeedIsTheLastTestAndTheUsualOne(t *testing.T) {
	file := results(t,
		[]any{stamp("2026-11-01T12:00:00Z"), "2026-11-01 07:00:00", "completed", 1, 1, 1}, // too long ago
		[]any{stamp("2026-12-30T15:00:00Z"), "2026-12-30 10:00:00", "completed", 50_000_000, 5_000_000, 11.5},
		[]any{stamp("2026-12-30T21:00:00Z"), "2026-12-30 16:00:00", "completed", 1_000_000, 5_000_000, 90},
		[]any{stamp("2026-12-31T02:00:00Z"), "2026-12-30 21:00:00", "completed", 52_000_000, 5_000_000, 12}, // still the 30th at home
		[]any{nil, "2026-12-31 10:00:00", "completed", 60_000_000, 6_000_000, 10},                           // no time of its own
		[]any{"not json", "", "completed", 9, 9, 9},                                                         // no time at all
		[]any{nil, "2026-12-31 19:59:00", "running", nil, nil, nil})
	s, err := Read(file, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Last == nil || s.Last.Down != 480e6 || s.Last.Up != 48e6 || s.Last.Ping != 10 || !s.Last.At.Equal(time.Date(2026, 12, 31, 10, 0, 0, 0, zone)) {
		t.Errorf("last: %+v", s.Last)
	}
	if s.Failed != nil {
		t.Errorf("failed at %v", s.Failed)
	}
	if want := []Day{{"2026-12-30", 400e6, 40e6}, {"2026-12-31", 480e6, 48e6}}; len(s.Days) != 2 || s.Days[0] != want[0] || s.Days[1] != want[1] {
		t.Errorf("days: %+v", s.Days)
	}
	if s.Usual.Down != (400e6+416e6)/2 {
		t.Errorf("usual: %+v", s.Usual)
	}
	// Where the home is on the internet stays in Speedtest Tracker.
	if b, _ := json.Marshal(s); strings.Contains(string(b), "203.0.113") || strings.Contains(string(b), "Example") {
		t.Errorf("says too much: %s", b)
	}
}

func TestATestThatFailedLastIsSaid(t *testing.T) {
	good := []any{nil, "2026-12-31 10:00:00", "completed", 60_000_000, 6_000_000, 10}
	bad := []any{nil, "2026-12-31 16:00:00", "failed", nil, nil, nil}
	s, err := Read(results(t, good, bad), now)
	if err != nil || s.Failed == nil || s.Failed.Hour() != 16 || s.Last == nil || s.Last.Down != 480e6 {
		t.Errorf("%+v %v", s, err)
	}
	if s, err = Read(results(t, bad, good), now); err != nil || s.Failed != nil {
		t.Errorf("a failure since made good: %+v %v", s, err)
	}
}

func TestNothingTestedYet(t *testing.T) {
	for _, file := range []string{Path(t.TempDir()), results(t)} {
		if s, err := Read(file, now); err != nil || s.Last != nil || s.Days == nil {
			t.Errorf("%s: %+v %v", file, s, err)
		}
	}
	// Another kind of file there is an error, not an empty card.
	junk := filepath.Join(t.TempDir(), "database.sqlite")
	if err := os.WriteFile(junk, []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(junk, now); err == nil || !strings.Contains(err.Error(), "Speedtest Tracker") {
		t.Errorf("junk: %v", err)
	}
}
