package requests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// cal is Sonarr 4's and Radarr 6's calendars, each with its key.
type cal struct {
	mu     sync.Mutex
	code   int
	asked  []string
	sonarr []map[string]any
	radarr []map[string]any
}

func (c *cal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id, p, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	c.asked = append(c.asked, id)
	q := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, q.Get("start"))
	to, err2 := time.Parse(time.RFC3339, q.Get("end"))
	switch {
	case r.Header.Get("X-Api-Key") != id+"-key":
		w.WriteHeader(http.StatusUnauthorized)
	case c.code != 0:
		w.WriteHeader(c.code)
	case p != "api/v3/calendar" || err1 != nil || err2 != nil || to.Sub(from) < 15*24*time.Hour || q.Get("unmonitored") != "false" || id == "sonarr" && q.Get("includeSeries") != "true":
		http.Error(w, r.URL.String(), http.StatusBadRequest)
	case id == "sonarr":
		_ = json.NewEncoder(w).Encode(c.sonarr)
	default:
		_ = json.NewEncoder(w).Encode(c.radarr)
	}
}

func (c *cal) calls() (out string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out = strings.Join(c.asked, " ")
	c.asked = nil
	return
}

func newCal(t *testing.T) (root string, c *cal, a *apps) {
	t.Helper()
	root, c = t.TempDir(), &cal{}
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	Wait()
	a = &apps{trouble: SeerrMissing, sonarr: app{srv.URL + "/sonarr", "sonarr-key"}, radarr: app{srv.URL + "/radarr", "radarr-key"}}
	was := findApps
	t.Cleanup(func() { Wait(); findApps = was })
	findApps = func(context.Context, string) apps { return *a }
	return
}

