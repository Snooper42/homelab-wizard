package core

import (
	"fmt"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/monthly"
	"github.com/Snooper42/homelab-wizard/internal/savings"
)

func TestAMonthIsAddedUpWithTodaySoFar(t *testing.T) {
	root, now := t.TempDir(), time.Now()
	if v := Month(root, "", now); v.Report.Month != now.Format("2006-01") || len(v.Months) != 0 || v.Report.Days != 0 {
		t.Fatalf("a new homelab: %+v", v)
	}
	if err := backup.RecordNight(backup.NightsPath(root), now, map[string]string{"immich": backup.NightCopied}); err != nil {
		t.Fatal(err)
	}
	if err := savings.Record(savings.HistoryPath(root), now, 365, 0); err != nil {
		t.Fatal(err)
	}
	// More than one page of what was done is read.
	db, err := history.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 510 {
		if err := db.Add(history.Entry{At: now, Kind: "update", App: fmt.Sprint("app", i%3), Who: history.Nightly, Text: "Updated"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if s := MonthSources(root, now); len(s.Done) != 510 {
		t.Errorf("%d of 510 read", len(s.Done))
	}
	if err := monthly.Record(monthly.Path(root), now, MonthSources(root, now)); err != nil {
		t.Fatal(err)
	}
	v := Month(root, "", now)
	if r := v.Report; r.Days != 1 || r.Nights != 1 || r.Updates != 3 || r.Saved < .99 || r.Saved > 1.01 || len(v.Months) != 1 {
		t.Errorf("month = %+v", v)
	}
	if v := Month(root, "2020-01", now); v.Report.Days != 0 || v.Report.Month != "2020-01" {
		t.Errorf("a month with nothing: %+v", v)
	}
}
