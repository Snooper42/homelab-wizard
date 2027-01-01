package requests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// many is a household's 600 requests, which Seerr, Radarr and Sonarr each take a while to answer of: 400 arrived, most
// of them long ago, and 200 waited for. Every tenth isn't at Radarr or Sonarr.
type many struct {
	*home
	slow               time.Duration
	films, shows, ones atomic.Int32 // Radarr's list, Sonarr's list, and Seerr asked for one
	atOnce, most       atomic.Int32
	order              chan string
	none               func(id int) int // Seerr's answer for one it has no name for
}

func newMany(t *testing.T, n int) *many {
	h := &many{home: newHome(t), order: make(chan string, 10000)}
	now := time.Now().UTC()
	list := func(kind string) string {
		var b strings.Builder
		for i := range n {
			if k, _ := h.what(i); k != kind || i%10 == 9 {
				continue
			}
			from := "https://image.tmdb.org/t/p/original/p" + strconv.Itoa(i) + ".jpg"
			if kind == "tv" {
				from = "https://artworks.thetvdb.com/banners/posters/" + strconv.Itoa(i) + ".jpg"
			}
			if b.Len() > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `{"id":%d,"tmdbId":%d,"title":"Title %d","year":1996,"overview":%q,"images":[{"coverType":"fanart","remoteUrl":"https://image.tmdb.org/t/p/original/no.jpg"},{"coverType":"poster","remoteUrl":%q}]}`,
				i+10000, i+1, i, strings.Repeat("words ", 300), from)
		}
		return "[" + b.String() + "]"
	}
	films, shows := list("movie"), list("tv")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, p, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		one := strings.HasPrefix(p, "api/v1/movie/") || strings.HasPrefix(p, "api/v1/tv/")
		if one {
			h.ones.Add(1)
			now := h.atOnce.Add(1)
			for m := h.most.Load(); now > m && !h.most.CompareAndSwap(m, now); m = h.most.Load() {
			}
			defer h.atOnce.Add(-1)
			h.order <- p[strings.LastIndex(p, "/")+1:]
		}
		time.Sleep(h.slow)
		switch {
		case p == "api/v3/movie":
			h.films.Add(1)
			fmt.Fprint(w, films)
		case p == "api/v3/series":
			h.shows.Add(1)
			fmt.Fprint(w, shows)
		case one:
			id, _ := strconv.Atoi(p[strings.LastIndex(p, "/")+1:])
			if h.none != nil {
				if code := h.none(id); code != 0 {
					w.WriteHeader(code)
					return
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"title": "Seerr " + strconv.Itoa(id), "releaseDate": "2001-01-01", "posterPath": "/s" + strconv.Itoa(id) + ".jpg"})
		default:
			h.home.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	findApps = at(srv.URL, h.home)
	for i := range n { // the newest first
		kind, arrived := h.what(i)
		asked := now.Add(-time.Duration(i) * time.Hour)
		m := map[string]any{"tmdbId": i + 1, "status": 3, "externalServiceId": i + 10000}
		if i%10 == 9 {
			m["externalServiceId"] = 0
		}
		q := map[string]any{"id": i + 1, "type": kind, "status": 2, "createdAt": asked, "updatedAt": asked, "media": m}
		if arrived {
			m["status"], m["mediaAddedAt"] = 5, asked.Add(time.Minute)
		}
		h.reqs = append(h.reqs, q)
	}
	return h
}

// what is the i-th: two of three arrived, every other one a show.
func (h *many) what(i int) (kind string, arrived bool) {
	kind = "movie"
	if i%2 == 1 {
		kind = "tv"
	}
	return kind, i%3 != 0
}

func lacking(l List) (n int) {
	for _, r := range l.Rows {
		if r.Title.Title == "" {
			n++
		}
	}
	return n
}

// The page's first answer ever has the names of what it opens with, though each app takes its time. Radarr and Sonarr
// give their whole list once and never again, and what isn't shown any more is never asked for.
func TestNamesAreThereInTheFirstAnswer(t *testing.T) {
	h := newMany(t, 600)
	h.slow = 50 * time.Millisecond
	began := time.Now()
	l := h.open()
	took := time.Since(began)
	if len(l.Rows) < 300 || took > 5*time.Second {
		t.Fatalf("%d rows in %s", len(l.Rows), took)
	}
	t.Logf("%d rows, %d without a name, in %s", len(l.Rows), lacking(l), took)
	states := map[string]int{}
	for i, r := range l.Rows {
		states[r.State]++
		if r.Title.Title == "" && ((r.ID-1)%10 != 9 || states[r.State] <= 6) {
			t.Fatalf("row %d (%s) has no name in the first answer", i, r.key())
		}
	}
	Wait()
	t.Logf("all in %s, Seerr asked for %d, %d at once", time.Since(began), h.ones.Load(), h.most.Load())
	if n := lacking(Kept(h.root)); n != 0 {
		t.Errorf("%d still have none", n)
	}
	if h.most.Load() > askAtOnce {
		t.Errorf("Seerr was asked %d at once", h.most.Load())
	}
	for _, r := range Kept(h.root).Rows {
		if r.Poster == "" {
			t.Fatalf("%s has no picture", r.key())
		}
	}
	shown := len(l.Rows)
	if n := int(h.ones.Load()); n > shown {
		t.Errorf("Seerr was asked %d times for %d on the page", n, shown)
	}
	ones := h.ones.Load()
	for range 3 {
		h.open()
		Wait()
	}
	if h.films.Load() != 1 || h.shows.Load() != 1 || h.ones.Load() != ones {
		t.Errorf("Radarr's list %d times, Sonarr's %d, and Seerr %d more", h.films.Load(), h.shows.Load(), h.ones.Load()-ones)
	}
}

