package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// collectionHome is a homelab whose libraries live in a temporary media folder.
func collectionHome(t *testing.T) (root, media string) {
	t.Helper()
	root, media = t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("MEDIA_ROOT="+media+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	collections.Lock()
	collections.by = map[string]collected{}
	collections.Unlock()
	return root, media
}

func touch(t *testing.T, p string, age time.Duration) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-age)
	_ = os.Chtimes(p, at, at)
	_ = os.Chtimes(filepath.Dir(p), at, at)
}

// Each library's items by its own layout, newest first: albums under their artist, films and
// shows with their year, Calibre's books without their number, a .cue and its .bin tracks once.
func TestItemsReadEachLayout(t *testing.T) {
	root, media := collectionHome(t)
	touch(t, filepath.Join(media, "music", "Radiohead", "OK Computer (1997)", "01 Airbag.flac"), time.Hour)
	touch(t, filepath.Join(media, "music", "Radiohead", "OK Computer (1997)", "cover.jpg"), time.Hour)
	touch(t, filepath.Join(media, "music", "Nas", "Illmatic (1994)", "01 The Genesis.mp3"), 48*time.Hour)
	touch(t, filepath.Join(media, "music", "Nas", "notes.txt"), 48*time.Hour)
	touch(t, filepath.Join(media, "movies", "Heat (1995)", "Heat (1995).mkv"), time.Hour)
	touch(t, filepath.Join(media, "tv", "Severance", "Season 01", "S01E01.mkv"), time.Hour)
	touch(t, filepath.Join(media, "tv", "Severance", "Season 02", "S02E01.mkv"), time.Hour)
	touch(t, filepath.Join(media, "Books", "Andy Weir", "Project Hail Mary (40)", "book.epub"), time.Hour)
	touch(t, filepath.Join(media, "games", "roms", "psx", "Final Fantasy VII (USA) (Disc 1).cue"), time.Hour)
	touch(t, filepath.Join(media, "games", "roms", "psx", "Final Fantasy VII (USA) (Disc 1) (Track 1).bin"), time.Hour)
	touch(t, filepath.Join(media, "games", "roms", "snes", "Super Metroid (USA).sfc"), time.Hour)
	want := map[string][]string{
		"music":  {"OK Computer|Radiohead · 1997|cover", "Illmatic|Nas · 1994|"},
		"movies": {"Heat|1995|"},
		"tv":     {"Severance|2 seasons|"},
		"books":  {"Project Hail Mary|Andy Weir|"},
		"games":  {"Final Fantasy VII (USA) (Disc 1)|psx|", "Super Metroid (USA)|snes|"},
	}
	for kind, w := range want {
		got, err := Items(root, kind, "", "", 0, 50)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		var said []string
		for _, it := range got.Items {
			c := ""
			if it.Cover {
				c = "cover"
			}
			said = append(said, it.Title+"|"+it.Sub+"|"+c)
		}
		if kind == "games" {
			// Same age: by ID.
			if strings.Join(said, ";") != strings.Join(w, ";") {
				t.Errorf("%s: %v", kind, said)
			}
			continue
		}
		if strings.Join(said, ";") != strings.Join(w, ";") || got.Total != len(w) {
			t.Errorf("%s: %v (total %d)", kind, said, got.Total)
		}
	}
	if _, err := Items(root, "photos", "", "", 0, 10); err == nil {
		t.Error("a library that doesn't exist")
	}
}

// Find and pages: the query matches title or sub in any case; offset and limit page through.
func TestItemsFindAndPage(t *testing.T) {
	root, media := collectionHome(t)
	for i, a := range []string{"Alpha", "Bravo", "Charlie", "Delta"} {
		touch(t, filepath.Join(media, "movies", a+" (2001)", "f.mkv"), time.Duration(i+1)*time.Hour)
	}
	if got, _ := Items(root, "movies", "rav", "", 0, 10); got.Total != 1 || got.Items[0].Title != "Bravo" {
		t.Errorf("find: %+v", got)
	}
	if got, _ := Items(root, "movies", "2001", "", 1, 2); got.Total != 4 || len(got.Items) != 2 || got.Items[0].Title != "Bravo" {
		t.Errorf("page: %+v", got)
	}
	if got, _ := Items(root, "movies", "", "", 10, 2); len(got.Items) != 0 || got.Items == nil {
		t.Errorf("past the end: %+v", got)
	}
	// Something new in the folder is seen at once.
	touch(t, filepath.Join(media, "movies", "Echo (2002)", "f.mkv"), 0)
	_ = os.Chtimes(filepath.Join(media, "movies"), time.Now(), time.Now())
	if got, _ := Items(root, "movies", "", "", 0, 10); got.Total != 5 || got.Items[0].Title != "Echo" {
		t.Errorf("after a film came: %+v", got)
	}
}

