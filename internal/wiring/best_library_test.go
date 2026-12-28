package wiring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	webFilm   = `[{"id":7,"monitored":true,"hasFile":true,"isAvailable":true,"movieFile":{"id":70,"path":"/movies/Film/Film.strm","quality":{"quality":{"name":"WEBDL-1080p","resolution":1080}}}}]`
	driveFilm = `[{"id":7,"monitored":true,"hasFile":true,"isAvailable":true,"movieFile":{"id":70,"path":"/movies/Film/Film.mkv","quality":{"quality":{"name":"WEBDL-720p","resolution":720}}}}]`
	remuxFilm = `[{"id":7,"monitored":true,"hasFile":true,"isAvailable":true,"movieFile":{"id":70,"path":"/movies/Film/Film.strm","quality":{"quality":{"name":"Remux-2160p","resolution":2160}}}}]`
)

func grabs(told []string) (out []string) {
	for _, x := range told {
		if strings.HasPrefix(x, "release ") {
			out = append(out, x)
		}
	}
	return
}

// A film that plays as a link gets something better, once a month at most;
// one on the drive, and one already the best, are never looked at.
func TestLibraryFilmBettered(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.episodes = `{}`
	for name, films := range map[string]string{"on the drive": driveFilm, "already the best": remuxFilm} {
		h.films = films
		if r, err := h.round(t, on(), now, "1", "2"); err != nil || r.Bettered != 0 || len(h.told) != 0 {
			t.Fatalf("%s: %+v %q, %v", name, r, h.told, err)
		}
	}
	h.films = webFilm
	r, err := h.round(t, b, now, "1", "2")
	if err != nil || r.Bettered != 1 || len(r.Sent) != 1 || len(grabs(h.told)) != 1 || !strings.Contains(grabs(h.told)[0], `"g2"`) {
		t.Fatalf("%+v %q, %v", r, h.told, err)
	}
	if s := b.Swaps[r.Sent[0].Hash]; s.ID != 7 || !strings.Contains(string(s.Quality), "Remux-2160p") {
		t.Errorf("what it's for: %+v", s)
	}
	h.films = remuxFilm // it arrived
	if r, _ := h.round(t, b, now.Add(29*24*time.Hour), "1", "2"); r.Bettered != 0 {
		t.Error("looked again within the month")
	}
	// Only the same quality is ready: nothing is sent, nor looked for within the month.
	h.films, b = webFilm, on()
	if r, _ := h.round(t, b, now, "1"); r.Bettered != 1 || len(r.Sent) != 0 {
		t.Errorf("swapped for no better: %+v", r)
	}
	if r, _ := h.round(t, b, now.Add(29*24*time.Hour), "1", "2"); r.Bettered != 0 {
		t.Error("looked again within the month")
	}
	// Requests keep their share of the hour.
	full := on()
	for range betterAnHour {
		full.Sent = append(full.Sent, now)
	}
	if r, _ := h.round(t, full, now, "2"); r.Bettered != 0 {
		t.Error("the library took the requests' share")
	}
}

