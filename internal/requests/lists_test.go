package requests

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func films(from, to int) (out []Title) {
	for i := from; i <= to; i++ {
		out = append(out, Title{Kind: Film, ID: i, Title: fmt.Sprintf("Film %d", i), Year: 1990})
	}
	return
}

func (h *home) list(name string, titles []Title, now time.Time) Batch {
	h.Helper()
	if err := AddList(h.root, name, titles, "iPhone", now); err != nil {
		h.Fatal(err)
	}
	all := Kept(h.root).Lists
	return all[len(all)-1]
}

// minute is the agent's: the list goes on, and what it asked for is handed to Seerr.
func (h *home) minute(held string, now time.Time) {
	h.Helper()
	if err := Feed(h.root, held, time.Time{}, now); err != nil {
		h.Fatal(err)
	}
	Carry(h.Context(), h.root, findApps(h.Context(), h.root), now)
}

func (h *home) handed() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, c := range h.calls {
		if c == "POST seerr/api/v1/request" {
			n++
		}
	}
	return n
}

// Kept before it answers, and one after another from then on: whatever is restarted, each is asked for once.
func TestAListGoesOneByOne(t *testing.T) {
	h, now := newHome(t), time.Now()
	b := h.list(" Top 3 films,\n1990s ", films(1, 3), now)
	if b.Name != "Top 3 films, 1990s" || b.Of != 3 || b.Done != 0 || b.Left != 6 {
		t.Errorf("%+v", b)
	}
	if h.handed() != 0 {
		t.Error("asked for all at once")
	}
	h.minute("", now)
	h.minute("", now) // the app's and the agent's, or a minute run twice
	if n := h.handed(); n != 1 {
		t.Errorf("%d in the first minute", n)
	}
	h.minute("", now.Add(time.Minute))
	if n := h.handed(); n != 1 {
		t.Errorf("%d after one minute: a film is asked for every two", n)
	}
	h.minute("", now.Add(2*time.Minute-5*time.Second)) // the agent's minute isn't exact
	if b := Kept(h.root).Lists[0]; h.handed() != 2 || b.Done != 2 || b.Left != 2 {
		t.Errorf("%d handed on, %+v", h.handed(), b)
	}
	h.minute("", now.Add(24*time.Hour)) // the Mac was off for a day: still only one
	if l := Kept(h.root); h.handed() != 3 || len(l.Lists) != 0 {
		t.Errorf("%d handed on, and still listed: %+v", h.handed(), l.Lists)
	}
	h.minute("", now.Add(48*time.Hour))
	if h.handed() != 3 {
		t.Error("asked for again")
	}
}

// A show is every season of it.
func TestAShowTakesLonger(t *testing.T) {
	h, now := newHome(t), time.Now()
	b := h.list("Shows", []Title{{Kind: Show, ID: 1, Title: "One"}, {Kind: Show, ID: 2, Title: "Two"}}, now)
	if b.Kind != Show || b.Left != 20 {
		t.Errorf("%+v", b)
	}
	h.minute("", now)
	h.minute("", now.Add(5*time.Minute))
	if n := h.handed(); n != 1 {
		t.Errorf("%d after five minutes", n)
	}
	h.minute("", now.Add(10*time.Minute))
	if n := h.handed(); n != 2 {
		t.Errorf("%d after ten", n)
	}
}

