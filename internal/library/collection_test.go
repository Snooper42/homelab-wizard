package library

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	// The two games are the same age to the second, however long the lines above took.
	same := time.Now().Add(-time.Hour)
	for _, f := range []string{"psx/Final Fantasy VII (USA) (Disc 1).cue", "psx/Final Fantasy VII (USA) (Disc 1) (Track 1).bin", "snes/Super Metroid (USA).sfc"} {
		if err := os.Chtimes(filepath.Join(media, "games", "roms", filepath.FromSlash(f)), same, same); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string][]string{
		// Every album is offered a cover: one with no cover file may keep it inside its first track (ItemCover).
		"music":  {"OK Computer|Radiohead · 1997|cover", "Illmatic|Nas · 1994|cover"},
		"movies": {"Heat|1995|"},
		"tv":     {"Severance|2 seasons|"},
		"books":  {"Project Hail Mary|Andy Weir|"},
		"games":  {"Final Fantasy VII (USA) (Disc 1)|psx|", "Super Metroid (USA)|snes|"},
	}
	for kind, w := range want {
		got, err := Items(root, kind, "", "", "", 0, 50)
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
	if _, err := Items(root, "photos", "", "", "", 0, 10); err == nil {
		t.Error("a library that doesn't exist")
	}
}

// Find and pages: the query matches title or sub in any case; offset and limit page through.
func TestItemsFindAndPage(t *testing.T) {
	root, media := collectionHome(t)
	for i, a := range []string{"Alpha", "Bravo", "Charlie", "Delta"} {
		touch(t, filepath.Join(media, "movies", a+" (2001)", "f.mkv"), time.Duration(i+1)*time.Hour)
	}
	if got, _ := Items(root, "movies", "rav", "", "", 0, 10); got.Total != 1 || got.Items[0].Title != "Bravo" {
		t.Errorf("find: %+v", got)
	}
	if got, _ := Items(root, "movies", "2001", "", "", 1, 2); got.Total != 4 || len(got.Items) != 2 || got.Items[0].Title != "Bravo" {
		t.Errorf("page: %+v", got)
	}
	if got, _ := Items(root, "movies", "", "", "", 10, 2); len(got.Items) != 0 || got.Items == nil {
		t.Errorf("past the end: %+v", got)
	}
	// Something new in the folder is seen at once.
	touch(t, filepath.Join(media, "movies", "Echo (2002)", "f.mkv"), 0)
	_ = os.Chtimes(filepath.Join(media, "movies"), time.Now(), time.Now())
	if got, _ := Items(root, "movies", "", "", "", 0, 10); got.Total != 5 || got.Items[0].Title != "Echo" {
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

// What an item's page says beyond its files: a film's picture, length and genre, a show's missing episodes, an
// album's lyrics as the table counts them.
func TestItemDetailSaysWhatItIsAndWhatIsMissing(t *testing.T) {
	root, media := collectionHome(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows' home
	heat, extra := filepath.Join(media, "movies", "Heat (1995)", "Heat (1995).mkv"), filepath.Join(media, "movies", "Heat (1995)", "extras", "Trailer.mkv")
	loose, episode := filepath.Join(media, "movies", "Ronin (1998).mkv"), filepath.Join(media, "tv", "Severance", "Season 01", "S01E01.mkv")
	airbag, word := filepath.Join(media, "music", "Radiohead", "OK Computer (1997)", "01 Airbag.flac"), filepath.Join(media, "music", "Radiohead", "OK Computer (1997)", "02 Lucky.flac")
	for _, p := range []string{heat, extra, loose, episode, airbag, word} {
		touch(t, p, time.Hour)
	}
	put := func(name string, v any) {
		t.Helper()
		_ = os.MkdirAll(filepath.Join(home, ".homelab-media"), 0o755)
		data, _ := json.Marshal(v)
		if err := os.WriteFile(filepath.Join(home, ".homelab-media", name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("movies.json", map[string]any{"files": map[string]any{heat: map[string]any{"height": 1600, "duration": 10212.4}, extra: map[string]any{"height": 480, "duration": 90}}, "unreadable": []string{loose}})
	put("genres-movies.json", map[string]string{"Heat (1995)": "Crime"})
	put("lyrics-songs.json", map[string]string{airbag: "synced", word: "none"})
	if d, err := Item(root, "movies", "Heat (1995)"); err != nil || d.Quality != "4K" || d.Minutes != 170 || d.Genre != "Crime" || d.Unreadable || d.Missing != nil {
		t.Errorf("Heat: %+v %v", d, err)
	}
	if d, err := Item(root, "movies", "Ronin (1998).mkv"); err != nil || !d.Unreadable || d.Quality != "" || d.Minutes != 0 || d.Genre != "" {
		t.Errorf("one that won't open: %+v %v", d, err)
	}
	if d, err := Item(root, "music", "Radiohead/OK Computer (1997)"); err != nil || d.Lyrics != 1 || !d.LyricsKnown {
		t.Errorf("lyrics kept in the song: %+v %v", d, err)
	}
	if d, err := Item(root, "tv", "Severance"); err != nil || d.Missing != nil || d.Minutes != 0 {
		t.Errorf("a show never scanned: %+v %v", d, err)
	}
}

func TestMissingFromOneShow(t *testing.T) {
	var result map[string]any
	if err := json.Unmarshal([]byte(`{"missing_list":[{"show":"Severance","season":2,"episodes":[3,4]},{"show":"Bluey","season":1,"episodes":[9]},{"show":"Severance","season":null,"episodes":[7]},{"show":"Severance","season":0,"episodes":[]},4]}`), &result); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(missingFrom(result, "Severance", "Severance")); got != "[{2 [3 4]} {-1 [7]}]" {
		t.Error(got)
	}
	if got := missingFrom(result, "Bluey (2018)", "Bluey"); len(got) != 1 || missingFrom(result, "", "") != nil || missingFrom(nil, "x", "x") != nil {
		t.Errorf("%v", got)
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
	// A phone's covers come as pictures, by ID; what leads out of the library, or has none, is left out.
	got := ItemCovers(root, "movies", []string{"Heat (1995)", "../x", "Nothing (2001)"})
	if len(got) != 1 || !strings.HasPrefix(got["Heat (1995)"], "data:image/jpeg;base64,") {
		t.Errorf("covers for a phone: %v", got)
	}
	many := make([]string, coversAtOnce+5)
	for i := range many {
		many[i] = "x"
	}
	many[coversAtOnce] = "Heat (1995)"
	if got := ItemCovers(root, "movies", many); len(got) != 0 {
		t.Errorf("more than %d at once: %d answered", coversAtOnce, len(got))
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
	// Its own page has a larger one.
	if d, err := Item(root, "movies", "Heat (1995)"); err != nil || !d.Cover || len(d.Art) <= len(got["Heat (1995)"]) {
		t.Errorf("the page's cover: %v, %d bytes", err, len(d.Art))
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
	got, err := Items(root, "music", "", "", "", 0, 10)
	if err != nil || got.Total != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	a := got.Items[0]
	if a.Title != "OK Computer" || a.Artist != "Radiohead" || a.Year != "1997" || a.Tracks != 2 || a.Lyrics != 1 || a.Size != 3 {
		t.Errorf("%+v", a)
	}
	order := func(by string) string {
		g, _ := Items(root, "music", "", by, "", 0, 10)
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

// Films and shows: each one's size, a show's seasons and episodes (a link and a .strm stream
// never counted), and its state from the engine's own record, read only; the filters narrow by it,
// and Missing by the last TV scan's list.
func TestItemsVideoFiguresStatesAndFilters(t *testing.T) {
	root, media := collectionHome(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows' home
	heat := filepath.Join(media, "movies", "Heat (1995)", "Heat (1995).mkv")
	dune := filepath.Join(media, "movies", "Dune (2021)", "Dune (2021).mkv")
	touch(t, heat, time.Hour)
	touch(t, dune, 2*time.Hour)
	touch(t, filepath.Join(media, "movies", "Dune (2021)", "Dune-sample.mkv"), 2*time.Hour)
	touch(t, filepath.Join(media, "movies", "Arrival (2016)", "Arrival (2016).strm"), 3*time.Hour)
	if err := os.Symlink(dune, filepath.Join(media, "movies", "Arrival (2016)", "Arrival (2016).mkv")); err != nil {
		t.Fatal(err)
	}
	ep := func(show, s, e string) string { return filepath.Join(media, "tv", show, s, show+" "+e+".mkv") }
	touch(t, ep("Severance", "Season 01", "S01E01"), time.Hour)
	touch(t, ep("Severance", "Season 01", "S01E02"), time.Hour)
	touch(t, ep("Severance", "Season 02", "S02E01"), time.Hour)
	touch(t, ep("Bluey", "Season 01", "S01E01"), 2*time.Hour)
	write := func(p, s string) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	record := func(files map[string]string) string {
		t.Helper()
		st := map[string]map[string]map[string]string{"files": {}}
		for p, status := range files {
			st["files"][p] = map[string]string{"status": status}
		}
		b, err := json.Marshal(st) // a Windows path's backslashes escaped
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write(filepath.Join(home, ".homelab-media", "movies.json"), record(map[string]string{heat: "queued", dune: "bloated"}))
	write(filepath.Join(home, ".homelab-media", "tv.json"), record(map[string]string{ep("Bluey", "Season 01", "S01E01"): "bloated"}))
	before, _ := os.ReadFile(filepath.Join(home, ".homelab-media", "movies.json"))

	// A streamed film: both ways it is kept, by name alone and with no size.
	if d, err := Item(root, "movies", "Arrival (2016)"); err != nil || len(d.Files) != 2 || !d.Files[0].Stream || !d.Files[1].Stream || d.Files[0].Size != 0 || d.Size != 0 {
		t.Fatalf("%+v %v", d, err)
	}

	got, err := Items(root, "movies", "", "", "", 0, 10)
	if err != nil || got.Total != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	by := map[string]TidyItem{}
	for _, it := range got.Items {
		by[it.Title] = it
	}
	if by["Heat"].Shrink != "shrinking" || by["Heat"].Year != "1995" || by["Heat"].Size != 1 {
		t.Errorf("Heat: %+v", by["Heat"])
	}
	if by["Dune"].Shrink != "could" || by["Dune"].Size != 1 {
		t.Errorf("Dune (its sample left out): %+v", by["Dune"])
	}
	if a := by["Arrival"]; a.Size != 0 || a.Shrink != "" {
		t.Errorf("Arrival, a stream and a link: %+v", a)
	}
	titles := func(kind, only string) string {
		g, _ := Items(root, kind, "", "title", only, 0, 10)
		var s []string
		for _, it := range g.Items {
			s = append(s, it.Title)
		}
		return strings.Join(s, ",")
	}
	if g := titles("movies", "could"); g != "Dune" {
		t.Errorf("could: %s", g)
	}
	if g := titles("movies", "shrinking"); g != "Heat" {
		t.Errorf("shrinking: %s", g)
	}
	tv, _ := Items(root, "tv", "", "title", "", 0, 10)
	if len(tv.Items) != 2 || tv.Items[1].Title != "Severance" || tv.Items[1].Seasons != 2 || tv.Items[1].Episodes != 3 || tv.Items[1].Size != 3 {
		t.Errorf("Severance: %+v", tv.Items)
	}
	if g := titles("tv", "could"); g != "Bluey" {
		t.Errorf("tv could: %s", g)
	}
	if g := titles("tv", "missing"); g != "" {
		t.Errorf("missing with no scan: %s", g)
	}
	// By genre, once the count has kept each one's: what it read, none for one added since or with none; a count kept
	// before that offers no genres.
	if got.Genres != nil || titles("movies", "genre:Crime") != "" {
		t.Errorf("genres before any were kept: %+v", got.Genres)
	}
	write(filepath.Join(home, ".homelab-media", "genres-movies.json"), `{"Heat (1995)":"Crime","Dune (2021)":"Science Fiction","Gone (1999)":"Drama"}`)
	if g, _ := Items(root, "movies", "", "", "", 0, 10); len(g.Genres) != 3 || g.Genres[0] != (TidyGenre{"Crime", 1}) || g.Genres[2] != (TidyGenre{"", 1}) {
		t.Errorf("genres: %+v", g.Genres)
	}
	if a, b := titles("movies", "genre:Crime"), titles("movies", "genre:"); a != "Heat" || b != "Arrival" {
		t.Errorf("Crime: %s; none: %s", a, b)
	}
	write(filepath.Join(home, ".homelab-media", "genres-movies.json"), `{"Heat`)
	if g, err := Items(root, "movies", "", "", "", 0, 10); err != nil || g.Genres != nil || g.Total != 3 {
		t.Errorf("a record cut short: %+v %v", g, err)
	}
	if after, _ := os.ReadFile(filepath.Join(home, ".homelab-media", "movies.json")); string(after) != string(before) {
		t.Error("the engine's record was written")
	}
}

func TestMissingShows(t *testing.T) {
	got := missingShows(map[string]any{"missing_list": []any{map[string]any{"show": "Slow Horses"}, map[string]any{"show": 3}, "x"}})
	if len(got) != 1 || !got["Slow Horses"] {
		t.Errorf("%v", got)
	}
	if len(missingShows(nil)) != 0 {
		t.Error("nil result")
	}
}

// Lyrics written into the songs (the usual way) are counted from the lyrics check's own record, not .lrc files
// alone; before a check has read an album, its count is unknown rather than 0.
// Films and shows by their picture and by what won't open, two narrowings at once, and only what leaves some and not all offered.
func TestItemsByPictureCoverAndUnreadable(t *testing.T) {
	root, media := collectionHome(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows' home
	film := func(name string) string {
		p := filepath.Join(media, "movies", name, name+".mkv")
		touch(t, p, time.Hour)
		return p
	}
	heat, dune, alien := film("Heat (1995)"), film("Dune (2021)"), film("Alien (1979)")
	touch(t, filepath.Join(media, "movies", "Heat (1995)", "poster.jpg"), time.Hour)
	put := func(name string, v any) {
		t.Helper()
		_ = os.MkdirAll(filepath.Join(home, ".homelab-media"), 0o755)
		data, _ := json.Marshal(v)
		if err := os.WriteFile(filepath.Join(home, ".homelab-media", name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("movies.json", map[string]any{"files": map[string]any{heat: map[string]any{"status": "bloated", "height": 1600}, dune: map[string]any{"status": "lean", "height": 800}}, "unreadable": []string{alien}})
	put("genres-movies.json", map[string]string{"Heat (1995)": "Crime", "Dune (2021)": "Crime"})
	titles := func(only string) string {
		got, err := Items(root, "movies", "", "title", only, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, it := range got.Items {
			s = append(s, it.Title)
		}
		return strings.Join(s, ",")
	}
	for only, want := range map[string]string{"": "Alien,Dune,Heat", "quality:4K": "Heat", "quality:1080p": "Dune", "quality:": "", "unreadable": "Alien", "nocover": "Alien,Dune",
		"genre:Crime|quality:1080p": "Dune", "genre:Crime|unreadable": "", "genre:Crime|": "Dune,Heat", "nonsense": ""} {
		if got := titles(only); got != want {
			t.Errorf("%q: %q, not %q", only, got, want)
		}
	}
	got, _ := Items(root, "movies", "dune", "", "", 0, 10)
	want := []TidyFilter{{"quality:4K", 1}, {"quality:1080p", 1}, {"nocover", 2}, {"unreadable", 1}}
	if !slices.Equal(got.Filters, want) || got.Total != 1 {
		t.Errorf("offered %+v", got.Filters)
	}
	_ = os.Remove(filepath.Join(media, "movies", "Heat (1995)", "poster.jpg"))
	collections.Lock()
	collections.by = map[string]collected{}
	collections.Unlock()
	if got, _ := Items(root, "movies", "", "", "", 0, 10); slices.ContainsFunc(got.Filters, func(f TidyFilter) bool { return f.Only == "nocover" }) {
		t.Errorf("every film without a cover narrows nothing: %+v", got.Filters)
	}
}

func TestItemsGamesByPlatform(t *testing.T) {
	root, media := collectionHome(t)
	for _, g := range []string{"snes/Zelda.sfc", "snes/Mario.sfc", "gba/Emerald.gba"} {
		touch(t, filepath.Join(media, "games", "roms", filepath.FromSlash(g)), time.Hour)
	}
	got, err := Items(root, Games, "", "title", "platform:snes", 0, 10)
	if err != nil || got.Total != 2 || got.Items[0].Title != "Mario" || !slices.Equal(got.Filters, []TidyFilter{{"platform:gba", 1}, {"platform:snes", 2}}) {
		t.Errorf("%+v %v", got, err)
	}
	for _, none := range []string{"platform:", "platform:sne", "platform:.."} {
		if got, _ := Items(root, Games, "", "", none, 0, 10); got.Total != 0 {
			t.Errorf("%q: %+v", none, got.Items)
		}
	}
}

func TestPictureOf(t *testing.T) {
	for h, want := range map[int]string{0: "", 2160: "4K", 1600: "4K", 1080: "1080p", 800: "1080p", 720: "720p", 534: "720p", 576: "SD", 480: "SD"} {
		if got := pictureName(h); got != want {
			t.Errorf("%d lines: %q, not %q", h, got, want)
		}
	}
	type file = videoFacts
	rec := videoRecord{Files: map[string]file{"a": {Height: 720}, "b": {Height: 720}, "c": {Height: 2160}, "e": {Height: 480}}, shut: map[string]bool{"d": true}}
	for _, c := range []struct {
		videos string
		want   string
		shut   bool
	}{{"abc", "720p", false}, {"ac", "4K", false}, {"d", "", true}, {"de", "SD", true}, {"", "", false}} {
		if q, shut := pictureOf(strings.Split(c.videos, ""), rec); q != c.want || shut != c.shut {
			t.Errorf("%s: %q %v", c.videos, q, shut)
		}
	}
}

func TestItemsLyricsFromTheChecksRecord(t *testing.T) {
	root, media := collectionHome(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows' home
	ok := filepath.Join(media, "music", "Radiohead", "OK Computer (1997)")
	a, b, c := filepath.Join(ok, "01 Airbag.flac"), filepath.Join(ok, "02 Paranoid Android.flac"), filepath.Join(ok, "03 Fitter Happier.flac")
	for _, p := range []string{a, b, c} {
		touch(t, p, time.Hour)
	}
	touch(t, filepath.Join(media, "music", "Abba", "Gold (1992)", "01 Dancing Queen.mp3"), 2*time.Hour)
	_ = os.MkdirAll(filepath.Join(home, ".homelab-media"), 0o755)
	rec := map[string]string{a: "synced", b: "plain", c: "instrumental"}
	data, _ := json.Marshal(rec)
	if err := os.WriteFile(filepath.Join(home, ".homelab-media", "lyrics-songs.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Items(root, "music", "", "title", "", 0, 10)
	if err != nil || got.Total != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	gold, okc := got.Items[0], got.Items[1]
	if okc.Lyrics != 3 || !okc.LyricsKnown || okc.Tracks != 3 {
		t.Errorf("OK Computer: %+v", okc)
	}
	if gold.LyricsKnown || gold.Lyrics != 0 {
		t.Errorf("Gold, never checked, has a count: %+v", gold)
	}
	if len(got.Filters) != 0 {
		t.Errorf("every checked song has its words: %+v", got.Filters)
	}
	rec[b] = "none"
	data, _ = json.Marshal(rec)
	if err := os.WriteFile(filepath.Join(home, ".homelab-media", "lyrics-songs.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := Items(root, "music", "", "", "nolyrics", 0, 10); got.Total != 1 || got.Items[0].Title != "OK Computer" || !slices.Contains(got.Filters, TidyFilter{"nolyrics", 1}) {
		t.Errorf("songs without lyrics: %+v", got)
	}
}

func TestLyricsOf(t *testing.T) {
	if n, known := lyricsOf(map[string]bool{"a": true, "b": true}, nil); n != 2 || !known {
		t.Errorf("every song with a .lrc: %d %v", n, known)
	}
	if n, known := lyricsOf(map[string]bool{"a": false, "b": true}, nil); n != 1 || known {
		t.Errorf("one .lrc, never checked: %d %v", n, known)
	}
	if n, known := lyricsOf(map[string]bool{"a": false, "b": false}, map[string]string{"a": "none", "b": "plain"}); n != 1 || !known {
		t.Errorf("checked: %d %v", n, known)
	}
}

// A book's formats (in a set order) and the size of its books, from its Calibre folder; its cover and metadata aren't books.
func TestItemsBookFormatsAndSize(t *testing.T) {
	root, media := collectionHome(t)
	dir := filepath.Join(media, "Books", "Andy Weir", "Project Hail Mary (12)")
	touch(t, filepath.Join(dir, "Project Hail Mary - Andy Weir.pdf"), time.Hour)
	touch(t, filepath.Join(dir, "Project Hail Mary - Andy Weir.epub"), time.Hour)
	touch(t, filepath.Join(dir, "cover.jpg"), time.Hour)
	touch(t, filepath.Join(dir, "metadata.opf"), time.Hour)
	got, err := Items(root, "books", "", "", "", 0, 10)
	if err != nil || len(got.Items) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	b := got.Items[0]
	if b.Title != "Project Hail Mary" || b.Artist != "Andy Weir" || b.Formats != "EPUB, PDF" || b.Size != 2 || !b.Cover {
		t.Errorf("%+v", b)
	}
}

// A comics series: its issues are its comic files alone (its cover and ComicInfo.xml aren't), and their size.
func TestItemsComicIssuesAndSize(t *testing.T) {
	root, media := collectionHome(t)
	dir := filepath.Join(media, "comics", "Saga")
	touch(t, filepath.Join(dir, "Saga 001.cbz"), time.Hour)
	touch(t, filepath.Join(dir, "Saga 002.CBR"), time.Hour)
	touch(t, filepath.Join(dir, "cover.jpg"), time.Hour)
	touch(t, filepath.Join(dir, "ComicInfo.xml"), time.Hour)
	touch(t, filepath.Join(media, "comics", "Empty", "notes.txt"), time.Hour)
	got, err := Items(root, "comics", "", "title", "", 0, 10)
	if err != nil || len(got.Items) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	e, s := got.Items[0], got.Items[1]
	if s.Title != "Saga" || s.Issues != 2 || s.Size != 2 || s.Sub != "2 issues" || !s.Cover {
		t.Errorf("Saga: %+v", s)
	}
	if e.Title != "Empty" || e.Issues != 0 || e.Size != 0 || e.Sub != "0 issues" {
		t.Errorf("Empty: %+v", e)
	}
}

// Comics sorted by publisher list their series, not the publishers; a series' volumes and annuals are part of it, and
// its page opens by where it is.
func TestItemsComicsUnderTheirPublishers(t *testing.T) {
	root, media := collectionHome(t)
	comics := filepath.Join(media, "comics")
	for _, f := range []string{"DC/Batman (2016)/Batman 001.cbz", "DC/Batman (2016)/Batman 002.cbz", "DC/Superman/Volume 1/Superman 001.cbz",
		"DC/Superman/Annuals/Superman Annual 001.cbz", "Marvel/Modern/Daredevil/Daredevil 001.cbr", "Saga/Saga 001.cbz", "Saga/Lost Issues/Lost 001.cbz"} {
		touch(t, filepath.Join(comics, filepath.FromSlash(f)), time.Hour)
	}
	got, err := Items(root, "comics", "", "title", "", 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, it := range got.Items {
		rows = append(rows, fmt.Sprintf("%s | %s | %d | %d", it.ID, it.Sub, it.Issues, it.Size))
	}
	want := []string{"DC/Batman (2016) | DC · 2 issues | 2 | 2", "Marvel/Modern/Daredevil | Marvel · 1 issue | 1 | 1", "Saga/Lost Issues | Saga · 1 issue | 1 | 1",
		"Saga | 1 issue | 1 | 1", "DC/Superman | DC · 2 issues | 2 | 2"}
	if !slices.Equal(rows, want) {
		t.Errorf("got  %q\nwant %q", rows, want)
	}
	if d, err := Item(root, "comics", "DC/Superman"); err != nil || len(d.Files) != 2 {
		t.Errorf("a series' own page: %+v %v", d, err)
	}
}

// Podcasts: a row each podcast, its episodes (audio files, a level down too; a link, its cover and
// notes aren't episodes), their size, and when the newest came; never anything outside the folder.
func TestItemsPodcastEpisodesSizeAndNewest(t *testing.T) {
	root, media := collectionHome(t)
	daily := filepath.Join(media, "podcasts", "The Daily")
	touch(t, filepath.Join(daily, "Ep 1.mp3"), 72*time.Hour)
	touch(t, filepath.Join(daily, "Ep 2.M4A"), 2*time.Hour)
	touch(t, filepath.Join(daily, "cover.jpg"), 72*time.Hour)
	touch(t, filepath.Join(daily, "notes.txt"), time.Minute)
	touch(t, filepath.Join(media, "podcasts", "Hardcore History", "2024", "Show 70.mp3"), 30*24*time.Hour)
	touch(t, filepath.Join(media, "podcasts", "Empty", "feed.xml"), 10*24*time.Hour)
	if err := os.Symlink(filepath.Join(daily, "Ep 1.mp3"), filepath.Join(daily, "Ep 1 link.mp3")); err != nil {
		t.Fatal(err)
	}
	got, err := Items(root, Podcasts, "", "", "", 0, 10)
	if err != nil || got.Total != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	d, e, h := got.Items[0], got.Items[1], got.Items[2]
	if d.Title != "The Daily" || d.Episodes != 2 || d.Size != 2 || d.Sub != "2 episodes" || !d.Cover {
		t.Errorf("The Daily: %+v", d)
	}
	// Newest first, by its newest episode: not by the notes written a minute ago.
	if age := time.Since(time.Unix(d.Added, 0)); age < 110*time.Minute || age > 130*time.Minute {
		t.Errorf("The Daily's newest episode came %v ago", age)
	}
	if e.Title != "Empty" || e.Episodes != 0 || e.Size != 0 {
		t.Errorf("Empty: %+v", e)
	}
	if h.Title != "Hardcore History" || h.Episodes != 1 || h.Cover {
		t.Errorf("Hardcore History: %+v", h)
	}
	if _, err := itemPath(root, Podcasts, "../music"); err == nil {
		t.Error("a podcast's ID led out of the podcasts folder")
	}
}

// The words typed find a title whatever their order, accents, or apostrophes, and never half of what was asked.
func TestItemsFindWordsInAnyOrder(t *testing.T) {
	for _, c := range []struct {
		text, query string
		want        bool
	}{
		{"OK Computer Radiohead · 1997", "radiohead ok", true},
		{"OK Computer Radiohead · 1997", "radiohead kid", false},
		{"Lemonade Beyoncé · 2016", "beyonce", true},
		{"Lemonade Beyonce\u0301 · 2016", "beyoncé lemon", true},
		{"Don’t Look Up 2021", "don't look", true},
		{"Don't Look Up 2021", "dont", true},
		{"Amélie 2001", "AMELIE", true},
		{"Heat 1995", "  ", true},
	} {
		if got := holdsWords(foldWords(c.text), strings.Fields(foldWords(c.query))); got != c.want {
			t.Errorf("%q in %q: %v", c.query, c.text, got)
		}
	}
}