// An item's page: its files, size, format and lyrics; an ID leading out of the library is refused.
func TestItemDetailStaysInside(t *testing.T) {
	root, media := collectionHome(t)
	album := filepath.Join(media, "music", "Radiohead", "OK Computer (1997)")
	touch(t, filepath.Join(album, "01 Airbag.flac"), 0)
	touch(t, filepath.Join(album, "01 Airbag.lrc"), 0)
	touch(t, filepath.Join(album, "02 Paranoid Android.flac"), 0)
	touch(t, filepath.Join(album, ".DS_Store"), 0)
	d, err := Item(root, "music", "Radiohead/OK Computer (1997)")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "OK Computer" || d.Sub != "1997" || len(d.Files) != 2 || d.Format != "FLAC" || d.Lyrics != 1 || d.Size != 2 {
		t.Errorf("%+v", d)
	}
	outside := filepath.Join(t.TempDir(), "secret")
	touch(t, filepath.Join(outside, "x.flac"), 0)
	_ = os.Symlink(outside, filepath.Join(media, "music", "link"))
	for _, bad := range []string{"", "..", "../../etc", "/etc", "Radiohead/../../x", "link", "nope"} {
		if _, err := Item(root, "music", bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

// Covers: a small copy made once in the cache folder, the original untouched; the cache is kept
// under its limit, least recently used first.
func TestItemCoverCachesASmallCopy(t *testing.T) {
	root, media := collectionHome(t)
	cache := t.TempDir()
	old := CoverDir
	CoverDir = func() string { return cache }
	defer func() { CoverDir = old }()
	film := filepath.Join(media, "movies", "Heat (1995)")
	orig := writePNG(t, filepath.Join(film, "poster.png"), 600, 900)
	touch(t, filepath.Join(film, "Heat.mkv"), 0)
	p := ItemCover(root, "movies", "Heat (1995)")
	if p == "" || filepath.Dir(p) != cache {
		t.Fatalf("cover: %q", p)
	}
	if again := ItemCover(root, "movies", "Heat (1995)"); again != p {
		t.Errorf("made twice: %q %q", p, again)
	}
	if b, _ := os.ReadFile(filepath.Join(film, "poster.png")); string(b) != string(orig) {
		t.Error("the poster changed")
	}
	if ItemCover(root, "movies", "../x") != "" || ItemCover(root, "movies", "Heat (1995)/Heat.mkv") != "" {
		t.Error("a cover for something outside, or a file")
	}
	for i, age := range []time.Duration{3 * time.Hour, 2 * time.Hour, time.Hour} {
		f := filepath.Join(cache, string(rune('a'+i))+".jpg")
		_ = os.WriteFile(f, make([]byte, 100), 0o644)
		_ = os.Chtimes(f, time.Now().Add(-age), time.Now().Add(-age))
	}
	_ = os.Remove(p)
	trimCovers(cache, 150)
	left, _ := os.ReadDir(cache)
	if len(left) != 1 || left[0].Name() != "c.jpg" {
		t.Errorf("left after trimming: %v", left)
	}
}

// Music's table: each album's artist, year, tracks, lyrics and size; and every column sorts, either way.
func TestItemsMusicFiguresAndSort(t *testing.T) {
	root, media := collectionHome(t)
	ok := filepath.Join(media, "music", "Radiohead", "OK Computer (1997)")
	touch(t, filepath.Join(ok, "01 Airbag.flac"), time.Hour)
	touch(t, filepath.Join(ok, "01 Airbag.lrc"), time.Hour)
	touch(t, filepath.Join(ok, "02 Paranoid Android.flac"), time.Hour)
	touch(t, filepath.Join(media, "music", "Abba", "Gold (1992)", "01 Dancing Queen.mp3"), 2*time.Hour)
	got, err := Items(root, "music", "", "", 0, 10)
	if err != nil || got.Total != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	a := got.Items[0]
	if a.Title != "OK Computer" || a.Artist != "Radiohead" || a.Year != "1997" || a.Tracks != 2 || a.Lyrics != 1 || a.Size != 3 {
		t.Errorf("%+v", a)
	}
	order := func(by string) string {
		g, _ := Items(root, "music", "", by, 0, 10)
		var s []string
		for _, it := range g.Items {
			s = append(s, it.Title)
		}
		return strings.Join(s, ",")
	}
	for by, want := range map[string]string{"": "OK Computer,Gold", "-added": "Gold,OK Computer", "title": "Gold,OK Computer", "-title": "OK Computer,Gold", "artist": "Gold,OK Computer", "year": "Gold,OK Computer", "-year": "OK Computer,Gold", "size": "Gold,OK Computer"} {
		if got := order(by); got != want {
			t.Errorf("sort %q: %s, want %s", by, got, want)
		}
	}
}
