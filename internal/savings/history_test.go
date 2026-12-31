package savings

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "savings-history.json")
	if len(LoadHistory(path)) != 0 {
		t.Fatal("no file means no points")
	}
	day := time.Date(2026, 10, 10, 4, 30, 0, 0, time.UTC)
	for i, v := range []float64{3000, 3100, 3200} {
		if err := Record(path, day.AddDate(0, 0, i), v, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := Record(path, day.AddDate(0, 0, 2).Add(time.Hour), 3292, 700); err != nil { // the same day again
		t.Fatal(err)
	}
	pts := LoadHistory(path)
	if len(pts) != 3 || pts[0].Date != "2026-10-10" || pts[2].Annual != 3292 {
		t.Fatalf("points: %+v", pts)
	}
	if err := Record(path, day.AddDate(0, 0, keepDays+1), 3300, 0); err != nil {
		t.Fatal(err)
	}
	if pts := LoadHistory(path); len(pts) != 3 || pts[0].Date != "2026-10-11" {
		t.Fatalf("old points should go: %+v", pts)
	}
}

func TestRecordKeepsYourOwnMediaApart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "savings-history.json")
	if err := os.WriteFile(path, []byte(`[{"date":"2026-12-30","annual":3000}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Record(path, time.Date(2026, 12, 31, 3, 30, 0, 0, time.UTC), 3292, 0); err != nil {
		t.Fatal(err)
	}
	pts := LoadHistory(path)
	if len(pts) != 2 || pts[0].Library != nil || pts[1].Library == nil || *pts[1].Library != 0 {
		t.Fatalf("an older night can't say, a night with none says 0: %+v", pts)
	}
}
