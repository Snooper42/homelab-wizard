package requests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// jelly is Jellyfin: the films and shows it has by their number at TMDB, a show's episodes by season.
type jelly struct {
	*home
	url   string
	films map[int]bool
	shows map[int]map[int]int
	away  bool
	asked int
}

func newJelly(h *home) *jelly {
	j := &jelly{home: h, films: map[int]bool{}, shows: map[int]map[int]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if j.away || r.URL.Path != "/Items" || q.Get("Recursive") != "true" || r.Header.Get("Authorization") != `MediaBrowser Token="jelly-key"` {
			http.Error(w, "no", http.StatusServiceUnavailable)
			return
		}
		items := []map[string]any{}
		if id := q.Get("ParentId"); id != "" {
			var show int
			_, _ = fmt.Sscanf(id, "show%d", &show)
			for season, n := range j.shows[show] {
				for range n {
					items = append(items, map[string]any{"Type": "Episode", "ParentIndexNumber": season, "LocationType": "FileSystem"})
				}
				items = append(items, map[string]any{"Type": "Episode", "ParentIndexNumber": season + 1, "LocationType": "Virtual"})
			}
		} else {
			j.asked++
			for id := range j.films {
				items = append(items, map[string]any{"Id": fmt.Sprint("film", id), "Type": "Movie", "ProviderIds": map[string]string{"Tmdb": fmt.Sprint(id), "Imdb": "tt1"}})
			}
			for id := range j.shows {
				items = append(items, map[string]any{"Id": fmt.Sprint("show", id), "Type": "Series", "ProviderIds": map[string]string{"Tmdb": fmt.Sprint(id)}})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": items})
	}))
	h.Cleanup(srv.Close)
	j.url = srv.URL
	return j
}

func (j *jelly) look(now time.Time) (Ready, error) {
	// The agent asks Seerr each minute whether anything is on its way.
	onWay := slices.ContainsFunc(j.reqs, func(q map[string]any) bool {
		return q["status"] == reqApproved && q["media"].(map[string]any)["status"] != mediaHere
	})
	return LookReady(j.Context(), j.root, findApps(j.Context(), j.root), j.url, "jelly-key", onWay, now)
}

// says looks and wants to be told of these: "one | from a list".
func (j *jelly) says(what string, now time.Time, want string) {
	j.Helper()
	got, err := j.look(now)
	if err != nil {
		j.Errorf("%s: %v", what, err)
	}
	if say := strings.Trim(strings.Join(got.One, ", ")+" | "+strings.Join(got.Lists, ", "), " |"); say != want && strings.Join(got.One, ", ")+" | "+strings.Join(got.Lists, ", ") != want {
		j.Errorf("%s: told of %q, want %q", what, say, want)
	}
}

// here is what Seerr says of one that arrived.
func here(m map[string]any) { m["status"] = mediaHere }

// A film is told of once Jellyfin has it, not when Seerr says so, and only once: also after a better copy, and over a
// restart. What was here before is never told of.
func TestReadyOnceJellyfinHasIt(t *testing.T) {
	h := newHome(t)
	j := newJelly(h)
	now := time.Now()
	h.ask("movie", 1, reqDone, mediaHere, 1001)
	j.films[1] = true
	j.says("the first look", now, "")

	m := h.ask("movie", 275, reqApproved, 3, 1275)
	next := func() time.Time { now = now.Add(readyEvery); return now }
	j.says("on its way", next(), "")
	here(m)
	j.says("Seerr has it, Jellyfin not", next(), "")
	j.films[275] = true
	j.says("Jellyfin has it", next(), "Named 275 (1996)")
	j.says("told already", next(), "")

	m["status"] = 3 // a better copy: gone for a while, and back
	delete(j.films, 275)
	j.says("being replaced", next(), "")
	here(m)
	j.films[275] = true
	j.says("the better copy", next(), "")

	h.reqs = h.reqs[1:] // taken back, and asked for anew
	h.ask("movie", 9, reqApproved, 3, 1009)
	j.says("taken back", next(), "")
	here(h.ask("movie", 275, reqApproved, 3, 1275))
	j.says("asked for again", next(), "Named 275 (1996)")

	b, err := os.ReadFile(filepath.Join(h.root, "data", "ready.json"))
	if err != nil || strings.Contains(string(b), "Named") {
		t.Errorf("a name is kept: %s, %v", b, err)
	}
}