// A better release that never arrives doesn't leave the film as it was for a
// month: another is sent in its place, and after three in a row it waits a
// week.
func TestLibraryNoticesWhatNeverArrived(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.episodes = `{}`
	h.films = strings.NewReplacer("WEBDL-1080p", "HDTV-720p", "1080", "720").Replace(webFilm)
	if r, _ := h.round(t, b, now, "1", "2"); len(r.Sent) != 1 || !strings.HasPrefix(r.Sent[0].Hash, "2") {
		t.Fatalf("first: %+v", r)
	}
	if r, _ := h.round(t, b, now.Add(time.Hour), "1", "2"); r.Bettered != 0 {
		t.Fatal("given up on while it could still arrive")
	}
	at := now.Add(arriveIn)
	if r, _ := h.round(t, b, at, "1", "2"); len(r.Sent) != 1 || !strings.HasPrefix(r.Sent[0].Hash, "1") || b.Looked["film-7"].Misses != 1 {
		t.Fatalf("the next best wasn't sent: %+v %+v", r, b.Looked)
	}
	// That one is there: a week later the better one, no longer set aside, is tried again.
	h.films = webFilm
	if r, _ := h.round(t, b, at.Add(6*24*time.Hour), "1", "2"); r.Bettered != 0 {
		t.Fatal("looked again within the week")
	}
	if r, _ := h.round(t, b, at.Add(afterAMiss+time.Minute), "1", "2"); len(r.Sent) != 1 || !strings.HasPrefix(r.Sent[0].Hash, "2") || b.Looked["film-7"].Misses != 0 {
		t.Fatalf("a week later: %+v %+v", r, b.Looked)
	}
	// Three in a row that didn't arrive: no more for a week.
	last := Look{At: now, Sent: true, Misses: missesMax, Picks: []LookPick{{strings.Repeat("4", 40), 90, []int{7}}}}
	b = on()
	b.Looked["film-7"] = last
	if r, _ := h.round(t, b, now.Add(24*time.Hour), "2"); r.Bettered != 0 {
		t.Fatal("sent over and over")
	}
	if r, _ := h.round(t, b, now.Add(afterAMiss), "2"); len(r.Sent) != 1 {
		t.Fatalf("never again: %+v", r)
	}
	// Sent before what was sent was kept: looked at again too.
	b = on()
	b.Looked["film-7"] = Look{At: now.Add(-3 * time.Hour), Sent: true}
	if r, _ := h.round(t, b, now, "2"); len(r.Sent) != 1 {
		t.Fatalf("an older record: %+v", r)
	}
}

// Of a season, only the episodes that didn't get theirs count as missed.
func TestLibraryNoticesAnEpisodeThatNeverArrived(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.films, h.episodes = `[]`, `{}`
	h.known = `[{"id":21,"episodeFileId":1,"seasonNumber":2},{"id":22,"episodeFileId":2,"seasonNumber":2}]`
	h.files = `[{"id":1,"path":"/tv/Show/a.strm","quality":{"quality":{"name":"WEBDL-1080p","resolution":1080}}},{"id":2,"path":"/tv/Show/b.strm","quality":{"quality":{"name":"HDTV-720p","resolution":720}}}]`
	hash := strings.Repeat("4", 40)
	b.Looked["season-3-2"] = Look{At: now.Add(-arriveIn), Sent: true, Picks: []LookPick{{hash, 42, []int{21, 22}}}}
	r, err := h.round(t, b, now, "3")
	if err != nil || len(r.Sent) != 1 || !slices.Equal(b.Swaps[r.Sent[0].Hash].IDs, []int{22}) || b.Bad[hash].IsZero() {
		t.Fatalf("%+v %+v %+v, %v", r, b.Swaps, b.Bad, err)
	}
}

// A link TorBox dropped is renewed even by one no better; with none ready
// it stays as it is, and is looked for again the next day.
func TestLibraryRenewsADroppedLink(t *testing.T) {
	h, now := newBestHomelab(t), time.Now()
	h.episodes, h.films = `{}`, webFilm
	b := on()
	b.Looked["film-7"] = Look{At: now.Add(-48 * time.Hour)}
	h.w.Gone, h.w.GoneAt = []string{"/movies/Film/Film.strm"}, now.Add(-time.Hour)
	if r, err := h.round(t, b, now); err != nil || r.Bettered != 1 || len(r.Sent) != 0 {
		t.Fatalf("none ready: %+v, %v", r, err)
	}
	if r, _ := h.round(t, b, now.Add(time.Hour), "1"); r.Bettered != 0 {
		t.Fatal("looked again within the day")
	}
	if r, _ := h.round(t, b, now.Add(25*time.Hour), "1"); len(r.Sent) != 1 {
		t.Fatalf("the same quality wasn't taken: %+v", r)
	}
	if r, _ := h.round(t, b, now.Add(72*time.Hour), "1"); r.Bettered != 0 {
		t.Fatal("renewed twice")
	}
}

