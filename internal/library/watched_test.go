package library

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Not watched is what nobody here has played or started, and only what Jellyfin knows. One person's history unread, or
// Jellyfin not answering, and it isn't offered.
func TestNotWatched(t *testing.T) {
	root, media := collectionHome(t)
	broken := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Header.Get("X-Emby-Token") != "secret-key" || q.Get("userId") != "" && q.Get("userId") == broken {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		out := `{"Items":[]}`
		switch {
		case r.URL.Path == "/Users":
			out = `[{"Id":"u1"},{"Id":"u2"}]`
		case q.Get("userId") == "u1" && q.Get("Filters") == "IsPlayed":
			out = `{"Items":[{"Id":"m1","Type":"Movie"}]}`
		case q.Get("userId") == "u2" && q.Get("Filters") == "IsPlayed":
			out = `{"Items":[{"Id":"e9","SeriesId":"s1","Type":"Episode"}]}`
		case q.Get("userId") == "u2" && q.Get("Filters") == "IsResumable":
			out = `{"Items":[{"Id":"m2","Type":"Movie"}]}`
		case q.Get("userId") == "":
			out = `{"Items":[{"Id":"m1","Type":"Movie","Path":"/m/Heat (1995)/Heat.mkv"},{"Id":"m2","Type":"Movie","Path":"/m/Ronin (1998)/Ronin.mkv"},
				{"Id":"m3","Type":"Movie","Path":"/m/Arrival (2016)/Arrival.mkv"},{"Id":"m4","Type":"Movie","Path":"/m/Dune (2021)/Dune.mkv"},
				{"Id":"s1","Type":"Series","Path":"/t/Severance"},{"Id":"s2","Type":"Series","Path":"/t/The Bear"}]}`
		}
		_, _ = w.Write([]byte(out))
	}))
	defer srv.Close()
	wasAt := jellyfinAt
	jellyfinAt = func(string) (string, string) { return srv.URL, "secret-key" }
	t.Cleanup(func() { jellyfinAt = wasAt })
	for _, f := range []string{"Heat (1995)", "Ronin (1998)", "Arrival (2016)", "Dune (2021)", "Home video (2020)"} {
		touch(t, filepath.Join(media, "movies", f, f+".mkv"), time.Hour)
	}
	for _, s := range []string{"Severance", "The Bear"} {
		touch(t, filepath.Join(media, "tv", s, "Season 01", s+" S01E01.mkv"), time.Hour)
	}
	// read asks once, waits for what comes in the background, and asks again.
	read := func() {
		t.Helper()
		watches.Lock()
		watches.by = map[string]watchedList{}
		watches.Unlock()
		if first, _ := Items(root, "movies", "", "title", "unwatched", 0, 10); first.Total != 0 {
			t.Fatalf("called unwatched before Jellyfin was read: %+v", first.Items)
		}
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			watches.Lock()
			_, done := watches.by[srv.URL]
			watches.Unlock()
			if done {
				return
			}
		}
		t.Fatal("Jellyfin was never read")
	}
	titles := func(kind string) (out []string) {
		got, err := Items(root, kind, "", "title", "unwatched", 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range got.Items {
			out = append(out, it.ID)
		}
		return out
	}
	offered := func() bool {
		got, _ := Items(root, "movies", "", "title", "", 0, 10)
		return slices.ContainsFunc(got.Filters, func(f TidyFilter) bool { return f.Only == "unwatched" && f.Count == 2 })
	}
	read()
	if got := titles("movies"); !slices.Equal(got, []string{"Arrival (2016)", "Dune (2021)"}) {
		t.Errorf("films nobody watched: %q (one started counts as watched, one Jellyfin lacks isn't said)", got)
	}
	if got := titles("tv"); !slices.Equal(got, []string{"The Bear"}) {
		t.Errorf("shows nobody watched: %q", got)
	}
	if !offered() {
		t.Error("the menu doesn't offer it")
	}
	broken = "u2"
	read()
	if got := titles("movies"); len(got) != 0 || offered() {
		t.Errorf("one person's history unread, and these were still called unwatched: %q", got)
	}
}
