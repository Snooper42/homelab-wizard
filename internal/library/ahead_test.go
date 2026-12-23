package library

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/diskspace"
)

// The drive says about when it fills and what grew, from the readings kept; nothing without enough of them, or when it
// is over a year away.
func TestTheDriveSaysWhenItFills(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	movies := filepath.Join(home, "movies")
	touch(t, filepath.Join(movies, "Heat (1995)", "Heat.mkv"), time.Hour)
	locs := []diskspace.Location{{Name: "movies", Path: movies}}
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	// The disk's readings go by the first of the homelab's own folders on it.
	key := diskspace.Check(append(diskspace.Locations(root, home, nil), locs...))[0].Names[0]
	keep := func(perDay uint64) {
		t.Helper()
		for i := 10; i >= 0; i-- {
			v := diskspace.Volume{Names: []string{key}, Free: 1000e9 + uint64(i)*perDay, Total: 4000e9}
			if err := diskspace.Record(diskspace.HistoryPath(root), []diskspace.Volume{v}, now.AddDate(0, 0, -i)); err != nil {
				t.Fatal(err)
			}
		}
	}
	var d TidyDrive
	d.ahead(root, home, nil, locs, now)
	if d.FullOn != "" || d.Grew != "" {
		t.Errorf("said with no readings: %+v", d)
	}
	keep(10e9)
	for i, size := range map[int]int64{7: 100 << 30, 0: 112 << 30} {
		if err := diskspace.RecordGrowth(diskspace.GrowthPath(root), now.AddDate(0, 0, -i), []diskspace.Measure{{Name: "Movies", Kind: "movies", Path: movies, Bytes: size}}); err != nil {
			t.Fatal(err)
		}
	}
	d.ahead(root, home, nil, locs, now)
	if want := now.AddDate(0, 0, 100); d.FullOn != want.Format(time.DateOnly) && d.FullOn != want.AddDate(0, 0, -1).Format(time.DateOnly) {
		t.Errorf("1 TB free at 10 GB a day is full on %q, want about %s", d.FullOn, want.Format(time.DateOnly))
	}
	if !strings.HasPrefix(d.Grew, "Movies +") {
		t.Errorf("grew: %q", d.Grew)
	}
	keep(1e9)
	d = TidyDrive{}
	if d.ahead(root, home, nil, locs, now); d.FullOn != "" {
		t.Errorf("nearly three years away, and said: %q", d.FullOn)
	}
	(*TidyDrive)(nil).ahead(root, home, nil, locs, now)
}
