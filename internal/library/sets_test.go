package library

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// setsServer is Radarr and Seerr at once: a series with a gap, a full one, one with nothing here, and one with a film
// that isn't out. post is Seerr's answer to a request; asked collects them.
func setsServer(t *testing.T, post int) (*[]map[string]any, *httptest.Server) {
	t.Helper()
	var asked []map[string]any
	mux := http.NewServeMux()
	say := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Api-Key") != "k" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(body))
		}
	}
	mux.HandleFunc("GET /api/v3/movie", say(`[{"tmdbId":1,"hasFile":true},{"tmdbId":2,"hasFile":true},{"tmdbId":4,"hasFile":false,"monitored":true},{"tmdbId":10,"hasFile":true},{"tmdbId":30,"hasFile":true}]`))
	mux.HandleFunc("GET /api/v3/collection", say(`[
	 {"title":"Long Collection","movies":[{"tmdbId":1,"title":"Long 1","year":2001,"status":"released"},{"tmdbId":5,"title":"Long 5","year":2009,"status":"released"},
	   {"tmdbId":4,"title":"Long 4","year":2007,"status":"released"},{"tmdbId":6,"title":"Long 6","year":2005,"status":"released"},{"tmdbId":7,"title":"Never","year":2010,"status":"released","isExcluded":true}]},
	 {"title":"Full Collection","movies":[{"tmdbId":10,"title":"Full","year":2000,"status":"released"},{"tmdbId":11,"title":"Soon","year":2031,"status":"announced"}]},
	 {"title":"Nothing here Collection","movies":[{"tmdbId":20,"title":"A","status":"released"}]},
	 {"title":"Near Collection","movies":[{"tmdbId":30,"title":"Near 1","year":1999,"status":"released"},{"tmdbId":31,"title":"Near 2","year":2003,"status":"released"}]}]`))
	mux.HandleFunc("GET /api/v1/request", say(`{"results":[{"type":"movie","status":1,"media":{"tmdbId":6}},{"type":"movie","status":3,"media":{"tmdbId":31}},{"type":"tv","status":2,"media":{"tmdbId":5}}]}`))
	mux.HandleFunc("POST /api/v1/request", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		asked = append(asked, b)
		w.WriteHeader(post)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &asked, srv
}

func withSetApps(t *testing.T, radarr, seerr setApp) {
	t.Helper()
	was := setApps
	setApps = func(context.Context, string) (setApp, setApp) { return radarr, seerr }
	t.Cleanup(func() { setApps = was })
}

