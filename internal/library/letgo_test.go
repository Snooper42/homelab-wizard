package library

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Keep or let go offers only what nobody watched, has been here a month and is files of its own, the biggest first; an
// answer is kept, moves nothing, and only what was let go can be named to the job.
func TestKeepOrLetGo(t *testing.T) {
	root, media := collectionHome(t)
	played := `[{"Id":"m1"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		out := `{"Items":[]}`
		switch {
		case r.URL.Path == "/Users":
			out = `[{"Id":"u1"}]`
		case q.Get("Filters") == "IsPlayed":
			out = `{"Items":` + played + `}`
		case q.Get("userId") == "":
			out = `{"Items":[
				{"Id":"m1","Type":"Movie","Path":"/m/Seen (2001)/a.mkv"},
				{"Id":"m2","Type":"Movie","Path":"/m/Big (2002)/a.mkv","Genres":["Drama"]},
				{"Id":"m3","Type":"Movie","Path":"/m/Small (2003)/a.mkv"},
				{"Id":"m4","Type":"Movie","Path":"/m/Fresh (2004)/a.mkv"},
				{"Id":"m5","Type":"Movie","Path":"/m/Streamed (2005)/a.mkv"},
				{"Id":"s1","Type":"Series","Path":"/t/The Show"}]}`
		}
		_, _ = w.Write([]byte(out))
	}))
	defer srv.Close()
	was := jellyfinAt
	jellyfinAt = func(string) (string, string) { return srv.URL, "k" }
	t.Cleanup(func() { jellyfinAt = was })
	film := func(name string, size int, age time.Duration) string {
		p := filepath.Join(media, "movies", name, name+".mkv")
		touch(t, p, age)
		if err := os.WriteFile(p, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		for _, x := range []string{p, filepath.Dir(p)} {
			if err := os.Chtimes(x, at, at); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	const old = 90 * 24 * time.Hour
	film("Seen (2001)", 9000, old)
	big := film("Big (2002)", 5000, old)
	film("Small (2003)", 100, old)
	film("Fresh (2004)", 7000, time.Hour)
	film("Unknown to Jellyfin (2006)", 8000, old)
	streamed := film("Streamed (2005)", 6000, old)
	touch(t, filepath.Join(filepath.Dir(streamed), "Streamed (2005).strm"), old)
	at := time.Now().Add(-old)
	_ = os.Chtimes(filepath.Dir(streamed), at, at)

	var got TidyLetGo
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if got = LetGo(root); !got.Reading {
			break
		}
		if time.Now().After(end) {
			t.Fatal("Jellyfin was never read")
		}
	}
	names := func(l TidyLetGo) (out []string) {
		for _, c := range l.Cards {
			out = append(out, c.Item.ID)
		}
		return out
	}
	if want := []string{"Big (2002)", "Small (2003)"}; !slices.Equal(names(got), want) || got.Left != 2 || got.Size != 5100 || got.Cards[0].Genre != "Drama" {
		t.Fatalf("offered %v, %d left, %d bytes; want %v", names(got), got.Left, got.Size, want)
	}
	if err := Decide(root, "movies", "Big (2002)", "go"); err != nil {
		t.Fatal(err)
	}
	if err := Decide(root, "movies", "Small (2003)", "keep"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][3]string{{"movies", "Streamed (2005)", "go"}, {"movies", "../movies", "go"}, {"movies", "Gone (1999)", "go"}, {"music", "Big (2002)", "go"}, {"movies", "Big (2002)", "burn"}} {
		if Decide(root, bad[0], bad[1], bad[2]) == nil {
			t.Errorf("%v was taken", bad)
		}
	}
	got = LetGo(root)
	if len(got.Cards) != 0 || len(got.Going) != 1 || got.Going[0].ID != "Big (2002)" || got.Going[0].Size != 5000 {
		t.Fatalf("after both answers: %+v", got)
	}
	if _, err := os.Stat(big); err != nil {
		t.Fatal("a mark moved the film")
	}
	if cli, err := Prepare(root, "movies", "letgo", []string{"Big (2002)"}, true, nil); err != nil || !slices.Contains(cli, "Big (2002)") {
		t.Errorf("the job for what was let go: %v, %v", cli, err)
	}
	for _, bad := range [][]string{nil, {"Small (2003)"}, {"Big (2002)", "Seen (2001)"}, {"../movies"}, {"--config"}} {
		if _, err := Prepare(root, "movies", "letgo", bad, true, nil); err == nil {
			t.Errorf("a job for %v was made", bad)
		}
	}
	// Taken back: asked about again.
	if err := Decide(root, "movies", "Big (2002)", ""); err != nil {
		t.Fatal(err)
	}
	if got = LetGo(root); !slices.Equal(names(got), []string{"Big (2002)"}) || len(got.Going) != 0 {
		t.Errorf("taken back: %+v", got)
	}
}
