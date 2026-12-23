package library

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Carry on is the administrator's films and shows and the key's own audiobooks, the last touched first: one line a
// show, nobody else's, nothing finished, hidden, or left for months.
func TestCarryOn(t *testing.T) {
	ago := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339Nano) }
	png := "\x89PNG\r\n\x1a\n0000"
	down := false
	jelly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "jk" || down {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/Users":
			fmt.Fprint(w, `[{"Id":"kid","LastActivityDate":"2026-12-20T00:00:00Z"},{"Id":"old","LastActivityDate":"2025-01-01T00:00:00Z","Policy":{"IsAdministrator":true}},{"Id":"me","LastActivityDate":"2026-12-01T00:00:00Z","Policy":{"IsAdministrator":true}}]`)
		case r.URL.Path == "/Items" && r.URL.Query().Get("userId") == "me" && r.URL.Query().Get("Filters") == "IsResumable":
			fmt.Fprintf(w, `{"Items":[
				{"Id":"e2","Name":"Two","Type":"Episode","SeriesName":"The Bear","SeriesId":"s1","ParentIndexNumber":1,"IndexNumber":2,"RunTimeTicks":18000000000,"UserData":{"PlaybackPositionTicks":6000000000,"PlayedPercentage":33.3,"LastPlayedDate":%q}},
				{"Id":"e1","Name":"One","Type":"Episode","SeriesName":"The Bear","SeriesId":"s1","ParentIndexNumber":1,"IndexNumber":1,"UserData":{"LastPlayedDate":%q}},
				{"Id":"m1","Name":"Heat","Type":"Movie","ProductionYear":1995,"UserData":{"PlayedPercentage":50,"LastPlayedDate":%q}},
				{"Id":"m2","Name":"Given up","Type":"Movie","UserData":{"LastPlayedDate":%q}}]}`, ago(time.Hour), ago(2*time.Hour), ago(72*time.Hour), ago(90*24*time.Hour))
		case r.URL.Path == "/Items/s1/Images/Primary":
			fmt.Fprint(w, png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer jelly.Close()
	shelf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ak" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		ms := func(d time.Duration) int64 { return time.Now().Add(-d).UnixMilli() }
		switch r.URL.Path {
		case "/api/me":
			fmt.Fprintf(w, `{"mediaProgress":[{"libraryItemId":"b1","episodeId":null,"progress":0.4,"currentTime":14400,"duration":36000,"lastUpdate":%d},
				{"libraryItemId":"p1","episodeId":"ep","progress":0.9,"currentTime":1800,"duration":2000,"lastUpdate":%d},
				{"libraryItemId":"b2","progress":1,"isFinished":true,"lastUpdate":%d},{"libraryItemId":"b3","progress":0.1,"hideFromContinueListening":true,"lastUpdate":%d}]}`, ms(24*time.Hour), ms(time.Minute), ms(0), ms(0))
		case "/api/me/items-in-progress":
			fmt.Fprint(w, `{"libraryItems":[{"id":"b1","media":{"metadata":{"title":"Dune","authorName":"Frank Herbert"}}},{"id":"b2","media":{"metadata":{"title":"Done"}}},{"id":"b3","media":{"metadata":{"title":"Hidden"}}},
				{"id":"p1","media":{"metadata":{"title":"The Daily"}},"recentEpisode":{"id":"ep","title":"Tuesday"}}]}`)
		default:
			fmt.Fprint(w, "not a picture")
		}
	}))
	defer shelf.Close()
	wasJelly, wasShelf := jellyfinAt, shelfAt
	t.Cleanup(func() { jellyfinAt, shelfAt = wasJelly, wasShelf })
	jellyfinAt = func(string) (string, string) { return jelly.URL, "jk" }
	shelfAt = func(string) (string, string) { return shelf.URL, "ak" }

	say := func() string {
		var out []string
		for _, c := range CarryOn("") {
			out = append(out, fmt.Sprintf("%s|%s|%s|%d%%|%d|%s%s", c.Kind, c.Title, c.Sub, c.Percent, c.Left, c.App, c.Path))
			if (c.Title == "The Bear") != strings.HasPrefix(c.Art, "data:image/png;base64,") {
				t.Errorf("%s's picture: %q", c.Title, c.Art)
			}
		}
		return strings.Join(out, "\n")
	}
	want := []string{
		"podcasts|Tuesday|The Daily|90%|3|audiobookshelf/item/p1",
		"tv|The Bear|S1 E2|33%|20|jellyfin/web/#/details?id=e2",
		"audiobooks|Dune|Frank Herbert|40%|360|audiobookshelf/item/b1",
		"movies|Heat|1995|50%|0|jellyfin/web/#/details?id=m1",
	}
	if got := say(); got != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
	// One app down leaves the other's; no keys, nothing.
	down = true
	if got := say(); got != want[0]+"\n"+want[2] {
		t.Errorf("Jellyfin down:\n%s", got)
	}
	jellyfinAt, shelfAt = wasJelly, wasShelf
	if got := CarryOn(t.TempDir()); got == nil || len(got) != 0 {
		t.Errorf("no keys: %+v", got)
	}
}
