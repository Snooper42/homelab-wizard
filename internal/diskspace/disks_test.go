package diskspace

import (
	"os"
	"path/filepath"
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
	if d.Purgeable != 0 {
		t.Errorf("purgeable %d with nothing to ask", d.Purgeable)
	}
	if len(d.Parts) == 0 {
		t.Error("a measured folder takes no part of its disk")
	}
	env["DISK_WARN_PERCENT"] = "100"
	full := Disks(root, root, env, func(string, uint64) uint64 { return 7 })[0]
	if full.Purgeable != 7 || !(full.Filling || full.Low) {
		t.Errorf("asked, and under what it warns at: %+v", full)
	}
	if full.Low && !strings.HasPrefix(full.Hint, "Under ") {
		t.Errorf("a full disk says nothing to do: %+v", full)
	}
}
