package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The front page's New row: the last month's, newest first, only with a cover, and no library filling it while others have some.
func TestNewest(t *testing.T) {
	root, media := collectionHome(t)
	cache := t.TempDir()
	old := CoverDir
	CoverDir = func() string { return cache }
	defer func() { CoverDir = old }()
	put := func(dir, file string, cover bool, age time.Duration) {
		t.Helper()
		if cover {
			writePNG(t, filepath.Join(media, dir, "poster.png"), 60, 90)
			at := time.Now().Add(-age)
			_ = os.Chtimes(filepath.Join(media, dir, "poster.png"), at, at)
		}
		touch(t, filepath.Join(media, dir, file), age)
	}
	kinds := func() (s []string) {
		for _, n := range Newest(root) {
			if !strings.HasPrefix(n.Art, "data:image/jpeg;base64,") || !n.Item.Cover {
				t.Errorf("%s with no cover", n.Item.Title)
			}
			s = append(s, n.Item.Title)
		}
		return s
	}
	if got := Newest(root); got == nil || len(got) != 0 {
		t.Errorf("nothing yet: %#v", got)
	}
	put("movies/Heat (1995)", "Heat.mkv", true, 3*time.Hour)
	put("movies/Plain (2000)", "Plain.mkv", false, time.Hour)  // no cover to show
	put("movies/Old (1980)", "Old.mkv", true, 40*24*time.Hour) // not new
	put("Books/Andy Weir/Project Hail Mary (12)", "a.epub", true, 2*time.Hour)
	put("podcasts/The Daily", "1.mp3", true, time.Minute)
	if got := strings.Join(kinds(), ","); got != "Project Hail Mary,Heat" {
		t.Errorf("new: %s", got)
	}
	// Twenty films today: four of them while the book is there too, then the rest of the row, all in order.
	for i := range 20 {
		put(fmt.Sprintf("movies/Film %02d (2020)", i), "f.mkv", true, time.Duration(i+1)*time.Minute)
	}
	got := kinds()
	if len(got) != newMost || got[0] != "Film 00" || got[newMost-1] != "Project Hail Mary" {
		t.Errorf("a day of films: %v", got)
	}
}
