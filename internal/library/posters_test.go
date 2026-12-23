package library

import (
	"bytes"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Jellyfin keeps posters in its own data: a film or show with no poster file gets Jellyfin's, by its folder's name,
// the key only in the request's header; the table never waits for it.
func TestPostersFromJellyfin(t *testing.T) {
	root, media := collectionHome(t)
	covers, was := filepath.Join(t.TempDir(), "covers"), CoverDir
	CoverDir = func() string { return covers }
	t.Cleanup(func() { CoverDir = was })
	pic := tinyJPEG(t)
	var asked atomic.Int32 // posters asked for; the lists are read in the background, in their own time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "secret-key" || strings.Contains(r.URL.RawQuery, "secret-key") {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/Images/Primary") {
			asked.Add(1)
		}
		switch {
		case r.URL.Path == "/Items":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"m1","Type":"Movie","Path":"/media/movies/Heat (1995)/Heat (1995).mkv"},{"Id":"s1","Type":"Series","Path":"/media/tv/Severance"}]}`))
		case r.URL.Path == "/Items/m1/Images/Primary", r.URL.Path == "/Items/s1/Images/Primary":
			_, _ = w.Write(pic)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	wasAt := jellyfinAt
	jellyfinAt = func(string) (string, string) { return srv.URL, "secret-key" }
	t.Cleanup(func() { jellyfinAt = wasAt })
	posters.Lock()
	posters.by = map[string]posterList{}
	posters.Unlock()
	touch(t, filepath.Join(media, "movies", "Heat (1995)", "Heat (1995).mkv"), time.Hour)
	touch(t, filepath.Join(media, "movies", "Ronin (1998)", "Ronin (1998).mkv"), 2*time.Hour)
	touch(t, filepath.Join(media, "tv", "Severance", "Season 01", "Severance S01E01.mkv"), time.Hour)

	// The first page doesn't wait: the list comes in the background, for the next.
	first, _ := Items(root, "movies", "", "title", "", 0, 10)
	if first.Total != 2 {
		t.Fatalf("%+v", first)
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(knownPosters(root)) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	got, _ := Items(root, "movies", "", "title", "", 0, 10)
	if !got.Items[0].Cover || got.Items[1].Cover {
		t.Errorf("Heat has Jellyfin's poster, Ronin none: %+v", got.Items)
	}
	out := ItemCover(root, "movies", "Heat (1995)")
	if out == "" {
		t.Fatal("no small poster from Jellyfin")
	}
	f, _ := os.Open(out)
	_, err := jpeg.Decode(f)
	f.Close()
	if err != nil {
		t.Errorf("not a JPEG: %v", err)
	}
	if ItemCover(root, "movies", "Ronin (1998)") != "" {
		t.Error("a poster for a film Jellyfin doesn't have")
	}
	if ItemCover(root, "tv", "Severance") == "" {
		t.Error("no poster for a show")
	}
	// Made once: asked again, it comes from the cache.
	n := asked.Load()
	if n == 0 {
		t.Fatal("no poster was ever asked for")
	}
	ItemCover(root, "movies", "Heat (1995)")
	if asked.Load() != n {
		t.Error("Jellyfin asked again for a poster already made")
	}
}

func TestPostersWithNoKeyAskNothing(t *testing.T) {
	root, _ := collectionHome(t)
	wasAt := jellyfinAt
	jellyfinAt = func(string) (string, string) { return "", "" }
	t.Cleanup(func() { jellyfinAt = wasAt })
	if knownPosters(root) != nil || posterOf(root, "Heat (1995)") != nil {
		t.Error("asked Jellyfin with no key")
	}
}

// Episodes count Decypharr's links (they're in the library), as the engine does; the size is the real files' alone.
func TestShowEpisodesCountLinksButNotTheirSize(t *testing.T) {
	root, media := collectionHome(t)
	real := filepath.Join(media, "tv", "Fargo", "Season 01", "Fargo S01E01.mkv")
	touch(t, real, time.Hour)
	target := filepath.Join(t.TempDir(), "stream.mkv")
	_ = os.WriteFile(target, bytes.Repeat([]byte("x"), 50), 0o644)
	if err := os.Symlink(target, filepath.Join(media, "tv", "Fargo", "Season 01", "Fargo S01E02.mkv")); err != nil {
		t.Fatal(err)
	}
	got, _ := Items(root, "tv", "", "", "", 0, 10)
	if len(got.Items) != 1 || got.Items[0].Episodes != 2 || got.Items[0].Size != 1 {
		t.Errorf("Fargo: %+v", got.Items)
	}
}
