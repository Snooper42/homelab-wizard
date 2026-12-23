package library

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Tonight offers only what nobody here watched, that fits the time and the mood, the best rated first when luck is
// even, and never one already shown.
func TestTonight(t *testing.T) {
	root, media := collectionHome(t)
	answers := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if !answers {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		out := `{"Items":[]}`
		switch {
		case r.URL.Path == "/Users":
			out = `[{"Id":"u1"}]`
		case q.Get("userId") == "u1" && q.Get("Filters") == "IsPlayed":
			out = `{"Items":[{"Id":"m1","Type":"Movie"}]}`
		case q.Get("userId") == "" && r.URL.Path == "/Items":
			out = `{"Items":[
				{"Id":"m1","Type":"Movie","Path":"/m/Airplane! (1980)/a.mkv","RunTimeTicks":52800000000,"Genres":["Comedy"],"CommunityRating":9},
				{"Id":"m2","Type":"Movie","Path":"/m/Paddington (2014)/p.mkv","RunTimeTicks":57000000000,"Genres":["Family","Comedy"],"CommunityRating":7},
				{"Id":"m3","Type":"Movie","Path":"/m/Heat (1995)/h.mkv","RunTimeTicks":102000000000,"Genres":["Crime","Action"],"CommunityRating":8},
				{"Id":"m4","Type":"Movie","Path":"/m/Clue (1985)/c.mkv","RunTimeTicks":56400000000,"Genres":["Comedy","Mystery"],"CommunityRating":8},
				{"Id":"m5","Type":"Movie","Path":"/m/Unknown (2020)/u.mkv"},
				{"Id":"s1","Type":"Series","Path":"/t/The Bear","RunTimeTicks":18000000000,"Genres":["Comedy","Drama"],"CommunityRating":6}]}`
		}
		_, _ = w.Write([]byte(out))
	}))
	defer srv.Close()
	wasAt, wasLuck := jellyfinAt, luck
	jellyfinAt = func(string) (string, string) { return srv.URL, "k" }
	luck = func(rating float64) float64 { return rating }
	t.Cleanup(func() { jellyfinAt, luck = wasAt, wasLuck })
	for _, f := range []string{"Airplane! (1980)", "Paddington (2014)", "Heat (1995)", "Clue (1985)", "Unknown (2020)", "Not in Jellyfin (2021)"} {
		touch(t, filepath.Join(media, "movies", f, f+".mkv"), time.Hour)
	}
	touch(t, filepath.Join(media, "tv", "The Bear", "Season 01", "The Bear S01E01.mkv"), time.Hour)

	wait := func(minutes int, mood string, shown ...string) TidyTonight {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if got := Tonight(root, minutes, mood, shown); !got.Reading {
				return got
			}
		}
		t.Fatal("Jellyfin was never read")
		return TidyTonight{}
	}
	ids := func(got TidyTonight) (out []string) {
		for _, p := range got.Picks {
			out = append(out, p.Item.ID)
		}
		return out
	}
	if first := Tonight(root, 0, "", nil); !first.Reading || len(first.Picks) != 0 {
		t.Fatalf("before Jellyfin was read: %+v", first)
	}
	got := wait(0, "")
	if want := []string{"Heat (1995)", "Clue (1985)", "Paddington (2014)"}; !sameSet(ids(got), want) || !got.More {
		t.Errorf("anything: %v, more %v", ids(got), got.More)
	}
	if want := []string{"Funny", "Tense", "Action", "Drama", "Family"}; !slices.Equal(got.Moods, want) {
		t.Errorf("moods %v, want %v", got.Moods, want)
	}
	// The next three: the unrated one and the show, and then nothing more.
	next := wait(0, "", "movies/Heat (1995)", "movies/Clue (1985)", "movies/Paddington (2014)")
	if !sameSet(ids(next), []string{"The Bear", "Unknown (2020)"}) || next.More {
		t.Errorf("the others: %v, more %v", ids(next), next.More)
	}
	// 95 minutes and funny: the watched one never, the long one not, the one of unknown length not.
	funny := wait(95, "Funny")
	if want := []string{"Clue (1985)", "Paddington (2014)", "The Bear"}; !slices.Equal(ids(funny), want) {
		t.Errorf("funny in 95 minutes: %v, want %v", ids(funny), want)
	}
	if p := funny.Picks[2]; p.Kind != "tv" || p.Minutes != 30 || p.Genre != "Comedy" {
		t.Errorf("the show: %+v", p)
	}
	if short := wait(45, ""); !slices.Equal(ids(short), []string{"The Bear"}) || !slices.Equal(short.Moods, []string{"Funny", "Drama"}) {
		t.Errorf("45 minutes: %v %v", ids(short), short.Moods)
	}
	if none := wait(45, "Scary"); len(none.Picks) != 0 {
		t.Errorf("nothing is scary here: %v", ids(none))
	}

	// Jellyfin down: still reading, never a guess.
	answers = false
	watches.Lock()
	watches.by = map[string]watchedList{}
	watches.Unlock()
	_ = Tonight(root, 0, "", nil)
	time.Sleep(100 * time.Millisecond)
	if down := Tonight(root, 0, "", nil); len(down.Picks) != 0 || !down.Reading {
		t.Errorf("with Jellyfin down: %+v", down)
	}
	// Not set up: nothing, and nothing to wait for.
	jellyfinAt = func(string) (string, string) { return "", "" }
	if off := Tonight(root, 0, "", nil); off.Reading || len(off.Picks) != 0 {
		t.Errorf("without Jellyfin: %+v", off)
	}
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}
