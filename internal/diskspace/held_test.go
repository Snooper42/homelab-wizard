package diskspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHeldOnADisk(t *testing.T) {
	d := t.TempDir()
	small, big, gone := filepath.Join(d, "small"), filepath.Join(d, "big"), filepath.Join(d, "gone")
	mkdirs(t, small, big)
	rs := []Reading{{Day: "2026-12-31", Measures: []Measure{
		{Kind: "trash", Path: small, Bytes: HeldFrom - 1},
		{Kind: "trash", Path: big, Bytes: 52 * gb},
		{Kind: "trash", Path: gone, Bytes: 9 * gb}, // emptied away since
		{Kind: "downloads", Path: big, Bytes: 9 * gb},
	}}}
	if got := heldOn(rs, Volume{Path: d}); len(got) != 1 || got[0] != (Held{Bytes: 52 * gb}) {
		t.Errorf("held %+v, want the drive's 52 GB alone", got)
	}
	if heldOn(nil, Volume{Path: d}) != nil {
		t.Error("held with no reading")
	}
}

func TestDriveNamedTakesOnlyTheHomelabsDrives(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"Hobbies", "", "..", "/", root} {
		if drive, err := DriveNamed(name, root, t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "keeps nothing on") {
			t.Errorf("%q gave %q, %v", name, drive, err)
		}
	}
}

func TestMeasureAgain(t *testing.T) {
	d := t.TempDir()
	record, trash, other := filepath.Join(d, "data", "growth.json"), filepath.Join(d, "trash"), filepath.Join(d, "other")
	if err := MeasureAgain(record, trash); err != nil || LoadGrowth(record) != nil {
		t.Fatalf("with no reading: %v", err)
	}
	mkdirs(t, trash, other)
	day := time.Date(2026, 12, 31, 3, 0, 0, 0, time.Local)
	if err := RecordGrowth(record, day, []Measure{{Kind: "trash", Path: trash, Bytes: 32 * gb}, {Kind: "tv", Path: other, Bytes: 7 * gb}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(trash, "left"), make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MeasureAgain(record, trash); err != nil {
		t.Fatal(err)
	}
	rs := LoadGrowth(record)
	if len(rs) != 1 || rs[0].Day != "2026-12-31" || rs[0].Measures[1].Bytes != 7*gb || rs[0].Measures[0].Bytes < 1<<20 || rs[0].Measures[0].Bytes > 2<<20 {
		t.Errorf("read again as %+v", rs)
	}
	if err := os.RemoveAll(trash); err != nil {
		t.Fatal(err)
	}
	if err := MeasureAgain(record, trash); err != nil || LoadGrowth(record)[0].Measures[0].Bytes != 0 {
		t.Errorf("a trash that's gone holds nothing: %v", err)
	}
}
