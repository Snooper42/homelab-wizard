package mediacmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

func TestScrubDue(t *testing.T) {
	loc := time.Local
	day := func(h, m int) time.Time { return time.Date(2026, 11, 3, h, m, 0, 0, loc) }
	for _, c := range []struct {
		now, last time.Time
		want      bool
	}{
		{day(2, 59), time.Time{}, false},
		{day(3, 0), time.Time{}, true},
		{day(9, 0), day(3, 1), false},
		{day(9, 0), day(3, 1).AddDate(0, 0, -1), true},
	} {
		if got := scrubDue(c.now, c.last); got != c.want {
			t.Errorf("scrubDue(%v, %v) = %v", c.now, c.last, got)
		}
	}
}

// Nov 8, the owner: Tidy Up runs "automatically once a day maybe, or
// maybe even manually". TIDY_INBOX_WHEN: arrive (or unset) sweeps when the
// watched folders change, as before; daily once after 03:00; manual only
// on Tidy up now.
func TestInboxDue(t *testing.T) {
	loc := time.Local
	day := func(h int) time.Time { return time.Date(2026, 11, 8, h, 0, 0, 0, loc) }
	for _, c := range []struct {
		when    string
		changed bool
		now     time.Time
		last    time.Time
		want    bool
	}{
		{"", true, day(9), day(8), true},
		{"arrive", false, day(9), time.Time{}, false},
		{"Arrive", true, day(9), day(8), true},
		{"daily", true, day(2), day(1).AddDate(0, 0, -1), false},
		{"daily", false, day(3), day(1).AddDate(0, 0, -1), true},
		{"daily", true, day(9), day(3), false},
		{"manual", true, day(9), time.Time{}, false},
		{"something else", true, day(9), day(8), true},
	} {
		if got := inboxDue(c.when, c.changed, c.now, c.last); got != c.want {
			t.Errorf("inboxDue(%q, changed %v, %v, last %v) = %v", c.when, c.changed, c.now, c.last, got)
		}
	}
}

// Podcasts are looked at every half hour, and only where Audiobookshelf has
// an API key (without one Library can't read them).
func TestPodcastsDue(t *testing.T) {
	now := time.Date(2026, 12, 3, 17, 0, 0, 0, time.Local)
	key := map[string]string{"AUDIOBOOKSHELF_API_KEY": "k"}
	for _, c := range []struct {
		env  map[string]string
		last time.Time
		want bool
	}{
		{key, time.Time{}, true},
		{key, now.Add(-29 * time.Minute), false},
		{key, now.Add(-30 * time.Minute), true},
		{map[string]string{}, time.Time{}, false},
		{map[string]string{"AUDIOBOOKSHELF_API_KEY": "  "}, time.Time{}, false},
	} {
		if got := podcastsDue(c.env, now, c.last); got != c.want {
			t.Errorf("podcastsDue(%v, last %v) = %v", c.env, c.last, got)
		}
	}
}

// Games are read once a day, a filing or its Undo counting as a read, and never while their drive is away.
func TestGamesDue(t *testing.T) {
	now, dir := time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local), t.TempDir()
	if gamesDue(dir, now, nil) {
		t.Error("due with no roms folder there")
	}
	if err := os.MkdirAll(filepath.Join(dir, "roms"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		last map[string]media.Run
		want bool
	}{
		{nil, true},
		{map[string]media.Run{"scan": {At: now.Add(-23 * time.Hour)}}, false},
		{map[string]media.Run{"scan": {At: now.Add(-24 * time.Hour)}}, true},
		{map[string]media.Run{"scan": {At: now.Add(-48 * time.Hour)}, "file": {At: now.Add(-time.Hour)}}, false},
		{map[string]media.Run{"bios": {At: now.Add(-time.Hour)}}, true}, // adding BIOS files doesn't look at what to file
	} {
		if got := gamesDue(dir, now, c.last); got != c.want {
			t.Errorf("gamesDue(%v) = %v", c.last, got)
		}
	}
}

