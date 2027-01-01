package diskspace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Settings › Storage's disks: the homelab folder's own with its size and what takes it, what macOS could free only
// where something can ask it, and a warning once it is under DISK_WARN_PERCENT.
func TestDisks(t *testing.T) {
	root := t.TempDir()
	movies := filepath.Join(root, "Movies")
	mkdirs(t, movies)
	if err := os.WriteFile(filepath.Join(movies, "a.mkv"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RecordGrowth(GrowthPath(root), time.Now(), []Measure{{Name: "Movies", Kind: "movies", Path: movies, Bytes: 5 << 30}}); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"MEDIA_ROOT": root}
	got := Disks(root, root, env, nil)
	if len(got) == 0 {
		t.Fatal("no disk under the homelab folder")
	}
	d := got[0]
	if !strings.Contains(d.Label, "homelab folder") || d.Total == 0 || d.Free > d.Total || d.Space == "" {
		t.Errorf("the homelab folder's disk: %+v", d)
	}
	if !slices.Contains(d.Keeps, "media") || slices.Contains(d.Keeps, "downloads") {
		t.Errorf("the folders on it, with only the media folder set: %q", d.Keeps)
	}
	if d.Purgeable != 0 {
		t.Errorf("purgeable %d with nothing to ask", d.Purgeable)
	}
	if len(d.Parts) == 0 {
		t.Error("a measured folder takes no part of its disk")
	}
	if asked := Disks(root, root, env, func(string, uint64) uint64 { return 7 })[0]; asked.Purgeable != 7 {
		t.Errorf("purgeable %d, asked for 7", asked.Purgeable)
	}
	if d.FullIn != 0 {
		t.Errorf("full in %d days with no history", d.FullIn)
	}
}

// A disk that fills says in how many days it is full; one that doesn't, or won't be for years, says nothing.
func TestDisksSayWhenTheyAreFull(t *testing.T) {
	root := t.TempDir()
	first := Check(Locations(root, root, nil))[0]
	for name, c := range map[string]struct {
		aDay uint64
		want int
	}{"filling": {first.Free / 20, 20}, "steady": {0, 0}, "years away": {first.Free / 5000, 0}} {
		path := HistoryPath(root)
		_ = os.Remove(path)
		for i := range uint64(10) {
			v := first
			v.Free += (9 - i) * c.aDay
			v.Total += 9 * c.aDay
			if err := Record(path, []Volume{v}, time.Now().AddDate(0, 0, int(i)-9)); err != nil { // #nosec G115 -- under ten
				t.Fatal(err)
			}
		}
		if got := Disks(root, root, nil, nil)[0].FullIn; got < c.want-1 || got > c.want+1 {
			t.Errorf("%s: full in %d days, want about %d", name, got, c.want)
		}
	}
}

// What a disk warns of goes by its own space, never by the machine the test runs on.
func TestDiskWarnings(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		name         string
		free         uint64
		warnAt       int
		filling, low bool
	}{
		{"half free", 500 * gb, 15, false, false},
		{"14% free", 140 * gb, 15, true, false},
		{"14% free, no heads-up", 140 * gb, 0, false, false},
		{"almost none", 1 * gb, 15, false, true},
	} {
		d := disk(Volume{Names: []string{"homelab folder"}, Path: t.TempDir(), Free: c.free, Total: 1000 * gb}, nil, nil, c.warnAt, nil)
		if d.Filling != c.filling || d.Low != c.low {
			t.Errorf("%s: filling %v, low %v", c.name, d.Filling, d.Low)
		}
		if strings.HasPrefix(d.Hint, "Under ") != c.low {
			t.Errorf("%s: the hint is %q", c.name, d.Hint)
		}
	}
}
