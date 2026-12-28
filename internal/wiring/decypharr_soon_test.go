package wiring

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A download whose links aren't written yet is looked at again each minute at first, and filed as soon as they are; one
// that stays empty is then left the usual ten minutes, and in the end alone.
func TestFilmLinksSoonAfter(t *testing.T) {
	w, asked := filmHomelab(t, 124, map[string][]byte{"Film": aVideo(124, 900)}, "Film")
	read, empty := w.Links, func(context.Context, string) (map[string]string, error) { return nil, nil }
	f, now := LoadFiled(FiledPath(t.TempDir())), time.Now()
	round := func(at time.Duration) FileReport {
		r, err := w.FileLinks(context.Background(), &f, now.Add(at))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	w.Links = empty
	round(0)
	w.Links = read
	if r := round(10 * time.Second); r.Asked != 0 {
		t.Fatalf("asked again at once: %+v", r)
	}
	if r := round(time.Minute); r.Asked != 1 || len(*asked) != 1 {
		t.Fatalf("a minute later: %+v", r)
	}
	if r := round(2 * time.Minute); r.Asked != 0 || len(*asked) != 1 {
		t.Fatalf("asked twice while Radarr files it: %+v", r)
	}

	w, asked = filmHomelab(t, 124, map[string][]byte{"Film": aVideo(124, 900)}, "Film")
	var looks int
	w.Links = func(context.Context, string) (map[string]string, error) { looks++; return nil, nil }
	f = LoadFiled(FiledPath(t.TempDir()))
	for m := 0; m < 120; m++ {
		round(time.Duration(m) * time.Minute)
	}
	if want := earlyLooks + FileTries - 1; looks != want || len(*asked) != 0 {
		t.Errorf("looked %d times in two hours, want %d", looks, want)
	}
}

// Links are opened a few at a time, never all at once, and one that doesn't play is left out.
func TestProbeAFewAtATime(t *testing.T) {
	var now, most atomic.Int32
	video := aVideo(20, 900)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		n := now.Add(1)
		defer now.Add(-1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		time.Sleep(20 * time.Millisecond)
		if strings.HasSuffix(r.URL.Path, "/broken") {
			http.Error(rw, "", http.StatusBadGateway)
			return
		}
		http.ServeContent(rw, r, "", time.Time{}, strings.NewReader(string(video)))
	}))
	defer srv.Close()
	w := &Wirer{Apps: map[string]App{"decypharr": {URL: srv.URL}}}
	var all []string
	for _, n := range strings.Split("a b c d e f g h i broken", " ") {
		all = append(all, srv.URL+"/stream/"+strings.Repeat("a", 40)+"/"+n)
	}
	if got := w.probe(context.Background(), all); len(got) != 9 || most.Load() > probesAtOnce || most.Load() < 2 {
		t.Errorf("%d play, %d at once", len(got), most.Load())
	}
}
