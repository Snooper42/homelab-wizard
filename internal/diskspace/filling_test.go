package diskspace

import (
	"path/filepath"
	"testing"
	"time"
)


// The owner's Mac on Dec 2: both disks at 10% free, and nothing said.
func TestFillingAtFifteenPercent(t *testing.T) {
	mac := Volume{Names: []string{"homelab folder"}, Free: 48 * gb, Total: 460 * gb}
	media := Volume{Names: []string{"media"}, Free: 97 * gb, Total: 931 * gb}
	roomy := Volume{Names: []string{"backups"}, Free: 300 * gb, Total: 931 * gb}
	low := Volume{Names: []string{"photos"}, Free: 5 * gb, Total: 460 * gb}
	if mac.Low() || media.Low() {
		t.Fatal("at 10% neither is Low: the red stays at 5%")
	}
	if !mac.Filling(15) || !media.Filling(15) {
		t.Error("at 10% free both are getting full")
	}
	if roomy.Filling(15) {
		t.Error("32% free is not getting full")
	}
	if low.Filling(15) {
		t.Error("a Low disk has its red, not the yellow too")
	}
	if mac.Filling(0) || media.Filling(0) {
		t.Error("DISK_WARN_PERCENT=0 is never")
	}
	edge := Volume{Free: 15 * gb, Total: 100 * gb}
	if !edge.Filling(15) {
		t.Error("15% free is at the line, so it counts")
	}
}

func TestWarnPercent(t *testing.T) {
	for in, want := range map[string]int{"": 15, "15": 15, "20": 20, "20%": 20, " 10 ": 10, "0": 0, "lots": 15, "-3": 15, "90": 50} {
		if got := WarnPercent(map[string]string{WarnKey: in}); got != want {
			t.Errorf("DISK_WARN_PERCENT=%q: %d, want %d", in, got, want)
		}
	}
}

// Said once until it changes: not every 15 minutes, and again only after
// the disk had room in between.
func TestStepFillingSaysOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "disk-filling.json")
	full := Volume{Names: []string{"media"}, Free: 97 * gb, Total: 931 * gb}
	room := Volume{Names: []string{"media"}, Free: 300 * gb, Total: 931 * gb}
	red := Volume{Names: []string{"media"}, Free: 20 * gb, Total: 931 * gb}
	step := func(v Volume, pct int) int {
		t.Helper()
		got, err := StepFilling(path, []Volume{v}, pct)
		if err != nil {
			t.Fatal(err)
		}
		return len(got)
	}
	if step(full, 15) != 1 {
		t.Fatal("the first run at 10% says it")
	}
	if step(full, 15) != 0 || step(full, 15) != 0 {
		t.Error("the next runs say nothing more")
	}
	if step(red, 15) != 0 || step(full, 15) != 0 {
		t.Error("down to the red and back up: still the same filling disk, not said again")
	}
	if step(room, 15) != 0 {
		t.Error("room again says nothing")
	}
	if step(full, 15) != 1 {
		t.Error("filling again after room: said again")
	}
	if _, err := StepFilling(path, nil, 15); err != nil {
		t.Fatal(err)
	}
	if step(full, 15) != 0 {
		t.Error("a drive unplugged for a run keeps its note")
	}
	if step(full, 0) != 0 {
		t.Error("switched off: nothing said")
	}
	if step(full, 15) != 1 {
		t.Error("switched on again: said, as the note was forgotten")
	}
}

func TestGrowthThisWeek(t *testing.T) {
	path := filepath.Join(t.TempDir(), "growth.json")
	day := func(d int) time.Time { return time.Date(2026, 12, d, 3, 0, 0, 0, time.Local) }
	m := func(tv, music, lidarr int64) []Measure {
		return []Measure{{"TV", "/Volumes/Media/tv", tv}, {"Music", "/Volumes/Media/music", music}, {"Lidarr", "/h/data/appdata/lidarr", lidarr}}
	}
	if err := RecordGrowth(path, day(1), m(400*gb, 90*gb, 5*gb)); err != nil {
		t.Fatal(err)
	}
	if err := RecordGrowth(path, day(3), m(405*gb, 90*gb, 5*gb)); err != nil {
		t.Fatal(err)
	}
	if g := Grown(LoadGrowth(path)); g != nil {
		t.Errorf("two days apart is not a week: %v", g)
	}
	for d := 4; d <= 8; d++ {
		if err := RecordGrowth(path, day(d), m(int64(400+2*d)*gb, 90*gb+gb/2, 6*gb+gb/4)); err != nil {
			t.Fatal(err)
		}
	}
	// A second reading the same day replaces the first.
	if err := RecordGrowth(path, day(8), m(412*gb, 93*gb, 5*gb+gb/2)); err != nil {
		t.Fatal(err)
	}
	rs := LoadGrowth(path)
	if len(rs) != 7 {
		t.Fatalf("%d readings, want one a day: %+v", len(rs), rs)
	}
	g := Grown(rs)
	if len(g) != 2 || g[0].Name != "TV" || g[0].Bytes != 12*gb || g[1].Name != "Music" || g[1].Bytes != 3*gb {
		t.Fatalf("this week (Dec 1 to Dec 8): %+v, want TV +12 GB, Music +3 GB, and Lidarr, under 1 GB, left out", g)
	}
	if w := GrowthWords(g, 3); w != "TV +12 GB, Music +3.0 GB" {
		t.Errorf("words: %q", w)
	}
	// Two weeks on, the oldest readings are gone.
	if err := RecordGrowth(path, day(25), m(500*gb, 93*gb, 6*gb)); err != nil {
		t.Fatal(err)
	}
	for _, r := range LoadGrowth(path) {
		if r.Day < "2026-12-10" {
			t.Errorf("kept %s, older than two weeks", r.Day)
		}
	}
}

func TestGrowthOnDisk(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	g := []Measure{{"TV", a, 12 * gb}, {"Lidarr", filepath.Join(b, "gone"), 2 * gb}}
	if got := OnDisk(g, Volume{Path: a}); len(got) != 1 || got[0].Name != "TV" {
		t.Errorf("on a's disk: %+v", got)
	}
}
