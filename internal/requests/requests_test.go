package requests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// home is Seerr 3.4, Radarr and Sonarr at once, as their own source has them, each with its key.
type home struct {
	*testing.T
	root string
	mu   sync.Mutex

	down    map[string]bool // "seerr", "radarr", "sonarr"
	code    int             // Seerr's answer to a request; 0 takes it
	reqs    []map[string]any
	last    int
	posts   int
	films   map[int]map[string]any // Radarr's, by its number
	show    map[string]any
	eps     []map[string]any
	calls   []string
	deleted []string
	// discover is what Seerr's lists answer, or the status they fail with.
	discover func(path string, q url.Values) any
	hangs    chan struct{} // Seerr doesn't answer until it's closed
}

func newHome(t *testing.T) *home {
	h := &home{T: t, root: t.TempDir(), down: map[string]bool{}, films: map[int]map[string]any{}}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	// Its calendars were read a moment ago: upcoming_test.go has its own.
	read := calendar{At: time.Now(), Tried: time.Now()}
	b, _ := json.Marshal(calendars{"sonarr": read, "radarr": read})
	if err := os.MkdirAll(filepath.Dir(upcomingPath(h.root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upcomingPath(h.root), b, 0o600); err != nil {
		t.Fatal(err)
	}
	Wait() // a test with several homes: the last one's is still reading these
	wasFind, wasSoon, wasPatience := findApps, carrySoon, patience
	t.Cleanup(func() { Wait(); findApps, carrySoon, patience = wasFind, wasSoon, wasPatience })
	patience = time.Minute // what Seerr says is in each reading, however slow the machine
	carrySoon = func(string) {}
	findApps = at(srv.URL, h)
	return h
}

// at is a home's apps, answering at an address.
func at(base string, h *home) func(context.Context, string) apps {
	return func(ctx context.Context, _ string) (a apps) {
		h.mu.Lock()
		hangs := h.hangs
		h.mu.Unlock()
		if hangs != nil {
			select {
			case <-hangs:
			case <-ctx.Done():
			}
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		here := func(id string) app {
			if h.down[id] {
				return app{}
			}
			return app{base + "/" + id, id + "-key"}
		}
		a.seerr, a.radarr, a.sonarr = here("seerr"), here("radarr"), here("sonarr")
		if h.down["seerr"] {
			a.trouble = SeerrStopped
		}
		return
	}
}

func (h *home) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id, p, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if r.Header.Get("X-Api-Key") != id+"-key" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet {
		h.calls = append(h.calls, r.Method+" "+id+"/"+p)
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	say := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case p == "api/v1/request" && r.Method == http.MethodGet:
		skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
		take, _ := strconv.Atoi(r.URL.Query().Get("take"))
		say(map[string]any{"results": h.reqs[min(skip, len(h.reqs)):min(skip+take, len(h.reqs))]})
	case p == "api/v1/request":
		if h.code != 0 {
			w.WriteHeader(h.code)
			return
		}
		h.posts++
		id := int(body["mediaId"].(float64))
		for _, q := range h.reqs {
			if q["type"] == body["mediaType"] && q["media"].(map[string]any)["tmdbId"] == id {
				w.WriteHeader(http.StatusConflict)
				return
			}
		}
		h.ask(body["mediaType"].(string), id, 2, 3, id+1000)
		w.WriteHeader(http.StatusCreated)
	case strings.HasPrefix(p, "api/v1/request/") && r.Method == http.MethodDelete:
		n, _ := strconv.Atoi(strings.TrimPrefix(p, "api/v1/request/"))
		h.reqs = slices.DeleteFunc(h.reqs, func(q map[string]any) bool { return q["id"] == n })
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(p, "api/v1/movie/"):
		say(map[string]any{"title": "Named " + p[13:], "releaseDate": "1996-04-05", "posterPath": "/abc.jpg"})
	case p == "api/v1/search":
		if r.URL.RawQuery != "page=1&query=fargo%20&%20co" && r.URL.Query().Get("query") != "fargo" {
			http.Error(w, "query "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		say(map[string]any{"results": []map[string]any{
			{"id": 275, "mediaType": "movie", "title": "Fargo", "releaseDate": "1996-04-05", "posterPath": "/fargo.jpg"},
			{"id": 60622, "mediaType": "tv", "name": "Fargo", "firstAirDate": "2014-04-15", "mediaInfo": map[string]any{"status": 4}},
			{"id": 9, "mediaType": "person", "name": "Fargo"},
			{"id": 10, "mediaType": "movie", "title": "Fargo Adult", "adult": true},
			{"id": 11, "mediaType": "movie", "title": "Here", "mediaInfo": map[string]any{"status": 5}, "posterPath": "//evil/x.jpg"},
		}})
	case strings.HasPrefix(p, "api/v1/discover/"):
		v := h.discover(p, r.URL.Query())
		if code, ok := v.(int); ok {
			w.WriteHeader(code)
			return
		}
		say(v)
	case strings.HasPrefix(p, "api/v3/movie/") && r.Method == http.MethodGet:
		n, _ := strconv.Atoi(strings.TrimPrefix(p, "api/v3/movie/"))
		if h.films[n] == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		say(h.films[n])
	case p == "api/v3/movie/editor":
		h.films[int(body["movieIds"].([]any)[0].(float64))]["monitored"] = body["monitored"]
	case strings.HasPrefix(p, "api/v3/series/") && r.Method == http.MethodGet:
		say(h.show)
	case strings.HasPrefix(p, "api/v3/series/"):
		h.show = body
		for _, s := range body["seasons"].([]any) { // Sonarr: a season's switch turns its episodes'
			s := s.(map[string]any)
			for _, e := range h.eps {
				if float64(e["seasonNumber"].(int)) == s["seasonNumber"] && s["monitored"] == false {
					e["monitored"] = false
				}
			}
		}
	case p == "api/v3/episode":
		say(h.eps)
	case p == "api/v3/episode/monitor":
		for _, id := range body["episodeIds"].([]any) {
			for _, e := range h.eps {
				if float64(e["id"].(int)) == id {
					e["monitored"] = body["monitored"]
				}
			}
		}
	case p == "api/v3/command":
		b, _ := json.Marshal(body)
		h.calls = append(h.calls, string(b))
	default:
		http.NotFound(w, r)
	}
	if r.Method == http.MethodDelete && id != "seerr" || strings.Contains(r.URL.RawQuery, "deleteFiles") {
		h.deleted = append(h.deleted, r.URL.String())
	}
}

// ask puts a request in Seerr, as its own page would.
func (h *home) ask(kind string, tmdb, status, media, arr int) map[string]any {
	h.last++
	m := map[string]any{"tmdbId": tmdb, "status": media, "externalServiceId": arr}
	q := map[string]any{"id": h.last, "type": kind, "status": status, "createdAt": time.Now().UTC(), "updatedAt": time.Now().UTC(), "media": m}
	if kind == "tv" {
		q["seasons"] = []map[string]any{{"seasonNumber": 1}, {"seasonNumber": 2}}
	}
	h.reqs = append([]map[string]any{q}, h.reqs...)
	return m
}

// open is the page opened afresh: on any device, by an app that knows only what is on the disk.
func (h *home) open() List {
	h.Helper()
	stale(h.root)
	return Read(h.Context(), h.root, "")
}

func (h *home) carry() { Carry(h.Context(), h.root, findApps(h.Context(), h.root), time.Now()) }

func (h *home) states() string {
	h.Helper()
	var out []string
	for _, r := range h.open().Rows {
		out = append(out, r.key()+" "+r.State)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func (h *home) want(want string) {
	h.Helper()
	if got := h.states(); got != want {
		h.Errorf("the page shows %q, want %q", got, want)
	}
}

var fargo = Title{Kind: Film, ID: 275, Title: "Fargo", Year: 1996, Poster: "/fargo.jpg"}

// Asked, then the app killed before Seerr heard of it: the next page opened has it, the agent hands it on, and it is
// there once, asked once, on every device.
func TestAnAskIsNeverLostOrDoubled(t *testing.T) {
	h := newHome(t)
	h.down["seerr"] = true
	if err := Ask(h.root, fargo, "iPhone", time.Now()); err != nil {
		t.Fatal(err)
	}
	h.want("movies-275 sending")
	if l := h.open(); l.Trouble != SeerrStopped || l.Rows[0].By != "iPhone" || l.Rows[0].Title != fargo {
		t.Errorf("%+v", l)
	}
	h.carry() // nothing takes it yet
	if !Waiting(h.root) {
		t.Error("the agent has nothing to hand on")
	}
	h.down["seerr"] = false
	for range 3 { // a second device asks, and the agent goes round, over and over
		if err := Ask(h.root, fargo, "iPad", time.Now()); err != nil {
			t.Fatal(err)
		}
		h.carry()
	}
	h.want("movies-275 looking")
	if h.posts != 1 || len(h.reqs) != 1 || Waiting(h.root) {
		t.Errorf("Seerr was asked %d times and has %d", h.posts, len(h.reqs))
	}
	if r := h.open().Rows[0]; r.By != "iPhone" {
		t.Errorf("asked for by %q", r.By)
	}
}

// Handed on, and the answer lost on the way: Seerr says it has it, and that is enough.
// hang has Seerr not answer, until what it returns is called.
func (h *home) hang() (answer func()) {
	c := make(chan struct{})
	h.mu.Lock()
	h.hangs = c
	h.mu.Unlock()
	return sync.OnceFunc(func() {
		h.mu.Lock()
		h.hangs = nil
		h.mu.Unlock()
		close(c)
	})
}

func (h *home) quick(what string, do func()) {
	h.Helper()
	began := time.Now()
	do()
	if took := time.Since(began); took > time.Second {
		h.Errorf("%s took %s", what, took)
	}
}

// Seerr, or Docker, hangs: a page and a change answer at once from what is kept, and what comes later is in a later
// reading.
func TestASeerrThatHangsHoldsUpNothing(t *testing.T) {
	h := newHome(t)
	h.ask("movie", 5, 2, 3, 50)
	h.want("movies-5 looking")

	patience = 20 * time.Millisecond
	answer := h.hang()
	defer answer()
	h.ask("movie", 6, 2, 3, 60)
	h.quick("a reading", func() { h.want("movies-5 looking") })
	h.quick("an ask", func() {
		if err := Ask(h.root, fargo, "iPhone", time.Now()); err != nil {
			t.Fatal(err)
		}
		if l := Kept(h.root); len(l.Rows) != 2 || l.Trouble != "" {
			t.Errorf("right after asking: %+v", l)
		}
	})
	h.quick("the page opened again", func() { h.want("movies-275 sending, movies-5 looking") })
	h.quick("taking it back", func() {
		if err := Remove(h.root, Film, 275, time.Now()); err != nil {
			t.Fatal(err)
		}
		if l := Kept(h.root); len(l.Rows) != 1 {
			t.Errorf("right after removing: %+v", l)
		}
	})
	answer()
	Wait()
	if l := Kept(h.root); len(l.Rows) != 2 {
		t.Errorf("what Seerr said late isn't kept: %+v", l)
	}
}

// Silent last time: it is asked again, and nobody waits for it.
func TestASilentSeerrIsNotWaitedFor(t *testing.T) {
	h := newHome(t)
	h.ask("movie", 5, 2, 3, 50)
	h.want("movies-5 looking")
	r := readingOf(h.root)
	r.mu.Lock()
	r.trouble = SeerrSilent
	r.mu.Unlock()
	answer := h.hang()
	defer answer()
	h.quick("a reading", func() { // patience is a minute here
		if l := h.open(); l.Trouble != SeerrSilent || len(l.Rows) != 1 {
			t.Errorf("%+v", l)
		}
	})
	answer()
	Wait()
	if l := Kept(h.root); l.Trouble != "" {
		t.Errorf("it answers again, and the page says %q", l.Trouble)
	}
}

// The first reading ever, with nothing kept: it waits, rather than say that nothing was asked for.
func TestTheFirstReadingWaits(t *testing.T) {
	h := newHome(t)
	patience = 0
	h.ask("movie", 5, 2, 3, 50)
	answer := h.hang()
	time.AfterFunc(100*time.Millisecond, answer)
	if l := Read(t.Context(), h.root, ""); len(l.Rows) != 1 {
		t.Errorf("%+v", l)
	}
}

// What was asked while a reading was under way isn't in it: the next one asks Seerr again.
func TestAReadingThatBeganBeforeIsNotTheLast(t *testing.T) {
	h := newHome(t)
	h.want("")
	patience = 0
	answer := h.hang()
	defer answer()
	h.open()
	stale(h.root)
	answer()
	Wait()
	h.ask("movie", 5, 2, 3, 50)
	patience = time.Minute
	if l := Read(t.Context(), h.root, ""); len(l.Rows) != 1 {
		t.Errorf("Seerr isn't asked again: %+v", l)
	}
}

func TestAskedAlreadyIsTaken(t *testing.T) {
	h := newHome(t)
	h.ask("movie", 275, 2, 3, 0)
	if err := Ask(h.root, fargo, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	h.carry()
	h.want("movies-275 looking")
	if Waiting(h.root) || len(h.reqs) != 1 {
		t.Error("it is asked again")
	}
}

func TestSeveralDevicesAtOnce(t *testing.T) {
	h := newHome(t)
	var all sync.WaitGroup
	for i := range 12 {
		all.Go(func() {
			if err := Ask(h.root, Title{Kind: Film, ID: i%6 + 1, Title: "Film"}, strconv.Itoa(i), time.Now()); err != nil {
				t.Error(err)
			}
			h.carry()
		})
	}
	all.Wait()
	h.carry()
	if l := h.open(); len(l.Rows) != 6 || len(h.reqs) != 6 {
		t.Errorf("%d rows, %d in Seerr", len(l.Rows), len(h.reqs))
	}
}

func TestWhatSeerrSays(t *testing.T) {
	for code, want := range map[int]string{403: Refused, 202: Nothing, 500: Sending, 409: Sending} {
		h := newHome(t)
		h.code = code
		if err := Ask(h.root, fargo, "", time.Now()); err != nil {
			t.Fatal(err)
		}
		h.carry()
		h.want("movies-275 " + want)
		k := load(h.root).Items["movies-275"]
		switch code {
		case 500: // tried again, later each time
			if k.Tries != 1 || k.Next.Before(time.Now().Add(50*time.Second)) {
				t.Errorf("%+v", k)
			}
			if Waiting(h.root) {
				t.Error("tried again at once")
			}
		case 403, 202:
			h.code = 0
			if err := Ask(h.root, fargo, "", time.Now()); err != nil { // pressed again
				t.Fatal(err)
			}
			h.carry()
			h.want("movies-275 looking")
		}
	}
}

func TestTheVersionSaysWhetherAnythingChanged(t *testing.T) {
	h := newHome(t)
	h.ask("movie", 7, 2, 3, 70)
	first := h.open()
	stale(h.root)
	again := Read(t.Context(), h.root, first.Version)
	b, _ := json.Marshal(again)
	if !again.Same || len(again.Rows) != 0 || len(b) > 80 {
		t.Errorf("unchanged: %s", b)
	}
	if err := Ask(h.root, fargo, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	// Within the seconds Seerr isn't asked again: the disk has it all the same.
	if l := Read(t.Context(), h.root, first.Version); l.Same || len(l.Rows) != 2 {
		t.Errorf("%+v", l)
	}
}

// Every state, from what Seerr and the best versions say.
func TestWhereEachStands(t *testing.T) {
	h := newHome(t)
	now := time.Now().UTC()
	h.ask("movie", 1, 1, 2, 0)
	h.ask("movie", 2, 4, 3, 0)
	h.ask("movie", 3, 3, 1, 0)
	h.ask("movie", 4, 5, 7, 104)
	h.ask("movie", 5, 2, 3, 105)["downloadStatus"] = []map[string]any{{"size": 200, "sizeLeft": 50}}
	h.ask("movie", 6, 2, 3, 106)
	h.ask("movie", 7, 2, 3, 107)
	h.ask("movie", 8, 2, 3, 108)
	here := now.Add(2 * time.Second)
	h.ask("movie", 9, 5, 5, 109)["mediaAddedAt"] = here
	old := h.ask("movie", 10, 5, 5, 110)
	old["mediaAddedAt"] = now.Add(-40 * 24 * time.Hour)
	h.reqs[0]["createdAt"] = now.Add(-50 * 24 * time.Hour)
	h.ask("tv", 11, 2, 3, 111)
	h.ask("tv", 12, 2, 4, 112)
	next, out := now.Add(time.Hour).Truncate(time.Second), now.Add(90*24*time.Hour).Truncate(time.Second)
	if err := wiring.SaveBest(wiring.BestPath(h.root), wiring.Best{On: true, Round: 1,
		Titles: map[string]wiring.BestTry{
			"film-106":     {App: "radarr", Name: "Six", Why: wiring.WhyNone, Next: next},
			"season-111-1": {App: "sonarr", Name: "Eleven", Season: 1, Next: next},
			"season-111-2": {App: "sonarr", Name: "Eleven", Season: 2, Sent: []string{"x"}},
			"season-112-3": {App: "sonarr", Name: "Twelve", Season: 3, Sent: []string{"x"}}, // not a season asked for
		},
		Unreleased: []wiring.BestUnreleased{{App: "radarr", Name: "Seven", ID: 107, Out: out}},
		Done:       []wiring.BestDone{{App: "sonarr", Name: "No", ID: 108, At: now.Add(time.Hour)}, {App: "radarr", Name: "Eight", ID: 108, At: now.Add(time.Minute)}},
	}); err != nil {
		t.Fatal(err)
	}
	h.want("movies-1 approval, movies-2 again, movies-5 coming, movies-6 looking, movies-7 soon, movies-8 arrived, movies-9 arrived, tv-11 coming, tv-12 looking")
	for _, r := range h.open().Rows {
		switch {
		case r.ID == 5 && r.Percent != 75, r.ID == 6 && (r.Why != wiring.WhyNone || !r.Next.Equal(next)), r.ID == 7 && !r.Out.Equal(out), r.ID == 9 && !r.Done.Equal(here):
			t.Errorf("%+v", r)
		case r.ID == 6 && (r.Title.Title != "Named 6" || r.Year != 1996 || r.Poster != "/abc.jpg"):
			t.Errorf("named %+v", r.Title)
		}
	}
	h.down["seerr"] = true // what was there stays, in the same words
	if l := h.open(); len(l.Rows) != 9 || l.Trouble != SeerrStopped {
		t.Errorf("with Seerr stopped: %d rows, %q", len(l.Rows), l.Trouble)
	}
}

// Removed: Seerr forgets it, Radarr looks no more, no file goes; asked again, it is all back.
func TestRemovingAFilm(t *testing.T) {
	h := newHome(t)
	h.films[1275] = map[string]any{"id": 1275, "tmdbId": 275, "monitored": true, "hasFile": false}
	if err := Ask(h.root, fargo, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	h.carry()
	h.want("movies-275 looking")
	h.down["radarr"] = true
	if err := Remove(h.root, Film, 275, time.Now()); err != nil {
		t.Fatal(err)
	}
	h.want("") // at once, on every device
	h.carry()
	if len(h.reqs) != 0 || !Waiting(h.root) {
		t.Errorf("Seerr has %d; waiting for Radarr: %v", len(h.reqs), Waiting(h.root))
	}
	h.want("")
	h.down["radarr"] = false
	h.carry()
	if h.films[1275]["monitored"] != false || Waiting(h.root) || len(h.deleted) != 0 {
		t.Errorf("Radarr: %v, deleted %v", h.films[1275], h.deleted)
	}
	h.want("")
	if n := len(load(h.root).Items); n != 0 {
		t.Errorf("%d kept for ever", n)
	}
	if err := Ask(h.root, fargo, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	h.carry()
	h.want("movies-275 looking")
}

// Undo right after asking, and asked again before any of it was handed on.
func TestUndoAndAgain(t *testing.T) {
	h := newHome(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(Ask(h.root, fargo, "", time.Now()))
	must(Remove(h.root, Film, 275, time.Now()))
	h.carry()
	h.want("")
	if h.posts != 0 {
		t.Error("Seerr was asked for one taken back")
	}
	must(Ask(h.root, fargo, "", time.Now()))
	h.carry()
	must(Remove(h.root, Film, 275, time.Now()))
	must(Ask(h.root, fargo, "", time.Now())) // Seerr never let go
	h.carry()
	h.want("movies-275 looking")
	if len(h.reqs) != 1 || h.posts != 1 {
		t.Errorf("%d in Seerr, asked %d times", len(h.reqs), h.posts)
	}
}

// A film that came meanwhile keeps being looked after, and one that is another's number is left alone.
func TestRemovingLeavesWhatIsHere(t *testing.T) {
	for name, film := range map[string]map[string]any{
		"here":    {"tmdbId": 5, "monitored": true, "hasFile": true},
		"another": {"tmdbId": 6, "monitored": true, "hasFile": false},
	} {
		h := newHome(t)
		h.ask("movie", 5, 2, 3, 50)
		h.films[50] = film
		h.open()
		if err := Remove(h.root, Film, 5, time.Now()); err != nil {
			t.Fatal(err)
		}
		h.carry()
		if film["monitored"] != true || Waiting(h.root) || len(h.reqs) != 0 {
			t.Errorf("%s: %v", name, film)
		}
	}
}

// One on its way stays where it is; one whose copy was sent for as it was removed is still shown, until it is filed.
func TestWhatIsOnItsWayStaysListed(t *testing.T) {
	h := newHome(t)
	m := h.ask("movie", 5, 2, 3, 50)
	m["downloadStatus"] = []map[string]any{{"size": 200, "sizeLeft": 50}}
	h.want("movies-5 coming")
	if err := Remove(h.root, Film, 5, time.Now()); err == nil {
		t.Error("removed while on its way")
	}
	h.want("movies-5 coming")
	delete(m, "downloadStatus")
	h.want("movies-5 looking")
	h.films[50] = map[string]any{"tmdbId": 5, "monitored": true, "hasFile": false}
	if err := Remove(h.root, Film, 5, time.Now()); err != nil {
		t.Fatal(err)
	}
	best := wiring.BestPath(h.root)
	b := wiring.Best{On: true, Round: 1, Swaps: map[string]wiring.Swap{"x": {App: "radarr", Name: "Five", ID: 50, At: time.Now()}}}
	if err := wiring.SaveBest(best, b); err != nil {
		t.Fatal(err)
	}
	h.carry()
	h.want("movies-5 coming")
	h.want("movies-5 coming") // and at the next reading
	s := b.Swaps["x"]
	s.Said = true
	b.Swaps["x"] = s
	if err := wiring.SaveBest(best, b); err != nil {
		t.Fatal(err)
	}
	h.want("")
}

func TestRemovingAShow(t *testing.T) {
	h := newHome(t)
	h.ask("tv", 8, 2, 4, 80)
	h.show = map[string]any{"id": 80, "tmdbId": 8, "title": "Show", "kept": "as it was", "seasons": []map[string]any{
		{"seasonNumber": 1, "monitored": true}, {"seasonNumber": 2, "monitored": true}, {"seasonNumber": 3, "monitored": true}}}
	h.eps = []map[string]any{
		{"id": 1, "seasonNumber": 1, "hasFile": true, "monitored": true},
		{"id": 2, "seasonNumber": 2, "hasFile": false, "monitored": true},
		{"id": 3, "seasonNumber": 3, "hasFile": false, "monitored": true}}
	h.open()
	if err := Remove(h.root, Show, 8, time.Now()); err != nil {
		t.Fatal(err)
	}
	h.carry()
	on := []any{h.eps[0]["monitored"], h.eps[1]["monitored"], h.eps[2]["monitored"]}
	if !reflect.DeepEqual(on, []any{true, false, true}) || h.show["kept"] != "as it was" || Waiting(h.root) || len(h.deleted) != 0 {
		t.Errorf("episodes %v, show %v", on, h.show)
	}
}

func TestLookNow(t *testing.T) {
	h := newHome(t)
	h.ask("movie", 5, 2, 3, 50)
	h.ask("tv", 8, 2, 3, 80)
	h.open()
	press := func() {
		t.Helper()
		for _, x := range []Title{{Kind: Film, ID: 5}, {Kind: Show, ID: 8}} {
			if err := Look(h.root, x.Kind, x.ID, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		if r := h.open().Rows; !r[0].Look || !r[1].Look || !LooksWait(h.root) {
			t.Errorf("the page doesn't say it was pressed: %+v", r)
		}
		h.carry()
		if LooksWait(h.root) {
			t.Error("still waiting")
		}
	}
	press()
	if got := strings.Join(h.calls, " "); strings.Count(got, "SeasonSearch") != 2 || !strings.Contains(got, `"movieIds":[50]`) {
		t.Errorf("asked %s", got)
	}
	best := wiring.BestPath(h.root)
	later := time.Now().Add(time.Hour)
	b := wiring.Best{On: true, Round: 1, Titles: map[string]wiring.BestTry{"film-50": {Next: later}, "film-51": {Next: later}, "season-80-2": {Next: later}}}
	if err := wiring.SaveBest(best, b); err != nil {
		t.Fatal(err)
	}
	h.calls = nil
	press()
	if !wiring.Asked(best) || wiring.AskedAll(best) || len(h.calls) != 0 {
		t.Errorf("asked %v", h.calls)
	}
	b = wiring.LoadBest(best)
	b.TakeAgain(best)
	if !b.Titles["film-50"].Next.IsZero() || !b.Titles["season-80-2"].Next.IsZero() || !b.Titles["film-51"].Next.Equal(later) || wiring.Asked(best) {
		t.Errorf("%+v", b.Titles)
	}
	if err := Look(h.root, Film, 99, time.Now()); err == nil {
		t.Error("looked for what nobody asked for")
	}
}

func TestFind(t *testing.T) {
	h := newHome(t)
	if err := Ask(h.root, fargo, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := Find(t.Context(), h.root, " fargo ")
	if err != nil {
		t.Fatal(err)
	}
	want := []Hit{{fargo, Sending}, {Title{Kind: Show, ID: 60622, Title: "Fargo", Year: 2014}, "part"}, {Title{Kind: Film, ID: 11, Title: "Here"}, "here"}}
	if !reflect.DeepEqual(got.Hits, want) {
		t.Errorf("%+v", got.Hits)
	}
	if n := len(load(h.root).Items) + len(load(h.root).Titles); n != 1 {
		t.Errorf("a search left %d things behind", n)
	}
	if got, err := Find(t.Context(), h.root, "nothing fits"); err == nil {
		t.Errorf("%+v", got)
	}
	h.down["seerr"] = true
	if got, err := Find(t.Context(), h.root, "fargo"); err != nil || got.Trouble != SeerrStopped {
		t.Errorf("%+v %v", got, err)
	}
}

func TestOnlyFilmsAndShows(t *testing.T) {
	root := t.TempDir()
	for _, x := range []Title{{Kind: "music", ID: 1, Title: "x"}, {Kind: Film, Title: "x"}, {Kind: Film, ID: 1, Title: " "}, {Kind: Film, ID: 1, Title: strings.Repeat("x", 301)}} {
		if Ask(root, x, "", time.Now()) == nil {
			t.Errorf("took %+v", x)
		}
	}
	if _, err := os.Stat(path(root)); err == nil {
		t.Error("something was kept")
	}
}

// The Mac fetches a picture once; nothing but a picture's own name is ever asked for.
func TestPoster(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		switch r.URL.Path {
		case "/a.jpg":
			_, _ = w.Write([]byte("\xff\xd8\xff\xe0 a picture"))
		case "/moved.jpg":
			http.Redirect(w, r, "/a.jpg", http.StatusFound)
		default:
			_, _ = w.Write([]byte("<html>"))
		}
	}))
	defer srv.Close()
	was := posterFrom
	posterFrom = srv.URL
	defer func() { posterFrom = was }()
	root := t.TempDir()
	t.Cleanup(Wait)
	if got := Poster(t.Context(), root, "/a.jpg"); got != "" || asked != 0 {
		t.Errorf("one that was never shown is fetched: %q", got)
	}
	for _, n := range []string{"/a.jpg", "/moved.jpg", "/page.jpg"} {
		if err := Ask(root, Title{Kind: Film, ID: len(n), Title: "x", Poster: n}, "", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if got := Poster(t.Context(), root, "/a.jpg"); !strings.HasPrefix(got, "data:image/jpeg;base64,") {
			t.Errorf("%q", got)
		}
	}
	if asked != 1 {
		t.Errorf("fetched %d times", asked)
	}
	for _, bad := range []string{"", "/../../.env", "/a.svg", "//x/a.jpg", "/a.jpg?x", "a.jpg"} {
		if got := Poster(t.Context(), root, bad); got != "" || asked != 1 {
			t.Errorf("%s: %q", bad, got)
		}
	}
	for _, no := range []string{"/moved.jpg", "/page.jpg"} {
		if got := Poster(t.Context(), root, no); got != "" {
			t.Errorf("%s: %q", no, got)
		}
	}
	for i := range postersKept + 5 {
		if err := os.WriteFile(filepath.Join(root, "data", "posters", fmt.Sprintf("p%d.jpg", i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prune(filepath.Join(root, "data", "posters"))
	if left, _ := os.ReadDir(filepath.Join(root, "data", "posters")); len(left) != postersKept {
		t.Errorf("%d kept", len(left))
	}
}

// Removed in Seerr itself, it goes here too; a new one is given time to show up.
func TestRemovedInSeerr(t *testing.T) {
	h := newHome(t)
	if err := Ask(h.root, fargo, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	Carry(t.Context(), h.root, findApps(t.Context(), h.root), time.Now().Add(-letGo-time.Minute))
	h.want("movies-275 looking")
	h.reqs = nil
	h.want("")
}

// Hundreds of requests, and what a page in view costs when nothing changed.
func BenchmarkRead(b *testing.B) {
	root := b.TempDir()
	was := findApps
	findApps = func(context.Context, string) apps { return apps{trouble: SeerrStopped} }
	defer func() { findApps = was }()
	_ = update(root, func(k *kept) {
		for i := range 500 {
			t := Title{Kind: Film, ID: i + 1, Title: "A film with a middling name", Year: 1996, Poster: "/abcdefghijklmnopqrstuvwxyz1.jpg"}
			k.Seen = append(k.Seen, seen{Kind: Film, ID: i + 1, Numbers: []int{i}, Status: 2, Media: 3, Arr: i + 1, Asked: time.Now()})
			k.Titles[t.key()] = t
		}
	})
	v := Read(b.Context(), root, "")
	all, _ := json.Marshal(v)
	b.ReportMetric(float64(len(all)), "bytes-whole")
	b.ReportAllocs()
	for b.Loop() {
		Read(b.Context(), root, v.Version)
	}
}
