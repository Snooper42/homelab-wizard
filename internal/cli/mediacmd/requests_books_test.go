package mediacmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// bookApps is SeerrNG and ChaptarrNG at once: past is ChaptarrNG's history, the newest first, asked SeerrNG's requests.
type bookApps struct {
	past, asked []map[string]any
	unwatched   []int
	told        []string
	since       []map[string]any // what history/since answers; nil: it isn't there
	full, short int              // how often each was read
	from        string
}

func (b *bookApps) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch p, key := r.URL.Path, r.Header.Get("X-Api-Key"); {
	case p == "/api/v1/history" && key == "arr":
		b.full++
		_ = json.NewEncoder(w).Encode(map[string]any{"records": b.past})
	case p == "/api/v1/history/since" && key == "arr" && b.since != nil:
		b.short++
		b.from = r.URL.Query().Get("date")
		_ = json.NewEncoder(w).Encode(b.since)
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
	told, _, err := tendBooksIn(context.Background(), apps, nil, now, func(string) {})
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
	if told, _, err = tendBooksIn(context.Background(), apps, told, now, func(string) {}); err != nil || len(b.unwatched) != 0 {
		t.Errorf("told again: %v, %v", b.unwatched, err)
	}
	// Taken once more, it is told again, and what is long past is forgotten.
	b.past = append([]map[string]any{event(6, "bookFileImported", 0, true)}, b.past...)
	told[9] = now.Add(-31 * 24 * time.Hour)
	if told, _, err = tendBooksIn(context.Background(), apps, told, now, func(string) {}); err != nil || !slices.Equal(b.unwatched, []int{6}) || len(told) != 2 {
		t.Errorf("taken again: %v, %v, %v", b.unwatched, told, err)
	}
	// SeerrNG there and not answering: whether a book was asked for again can't be told, so nothing is.
	b.unwatched = nil
	mute := map[string]wiring.App{"chaptarrng": apps["chaptarrng"], "seerrng": {Name: "SeerrNG", URL: srv.URL + "/starting", ConfigDir: page}}
	if _, all, err := tendBooksIn(context.Background(), mute, nil, now, func(string) {}); err != nil || all || len(b.unwatched) != 0 {
		t.Errorf("with SeerrNG starting: %v, %v", b.unwatched, err)
	}

	// Neither there, or not answering yet: nothing to do, and nothing wrong.
	srv.Close()
	for _, a := range []map[string]wiring.App{nil, apps} {
		if got, all, err := tendBooksIn(context.Background(), a, told, now, func(string) {}); err != nil || all || len(got) != len(told) {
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

// Most minutes ask ChaptarrNG one short thing. All of it is read when a book was taken, once an hour, and again the next
// minute after anything went wrong.
func TestTheBooksAreReadInFullOnlyWhenOneCame(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	b := &bookApps{since: []map[string]any{}}
	mute := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mute && r.Header.Get("X-Api-Key") == "page" {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		b.ServeHTTP(w, r)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	f, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\nSEERRNG_PORT=" + u.Port() + "\nCHAPTARRNG_PORT=" + u.Port() + "\n")
	_ = f.Close()
	var up []docker.FakeContainer
	for _, service := range []string{"seerrng", "chaptarrng"} {
		up = append(up, docker.FakeContainer{Name: "homelab_media_automation-" + service + "-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: service})
	}
	clitest.FakeDocker(t, up)
	apps, _, err := h.arrRunning(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for id, conf := range map[string][2]string{"seerrng": {"settings.json", `{"main":{"apiKey":"page"}}`}, "chaptarrng": {"config.xml", "<Config><ApiKey>arr</ApiKey></Config>"}} {
		if err := os.MkdirAll(apps[id].ConfigDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(apps[id].ConfigDir, conf[0]), []byte(conf[1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	minute := func(n, full, short int, what string) {
		t.Helper()
		b.full, b.short = 0, 0
		if err := h.tendBooks(t.Context(), start.Add(time.Duration(n)*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if b.full != full || b.short != short {
			t.Errorf("%s: read in full %d times and asked %d, want %d and %d", what, b.full, b.short, full, short)
		}
	}
	came := func(n int) map[string]any {
		return map[string]any{"bookId": 1, "eventType": "bookFileImported", "date": start.Add(time.Duration(n) * time.Minute).Format(time.RFC3339), "book": map[string]any{"monitored": true}}
	}

	minute(0, 1, 0, "the first minute")
	minute(1, 0, 1, "a quiet minute")
	if want := "2026-12-31T11:59:00Z"; b.from != want {
		t.Errorf("asked what happened since %s, want %s", b.from, want)
	}
	b.since = []map[string]any{{"eventType": "grabbed"}, {"eventType": "bookFileDeleted"}}
	minute(2, 0, 1, "one found, not here yet")

	b.past, b.since = []map[string]any{came(3)}, []map[string]any{came(3)}
	mute = true
	minute(3, 0, 1, "SeerrNG doesn't answer")
	if len(b.unwatched) != 0 {
		t.Error("told to stop looking, though it may have been asked for again")
	}
	mute = false
	minute(4, 1, 1, "a book came")
	if !slices.Equal(b.unwatched, []int{1}) {
		t.Errorf("still looked for: %v", b.unwatched)
	}
	b.since = []map[string]any{}
	minute(5, 0, 1, "and after it")
	if again := loadRequests(root); !again.BooksRead.Equal(start.Add(4*time.Minute)) || len(again.Books) != 1 {
		t.Errorf("kept: %+v", again)
	}
	minute(64, 1, 0, "an hour on")
	minute(60, 1, 0, "the clock went back")
	b.since = nil
	minute(61, 1, 0, "a ChaptarrNG that can't be asked that")
}
