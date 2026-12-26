package wiring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// bestHomelab is Radarr missing film 7, Sonarr missing three episodes of
// season 2 of show 3, and what each was told.
type bestHomelab struct {
	w        *Wirer
	films    string
	episodes string          // missing
	files    string          // the show's
	known    string          // its episodes
	refuse   int             // what a grab answers; 0 takes it
	refused  map[string]bool // the releases it answers that for; nil is all
	tv       string          // Sonarr's releases, in place of its one
	shows    string
	health   string
	noClient bool
	told     []string
}

func bestRelease(n, quality string, res int, covers string) string {
	return fmt.Sprintf(`{"guid":"g%s","indexerId":4,"protocol":"torrent","title":"r%s","infoHash":"%s","size":9,"quality":{"quality":{"name":"%s","resolution":%d}},"rejections":["%s is not wanted in profile"],%s}`, n, n, strings.Repeat(n, 40), quality, res, quality, covers)
}

func newBestHomelab(t *testing.T) *bestHomelab {
	t.Helper()
	b := &bestHomelab{files: "[]", known: "[]", health: "[]", shows: `[{"id":3,"path":"/tv/Show"}]`,
		films:    `[{"id":7,"monitored":true,"hasFile":false,"isAvailable":true},{"id":8,"monitored":true,"hasFile":true,"isAvailable":true},{"id":9,"monitored":false,"isAvailable":true},{"id":10,"monitored":true,"isAvailable":false}]`,
		episodes: `{"totalRecords":3,"records":[{"id":21,"seriesId":3,"seasonNumber":2},{"id":22,"seriesId":3,"seasonNumber":2},{"id":23,"seriesId":3,"seasonNumber":2}]}`,
	}
	app := func(name string) App {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch p := strings.TrimPrefix(r.URL.Path, "/api/v3/"); {
			case p == "movie":
				w.Write([]byte(b.films))
			case p == "movie/7" || p == "series/3":
				w.Write([]byte(`{"path":"/movies/Film (2002)"}`))
			case p == "series":
				w.Write([]byte(b.shows))
			case p == "health":
				w.Write([]byte(b.health))
			case p == "episodefile":
				w.Write([]byte(b.files))
			case p == "episode":
				w.Write([]byte(b.known))
			case p == "wanted/missing":
				w.Write([]byte(b.episodes))
			case p == "downloadclient":
				if b.noClient {
					w.Write([]byte(`[{"id":1,"enable":true,"implementation":"QBittorrent","fields":[{"name":"host","value":"gluetun"}]}]`))
					return
				}
				w.Write([]byte(`[{"id":1,"enable":true,"implementation":"QBittorrent","fields":[{"name":"host","value":"gluetun"}]},{"id":5,"enable":true,"implementation":"QBittorrent","fields":[{"name":"host","value":"decypharr"}]}]`))
			case p == "release" && r.Method == http.MethodGet && name == "radarr":
				b.told = append(b.told, "search "+r.URL.RawQuery)
				fmt.Fprintf(w, "[%s,%s]", bestRelease("1", "WEBDL-1080p", 1080, `"mappedMovieId":7`), bestRelease("2", "Remux-2160p", 2160, `"mappedMovieId":7`))
			case p == "release" && r.Method == http.MethodGet:
				b.told = append(b.told, "search "+r.URL.RawQuery)
				if b.tv != "" {
					w.Write([]byte(b.tv))
					return
				}
				fmt.Fprintf(w, "[%s]", bestRelease("3", "WEBDL-1080p", 1080, `"mappedEpisodeInfo":[{"id":21},{"id":22},{"id":23}]`))
			case p == "release" || p == "command":
				var body map[string]any
				json.NewDecoder(r.Body).Decode(&body)
				data, _ := json.Marshal(body)
				b.told = append(b.told, p+" "+string(data))
				if g, _ := body["guid"].(string); p == "release" && b.refuse != 0 && (b.refused == nil || b.refused[g]) {
					w.WriteHeader(b.refuse)
				}
				w.Write([]byte(`{}`))
			case p == "system/status":
				w.Write([]byte(`{}`))
			default:
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(srv.Close)
		return App{ID: name, Name: name, URL: srv.URL, ConfigDir: configDir(t, name+"key")}
	}
	b.w = &Wirer{Apps: map[string]App{"radarr": app("radarr"), "sonarr": app("sonarr"), "decypharr": {ID: "decypharr"}}, Wait: time.Second}
	return b
}

func (b *bestHomelab) round(t *testing.T, best *Best, at time.Time, ready ...string) (BestReport, error) {
	t.Helper()
	b.told = nil
	return b.w.BestLinks(context.Background(), best, func(_ context.Context, asked []string) (map[string]bool, error) {
		have := map[string]bool{}
		for _, n := range ready {
			if h := strings.Repeat(n, 40); slices.Contains(asked, h) {
				have[h] = true
			}
		}
		return have, nil
	}, 2160, at)
}

func on() *Best {
	b := LoadBest("nowhere")
	b.On = true
	return &b
}

// What's requested gets the best TorBox has, sent to Decypharr by its
// number and never left to the app to choose where: a Remux is only a link.
func TestBestLinksSendsTheBestToDecypharr(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	r, err := h.round(t, b, now, "1", "2", "3")
	if err != nil || r.Wanted != 2 || r.Looked != 2 || len(r.Sent) != 2 {
		t.Fatalf("%+v, %v", r, err)
	}
	want := []string{"search movieId=7", `release {"downloadClientId":5,"guid":"g2","indexerId":4}`, "search seriesId=3&seasonNumber=2", `release {"downloadClientId":5,"guid":"g3","indexerId":4}`}
	if !slices.Equal(h.told, want) {
		t.Fatalf("told %q", h.told)
	}
	// While it is filed, nothing more is sent.
	if r, _ := h.round(t, b, now.Add(9*time.Minute), "1", "2", "3"); r.Looked != 0 || len(h.told) != 0 {
		t.Fatalf("looked again: %+v %q", r, h.told)
	}
	// Still missing after: that release is no good, and the next best is sent.
	h.episodes = `{}`
	if _, err := h.round(t, b, now.Add(11*time.Minute), "1", "2"); err != nil || !slices.Contains(h.told, `release {"downloadClientId":5,"guid":"g1","indexerId":4}`) {
		t.Fatalf("told %q, %v", h.told, err)
	}
	// There at last: forgotten.
	h.films = `[]`
	if r, err := h.round(t, b, now.Add(time.Hour)); err != nil || r.Wanted != 0 || len(b.Titles) != 0 {
		t.Fatalf("%+v %+v, %v", r, b.Titles, err)
	}
}

// With nothing ready it looks again, less often each time, and the app
// searches its own way now and then.
func TestBestLinksWithNothingReady(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.films = `[]`
	if _, err := h.round(t, b, now); err != nil || len(h.told) != 1 {
		t.Fatalf("first: %q, %v", h.told, err)
	}
	if r, _ := h.round(t, b, now.Add(30*time.Second)); r.Looked != 0 {
		t.Fatal("looked again within the minute")
	}
	if _, err := h.round(t, b, now.Add(time.Minute)); err != nil || len(h.told) != 2 || h.told[1] != `command {"episodeIds":[21,22,23],"name":"EpisodeSearch"}` {
		t.Fatalf("second: %q, %v", h.told, err)
	}
	if r, _ := h.round(t, b, now.Add(2*time.Minute)); r.Looked != 0 {
		t.Fatal("the wait didn't grow")
	}
}

func TestBestLinksHoldsBack(t *testing.T) {
	now := time.Now()
	h := newBestHomelab(t)
	if r, err := h.round(t, &Best{}, now, "2"); err != nil || r.Wanted != 0 || len(h.told) != 0 {
		t.Fatalf("off: %+v %q, %v", r, h.told, err)
	}
	h.noClient = true
	if r, err := h.round(t, on(), now, "2"); err != nil || r.Looked != 0 || len(h.told) != 0 {
		t.Fatalf("without Decypharr as a client: %+v %q, %v", r, h.told, err)
	}
	h.noClient = false
	full := on()
	for range bestAnHour {
		full.Sent = append(full.Sent, now.Add(-time.Minute))
	}
	if r, _ := h.round(t, full, now, "2"); r.Later != 2 || len(h.told) != 0 {
		t.Fatalf("a full hour: %+v %q", r, h.told)
	}
	if r, _ := h.round(t, full, now.Add(time.Hour), "2"); r.Looked != 2 {
		t.Fatalf("an hour on: %+v", r)
	}
	// The app turns the release down: never that one again. Decypharr out: the round ends, and it isn't blamed.
	b := on()
	h.refuse = 400
	if _, err := h.round(t, b, now, "2"); err != nil || b.Bad[strings.Repeat("2", 40)].IsZero() {
		t.Fatalf("turned down: %v %v", b.Bad, err)
	}
	b = on()
	h.refuse = 500
	if _, err := h.round(t, b, now, "2"); err == nil || len(b.Bad) != 0 || b.Titles["film-7"].Looks != 1 {
		t.Fatalf("Decypharr out: %v %+v", err, b)
	}
	b = on()
	_, err := h.w.BestLinks(context.Background(), b, func(context.Context, []string) (map[string]bool, error) {
		return nil, errors.New("TorBox isn't answering")
	}, 2160, now)
	if err == nil || b.Titles["film-7"].Next.IsZero() {
		t.Fatalf("TorBox out: %v %+v", err, b.Titles)
	}
}

func TestBestIsKept(t *testing.T) {
	p := BestPath(t.TempDir())
	b := *on()
	b.Bad["x"] = time.Now().Add(-8 * 24 * time.Hour)
	if err := SaveBest(p, b); err != nil {
		t.Fatal(err)
	}
	got := LoadBest(p)
	if !got.On || len(got.Bad) != 1 {
		t.Fatalf("%+v", got)
	}
	if got.tidy(nil, time.Now()); len(got.Bad) != 0 {
		t.Error("a week-old bad release was kept")
	}
}

func TestFollowed(t *testing.T) {
	f := LoadFiled("nowhere")
	sent := []SentLink{{"radarr", 7, "ab"}, {"sonarr", 3, "cd"}}
	f.Done["AB"] = time.Now()
	if f.Followed(sent) {
		t.Error("one was never asked about")
	}
	f.Tries["CD"] = FileTry{Count: 1}
	if !f.Followed(sent) {
		t.Error("both were")
	}
}

// Seerr leaves the search to the homelab, and gets it back; its 4K server
// and its other settings stay as they are.
func TestSeerrWaits(t *testing.T) {
	servers := map[string][]map[string]any{
		"radarr": {{"id": 0.0, "name": "Radarr", "is4k": false, "preventSearch": false}, {"id": 1.0, "is4k": true, "preventSearch": false}},
		"sonarr": {{"id": 0.0, "name": "Sonarr", "is4k": false}},
	}
	puts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/settings/"), "/")
		if r.Method == http.MethodPut {
			puts++
			var s map[string]any
			json.NewDecoder(r.Body).Decode(&s)
			if _, ok := s["id"]; ok || parts[1] != "0" {
				t.Errorf("sent %v to %v", s, parts)
			}
			s["id"] = 0.0
			servers[parts[0]][0] = s
			return
		}
		json.NewEncoder(w).Encode(servers[parts[0]])
	}))
	defer srv.Close()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"main":{"apiKey":"k"},"public":{"initialized":true}}`), 0o600)
	w := &Wirer{Apps: map[string]App{"seerr": {ID: "seerr", Name: "Seerr", URL: srv.URL, ConfigDir: dir}}}
	var b Best
	for _, c := range []struct {
		wait bool
		puts int
	}{{false, 0}, {true, 2}, {true, 2}, {false, 4}, {false, 4}} {
		if err := w.SeerrWaits(context.Background(), &b, c.wait); err != nil || puts != c.puts || b.Seerr != c.wait {
			t.Fatalf("wait %v: %d changes, kept %v, %v", c.wait, puts, b.Seerr, err)
		}
		if s := servers["radarr"][0]; s["preventSearch"] != c.wait || s["name"] != "Radarr" || servers["radarr"][1]["preventSearch"] != false {
			t.Fatalf("wait %v left %v", c.wait, servers)
		}
	}
	// Seerr stopped: what's to undo is kept. Its own setting, on before
	// Best versions was, is left on after it.
	b.Seerr = true
	if err := (&Wirer{}).SeerrWaits(context.Background(), &b, false); err != nil || !b.Seerr {
		t.Errorf("no Seerr: kept %v, %v", b.Seerr, err)
	}
	b.Seerr = false
	servers["radarr"][0]["preventSearch"], servers["sonarr"][0]["preventSearch"] = true, true
	for _, wait := range []bool{true, false} {
		if err := w.SeerrWaits(context.Background(), &b, wait); err != nil || puts != 4 || b.Seerr {
			t.Errorf("the owner's own setting: wait %v, %d changes, kept %v, %v", wait, puts, b.Seerr, err)
		}
	}
}

// What was sent is said to have arrived once it's filed, once, with its
// name; a record from before names were kept is never shown nameless.
func TestBestArrivedAndStatus(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.films = `[{"id":7,"title":"Film","monitored":true,"hasFile":false,"isAvailable":true}]`
	h.episodes = `{"totalRecords":2,"records":[{"id":21,"seriesId":3,"seasonNumber":0,"series":{"title":"Show"}},{"id":31,"seriesId":4,"seasonNumber":1,"series":{"title":"Another"}}]}`
	b.Titles["season-9-9"] = BestTry{}
	r, err := h.round(t, b, now, "2")
	if err != nil || len(r.Sent) != 1 {
		t.Fatalf("%+v, %v", r, err)
	}
	b.Titles["film-99"] = BestTry{Next: now}
	d := b.Status(true)
	if !d.On || !d.Status.Key || len(d.Status.Done) != 0 || len(d.Status.Waiting) != 3 {
		t.Fatalf("%+v", d.Status)
	}
	film, another, show := d.Status.Waiting[0], d.Status.Waiting[1], d.Status.Waiting[2]
	if film.Name != "Film" || !film.Coming || film.Season != nil || another.Name != "Another" || another.Coming || show.Name != "Show" || show.Season == nil || *show.Season != 0 {
		t.Fatalf("%+v", d.Status.Waiting)
	}
	f := Filed{Done: map[string]time.Time{}}
	if b.Arrived(f) {
		t.Fatal("arrived before it was filed")
	}
	f.Done[strings.ToUpper(r.Sent[0].Hash)] = now.Add(time.Minute)
	if !b.Arrived(f) || b.Arrived(f) || len(b.Done) != 1 {
		t.Fatalf("not said once: %+v", b.Done)
	}
	if x := b.Done[0]; x.App != "radarr" || x.Name != "Film" || x.Quality != "Remux-2160p" || x.Better || x.Season != nil {
		t.Errorf("%+v", x)
	}
	// The newest first, and only so many.
	for i := range 2 * bestDone {
		hash := fmt.Sprint(i)
		b.Swaps[hash] = Swap{App: "sonarr", Name: "Show", Better: true, Season: i, At: now}
		f.Done[hash] = now.Add(time.Duration(i+2) * time.Minute)
	}
	if b.Arrived(f); len(b.Done) != bestDone || *b.Done[0].Season != 2*bestDone-1 || !b.Done[0].Better {
		t.Errorf("kept %d, first %+v", len(b.Done), b.Done[0])
	}
}

// A release that never came isn't blamed for it while nothing comes at all:
// the same best one is sent again, never a worse one. Once others come and
// it alone doesn't, another is taken; so is one that came and wasn't it.
func TestBestLinksNeverSettlesForWorseWhenNothingComes(t *testing.T) {
	const best, next = `release {"downloadClientId":5,"guid":"g2","indexerId":4}`, `release {"downloadClientId":5,"guid":"g1","indexerId":4}`
	h, b, at := newBestHomelab(t), on(), time.Now()
	h.episodes = `{}`
	f := LoadFiled("nowhere")
	h.w.Filed = &f
	for i := range 6 {
		if _, err := h.round(t, b, at, "1", "2"); err != nil || !slices.Contains(h.told, best) || slices.Contains(h.told, next) || len(b.Bad) != 0 {
			t.Fatalf("look %d: told %q, bad %v, %v", i+1, h.told, b.Bad, err)
		}
		at = at.Add(bestFiling + time.Second)
		if i >= neverMax { // less often, while nothing comes
			if r, _ := h.round(t, b, at, "1", "2"); r.Looked != 0 {
				t.Fatalf("look %d: again after ten minutes", i+1)
			}
			at = at.Add(20 * time.Minute)
		}
	}
	f.Done["ANOTHER"] = at
	if _, err := h.round(t, b, at, "1", "2"); err != nil || !slices.Contains(h.told, next) {
		t.Fatalf("others come: told %q, %v", h.told, err)
	}
	f.Tries[strings.Repeat("1", 40)] = FileTry{Count: 1, Last: at}
	if _, err := h.round(t, b, at.Add(bestFiling+time.Second), "1", "2"); err != nil || b.Bad[strings.Repeat("1", 40)].IsZero() {
		t.Fatalf("it came, and wasn't it: bad %v, %v", b.Bad, err)
	}
}

// What was set aside before the homelab could see what came is free again,
// once; what the library is, and what is on, stays.
func TestBestForgetsWhatWasSetAsideWrongly(t *testing.T) {
	p, now := BestPath(t.TempDir()), time.Now()
	old := Best{On: true, Seerr: true, Bad: map[string]time.Time{"x": now}, Titles: map[string]BestTry{"film-7": {Looks: 6, Next: now.Add(time.Hour)}},
		Looked: map[string]Look{"film-1": {At: now, Sent: true}, "film-2": {At: now, Misses: 2}, "film-3": {At: now}}, Done: []BestDone{{Name: "Film"}}}
	if err := SaveBest(p, old); err != nil {
		t.Fatal(err)
	}
	b := LoadBest(p)
	if !b.On || !b.Seerr || len(b.Bad)+len(b.Titles) != 0 || len(b.Looked) != 1 || b.Looked["film-3"].At.IsZero() || len(b.Done) != 1 {
		t.Fatalf("%+v", b)
	}
	b.Bad["y"] = now
	if err := SaveBest(p, b); err != nil {
		t.Fatal(err)
	}
	if b = LoadBest(p); len(b.Bad) != 1 {
		t.Fatalf("forgotten twice: %+v", b)
	}
}