// What nobody can play comes first: a show's dropped link before a film
// that could only be better, and the film after it.
func TestLibraryRenewsBeforeItBetters(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.films, h.episodes = webFilm, `{}`
	h.known = `[{"id":21,"episodeFileId":1,"seasonNumber":2},{"id":22,"episodeFileId":2,"seasonNumber":2}]`
	h.files = `[{"id":1,"path":"/tv/Show/a.strm","quality":{"quality":{"name":"Remux-2160p","resolution":2160}}},{"id":2,"path":"/tv/Show/b.strm","quality":{"quality":{"name":"HDTV-720p","resolution":720}}}]`
	h.w.Gone, h.w.GoneAt = []string{"/tv/Show/a.strm"}, now.Add(-time.Minute)
	r, err := h.round(t, b, now, "3")
	if err != nil || len(r.Sent) != 1 || !slices.Equal(b.Swaps[r.Sent[0].Hash].IDs, []int{21}) {
		t.Fatalf("first: %+v %+v, %v", r, b.Swaps, err)
	}
	if r, err := h.round(t, b, now.Add(time.Minute), "2"); err != nil || len(r.Sent) != 1 || b.Swaps[r.Sent[0].Hash].ID != 7 {
		t.Fatalf("then: %+v %+v, %v", r, b.Swaps, err)
	}
	// Dropped again at a later check: renewed again, at once.
	h.w.GoneAt = now.Add(time.Hour)
	if r, _ := h.round(t, b, now.Add(2*time.Hour), "3"); len(r.Sent) != 1 || !slices.Equal(b.Swaps[r.Sent[0].Hash].IDs, []int{21}) {
		t.Fatalf("dropped again: %+v %+v", r, b.Swaps)
	}
}

func TestLibraryLookThatFailedCountsForADay(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.episodes, h.films = `{}`, webFilm
	if _, err := h.w.BestLinks(context.Background(), b, func(context.Context, []string) (map[string]bool, error) {
		return nil, errors.New("TorBox isn't answering")
	}, 2160, now); err == nil {
		t.Fatal("no error")
	}
	if r, _ := h.round(t, b, now.Add(time.Hour), "2"); r.Bettered != 0 {
		t.Error("tried again at once")
	}
	if r, _ := h.round(t, b, now.Add(25*time.Hour), "2"); r.Bettered != 1 {
		t.Error("waited longer than a day")
	}
}

// Of a season, the episodes that are links are bettered; one on the drive isn't.
func TestLibrarySeasonBettered(t *testing.T) {
	h, b, now := newBestHomelab(t), on(), time.Now()
	h.films, h.episodes = `[]`, `{}`
	h.known = `[{"id":21,"episodeFileId":1,"seasonNumber":2},{"id":22,"episodeFileId":2,"seasonNumber":2},{"id":23,"episodeFileId":3,"seasonNumber":2},{"id":24,"episodeFileId":0,"seasonNumber":2}]`
	h.files = `[{"id":1,"path":"/tv/Show/a.strm","quality":{"quality":{"name":"HDTV-720p","resolution":720}}},{"id":2,"path":"/tv/Show/b.mkv","quality":{"quality":{"name":"HDTV-720p","resolution":720}}},{"id":3,"path":"/tv/Show/c.strm","quality":{"quality":{"name":"Remux-2160p","resolution":2160}}}]`
	r, err := h.round(t, b, now, "3")
	if err != nil || r.Bettered != 1 || len(r.Sent) != 1 || !slices.Equal(b.Swaps[r.Sent[0].Hash].IDs, []int{21}) {
		t.Fatalf("%+v %+v, %v", r, b.Swaps, err)
	}
	// Nothing else is due: the show isn't read again that day.
	if r, _ := h.round(t, b, now.Add(time.Minute), "3"); r.Bettered != 0 || b.Looked["show-3"].At.IsZero() {
		t.Errorf("%+v %+v", r, b.Looked)
	}
	// Its link dropped since: read at once.
	h.w.Gone, h.w.GoneAt = []string{"/tv/Show/c.strm"}, now.Add(2*time.Minute)
	if r, _ := h.round(t, b, now.Add(3*time.Minute), "3"); len(r.Sent) != 1 || !slices.Equal(b.Swaps[r.Sent[0].Hash].IDs, []int{23}) {
		t.Errorf("%+v %+v", r, b.Swaps)
	}
}