// What was asked for already, or removed since the list was made, isn't asked for; and costs no turn.
func TestAListSkipsWhatIsKnown(t *testing.T) {
	h, now := newHome(t), time.Now()
	h.ask("movie", 1, 2, 3, 50)
	h.want("movies-1 looking")
	if err := Ask(h.root, films(2, 2)[0], "", now); err != nil {
		t.Fatal(err)
	}
	if err := Ask(h.root, films(4, 4)[0], "", now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := Remove(h.root, Film, 4, now.Add(-time.Minute)); err != nil { // before the list: ticked again, it is wanted
		t.Fatal(err)
	}
	h.carry()
	had := h.handed()
	h.list("Films", films(1, 5), now)
	if err := Ask(h.root, films(3, 3)[0], "", now); err != nil {
		t.Fatal(err)
	}
	if err := Remove(h.root, Film, 3, now.Add(time.Second)); err != nil { // since
		t.Fatal(err)
	}
	h.minute("", now.Add(2*time.Second))
	k := load(h.root)
	if h.handed() != had+1 || k.Items["movies-4"].Sent.IsZero() || k.Items["movies-3"].Gone.IsZero() {
		t.Errorf("%d handed on; %+v", h.handed()-had, k.Items)
	}
	h.minute("", now.Add(3*time.Minute))
	if k := load(h.root); len(k.Lists) != 0 || k.Items["movies-5"].Sent.IsZero() {
		t.Errorf("%+v", k.Lists)
	}
}

func TestAListWaits(t *testing.T) {
	h, now := newHome(t), time.Now()
	h.list("Films", films(1, 9), now)
	until := now.Add(time.Hour).UTC().Truncate(time.Second)
	if err := Feed(h.root, HeldTorBox, until, now); err != nil {
		t.Fatal(err)
	}
	if b := Kept(h.root).Lists[0]; b.Held != HeldTorBox || !b.Until.Equal(until) || b.Done != 0 {
		t.Errorf("%+v", b)
	}
	h.minute(HeldRoom, now)
	if b := Kept(h.root).Lists[0]; b.Held != HeldRoom || h.handed() != 0 {
		t.Errorf("%+v", b)
	}
	h.minute("", now)
	if b := Kept(h.root).Lists[0]; b.Held != "" || b.Done != 1 {
		t.Errorf("%+v", b)
	}
	// Seerr takes nothing: a few wait for it, not all of them.
	h.mu.Lock()
	h.down["seerr"] = true
	h.mu.Unlock()
	for i := 1; i < 9; i++ {
		h.minute("", now.Add(time.Duration(i)*2*time.Minute))
	}
	if b := Kept(h.root).Lists[0]; b.Held != HeldSeerr || b.Done != 1+stuckMost {
		t.Errorf("%+v", b)
	}
}

func TestPauseGoOnAndStop(t *testing.T) {
	h, now := newHome(t), time.Now()
	first := h.list("First", films(1, 3), now)
	second := h.list("Second", films(11, 13), now.Add(time.Millisecond))
	do := func(id, what string) {
		t.Helper()
		if err := ListDo(h.root, id, what); err != nil {
			t.Fatal(err)
		}
	}
	h.minute("", now)
	do(first.ID, "pause")
	h.minute("", now.Add(2*time.Minute))
	if l := Kept(h.root).Lists; !l[0].Paused || l[0].Done != 1 || l[1].Done != 1 {
		t.Errorf("a list paused holds up the next: %+v", l)
	}
	do(second.ID, "pause")
	if ListsWait(h.root) {
		t.Error("both are paused, and something waits")
	}
	do(first.ID, "resume")
	do(second.ID, "stop")
	do(second.ID, "stop") // pressed on two devices
	h.minute("", now.Add(4*time.Minute))
	if l := Kept(h.root); len(l.Lists) != 1 || l.Lists[0].Done != 2 || len(l.Rows) != 3 {
		t.Errorf("what a list asked for doesn't carry on after it is stopped: %+v", l)
	}
	if ListDo(h.root, first.ID, "delete") == nil {
		t.Error("anything goes")
	}
}

func TestWhatIsNoList(t *testing.T) {
	h, now := newHome(t), time.Now()
	for what, err := range map[string]error{
		"no name":     AddList(h.root, " \n", films(1, 1), "", now),
		"a long name": AddList(h.root, strings.Repeat("x", 121), films(1, 1), "", now),
		"nothing":     AddList(h.root, "x", nil, "", now),
		"too many":    AddList(h.root, "x", films(1, listMost+1), "", now),
		"not a film":  AddList(h.root, "x", []Title{{Kind: "music", ID: 1, Title: "x"}}, "", now),
	} {
		if err == nil {
			t.Errorf("%s is taken", what)
		}
	}
	for i := range listsMost {
		if err := AddList(h.root, "x", append(films(1, 2), films(1, 2)...), "", now.Add(time.Duration(i))); err != nil {
			t.Fatal(err)
		}
	}
	if AddList(h.root, "x", films(1, 1), "", now) == nil {
		t.Error("any number of lists wait")
	}
	if l := Kept(h.root).Lists; len(l) != listsMost || l[0].Of != 2 {
		t.Errorf("%d lists, the first of %d", len(l), l[0].Of)
	}
}

// The best by TMDB's rule, page after page in order, each with where it stands here.
func TestTop(t *testing.T) {
	h := newHome(t)
	h.ask("movie", 2, 2, 3, 50)
	h.want("movies-2 looking")
	var asked []url.Values
	h.discover = func(path string, q url.Values) any {
		asked = append(asked, q)
		if strings.HasSuffix(path, "/tv") {
			return map[string]any{"totalPages": 1, "results": []map[string]any{{"id": 7, "mediaType": "tv", "name": "Talk", "genreIds": []int{10767}}, {"id": 8, "mediaType": "tv", "name": "Show", "firstAirDate": "2008-01-20"}}}
		}
		var page int
		_, _ = fmt.Sscan(q.Get("page"), &page)
		var results []map[string]any
		for i := range 20 {
			id := (page-1)*20 + i + 1
			m := map[string]any{"id": id, "mediaType": "movie", "title": fmt.Sprintf("Film %d", id), "releaseDate": "1994-09-23"}
			switch id {
			case 1:
				m["mediaInfo"] = map[string]any{"status": 5}
			case 3:
				m["genreIds"] = []int{99}
			case 21:
				m["id"] = 20 // TMDB's pages overlap when a rating changes between them
			}
			results = append(results, m)
		}
		return map[string]any{"totalPages": 4, "results": results}
	}
	got, err := Top(t.Context(), h.root, Picks{Kind: Film, Top: 50, Decade: 1990})
	if err != nil || len(got.Hits) != 50 {
		t.Fatalf("%v: %d", err, len(got.Hits))
	}
	if got.Hits[0].State != "here" || got.Hits[1].State != Looking || got.Hits[2].ID != 4 || got.Hits[49].ID != 52 {
		t.Errorf("%+v … %+v", got.Hits[:3], got.Hits[49])
	}
	if q := asked[0]; len(asked) != 4 || q.Get("sortBy") != "vote_average.desc" || q.Get("voteCountGte") != "300" || q.Get("primaryReleaseDateGte") != "1990-01-01" || q.Get("primaryReleaseDateLte") != "1999-12-31" || q.Has("genre") {
		t.Errorf("%d pages, %v", len(asked), q)
	}
	got, _ = Top(t.Context(), h.root, Picks{Kind: Film, Top: 50, Genre: 99})
	if got.Hits[2].ID != 3 {
		t.Error("documentaries asked for, and left out")
	}
	if got, _ = Top(t.Context(), h.root, Picks{Kind: Show, Top: 50}); len(got.Hits) != 1 || got.Hits[0].Kind != Show || got.Hits[0].Year != 2008 {
		t.Errorf("%+v", got.Hits)
	}
	for _, p := range []Picks{{Kind: "music", Top: 50}, {Kind: Film}, {Kind: Film, Top: 5000}, {Kind: Film, Top: 50, Decade: 3}, {Kind: Film, Top: 50, Genre: -1}} {
		if _, err := Top(t.Context(), h.root, p); err == nil {
			t.Errorf("%+v is a list", p)
		}
	}
	h.discover = func(string, url.Values) any { return http.StatusInternalServerError }
	if _, err := Top(t.Context(), h.root, Picks{Kind: Film, Top: 50}); err == nil {
		t.Error("a list that couldn't be read is an empty one")
	}
	h.mu.Lock()
	h.down["seerr"] = true
	h.mu.Unlock()
	if got, err := Top(t.Context(), h.root, Picks{Kind: Film, Top: 50}); err != nil || got.Trouble != SeerrStopped {
		t.Errorf("%+v %v", got, err)
	}
}
