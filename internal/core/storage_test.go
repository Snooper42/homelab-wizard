package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
)

// Measure now walks the libraries as they are, and keeps the apps' folders as the last backup measured them.
func TestMeasureStorage(t *testing.T) {
	away(t)
	drive := t.TempDir()
	root := homelab(t, "MEDIA_ROOT="+drive+"\n")
	if err := os.MkdirAll(filepath.Join(drive, "movies"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(drive, "movies", "film.mkv"), make([]byte, 64<<10), 0o644); err != nil {
		t.Fatal(err)
	}
	path := diskspace.GrowthPath(root)
	old := []diskspace.Measure{
		{Name: "Immich", Kind: "app", Path: "immich", Bytes: 7},
		{Name: "ntfy", Path: filepath.Join(appdata.Dir(root), "ntfy"), Bytes: 5},
		{Name: "Gone", Kind: "music", Path: filepath.Join(drive, "Gone"), Bytes: 9},
	}
	if err := diskspace.RecordGrowth(path, time.Now().AddDate(0, 0, -1), old); err != nil {
		t.Fatal(err)
	}
	if err := MeasureStorage(root); err != nil {
		t.Fatal(err)
	}
	rs := diskspace.LoadGrowth(path)
	got := map[string]int64{}
	for _, m := range rs[len(rs)-1].Measures {
		got[filepath.Base(m.Path)] = m.Bytes
	}
	if len(rs) != 2 || got["immich"] != 7 || got["ntfy"] != 5 || got["movies"] < 64<<10 {
		t.Errorf("%d readings, the last %v", len(rs), got)
	}
	if _, ok := got["Gone"]; ok {
		t.Error("a folder that is gone is still counted")
	}
	if err := MeasureStorage(t.TempDir()); err == nil {
		t.Error("measured a folder that is no homelab")
	}
}

// The page gets a list of problems, never null, and an error when the command said none of it.
func TestLogReport(t *testing.T) {
	r, err := LogReport([]string{"Reading the log…", `{"schema":1,"type":"step","data":{}}`, `{"schema":1,"type":"problems","data":{}}`})
	if err != nil || r.Problems == nil || len(r.Problems) != 0 {
		t.Errorf("%+v %v", r, err)
	}
	if _, err := LogReport([]string{"nothing"}); err == nil {
		t.Error("no report, and no error")
	}
}