// seasonHomelab is Sonarr with show 3 and Decypharr with a finished pack of
// it, holding links by name.
func seasonHomelab(t *testing.T, items string, videos map[string][]byte) (*Wirer, *[]map[string]any, *string) {
	t.Helper()
	const folder = "/downloads/strm/Show.S02"
	var asked []map[string]any
	history := `[{"eventType":"downloadFolderImported","date":"2020-01-01T00:00:00Z","data":{"droppedPath":"` + folder + `/old.strm"}}]`
	sonarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/v3/") {
		case "history": // the pack was filed once before, for other episodes
			w.Write([]byte(`{"records":[{"eventType":"downloadFolderImported"}]}`))
		case "history/series":
			w.Write([]byte(history))
		case "series/3":
			w.Write([]byte(`{"id":3,"runtime":22}`))
		case "episodefile":
			w.Write([]byte(`[{"id":1,"path":"/tv/Show/1.strm"},{"id":2,"path":"/tv/Show/2.mkv"},{"id":3,"path":"/tv/Show/3-4.strm"}]`))
		case "episode":
			w.Write([]byte(`[{"id":21,"episodeFileId":1,"seasonNumber":2,"episodeNumber":1},{"id":22,"episodeFileId":2,"seasonNumber":2,"episodeNumber":2},{"id":23,"episodeFileId":3,"seasonNumber":2,"episodeNumber":3},{"id":24,"episodeFileId":3,"seasonNumber":2,"episodeNumber":4},{"id":25,"seasonNumber":2,"episodeNumber":5,"title":"A Title of Five","runtime":44}]`))
		case "manualimport":
			w.Write([]byte(items))
		case "command":
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			asked = append(asked, b)
			w.Write([]byte(`{}`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(sonarr.Close)
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/torrents" {
			w.Write([]byte(`{"total":1,"torrents":[{"info_hash":"` + filmHash + `","category":"sonarr","is_complete":true,"content_path":"/downloads/sonarr/Show.S02"}]}`))
			return
		}
		if v, ok := videos[strings.TrimPrefix(r.URL.Path, "/stream/"+filmHash+"/")]; ok {
			w.Write(v)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(dx.Close)
	return &Wirer{
		Apps: map[string]App{"sonarr": {ID: "sonarr", Name: "Sonarr", URL: sonarr.URL, ConfigDir: configDir(t, "skey")}, "decypharr": {ID: "decypharr", URL: dx.URL}},
		Env:  map[string]string{"DECYPHARR_API_TOKEN": "dtoken"}, Wait: time.Second,
		Swaps: map[string]Swap{filmHash: {ID: 3, Season: 2, IDs: []int{21, 22, 23, 24, 25}, At: time.Now(), Quality: json.RawMessage(`{"quality":{"name":"Bluray-1080p Remux","resolution":1080}}`)}},
		Links: func(_ context.Context, f string) (map[string]string, error) {
			at := map[string]string{}
			for _, n := range []string{"e1", "e2", "e3", "e4", "Show.S02E05", "clip"} {
				at[f+"/"+n+".strm"] = "https://links.example.org/stream/" + filmHash + "/" + n
			}
			return at, nil
		},
	}, &asked, &history
}

func item(name string, episodes string) string {
	return `{"path":"/downloads/strm/Show.S02/` + name + `.strm","series":{"id":3},"episodes":[` + episodes + `],"quality":{"quality":{"name":"WEBDL-1080p","resolution":1080}}}`
}

// Sonarr is given each episode sent for that plays whole: not a clip, not
// one over a file on the drive, and a file of two episodes only when both
// have another.
func TestFilesASeasonSentFor(t *testing.T) {
	items := func(xs ...string) string { return "[" + strings.Join(xs, ",") + "]" }
	whole := aVideo(22, 100)
	for name, c := range map[string]struct {
		items  string
		videos map[string][]byte
		want   []float64
	}{
		"each that plays, not on the drive": {items(item("e1", `{"id":21}`), item("e2", `{"id":22}`)), map[string][]byte{"e1": whole, "e2": whole}, []float64{21}},
		"a clip is left out":                {items(item("clip", `{"id":21}`)), map[string][]byte{"clip": aVideo(2, 100)}, nil},
		"a clip first, then the episode":    {items(item("clip", `{"id":21}`), item("e1", `{"id":21}`)), map[string][]byte{"clip": aVideo(2, 100), "e1": whole}, []float64{21}},
		"one that doesn't play":             {items(item("e1", `{"id":21}`)), nil, nil},
		"half of a file of two":             {items(item("e3", `{"id":23}`)), map[string][]byte{"e3": whole}, nil},
		"both halves":                       {items(item("e3", `{"id":23}`), item("e4", `{"id":24}`)), map[string][]byte{"e3": whole, "e4": whole}, []float64{23, 24}},
		"by the number in its name":         {items(item("Show.S02E05", "")), map[string][]byte{"Show.S02E05": aVideo(44, 100)}, []float64{25}},
		"another show":                      {`[{"path":"/downloads/strm/Show.S02/e1.strm","series":{"id":4},"episodes":[{"id":21}]}]`, map[string][]byte{"e1": whole}, nil},
	} {
		w, asked, history := seasonHomelab(t, c.items, c.videos)
		f := LoadFiled("nowhere")
		if _, err := w.FileLinks(context.Background(), &f, time.Now()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got []float64
		for _, b := range *asked {
			if b["name"] != "ManualImport" || b["importMode"] != "copy" {
				t.Errorf("%s: told %v", name, b)
			}
			for _, x := range b["files"].([]any) {
				file := x.(map[string]any)
				got = append(got, file["episodeIds"].([]any)[0].(float64))
				if q := file["quality"].(map[string]any)["quality"].(map[string]any)["name"]; q != "Bluray-1080p Remux" {
					t.Errorf("%s: filed as %v, not what the search said", name, q)
				}
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: filed %v, want %v", name, got, c.want)
		}
		if len(f.Done) != 0 {
			t.Errorf("%s: an earlier filing counted for this one", name)
		}
		*history = `[{"eventType":"downloadFolderImported","date":"` + time.Now().UTC().Format(time.RFC3339) + `","data":{"droppedPath":"/downloads/strm/Show.S02/e1.strm"}}]`
		if r, err := w.FileLinks(context.Background(), &f, time.Now().Add(time.Hour)); err != nil || r.Filed != 1 {
			t.Errorf("%s: filed, yet %+v, %v", name, r, err)
		}
	}
}

// A run of several seasons fills the episodes it was sent for, whatever
// season they are in, and no other.
func TestFilesAPackOfSeasons(t *testing.T) {
	name := func(n string) string { return `{"path":"/downloads/strm/Show.S02/` + n + `.strm"}` }
	whole := aVideo(44, 100)
	w, asked, _ := seasonHomelab(t, "["+name("Show.S01E01")+","+name("Show.S02E05")+","+name("Show.S03E05")+"]",
		map[string][]byte{"Show.S01E01": whole, "Show.S02E05": whole, "Show.S03E05": whole})
	real := w.Apps["sonarr"].URL
	sonarr := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/episode") {
			rw.Write([]byte(`[{"id":11,"seasonNumber":1,"episodeNumber":1,"runtime":44},{"id":25,"seasonNumber":2,"episodeNumber":5,"runtime":44},{"id":35,"seasonNumber":3,"episodeNumber":5,"runtime":44}]`))
			return
		}
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, real+r.URL.RequestURI(), r.Body)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		defer res.Body.Close()
		io.Copy(rw, res.Body)
	}))
	t.Cleanup(sonarr.Close)
	a := w.Apps["sonarr"]
	a.URL = sonarr.URL
	w.Apps["sonarr"] = a
	w.Swaps = map[string]Swap{filmHash: {ID: 3, Season: 1, IDs: []int{11, 35}, At: time.Now()}}
	w.Links = func(_ context.Context, f string) (map[string]string, error) {
		at := map[string]string{}
		for _, n := range []string{"Show.S01E01", "Show.S02E05", "Show.S03E05"} {
			at[f+"/"+n+".strm"] = "https://links.example.org/stream/" + filmHash + "/" + n
		}
		return at, nil
	}
	f := LoadFiled("nowhere")
	if _, err := w.FileLinks(context.Background(), &f, time.Now()); err != nil || len(*asked) != 1 {
		t.Fatalf("%v, %v", *asked, err)
	}
	var got []float64
	for _, x := range (*asked)[0]["files"].([]any) {
		got = append(got, x.(map[string]any)["episodeIds"].([]any)[0].(float64))
	}
	if !reflect.DeepEqual(got, []float64{11, 35}) {
		t.Errorf("filed %v", got)
	}
}

