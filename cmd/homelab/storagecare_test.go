package main

import (
	"fmt"

	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/storage"
)

// alertTitles are the alerts the homelab kept in its record, by title.
func alertTitles(t *testing.T, root string) []string {
	t.Helper()
	db, err := history.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	as, err := db.Alerts(100)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, a := range as {
		out = append(out, a.Title+": "+a.Body)
	}
	return out
}

func countPrefix(list []string, prefix string) int {
	n := 0
	for _, s := range list {
		if strings.HasPrefix(s, prefix+":") {
			n++
		}
	}
	return n
}

// The owner's Mac on Dec 2: the media drive at 10% free and doctor said ✓.
// Now the watchdog says it once, with what grew, and not every 15 minutes.
func TestWatchdogSaysADiskIsGettingFullOnce(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	media := filepath.Join(root, "media")
	if err := os.MkdirAll(filepath.Join(media, "tv"), 0o755); err != nil {
		t.Fatal(err)
	}
	free := uint64(97_000_000_000)
	cli.CheckDisks = func([]diskspace.Location) []diskspace.Volume {
		return []diskspace.Volume{
			{Names: []string{"homelab folder"}, Path: root, Free: 300 << 30, Total: 460 << 30},
			{Names: []string{"media"}, Path: media, Free: free, Total: 931_000_000_000},
		}
	}
	t.Cleanup(func() { cli.CheckDisks = diskspace.Check })
	// A week of the nightly readings: TV grew 12 GB.
	g := diskspace.GrowthPath(root)
	week := time.Now().AddDate(0, 0, -7)
	if err := diskspace.RecordGrowth(g, week, []diskspace.Measure{{Name: "TV", Path: filepath.Join(media, "tv"), Bytes: 400 << 30}}); err != nil {
		t.Fatal(err)
	}
	if err := diskspace.RecordGrowth(g, time.Now(), []diskspace.Measure{{Name: "TV", Path: filepath.Join(media, "tv"), Bytes: 412 << 30}}); err != nil {
		t.Fatal(err)
	}
	// A folder on no external drive: this computer's disk, by the platform's name ("this Mac", "this machine").
	want := "Homelab: " + host.Current().Machine + "'s disk is getting full"
	out, _ := homelabCmd(t, root, "", "watchdog")
	if strings.Contains(out, "✗ disk") {
		t.Fatalf("a disk getting full is a heads-up, not a failing check:\n%s", out)
	}
	titles := alertTitles(t, root)
	full := 0
	for _, s := range titles {
		if strings.Contains(s, "is getting full: 97 GB free of 931 GB (10%). Grew most this week: TV +12 GB.") {
			full++
		}
	}
	if full != 1 || countPrefix(titles, want) != 1 {
		t.Fatalf("the first run says it once, with what grew: %q", titles)
	}
	homelabCmd(t, root, "", "watchdog")
	homelabCmd(t, root, "", "watchdog")
	if n := countPrefix(alertTitles(t, root), want); n != 1 {
		t.Errorf("three runs: %d alerts, want the one", n)
	}
	// Room again, then full again: said again.
	free = 400 << 30
	homelabCmd(t, root, "", "watchdog")
	free = 97_000_000_000
	homelabCmd(t, root, "", "watchdog")
	if n := countPrefix(alertTitles(t, root), want); n != 2 {
		t.Errorf("after room and full again: %d alerts, want 2", n)
	}
	// Doctor says it too, in yellow, where it said ✓ before.
	if out, _ := homelabCmd(t, root, "", "doctor"); !strings.Contains(out, "is getting full: 97 GB free of 931 GB (10%)") {
		t.Errorf("doctor:\n%s", out)
	}
}

// Switched off (DISK_WARN_PERCENT=0): nothing said, by the watchdog or doctor.
func TestGettingFullSwitchedOff(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "DISK_WARN_PERCENT=0")
	cli.CheckDisks = func([]diskspace.Location) []diskspace.Volume {
		return []diskspace.Volume{{Names: []string{"media"}, Path: root, Free: 97 << 30, Total: 931 << 30}}
	}
	t.Cleanup(func() { cli.CheckDisks = diskspace.Check })
	homelabCmd(t, root, "", "watchdog")
	for _, s := range alertTitles(t, root) {
		if strings.Contains(s, "getting full") {
			t.Errorf("off, yet: %s", s)
		}
	}
	if out, _ := homelabCmd(t, root, "", "doctor"); strings.Contains(out, "getting full") {
		t.Errorf("doctor, off:\n%s", out)
	}
}

// The nightly reading: each app's folder as the backup measured it, and each
// library, measured again when Library's own measure is a week old.
func TestGrowthMeasures(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows' home folder
	media := filepath.Join(home, "Media")
	for _, sub := range []string{"tv", "music"} {
		if err := os.MkdirAll(filepath.Join(media, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(media, "music", "a.flac"), make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	sizes := fmt.Sprintf(`{"tv":{"bytes":%d,"at":%q},"music":{"bytes":1,"at":%q}}`, int64(400)<<30, now.Add(-time.Hour).Format(time.RFC3339), now.Add(-10*24*time.Hour).Format(time.RFC3339))
	if err := os.MkdirAll(filepath.Join(home, ".homelab-media"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".homelab-media", "sizes.json"), []byte(sizes), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &homelab{Homelab: &cli.Homelab{Root: t.TempDir(), Catalog: clitest.CatalogOf(t)}}
	got := h.careCmd().GrowthMeasures(storage.Record{Apps: []storage.Folder{{App: "lidarr", Bytes: 6 << 30}}}, map[string]string{"MEDIA_ROOT": media}, now)
	by := map[string]int64{}
	for _, m := range got {
		by[m.Name] = m.Bytes
	}
	if by["Lidarr"] != 6<<30 || by["TV"] != 400<<30 || by["Music"] != 4096 {
		t.Fatalf("measures: %+v", got)
	}
	if _, ok := by["Movies"]; ok {
		t.Error("a library with no folder is not measured")
	}
}

// The Sunday summary names what grew this week; DIGEST_GROWTH=false leaves it out.
func TestSundaySummarySaysWhatGrew(t *testing.T) {
	for _, on := range []bool{true, false} {
		clitest.FakeDocker(t, nil)
		env := []string{"UPDATES_PAUSED=true", "TUNNEL_TOKEN="}
		if !on {
			env = append(env, "DIGEST_GROWTH=false")
		}
		root, _ := clitest.RepoCopy(t, env...)
		g := diskspace.GrowthPath(root)
		if err := diskspace.RecordGrowth(g, time.Now().AddDate(0, 0, -7), []diskspace.Measure{{Name: "TV", Path: root, Bytes: 400e9}, {Name: "Music", Path: root, Bytes: 90e9}}); err != nil {
			t.Fatal(err)
		}
		if err := diskspace.RecordGrowth(g, time.Now(), []diskspace.Measure{{Name: "TV", Path: root, Bytes: 412e9}, {Name: "Music", Path: root, Bytes: 93e9}}); err != nil {
			t.Fatal(err)
		}
		out, _ := homelabCmd(t, root, "", "digest", "--no-money")
		if said := strings.Contains(out, "Grew most this week: TV +12 GB, Music +3.0 GB"); said != on {
			t.Errorf("DIGEST_GROWTH on=%v, said=%v:\n%s", on, said, out)
		}
	}
}