func TestSetsAreTheSeriesWithAFilmMissing(t *testing.T) {
	_, srv := setsServer(t, 201)
	withSetApps(t, setApp{srv.URL, "k"}, setApp{srv.URL + "/", "k"})
	got, err := Sets(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := TidySets{Requests: true, Sets: []TidySet{
		// One film short comes before one three short.
		{Name: "Near", Have: 1, Of: 2, Missing: []TidySetFilm{{ID: 31, Title: "Near 2", Year: 2003}}}, // its request was declined
		{Name: "Long", Have: 1, Of: 4, Missing: []TidySetFilm{
			{ID: 6, Title: "Long 6", Year: 2005, Asked: true}, // waiting in Seerr
			{ID: 4, Title: "Long 4", Year: 2007, Asked: true}, // Radarr is looking
			{ID: 5, Title: "Long 5", Year: 2009},              // the show with that number is another thing
		}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestSetsWithoutTheApps(t *testing.T) {
	_, srv := setsServer(t, 201)
	withSetApps(t, setApp{}, setApp{srv.URL, "k"})
	if got, err := Sets(t.Context(), t.TempDir()); err != nil || len(got.Sets) != 0 || got.Sets == nil {
		t.Errorf("no Radarr: %+v, %v", got, err)
	}
	withSetApps(t, setApp{srv.URL, "k"}, setApp{srv.URL, ""})
	if got, err := Sets(t.Context(), t.TempDir()); err != nil || got.Requests || len(got.Sets) != 2 {
		t.Errorf("Seerr not set up: %+v, %v", got, err)
	}
	if err := Request(t.Context(), t.TempDir(), 5); err == nil || !strings.Contains(err.Error(), "Seerr isn't running") {
		t.Errorf("a request with no Seerr: %v", err)
	}
	withSetApps(t, setApp{srv.URL, "wrong"}, setApp{srv.URL, "k"})
	if _, err := Sets(t.Context(), t.TempDir()); err == nil || strings.Contains(err.Error(), "wrong") {
		t.Errorf("Radarr refusing: %v", err)
	}
}

func TestRequestAsksSeerrOnceForAFilmThatIsMissing(t *testing.T) {
	asked, srv := setsServer(t, 201)
	withSetApps(t, setApp{srv.URL, "k"}, setApp{srv.URL, "k"})
	for id, ok := range map[int]bool{5: true, 4: true /* asked already */, 1: false /* here */, 999: false} {
		if err := Request(t.Context(), t.TempDir(), id); (err == nil) != ok {
			t.Errorf("film %d: %v", id, err)
		}
	}
	if want := []map[string]any{{"mediaType": "movie", "mediaId": 5.0}}; !reflect.DeepEqual(*asked, want) {
		t.Errorf("Seerr was asked %v, want %v", *asked, want)
	}
	for status, ok := range map[int]bool{409: true, 403: false, 500: false} {
		_, srv := setsServer(t, status)
		withSetApps(t, setApp{srv.URL, "k"}, setApp{srv.URL, "k"})
		if err := Request(t.Context(), t.TempDir(), 5); (err == nil) != ok {
			t.Errorf("Seerr answering %d: %v", status, err)
		}
	}
}

// Radarr rests most of the day: what it said while it was up is what the page shows, and can be asked for.
func TestSetsAreKeptWhileRadarrRests(t *testing.T) {
	asked, srv := setsServer(t, 201)
	root, conf := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(conf, "config.xml"), []byte("<Config><ApiKey>k</ApiKey></Config>"), 0o600); err != nil {
		t.Fatal(err)
	}
	apps := map[string]wiring.App{"radarr": {ID: "radarr", URL: srv.URL, ConfigDir: conf}}
	if err := KeepSets(t.Context(), root, map[string]wiring.App{}); err != nil {
		t.Errorf("Radarr resting: %v", err)
	}
	if err := KeepSets(t.Context(), root, apps); err != nil {
		t.Fatal(err)
	}
	withSetApps(t, setApp{}, setApp{srv.URL, "k"})
	if got, err := Sets(t.Context(), root); err != nil || len(got.Sets) != 2 || got.Sets[1].Missing[2].ID != 5 {
		t.Fatalf("while Radarr rests: %+v, %v", got, err)
	}
	if err := Request(t.Context(), root, 5); err != nil || len(*asked) != 1 {
		t.Errorf("a request while Radarr rests: %v, asked %v", err, *asked)
	}
	// Within the hour it isn't read again; after it, it is, and an answer that fails leaves what was kept.
	srv.Close()
	if err := KeepSets(t.Context(), root, apps); err != nil {
		t.Errorf("read again within the hour: %v", err)
	}
	k, _ := loadSeries(root)
	k.At = time.Now().Add(-2 * time.Hour)
	b, _ := json.Marshal(k)
	_ = os.WriteFile(setsPath(root), b, 0o600)
	if err := KeepSets(t.Context(), root, apps); err == nil {
		t.Error("not read again after an hour")
	}
	if k, ok := loadSeries(root); !ok || len(k.Series) != 4 {
		t.Errorf("a failed read dropped what was kept: %+v", k)
	}
}

// Where a film asked for stands: "Requested" for hours told the owner nothing (Dec 24).
func TestSetsSayWhereARequestStands(t *testing.T) {
	old := time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)
	fresh := time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339)
	mux := http.NewServeMux()
	say := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
	}
	mux.HandleFunc("GET /api/v3/movie", say(`[{"id":1,"tmdbId":1,"hasFile":true},{"id":2,"tmdbId":2,"monitored":true,"added":"`+old+`"},{"id":3,"tmdbId":3,"monitored":true,"added":"`+old+`"},{"id":4,"tmdbId":4,"monitored":true,"added":"`+old+`"}]`))
	mux.HandleFunc("GET /api/v3/collection", say(`[{"title":"S","movies":[{"tmdbId":1,"status":"released"},{"tmdbId":2,"year":2,"status":"released"},{"tmdbId":3,"year":3,"status":"released"},{"tmdbId":4,"year":4,"status":"released"},{"tmdbId":5,"year":5,"status":"released"},{"tmdbId":6,"year":6,"status":"released"}]}]`))
	mux.HandleFunc("GET /api/v3/queue", say(`{"records":[{"movieId":2}]}`))
	mux.HandleFunc("GET /api/v1/request", say(`{"results":[{"type":"movie","status":4,"createdAt":"`+old+`","media":{"tmdbId":5}},{"type":"movie","status":2,"createdAt":"`+fresh+`","media":{"tmdbId":4}}]}`))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	withSetApps(t, setApp{srv.URL, "k"}, setApp{srv.URL, "k"})
	got, err := Sets(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var stands []string
	for _, f := range got.Sets[0].Missing {
		stands = append(stands, map[bool]string{true: "asked"}[f.Asked]+":"+f.State)
	}
	// Downloading; looked for since hours ago; asked for again minutes ago; refused by Seerr's hand-over; not asked for.
	if want := []string{"asked:coming", "asked:none", "asked:", "asked:again", ":"}; !reflect.DeepEqual(stands, want) {
		t.Errorf("stands %q, want %q", stands, want)
	}
}