// Two shows of one name: Sonarr takes the links for the other one, and an
// episode's title says which are this one's. A number alone doesn't.
func TestFilesForTheRightOfTwoShowsOfAName(t *testing.T) {
	whole := aVideo(44, 100)
	link := func(n, show string) string {
		return `{"path":"/downloads/strm/Show.S02/` + n + `.strm","series":{"id":4,"title":"` + show + `"},"episodes":[{"id":45}]}`
	}
	const titled = "Show.S02E05.A.Title.of.Five.720p"
	for name, c := range map[string]struct {
		item string
		want int
	}{
		"by its title":  {link(titled, "Show (1975)"), 1},
		"a number only": {link("Show.S02E05", "Show (1975)"), 0},
		"another name":  {link(titled, "Other Show"), 0},
	} {
		w, asked, _ := seasonHomelab(t, "["+c.item+"]", map[string][]byte{"Show.S02E05": whole, titled: whole})
		s := w.Swaps[filmHash]
		s.Name = "Show (2014)"
		w.Swaps[filmHash] = s
		w.Links = func(_ context.Context, f string) (map[string]string, error) {
			at := map[string]string{}
			for _, n := range []string{"Show.S02E05", titled} {
				at[f+"/"+n+".strm"] = "https://links.example.org/stream/" + filmHash + "/" + n
			}
			return at, nil
		}
		f := LoadFiled("nowhere")
		if _, err := w.FileLinks(context.Background(), &f, time.Now()); err != nil || len(*asked) != c.want {
			t.Fatalf("%s: %v, %v", name, *asked, err)
		}
		if c.want > 0 {
			file := (*asked)[0]["files"].([]any)[0].(map[string]any)
			if file["seriesId"] != 3.0 || !reflect.DeepEqual(file["episodeIds"], []any{25.0}) {
				t.Errorf("%s: filed as %v", name, file)
			}
		}
	}
}