// The lock keeps only the flags the screen may send a job again (--apply,
// --check, --tidy): never a path, a name, or an id that came with it.
func TestLockFlagsKeepOnlyTheScreens(t *testing.T) {
	got := lockFlags([]string{"--apply", "--skip", "12,14", "--tidy", "/Users/sam/Music", "--check", "--apply"})
	if strings.Join(got, " ") != "--apply --tidy --check" {
		t.Errorf("kept %q", got)
	}
	if got := lockFlags(nil); got == nil || len(got) != 0 {
		t.Errorf("none: %#v", got)
	}
}

// Library's engines get the watchdog's levels for the media drive: its
// getting-full percent, and whether the disk runway has it full within two
// weeks (then Library empties its own trash there, oldest day first).
func TestMediaRoom(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	env := map[string]string{"MEDIA_ROOT": filepath.Join(root, "media"), "DISK_WARN_PERCENT": "12"}
	_ = os.MkdirAll(env["MEDIA_ROOT"], 0o755)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.Local)
	if r := mediaRoom(root, home, env, now); r.Percent != 12 || r.Filling {
		t.Fatalf("no history: %+v", r)
	}
	vols := diskspace.Check(diskspace.Locations(root, home, env))
	var key string
	var total uint64
	for _, v := range vols {
		if slices.Contains(v.Names, "media") {
			key, total = v.Names[0], v.Total
		}
	}
	if key == "" {
		t.Fatalf("no volume holds the media drive: %+v", vols)
	}
	// 36 GB a day down from 100 GB free: full in under three days.
	var hist diskspace.History = map[string][]diskspace.Sample{}
	for d := 6; d >= 0; d-- {
		hist[key] = append(hist[key], diskspace.Sample{Day: now.AddDate(0, 0, -d).Format(time.DateOnly), Free: uint64(100+36*d) << 30, Total: total})
	}
	data, _ := json.Marshal(hist)
	_ = os.MkdirAll(filepath.Dir(diskspace.HistoryPath(root)), 0o755)
	if err := os.WriteFile(diskspace.HistoryPath(root), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if r := mediaRoom(root, home, env, now); !r.Filling {
		t.Errorf("filling 36 GB a day: %+v", r)
	}
	if r := mediaRoom(root, home, map[string]string{}, now); r.Percent != 15 || r.Filling {
		t.Errorf("no media drive set: %+v", r)
	}
}

// Genres are read once at first, then after 03:00 each night, and never where there is nothing to read.
func TestGenresDue(t *testing.T) {
	day := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.Local) }
	films, books, empty := t.TempDir(), t.TempDir(), t.TempDir()
	for _, p := range []string{filepath.Join(films, "Heat (1995)"), filepath.Join(books, "Some Author"), filepath.Join(empty, ".Trashes")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		what, kind, folder string
		now, last          time.Time
		want               bool
	}{
		{"never read, whatever the hour", "movies", films, day(22, 21), time.Time{}, true},
		{"read this night", "movies", films, day(22, 21), day(22, 3), false},
		{"read yesterday evening, before 03:00", "tv", films, day(22, 2), day(21, 20), false},
		{"read yesterday evening, after 03:00", "tv", films, day(22, 3), day(21, 20), true},
		{"the drive is away", "movies", filepath.Join(films, "gone"), day(22, 21), time.Time{}, false},
		{"nothing in it", "movies", empty, day(22, 21), time.Time{}, false},
		{"books Calibre doesn't keep", "books", books, day(22, 21), time.Time{}, false},
	} {
		if got := genresDue(c.kind, c.folder, c.now, c.last); got != c.want {
			t.Errorf("%s: %v", c.what, got)
		}
	}
	if err := os.WriteFile(filepath.Join(books, "metadata.db"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !genresDue("books", books, day(22, 21), time.Time{}) {
		t.Error("Calibre's books are never read")
	}
}