func zone(t *testing.T, root, tz string) *time.Location {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("TZ="+tz+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	at, err := time.LoadLocation(tz)
	if err != nil {
		t.Fatal(err)
	}
	if clock(root).String() != tz {
		t.Fatalf("the homelab's clock is %v", clock(root))
	}
	return at
}

func episode(show int, name string, season, n int, at time.Time, more ...any) map[string]any {
	e := map[string]any{"seriesId": show, "seasonNumber": season, "episodeNumber": n, "title": "TBA", "airDateUtc": at.UTC(), "hasFile": false, "monitored": true, "series": map[string]any{"title": name, "overview": "long"}}
	for i := 0; i < len(more); i += 2 {
		e[more[i].(string)] = more[i+1]
	}
	return e
}

func said(list []Upcoming) string {
	b, _ := json.Marshal(list)
	return string(b)
}

// By the homelab's clock: an evening's episode is on that evening's day, and a film on its own day, which TMDB writes as
// midnight UTC. What is here, unmonitored, aired or past the two weeks doesn't show; a day's episodes are one.
func TestUpcomingByTheHomelabsClock(t *testing.T) {
	root, c, _ := newCal(t)
	la := zone(t, root, "America/Los_Angeles")
	now := time.Date(2027, 1, 5, 12, 0, 0, 0, la)
	evening := time.Date(2027, 1, 7, 20, 30, 0, 0, la) // Jan 8, 04:30 UTC
	c.sonarr = []map[string]any{
		episode(4, "Severance", 3, 2, evening),
		episode(5, "Slow Horses", 6, 3, time.Date(2027, 1, 6, 0, 0, 0, 0, la)),
		episode(5, "Slow Horses", 6, 1, time.Date(2027, 1, 6, 0, 0, 0, 0, la)),
		episode(6, "Here", 1, 1, evening, "hasFile", true),
		episode(7, "Not followed", 1, 1, evening, "monitored", false),
		episode(8, "This morning", 1, 1, now.Add(-time.Hour)),
		episode(9, "Too far", 1, 1, now.AddDate(0, 0, upcomingDays)),
		{"seriesId": 10, "seasonNumber": 1, "episodeNumber": 1, "monitored": true, "series": map[string]any{"title": "No date"}},
	}
	film := func(id int, name, digital, physical string, more ...any) map[string]any {
		m := map[string]any{"id": id, "tmdbId": id + 100, "title": name, "monitored": true, "hasFile": false, "inCinemas": "2027-01-06T00:00:00Z",
			"images": []map[string]any{{"coverType": "poster", "remoteUrl": "https://image.tmdb.org/t/p/original/abc.jpg"}}}
		if digital != "" {
			m["digitalRelease"] = digital + "T00:00:00Z"
		}
		if physical != "" {
			m["physicalRelease"] = physical + "T00:00:00Z"
		}
		for i := 0; i < len(more); i += 2 {
			m[more[i].(string)] = more[i+1]
		}
		return m
	}
	c.radarr = []map[string]any{
		film(1, "Dune", "2027-01-09", "2027-02-01"), film(2, "Today", "2027-01-05", ""), film(3, "Disc first", "2027-01-20", "2027-01-08"),
		film(4, "Out already", "2026-12-01", "2027-01-08"), film(5, "Cinema only", "", ""), film(6, "Here", "2027-01-09", "", "hasFile", true),
		film(7, "Has a row", "2027-01-09", ""),
	}
	followUpcoming(root, now)
	Wait()
	k := kept{Seen: []seen{{Kind: Show, ID: 70, Arr: 4}}, Titles: map[string]Title{"tv-70": {Poster: "/sev.jpg"}}}
	got := said(upcoming(loadCalendars(root), k, []Row{{Title: Title{Kind: Film, ID: 107}}, {Title: Title{Kind: Show, ID: 70}}}, now, la))
	want := `[{"kind":"movies","id":2,"title":"Today","poster":"/abc.jpg","day":"2027-01-05"},` +
		`{"kind":"tv","id":5,"title":"Slow Horses","day":"2027-01-06","time":"00:00","season":6,"episode":1,"episodes":2},` +
		`{"kind":"tv","id":4,"title":"Severance","poster":"/sev.jpg","day":"2027-01-07","time":"20:30","season":3,"episode":2,"episodes":1},` +
		`{"kind":"movies","id":3,"title":"Disc first","poster":"/abc.jpg","day":"2027-01-08"},` +
		`{"kind":"movies","id":1,"title":"Dune","poster":"/abc.jpg","day":"2027-01-09"}]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// What is kept goes as its time comes, without anyone being asked.
	if got := said(upcoming(loadCalendars(root), kept{}, nil, evening, la)); strings.Contains(got, "Severance") || strings.Contains(got, "Slow") || strings.Contains(got, `"Today"`) {
		t.Errorf("aired, and still to come: %s", got)
	}
}

// One that rests or doesn't answer keeps what it said, and isn't asked at every look; the other goes on. One that isn't
// in the homelab any more has nothing. An hour passes before one is asked again.
func TestUpcomingWhileAnAppRests(t *testing.T) {
	root, c, a := newCal(t)
	now := time.Now()
	c.sonarr = []map[string]any{episode(4, "Severance", 3, 2, now.Add(30*time.Hour))}
	c.radarr = []map[string]any{{"id": 1, "tmdbId": 2, "title": "Dune", "monitored": true, "digitalRelease": now.UTC().AddDate(0, 0, 3).Format(time.DateOnly) + "T00:00:00Z"}}
	look := func(after time.Duration) (titles, calls string) {
		t.Helper()
		now = now.Add(after)
		followUpcoming(root, now)
		Wait()
		for _, u := range upcoming(loadCalendars(root), kept{}, nil, time.Now(), time.UTC) {
			titles += u.Title + " "
		}
		return titles, c.calls()
	}
	check := func(what string, after time.Duration, titles, calls string) {
		t.Helper()
		if gt, gc := look(after); gt != titles || gc != calls {
			t.Errorf("%s: %q, asked %q; want %q, %q", what, gt, gc, titles, calls)
		}
	}
	check("both", 0, "Severance Dune ", "sonarr radarr")
	check("a minute on", time.Minute, "Severance Dune ", "")
	rests := a.sonarr
	a.sonarr = app{}
	check("Sonarr rests", time.Hour, "Severance Dune ", "radarr")
	a.sonarr = rests
	check("back at once", time.Minute, "Severance Dune ", "")
	check("back a while on", upcomingAgain, "Severance Dune ", "sonarr")
	c.code = http.StatusInternalServerError
	check("neither answers", 2*time.Hour, "Severance Dune ", "sonarr radarr")
	c.code = 0
	radarr := a.radarr
	a.radarr, a.noRadarr = app{}, true
	check("Radarr removed", 10*time.Minute, "Severance ", "sonarr")
	a.radarr, a.noRadarr, a.sonarr, a.noSonarr = radarr, false, app{}, true
	check("Radarr back, Sonarr removed", 2*time.Hour, "Dune ", "radarr")
	a.radarr, a.noRadarr = app{}, true
	check("neither in the homelab", 2*time.Hour, "", "")
	if b, _ := json.Marshal(Kept(root)); strings.Contains(string(b), "upcoming") {
		t.Errorf("with neither, the page still has: %s", b)
	}
}

// The page has them, and a newer version when they change; with none it says nothing of them.
func TestThePageHasWhatIsComingUp(t *testing.T) {
	root, c, _ := newCal(t)
	first := Read(t.Context(), root, "")
	Wait()
	if b, _ := json.Marshal(first); strings.Contains(string(b), "upcoming") {
		t.Errorf("with none: %s", b)
	}
	if err := os.Remove(upcomingPath(root)); err != nil {
		t.Fatal(err)
	}
	c.sonarr = []map[string]any{episode(4, "Severance", 3, 2, time.Now().Add(30*time.Hour))}
	Read(t.Context(), root, "")
	Wait()
	if l := Read(t.Context(), root, first.Version); l.Same || len(l.Upcoming) != 1 || l.Upcoming[0].Title != "Severance" {
		t.Errorf("%+v", l)
	}
	if fi, err := os.Stat(upcomingPath(root)); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) { // Windows has no such bits
		t.Errorf("%v, %v", fi, err)
	}
}