// A release that counts the season another way: the title in a link's name
// says which episode it is, and it's filed under a name with that number.
func TestFilesByTheTitle(t *testing.T) {
	const dir = "/downloads/strm/Show.S02/"
	eps := []episode{
		{ID: 21, Season: 2, Number: 1, Title: "The Long Way Home"},
		{ID: 22, Season: 2, Number: 2, Title: "Happy Russian Deathdog Dolloween 2 U"},
		{ID: 23, Season: 2, Number: 3, Title: "The Long Way"},
		{ID: 24, Season: 2, Number: 4, Title: "Episode 4"},
		{ID: 25, Season: 2, Number: 5, Title: "Café & Croissants"},
		{ID: 26, Season: 2, Number: 6, Title: "Up"},
		{ID: 27, Season: 2, Number: 7, Title: "Same Name Twice"},
		{ID: 28, Season: 2, Number: 8, Title: "Same Name Twice"},
		{ID: 31, Season: 1, Number: 1, Title: "Another Season's"},
	}
	for name, want := range map[string]struct {
		id int
		as string
	}{
		"Show.S02E01.Happy.Russian.Deathdog.Dolloween.2.U.1080p.strm": {22, "Show.S02E02.Happy.Russian.Deathdog.Dolloween.2.U.1080p.strm"},
		"Show.S02E02.Happy.Russian.Deathdog.Dolloween.2.U.1080p.strm": {22, ""},
		"Show S02E09 The Long Way Home 1080p.strm":                    {21, "Show S02E01 The Long Way Home 1080p.strm"},
		"Show.s02e9.Cafe.and.Croissants.strm":                         {25, "Show.s02e05.Cafe.and.Croissants.strm"},
		"Show.S02E07.Episode.4.strm":                                  {},
		"Show.S02E07.Up.1080p.strm":                                   {},
		"Show.S02E09.Same.Name.Twice.strm":                            {},
		"Show.S02E07.1080p.WEB.strm":                                  {},
		"Show.S02E01.Another.Seasons.strm":                            {},
		"Show.S01E01.The.Long.Way.Home.strm":                          {},
		"The.Long.Way.Home.strm":                                      {},
	} {
		e := byTitle(dir+name, eps)
		if want.id == 0 {
			if e != nil {
				t.Errorf("%s: taken for %q", name, e.Title)
			}
			continue
		}
		if e == nil || e.ID != want.id {
			t.Errorf("%s: %+v, want %d", name, e, want.id)
			continue
		}
		if want.as != "" {
			want.as = dir + want.as
		}
		if as := renumbered(dir+name, e); as != want.as {
			t.Errorf("%s: filed as %q, want %q", name, as, want.as)
		}
	}
}

