package core

import (
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/monthly"
	"github.com/Snooper42/homelab-wizard/internal/savings"
)

// MonthView is one month added up, and the months there are.
type MonthView struct {
	Months []string       `json:"months"` // newest first
	Report monthly.Report `json:"report"`
}

// MonthSources are the records a day is written down from.
func MonthSources(root string, now time.Time) monthly.Sources {
	s := monthly.Sources{Watchdog: health.LoadState(health.StatePath(root)), Nights: backup.LoadNights(backup.NightsPath(root))}
	oldest := now.AddDate(0, 0, -health.KeepDays)
	for before := int64(0); ; {
		page, err := history.List(root, history.Filter{Before: before, Limit: 500})
		if err != nil || len(page) == 0 {
			return s
		}
		s.Done = append(s.Done, page...)
		last := page[len(page)-1]
		if last.At.Before(oldest) {
			return s
		}
		before = last.ID
	}
}

// Month adds month ("2026-12"; "" for the newest) up, today so far with it.
func Month(root, month string, now time.Time) MonthView {
	days := monthly.Merge(monthly.Load(monthly.Path(root)), monthly.Days(now, MonthSources(root, now)), now)
	v := MonthView{Months: monthly.Months(days)}
	if month == "" {
		month = now.Format("2006-01")
		if len(v.Months) > 0 {
			month = v.Months[0]
		}
	}
	yearly := map[string]float64{}
	for _, p := range savings.LoadHistory(savings.HistoryPath(root)) {
		yearly[p.Date] = p.Annual
	}
	tests := backup.LoadRestoreLog(filepath.Join(root, "scripts", "logs", "restore-test.json")).History
	v.Report = monthly.Of(month, days, tests, yearly, now)
	return v
}
