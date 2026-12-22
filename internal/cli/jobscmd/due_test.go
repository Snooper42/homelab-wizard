package jobscmd

import (
	"testing"
	"time"
)

// The nightly backup: once after 3:30, late if the machine was off then,
// and once a day on the days the clocks change.
func TestBackupDue(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no time zones on this machine")
	}
	at := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2026, month, day, hour, minute, 0, 0, ny)
	}
	for _, c := range []struct {
		name      string
		now, last time.Time
		want      bool
	}{
		{"never yet", at(12, 2, 9, 0), time.Time{}, true},
		{"before tonight's time, last night's done", at(12, 2, 3, 29), at(12, 1, 3, 31), false},
		{"at its time", at(12, 2, 3, 30), at(12, 1, 3, 31), true},
		{"done tonight", at(12, 2, 23, 0), at(12, 2, 3, 30), false},
		{"asleep at its time", at(12, 2, 8, 0), at(12, 1, 3, 31), true},
		{"missed last night, opened before tonight's", at(12, 2, 1, 0), at(11, 30, 3, 31), true},
		{"one by hand in the evening", at(12, 2, 3, 30), at(12, 1, 20, 0), true},
		{"clocks forward (Mar 8), done", at(3, 8, 12, 0), at(3, 8, 3, 31), false},
		{"clocks forward, the day after", at(3, 9, 3, 30), at(3, 8, 3, 31), true},
		{"clocks back (Nov 1), before", at(11, 1, 3, 29), at(10, 31, 3, 31), false},
		{"clocks back, at its time", at(11, 1, 3, 30), at(10, 31, 3, 31), true},
	} {
		if got := BackupDue(c.now, c.last); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The updates follow WATCHTOWER_SCHEDULE's hour, and never the backup's.
func TestUpdateDueFollowsItsSetting(t *testing.T) {
	now := time.Date(2026, 12, 2, 5, 0, 0, 0, time.Local)
	last := now.AddDate(0, 0, -1).Add(90 * time.Minute) // 6:30 yesterday
	if !UpdateDue(now, last, nil) {
		t.Error("4:00 by default, and it is 5:00")
	}
	if UpdateDue(now, last, map[string]string{"WATCHTOWER_SCHEDULE": "0 0 6 * * *"}) {
		t.Error("set to 6:00, and it is 5:00")
	}
}
