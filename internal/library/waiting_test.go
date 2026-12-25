package library

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// macOS holds the first read of a drive until Allow is clicked: Library says so at once, asks
// only once however often it's opened, and is itself again after.
func TestReadSaysItWaitsForTheDrive(t *testing.T) {
	root, home, drive := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "Hobbies")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(filepath.Join(drive, "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("MEDIA_ROOT="+filepath.ToSlash(drive)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	allow, asked := make(chan struct{}), atomic.Int32{}
	was, wasFor, wasSizes := readDrive, touchFor, RefreshSizes
	readDrive, touchFor = func(string) { asked.Add(1); <-allow }, 50*time.Millisecond
	RefreshSizes = func(string, map[string]string, time.Duration, func() time.Time) bool { return false }
	defer func() { readDrive, touchFor, RefreshSizes = was, wasFor, wasSizes }()
	for range 3 {
		up, err := Read(context.Background(), root)
		if err != nil || up.WaitingFor != "Hobbies" {
			t.Fatalf("%v, waits for %q", err, up.WaitingFor)
		}
		// Every list is there, so no screen or phone trips on it, and none is said to be gone.
		data, _ := json.Marshal(up)
		var said map[string]any
		_ = json.Unmarshal(data, &said)
		for _, k := range []string{"libraries", "activity", "checks", "today", "needs"} {
			if said[k] == nil {
				t.Errorf("%s is null", k)
			}
		}
	}
	if asked.Load() != 1 {
		t.Errorf("asked %d times", asked.Load())
	}
	close(allow)
	deadline := time.Now().Add(5 * time.Second)
	for {
		up, err := Read(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		if up.WaitingFor == "" {
			if !up.Libraries[0].Found && up.Libraries[0].Kind == "music" {
				t.Errorf("music isn't found: %+v", up.Libraries[0])
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("still waiting after Allow")
		}
	}
}

func TestNeverHereOnlyForADriveNothingEverRanOn(t *testing.T) {
	away := filepath.Join("/mnt", "no-such-drive")
	if !neverHere(away, media.Record{}, nil) {
		t.Error("a drive that was never here")
	}
	if neverHere(t.TempDir(), media.Record{}, nil) {
		t.Error("a folder that is here")
	}
	if neverHere(away, media.Record{}, map[string]media.LibrarySize{"music": {Bytes: 4}}) {
		t.Error("a drive measured once is only away")
	}
	ran := media.Record{Last: map[string]map[string]media.Run{"movies": {"scan": {OK: true}}}}
	if neverHere(away, ran, nil) {
		t.Error("a drive something ran on is only away")
	}
	ran.Last["movies"]["scan"] = media.Run{}
	if !neverHere(away, ran, nil) {
		t.Error("a run that failed for want of the drive is no sign of it")
	}
}

// Moved to this computer from a drive that isn't here: downloads follow, and photos too when
// that drive never was. From one that is here, or photos on one only away, they stay.
func TestSetMediaRootTakesDownloadsAndPhotosAlong(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	to := filepath.Join(home, "Media")
	set := func(env string) map[string]string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, ".env"), []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
		var got map[string]string
		if err := SetMediaRoot(root, to, func(v map[string]string) error { got = v; return nil }); err != nil {
			t.Fatal(err)
		}
		return got
	}
	gone := "MEDIA_ROOT=/mnt/no-such-drive\nDOWNLOADS_ROOT=/mnt/no-such-drive/downloads\nIMMICH_UPLOAD_LOCATION=/mnt/no-such-drive/photos\n"
	got := set(gone)
	if got["MEDIA_ROOT"] != to || got["DOWNLOADS_ROOT"] != filepath.Join(to, "downloads") || got["IMMICH_UPLOAD_LOCATION"] != filepath.Join(to, "photos") {
		t.Errorf("never here: %v", got)
	}
	for _, d := range []string{"downloads", "photos"} {
		if _, err := os.Stat(filepath.Join(to, d)); err != nil {
			t.Error(err)
		}
	}
	if got := set("MEDIA_ROOT=/mnt/no-such-drive\nDOWNLOADS_ROOT=/elsewhere/downloads\n"); len(got) != 1 {
		t.Errorf("a folder of its own: %v", got)
	}
	if err := media.KeepSize(home, "music", 4, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := set(gone); len(got) != 2 || got["IMMICH_UPLOAD_LOCATION"] != "" {
		t.Errorf("only away: %v", got)
	}
	here := t.TempDir()
	if got := set("MEDIA_ROOT=" + filepath.ToSlash(here) + "\nDOWNLOADS_ROOT=" + filepath.ToSlash(here) + "/downloads\n"); len(got) != 1 {
		t.Errorf("a drive that is here: %v", got)
	}
}