// With Radarr and Sonarr at rest Seerr is asked, the rows on the screen as the page opens before any other.
func TestWhatIsOnTheScreenIsNamedFirst(t *testing.T) {
	h := newMany(t, 600)
	h.down["radarr"], h.down["sonarr"] = true, true
	h.slow = 50 * time.Millisecond
	began := time.Now()
	l := h.open()
	t.Logf("%d rows, %d without a name, in %s", len(l.Rows), lacking(l), time.Since(began))
	states := map[string]int{}
	for _, r := range l.Rows {
		if states[r.State]++; states[r.State] <= 3 && r.Title.Title == "" {
			t.Errorf("%s, %s, has no name in the first answer", r.key(), r.State)
		}
	}
	Wait()
	first := map[string]bool{}
	arrived, waiting := 0, 0
	for _, r := range Kept(h.root).Rows {
		if r.State == Arrived && arrived < 3 {
			first[strconv.Itoa(r.ID)], arrived = true, arrived+1
		}
		if r.State != Arrived && waiting < 6 {
			first[strconv.Itoa(r.ID)], waiting = true, waiting+1
		}
	}
	for range len(first) + askInOne - 1 { // several at once: near enough in turn
		delete(first, <-h.order)
	}
	if len(first) != 0 {
		t.Errorf("later than the rest: %v", first)
	}
}

// A few new ones are asked of Seerr alone: not the whole of Radarr for a name.
func TestAFewNamesNeedNoList(t *testing.T) {
	h := newMany(t, 5)
	if l := h.open(); lacking(l) != 0 || h.films.Load()+h.shows.Load() != 0 {
		t.Errorf("%d without a name, %d whole lists", lacking(l), h.films.Load()+h.shows.Load())
	}
}

// One Seerr has no name for is asked again, later each time, and only then called unknown; an app that is away says
// nothing of it.
func TestAnUnknownTitle(t *testing.T) {
	h := newMany(t, 1)
	h.none = func(int) int { return http.StatusInternalServerError }
	past := func() {
		Wait() // what goes on by itself is done with the stand-in
		if err := update(h.root, func(k *kept) {
			for key, n := range k.Nameless {
				n.Next = time.Now().Add(-time.Second)
				k.Nameless[key] = n
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range len(namesAgain) {
		r := h.open().Rows[0]
		if r.Unknown != (i == len(namesAgain)-1) || r.Title.Title != "" {
			t.Fatalf("after %d: %+v", i+1, r)
		}
		asked := h.ones.Load()
		if h.open(); h.ones.Load() != asked {
			t.Fatal("asked again at once")
		}
		past()
	}
	h.none = nil
	if r := h.open().Rows[0]; r.Unknown || r.Title.Title != "Seerr 1" {
		t.Errorf("known by now: %+v", r)
	}
}

// Radarr's number for it is another film's by now: it isn't called that.
func TestAnothersNumberIsNotItsName(t *testing.T) {
	h := newHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/api/v3/movie") {
			fmt.Fprint(w, `[{"id":50,"tmdbId":999,"title":"Another"},{"id":51,"title":""},{"id":52,"tmdbId":7,"title":"Right","images":[{"coverType":"poster","remoteUrl":"https://evil.example/t/p/original/x.jpg"}]},"cut`)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	findApps = at(srv.URL, h)
	for i := range 8 {
		h.ask("movie", i+5, 2, 3, i+50)
	}
	got := fromArr(t.Context(), h.root, findApps(t.Context(), h.root), kept{Titles: map[string]Title{}}, []seen{
		{Kind: Film, ID: 5, Arr: 50}, {Kind: Film, ID: 6, Arr: 51}, {Kind: Film, ID: 7, Arr: 52}, {Kind: Film, ID: 8, Arr: 53},
		{Kind: Film, ID: 9, Arr: 54}, {Kind: Film, ID: 10, Arr: 55}, {Kind: Film, ID: 11, Arr: 56}})
	if len(got) != 1 || got["movies-7"].Title != "Right" || got["movies-7"].Poster != "" {
		t.Errorf("%+v", got)
	}
}

// The agent has it all kept before the page is ever opened, and asks nothing while Seerr is stopped.
func TestFillBeforeThePageOpens(t *testing.T) {
	h := newMany(t, 60)
	h.down["seerr"] = true
	now := time.Now()
	fill := func(after time.Duration) error {
		now = now.Add(after)
		return Fill(t.Context(), h.root, findApps(t.Context(), h.root), now)
	}
	if err := fill(0); err != nil || len(load(h.root).Seen) != 0 {
		t.Errorf("stopped: %v", err)
	}
	h.down["seerr"] = false
	if err := fill(time.Minute); err != nil {
		t.Fatal(err)
	}
	if l := Kept(h.root); len(l.Rows) == 0 || lacking(l) != 0 {
		t.Errorf("%d rows, %d without a name", len(l.Rows), lacking(l))
	}
	h.mu.Lock()
	h.ask("movie", 9000, 2, 3, 0)
	h.mu.Unlock()
	has := func() bool { return load(h.root).Titles["movies-9000"].Title != "" }
	if err := fill(time.Minute); err != nil || has() {
		t.Errorf("a minute later Seerr is asked again: %v", err)
	}
	if err := fill(fillEvery); err != nil || !has() {
		t.Errorf("one asked for since has no name: %v", err)
	}
}
