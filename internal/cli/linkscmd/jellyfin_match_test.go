package linkscmd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// A show Jellyfin took for another of a like name is given its own numbers, once, and only when it was still wrong at
// the next look. What is right, locked, or can't be compared stays.
func TestJellyfinWrongMatchIsPutRight(t *testing.T) {
	var applied []string
	items := `{"Items":[
		{"Id":"a","Path":"/m/tv/Castle","ProviderIds":{"Tmdb":"9","Tvdb":"99"}},
		{"Id":"b","Path":"/m/tv/Right","ProviderIds":{"tmdb":"2","Tvdb":"77"}},
		{"Id":"c","Path":"/m/tv/Locked","ProviderIds":{"Tmdb":"9"},"LockData":true},
		{"Id":"d","Path":"/m/tv/Other numbers","ProviderIds":{"Imdb":"tt1"}},
		{"Id":"e","Path":"/m/movies/Snow/Snow.strm","ProviderIds":{}}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Items" {
			_, _ = io.WriteString(w, items)
			return
		}
		b, _ := io.ReadAll(r.Body)
		applied = append(applied, strings.TrimPrefix(r.URL.Path, "/Items/RemoteSearch/Apply/")+" "+string(b))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	j := jellyfin{port: srv.URL[strings.LastIndex(srv.URL, ":")+1:], key: "k"}
	show := func(name string, ids map[string]string) wiring.LibraryTitle {
		return wiring.LibraryTitle{Name: name, Paths: []string{"/m/tv/" + name}, IDs: ids}
	}
	all := []wiring.LibraryTitle{
		show("Castle", map[string]string{"Tmdb": "1", "Tvdb": "11"}), show("Right", map[string]string{"Tmdb": "2", "Tvdb": "22"}),
		show("Locked", map[string]string{"Tmdb": "3"}), show("Other numbers", map[string]string{"Tmdb": "4"}), show("Not there yet", map[string]string{"Tmdb": "5"}),
		{Name: "Snow", Paths: []string{"/m/movies/Snow", "/m/movies/Snow/Snow.strm"}, IDs: map[string]string{"Tmdb": "6"}},
	}
	path, now := filepath.Join(t.TempDir(), "data", "matches.json"), time.Now()
	look := func() {
		t.Helper()
		m := loadMatches(path)
		if !m.due(now) {
			t.Fatal("not due")
		}
		if err := j.match(context.Background(), path, m, all, now); err != nil {
			t.Fatal(err)
		}
		if loadMatches(path).due(now.Add(time.Minute)) {
			t.Error("looked at again after a minute")
		}
		now = now.Add(matchEvery)
	}
	look()
	if len(applied) != 0 {
		t.Fatalf("one just added was changed at once: %q", applied)
	}
	look()
	want := []string{`a {"Name":"Castle","ProviderIds":{"Tmdb":"1","Tvdb":"11"}}`, `e {"Name":"Snow","ProviderIds":{"Tmdb":"6"}}`}
	if !slices.Equal(applied, want) {
		t.Fatalf("applied %q, want %q", applied, want)
	}
	look() // someone picked another by hand since: it stays
	if len(applied) != 2 {
		t.Errorf("put right twice: %q", applied[2:])
	}
	if data, _ := json.Marshal(loadMatches(path).Wrong); strings.Contains(string(data), "Right") || strings.Contains(string(data), "Locked") {
		t.Errorf("kept %s", data)
	}
}
