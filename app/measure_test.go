package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
)

// Measure now: the photos, downloads and backups folders measured now, the apps' folders kept as the last backup
// measured them (an older reading's too, by their folder), and each disk given its parts by kind.
func TestMeasureStorageNow(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	for _, f := range []string{"compose.yaml", ".env.example"} {
		if err := os.WriteFile(filepath.Join(root, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	photos := filepath.Join(root, "photos")
	if err := os.MkdirAll(photos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(photos, "a.jpg"), make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("IMMICH_UPLOAD_LOCATION=./photos\nMEDIA_ROOT="+filepath.Join(root, "nomedia")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lidarr := filepath.Join(appdata.Dir(root), "lidarr")
	if err := os.MkdirAll(lidarr, 0o755); err != nil {
		t.Fatal(err)
	}
	// Last night's reading, from before kinds were kept: Lidarr's folder, and Photos at a size now out of date.
	yesterday := time.Now().AddDate(0, 0, -1)
	if err := diskspace.RecordGrowth(diskspace.GrowthPath(root), yesterday, []diskspace.Measure{
		{Name: "Lidarr", Path: lidarr, Bytes: 5 << 30}, {Name: "Photos", Path: photos, Bytes: 9 << 30}}); err != nil {
		t.Fatal(err)
	}
	ds, err := (&App{root: root}).MeasureStorage()
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) == 0 {
		t.Fatal("no disks")
	}
	parts := map[string]int64{}
	for _, p := range ds[0].Parts {
		parts[p.Kind] = p.Bytes
	}
	if parts["apps"] != 5<<30 {
		t.Errorf("apps %d, want Lidarr's 5 GB kept from the last reading (parts %+v)", parts["apps"], ds[0].Parts)
	}
	if parts["photos"] < 1<<20 || parts["photos"] > 2<<20 {
		t.Errorf("photos %d, want measured now (1 MB), not last night's 9 GB", parts["photos"])
	}
	rs := diskspace.LoadGrowth(diskspace.GrowthPath(root))
	if len(rs) != 2 || rs[1].Day != time.Now().Format(time.DateOnly) {
		t.Errorf("readings %+v, want last night's and today's", rs)
	}
	if _, err := (&App{root: t.TempDir()}).MeasureStorage(); err == nil {
		t.Error("measured with no homelab folder")
	}
}
