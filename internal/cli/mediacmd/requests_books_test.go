package mediacmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// bookApps is SeerrNG and ChaptarrNG at once: past is ChaptarrNG's history, the newest first, asked SeerrNG's requests.
type bookApps struct {
	past, asked []map[string]any
	unwatched   []int
	told        []string
}

func (b *bookApps) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch p, key := r.URL.Path, r.Header.Get("X-Api-Key"); {
	case p == "/api/v1/history" && key == "arr":
		_ = json.NewEncoder(w).Encode(map[string]any{"records": b.past})
	case p == "/api/v1/book/monitor" && r.Method == http.MethodPut && key == "arr":
		var body struct {
			BookIDs   []int `json:"bookIds"`
			Monitored *bool `json:"monitored"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Monitored != nil && !*body.Monitored {
			b.unwatched = append(b.unwatched, body.BookIDs...)
		}
		_, _ = w.Write([]byte("[]"))
	case p == "/api/v1/request" && key == "page":
		_ = json.NewEncoder(w).Encode(map[string]any{"results": b.asked})
	case r.Method == http.MethodPost && key == "page":
		b.told = append(b.told, p)
		_, _ = w.Write([]byte("{}"))
	default:
		http.NotFound(w, r)
	}
}

// A book ChaptarrNG has taken is no longer looked for, though Library has moved it; and a request is done once each part
// asked for has come since it was asked, not before.
func TestARequestedBookIsDoneOnceEachPartIsHere(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	ago := func(h int) string { return now.Add(-time.Duration(h) * time.Hour).Format(time.RFC3339) }
	event := func(book int, kind string, hours int, monitored bool) map[string]any {
		return map[string]any{"bookId": book, "eventType": kind, "date": ago(hours), "book": map[string]any{"monitored": monitored}}
	}
	want := func(media int, format string, hours int, book, spoken any) map[string]any {
		return map[string]any{"type": "book", "createdAt": ago(hours), "bookFormat": format, "media": map[string]any{"id": media, "externalServiceId": book, "audiobookExternalServiceId": spoken}}
	}
	b := &bookApps{
		past: []map[string]any{
			event(1, "bookFileDeleted", 0, true), // Library moved it
			event(5, "grabbed", 1, true),         // asked for again: on its way
			event(1, "bookFileImported", 1, true),
			event(2, "bookFileImported", 2, false), // no longer looked for already
			event(5, "bookFileImported", 3, true),
			event(4, "bookFileImported", 90, true),    // asked for again since
			event(6, "bookFileImported", 95, true),    // the computer was off for days
			event(7, "bookFileImported", 24*31, true), // too long ago to say
		},
		asked: []map[string]any{
			want(11, "both", 5, 1, 2),
			want(12, "both", 5, 1, 3), // the audiobook isn't here
			want(13, "ebook", 5, 1, nil),
			want(14, "audiobook", 5, nil, 3),
			want(15, "ebook", 5, 4, nil),   // came before it was asked
			want(16, "ebook", 5, nil, nil), // not sent on yet
			{"type": "movie", "createdAt": ago(5), "bookFormat": "ebook", "media": map[string]any{"id": 17, "externalServiceId": 1}},
		},
	}
	srv := httptest.NewServer(b)
	defer srv.Close()
	arr, page := t.TempDir(), t.TempDir()
	for path, text := range map[string]string{filepath.Join(arr, "config.xml"): "<Config><ApiKey>arr</ApiKey></Config>", filepath.Join(page, "settings.json"): `{"main":{"apiKey":"page"}}`} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	apps := map[string]wiring.App{"chaptarrng": {Name: "ChaptarrNG", URL: srv.URL, ConfigDir: arr}, "seerrng": {Name: "SeerrNG", URL: srv.URL, ConfigDir: page}}
	told, err := tendBooksIn(context.Background(), apps, nil, now, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b.unwatched, []int{1, 6}) {
		t.Errorf("no longer looked for: %v, want books 1 and 6", b.unwatched)
	}
	if !slices.Equal(b.told, []string{"/api/v1/media/11/available", "/api/v1/media/13/available"}) {
		t.Errorf("told it has arrived: %v", b.told)
	}

	// Told once for each time it was taken: turned on again by hand in ChaptarrNG, it stays wanted.
	b.unwatched = nil
	if told, err = tendBooksIn(context.Background(), apps, told, now, func(string) {}); err != nil || len(b.unwatched) != 0 {
		t.Errorf("told again: %v, %v", b.unwatched, err)
	}
	// Taken once more, it is told again, and what is long past is forgotten.
	b.past = append([]map[string]any{event(6, "bookFileImported", 0, true)}, b.past...)
	told[9] = now.Add(-31 * 24 * time.Hour)
	if told, err = tendBooksIn(context.Background(), apps, told, now, func(string) {}); err != nil || !slices.Equal(b.unwatched, []int{6}) || len(told) != 2 {
		t.Errorf("taken again: %v, %v, %v", b.unwatched, told, err)
	}
	// SeerrNG there and not answering: whether a book was asked for again can't be told, so nothing is.
	b.unwatched = nil
	mute := map[string]wiring.App{"chaptarrng": apps["chaptarrng"], "seerrng": {Name: "SeerrNG", URL: srv.URL + "/starting", ConfigDir: page}}
	if _, err := tendBooksIn(context.Background(), mute, nil, now, func(string) {}); err != nil || len(b.unwatched) != 0 {
		t.Errorf("with SeerrNG starting: %v, %v", b.unwatched, err)
	}

	// Neither there, or not answering yet: nothing to do, and nothing wrong.
	srv.Close()
	for _, a := range []map[string]wiring.App{nil, apps} {
		if got, err := tendBooksIn(context.Background(), a, told, now, func(string) {}); err != nil || len(got) != len(told) {
			t.Error(got, err)
		}
	}
}

// A finished book waits an hour for ChaptarrNG, which takes it; one it couldn't take is then the inbox's.
func TestInboxGivesChaptarrNGAnHour(t *testing.T) {
	list := func(done time.Time, category string) string {
		return fmt.Sprintf(`[{"name":"A Book","content_path":"/downloads/A Book","save_path":"/downloads","progress":1,"state":"stoppedUP","category":%q,"completion_on":%d}]`, category, done.Unix())
	}
	var now string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/auth/login" {
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "s"})
			fmt.Fprint(w, "Ok.")
			return
		}
		fmt.Fprint(w, now)
	}))
	defer srv.Close()
	env := map[string]string{"DOWNLOADS_ROOT": "/Volumes/Big/downloads", "QBITTORRENT_PASSWORD": "pw"}
	for _, c := range []struct {
		name string
		list string
		held int
	}{
		{"just finished", list(time.Now().Add(-10*time.Minute), wiring.ChaptarrRaw), 1},
		{"not taken in an hour", list(time.Now().Add(-61*time.Minute), wiring.ChaptarrRaw), 0},
		{"another app's", list(time.Now().Add(-10*time.Minute), "radarr"), 0},
	} {
		now = c.list
		got := inboxTorrentHolds(context.Background(), wiring.App{URL: srv.URL}, env, t.TempDir(), "/home/me")
		if got.Unread != nil || len(got.Held) != c.held {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}