// A show is told of once every season asked for is there and no more episodes come; a season asked for later, again.
func TestAShowIsReadyWithItsSeasons(t *testing.T) {
	h := newHome(t)
	j := newJelly(h)
	now := time.Now()
	next := func() time.Time { now = now.Add(readyEvery); return now }
	j.says("the first look", now, "")
	m := h.ask("tv", 60622, reqApproved, 4, 7)
	if err := update(h.root, func(k *kept) {
		k.Titles[Title{Kind: Show, ID: 60622}.key()] = Title{Kind: Show, ID: 60622, Title: "Fargo"}
	}); err != nil {
		t.Fatal(err)
	}
	h.gaps(wiring.Best{Done: []wiring.BestDone{{App: "sonarr", ID: 7, At: now.Add(time.Hour)}}})
	j.shows[60622] = map[int]int{1: 10}
	j.says("one season is filed", next(), "")
	here(m)
	j.says("Jellyfin has one of two", next(), "")
	j.shows[60622][2] = 4
	j.says("it reads the other", next(), "")
	j.shows[60622][2] = 10
	j.says("it still reads", next(), "")
	j.says("no more come", next(), "Fargo")
	j.says("told already", next(), "")
	h.reqs[0]["seasons"] = []map[string]any{{"seasonNumber": 1}, {"seasonNumber": 2}, {"seasonNumber": 3}}
	h.reqs[0]["status"], m["status"] = reqApproved, 4
	j.says("a third season asked for", next(), "")
	h.reqs[0]["status"] = reqDone
	here(m)
	j.says("Jellyfin has none of it", next(), "")
	j.shows[60622][3] = 10
	j.says("it is there", next(), "")
	j.says("all of it", next(), "Fargo")
}

// What Add a list brought is told of together, once a day, in the evening.
func TestReadyFromAListComesOnceADay(t *testing.T) {
	h := newHome(t)
	j := newJelly(h)
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.Local)
	j.says("the first look", now, "")
	add := func(id int, list bool) {
		here(h.ask("movie", id, reqApproved, 3, id+1000))
		j.films[id] = true
		ti := Title{Kind: Film, ID: id, Title: fmt.Sprint("Film ", id)}
		if err := update(h.root, func(k *kept) { k.Items[ti.key()] = item{Title: ti, At: now, Sent: now, List: list} }); err != nil {
			t.Fatal(err)
		}
		if err := update(h.root, func(k *kept) { k.Lists = []batch{{ID: "x"}} }); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(d time.Duration) time.Time { now = now.Add(d); return now }
	pending := func() { // something on its way, so that Seerr is read
		h.ask("movie", 999, reqApproved, 3, 1999)
	}
	pending()
	j.says("nothing yet", wait(readyEvery), "")
	add(1, true)
	add(2, true)
	add(3, false)
	j.says("in the morning", wait(readyEvery), "Film 3 | ")
	j.says("before six", time.Date(2026, 12, 30, 17, 59, 0, 0, time.Local), "")
	now = time.Date(2026, 12, 30, 18, 0, 0, 0, time.Local)
	j.says("at six", now, " | Film 1, Film 2")
	add(4, true)
	j.says("later that evening", wait(readyEvery), "")
	j.says("after midnight", wait(7*time.Hour), "")
	j.says("the next evening", wait(18*time.Hour), " | Film 4")
}

// Jellyfin or Seerr away: nothing is said, counted or lost, and it goes on after.
func TestReadyWaitsForWhatIsAway(t *testing.T) {
	h := newHome(t)
	j := newJelly(h)
	now := time.Now()
	next := func() time.Time { now = now.Add(readyEvery); return now }
	j.says("the first look", now, "")
	h.ask("movie", 9, reqApproved, 3, 1009)
	here(h.ask("movie", 275, reqApproved, 3, 1275))
	j.says("not there yet", next(), "")
	j.away = true
	for range 400 { // longer than it would be looked for
		now = now.Add(time.Hour)
		if got, err := j.look(now); err == nil || len(got.One)+len(got.Lists) != 0 {
			t.Fatalf("Jellyfin away: %v, %v", got, err)
		}
	}
	if w := loadReady(h.root).Wait[fargo.key()]; w == nil || w.Looks != 1 {
		t.Errorf("counted while it was away: %+v", w)
	}
	j.away, j.films[275] = false, true
	h.down["seerr"] = true
	j.says("Seerr away", next(), "")
	h.down["seerr"] = false
	j.says("both back", next(), "Named 275 (1996)")
}

