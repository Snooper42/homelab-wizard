package wiring

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/links"
)

// fakeLibrary answers what fetching a link again asks Sonarr or Radarr,
// from fixed answers by path (and query), and keeps each change it is
// sent, as "METHOD path body".
func fakeLibrary(t *testing.T, key string, answers map[string]string) (url string, calls *[]string) {
	t.Helper()
	calls = &[]string{}
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/api/v3/")
		if r.URL.RawQuery != "" {
			p += "?" + r.URL.RawQuery
		}
		if r.Method == http.MethodGet {
			if a, ok := answers[p]; ok {
				w.Write([]byte(a))
				return
			}
			if p == "system/status" {
				w.Write([]byte(`{}`))
				return
			}
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		*calls = append(*calls, strings.TrimSpace(r.Method+" "+p+" "+string(body)))
		mu.Unlock()
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, calls
}

// A link TorBox dropped is fetched again by its own app: its file deleted,
// its episodes or film kept wanted, then searched for. A link neither app
// files is passed over, and another series' files are left alone.
func TestRefetchLinks(t *testing.T) {
	sonarrURL, sonarr := fakeLibrary(t, "skey", map[string]string{
		"series":                 `[{"id":1,"path":"/tv/Show"},{"id":2,"path":"/tv/Other"}]`,
		"episodefile?seriesId=1": `[{"id":11,"path":"/tv/Show/Season 1/S01E01.strm"},{"id":12,"path":"/tv/Show/Season 1/S01E02-E03.strm"}]`,
		"episode?seriesId=1":     `[{"id":101,"episodeFileId":11},{"id":102,"episodeFileId":12},{"id":103,"episodeFileId":12},{"id":104,"episodeFileId":0}]`,
	})
	radarrURL, radarr := fakeLibrary(t, "rkey", map[string]string{
		"movie": `[{"id":7,"movieFile":{"id":70,"path":"/movies/Film (2020)/Film.strm"}},{"id":8,"movieFile":null}]`,
	})
	w := &Wirer{
		Apps: map[string]App{
			"sonarr": {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, ConfigDir: configDir(t, "skey")},
			"radarr": {ID: "radarr", Name: "Radarr", URL: radarrURL, ConfigDir: configDir(t, "rkey")},
		},
		Wait: time.Second,
	}
	n, err := w.RefetchLinks(context.Background(), []links.LinkFile{
		{Path: "/tv/Show/Season 1/S01E02-E03.strm", Hash: "aa"},
		{Path: "/movies/Film (2020)/Film.strm", Hash: "bb"},
		{Path: "/tv/Unknown/S01E01.strm", Hash: "cc"},
		{Path: "/music/Album/01.strm", Hash: "dd"},
	})
	if err != nil || n != 2 {
		t.Fatalf("%d, %v", n, err)
	}
	want := []string{
		"DELETE episodefile/12",
		`PUT episode/monitor {"episodeIds":[102,103],"monitored":true}`,
		`POST command {"episodeIds":[102,103],"name":"EpisodeSearch"}`,
	}
	if strings.Join(*sonarr, "\n") != strings.Join(want, "\n") {
		t.Fatalf("Sonarr was sent:\n%s", strings.Join(*sonarr, "\n"))
	}
	want = []string{
		"DELETE moviefile/70",
		`PUT movie/editor {"monitored":true,"movieIds":[7]}`,
		`POST command {"movieIds":[7],"name":"MoviesSearch"}`,
	}
	if strings.Join(*radarr, "\n") != strings.Join(want, "\n") {
		t.Fatalf("Radarr was sent:\n%s", strings.Join(*radarr, "\n"))
	}
}

// A link only an app that isn't running would file is passed over.
func TestRefetchLinksWithoutTheApp(t *testing.T) {
	w := &Wirer{Apps: map[string]App{}, Wait: time.Second}
	if n, err := w.RefetchLinks(context.Background(), []links.LinkFile{{Path: "/tv/Show/S01E01.strm"}}); err != nil || n != 0 {
		t.Fatalf("%d, %v", n, err)
	}
}