// Filed so end to end: a copy with the right number is moved in, the rest
// are copied; with no way to copy, a wrong number is never filed.
func TestFilesARenumberedCopy(t *testing.T) {
	items := "[" + item("Show.S02E01.A.Title.Of.Five", `{"id":21}`) + "," + item("e1", `{"id":21}`) + "]"
	videos := map[string][]byte{"Show.S02E01.A.Title.Of.Five": aVideo(44, 100), "e1": aVideo(22, 100)}
	for _, can := range []bool{true, false} {
		w, asked, _ := seasonHomelab(t, items, videos)
		all := w.Links
		w.Links = func(ctx context.Context, f string) (map[string]string, error) {
			at, err := all(ctx, f)
			at[f+"/Show.S02E01.A.Title.Of.Five.strm"] = "https://links.example.org/stream/" + filmHash + "/Show.S02E01.A.Title.Of.Five"
			return at, err
		}
		var copied []string
		if can {
			w.CopyLink = func(_ context.Context, from, to string) error { copied = append(copied, from, to); return nil }
		}
		f := LoadFiled("nowhere")
		if _, err := w.FileLinks(context.Background(), &f, time.Now()); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, b := range *asked {
			for _, x := range b["files"].([]any) {
				file := x.(map[string]any)
				got[fmt.Sprint(file["episodeIds"])] = fmt.Sprint(b["importMode"], " ", file["path"])
			}
		}
		const dir = "/downloads/strm/Show.S02/"
		want := map[string]string{"[21]": "copy " + dir + "e1.strm"}
		if can {
			want["[25]"] = "move " + dir + "Show.S02E05.A.Title.Of.Five.strm"
			if !slices.Equal(copied, []string{dir + "Show.S02E01.A.Title.Of.Five.strm", dir + "Show.S02E05.A.Title.Of.Five.strm"}) {
				t.Errorf("copied %q", copied)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("copying %v: filed %v, want %v", can, got, want)
		}
	}
}
