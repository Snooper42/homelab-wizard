package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Each job a restore test can compare is found where it lives here, with
// the folders the job leaves out left out of the sample too; the jobs whose
// files can't be compared (tonight's dumps, the secrets) are not offered.
func TestRestoreSource(t *testing.T) {
	jellyfin := filepath.Join(t.TempDir(), "jellyfin") // absolute on every system
	root, media := clitest.RepoCopy(t, "JELLYFIN_DATA_DIR="+jellyfin, "SYNC_ROOT=./data/sync")
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	env := h.EnvMap()
	want := map[string]struct {
		dir, prefix string
		skip        []string
	}{
		"Homelab Photos":         {filepath.Join(media, "photos"), "/source/immich/", nil},
		"Homelab AppData":        {filepath.Join(root, "data", "appdata"), "/source/appdata/", []string{"duplicati"}},
		"Homelab Stack Data":     {filepath.Join(root, "appdata"), "/source/homelab-appdata/", nil},
		"Homelab Infrastructure": {filepath.Join(root, "stacks"), "/source/stacks/", nil},
		"Homelab Jellyfin":       {jellyfin, "/source/jellyfin/", []string{"cache", "transcodes", "log"}},
		"Homelab Calibre":        {filepath.Join(media, "Books"), "/source/calibre/", nil},
		"Homelab Files":          {filepath.Join(root, "data", "sync"), "/source/sync/", nil},
	}
	for _, j := range duplicati.HomelabJobs {
		dir, prefix, skip, ok := h.backupCmd().RestoreSource(j, env)
		w, compared := want[j.Name]
		if ok != compared {
			t.Errorf("%s: offered %v, want %v", j.Name, ok, compared)
			continue
		}
		if ok && (filepath.Clean(dir) != filepath.Clean(w.dir) || prefix != w.prefix || !slices.Equal(skip, w.skip)) {
			t.Errorf("%s: %q %q %v, want %q %q %v", j.Name, dir, prefix, skip, w.dir, w.prefix, w.skip)
		}
	}
}

// Without --job, the restore test takes the job whose restore was tested
// longest ago, never-tested first in the night's order, among the jobs
// Duplicati has run: each job takes its turn (SRE audit M4).
func TestPickRestoreJobRotates(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	env := h.EnvMap()
	now := time.Date(2026, 11, 28, 5, 0, 0, 0, time.UTC)
	jobs := []duplicati.Job{
		{Name: "Homelab Photos", LastFinished: now},
		{Name: "Homelab Databases", LastFinished: now},
		{Name: "Homelab Secrets", LastFinished: now},
		{Name: "Homelab AppData", LastFinished: now},
		{Name: "Homelab Files"}, // made, never run
	}
	pick := func() string {
		t.Helper()
		j, err := h.backupCmd().PickRestoreJob(jobs, env)
		if err != nil {
			t.Fatal(err)
		}
		return j.Name
	}
	if got := pick(); got != "Homelab Photos" {
		t.Errorf("nothing tested yet: %s, want Homelab Photos (first in the night)", got)
	}
	record := func(job, engine string, when time.Time, passed bool) {
		l := backup.LoadRestoreLog(h.backupCmd().RestoreLogPath())
		l.Record(backup.RestoreRun{When: when, Job: job, Engine: engine, Passed: passed, Summary: "x"})
		if err := l.Save(h.backupCmd().RestoreLogPath()); err != nil {
			t.Fatal(err)
		}
	}
	record("Homelab Photos", "", now.AddDate(0, 0, -1), true)
	if got := pick(); got != "Homelab AppData" {
		t.Errorf("Photos tested yesterday: %s, want Homelab AppData (never tested)", got)
	}
	record("Homelab AppData", "", now.AddDate(0, 0, -30), false) // a failure counts as its turn
	if got := pick(); got != "Homelab AppData" {
		t.Errorf("AppData tested a month ago: %s, want it again", got)
	}
	record("Homelab AppData", "kopia", now, true) // Kopia's test is not Duplicati's
	if got := pick(); got != "Homelab AppData" {
		t.Errorf("a Kopia test took AppData's turn: %s", got)
	}
	record("Homelab AppData", "", now, true)
	if got := pick(); got != "Homelab Photos" {
		t.Errorf("both tested, Photos longer ago: %s", got)
	}
	if _, err := h.backupCmd().PickRestoreJob([]duplicati.Job{{Name: "Homelab AppData"}, {Name: "Homelab Secrets", LastFinished: now}}, env); err == nil || !strings.Contains(err.Error(), "no backup job has finished") {
		t.Errorf("no comparable job has run: %v", err)
	}
}

// What a restore test would download first is counted from the cloud
// drive's placeholders only, so a photo library kept online only is not
// pulled down for a monthly test.
func TestOnlineOnly(t *testing.T) {
	was := backupcmd.DatalessFile
	t.Cleanup(func() { backupcmd.DatalessFile = was })
	backupcmd.DatalessFile = func(fi fs.FileInfo) bool { return strings.HasSuffix(fi.Name(), ".dblock.zip.aes") }
	dir := t.TempDir()
	for name, size := range map[string]int64{"a.dblock.zip.aes": 3 << 20, "b.dblock.zip.aes": 1 << 10, "c.dlist.zip.aes": 5 << 20} {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if got := backupcmd.OnlineOnly(dir); got != 3<<20+1<<10 {
		t.Errorf("onlineOnly = %d", got)
	}
	if got := backupcmd.OnlineOnly(filepath.Join(dir, "missing")); got != 0 {
		t.Errorf("a folder not here: %d", got)
	}
}