// One Jellyfin never lists is looked for ever less often, and given up after a week.
func TestReadyGivesUpOnWhatJellyfinCannotMatch(t *testing.T) {
	h := newHome(t)
	j := newJelly(h)
	now := time.Now()
	j.says("the first look", now, "")
	h.ask("movie", 9, reqApproved, 3, 1009)
	now = now.Add(readyEvery)
	j.says("nothing yet", now, "")
	here(h.ask("movie", 275, reqApproved, 3, 1275))
	hour, day, week := 0, 0, 0
	for i := range 9 * 24 * 60 / 5 {
		now = now.Add(readyEvery)
		j.says("not matched", now, "")
		switch i {
		case 11:
			hour = j.asked
		case 24*12 - 1:
			day = j.asked
		case 8*24*12 - 1:
			week = j.asked
		}
	}
	if hour != 12 || day < 50 || day > 65 || week < 190 || week > 210 || j.asked != week {
		t.Errorf("asked %d times in an hour, %d in a day, %d in a week, %d in all", hour, day, week, j.asked)
	}
	j.films[275] = true
	j.says("too late", now.Add(readyEvery), "")
}

// With nothing on its way no app is asked, and one turned off and on again starts from what is here then.
func TestReadyAsksNothingWithNothingOnItsWay(t *testing.T) {
	h := newHome(t)
	j := newJelly(h)
	now := time.Now()
	j.says("the first look", now, "")
	h.down["seerr"] = false
	read := loadReady(h.root).Read
	j.says("nothing asked for", now.Add(time.Hour), "")
	if got := loadReady(h.root).Read; !got.Equal(read) || j.asked != 0 {
		t.Errorf("Seerr was read at %s, Jellyfin asked %d times", got, j.asked)
	}
	for range 2 { // there is nothing to forget the second time
		if err := ForgetReady(h.root); err != nil {
			t.Fatal(err)
		}
	}
	here(h.ask("movie", 275, reqApproved, 3, 1275))
	j.films[275] = true
	j.says("on again", now.Add(2*time.Hour), "")
	j.says("and later", now.Add(3*time.Hour), "")
}

// With the Requests page open, the page is the first to see that it arrived: it is told of all the same.
func TestReadyThoughThePageSawItFirst(t *testing.T) {
	h := newHome(t)
	j := newJelly(h)
	now := time.Now()
	j.says("the first look", now, "")
	here(h.ask("movie", 275, reqApproved, 3, 1275))
	h.want(fargo.key() + " " + Arrived)
	j.films[275] = true
	j.says("told", now.Add(readyEvery), "Named 275 (1996)")
}

// One that is ready before anything knows its name is told of once it has one; taken back meanwhile, never.
func TestReadyWaitsForItsName(t *testing.T) {
	h := newHome(t)
	j := newJelly(h)
	now := time.Now()
	next := func() time.Time { now = now.Add(readyEvery); return now }
	j.says("the first look", now, "")
	for _, id := range []int{9, 275} { // the newest is first on Seerr's list
		h.ask("movie", id, reqApproved, 3, id+1000)
		if err := update(h.root, func(k *kept) {
			k.Nameless[Title{Kind: Film, ID: id}.key()] = nameless{Tries: 1, Next: time.Now().Add(time.Hour)}
		}); err != nil {
			t.Fatal(err)
		}
	}
	j.says("on their way", next(), "")
	for i, id := range []int{275, 9} {
		here(h.reqs[i]["media"].(map[string]any)) // 275, then 9
		j.films[id] = true
	}
	j.says("ready, with no name", next(), "")
	h.reqs = h.reqs[:1] // 9 is taken back
	j.says("still none", next(), "")
	if err := update(h.root, func(k *kept) { k.Nameless = map[string]nameless{} }); err != nil {
		t.Fatal(err)
	}
	j.says("named", next(), "Named 275 (1996)")
	j.says("once", next(), "")
}
