package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Not set up is a library that never was, with its drive there. A drive away, a library that
// ever ran or was measured, or one with a folder chosen in .env is Folder not found instead: its
// files are never taken as gone.
func TestNotSetUpNeverForADriveAwayOrALibraryThatRan(t *testing.T) {
	root := t.TempDir()
	here := TidyLibrary{Kind: "comics", Folder: filepath.Join(root, "comics")}
	if !notSetUp(here, nil) {
		t.Error("a library never there, its drive plugged in, is Not set up")
	}
	away := TidyLibrary{Kind: "music", Folder: filepath.Join(root, "Hobbies", "music")}
	if notSetUp(away, nil) {
		t.Error("a library whose drive is away is Not set up")
	}
	ran := here
	ran.Last = map[string]media.Run{"scan": {OK: true, At: time.Now()}}
	measured := here
	measured.Size = 1
	found := here
	found.Found = true
	for name, l := range map[string]TidyLibrary{"ran": ran, "measured": measured, "found": found} {
		if notSetUp(l, nil) {
			t.Errorf("%s: Not set up", name)
		}
	}
	if notSetUp(here, map[string]string{"TIDY_COMICS_LIBRARY": "/x/comics"}) {
		t.Error("a library with its own folder in .env is Not set up")
	}
}

// Games: each platform under roms/ with its games, a multi-file set counted once; BIOS and saves
// left alone; a games folder that isn't there is Not set up only while its drive is.
func TestReadGamesCountsSetsOnce(t *testing.T) {
	root := t.TempDir()
	write := func(p string) {
		p = filepath.Join(root, "games", p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if g := readGames(root); g.Found || !g.NotSetUp {
		t.Errorf("no games folder: %+v", g)
	}
	if g := readGames(filepath.Join(root, "away")); g.Found || g.NotSetUp {
		t.Errorf("drive away: %+v", g)
	}
	for _, p := range []string{
		"roms/snes/Super Metroid (USA).sfc", "roms/snes/Chrono Trigger (USA) [!].sfc", "roms/snes/.DS_Store",
		"roms/psx/Final Fantasy VII (USA) (Disc 1).cue", "roms/psx/Final Fantasy VII (USA) (Disc 1) (Track 1).bin", "roms/psx/Final Fantasy VII (USA) (Disc 1) (Track 2).bin",
		"roms/ps3/Demon's Souls (USA)/PS3_GAME/PARAM.SFO",
		"bios/psx/scph1001.bin",
	} {
		write(p)
	}
	g := readGames(root)
	got := map[string]int{}
	for _, p := range g.Platforms {
		got[p.Slug] = p.Games
	}
	bios := map[string]int{}
	for _, p := range g.Platforms {
		bios[p.Slug] = p.Bios
	}
	if bios["psx"] != 1 || bios["snes"] != 0 {
		t.Errorf("bios: %v", bios)
	}
	if !g.Found || g.NotSetUp || got["snes"] != 2 || got["psx"] != 1 || got["ps3"] != 1 || len(got) != 3 || g.Games != 4 || g.Platforms[0].Slug != "snes" {
		t.Errorf("%+v", g)
	}
}

// Hide keeps TIDY_HIDDEN, and never hides a library with work the owner must see.
func TestSetHiddenRefusesALibraryInUse(t *testing.T) {
	var saved map[string]string
	save := func(v map[string]string) error { saved = v; return nil }
	d := TidyUp{Settings: map[string]string{}, Libraries: []TidyLibrary{
		{Kind: "music", Stage: "verified"}, {Kind: "comics", Stage: "new"}, {Kind: "tv", Shrinking: &TidyShrinking{Left: 3}},
	}}
	for i := range d.Libraries {
		d.Libraries[i].InUse = inUse(d.Libraries[i], nil)
	}
	if err := SetHidden(d, []string{"comics", "games", "Games", "podcasts"}, save); err != nil || saved["TIDY_HIDDEN"] != "comics,games,podcasts" {
		t.Errorf("%v %v", err, saved)
	}
	for _, busy := range []string{"music", "tv"} {
		saved = nil
		if err := SetHidden(d, []string{busy}, save); err == nil || saved != nil {
			t.Errorf("%s was hidden mid-way: %v", busy, saved)
		}
	}
	// Already hidden before its work began: it stays as kept, and Show always works.
	d.Settings["TIDY_HIDDEN"] = "music"
	if err := SetHidden(d, []string{"music"}, save); err != nil {
		t.Error(err)
	}
	if err := SetHidden(d, nil, save); err != nil || saved["TIDY_HIDDEN"] != "" {
		t.Errorf("show: %v %v", err, saved)
	}
	if err := SetHidden(d, []string{"photos"}, save); err == nil || !strings.Contains(err.Error(), "photos") {
		t.Error(err)
	}
	if got := hiddenSections(" Music, nope,games,music "); strings.Join(got, ",") != "music,games" {
		t.Error(got)
	}
	if inUse(TidyLibrary{Kind: "books"}, &media.Lock{Kind: "books"}) == "" {
		t.Error("a library a job runs on can be hidden")
	}
}

// Podcasts' folder: how many, their episodes and size; Not set up only while its drive is there
// and Library has never had an answer from Audiobookshelf (then it's away, never Not set up).
func TestReadPodcasts(t *testing.T) {
	root := t.TempDir()
	collections.Lock()
	collections.by = map[string]collected{}
	collections.Unlock()
	if p := readPodcasts(root, false); p.Found || !p.NotSetUp {
		t.Errorf("no podcasts folder: %+v", p)
	}
	if p := readPodcasts(root, true); p.Found || p.NotSetUp {
		t.Errorf("no folder, but Audiobookshelf answered about its podcasts: %+v", p)
	}
	if p := readPodcasts(filepath.Join(root, "away"), false); p.Found || p.NotSetUp {
		t.Errorf("drive away: %+v", p)
	}
	for _, f := range []string{"The Daily/a.mp3", "The Daily/b.mp3", "Serial/s01e01.m4a", "Serial/cover.jpg"} {
		p := filepath.Join(root, "podcasts", f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("abc"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := readPodcasts(root, false)
	if !p.Found || p.NotSetUp || p.Podcasts != 2 || p.Episodes != 3 || p.Size != 9 || !strings.HasSuffix(p.Folder, "podcasts") {
		t.Errorf("%+v", p)
	}
}
